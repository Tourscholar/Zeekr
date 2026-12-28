// Package phone connects the native app to its on-device SMS client.
package phone

import "github.com/egoist/mygo/native"

// Reader executes a read-only operation on a worker thread.
//
//mygo:native
type Reader interface {
	Call(op, request string) (string, error)
}

// CarStage owns the dashboard's interactive vehicle surface.
//
//mygo:native
type CarStage interface {
	native.View
	Reset()
	ImportModel() error
}

// PlaceLookup turns a GCJ-02 point into a short address.
//
//mygo:native
type PlaceLookup interface {
	Lookup(lat, lon float64, placed func(place string))
}

// PlaceMap shows the car, and the phone when location is allowed.
// Coordinates are GCJ-02, matching the map tiles.
// placed receives a short address, or empty when none was found.
//
//mygo:native
//mygo:mainthread
type PlaceMap interface {
	native.View
	Show(lat, lon float64, placed func(place string))
	Close()
}
