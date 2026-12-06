package com.oboo.bowel

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import android.net.wifi.WifiInfo
import android.net.wifi.WifiManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import java.net.Inet4Address

/**
 * 附近的 Bowel on Android: this device announced as _bowel._tcp, and the
 * others found, through the system's NsdManager. Go can't do either here:
 * from Android 11 it can't list the interfaces. Go serves the offers on the
 * port it reports (mobile/bridge/nearby.go); this only says where.
 */
internal class Nearby(private val context: Context) {
    private val nsd = context.getSystemService(Context.NSD_SERVICE) as NsdManager
    private val main = Handler(Looper.getMainLooper())
    private var registered: NsdManager.RegistrationListener? = null

    fun handle(call: MethodCall, result: MethodChannel.Result) {
        when (call.method) {
            "deviceName" -> result.success(deviceName())
            "register" -> {
                register(
                    call.argument<Int>("port") ?: 0,
                    mapOf(
                        "id" to call.argument<String>("id").orEmpty(),
                        "name" to call.argument<String>("name").orEmpty(),
                        "kind" to call.argument<String>("kind").orEmpty(),
                        "ver" to call.argument<String>("ver").orEmpty(),
                    ),
                )
                result.success(null)
            }
            "unregister" -> {
                unregister()
                result.success(null)
            }
            "browse" -> browse((call.argument<Int>("ms") ?: 2500).toLong(), call.argument<String>("self").orEmpty(), result)
            "wifi" -> result.success(try { wifiName() } catch (_: Exception) { null })
            else -> result.notImplemented()
        }
    }

    /** The name the phone goes by: the one set in Settings › About, else its model. */
    private fun deviceName(): String {
        val set = Settings.Global.getString(context.contentResolver, Settings.Global.DEVICE_NAME)
        return set?.takeIf { it.isNotBlank() } ?: Build.MODEL
    }

    /** Announces this Bowel, in place of what was announced before. */
    private fun register(port: Int, txt: Map<String, String>) {
        unregister()
        if (port == 0 || txt["id"].isNullOrEmpty()) return
        val info = NsdServiceInfo().apply {
            serviceName = txt["id"]
            serviceType = SERVICE
            this.port = port
            txt.forEach { (k, v) -> setAttribute(k, v) }
        }
        val listener = object : NsdManager.RegistrationListener {
            override fun onServiceRegistered(info: NsdServiceInfo) {}
            override fun onRegistrationFailed(info: NsdServiceInfo, code: Int) {
                android.util.Log.w("bowel", "nearby: announce failed: $code")
            }
            override fun onServiceUnregistered(info: NsdServiceInfo) {}
            override fun onUnregistrationFailed(info: NsdServiceInfo, code: Int) {}
        }
        registered = listener
        try {
            nsd.registerService(info, NsdManager.PROTOCOL_DNS_SD, listener)
        } catch (e: Exception) {
            registered = null
            android.util.Log.w("bowel", "nearby: announce: $e")
        }
    }

    private fun unregister() {
        val listener = registered ?: return
        registered = null
        try {
            nsd.unregisterService(listener)
        } catch (_: Exception) {}
    }

    /**
     * The Bowels that answer within ms, but self: each resolved to its
     * address and TXT. Resolving goes one at a time, as NsdManager before
     * Android 14 takes only one at once.
     */
    private fun browse(ms: Long, self: String, result: MethodChannel.Result) {
        val found = LinkedHashMap<String, Map<String, String>>()
        val queue = ArrayDeque<NsdServiceInfo>()
        var resolving = false
        var done = false

        fun next() {
            if (done || resolving) return
            val info = queue.removeFirstOrNull() ?: return
            resolving = true
            @Suppress("DEPRECATION") // registerServiceInfoCallback is 34+
            nsd.resolveService(info, object : NsdManager.ResolveListener {
                override fun onResolveFailed(info: NsdServiceInfo, code: Int) {
                    main.post { resolving = false; next() }
                }
                override fun onServiceResolved(info: NsdServiceInfo) {
                    main.post {
                        resolving = false
                        val txt = info.attributes.mapValues { (_, v) -> v?.toString(Charsets.UTF_8).orEmpty() }
                        @Suppress("DEPRECATION") // hostAddresses is 34+
                        val host = info.host
                        val id = txt["id"].orEmpty()
                        if (host is Inet4Address && id.isNotEmpty() && id != self && !done) {
                            found[id] = txt + mapOf("addr" to "${host.hostAddress}:${info.port}")
                        }
                        next()
                    }
                }
            })
        }

        val listener = object : NsdManager.DiscoveryListener {
            override fun onDiscoveryStarted(type: String) {}
            override fun onDiscoveryStopped(type: String) {}
            override fun onStartDiscoveryFailed(type: String, code: Int) {}
            override fun onStopDiscoveryFailed(type: String, code: Int) {}
            override fun onServiceLost(info: NsdServiceInfo) {}
            override fun onServiceFound(info: NsdServiceInfo) {
                main.post {
                    if (info.serviceName == self || queue.any { it.serviceName == info.serviceName }) return@post
                    queue.addLast(info)
                    next()
                }
            }
        }
        try {
            nsd.discoverServices(SERVICE, NsdManager.PROTOCOL_DNS_SD, listener)
        } catch (e: Exception) {
            result.error("nearby", e.toString(), null)
            return
        }
        main.postDelayed({
            done = true
            try {
                nsd.stopServiceDiscovery(listener)
            } catch (_: Exception) {}
            result.success(found.values.toList())
        }, ms)
    }

    /** The Wi-Fi's name, null when not on Wi-Fi or Android won't say (no location access). */
    private fun wifiName(): String? {
        val cm = context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        var ssid: String? = null
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            for (n in cm.allNetworks) {
                val caps = cm.getNetworkCapabilities(n) ?: continue
                if (!caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) continue
                ssid = (caps.transportInfo as? WifiInfo)?.ssid
                if (ssid != null) break
            }
        }
        if (ssid == null) {
            val wifi = context.applicationContext.getSystemService(Context.WIFI_SERVICE) as WifiManager
            @Suppress("DEPRECATION")
            ssid = wifi.connectionInfo?.ssid
        }
        val s = ssid?.trim('"')
        return if (s.isNullOrBlank() || s == WifiManager.UNKNOWN_SSID.trim('"') || s == "<unknown ssid>") null else s
    }

    companion object {
        const val SERVICE = "_bowel._tcp"
    }
}
