@file:Suppress("DEPRECATION")

package zeekrlite.internal.phone

import android.app.Activity
import android.content.Intent
import android.graphics.Color
import android.net.Uri
import dev.mygo.Native
import java.lang.ref.WeakReference
import android.os.Bundle
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.ViewConfiguration
import android.webkit.*
import dev.mygo.HostImpl
import dev.mygo.SurfaceWindow
import kotlin.math.abs
import android.widget.*
import java.io.File
import java.io.IOException
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.concurrent.Executors

// Keep this origin stable: shouldInterceptRequest matches it exactly;
// renaming it in 0.11.6 broke interception (ERR_INVALID_RESPONSE).
private const val ORIGIN = "https://local-model.invalid/"
private const val LIMIT = 64 * 1024 * 1024
private const val PICK = 701

// Only the system picker needs a secondary Activity. All rendering stays in MyGo.
class LocalModelActivity : Activity() {
    companion object { var recipient = WeakReference<DashboardCar>(null) }
    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        if (state == null) {
            try {
                startActivityForResult(Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
                    addCategory(Intent.CATEGORY_OPENABLE)
                    type = "*/*"
                    putExtra(Intent.EXTRA_LOCAL_ONLY, true)
                }, PICK)
            } catch (_: android.content.ActivityNotFoundException) {
                Toast.makeText(this, "系统文件选择器不可用", Toast.LENGTH_SHORT).show()
                finish()
            }
        }
    }
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode == PICK && resultCode == RESULT_OK) {
            data?.data?.takeIf { it.scheme == "content" }?.let { recipient.get()?.load(it) }
        }
        finish()
    }
}

fun makeCarStage(): CarStage = DashboardCar()

class DashboardCar : FrameLayout(Native.context), CarStage {
    private val worker = Executors.newSingleThreadExecutor()
    private val saved = File(context.noBackupFilesDir, "001-0e95127f.glb")
    private val imported = File(context.noBackupFilesDir, "local-model.glb")
    private val saved7x = File(context.noBackupFilesDir, "7x-b35c01f5.glb")
    // Model + door state published by the Go layer (see carstate.go):
    // {"model":"001"|"7x","fl":bool,"fr":bool,"rl":bool,"rr":bool,"seq":n}
    private var stateModel = "001"
    private var stateSeq = -1
    private var stateDoors = "{}"
    private var loadedModel = ""
    private var viewer: WebView? = null
    private var pending: File? = null
    private var loading = false
    private val slop = ViewConfiguration.get(context).scaledTouchSlop.toFloat()
    private var forwarding = false
    private var rotating = false
    private var downX = 0f
    private var downY = 0f

    private fun readState(): Boolean {
        val candidates = listOf(
            File(context.filesDir, "car-state.json"),
            File(context.noBackupFilesDir, "car-state.json"))
        for (f in candidates) {
            try {
                if (!f.isFile) continue
                val text = f.readText()
                val model = Regex("\"model\"\\s*:\\s*\"(7x|001)\"").find(text)?.groupValues?.get(1) ?: continue
                val seq = Regex("\"seq\"\\s*:\\s*(\\d+)").find(text)?.groupValues?.get(1)?.toIntOrNull() ?: -1
                stateModel = model
                stateDoors = text
                if (seq != stateSeq) { stateSeq = seq; return true }
                return false
            } catch (_: Exception) { /* try next candidate */ }
        }
        return false
    }
    private fun applyDoors() {
        viewer?.evaluateJavascript("window.setDoorState?.(" + org.json.JSONObject.quote(stateDoors) + ")", null)
    }

    private fun holder(): SurfaceWindow? =
        HostImpl.windows.values.filterIsInstance<SurfaceWindow>().firstOrNull()

    override fun dispatchTouchEvent(e: MotionEvent): Boolean {
        val page = holder() ?: return super.dispatchTouchEvent(e)
        when (e.actionMasked) {
            MotionEvent.ACTION_DOWN -> {
                forwarding = false
                rotating = false
                downX = e.x
                downY = e.y
                page.forwardTouch(e, this)
                return super.dispatchTouchEvent(e)
            }
            MotionEvent.ACTION_POINTER_DOWN -> {
                rotating = true
                forwarding = false
                val cancel = MotionEvent.obtain(e)
                cancel.action = MotionEvent.ACTION_CANCEL
                page.forwardTouch(cancel, this)
                cancel.recycle()
                return super.dispatchTouchEvent(e)
            }
            MotionEvent.ACTION_MOVE -> {
                if (forwarding) {
                    page.forwardTouch(e, this)
                    return true
                }
                if (!rotating) {
                    val dx = abs(e.x - downX)
                    val dy = abs(e.y - downY)
                    if (dx >= slop || dy >= slop) {
                        if (dx > dy * 1.15f) {
                            rotating = true
                            val cancel = MotionEvent.obtain(e)
                            cancel.action = MotionEvent.ACTION_CANCEL
                            page.forwardTouch(cancel, this)
                            cancel.recycle()
                            return super.dispatchTouchEvent(e)
                        }
                        forwarding = true
                        val cancel = MotionEvent.obtain(e)
                        cancel.action = MotionEvent.ACTION_CANCEL
                        super.dispatchTouchEvent(cancel)
                        cancel.recycle()
                        page.forwardTouch(e, this)
                        return true
                    }
                }
                return super.dispatchTouchEvent(e)
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
                if (forwarding) {
                    forwarding = false
                    page.forwardTouch(e, this)
                    return true
                }
                val cancel = MotionEvent.obtain(e)
                cancel.action = MotionEvent.ACTION_CANCEL
                page.forwardTouch(cancel, this)
                cancel.recycle()
                rotating = false
                return super.dispatchTouchEvent(e)
            }
        }
        return super.dispatchTouchEvent(e)
    }
    private val paint = Color.WHITE
    private val message = TextView(context).apply {
        // Opaque white host mask over the WebView until the first
        // model frame is ready (poll hides this on status 1), so the
        // stage never shows the WebView's black surface while loading.
        // NOTE: base-replacement packaging does not recompile dex, so
        // 0.11.11 binary-patched the shipped dex to match this source
        // (paint -> white, message -> setBackgroundColor(paint)).
        // Any future host change must rebuild dex or patch it likewise.
        setBackgroundColor(Color.WHITE)
        setTextColor(Color.rgb(102,112,133))
        textSize = 14f
        gravity = Gravity.CENTER
        accessibilityLiveRegion = View.ACCESSIBILITY_LIVE_REGION_POLITE
        setOnClickListener { if (!loading) load(null) }
    }
    init {
        setBackgroundColor(paint)
        addView(message, -1, -1)
        readState()
        post { load(null) }
    }
    override fun reset() {
        // Go pokes Reset after publishing car-state.json; a changed
        // seq means apply model/doors, otherwise it is a plain reset.
        val changed = readState()
        if (changed && stateModel != loadedModel && !loading) { load(null); return }
        if (!loading && viewer == null) load(null)
        else if (changed) applyDoors()
        else viewer?.evaluateJavascript("window.resetView?.()", null)
    }
    override fun importModel() {
        if (loading) return Toast.makeText(context,"车模加载中，请稍候",Toast.LENGTH_SHORT).show()
        val host = Native.activity ?: error("Activity unavailable")
        LocalModelActivity.recipient = WeakReference(this)
        host.startActivity(Intent(host, LocalModelActivity::class.java))
    }
    fun load(uri: Uri?) {
        if (loading) return
        closeViewer()
        loading = true
        message.visibility = View.VISIBLE
        val is7x = stateModel == "7x"
        val cached = when {
            uri != null -> imported
            is7x -> saved7x
            imported.isFile -> imported
            else -> saved
        }
        if (uri == null && cached.isFile) return preview(cached)
        message.text = when {
            uri != null -> "正在导入车模…"
            is7x -> "首次加载 7X 车模  ·  8.1 MB"
            else -> "首次加载 001 车模  ·  4.4 MB"
        }
        worker.execute {
            var temp: File? = null
            try {
                val file = File.createTempFile("car-", ".part", context.noBackupFilesDir)
                temp = file
                when {
                    uri != null -> copyModel(uri, file)
                    stateModel == "7x" -> fetch7X(file)
                    else -> fetch001(file)
                }
                post {
                    pending = file
                    preview(file, when {
                        uri != null -> imported
                        stateModel == "7x" -> saved7x
                        else -> saved
                    })
                }
            } catch (_: Exception) {
                temp?.delete()
                post { fail(if (uri == null) "未能加载车模，轻触重试" else "文件无效，轻触恢复原车模") }
            }
        }
    }
    private fun copyModel(uri: Uri, file: File) {
        val input = context.contentResolver.openInputStream(uri) ?: throw IOException()
        input.use { source ->
            val header = ByteArray(12)
            java.io.DataInputStream(source).readFully(header)
            val buffer = ByteBuffer.wrap(header).order(ByteOrder.LITTLE_ENDIAN)
            require(buffer.int == 0x46546c67 && buffer.int == 2)
            var remaining = buffer.int.also { require(it in 32..LIMIT) } - header.size
            file.outputStream().use { out ->
                out.write(header)
                val bytes = ByteArray(65536)
                while (remaining > 0) {
                    check(!Thread.currentThread().isInterrupted)
                    val n = source.read(bytes, 0, minOf(bytes.size, remaining))
                    require(n > 0)
                    out.write(bytes, 0, n)
                    remaining -= n
                }
                require(source.read() == -1)
            }
        }
    }

    private fun preview(file: File, destination: File = if (stateModel == "7x") saved7x else saved) {
        message.text = "正在检查并加载模型…"
        val web = try { WebView(context) } catch (_: Exception) { return fail("请更新系统 WebView 后重试") }
        viewer = web
        addView(web, 0, LayoutParams(-1, -1))
        web.setBackgroundColor(paint)
        with(web.settings) {
            allowFileAccess = false
            allowContentAccess = false
            allowFileAccessFromFileURLs = false
            allowUniversalAccessFromFileURLs = false
            blockNetworkLoads = true
            mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
            javaScriptEnabled = true
            // Viewer assets ship inside the APK; never serve a stale
            // cached page after an update.
            cacheMode = WebSettings.LOAD_NO_CACHE
        }
        web.clearCache(true)
        web.setOnLongClickListener { true }
        web.setDownloadListener { _, _, _, _, _ -> }
        web.webViewClient = object : WebViewClient() {
            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest) = true

            override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse {
                val url = request.url.toString()
                val denied = WebResourceResponse("text/plain", "UTF-8", 403, "Denied", emptyMap(), null)
                if (request.method != "GET") return denied
                val mime = when (url) {
                    ORIGIN -> "text/html"
                    ORIGIN + "three.js", ORIGIN + "viewer.js" -> "application/javascript"
                    ORIGIN + "model.glb" -> "model/gltf-binary"
                    else -> return denied
                }
                return try {
                    val stream = if (url == ORIGIN + "model.glb") {
                        if (file.length() !in 32L..LIMIT.toLong()) return denied
                        file.inputStream()
                    } else context.assets.open("localviewer/" + url.removePrefix(ORIGIN).ifEmpty { "index.html" })
                    WebResourceResponse(mime, null, 200, "OK", mapOf("Cache-Control" to "no-store"), stream)
                } catch (_: IOException) { denied }
            }

            override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
                if (viewer === view) fail("渲染中断，请选择更小的模型")
                return true
            }
        }
        web.loadUrl(ORIGIN)
        poll(web, 180, destination)
    }

    // Only the bundled page can report readiness. No native objects are exposed to JS.
    private fun poll(web: WebView, attempts: Int, destination: File) {
        web.postDelayed({
            if (viewer !== web) return@postDelayed
            web.evaluateJavascript("window.modelStatus") { status ->
                if (viewer !== web) return@evaluateJavascript
                when {
                    status == "1" -> {
                        if (pending?.renameTo(destination) == false) return@evaluateJavascript fail("保存失败，请检查可用空间")
                        pending = null
                        loading = false
                        loadedModel = stateModel
                        message.visibility = View.GONE
                        readState()
                        applyDoors()
                    }
                    status == "-2" -> fail("无法启动 WebGL 2，请更新系统 WebView")
                    status == "-1" -> fail("模型无效或超出限制，请选择内嵌贴图的未压缩 GLB")
                    attempts == 0 -> fail("加载超时，请尝试更小的模型")
                    else -> poll(web, attempts - 1, destination)
                }
            }
        }, 250)
    }

    private fun fail(reason: String) {
        closeViewer()
        loading = false
        message.visibility = View.VISIBLE
        message.text = reason
    }
    private fun closeViewer() {
        val web = viewer
        viewer = null
        if (web != null) { removeView(web); web.destroy() }
        pending?.delete()
        pending = null
    }
}
