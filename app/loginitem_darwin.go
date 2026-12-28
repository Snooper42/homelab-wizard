package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework ServiceManagement
#import <Foundation/Foundation.h>
#import <ServiceManagement/ServiceManagement.h>
#include <stdlib.h>

// The agent as this app's login item: SMAppService (macOS 13 and later)
// with the plist in Contents/Library/LaunchAgents. -1 where there is none.
static int loginItemStatus(void) {
	if (@available(macOS 13.0, *)) {
		return (int)[SMAppService agentServiceWithPlistName:@"com.homelab.agent.plist"].status;
	}
	return -1;
}

// loginItemChange registers (on 1) or unregisters (on 0) it; the error's
// words, or NULL.
static char *loginItemChange(int on) {
	if (@available(macOS 13.0, *)) {
		SMAppService *s = [SMAppService agentServiceWithPlistName:@"com.homelab.agent.plist"];
		NSError *err = nil;
		BOOL ok = on ? [s registerAndReturnError:&err] : [s unregisterAndReturnError:&err];
		if (ok) return NULL;
		return strdup(err ? [NSString stringWithFormat:@"%@ (%@ %ld)", err.localizedDescription, err.domain, (long)err.code].UTF8String : "failed");
	}
	return strdup("SMAppService needs macOS 13 or later");
}

// The app itself, opened at login.
static int openAtLoginStatus(void) {
	if (@available(macOS 13.0, *)) return (int)SMAppService.mainAppService.status;
	return -1;
}

static char *openAtLoginChange(int on) {
	if (@available(macOS 13.0, *)) {
		NSError *err = nil;
		SMAppService *s = SMAppService.mainAppService;
		if (on ? [s registerAndReturnError:&err] : [s unregisterAndReturnError:&err]) return NULL;
		return strdup(err ? [NSString stringWithFormat:@"%@ (%@ %ld)", err.localizedDescription, err.domain, (long)err.code].UTF8String : "failed");
	}
	return strdup("SMAppService needs macOS 13 or later");
}

// loginItemsOpen shows System Settings › General › Login Items.
static void loginItemsShow(void) {
	if (@available(macOS 13.0, *)) [SMAppService openSystemSettingsLoginItems];
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

// SMAppService's states for the login item.
const (
	itemNone             = -1 // macOS 12 or earlier
	itemNotRegistered    = 0
	itemEnabled          = 1
	itemRequiresApproval = 2
	itemNotFound         = 3
)

func loginItemState() int { return int(C.loginItemStatus()) }

func loginItemsOpen() { C.loginItemsShow() }

func loginItemSet(on bool) error { return said(C.loginItemChange(cBool(on))) }

func openAtLoginState() int { return int(C.openAtLoginStatus()) }

func openAtLoginSet(on bool) error { return said(C.openAtLoginChange(cBool(on))) }

func cBool(on bool) C.int {
	if on {
		return 1
	}
	return 0
}

func said(msg *C.char) error {
	if msg != nil {
		defer C.free(unsafe.Pointer(msg))
		return errors.New(C.GoString(msg))
	}
	return nil
}
