package dev.mygo

import android.Manifest
import android.graphics.Color
import androidx.camera.core.Camera
import androidx.camera.core.CameraSelector
import androidx.camera.core.FocusMeteringAction
import androidx.camera.core.ImageCapture
import androidx.camera.core.ImageCaptureException
import androidx.camera.core.Preview
import androidx.camera.core.UseCase
import androidx.camera.core.resolutionselector.AspectRatioStrategy
import androidx.camera.core.resolutionselector.ResolutionSelector
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.core.content.ContextCompat
import androidx.lifecycle.LifecycleOwner
import androidx.lifecycle.Observer
import org.json.JSONObject
import java.io.File
import java.util.concurrent.TimeUnit

class CameraViewPlugin : MyGoPlugin {
    private class Cam(val id: Long, val view: PreviewView, var desiredZoom: Float) {
        var appliedZoom = 1f
        var provider: ProcessCameraProvider? = null
        var camera: Camera? = null
        lateinit var capture: ImageCapture
        var useCases: Array<UseCase> = emptyArray()
        var bound = false
        var disposed = false
        var error = "the camera is not running"
        var initialFocus: Observer<PreviewView.StreamState>? = null
    }

    private val cams = HashMap<Long, Cam>()

    init {
        PluginHost.registerView("camview") { context, id, args ->
            val view = PreviewView(context).apply {
                setBackgroundColor(Color.BLACK)
                implementationMode = PreviewView.ImplementationMode.COMPATIBLE
                scaleType = PreviewView.ScaleType.FIT_CENTER
            }
            val c = Cam(id, view, args.optDouble("zoom", 1.0).toFloat().coerceAtLeast(1f))
            cams[id] = c
            start(c)
            view
        }
    }

    private fun start(c: Cam) {
        PluginHost.requestPermissions(arrayOf(Manifest.permission.CAMERA)) { granted ->
            if (c.disposed) return@requestPermissions
            if (!granted) {
                fail(c, "the app may not use the camera")
                return@requestPermissions
            }
            val ctx = PluginHost.context
            val future = ProcessCameraProvider.getInstance(ctx)
            future.addListener({
                if (c.disposed) return@addListener
                val owner = PluginHost.activity as? LifecycleOwner
                if (owner == null) {
                    fail(c, "no window to show the camera in")
                    return@addListener
                }
                runCatching {
                    val provider = future.get()
                    c.provider = provider
                    val selector = ResolutionSelector.Builder()
                        .setAspectRatioStrategy(AspectRatioStrategy.RATIO_4_3_FALLBACK_AUTO_STRATEGY)
                        .build()
                    val preview = Preview.Builder().setResolutionSelector(selector).build().also {
                        it.surfaceProvider = c.view.surfaceProvider
                    }
                    c.capture = ImageCapture.Builder().setResolutionSelector(selector)
                        .setCaptureMode(ImageCapture.CAPTURE_MODE_MINIMIZE_LATENCY).build()
                    c.view.display?.rotation?.let { c.capture.targetRotation = it }
                    c.useCases = arrayOf(preview, c.capture)
                    c.camera = provider.bindToLifecycle(owner, CameraSelector.DEFAULT_BACK_CAMERA, *c.useCases)
                    c.bound = true
                    applyZoom(c, null)
                    // Wait for the first frame so the metering transform is ready.
                    val observer = Observer<PreviewView.StreamState> { state ->
                        if (state == PreviewView.StreamState.STREAMING) {
                            cancelInitialFocus(c)
                            c.view.post { focusAt(c, 0.5f, 0.46f, null) }
                        }
                    }
                    c.initialFocus = observer
                    c.view.previewStreamState.observe(owner, observer)
                }.onFailure { fail(c, it.toString()) }
            }, ContextCompat.getMainExecutor(ctx))
        }
    }

    private fun fail(c: Cam, message: String) {
        c.error = message
        PluginHost.emit("camview", "error", JSONObject().put("id", c.id).put("error", message))
    }

    private fun cancelInitialFocus(c: Cam) {
        c.initialFocus?.let { c.view.previewStreamState.removeObserver(it) }
        c.initialFocus = null
    }

    private fun focusAt(c: Cam, x: Float, y: Float, reply: PluginReply?) {
        val cam = c.camera
        if (!c.bound || cam == null || c.view.width <= 0 || c.view.height <= 0) {
            reply?.success(JSONObject().put("focused", false))
            return
        }
        val px = x.coerceIn(0f, 1f) * c.view.width
        val py = y.coerceIn(0f, 1f) * c.view.height
        val point = c.view.meteringPointFactory.createPoint(px, py, 0.15f)
        val action = FocusMeteringAction.Builder(point, FocusMeteringAction.FLAG_AF or FocusMeteringAction.FLAG_AE)
            .setAutoCancelDuration(4, TimeUnit.SECONDS).build()
        val future = cam.cameraControl.startFocusAndMetering(action)
        future.addListener({
            // A newer tap cancels the previous action.
            val ok = runCatching { future.get().isFocusSuccessful }.getOrDefault(false)
            reply?.success(JSONObject().put("focused", ok))
        }, ContextCompat.getMainExecutor(PluginHost.context))
    }

    private fun applyZoom(c: Cam, reply: PluginReply?) {
        val cam = c.camera
        if (cam == null) {
            reply?.success(JSONObject().put("applied", 1.0))
            return
        }
        val state = cam.cameraInfo.zoomState.value
        // Avoid compounding partial hardware zoom (e.g. 1.5x) with 2x software fallback.
        val target = if (state == null || (c.desiredZoom >= 1.9f && state.maxZoomRatio < 1.9f)) {
            1f
        } else {
            c.desiredZoom.coerceIn(state.minZoomRatio, state.maxZoomRatio)
        }
        val future = cam.cameraControl.setZoomRatio(target)
        future.addListener({
            val ok = runCatching { future.get(); true }.getOrDefault(false)
            val live = cam.cameraInfo.zoomState.value?.zoomRatio ?: if (ok) target else c.appliedZoom
            c.appliedZoom = if (ok) target else live
            PluginHost.emit("camview", "zoom", JSONObject().put("id", c.id)
                .put("desired", c.desiredZoom.toDouble()).put("applied", c.appliedZoom.toDouble()))
            reply?.success(JSONObject().put("applied", c.appliedZoom.toDouble()))
        }, ContextCompat.getMainExecutor(PluginHost.context))
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        val id = args.optLong("id")
        val c = cams[id]
        if (c == null) {
            reply.failure(PluginFailure("NoView"))
            return
        }
        when (method) {
            "focus" -> {
                cancelInitialFocus(c)
                focusAt(c, args.optDouble("x", 0.5).toFloat(), args.optDouble("y", 0.5).toFloat(), reply)
            }
            "setZoom" -> {
                c.desiredZoom = args.optDouble("ratio", 1.0).toFloat().coerceAtLeast(1f)
                applyZoom(c, reply)
            }
            "takePhoto" -> {
                if (!c.bound) {
                    reply.failure(PluginFailure("NoCamera", c.error))
                    return
                }
                val ctx = PluginHost.context
                c.view.display?.rotation?.let { c.capture.targetRotation = it }
                val f = File(ctx.cacheDir, "${System.nanoTime()}.jpg")
                val zoom = (c.camera?.cameraInfo?.zoomState?.value?.zoomRatio ?: c.appliedZoom).toDouble()
                c.capture.takePicture(ImageCapture.OutputFileOptions.Builder(f).build(), ContextCompat.getMainExecutor(ctx),
                    object : ImageCapture.OnImageSavedCallback {
                        override fun onImageSaved(r: ImageCapture.OutputFileResults) {
                            reply.success(JSONObject().put("path", f.absolutePath).put("zoom", zoom))
                        }
                        override fun onError(e: ImageCaptureException) {
                            f.delete()
                            reply.failure(PluginFailure("Failed", e.toString()))
                        }
                    })
            }
            "dispose" -> {
                c.disposed = true
                c.bound = false
                c.camera = null
                cams.remove(id)
                cancelInitialFocus(c)
                if (c.useCases.isNotEmpty()) c.provider?.unbind(*c.useCases)
                reply.success(null)
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }
}
