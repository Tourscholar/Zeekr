package main

import (
	"testing"
	"time"
	z "zeekrlite/internal/zeekr"
)

func TestRefreshKeepsNewerVehicleReport(t *testing.T) {
	stamp := time.Date(2026, 12, 25, 14, 7, 0, 0, time.FixedZone("CST", 8*3600))
	checked := stamp.Add(16*time.Minute + 40*time.Second)
	a := app{}
	a.accept(z.Status{Updated: stamp}, checked)
	if !a.checked.Equal(checked) || !a.status.Updated.Equal(stamp) || a.result != "" {
		t.Fatal("query time was not kept")
	}
	power := 7.2
	a.accept(z.Status{Updated: stamp, Power: &power}, checked.Add(time.Minute))
	if !a.checked.After(checked) || !a.status.Updated.Equal(stamp) || a.status.Power == nil {
		t.Fatal("same stamp refresh dropped newer fields")
	}
	a.accept(z.Status{Updated: stamp.Add(-time.Minute)}, checked.Add(2*time.Minute))
	if !a.status.Updated.Equal(stamp) {
		t.Fatal("older report replaced dashboard")
	}
	a.accept(z.Status{Updated: checked}, checked.Add(3*time.Minute))
	if !a.status.Updated.Equal(checked) {
		t.Fatal("new report ignored")
	}
}
