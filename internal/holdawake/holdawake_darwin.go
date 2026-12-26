//go:build cgo

// Package holdawake holds a Mac's sleep off from this process itself, so keeping the homelab reachable needs no
// caffeinate beside it.
package holdawake

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <IOKit/pwr_mgt/IOPMLib.h>

static int holdAwake(IOPMAssertionID *id) {
	return IOPMAssertionCreateWithName(kIOPMAssertionTypePreventSystemSleep, kIOPMAssertionLevelOn,
		CFSTR("Homelab Wizard keeps the homelab's apps reachable"), id);
}
*/
import "C"

import "fmt"

// Hold holds sleep off, on power only, until release.
func Hold() (release func(), err error) {
	var id C.IOPMAssertionID
	if r := C.holdAwake(&id); r != 0 {
		return nil, fmt.Errorf("macOS would not hold off sleep (%#x)", uint32(r))
	}
	return func() { C.IOPMAssertionRelease(id) }, nil
}
