package com.github.oboo.moho.internal.droidnsd

import android.content.Context
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import dev.mygo.*
import kotlinx.coroutines.suspendCancellableCoroutine
import java.net.Inet4Address
import kotlin.coroutines.resume

// 附近的 Bowel on Android: this device announced as _bowel._tcp and the
// others found, through the system's NsdManager, as the Flutter app's
// Nearby.kt did. Go serves the offers on the port it registers; this only
// says where.

private const val SERVICE = "_bowel._tcp"

fun makeNsd(): Nsd = AndroidNsd()

private class AndroidNsd : Nsd {
    private val nsd = Native.context.getSystemService(Context.NSD_SERVICE) as NsdManager
    private val main = Handler(Looper.getMainLooper())
    private var registered: NsdManager.RegistrationListener? = null

    override fun deviceName(): String {
        val set = Settings.Global.getString(Native.context.contentResolver, Settings.Global.DEVICE_NAME)
        return set?.takeIf { it.isNotBlank() } ?: Build.MODEL
    }

    override fun register(port: Long, id: String, name: String, kind: String, ver: String) {
        synchronized(this) {
            unregisterLocked()
            if (port == 0L || id.isEmpty()) return
            val info = NsdServiceInfo().apply {
                serviceName = id
                serviceType = SERVICE
                this.port = port.toInt()
                setAttribute("id", id)
                setAttribute("name", name)
                setAttribute("kind", kind)
                setAttribute("ver", ver)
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
    }

    override fun unregister() {
        synchronized(this) { unregisterLocked() }
    }

    private fun unregisterLocked() {
        val listener = registered ?: return
        registered = null
        try {
            nsd.unregisterService(listener)
        } catch (_: Exception) {}
    }

    // The Bowels that answer within ms, but self, each resolved to its
    // address and TXT. Resolving goes one at a time: NsdManager before
    // Android 14 takes one at once.
    override suspend fun browse(ms: Long, self: String): List<Found> = suspendCancellableCoroutine { cont ->
        val found = LinkedHashMap<String, Found>()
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
                            found[id] = Found(
                                id = id,
                                name = txt["name"].orEmpty(),
                                kind = txt["kind"].orEmpty(),
                                ver = txt["ver"].orEmpty(),
                                addr = "${host.hostAddress}:${info.port}",
                            )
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

        fun finish() {
            if (done) return
            done = true
            try {
                nsd.stopServiceDiscovery(listener)
            } catch (_: Exception) {}
            if (cont.isActive) cont.resume(found.values.toList())
        }

        main.post {
            try {
                nsd.discoverServices(SERVICE, NsdManager.PROTOCOL_DNS_SD, listener)
            } catch (e: Exception) {
                android.util.Log.w("bowel", "nearby: browse: $e")
                done = true
                if (cont.isActive) cont.resume(emptyList())
                return@post
            }
            main.postDelayed({ finish() }, ms)
        }
        cont.invokeOnCancellation { main.post { finish() } }
    }
}
