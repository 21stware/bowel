package com.oboo.bowel

import android.Manifest
import android.app.ActivityManager
import android.app.AlertDialog
import android.app.UiModeManager
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.provider.MediaStore
import android.provider.OpenableColumns
import android.provider.Settings
import bridge.Bridge
import com.google.zxing.integration.android.IntentIntegrator
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import java.io.File
import java.io.FileNotFoundException
import java.text.Collator
import java.util.UUID
import java.util.concurrent.Executors

class MainActivity : FlutterActivity() {
    private val background = Executors.newCachedThreadPool()
    private val main = Handler(Looper.getMainLooper())
    private var pendingVpn: MethodChannel.Result? = null
    private var pendingScan: MethodChannel.Result? = null
    private var pendingPick: MethodChannel.Result? = null
    private var pendingSave: MethodChannel.Result? = null
    private var pendingSavePath: String? = null
    private var coreChannel: MethodChannel? = null
    // A bowel:// link the app was opened with, until Flutter takes it.
    private var pendingLink: String? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        val messenger = flutterEngine.dartExecutor.binaryMessenger
        MethodChannel(messenger, "bowel/shell").setMethodCallHandler(::onShell)
        val nearby = Nearby(this)
        MethodChannel(messenger, "bowel/nearby").setMethodCallHandler(nearby::handle)
        MethodChannel(messenger, "bowel/keepalive").setMethodCallHandler { call, result -> KeepAlive.handle(this, call, result) }
        coreChannel = MethodChannel(messenger, "bowel/core").also {
            it.setMethodCallHandler(::onCore)
            Core.channel = it
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // Pages draw under the navigation bar, and with three-button
        // navigation Android lays its own translucent scrim over that strip,
        // a grey band below a dark tab bar. Flutter's bar carries the colour
        // down instead, and the inset keeps its tabs above the buttons.
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) window.isNavigationBarContrastEnforced = false
        hideFromRecents(Core.prefs(this).getString(PREF_HIDE_FROM_RECENTS, null) == "1")
        if (savedInstanceState == null) keepLink(intent)
    }

    // Already open (singleTop), a link comes here; Flutter takes it when the
    // app comes back to the front.
    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        keepLink(intent)
    }

    private fun keepLink(intent: Intent?) {
        val data = intent?.data ?: return
        val bowelDev = data.scheme.equals("https", ignoreCase = true) && data.host.equals("bowel.dev", ignoreCase = true) && data.path == "/s"
        if (intent.action == Intent.ACTION_VIEW && (data.scheme.equals("bowel", ignoreCase = true) || bowelDev)) {
            pendingLink = data.toString()
        }
    }

    // Some phones (MIUI, ColorOS and the like) force-stop an app, VPN and
    // all, when its card is cleared from Recents. Hiding the card keeps
    // "clear all" from reaching it; stock Android only closes the page there
    // and leaves the VPN. The flag belongs to the task, so every new task
    // takes it again from the preference.
    private fun hideFromRecents(on: Boolean) {
        val am = getSystemService(ACTIVITY_SERVICE) as ActivityManager
        am.appTasks.forEach { it.setExcludeFromRecents(on) }
    }

    override fun onDestroy() {
        // Only this activity's own channel goes. Back on the first page
        // finishes the activity while the VPN keeps the process, and when the
        // app is opened again right away, the new activity has set its channel
        // before this one is destroyed: clearing that would leave the new page
        // without a tick or a connection from Go (#281).
        if (Core.channel === coreChannel) Core.channel = null
        super.onDestroy()
    }

    // Android has no native shell: Flutter draws the bar, and only the
    // preferences come here.
    private fun onShell(call: MethodCall, result: MethodChannel.Result) {
        val prefs = Core.prefs(this)
        when (call.method) {
            "getPrefs" -> result.success(prefs.all.mapValues { it.value.toString() })
            "setPref" -> {
                val key = call.argument<String>("key")
                val value = call.argument<String>("value")
                prefs.edit().putString(key, value).apply()
                if (key == PREF_HIDE_FROM_RECENTS) hideFromRecents(value == "1")
                result.success(null)
            }
            "scanQR" -> scanQR(result)
            // YAML has no MIME type Android applies reliably, so any file can be chosen.
            "pickFile" -> pick(result, documentPicker("*/*"))
            // Where an exported configuration goes: the file is written by the
            // bridge into this app's own folder, then copied to what is chosen.
            "saveFile" -> saveFile(call.argument<String>("path").orEmpty(), call.argument<String>("name").orEmpty(), result)
            "pickImage" -> pick(result, imagePicker())
            "openVPNSettings" -> openVpnSettings(result)
            "openURL" -> openUrl(call.argument<String>("url").orEmpty(), call.argument<Boolean>("http") == true, result)
            "listApps" -> offMain(result) { launcherApps() }
            "canSeeApp" -> offMain(result) { canSee(call.argument<String>("id").orEmpty()) }
            "appVersion" -> result.success(packageManager.getPackageInfo(packageName, 0).versionName.orEmpty())
            "device" -> result.success(device())
            "takeLink" -> {
                result.success(pendingLink)
                pendingLink = null
            }
            else -> result.notImplemented()
        }
    }

    private fun scanQR(result: MethodChannel.Result) {
        if (pendingScan != null) {
            result.success(null)
            return
        }
        pendingScan = result
        if (checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) {
            openScanner()
        } else {
            requestPermissions(arrayOf(Manifest.permission.CAMERA), REQUEST_CAMERA)
        }
    }

    private fun openScanner() {
        val scan = IntentIntegrator(this)
            .setDesiredBarcodeFormats(IntentIntegrator.QR_CODE)
            .setPrompt(getString(R.string.scan_prompt))
            .setBeepEnabled(false)
            .setOrientationLocked(true)
            .createScanIntent()
        startActivityForResult(scan, REQUEST_SCAN)
    }

    override fun onRequestPermissionsResult(requestCode: Int, permissions: Array<out String>, grantResults: IntArray) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (requestCode != REQUEST_CAMERA) return
        if (grantResults.firstOrNull() == PackageManager.PERMISSION_GRANTED) {
            openScanner()
            return
        }
        pendingScan?.success(null)
        pendingScan = null
        // Android stops asking after a refusal or two: only Settings can grant it then.
        AlertDialog.Builder(this)
            .setMessage(R.string.camera_needed)
            .setPositiveButton(R.string.open_settings) { _, _ ->
                startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:$packageName")))
            }
            .setNegativeButton(android.R.string.cancel, null)
            .show()
    }

    // What this device can do, for which ways to add the app offers: a TV
    // has no clipboard to speak of, often no camera, and often nothing that
    // answers the pickers. The layout still follows the window's size.
    private fun device(): Map<String, Boolean> {
        val ui = getSystemService(UI_MODE_SERVICE) as UiModeManager
        return mapOf(
            "tv" to (ui.currentModeType == Configuration.UI_MODE_TYPE_TELEVISION || packageManager.hasSystemFeature(PackageManager.FEATURE_LEANBACK)),
            "camera" to packageManager.hasSystemFeature(PackageManager.FEATURE_CAMERA_ANY),
            "files" to canPick(documentPicker("*/*")),
            "images" to canPick(imagePicker()),
        )
    }

    // Whether an app that can really pick answers: seen through the
    // manifest's <queries>, as Android 11 hides other apps, and not Android
    // TV's stub, which answers and closes at once (Pickers).
    private fun canPick(picker: Intent): Boolean {
        @Suppress("DEPRECATION") // the flags overload is 33+
        val found = packageManager.queryIntentActivities(picker, PackageManager.MATCH_DEFAULT_ONLY)
        return Pickers.real(found.map { it.activityInfo.packageName })
    }

    private fun documentPicker(type: String) =
        Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType(type)

    private fun imagePicker() =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            Intent(MediaStore.ACTION_PICK_IMAGES)
        } else {
            documentPicker("image/*")
        }

    private fun pick(result: MethodChannel.Result, picker: Intent) {
        if (pendingPick != null) {
            result.success(null)
            return
        }
        // Said rather than opened: the stub would come straight back with nothing.
        if (!canPick(picker)) {
            result.error("nopicker", null, null)
            return
        }
        try {
            startActivityForResult(picker, REQUEST_PICK)
            pendingPick = result
        } catch (e: ActivityNotFoundException) {
            result.error("nopicker", e.message, null)
        }
    }

    // saveFile asks where an exported configuration goes, then copies the
    // bridge's file there. null when the user chose nowhere.
    private fun saveFile(path: String, name: String, result: MethodChannel.Result) {
        if (pendingSave != null) {
            result.success(null)
            return
        }
        if (path.isEmpty() || !File(path).exists()) {
            result.error("missing", path, null)
            return
        }
        // A type with no extension of its own: for application/octet-stream
        // some phones' pickers (ColorOS) swap .bowel for .bin, the
        // extension Android has for it. Import picks any type.
        val intent = Intent(Intent.ACTION_CREATE_DOCUMENT)
            .addCategory(Intent.CATEGORY_OPENABLE)
            .setType("application/x-bowel")
            .putExtra(Intent.EXTRA_TITLE, name.ifEmpty { "bowel.bowel" })
        try {
            startActivityForResult(intent, REQUEST_SAVE)
            pendingSave = result
            pendingSavePath = path
        } catch (e: ActivityNotFoundException) {
            result.error("nopicker", e.message, null)
        }
    }

    private fun copyToUri(file: File, uri: Uri): String {
        val out = contentResolver.openOutputStream(uri) ?: throw FileNotFoundException(uri.toString())
        file.inputStream().use { from -> out.use { from.copyTo(it) } }
        // The app's own copy is only a hand-off: an unencrypted backup should
        // not stay in the app's folder once the user has where it belongs.
        file.delete()
        return displayName(uri)
    }

    // Only the latest pick is kept, so a subscription file does not linger here.
    private fun copyToCache(uri: Uri): String {
        val picked = File(cacheDir, "picked").apply { deleteRecursively() }
        val folder = File(picked, UUID.randomUUID().toString()).apply { mkdirs() }
        val target = File(folder, displayName(uri))
        val source = contentResolver.openInputStream(uri) ?: throw FileNotFoundException(uri.toString())
        source.use { from -> target.outputStream().use { from.copyTo(it) } }
        return target.path
    }

    private fun displayName(uri: Uri): String {
        val name = contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use {
            if (it.moveToFirst()) it.getString(0) else null
        }
        // The name comes from another app: it must stay inside the folder.
        return name?.let { File(it).name }?.takeUnless { it.isEmpty() || it == "." || it == ".." } ?: "picked"
    }

    private fun openVpnSettings(result: MethodChannel.Result) {
        try {
            startActivity(Intent(Settings.ACTION_VPN_SETTINGS))
            result.success(null)
        } catch (e: ActivityNotFoundException) {
            result.error("settings", e.message, null)
        }
    }

    // A page in the browser, such as Tailscale's login: https only, or with
    // http also http, as a self-hosted control server (Headscale) may serve
    // its login page without TLS.
    private fun openUrl(url: String, http: Boolean, result: MethodChannel.Result) {
        val uri = Uri.parse(url)
        val scheme = uri.scheme?.lowercase()
        if (scheme != "https" && !(http && scheme == "http")) {
            result.error("url", "not an https link", null)
            return
        }
        try {
            startActivity(Intent(Intent.ACTION_VIEW, uri).addCategory(Intent.CATEGORY_BROWSABLE))
            result.success(null)
        } catch (e: ActivityNotFoundException) {
            result.error("url", e.message, null)
        }
    }

    // The apps on the phone's launcher and on the TV's: many TV apps (YouTube,
    // Netflix) have only a leanback launcher entry.
    private fun launcherApps(): List<Map<String, String>> {
        return listOf(Intent.CATEGORY_LAUNCHER, Intent.CATEGORY_LEANBACK_LAUNCHER)
            .flatMap { packageManager.queryIntentActivities(Intent(Intent.ACTION_MAIN).addCategory(it), 0) }
            .map { it.activityInfo.applicationInfo }
            .filter { it.packageName != packageName }
            .distinctBy { it.packageName }
            .map { mapOf("id" to it.packageName, "name" to it.loadLabel(packageManager).toString()) }
            .sortedWith(compareBy(Collator.getInstance()) { it.getValue("name") })
    }

    // Whether this app can see package id. From Android 11 it sees only
    // what the manifest's <queries> name (the apps with a launcher icon, on a
    // phone's launcher or a TV's) and
    // what Android shows to every app, and ConnectionOwners names a
    // connection's app by the same rule: a rule for one it can't see never
    // matches.
    private fun canSee(id: String): Boolean = try {
        packageManager.getPackageInfo(id, 0)
        true
    } catch (_: PackageManager.NameNotFoundException) {
        false
    }

    private fun onCore(call: MethodCall, result: MethodChannel.Result) {
        when (call.method) {
            "start" -> offMain(result) {
                Core.start(applicationContext)
                null
            }
            "call" -> {
                val method = call.argument<String>("method") ?: ""
                val payload = call.argument<String>("payload") ?: ""
                offMain(result) { Bridge.call(method, payload) }
            }
            "setVPN" -> setVpn(call.argument<Boolean>("on") == true, result)
            // Where the skin gallery unpacks packs (SkinRegistry.loadInstalled).
            "skinsDir" -> result.success(File(filesDir, "skins").apply { mkdirs() }.absolutePath)
            else -> result.notImplemented()
        }
    }

    private fun offMain(result: MethodChannel.Result, work: () -> Any?) {
        background.execute {
            try {
                val value = work()
                main.post { result.success(value) }
            } catch (e: Exception) {
                main.post { result.error("core", e.message, null) }
            }
        }
    }

    private fun setVpn(on: Boolean, result: MethodChannel.Result) {
        if (!on) {
            startService(Intent(this, BowelVpnService::class.java).setAction(BowelVpnService.ACTION_STOP))
            result.success(true)
            return
        }
        askForNotifications()
        val consent = VpnService.prepare(this)
        if (consent == null) {
            startVpn()
            result.success(true)
            return
        }
        pendingVpn = result
        startActivityForResult(consent, REQUEST_VPN)
    }

    private fun startVpn() {
        startForegroundService(Intent(this, BowelVpnService::class.java).setAction(BowelVpnService.ACTION_START))
    }

    private fun askForNotifications() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), REQUEST_NOTIFICATIONS)
        }
    }

    @Deprecated("The VPN consent dialog, the scanner and the pickers only report back through this")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode == REQUEST_PICK) {
            val result = pendingPick ?: return
            pendingPick = null
            val uri = data?.data
            if (resultCode == RESULT_OK && uri != null) offMain(result) { copyToCache(uri) } else result.success(null)
            return
        }
        if (requestCode == REQUEST_SAVE) {
            val result = pendingSave ?: return
            val source = pendingSavePath
            pendingSave = null
            pendingSavePath = null
            val uri = data?.data
            if (resultCode != RESULT_OK || uri == null || source == null) {
                // Saved nowhere: the hand-off copy, unencrypted, goes all the same.
                source?.let { File(it).delete() }
                result.success(null)
            } else {
                offMain(result) { copyToUri(File(source), uri) }
            }
            return
        }
        if (requestCode == REQUEST_SCAN) {
            val code = IntentIntegrator.parseActivityResult(resultCode, data).contents
            pendingScan?.success(code)
            pendingScan = null
            return
        }
        if (requestCode != REQUEST_VPN) return
        val result = pendingVpn
        pendingVpn = null
        if (resultCode == RESULT_OK) {
            startVpn()
        } else {
            Core.setStatus("off")
        }
        // Answer whether it went ahead: false lets the UI clear its pending
        // "connecting" state after a declined consent.
        result?.success(resultCode == RESULT_OK)
    }

    private companion object {
        const val REQUEST_VPN = 1
        const val REQUEST_NOTIFICATIONS = 2
        const val REQUEST_SCAN = 3
        const val REQUEST_CAMERA = 4
        const val REQUEST_PICK = 5
        const val REQUEST_SAVE = 6
        const val PREF_HIDE_FROM_RECENTS = "hideFromRecents"
    }
}
