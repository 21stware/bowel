package com.oboo.bowel

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.net.VpnService
import android.util.Log

/**
 * Brings the VPN back after the phone restarts or bowel is updated, both of
 * which end it without the user turning it off (Wanted). The user can turn
 * this off in 后台保活 (restoreOnBoot). It runs in ":vpn", where the service
 * starts.
 */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED && intent.action != Intent.ACTION_MY_PACKAGE_REPLACED) return
        if (!Wanted.get(context)) return
        // Read fresh: after a restart or an update this process has just started.
        if (context.getSharedPreferences("bowel", Context.MODE_PRIVATE).getString(PREF_RESTORE, null) == "0") return
        // Another VPN app was set up since: only the app can ask again.
        if (VpnService.prepare(context) != null) {
            Wanted.set(context, false)
            return
        }
        try {
            // Both broadcasts may start a foreground service from the background.
            context.startForegroundService(Intent(context, BowelVpnService::class.java).setAction(BowelVpnService.ACTION_START))
        } catch (e: IllegalStateException) {
            Log.w("bowel-boot", "start refused", e)
        }
    }

    private companion object {
        const val PREF_RESTORE = "restoreOnBoot"
    }
}
