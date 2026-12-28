package zeekrlite.internal.phone

import android.location.Geocoder
import android.os.Handler
import android.os.Looper
import dev.mygo.Native
import org.json.JSONObject
import java.net.URL
import java.util.Locale
import javax.net.ssl.HttpsURLConnection

fun makePlaceLookup(): PlaceLookup = PlaceLookupClient()

private class PlaceLookupClient : PlaceLookup {
    override fun lookup(lat: Double, lon: Double, placed: (String) -> Unit) {
        val context = Native.context
        Thread {
            val wgs = gcjToWgs(lat, lon)
            val place = androidPlace(context, wgs.first, wgs.second).ifEmpty { osmPlace(wgs.first, wgs.second) }
            Handler(Looper.getMainLooper()).post { placed(place) }
        }.start()
    }
}

internal fun androidPlace(context: android.content.Context, lat: Double, lon: Double): String {
    if (!Geocoder.isPresent()) return ""
    return try {
        val hit = Geocoder(context, Locale.CHINA).getFromLocation(lat, lon, 1)?.firstOrNull() ?: return ""
        listOf(hit.thoroughfare, hit.subLocality, hit.locality).filter { !it.isNullOrBlank() }.distinct().joinToString(" ")
    } catch (_: Exception) {
        ""
    }
}

internal fun osmPlace(lat: Double, lon: Double): String {
    val url = "https://nominatim.openstreetmap.org/reverse?format=jsonv2&accept-language=zh-CN&zoom=18&lat=$lat&lon=$lon"
    val conn = URL(url).openConnection() as HttpsURLConnection
    return try {
        conn.connectTimeout = 8000
        conn.readTimeout = 8000
        conn.setRequestProperty("User-Agent", "ZeekrLite/0.5.9")
        conn.setRequestProperty("Accept-Language", "zh-CN")
        if (conn.responseCode != 200) return ""
        val body = conn.inputStream.bufferedReader().use { it.readText() }
        val address = JSONObject(body).optJSONObject("address") ?: return ""
        listOf("road", "suburb", "city", "town", "county").map { address.optString(it) }.filter { it.isNotBlank() }.distinct().take(2).joinToString(" ")
    } catch (_: Exception) {
        ""
    } finally {
        conn.disconnect()
    }
}
