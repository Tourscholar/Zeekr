package main

import "testing"

func TestPickPOI(t *testing.T) {
	els := []osmElement{
		{Lat: 30.0005, Lon: 120.0, Tags: map[string]string{"name": "测试路", "highway": "residential"}},
		{Lat: 30.001, Lon: 120.0, Tags: map[string]string{"name": "远处公司", "office": "company"}},
		{Center: &struct {
			Lat float64 `json:"lat"`
			Lon float64 `json:"lon"`
		}{30.0002, 120.0}, Tags: map[string]string{"name": "近处公司", "office": "company"}},
	}
	if got := pickPOI(30.0, 120.0, els); got != "近处公司" {
		t.Fatalf("got %q", got)
	}
	if got := pickPOI(31.0, 121.0, els); got != "" {
		t.Fatalf("far POI picked: %q", got)
	}
}

func TestGCJRoundTrip(t *testing.T) {
	lat, lon := gcjToWGS(30.25, 120.16)
	blat, blon := mapPoint(lat, lon, "wgs84")
	if d := haversine(30.25, 120.16, blat, blon); d > 30 {
		t.Fatalf("round trip drift %f m", d)
	}
}
