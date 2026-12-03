package com.oboo.bowel

import android.content.Context
import android.os.Bundle
import java.io.File

/**
 * What passes between the app's two processes. The VPN, its tile and its
 * boot receiver run in ":vpn", a small process with no Flutter and no Go
 * bridge: when the system needs memory, or a phone's cleaner clears the app,
 * it is the large main process that goes, and the phone's traffic keeps
 * flowing. The two talk through Messengers over BridgeService, which lives in
 * the main process and which the VPN stays bound to while it runs.
 */
internal object Link {
    /** :vpn → main: the VPN's status. Carries replyTo, the VPN's own Messenger. */
    const val STATUS = 1

    /** :vpn → main: write the tunnel's config now. Answered with PREPARED. */
    const val PREPARE = 2

    /** main → :vpn: the config is written, or why not; and which apps skip the VPN. */
    const val PREPARED = 3

    /** main → :vpn: the latest speeds for the notification. */
    const val SPEED = 4

    /** main → :vpn: the mode the core runs in now, whenever it changes. */
    const val MODE = 5

    /** :vpn → main: the user picked a mode in the notification. */
    const val SET_MODE = 6

    const val KEY_STATUS = "status"
    const val KEY_ERROR = "error"
    const val KEY_ALWAYS_ON = "alwaysOn"
    const val KEY_EXCLUDED = "excluded"
    const val KEY_MODE = "mode"
    const val KEY_LAN = "lan"
    const val KEY_PROXY_DOWN = "proxyDown"
    const val KEY_PROXY_UP = "proxyUp"
    const val KEY_DIRECT_DOWN = "directDown"
    const val KEY_DIRECT_UP = "directUp"

    /** alwaysOn as a Bundle holds it: absent when Android can't say. */
    fun status(status: String, error: String, alwaysOn: Boolean?) = Bundle().apply {
        putString(KEY_STATUS, status)
        putString(KEY_ERROR, error)
        if (alwaysOn != null) putBoolean(KEY_ALWAYS_ON, alwaysOn)
    }

    fun speed(s: Speed) = Bundle().apply {
        putLong(KEY_PROXY_DOWN, s.proxyDown)
        putLong(KEY_PROXY_UP, s.proxyUp)
        putLong(KEY_DIRECT_DOWN, s.directDown)
        putLong(KEY_DIRECT_UP, s.directUp)
    }

    /** The mode, and whether the proxy is shared with the LAN (lan; SET_MODE has none). */
    fun mode(mode: String, lan: Boolean = false) = Bundle().apply {
        putString(KEY_MODE, mode)
        putBoolean(KEY_LAN, lan)
    }

    fun speedOf(b: Bundle) = Speed(
        b.getLong(KEY_PROXY_DOWN), b.getLong(KEY_PROXY_UP), b.getLong(KEY_DIRECT_DOWN), b.getLong(KEY_DIRECT_UP),
    )
}

/** Where the core and its files live, the same folder for both processes. */
internal fun coreDir(context: Context): File = File(context.filesDir, "core").apply { mkdirs() }

/**
 * Whether the user wants the VPN on: set when it is turned on, cleared only
 * when the user turns it off, Android hands the VPN to another app, or it
 * fails to start. Being killed, an update or a shutdown leaves it set, and
 * that is what brings the VPN back afterwards (START_STICKY, BootReceiver).
 * A file, as SharedPreferences are cached per process.
 */
internal object Wanted {
    private fun file(context: Context) = File(context.noBackupFilesDir, "vpn.wanted")

    fun get(context: Context) = file(context).exists()

    fun set(context: Context, on: Boolean) {
        val f = file(context)
        if (on) f.writeText("1") else f.delete()
    }
}
