package main

import "math"

// mapPoint converts a reported fix to GCJ-02 for the Amap tiles.
// Only an explicitly WGS84 fix is shifted. The China backend reports
// GCJ-02 (marsCoordinates) for the official app, so an unknown frame is
// left as reported instead of being shifted a second time.
func mapPoint(lat, lon float64, system string) (float64, float64) {
	if system != "wgs84" || outsideChina(lat, lon) {
		return lat, lon
	}
	dLat, dLon := gcjDelta(lat, lon)
	return lat + dLat, lon + dLon
}

func outsideChina(lat, lon float64) bool {
	return lon < 72.004 || lon > 137.8347 || lat < 0.8293 || lat > 55.8271
}

func gcjDelta(lat, lon float64) (float64, float64) {
	x, y := lon-105, lat-35
	dLat := -100 + 2*x + 3*y + 0.2*y*y + 0.1*x*y + 0.2*math.Sqrt(math.Abs(x))
	dLat += (20*math.Sin(6*x*math.Pi) + 20*math.Sin(2*x*math.Pi)) * 2 / 3
	dLat += (20*math.Sin(y*math.Pi) + 40*math.Sin(y/3*math.Pi)) * 2 / 3
	dLat += (160*math.Sin(y/12*math.Pi) + 320*math.Sin(y*math.Pi/30)) * 2 / 3
	dLon := 300 + x + 2*y + 0.1*x*x + 0.1*x*y + 0.1*math.Sqrt(math.Abs(x))
	dLon += (20*math.Sin(6*x*math.Pi) + 20*math.Sin(2*x*math.Pi)) * 2 / 3
	dLon += (20*math.Sin(x*math.Pi) + 40*math.Sin(x/3*math.Pi)) * 2 / 3
	dLon += (150*math.Sin(x/12*math.Pi) + 300*math.Sin(x/30*math.Pi)) * 2 / 3
	rad := lat / 180 * math.Pi
	magic := math.Sin(rad)
	magic = 1 - 0.00669342162296594323*magic*magic
	sqrt := math.Sqrt(magic)
	dLat = (dLat * 180) / ((6335552.717000426 / (magic * sqrt)) * math.Pi)
	dLon = (dLon * 180) / (6378245 / sqrt * math.Cos(rad) * math.Pi)
	return dLat, dLon
}

func hasFix(lat, lon *float64) bool {
	return lat != nil && lon != nil && !math.IsNaN(*lat) && !math.IsNaN(*lon) && !math.IsInf(*lat, 0) && !math.IsInf(*lon, 0)
}
