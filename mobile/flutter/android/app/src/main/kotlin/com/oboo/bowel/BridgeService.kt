package com.oboo.bowel

import android.app.Service
import android.content.Intent
import android.os.Bundle
import android.os.DeadObjectException
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.Message
import android.os.Messenger
import android.os.PowerManager
import android.os.RemoteException
import android.util.Log
import bridge.Bridge
import org.json.JSONObject
import java.util.concurrent.Executors

/**
 * The main process's end of Link: the VPN in ":vpn" binds here while it
 * runs. Being bound keeps this process, and the bridge's ticks and automatic
 * updates, at the VPN's priority, and Android starts it again if it is killed
 * all the same; the VPN itself goes on either way.
 */
class BridgeService : Service() {
    // One at a time and in order: a status after the PREPARE it follows. Off
    // the main thread, as the bridge writes files.
    private val work = Executors.newSingleThreadExecutor()
    private val messenger = Messenger(Handler(Looper.getMainLooper()) { msg -> receive(msg); true })

    override fun onBind(intent: Intent): IBinder = messenger.binder

    private fun receive(msg: Message) {
        val from = msg.replyTo ?: return
        val data = Bundle(msg.data)
        when (msg.what) {
            Link.STATUS -> work.execute {
                Core.start(this)
                VpnLink.attach(this, from)
                VpnLink.status(
                    from,
                    data.getString(Link.KEY_STATUS).orEmpty(),
                    data.getString(Link.KEY_ERROR).orEmpty(),
                    if (data.containsKey(Link.KEY_ALWAYS_ON)) data.getBoolean(Link.KEY_ALWAYS_ON) else null,
                )
            }
            Link.SET_MODE -> work.execute {
                val mode = data.getString(Link.KEY_MODE).orEmpty()
                try {
                    Core.start(this)
                    Bridge.call("setMode", JSONObject().put("mode", mode).toString())
                } catch (e: Exception) {
                    // The view the bridge pushes keeps the notification on the
                    // mode the core really runs in.
                    Log.w("bowel-link", "setMode $mode: ${e.message}")
                }
            }
            Link.PREPARE -> work.execute {
                VpnLink.attach(this, from)
                val answer = Bundle()
                try {
                    // Before the status: the tile, the boot receiver or
                    // Android itself can start the VPN with no activity
                    // having started the bridge.
                    Core.start(this)
                    Bridge.call("prepareTunnel", "")
                } catch (e: Exception) {
                    answer.putString(Link.KEY_ERROR, e.message ?: e.toString())
                }
                answer.putString(Link.KEY_EXCLUDED, Core.prefs(this).getString(PREF_EXCLUDED, null).orEmpty())
                VpnLink.send(from, Link.PREPARED, answer)
            }
        }
    }

    private companion object {
        const val PREF_EXCLUDED = "vpnExcluded"
    }
}

/**
 * The main process's view of the VPN: its status goes to the bridge as
 * before, and the bridge's speeds go back for the notification.
 */
internal object VpnLink {
    private const val TAG = "bowel-link"

    @Volatile
    private var vpn: Messenger? = null

    /** Takes the VPN's Messenger, and watches its process for an end without a word. */
    fun attach(service: Service, m: Messenger) {
        synchronized(this) {
            if (vpn?.binder == m.binder) return
            vpn = m
        }
        val power = service.getSystemService(PowerManager::class.java)
        Core.onSpeed = { s ->
            // Nobody sees the notification with the screen off.
            if (Core.vpnOn && power.isInteractive) send(m, Link.SPEED, Link.speed(s))
        }
        Core.onMode = { mode -> send(m, Link.MODE, Link.mode(mode, Core.lan)) }
        // A VPN just bound learns the mode now; the bridge reports changes.
        if (Core.mode == null) {
            try {
                Core.readMode(Bridge.call("view", ""))
            } catch (e: Exception) {
                Log.w(TAG, "view: ${e.message}")
            }
        }
        Core.mode?.let { send(m, Link.MODE, Link.mode(it, Core.lan)) }
        try {
            m.binder.linkToDeath({ lost(m) }, 0)
        } catch (_: RemoteException) {
            lost(m)
        }
    }

    fun status(from: Messenger, status: String, error: String, alwaysOn: Boolean?) {
        if (vpn?.binder != from.binder) return
        Core.alwaysOn = alwaysOn
        Core.setStatus(status, error)
    }

    // The VPN's process died: killed, as it said nothing. A START_STICKY
    // restart says "connecting" again on its own.
    private fun lost(m: Messenger) {
        synchronized(this) {
            if (vpn?.binder != m.binder) return
            vpn = null
        }
        Core.onSpeed = null
        Core.onMode = null
        Core.alwaysOn = null
        if (Core.vpnActive) Core.setStatus("off")
    }

    fun send(to: Messenger, what: Int, data: Bundle) {
        try {
            to.send(Message.obtain(null, what).apply { this.data = data })
        } catch (_: DeadObjectException) {
            lost(to)
        } catch (e: RemoteException) {
            Log.w(TAG, "send $what: ${e.message}")
        }
    }
}
