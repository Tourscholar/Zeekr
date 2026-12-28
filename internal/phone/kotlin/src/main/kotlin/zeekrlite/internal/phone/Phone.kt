package zeekrlite.internal.phone

import android.content.ComponentName
import android.content.Intent
import com.chaquo.python.Python
import com.chaquo.python.android.AndroidPlatform
import dev.mygo.Native

fun makeReader(): Reader = LocalReader()

private class LocalReader : Reader {
    override fun call(op: String, request: String): String {
        require(op in setOf("sendCode", "login", "vehicles", "status", "flash", "backscreen"))
        if (op == "backscreen") {
            // Push minimal status JSON to the back-screen companion app.
            // Explicit component + INCLUDE_STOPPED so it lands even when
            // the companion process is not running. No Python involved.
            val intent = Intent("app.zeekrlite.backscreen.STATUS")
                .setComponent(ComponentName(
                    "app.zeekrlite.backscreen",
                    "app.zeekrlite.backscreen.StatusReceiver"))
                .putExtra("payload", request)
                .addFlags(Intent.FLAG_INCLUDE_STOPPED_PACKAGES)
            Native.context.sendBroadcast(intent)
            return "{}"
        }
        return try {
            synchronized(Python::class.java) {
                if (!Python.isStarted()) Python.start(AndroidPlatform(Native.context))
            }
            Python.getInstance().getModule("vehicle").callAttr("call", op, request).toString()
        } catch (_: Exception) {
            // Never expose requests or interpreter tracebacks to the host log.
            throw IllegalStateException("Vehicle service unavailable")
        }
    }
}
