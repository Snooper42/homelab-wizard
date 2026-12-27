package main

/*
#cgo LDFLAGS: -framework Cocoa
#include "zoom_darwin.h"
*/
import "C"

import (
	"context"
	"log"
)

//export zoomFrame
func zoomFrame(x, screenX, screenW C.double, toX, toW *C.double) {
	fitX, fitW := zoomed(float64(x), float64(screenX), float64(screenW))
	*toX, *toW = C.double(fitX), C.double(fitW)
}

// zoomHooks is before the window opens, which may be zoomed as it does.
func zoomHooks() {
	if C.zoomWails() != 0 {
		log.Print("the window library changed: a zoomed window fills the screen")
	}
	windowFill = func(context.Context) { C.zoomWhole() }
}

// zoomButton is once the window is there.
func zoomButton() { C.zoomGreen() }
