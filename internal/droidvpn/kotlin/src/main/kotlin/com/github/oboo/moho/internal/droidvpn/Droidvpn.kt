package com.github.oboo.moho.internal.droidvpn

import android.app.Activity
import android.app.ActivityManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.ActivityNotFoundException
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.drawable.Icon
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.ParcelFileDescriptor
import android.os.PowerManager
import android.provider.Settings
import android.util.Log
import dev.mygo.*
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.IOException
import java.text.Collator
import java.util.concurrent.CompletableFuture
import java.util.concurrent.TimeUnit

// Android's side of taking the device over: VpnService gives the core its TUN
// descriptor. The flow is the Flutter app's (BowelVpnService.kt), in the app's
// own process, where Go runs the core as a child. What the system asks of the
// VPN with no window open (the tile, always-on, a restart, the phone's start)
// starts Go with none (HostImpl.startHeadless) and goes to it as an event.

private const val TAG = "droidvpn"

fun makeVPN(): VPN = AndroidVPN()

// The VPN's notification (the speeds, the mode, Disconnect) shows only with
// the permission from Android 13 on, which the Flutter app asked for as its
// VPN started: so here. Only with a window to ask in; the system itself
// stops asking after two noes, and the VPN runs either way.
private fun askForNotifications() {
    val a = Native.activity ?: return
    if (Build.VERSION.SDK_INT < 33) return
    val perm = android.Manifest.permission.POST_NOTIFICATIONS
    if (a.checkSelfPermission(perm) == PackageManager.PERMISSION_GRANTED) return
    a.runOnUiThread {
        try {
            a.requestPermissions(arrayOf(perm), 0x6d7b)
        } catch (e: Exception) {
            Log.w(TAG, "asking for notifications", e)
        }
    }
}

private class AndroidVPN : VPN {
    override fun libDir(): String = Native.context.applicationInfo.nativeLibraryDir

    override fun prepare(): Boolean {
        if (VpnService.prepare(Native.context) == null) return true
        val answer = CompletableFuture<Boolean>()
        PrepareActivity.pending = answer
        val start = Intent(Native.context, PrepareActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        val window = Native.activity
        (window ?: Native.context).startActivity(start)
        // Go waits holding its apply. With no window Android may block the
        // start silently (background activity starts, Android 10+): then
        // nobody answers, and a minute is long enough to say so.
        return try {
            answer.get(if (window != null) 5L * 60 else 60L, TimeUnit.SECONDS)
        } finally {
            if (PrepareActivity.pending === answer) PrepareActivity.pending = null
        }
    }

    override fun open(o: Options): Long {
        if (VpnService.prepare(Native.context) != null) throw IOException("the app may not be the VPN: ask first (Prepare)")
        askForNotifications()
        // A service just shut is still alive till its onDestroy, which closes
        // its device: a start that reached it now would have its new device
        // closed under the core. Wait for it to go first.
        val deadline = System.currentTimeMillis() + 3000
        while (TunService.instance?.stopping == true && System.currentTimeMillis() < deadline) Thread.sleep(20)
        val opened = CompletableFuture<ParcelFileDescriptor>()
        val r = Request(o, opened)
        TunService.request = r
        try {
            val start = Intent(Native.context, TunService::class.java)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) Native.context.startForegroundService(start) else Native.context.startService(start)
            val tun = opened.get(20, TimeUnit.SECONDS)
            // The service keeps its own; Go gets a copy, its to close.
            return tun.dup().detachFd().toLong()
        } catch (e: Exception) {
            // Go has given up on this device: one that comes up late would
            // route everything to nothing that reads it.
            opened.thenAccept { late ->
                Handler(Looper.getMainLooper()).post {
                    val s = TunService.running
                    if (s != null && s.tun === late) s.shut() else late.close()
                }
            }
            throw e
        } finally {
            if (TunService.request === r) TunService.request = null
        }
    }

    override fun shut() {
        TunService.running?.shut() ?: TunService.instance?.shut()
    }

    override fun up(): Boolean = TunService.running?.tun != null

    override fun onEvent(f: (String) -> Unit): AutoCloseable {
        Events.listen(f)
        return NativeCloser { Events.listen(null) }
    }

    override fun setWanted(on: Boolean, boot: Boolean) = Wanted.set(Native.context, on, boot)

    override fun alwaysOn(): Boolean = TunService.running?.let { Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && it.isAlwaysOn } ?: false

    override fun notify(s: Status) {
        TunService.status = s
        TunService.instance?.showStatus()
    }

    override fun setHideFromRecents(on: Boolean) {
        val am = Native.context.getSystemService(ActivityManager::class.java)
        for (t in am.appTasks) {
            try { t.setExcludeFromRecents(on) } catch (_: Exception) {}
        }
    }

    // The apps on the phone's launcher and on the TV's: many TV apps (YouTube,
    // Netflix) have only a leanback launcher entry.
    override fun apps(): List<App> {
        val pm = Native.context.packageManager
        val own = Native.context.packageName
        val collator = Collator.getInstance()
        return listOf(Intent.CATEGORY_LAUNCHER, Intent.CATEGORY_LEANBACK_LAUNCHER)
            .flatMap { pm.queryIntentActivities(Intent(Intent.ACTION_MAIN).addCategory(it), 0) }
            .map { it.activityInfo.applicationInfo }
            .filter { it.packageName != own }
            .distinctBy { it.packageName }
            .map { App(it.packageName, it.loadLabel(pm).toString()) }
            .sortedWith(compareBy(collator) { it.name })
    }

    override fun appIcon(pkg: String, size: Long): ByteArray = try {
        // An adaptive icon draws itself in the launcher's shape.
        val icon = Native.context.packageManager.getApplicationIcon(pkg)
        val px = size.toInt()
        val bmp = Bitmap.createBitmap(px, px, Bitmap.Config.ARGB_8888)
        icon.setBounds(0, 0, px, px)
        icon.draw(Canvas(bmp))
        val out = ByteArrayOutputStream()
        bmp.compress(Bitmap.CompressFormat.PNG, 100, out)
        bmp.recycle()
        out.toByteArray()
    } catch (e: Exception) {
        Log.w(TAG, "icon of $pkg: $e")
        ByteArray(0)
    }

    override fun canSee(pkg: String): Boolean = try {
        Native.context.packageManager.getPackageInfo(pkg, 0)
        true
    } catch (_: PackageManager.NameNotFoundException) {
        false
    }

    override fun keepAlive(): KeepAlive {
        val c = Native.context
        val power = c.getSystemService(PowerManager::class.java)
        return KeepAlive(
            batteryExempt = power.isIgnoringBatteryOptimizations(c.packageName),
            alwaysOn = alwaysOn(),
            autostart = AutostartScreens.forVendor(Build.MANUFACTURER).isNotEmpty(),
            vendor = Build.MANUFACTURER.lowercase(),
        )
    }

    override fun openKeepAlive(screen: String): Boolean {
        val c: Context = Native.activity ?: Native.context
        val pkg = Uri.parse("package:${c.packageName}")
        fun start(i: Intent): Boolean = try {
            if (c !is Activity) i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            c.startActivity(i)
            true
        } catch (_: ActivityNotFoundException) {
            false
        } catch (_: SecurityException) {
            false
        }
        val details = { start(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, pkg)) }
        return when (screen) {
            // The system's own dialog asks once for this app; some phones
            // leave it out, and then the list of all apps, then this app's
            // page, is where it is changed by hand.
            "battery" -> @Suppress("BatteryLife") start(Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, pkg)) ||
                start(Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)) || details()
            // Started blindly rather than looked up: from Android 11
            // resolveActivity sees only what <queries> names, and an
            // explicit component needs no visibility.
            "autostart" -> AutostartScreens.forVendor(Build.MANUFACTURER).any { (p, cls) ->
                start(Intent().setComponent(ComponentName(p, cls)))
            } || details()
            "vpn" -> start(Intent(Settings.ACTION_VPN_SETTINGS))
            else -> details()
        }
    }
}

/** What the system's side asks of Go, kept until Go listens. */
internal object Events {
    private val pending = mutableListOf<String>()
    private var listener: ((String) -> Unit)? = null

    @Synchronized fun listen(f: ((String) -> Unit)?) {
        listener = f
        if (f != null) {
            val queued = pending.toList()
            pending.clear()
            queued.forEach(f)
        }
    }

    /** Whether Go listens: the app runs. */
    val live: Boolean @Synchronized get() = listener != null

    @Synchronized fun emit(event: String) {
        val f = listener
        if (f != null) f(event) else pending += event
    }
}

/**
 * Whether the user wants the VPN on: set while it is, cleared when the user
 * turns it off, Android hands the VPN to another app, or it fails. Being
 * killed, an update or a shutdown leaves it, and that is what brings the VPN
 * back (START_STICKY, BootReceiver). The Flutter app's file, so that the
 * update from it brings the VPN back too. A file, unlike SharedPreferences,
 * is read fresh by every process.
 */
internal object Wanted {
    private fun file(c: Context) = File(c.noBackupFilesDir, "vpn.wanted")
    private fun noBoot(c: Context) = File(c.noBackupFilesDir, "vpn.noboot")

    fun get(c: Context) = file(c).exists()

    /** Whether the phone's start brings it back too. */
    fun onBoot(c: Context) = get(c) && !noBoot(c).exists()

    fun set(c: Context, on: Boolean, boot: Boolean = true) {
        try {
            if (on) file(c).writeText("1") else file(c).delete()
            if (boot) noBoot(c).delete() else noBoot(c).writeText("1")
        } catch (e: IOException) {
            Log.w(TAG, "wanted", e)
        }
    }
}

/** Starts the VPN with no window: the service starts Go, which brings it up. */
internal fun startHeadless(c: Context): Boolean {
    if (VpnService.prepare(c) != null) return false // the consent needs the app's window
    val i = Intent(c, TunService::class.java).setAction(TunService.ACTION_START)
    try {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) c.startForegroundService(i) else c.startService(i)
    } catch (e: Exception) {
        // From Android 12 a start in the background may be refused.
        Log.w(TAG, "start refused", e)
        return false
    }
    return true
}

class Request(val o: Options, val opened: CompletableFuture<ParcelFileDescriptor>)

/** Asks the system's VPN consent, with nothing of its own to show. */
class PrepareActivity : Activity() {
    companion object {
        @Volatile var pending: CompletableFuture<Boolean>? = null
    }

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        // Made again (a rotation): the dialog asked before still answers,
        // to this one's onActivityResult.
        if (state != null) return
        val ask = VpnService.prepare(this)
        if (ask == null) {
            finishWith(true)
            return
        }
        try {
            startActivityForResult(ask, 1)
        } catch (e: Exception) {
            // Some TVs' and vendors' builds leave the system's dialog out
            // (com.android.vpndialogs): no way to ask, so not given.
            Log.w(TAG, "no VPN dialog", e)
            finishWith(false)
        }
    }

    @Deprecated("startActivityForResult is all a VpnService consent has")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        finishWith(resultCode == RESULT_OK)
    }

    private fun finishWith(ok: Boolean) {
        pending?.complete(ok)
        pending = null
        finish()
    }
}

class TunService : VpnService() {
    companion object {
        @Volatile var request: Request? = null
        @Volatile var running: TunService? = null
        /** The service from onCreate to onDestroy. */
        @Volatile var instance: TunService? = null
        /** What the notification says, as Go last said it. */
        @Volatile var status: Status? = null
        /** Told when the VPN goes up or down: the tile. */
        @Volatile var onChange: (() -> Unit)? = null

        const val ACTION_START = "com.github.oboo.moho.vpn.START"
        const val ACTION_STOP = "com.github.oboo.moho.vpn.STOP"
        const val ACTION_MODE = "com.github.oboo.moho.vpn.MODE"
        const val EXTRA_MODE = "mode"
        private const val CHANNEL = "vpn"
        private const val NOTIFICATION_ID = 1
        /** How long a start with no window waits for Go to bring the VPN up. */
        private const val HEADLESS_WAIT = 60_000L
    }

    @Volatile var tun: ParcelFileDescriptor? = null
    /** shut was called: the service is on its way to onDestroy. */
    @Volatile var stopping = false
    private var title = ""
    private var shown = ""
    private val main = Handler(Looper.getMainLooper())
    private val giveUp = Runnable { if (tun == null && request == null) shut() }

    override fun onCreate() {
        super.onCreate()
        instance = this
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                // Go turns its takeover off, which shuts this; with no Go,
                // there is no core either.
                Wanted.set(this, false, !File(noBackupFilesDir, "vpn.noboot").exists())
                if (Events.live) Events.emit("off") else shut()
                return START_NOT_STICKY
            }
            ACTION_MODE -> {
                intent.getStringExtra(EXTRA_MODE)?.let { Events.emit("mode:$it") }
                return if (tun != null) START_STICKY else START_NOT_STICKY
            }
        }
        val r = request
        if (r == null) {
            // Not the app's own start: the tile or the phone's start
            // (ACTION_START), the system's always-on VPN (its action, or no
            // intent), or a restart after the process was killed (no intent).
            // Only what the user wants on comes back; always-on is the user's
            // wish too.
            val alwaysOn = intent?.action == SERVICE_INTERFACE
            if (tun != null) return START_STICKY
            if (!alwaysOn && intent?.action != ACTION_START && !Wanted.get(this)) {
                stopSelf()
                return START_NOT_STICKY
            }
            foreground(title.ifEmpty { applicationInfo.loadLabel(packageManager).toString() })
            Events.emit("on")
            HostImpl.startHeadless(applicationContext)
            main.removeCallbacks(giveUp)
            main.postDelayed(giveUp, HEADLESS_WAIT)
            return START_STICKY
        }
        request = null
        stopping = false
        main.removeCallbacks(giveUp)
        try {
            title = r.o.session
            foreground(r.o.session)
            tun?.close()
            val b = Builder()
                .setSession(r.o.session)
                .setMtu(if (r.o.mtu > 0) r.o.mtu else 1500)
                .addAddress("198.18.0.1", 30)
                .addRoute("0.0.0.0", 0)
                .addDnsServer("198.18.0.2")
                .addDisallowedApplication(packageName)
            for (p in r.o.excluded) {
                try { b.addDisallowedApplication(p) } catch (_: PackageManager.NameNotFoundException) {}
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) b.setMetered(false)
            val t = b.establish() ?: throw IOException("the system took the VPN permission back")
            tun = t
            running = this
            val owners = r.o.ownerSocket
            if (owners.isNotEmpty() && Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                ConnectionOwners(this, File(owners)) { running === this && tun === t }.start()
            }
            r.opened.complete(t)
            onChange?.invoke()
        } catch (e: Exception) {
            r.opened.completeExceptionally(e)
            shut()
        }
        // Killed with the VPN up, the system starts the service again, which
        // starts Go, which brings it back (Wanted).
        return START_STICKY
    }

    override fun onRevoke() {
        // The user turned it off in the system's settings, or another app
        // took the VPN: off, and not back on its own.
        Wanted.set(this, false, !File(noBackupFilesDir, "vpn.noboot").exists())
        Events.emit("revoked")
        shut()
    }

    override fun onDestroy() {
        main.removeCallbacks(giveUp)
        tun?.close()
        tun = null
        if (running === this) running = null
        if (instance === this) instance = null
        onChange?.invoke()
        super.onDestroy()
    }

    fun shut() {
        stopping = true
        main.removeCallbacks(giveUp)
        tun?.close()
        tun = null
        if (running === this) running = null
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf()
        onChange?.invoke()
    }

    private fun icon(): Int {
        val id = resources.getIdentifier("ic_stat_bowel", "drawable", packageName)
        return if (id != 0) id else android.R.drawable.ic_lock_lock
    }

    private fun build(): Notification {
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(CHANNEL, "VPN", NotificationManager.IMPORTANCE_LOW))
        val open = packageManager.getLaunchIntentForPackage(packageName)
        val tap = open?.let { PendingIntent.getActivity(this, 0, it, PendingIntent.FLAG_IMMUTABLE) }
        val b = Notification.Builder(this, CHANNEL)
            .setSmallIcon(icon())
            .setContentTitle(title)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setShowWhen(false)
            .setContentIntent(tap)
        val s = status ?: return b.build()
        if (s.text.isNotEmpty()) b.setContentText(s.text)
        if (s.big.isNotEmpty()) b.setStyle(Notification.BigTextStyle().bigText(s.big))
        if (s.subText.isNotEmpty()) b.setSubText(s.subText)
        val ic = Icon.createWithResource(this, icon())
        val actions = mutableListOf<Notification.Action>()
        if (s.nextMode.isNotEmpty()) {
            val pick = PendingIntent.getService(
                this, 1,
                Intent(this, TunService::class.java).setAction(ACTION_MODE).putExtra(EXTRA_MODE, s.nextMode),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
            )
            actions += Notification.Action.Builder(ic, s.nextLabel, pick).build()
        }
        if (s.stopLabel.isNotEmpty()) {
            val stop = PendingIntent.getService(
                this, 0, Intent(this, TunService::class.java).setAction(ACTION_STOP), PendingIntent.FLAG_IMMUTABLE,
            )
            actions += Notification.Action.Builder(ic, s.stopLabel, stop).build()
        }
        b.setActions(*actions.toTypedArray())
        return b.build()
    }

    /** Shows Go's latest status, when it reads differently and the screen is on. */
    fun showStatus() {
        if (stopping || tun == null) return
        if (!getSystemService(PowerManager::class.java).isInteractive) return
        val s = status ?: return
        val key = "$s"
        synchronized(this) {
            if (key == shown) return
            shown = key
        }
        getSystemService(NotificationManager::class.java).notify(NOTIFICATION_ID, build())
    }

    private fun foreground(title: String) {
        this.title = title
        shown = ""
        val n = build()
        try {
            if (Build.VERSION.SDK_INT >= 34) startForeground(NOTIFICATION_ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
            else startForeground(NOTIFICATION_ID, n)
        } catch (e: IllegalStateException) {
            // From Android 12 a restart in the background may be refused the
            // foreground (unless battery optimization is off for the app). The
            // VPN runs on: Android's binding to an active VPN keeps the
            // process at a foreground service's priority.
            Log.w(TAG, "foreground refused", e)
            getSystemService(NotificationManager::class.java).notify(NOTIFICATION_ID, n)
        }
    }
}

/**
 * The autostart or background-management screens of the phones that stop
 * apps on their own, by manufacturer, most recent build first. Sub-brands
 * share their parent's screens: Redmi and POCO are MIUI or HyperOS, Honor's
 * older builds are EMUI, OnePlus and realme are ColorOS, iQOO is vivo.
 */
internal object AutostartScreens {
    private val xiaomi = listOf(
        "com.miui.securitycenter" to "com.miui.permcenter.autostart.AutoStartManagementActivity",
    )
    private val huawei = listOf(
        "com.huawei.systemmanager" to "com.huawei.systemmanager.startupmgr.ui.StartupNormalAppListActivity",
        "com.huawei.systemmanager" to "com.huawei.systemmanager.optimize.process.ProtectActivity",
    )
    private val oppo = listOf(
        "com.coloros.safecenter" to "com.coloros.safecenter.permission.startup.StartupAppListActivity",
        "com.coloros.safecenter" to "com.coloros.safecenter.startupapp.StartupAppListActivity",
        "com.oplus.safecenter" to "com.oplus.safecenter.permission.startup.StartupAppListActivity",
        "com.oppo.safe" to "com.oppo.safe.permission.startup.StartupAppListActivity",
    )
    private val vivo = listOf(
        "com.vivo.permissionmanager" to "com.vivo.permissionmanager.activity.BgStartUpManagerActivity",
        "com.iqoo.secure" to "com.iqoo.secure.ui.phoneoptimize.BgStartUpManager",
    )
    private val samsung = listOf(
        "com.samsung.android.lool" to "com.samsung.android.sm.ui.battery.BatteryActivity",
    )
    private val meizu = listOf(
        "com.meizu.safe" to "com.meizu.safe.permission.SmartBGActivity",
    )

    /** The screens to try, in order, for Build.MANUFACTURER; none for a phone that has none known. */
    fun forVendor(manufacturer: String): List<Pair<String, String>> = when (manufacturer.trim().lowercase()) {
        "xiaomi", "redmi", "poco" -> xiaomi
        "huawei", "honor" -> huawei
        "oppo", "oneplus", "realme" -> oppo
        "vivo", "iqoo" -> vivo
        "samsung" -> samsung
        "meizu" -> meizu
        else -> emptyList()
    }
}
