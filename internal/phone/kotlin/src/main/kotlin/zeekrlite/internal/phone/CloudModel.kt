package zeekrlite.internal.phone

import java.io.File
import java.net.URL
import java.security.MessageDigest
import javax.net.ssl.HttpsURLConnection

// Only the explicitly selected public asset. No car or account identifiers.
private const val URL_001 = "https://raw.githubusercontent.com/Yi-Jiao-Chan/zeekr-001-wrap-studio/main/assets/zeekr001_2025.glb"
private const val FILE_BYTES = 4597592
private const val DIGEST = "0e95127f820c638cbf4d9491e3d15e4bca9ab0eabebf6e07ef6a5a0f40bec570"

private const val MIRROR = "https://cdn.jsdelivr.net/gh/Yi-Jiao-Chan/zeekr-001-wrap-studio@f1c3980d289bef2b4810acb42c5b136b96fba0a8/assets/zeekr001_2025.glb"

internal fun fetch001(target: File) {
    try {
        fetchVerified(URL_001, target)
    } catch (_: Exception) {
        if (Thread.currentThread().isInterrupted) throw InterruptedException()
        fetchVerified(MIRROR, target)
    }
}

private fun fetchVerified(url: String, target: File) {
    val conn = URL(url).openConnection() as HttpsURLConnection
    try {
        conn.instanceFollowRedirects = false
        conn.connectTimeout = 12000
        conn.readTimeout = 20000
        conn.useCaches = false
        conn.setRequestProperty("Accept-Encoding", "identity")
        check(conn.responseCode == 200)
        val sha = MessageDigest.getInstance("SHA-256")
        conn.inputStream.use { source ->
            target.outputStream().use { output ->
                val data = ByteArray(32768)
                var received = 0
                while (true) {
                    check(!Thread.currentThread().isInterrupted)
                    val n = source.read(data)
                    if (n < 0) break
                    received += n
                    check(received <= FILE_BYTES)
                    sha.update(data, 0, n)
                    output.write(data, 0, n)
                }
                check(received == FILE_BYTES)
            }
        }
        check(sha.digest().joinToString("") { "%02x".format(it.toInt() and 255) } == DIGEST)
    } finally {
        conn.disconnect()
    }
}
