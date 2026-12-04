package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation
#include <stdlib.h>
#import <Foundation/Foundation.h>

// importantFree is what macOS's Storage counts as available on the volume
// holding path: the free space and what it can purge for something the
// person asked for (iCloud copies, caches). -1 when it can't say.
static long long importantFree(const char *path) {
	@autoreleasepool {
		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
		NSNumber *n = nil;
		if (![url getResourceValue:&n forKey:NSURLVolumeAvailableCapacityForImportantUsageKey error:nil] || n == nil) return -1;
		return [n longLongValue];
	}
}
*/
import "C"

import "unsafe"

// purgeable is what macOS could free on the volume holding path beyond
// free (the bytes the homelab can write now, statfs's): the part of
// macOS's own "available" it purges when asked. 0 when it says none, or
// can't say.
func purgeable(path string, free uint64) uint64 {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	n := int64(C.importantFree(p))
	if n <= 0 || uint64(n) <= free { // #nosec G115 -- positive
		return 0
	}
	return uint64(n) - free // #nosec G115 -- positive
}
