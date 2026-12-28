package main

import (
	"encoding/json"
	"time"

	"zeekrlite/internal/phone"
)

// Back-screen companion sync: after each successful refresh, push a
// minimal status JSON to the back-screen app (app.zeekrlite.backscreen)
// via the Kotlin host, which sends an explicit broadcast. The companion
// never logs in itself, so there is no single-session kick. Only
// range/battery/lock/charge state leave this app — no VIN, no position,
// no tokens. Failures are silent: the companion is optional.
//
// NOTE: requires the Kotlin host change in Phone.kt (op "backscreen"
// intercepted before Python) to be included in the next main-app build;
// until then the host rejects the unknown op and this is a no-op.

type backscreenPayload struct {
	RangeKm    *float64 `json:"rangeKm,omitempty"`
	BatteryPct *float64 `json:"batteryPct,omitempty"`
	Locked     *bool    `json:"locked,omitempty"`
	Charging   *bool    `json:"charging,omitempty"`
	Plugged    *bool    `json:"plugged,omitempty"`
	UpdatedAt  int64    `json:"updatedAt"`
	Source     string   `json:"source"`
}

var backscreenReader phone.Reader

func (a *app) publishBackscreen() {
	s := a.status
	updated := s.Updated
	if updated.IsZero() {
		updated = a.checked
	}
	if updated.IsZero() {
		updated = time.Now()
	}
	payload, err := json.Marshal(backscreenPayload{
		RangeKm:    s.Range,
		BatteryPct: s.Battery,
		Locked:     s.Locked,
		Charging:   s.Charging,
		Plugged:    s.Plugged,
		UpdatedAt:  updated.UnixMilli(),
		Source:     "zeekrlite",
	})
	if err != nil {
		return
	}
	go func() {
		if backscreenReader == nil {
			r, err := phone.NewReader()
			if err != nil {
				return
			}
			backscreenReader = r
		}
		// Best-effort: companion may not be installed.
		_, _ = backscreenReader.Call("backscreen", string(payload))
	}()
}
