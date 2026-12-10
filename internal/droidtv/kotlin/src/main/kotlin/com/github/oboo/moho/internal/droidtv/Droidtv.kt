package com.github.oboo.moho.internal.droidtv

import android.app.UiModeManager
import android.content.Context
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import dev.mygo.*
import java.net.Inet4Address

// What device the app runs on: a TV or not (as the Flutter app's
// MainActivity told its Dart side), and its address on the LAN.

fun makeDevice(): Device = AndroidDevice()

private class AndroidDevice : Device {
    override fun tv(): Boolean {
        val c = Native.context
        val ui = c.getSystemService(Context.UI_MODE_SERVICE) as UiModeManager
        return ui.currentModeType == Configuration.UI_MODE_TYPE_TELEVISION ||
            c.packageManager.hasSystemFeature(PackageManager.FEATURE_LEANBACK)
    }

    override fun dnsServers(): List<String> {
        val cm = Native.context.getSystemService(ConnectivityManager::class.java)
        val network = cm.activeNetwork ?: return emptyList()
        val caps = cm.getNetworkCapabilities(network) ?: return emptyList()
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) return emptyList()
        return cm.getLinkProperties(network)?.dnsServers?.mapNotNull { it.hostAddress }.orEmpty()
    }

    override fun lanAddress(): String {
        val cm = Native.context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        var best = ""
        var bestRank = Int.MAX_VALUE
        @Suppress("DEPRECATION")
        for (n in cm.allNetworks) {
            val caps = cm.getNetworkCapabilities(n) ?: continue
            if (caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) continue
            // Ethernet first, as a box's cable, then Wi-Fi.
            val rank = when {
                caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> 0
                caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> 2
                else -> continue
            }
            val lp = cm.getLinkProperties(n) ?: continue
            for (la in lp.linkAddresses) {
                val a = la.address as? Inet4Address ?: continue
                if (a.isLoopbackAddress || a.isLinkLocalAddress || a.isMulticastAddress) continue
                val r = rank + if (a.isSiteLocalAddress) 0 else 1
                if (r < bestRank) {
                    best = a.hostAddress ?: continue
                    bestRank = r
                }
            }
        }
        return best
    }
}
