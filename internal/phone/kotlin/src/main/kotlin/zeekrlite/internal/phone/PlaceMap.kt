package zeekrlite.internal.phone

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.location.Geocoder
import android.location.Location
import android.location.LocationListener
import android.location.LocationManager
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.widget.FrameLayout
import com.amap.api.maps.AMap
import com.amap.api.maps.CameraUpdateFactory
import com.amap.api.maps.MapsInitializer
import com.amap.api.maps.MapView
import com.amap.api.maps.model.BitmapDescriptorFactory
import com.amap.api.maps.model.LatLng
import com.amap.api.maps.model.Marker
import com.amap.api.maps.model.MarkerOptions
import dev.mygo.Native
import org.json.JSONObject
import java.net.URL
import java.util.Locale
import javax.net.ssl.HttpsURLConnection
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.sin
import kotlin.math.sqrt

fun makePlaceMap(): PlaceMap = PlaceMapView()

private class PlaceMapView : FrameLayout(Native.activity ?: Native.context), PlaceMap, LocationListener {
    private val mapView: MapView
    private val map: AMap
    private var car: Marker? = null
    private var me: Marker? = null
    private var watching = false
    private var asks = 0
    private var closed = false
    private val pulse = object : Runnable {
        override fun run() {
            if (closed || car == null) return
            val t = (System.currentTimeMillis() % 1400L) / 1400f
            car?.setIcon(BitmapDescriptorFactory.fromBitmap(pulseIcon(t)))
            postDelayed(this, 40)
        }
    }

    init {
        MapsInitializer.updatePrivacyShow(context, true, true)
        MapsInitializer.updatePrivacyAgree(context, true)
        mapView = MapView(context)
        mapView.onCreate(null)
        map = mapView.map
        map.mapType = AMap.MAP_TYPE_NORMAL
        map.uiSettings.isZoomControlsEnabled = false
        map.uiSettings.isCompassEnabled = false
        map.uiSettings.isScaleControlsEnabled = true
        addView(mapView, -1, -1)
        mapView.onResume()
    }

    override fun show(lat: Double, lon: Double, placed: (String) -> Unit) {
        val at = LatLng(lat, lon)
        val existing = car
        if (existing == null) {
            car = map.addMarker(MarkerOptions().position(at).anchor(0.5f, 0.5f).icon(BitmapDescriptorFactory.fromBitmap(pulseIcon(0f))).title("车辆"))
            removeCallbacks(pulse)
            post(pulse)
        } else {
            existing.position = at
        }
        map.moveCamera(CameraUpdateFactory.newLatLngZoom(at, 18f))
        follow()
        lookup(lat, lon, placed)
    }

    override fun close() {
        closed = true
        removeCallbacks(pulse)
        stop()
        mapView.onPause()
        mapView.onDestroy()
    }

    private fun follow() {
        if (closed) return
        val host = Native.activity ?: return
        val fine = host.checkSelfPermission(Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED
        val coarse = host.checkSelfPermission(Manifest.permission.ACCESS_COARSE_LOCATION) == PackageManager.PERMISSION_GRANTED
        if (!fine && !coarse) {
            if (asks == 0) host.requestPermissions(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION), 71)
            asks++
            if (asks < 20) postDelayed({ if (!watching) follow() }, 800)
            return
        }
        if (watching) return
        val manager = context.getSystemService(Context.LOCATION_SERVICE) as LocationManager
        val provider = when {
            fine && manager.isProviderEnabled(LocationManager.GPS_PROVIDER) -> LocationManager.GPS_PROVIDER
            manager.isProviderEnabled(LocationManager.NETWORK_PROVIDER) -> LocationManager.NETWORK_PROVIDER
            else -> return
        }
        watching = true
        manager.getLastKnownLocation(provider)?.let { onLocationChanged(it) }
        manager.requestLocationUpdates(provider, 4000L, 5f, this)
    }

    private fun stop() {
        if (!watching) return
        watching = false
        val manager = context.getSystemService(Context.LOCATION_SERVICE) as LocationManager
        manager.removeUpdates(this)
    }

    override fun onLocationChanged(location: Location) {
        val shifted = wgs84ToGcj(location.latitude, location.longitude)
        val at = LatLng(shifted.first, shifted.second)
        val existing = me
        if (existing == null) {
            me = map.addMarker(MarkerOptions().position(at).anchor(0.5f, 0.5f).icon(BitmapDescriptorFactory.fromBitmap(meIcon())).title("我"))
        } else {
            existing.position = at
        }
    }

    @Deprecated("Deprecated in Java")
    override fun onStatusChanged(provider: String?, status: Int, extras: Bundle?) {}
    override fun onProviderEnabled(provider: String) {}
    override fun onProviderDisabled(provider: String) {}

    private fun lookup(lat: Double, lon: Double, placed: (String) -> Unit) {
        Thread {
            val wgs = gcjToWgs(lat, lon)
            val place = androidPlace(context, wgs.first, wgs.second).ifEmpty { osmPlace(wgs.first, wgs.second) }
            Handler(Looper.getMainLooper()).post { if (!closed) placed(place) }
        }.start()
    }

    private fun pulseIcon(t: Float): Bitmap {
        val size = 128
        val bmp = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bmp)
        val wave = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = 4f
            color = Color.argb(((1f - t) * 180).toInt(), 232, 64, 48)
        }
        val core = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.rgb(232, 64, 48) }
        val ring = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.WHITE }
        canvas.drawCircle(64f, 64f, 18f + t * 42f, wave)
        canvas.drawCircle(64f, 64f, 16f, ring)
        canvas.drawCircle(64f, 64f, 11f, core)
        return bmp
    }

    private fun meIcon(): Bitmap {
        val size = 84
        val bmp = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bmp)
        val ring = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.WHITE }
        val fill = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.rgb(46, 125, 255) }
        val mark = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.WHITE }
        canvas.drawCircle(42f, 42f, 34f, ring)
        canvas.drawCircle(42f, 42f, 28f, fill)
        canvas.drawCircle(42f, 32f, 8f, mark)
        canvas.drawRoundRect(30f, 42f, 54f, 60f, 10f, 10f, mark)
        return bmp
    }
}

internal fun gcjToWgs(lat: Double, lon: Double): Pair<Double, Double> {
    if (lon < 72.004 || lon > 137.8347 || lat < 0.8293 || lat > 55.8271) return lat to lon
    val d = gcjDelta(lat, lon)
    return lat - d.first to lon - d.second
}

private fun wgs84ToGcj(lat: Double, lon: Double): Pair<Double, Double> {
    if (lon < 72.004 || lon > 137.8347 || lat < 0.8293 || lat > 55.8271) return lat to lon
    val d = gcjDelta(lat, lon)
    return lat + d.first to lon + d.second
}

private fun gcjDelta(lat: Double, lon: Double): Pair<Double, Double> {
    val x = lon - 105
    val y = lat - 35
    var dLat = -100 + 2 * x + 3 * y + 0.2 * y * y + 0.1 * x * y + 0.2 * sqrt(abs(x))
    dLat += (20 * sin(6 * x * Math.PI) + 20 * sin(2 * x * Math.PI)) * 2 / 3
    dLat += (20 * sin(y * Math.PI) + 40 * sin(y / 3 * Math.PI)) * 2 / 3
    dLat += (160 * sin(y / 12 * Math.PI) + 320 * sin(y * Math.PI / 30)) * 2 / 3
    var dLon = 300 + x + 2 * y + 0.1 * x * x + 0.1 * x * y + 0.1 * sqrt(abs(x))
    dLon += (20 * sin(6 * x * Math.PI) + 20 * sin(2 * x * Math.PI)) * 2 / 3
    dLon += (20 * sin(x * Math.PI) + 40 * sin(x / 3 * Math.PI)) * 2 / 3
    dLon += (150 * sin(x / 12 * Math.PI) + 300 * sin(x / 30 * Math.PI)) * 2 / 3
    val rad = lat / 180 * Math.PI
    var magic = sin(rad)
    magic = 1 - 0.00669342162296594323 * magic * magic
    val sqrtMagic = sqrt(magic)
    dLat = (dLat * 180) / ((6335552.717000426 / (magic * sqrtMagic)) * Math.PI)
    dLon = (dLon * 180) / (6378245 / sqrtMagic * cos(rad) * Math.PI)
    return dLat to dLon
}
