package main

import "testing"

func TestMapPointLeavesGCJ02(t *testing.T) {
	lat, lon := mapPoint(30, 120, "gcj02")
	if lat != 30 || lon != 120 {
		t.Fatal("gcj02 point moved")
	}
}

func TestMapPointShiftsWGS84(t *testing.T) {
	lat, lon := mapPoint(30, 120, "wgs84")
	if lat == 30 && lon == 120 {
		t.Fatal("wgs84 point was not converted")
	}
	if lat < 29.9 || lat > 30.1 || lon < 119.9 || lon > 120.1 {
		t.Fatal("converted point left the expected area")
	}
}

func TestMapPointLeavesUnknownFrame(t *testing.T) {
	lat, lon := mapPoint(30, 120, "")
	if lat != 30 || lon != 120 {
		t.Fatal("unknown-frame point moved")
	}
}

func TestHasFixRejectsMissingCoordinates(t *testing.T) {
	if hasFix(nil, nil) {
		t.Fatal("missing fix accepted")
	}
	lat, lon := 30.0, 120.0
	if !hasFix(&lat, &lon) {
		t.Fatal("reported fix rejected")
	}
}
