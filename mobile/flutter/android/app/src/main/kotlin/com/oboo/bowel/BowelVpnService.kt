package com.oboo.bowel

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.ComponentName
import android.content.Intent
import android.content.ServiceConnection
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.graphics.drawable.Icon
import android.net.LocalSocket
import android.net.LocalSocketAddress
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.Message
import android.os.Messenger
import android.os.ParcelFileDescriptor
import android.os.PowerManager
import android.os.RemoteException
import android.util.Log
import java.io.File
import java.io.FileWriter
import java.io.IOException
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit

/**
 * The VPN, in the app's ":vpn" process (Link). mihomo runs as a process of
 * its own, started from the app's native library folder. The app is excluded
 * from its own VPN, so mihomo, under the same UID, reaches the network
 * directly and never loops back into the TUN.
 *
 * It stays up as long as Android lets it: START_STICKY brings it back when
 * its process is killed, and BootReceiver after a restart or an update, as
 * long as the user left it on (Wanted).
 */
class BowelVpnService : VpnService() {
    @Volatile
    private var stopping = false

    @Volatile
    private var process: Process? = null
    private var worker: Thread? = null

    // The notification as last built, which each tick's speeds redraw. Under
    // lock, so that no late tick puts it back once the service has taken it
    // down.
    private val lock = Any()
    private var builder: Notification.Builder? = null
    private var shownSpeed = ""

    // The core's mode as the main process last said, which the notification
    // shows with a button to the next one; null until it says.
    private var mode: String? = null

    // Whether the proxy is shared with the LAN, which the header says too.
    private var lan = false

    private val main = Handler(Looper.getMainLooper())

    // The main process's BridgeService, while the VPN runs; on the main thread.
    private var app: Messenger? = null
    private var bound = false
    private val prepared = LinkedBlockingQueue<Bundle>()
    private val incoming = Messenger(Handler(Looper.getMainLooper()) { msg -> receive(msg); true })
    private val connection = object : ServiceConnection {
        override fun onServiceConnected(name: ComponentName, service: IBinder) {
            app = Messenger(service)
            // A main process started again learns where things stand.
            sendStatus()
            if (preparing) send(Link.PREPARE, Bundle())
        }

        override fun onServiceDisconnected(name: ComponentName) {
            // The main process died. Android starts it again (BIND_AUTO_CREATE),
            // and the speeds come back with it; until then they would only
            // stand still.
            app = null
            clearSpeed()
        }

        override fun onBindingDied(name: ComponentName) {
            // Only bound again by hand: as after an update of the app.
            app = null
            unbindApp()
            if (!stopping) bindApp()
        }
    }

    @Volatile
    private var preparing = false

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_MODE) {
            // From the notification's button: the main process switches.
            val to = intent.getStringExtra(EXTRA_MODE)
            if (worker?.isAlive != true) {
                finish()
                return START_NOT_STICKY
            }
            if (to != null) send(Link.SET_MODE, Link.mode(to))
            return START_STICKY
        }
        if (intent?.action == ACTION_STOP) {
            Wanted.set(this, false)
            stop()
            return START_NOT_STICKY
        }
        // No intent: Android starting it again after its process was killed.
        // Only if the user still wants it; a stop since then said otherwise.
        if (intent == null && !Wanted.get(this)) {
            if (worker?.isAlive != true) finish()
            return START_NOT_STICKY
        }
        Wanted.set(this, true)
        showNotification()
        if (worker?.isAlive != true) {
            stopping = false
            bindApp()
            // mihomo is told to exit when the thread that started it ends, so
            // this thread lives exactly as long as the core does.
            worker = Thread(::run, "bowel-core").apply { start() }
        }
        return START_STICKY
    }

    override fun onRevoke() {
        // Another VPN took over, or the user ended this one in Settings.
        Wanted.set(this, false)
        stop()
    }

    override fun onDestroy() {
        stop()
        // Now: a destroyed service's binding would be reported as leaked.
        unbindApp()
        super.onDestroy()
    }

    private fun stop() {
        stopping = true
        process?.destroy()
        val core = process
        if (core != null) {
            Thread {
                if (!core.waitFor(STOP_TIMEOUT_SECONDS, TimeUnit.SECONDS)) core.destroyForcibly()
            }.start()
        }
        if (worker?.isAlive != true) finish()
    }

    // On any thread: the binding and the notification are the main thread's.
    private fun finish() {
        main.post {
            synchronized(lock) {
                builder = null
                stopForeground(STOP_FOREGROUND_REMOVE)
            }
            unbindApp()
            stopSelf()
        }
    }

    private fun bindApp() {
        if (bound) return
        bound = bindService(Intent(this, BridgeService::class.java), connection, BIND_AUTO_CREATE)
    }

    private fun unbindApp() {
        if (!bound) return
        bound = false
        app = null
        try {
            unbindService(connection)
        } catch (_: IllegalArgumentException) {
            // Never bound after all.
        }
    }

    private fun receive(msg: Message) {
        when (msg.what) {
            Link.PREPARED -> prepared.offer(Bundle(msg.data))
            Link.SPEED -> showSpeed(Link.speedOf(msg.data))
            Link.MODE -> showMode(msg.data.getString(Link.KEY_MODE), msg.data.getBoolean(Link.KEY_LAN))
        }
    }

    private fun send(what: Int, data: Bundle) {
        val to = app ?: return
        try {
            to.send(Message.obtain(null, what).apply { this.data = data; replyTo = incoming })
        } catch (e: RemoteException) {
            // Its process is gone; the binding brings it back and says so.
            Log.w(TAG, "send $what: ${e.message}")
        }
    }

    private fun setStatus(status: String, error: String = "") {
        VpnState.set(status, error)
        main.post(::sendStatus)
    }

    private fun sendStatus() {
        val always = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && VpnState.active) isAlwaysOn else null
        send(Link.STATUS, Link.status(VpnState.status, VpnState.error, always))
    }

    /**
     * Has the main process write the config the core starts from: the bridge,
     * with the providers and settings, lives there. It is started for this if
     * it isn't running, so this waits for it.
     */
    private fun prepareTunnel(): String {
        prepared.clear()
        preparing = true
        try {
            main.post { send(Link.PREPARE, Bundle()) }
            val deadline = System.currentTimeMillis() + PREPARE_TIMEOUT_MS
            var answer: Bundle? = null
            // In steps, so that turning it off meanwhile isn't kept waiting.
            while (answer == null && !stopping) {
                if (System.currentTimeMillis() > deadline) throw IOException(getString(R.string.app_no_answer))
                answer = prepared.poll(POLL_MS, TimeUnit.MILLISECONDS)
            }
            if (answer == null) throw IOException("stopped")
            answer.getString(Link.KEY_ERROR)?.let { throw IOException(it) }
            return answer.getString(Link.KEY_EXCLUDED).orEmpty()
        } finally {
            preparing = false
        }
    }

    private fun run() {
        var failure = ""
        var tun: ParcelFileDescriptor? = null
        try {
            setStatus("connecting")
            val dir = coreDir(this)
            copyGeo(dir)
            val excluded = prepareTunnel()
            tun = openTun(excluded)
            val core = startCore(dir)
            process = core
            // Without its TUN the core would run on while the phone's traffic
            // goes nowhere: end it, so the failure shows.
            val log = CoreLog(File(dir, "core.log"), File(dir, TAILNET_LOG)) { core.destroy() }
            Thread({ log.readAll(core) }, "bowel-core-log").start()
            sendDescriptor(File(dir, "tunfd.sock"), tun, core)
            waitForController(File(dir, "c.sock"), core)
            // Rules for apps: only from Android 10 does Android say which app
            // owns a connection. Before, the bridge offers no such rule.
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                ConnectionOwners(this, File(dir, ConnectionOwners.SOCKET)) { !stopping && core.isAlive }.start()
            }
            if (!stopping) setStatus("on")
            val code = core.waitFor()
            if (!stopping) failure = log.fatal ?: log.lastLines().ifEmpty { "core exited with $code" }
        } catch (e: Exception) {
            Log.e(TAG, "vpn failed", e)
            // Turned off while it started: no failure to show.
            if (!stopping) failure = e.message ?: e.toString()
            process?.destroyForcibly()
        } finally {
            tun?.close()
            process = null
            // A core that can't start would fail the same way after a restart.
            if (failure.isNotEmpty()) Wanted.set(this, false)
            setStatus(if (failure.isEmpty()) "off" else "error", failure)
            finish()
        }
    }

    private fun openTun(excluded: String): ParcelFileDescriptor {
        val builder = Builder()
            .setSession("Bowel")
            .setMtu(1500)
            .addAddress("198.18.0.1", 30)
            .addRoute("0.0.0.0", 0)
            // Anything inside the TUN: mihomo answers all of port 53 itself.
            .addDnsServer("198.18.0.2")
            .addDisallowedApplication(packageName)
        excludeChosenApps(builder, excluded)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) builder.setMetered(false)
        return builder.establish() ?: throw IOException(getString(R.string.vpn_permission_lost))
    }

    // The apps the user chose, which the main process keeps.
    private fun excludeChosenApps(builder: Builder, excluded: String) {
        val chosen = excluded.split(',')
        for (app in chosen.map { it.trim() }.filter { it.isNotEmpty() && it != packageName }.distinct()) {
            try {
                builder.addDisallowedApplication(app)
            } catch (_: PackageManager.NameNotFoundException) {
                // Uninstalled since it was chosen.
            }
        }
    }

    private fun startCore(dir: File): Process {
        val libs = applicationInfo.nativeLibraryDir
        return ProcessBuilder("$libs/liblauncher.so", dir.path, "$libs/libmihomo.so")
            .directory(dir)
            .redirectErrorStream(true)
            .start()
    }

    // The launcher listens once on a socket in the app's private folder.
    private fun sendDescriptor(path: File, tun: ParcelFileDescriptor, core: Process) {
        val deadline = System.currentTimeMillis() + DESCRIPTOR_TIMEOUT_MS
        while (true) {
            val socket = LocalSocket()
            try {
                socket.connect(LocalSocketAddress(path.path, LocalSocketAddress.Namespace.FILESYSTEM))
                socket.setFileDescriptorsForSend(arrayOf(tun.fileDescriptor))
                socket.outputStream.write(1)
                socket.outputStream.flush()
                // The launcher closes first, once it holds the descriptor.
                socket.inputStream.read()
                return
            } catch (e: IOException) {
                if (!core.isAlive || System.currentTimeMillis() > deadline) throw e
                Thread.sleep(POLL_MS)
            } finally {
                socket.close()
            }
        }
    }

    private fun waitForController(path: File, core: Process) {
        val deadline = System.currentTimeMillis() + CONTROLLER_TIMEOUT_MS
        while (!stopping) {
            if (!core.isAlive) return
            val socket = LocalSocket()
            try {
                socket.connect(LocalSocketAddress(path.path, LocalSocketAddress.Namespace.FILESYSTEM))
                return
            } catch (e: IOException) {
                if (System.currentTimeMillis() > deadline) throw IOException(getString(R.string.core_no_answer), e)
                Thread.sleep(POLL_MS)
            } finally {
                socket.close()
            }
        }
    }

    private fun copyGeo(dir: File) {
        for (name in listOf("GeoSite.dat", "GeoIP.dat")) {
            val target = File(dir, name)
            if (target.exists()) continue
            assets.open(name).use { from -> target.outputStream().use { from.copyTo(it) } }
        }
    }

    private fun showNotification() {
        val manager = getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(
            NotificationChannel(CHANNEL, getString(R.string.vpn_channel), NotificationManager.IMPORTANCE_LOW),
        )
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE,
        )
        val b = Notification.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.ic_stat_bowel)
            .setContentText(getString(R.string.vpn_running))
            .setContentIntent(open)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setShowWhen(false)
        synchronized(lock) {
            setModeActions(b)
            builder = b
            shownSpeed = ""
            try {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                    startForeground(NOTIFICATION_ID, b.build(), ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
                } else {
                    startForeground(NOTIFICATION_ID, b.build())
                }
            } catch (e: IllegalStateException) {
                // From Android 12 a restart in the background may be refused
                // the foreground (unless battery optimization is off for the
                // app). The VPN runs on: Android's own binding to an active
                // VPN keeps the process at a foreground service's priority.
                Log.w(TAG, "foreground refused", e)
                getSystemService(NotificationManager::class.java).notify(NOTIFICATION_ID, b.build())
            }
        }
    }

    /**
     * The notification's buttons: the next mode, then Disconnect; and the
     * mode now in its header. Under lock.
     */
    private fun setModeActions(b: Notification.Builder) {
        val icon = Icon.createWithResource(this, R.drawable.ic_stat_bowel)
        val disconnect = PendingIntent.getService(
            this, 0, Intent(this, BowelVpnService::class.java).setAction(ACTION_STOP), PendingIntent.FLAG_IMMUTABLE,
        )
        val actions = mutableListOf<Notification.Action>()
        val now = mode
        val next = now?.let(::nextMode)
        if (next != null) {
            val pick = PendingIntent.getService(
                this, 1,
                Intent(this, BowelVpnService::class.java).setAction(ACTION_MODE).putExtra(EXTRA_MODE, next),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
            )
            actions += Notification.Action.Builder(icon, getString(R.string.mode_switch, modeName(next)), pick).build()
        }
        actions += Notification.Action.Builder(icon, getString(R.string.vpn_disconnect), disconnect).build()
        b.setActions(*actions.toTypedArray())
        val header = listOfNotNull(now?.let(::modeName), if (lan) getString(R.string.lan_sharing) else null)
        b.setSubText(header.joinToString(" · ").ifEmpty { null })
    }

    private fun modeName(mode: String) = getString(
        when (mode) {
            "global" -> R.string.mode_global
            "direct" -> R.string.mode_direct
            else -> R.string.mode_rule
        },
    )

    private fun showMode(m: String?, shared: Boolean) {
        if (m.isNullOrEmpty()) return
        synchronized(lock) {
            if (m == mode && shared == lan) return
            mode = m
            lan = shared
            val b = builder ?: return
            setModeActions(b)
            getSystemService(NotificationManager::class.java).notify(NOTIFICATION_ID, b.build())
        }
    }

    // Back to the plain line, when the speeds stop coming.
    private fun clearSpeed() {
        synchronized(lock) {
            val b = builder ?: return
            if (shownSpeed.isEmpty()) return
            shownSpeed = ""
            b.setContentText(getString(R.string.vpn_running)).setStyle(null)
            getSystemService(NotificationManager::class.java).notify(NOTIFICATION_ID, b.build())
        }
    }

    /**
     * Puts the proxy and direct speeds in the notification, once a second
     * as the main process sends them, and not while the screen is off. Only
     * once the core runs, and only when they read differently.
     */
    private fun showSpeed(s: Speed) {
        if (stopping || !VpnState.on) return
        if (!getSystemService(PowerManager::class.java).isInteractive) return
        val proxy = getString(R.string.speed_proxy)
        val direct = getString(R.string.speed_direct)
        val short = "$proxy ↓${Speed.text(s.proxyDown)} · $direct ↓${Speed.text(s.directDown)}"
        val long = "$proxy  ↓${Speed.text(s.proxyDown)}  ↑${Speed.text(s.proxyUp)}\n" +
            "$direct  ↓${Speed.text(s.directDown)}  ↑${Speed.text(s.directUp)}"
        synchronized(lock) {
            val b = builder ?: return
            if (long == shownSpeed) return
            shownSpeed = long
            b.setContentText(short).setStyle(Notification.BigTextStyle().bigText(long))
            getSystemService(NotificationManager::class.java).notify(NOTIFICATION_ID, b.build())
        }
    }

    /**
     * Keeps the core's output for logcat, a file, and the error shown when it
     * dies. Its Tailscale lines also go to a file of their own, which the
     * bridge reads for the node's state: the core can't be asked for it. That
     * file is appended to, so the bridge may empty it.
     */
    private class CoreLog(file: File, tailnetFile: File, private val onFatal: () -> Unit) {
        private val writer = FileWriter(file, false)
        private val tailnet = run {
            tailnetFile.writeText("")
            FileWriter(tailnetFile, true)
        }
        private val last = ArrayDeque<String>()

        @Volatile
        var fatal: String? = null
            private set

        fun readAll(core: Process) {
            try {
                core.inputStream.bufferedReader().forEachLine(::add)
            } catch (_: IOException) {
                // Process.destroy closes the stream under this read.
            } finally {
                close()
            }
        }

        @Synchronized
        private fun add(line: String) {
            Log.i(TAG, line)
            writer.appendLine(line)
            writer.flush()
            if (TAILSCALE in line) {
                tailnet.appendLine(line)
                tailnet.flush()
            }
            last.addLast(line)
            if (last.size > ERROR_LINES) last.removeFirst()
            if (fatal == null && TUN_FAILED in line) {
                fatal = line
                onFatal()
            }
        }

        @Synchronized
        fun lastLines() = last.joinToString("\n")

        @Synchronized
        private fun close() {
            writer.close()
            tailnet.close()
        }
    }

    companion object {
        const val ACTION_START = "com.oboo.bowel.START"
        const val ACTION_STOP = "com.oboo.bowel.STOP"
        const val ACTION_MODE = "com.oboo.bowel.MODE"
        const val EXTRA_MODE = "mode"

        /** Rules, then Global, then Direct, then Rules again: the notification's button. */
        fun nextMode(mode: String) = when (mode) {
            "rule" -> "global"
            "global" -> "direct"
            "direct" -> "rule"
            else -> null
        }

        private const val TAG = "bowel-core"
        private const val CHANNEL = "vpn"
        private const val NOTIFICATION_ID = 1
        private const val ERROR_LINES = 5
        private const val TUN_FAILED = "Start TUN listening error"
        private const val TAILSCALE = "[Tailscale]"
        private const val TAILNET_LOG = "tailnet.log"
        private const val POLL_MS = 100L
        private const val DESCRIPTOR_TIMEOUT_MS = 10_000L
        private const val CONTROLLER_TIMEOUT_MS = 30_000L
        private const val STOP_TIMEOUT_SECONDS = 3L

        // A cold start of the main process loads Flutter's host and Go.
        private const val PREPARE_TIMEOUT_MS = 60_000L
    }
}

/**
 * The VPN's status in ":vpn", which the tile reads: it shares the process
 * with the service, and so needs neither the main process nor Go.
 */
internal object VpnState {
    @Volatile
    var status = "off"
        private set

    @Volatile
    var error = ""
        private set

    /** Called on any thread when the status changes. */
    @Volatile
    var onChange: (() -> Unit)? = null

    val active get() = status == "on" || status == "connecting"

    val on get() = status == "on"

    fun set(status: String, error: String) {
        this.status = status
        this.error = error
        onChange?.invoke()
    }
}
