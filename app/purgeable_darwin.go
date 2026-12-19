package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation
#include <stdio.h>
#include <stdlib.h>
#import <Foundation/Foundation.h>

// importantFree is what macOS's Storage counts as available on the volume
// holding path: the free space and what it can purge for something the
// person asked for (iCloud copies, caches). -1 when it can't say, with
// macOS's reason in why.
static long long importantFree(const char *path, char *why, int size) {
	@autoreleasepool {
		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
		NSNumber *n = nil;
		NSError *err = nil;
		if (![url getResourceValue:&n forKey:NSURLVolumeAvailableCapacityForImportantUsageKey error:&err] || n == nil) {
			if (err != nil) snprintf(why, size, "%s", [[err description] UTF8String]);
			return -1;
		}
		return [n longLongValue];
	}
}
*/
import "C"

import (
	"unsafe"

	"github.com/Snooper42/homelab-wizard/internal/diskspace"
)

// Every free figure the app shows (Home, Analytics, Storage, Setup) is
// macOS's own available, read here through Foundation rather than by the
// CLI's osascript: the owner's Mac said 47 GB free in the app and 191 GB in
// System Settings (Dec 19).
func init() {
	diskspace.ImportantUsage = func(path string) (uint64, bool) {
		n, _ := importantFree(path)
		return uint64(max(n, 0)), n > 0 // #nosec G115 -- not negative
	}
}

// purgeable is what macOS could free on the volume holding path beyond
// free (the bytes the homelab can write now, statfs's): the part of
// macOS's own "available" it purges when asked. 0 when it says none, or
// can't say.
func purgeable(path string, free uint64) uint64 {
	n, _ := importantFree(path)
	if n <= 0 || uint64(n) <= free { // #nosec G115 -- positive
		return 0
	}
	return uint64(n) - free // #nosec G115 -- positive
}

// importantFree is macOS's available for important use on the volume
// holding path, and when it can't say (-1), its reason.
func importantFree(path string) (int64, string) {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	why := (*C.char)(C.calloc(512, 1))
	defer C.free(unsafe.Pointer(why))
	return int64(C.importantFree(p, why, 512)), C.GoString(why)
}
