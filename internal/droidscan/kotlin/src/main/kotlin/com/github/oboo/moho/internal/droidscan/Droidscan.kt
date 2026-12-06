package com.github.oboo.moho.internal.droidscan

import android.Manifest
import android.animation.ValueAnimator
import android.app.Activity
import android.app.AlertDialog
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import android.graphics.Shader
import android.graphics.drawable.GradientDrawable
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import android.util.TypedValue
import android.view.Gravity
import android.view.HapticFeedbackConstants
import android.view.View
import android.view.ViewGroup
import android.view.WindowManager
import android.view.animation.LinearInterpolator
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import com.google.zxing.BarcodeFormat
import com.journeyapps.barcodescanner.BarcodeCallback
import com.journeyapps.barcodescanner.BarcodeView
import com.journeyapps.barcodescanner.DefaultDecoderFactory
import com.journeyapps.barcodescanner.Size
import dev.mygo.*
import java.util.concurrent.CompletableFuture
import java.util.concurrent.ExecutionException

// Android's QR scanner: a screen of its own, upright, over zxing-android-
// embedded's BarcodeView (the camera read with ZXing, no Google Play
// services, as the Flutter app's scanQR). The camera fills the screen; a
// square of 70% of its width, in the middle, is where the code goes: the
// rest is dimmed, its corners marked in the app's accent and a line sweeps
// down it. Under it the hint; at the bottom the torch and 从相册选择; at the
// top left, close.

fun makeScanner(): Scanner = AndroidScanner()

private class AndroidScanner : Scanner {
    override fun scan(look: Look): String {
        // One scan at a time: a second waits on the first's screen (outside
        // the lock, which finishing the first takes).
        val answer = CompletableFuture<String>()
        val running = synchronized(ScanActivity) {
            ScanActivity.pending ?: run { ScanActivity.pending = answer; ScanActivity.look = look; null }
        }
        if (running != null) {
            try {
                return running.get()
            } catch (e: ExecutionException) {
                throw e.cause ?: e
            }
        }
        val start = Intent(Native.context, ScanActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        try {
            (Native.activity ?: Native.context).startActivity(start)
        } catch (e: Exception) {
            // No screen will finish this scan: let the next one start, and
            // tell those waiting on it why it failed.
            synchronized(ScanActivity) {
                if (ScanActivity.pending === answer) ScanActivity.pending = null
            }
            answer.completeExceptionally(e)
            throw e
        }
        try {
            return answer.get()
        } catch (e: ExecutionException) {
            throw e.cause ?: e
        }
    }
}

/** The scanner's screen: asks for the camera, then reads a code. */
class ScanActivity : Activity() {
    companion object {
        @Volatile var pending: CompletableFuture<String>? = null
        @Volatile var look: Look? = null
        private const val ASK = 1
        // The square's width, of the screen's.
        const val SIDE = 0.7f
    }

    private var view: BarcodeView? = null
    private var torch = false
    private var done = false

    private val lk: Look
        get() = look ?: Look(0xDDFB4Cu, 0x171615u, "将二维码放入框内", "关闭", "打开手电筒", "关闭手电筒", "从相册选择",
            "需要相机权限", "扫码要用相机。请在系统设置的权限里允许 Bowel 使用相机。", "去设置", "取消")

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        if (pending == null) { // brought back after the system let the app go: nothing waits on it
            finish()
            return
        }
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        window.statusBarColor = Color.BLACK
        window.navigationBarColor = Color.BLACK
        if (checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) {
            build()
        } else {
            setContentView(View(this).apply { setBackgroundColor(Color.BLACK) })
            requestPermissions(arrayOf(Manifest.permission.CAMERA), ASK)
        }
    }

    override fun onRequestPermissionsResult(requestCode: Int, permissions: Array<out String>, grantResults: IntArray) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (requestCode != ASK) return
        if (grantResults.firstOrNull() == PackageManager.PERMISSION_GRANTED) {
            build()
            view?.resume()
        } else {
            refused()
        }
    }

    /** The camera refused: says where to allow it, and takes the user there. */
    private fun refused() {
        val l = lk
        AlertDialog.Builder(this, android.R.style.Theme_DeviceDefault_Dialog_Alert)
            .setTitle(l.needCamera)
            .setMessage(l.needCameraWhy)
            .setPositiveButton(l.settings) { _, _ ->
                val to = Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null))
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                try {
                    startActivity(to)
                } catch (_: Exception) {
                }
                finishWith("", null) // on the way back the user scans again
            }
            .setNegativeButton(l.cancel) { _, _ -> finishWith(null, DroidscanException(DroidscanError.NO_CAMERA)) }
            .setOnCancelListener { finishWith(null, DroidscanException(DroidscanError.NO_CAMERA)) }
            .show()
    }

    private fun dp(v: Float): Int = TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, resources.displayMetrics).toInt()

    private fun build() {
        val l = lk
        val accent = (0xFF000000u or l.accent).toInt()
        val onAccent = (0xFF000000u or l.onAccent).toInt()
        val root = FrameLayout(this).apply { setBackgroundColor(Color.BLACK) }

        val side = (resources.displayMetrics.widthPixels * SIDE).toInt()
        val bv = BarcodeView(this).apply {
            decoderFactory = DefaultDecoderFactory(listOf(BarcodeFormat.QR_CODE))
            framingRectSize = Size(side, side) // what is read is the square, centered as the overlay's
        }
        view = bv
        root.addView(bv, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
        val finder = Viewfinder(this, accent, l.hint)
        root.addView(finder, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))

        // Close, top left.
        val close = TextView(this).apply {
            text = "✕"
            setTextColor(Color.WHITE)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 20f)
            gravity = Gravity.CENTER
            contentDescription = l.close
            background = GradientDrawable().apply { shape = GradientDrawable.OVAL; setColor(0x66000000) }
            setOnClickListener { finishWith("", null) }
        }
        val closeLp = FrameLayout.LayoutParams(dp(44f), dp(44f), Gravity.TOP or Gravity.START)
        root.addView(close, closeLp)

        // The torch and 从相册选择, at the bottom.
        val bar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
        }
        fun pill(label: String, on: Boolean): TextView = TextView(this).apply {
            text = label
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
            gravity = Gravity.CENTER
            setPadding(dp(18f), 0, dp(18f), 0)
            paint.isFakeBoldText = true
            style(this, on, accent, onAccent)
        }
        val hasTorch = packageManager.hasSystemFeature(PackageManager.FEATURE_CAMERA_FLASH)
        if (hasTorch) {
            val t = pill(l.torchOn, false)
            t.setOnClickListener {
                torch = !torch
                bv.setTorch(torch)
                t.text = if (torch) l.torchOff else l.torchOn
                style(t, torch, accent, onAccent)
            }
            bar.addView(t, LinearLayout.LayoutParams(0, dp(48f), 1f).apply { marginEnd = dp(12f) })
        }
        val pic = pill(l.picture, false)
        pic.setOnClickListener { finishWith(null, DroidscanException(DroidscanError.FROM_PICTURE)) }
        bar.addView(pic, LinearLayout.LayoutParams(0, dp(48f), 1f))
        val barLp = FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.BOTTOM)
        root.addView(bar, barLp)

        // Clear of the status bar and the gesture bar.
        root.setOnApplyWindowInsetsListener { _, ins ->
            @Suppress("DEPRECATION") val top = ins.systemWindowInsetTop
            @Suppress("DEPRECATION") val bottom = ins.systemWindowInsetBottom
            closeLp.setMargins(dp(12f), top + dp(8f), 0, 0)
            close.layoutParams = closeLp
            barLp.setMargins(dp(24f), 0, dp(24f), bottom + dp(28f))
            bar.layoutParams = barLp
            ins
        }
        setContentView(root)

        bv.decodeSingle(BarcodeCallback { r ->
            val text = r?.text ?: return@BarcodeCallback
            if (done) return@BarcodeCallback
            done = true
            // A short buzz that it read, then back.
            val fb = if (Build.VERSION.SDK_INT >= 30) HapticFeedbackConstants.CONFIRM else HapticFeedbackConstants.VIRTUAL_KEY
            @Suppress("DEPRECATION")
            bv.performHapticFeedback(fb, HapticFeedbackConstants.FLAG_IGNORE_GLOBAL_SETTING)
            finder.found()
            bv.postDelayed({ finishWith(text, null) }, 180)
        })
    }

    private fun style(t: TextView, on: Boolean, accent: Int, onAccent: Int) {
        t.setTextColor(if (on) onAccent else Color.WHITE)
        t.background = GradientDrawable().apply {
            cornerRadius = dp(24f).toFloat()
            setColor(if (on) accent else 0x33FFFFFF)
        }
    }

    override fun onResume() {
        super.onResume()
        view?.resume()
    }

    override fun onPause() {
        view?.pause()
        super.onPause()
    }

    @Deprecated("back closes the scanner")
    override fun onBackPressed() {
        finishWith("", null)
    }

    override fun onDestroy() {
        // Gone by any way not its own (the task swiped away): nothing read.
        if (isFinishing) finishWith("", null, close = false)
        super.onDestroy()
    }

    private fun finishWith(code: String?, err: Throwable?, close: Boolean = true) {
        val p = synchronized(ScanActivity) { pending.also { pending = null } }
        if (err != null) p?.completeExceptionally(err) else p?.complete(code ?: "")
        if (close && !isFinishing) finish()
    }
}

/**
 * The square the code goes in: the rest of the camera dimmed, its corners
 * in the accent, a line sweeping down it, and the hint under it. Its square
 * is centered, as BarcodeView's framing rect is.
 */
private class Viewfinder(ctx: Context, private val accent: Int, private val hint: String) : View(ctx) {
    private val d = ctx.resources.displayMetrics.density
    private val dim = Paint().apply { color = 0x99000000.toInt() }
    private val corner = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = accent
        style = Paint.Style.STROKE
        strokeWidth = 4 * d
        strokeCap = Paint.Cap.ROUND
        strokeJoin = Paint.Join.ROUND
    }
    private val edge = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = 0x55FFFFFF
        style = Paint.Style.STROKE
        strokeWidth = 1 * d
    }
    private val line = Paint(Paint.ANTI_ALIAS_FLAG)
    private val text = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = Color.WHITE
        textSize = 15 * ctx.resources.displayMetrics.scaledDensity
        textAlign = Paint.Align.CENTER
    }
    private val box = RectF()
    private val path = Path()
    private var t = 0f
    private var hit = false
    private val sweep = ValueAnimator.ofFloat(0f, 1f).apply {
        duration = 2200
        repeatCount = ValueAnimator.INFINITE
        interpolator = LinearInterpolator()
        addUpdateListener { t = it.animatedValue as Float; invalidate() }
    }

    init {
        contentDescription = hint
        importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_YES
    }

    fun found() {
        hit = true
        sweep.cancel()
        invalidate()
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        if (!hit) sweep.start()
    }

    override fun onDetachedFromWindow() {
        sweep.cancel()
        super.onDetachedFromWindow()
    }

    override fun onDraw(c: Canvas) {
        val w = width.toFloat()
        val h = height.toFloat()
        val s = resources.displayMetrics.widthPixels * ScanActivity.SIDE
        box.set((w - s) / 2, (h - s) / 2, (w + s) / 2, (h + s) / 2)
        // Dimmed around the square.
        c.drawRect(0f, 0f, w, box.top, dim)
        c.drawRect(0f, box.bottom, w, h, dim)
        c.drawRect(0f, box.top, box.left, box.bottom, dim)
        c.drawRect(box.right, box.top, w, box.bottom, dim)
        if (hit) c.drawRect(box, Paint().apply { color = (accent and 0x00FFFFFF) or 0x33000000 })
        c.drawRect(box, edge)
        // Its corners.
        val k = 26 * d
        val r = 6 * d
        path.reset()
        fun corner(x: Float, y: Float, dx: Float, dy: Float) {
            path.moveTo(x, y + dy * k)
            path.lineTo(x, y + dy * r)
            path.quadTo(x, y, x + dx * r, y)
            path.lineTo(x + dx * k, y)
        }
        val i = corner.strokeWidth / 2
        corner(box.left + i, box.top + i, 1f, 1f)
        corner(box.right - i, box.top + i, -1f, 1f)
        corner(box.left + i, box.bottom - i, 1f, -1f)
        corner(box.right - i, box.bottom - i, -1f, -1f)
        c.drawPath(path, corner)
        // The sweeping line: brightest in the middle, fading at the sides,
        // and fading in and out at the top and bottom.
        if (!hit) {
            val y = box.top + 10 * d + (box.height() - 20 * d) * t
            val a = (minOf(t, 1 - t) * 6).coerceAtMost(1f)
            val solid = (accent and 0x00FFFFFF) or ((255 * a).toInt() shl 24)
            val clear = accent and 0x00FFFFFF
            line.shader = LinearGradient(box.left, 0f, box.right, 0f, intArrayOf(clear, solid, clear), null, Shader.TileMode.CLAMP)
            line.strokeWidth = 2.5f * d
            c.drawLine(box.left + 12 * d, y, box.right - 12 * d, y, line)
            // A soft glow trailing it.
            val glow = Paint().apply {
                shader = LinearGradient(0f, y - 36 * d, 0f, y, intArrayOf(clear, (accent and 0x00FFFFFF) or ((40 * a).toInt() shl 24)), null, Shader.TileMode.CLAMP)
            }
            c.drawRect(box.left + 2 * d, maxOf(box.top, y - 36 * d), box.right - 2 * d, y, glow)
        }
        // The hint, under it.
        c.drawText(hint, w / 2, box.bottom + 40 * d, text)
    }
}
