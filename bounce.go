package main

import (
	_ "unsafe"

	_ "github.com/egoist/mygo/ui"
)

// Android stretches the page past its ends. Bounce keeps the pull to
// refresh, without stretching the dashboard.
//
//go:linkname overscrollKind github.com/egoist/mygo/ui.overscrollKind
var overscrollKind uint8

func init() {
	// 1 is the bounce used on iOS. 2 is Android's stretch.
	overscrollKind = 1
}
