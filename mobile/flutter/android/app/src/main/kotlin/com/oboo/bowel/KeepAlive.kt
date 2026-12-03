package com.oboo.bowel

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.ComponentName
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.PowerManager
import android.provider.Settings
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel

/**
 * 后台保活, the settings page that keeps the VPN from being stopped in the
 * background: Android's battery optimization, and the autostart or
 * background manager many phones (MIUI, ColorOS, EMUI and the like) add on
 * top, which stops an app whatever Android allows it.
 */
object KeepAlive {
    fun handle(activity: Activity, call: MethodCall, result: MethodChannel.Result) {
        when (call.method) {
            "status" -> result.success(status(activity))
            "requestBatteryExempt" -> result.success(requestBatteryExempt(activity))
            "openAutostart" -> result.success(openAutostart(activity))
            "openAppDetails" -> result.success(openAppDetails(activity))
            else -> result.notImplemented()
        }
    }

    private fun status(activity: Activity): Map<String, Any?> {
        val power = activity.getSystemService(Activity.POWER_SERVICE) as PowerManager
        return mapOf(
            "batteryExempt" to power.isIgnoringBatteryOptimizations(activity.packageName),
            // Known only while the VPN runs: VpnService says it of itself.
            "alwaysOn" to Core.alwaysOn,
            "autostart" to AutostartScreens.forVendor(Build.MANUFACTURER).isNotEmpty(),
            "vendor" to Build.MANUFACTURER.lowercase(),
        )
    }

    // The system's own dialog asks once for this app; some phones leave it
    // out, and then the list of all apps, then this app's page, is where it
    // is changed by hand.
    @android.annotation.SuppressLint("BatteryLife") // a VPN is what the exemption is for
    private fun requestBatteryExempt(activity: Activity): Boolean {
        val pkg = Uri.parse("package:${activity.packageName}")
        return start(activity, Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, pkg)) ||
            start(activity, Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)) ||
            openAppDetails(activity)
    }

    // The vendor's screens are started blindly rather than looked up first:
    // from Android 11 resolveActivity sees only the packages the manifest's
    // <queries> name, and a security center without a launcher icon would
    // look absent when it is there. Starting an explicit component needs no
    // visibility, and one that isn't there, or isn't exported on this
    // build, throws, so the next is tried. Which vendor is which comes from
    // Build.MANUFACTURER alone (AutostartScreens).
    private fun openAutostart(activity: Activity): Boolean {
        for ((pkg, cls) in AutostartScreens.forVendor(Build.MANUFACTURER)) {
            if (start(activity, Intent().setComponent(ComponentName(pkg, cls)))) return true
        }
        return openAppDetails(activity)
    }

    private fun openAppDetails(activity: Activity): Boolean =
        start(activity, Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:${activity.packageName}")))

    private fun start(activity: Activity, intent: Intent): Boolean = try {
        activity.startActivity(intent)
        true
    } catch (_: ActivityNotFoundException) {
        false
    } catch (_: SecurityException) {
        false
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
