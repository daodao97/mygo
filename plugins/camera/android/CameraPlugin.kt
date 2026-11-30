package dev.mygo

import android.Manifest
import android.content.Context
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageCapture
import androidx.camera.core.ImageCaptureException
import androidx.camera.core.Preview
import androidx.camera.core.UseCase
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.core.content.ContextCompat
import androidx.lifecycle.LifecycleOwner
import org.json.JSONObject
import java.io.File

class CameraPlugin : MyGoPlugin {
    private class Cam(val view: PreviewView) {
        val capture = ImageCapture.Builder().build()
        var useCases: Array<UseCase> = emptyArray()
        var bound = false
        var disposed = false
        var error = "the camera is not running"
    }

    private val cams = HashMap<Long, Cam>()

    init {
        PluginHost.registerView("camera") { context, id, args ->
            val v = PreviewView(context)
            // A texture, for it to show under the surface that draws over it.
            v.implementationMode = PreviewView.ImplementationMode.COMPATIBLE
            val c = Cam(v)
            cams[id] = c
            start(c, args.optBoolean("front"))
            v
        }
    }

    private fun start(c: Cam, front: Boolean) {
        PluginHost.requestPermissions(arrayOf(Manifest.permission.CAMERA)) { granted ->
            if (c.disposed) {
                return@requestPermissions
            }
            if (!granted) {
                c.error = "the app may not use the camera"
                return@requestPermissions
            }
            val ctx = PluginHost.context
            val future = ProcessCameraProvider.getInstance(ctx)
            future.addListener({
                if (c.disposed) {
                    return@addListener
                }
                val owner = PluginHost.activity as? LifecycleOwner
                if (owner == null) {
                    c.error = "no window to show the camera in"
                    return@addListener
                }
                val preview = Preview.Builder().build().also { it.surfaceProvider = c.view.surfaceProvider }
                val which = if (front) CameraSelector.DEFAULT_FRONT_CAMERA else CameraSelector.DEFAULT_BACK_CAMERA
                val cases = arrayOf<UseCase>(preview, c.capture)
                c.useCases = cases
                runCatching {
                    future.get().bindToLifecycle(owner, which, *cases)
                    c.bound = true
                }.onFailure {
                    c.error = it.toString()
                    android.util.Log.e("mygo", "camera: $it")
                }
            }, ContextCompat.getMainExecutor(ctx))
        }
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        val id = args.optLong("id")
        val c = cams[id]
        if (c == null) {
            reply.failure(PluginFailure("NoView"))
            return
        }
        when (method) {
            "takePhoto" -> {
                if (!c.bound) {
                    reply.failure(PluginFailure("NoCamera", c.error))
                    return
                }
                val ctx = PluginHost.context
                val f = File(ctx.cacheDir, "${System.nanoTime()}.jpg")
                c.capture.takePicture(ImageCapture.OutputFileOptions.Builder(f).build(), ContextCompat.getMainExecutor(ctx),
                    object : ImageCapture.OnImageSavedCallback {
                        override fun onImageSaved(r: ImageCapture.OutputFileResults) = reply.success(JSONObject().put("path", f.absolutePath))
                        override fun onError(e: ImageCaptureException) = reply.failure(PluginFailure("Failed", e.toString()))
                    })
            }
            "dispose" -> {
                c.disposed = true
                c.bound = false
                cams.remove(id)
                if (c.useCases.isNotEmpty()) {
                    runCatching { ProcessCameraProvider.getInstance(PluginHost.context).get().unbind(*c.useCases) }
                }
                reply.success(null)
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }
}
