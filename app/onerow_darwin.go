package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#import <Cocoa/Cocoa.h>
#import <objc/runtime.h>
#include <stdlib.h>
#include "rowpage_darwin.h"
#include "rowquit_darwin.h"

extern void rowClosed(void);
extern void rowReopened(void);
extern void rowLogout(void);
extern void rowOnMain(int id);

static void rowDock(int show) {
	void (^set)(void) = ^{
		if (show) { [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular]; return; }
		[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
	};
	if (NSThread.isMainThread) set(); else dispatch_sync(dispatch_get_main_queue(), set);
}

// rowAtLogin is whether macOS opened this app at login (Login Items), which it says only in the message that opens it:
// the app runs just long enough to read it.
static int rowAtLogin(void) {
	__block int login = 0;
	[NSApplication sharedApplication];
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
	id seen = [NSNotificationCenter.defaultCenter addObserverForName:NSApplicationDidFinishLaunchingNotification object:nil queue:nil usingBlock:^(NSNotification *n) {
		NSAppleEventDescriptor *e = NSAppleEventManager.sharedAppleEventManager.currentAppleEvent;
		login = e.eventID == 'oapp' && [e paramDescriptorForKeyword:'prdt'].enumCodeValue == 'lgit';
		[NSApp stop:nil]; // takes effect after an event
		[NSApp postEvent:[NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0] atStart:YES];
	}];
	[NSApp run];
	[NSNotificationCenter.defaultCenter removeObserver:seen];
	return login;
}

static void rowMain(int id) { dispatch_async(dispatch_get_main_queue(), ^{ rowOnMain(id); }); }

// Leaves full screen first: a window ordered out of it leaves an empty black space behind.
static void rowPutAway(NSWindow *w) {
	if (!(w.styleMask & NSWindowStyleMaskFullScreen)) { [w orderOut:nil]; rowClosed(); return; }
	__block id seen = [NSNotificationCenter.defaultCenter addObserverForName:NSWindowDidExitFullScreenNotification
		object:w queue:NSOperationQueue.mainQueue usingBlock:^(NSNotification *n) {
			[w orderOut:nil];
			rowClosed();
			[NSNotificationCenter.defaultCenter removeObserver:seen]; // last: this block may go with it
		}];
	[w toggleFullScreen:nil];
}

// rowHooks teaches Wails' window and app what they have no option for: the red button puts the window away (Wails takes
// it for Quit), the Dock or Finder opening the app brings it back, an app started at login shows no Dock icon and takes
// no keyboard, and logging out, restarting or shutting down is never held back (Wails refuses every quit, to ask first).
// -1 where Wails no longer has the class, which the app says rather than misbehave.
static int rowHooks(void) {
	Class window = NSClassFromString(@"WindowDelegate"), app = NSClassFromString(@"AppDelegate");
	SEL close = @selector(windowShouldClose:), will = @selector(applicationWillFinishLaunching:), did = @selector(applicationDidFinishLaunching:);
	SEL quit = @selector(applicationShouldTerminate:);
	if (!window || !app || !class_getInstanceMethod(window, close) || !class_getInstanceMethod(app, will) || !class_getInstanceMethod(app, did) || !class_getInstanceMethod(app, quit)) return -1;
	method_setImplementation(class_getInstanceMethod(window, close), imp_implementationWithBlock(^BOOL(id me, NSWindow *w) {
		rowPutAway(w);
		return NO;
	}));
	SEL reopen = @selector(applicationShouldHandleReopen:hasVisibleWindows:);
	class_replaceMethod(app, reopen, imp_implementationWithBlock(^BOOL(id me, NSApplication *a, BOOL visible) {
		rowReopened();
		return NO;
	}), "c@:@c");
	Method asked = class_getInstanceMethod(app, quit);
	NSApplicationTerminateReply (*ask)(id, SEL, NSApplication *) = (NSApplicationTerminateReply (*)(id, SEL, NSApplication *))method_getImplementation(asked);
	method_setImplementation(asked, imp_implementationWithBlock(^NSApplicationTerminateReply(id me, NSApplication *a) {
		// macOS says why it asks ('why?', kAEQuitReason) only when the session ends.
		if ([NSAppleEventManager.sharedAppleEventManager.currentAppleEvent attributeDescriptorForKeyword:'why?']) rowLogout();
		return ask(me, quit, a);
	}));
	for (int i = 0; i < 2; i++) {
		SEL sel = i ? did : will;
		Method m = class_getInstanceMethod(app, sel);
		void (*was)(id, SEL, NSNotification *) = (void (*)(id, SEL, NSNotification *))method_getImplementation(m);
		method_setImplementation(m, imp_implementationWithBlock(^(id me, NSNotification *n) {
			NSRunningApplication *front = NSWorkspace.sharedWorkspace.frontmostApplication;
			was(me, sel, n);
			[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
			// Wails brings the app forward as it starts: what was in front goes back there.
			if (sel == did && front && front.processIdentifier != getpid()) [front activateWithOptions:0];
		}));
	}
	return 0;
}

// The app's own web view: Wails has one window, and a menu bar item's window has none.
static WKWebView *rowPage(void) {
	for (NSWindow *w in NSApp.windows) {
		WKWebView *web = rowPageIn(w.contentView);
		if (web) return web;
	}
	return nil;
}
static int rowEndPage(void) { return rowPageEnd(rowPage()); }
static int rowBackPage(void) { return rowPageBack(rowPage()); }

static char *rowTemp(void) { return strdup(NSTemporaryDirectory().UTF8String); }
*/
import "C"

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/holdawake"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/schedule"
	"github.com/Snooper42/homelab-wizard/internal/tray"
)

// singleInstanceID is what Wails names its single instance's lock by (main.go).
const singleInstanceID = "com.snooper42.homelab-wizard"

// rowApp is the app the hooks below speak to.
var rowApp *App

//export rowClosed
func rowClosed() { go rowApp.row.away(rowApp) }

//export rowReopened
func rowReopened() { go rowApp.openOn("") }

//export rowLogout
func rowLogout() { rowApp.row.leave(5*time.Second, 1) }

var rowCalls struct {
	sync.Mutex
	next  C.int
	waits map[C.int]func()
}

//export rowOnMain
func rowOnMain(id C.int) {
	rowCalls.Lock()
	f := rowCalls.waits[id]
	delete(rowCalls.waits, id)
	rowCalls.Unlock()
	f()
}

func onMain(f func()) {
	rowCalls.Lock()
	if rowCalls.waits == nil {
		rowCalls.waits = map[C.int]func(){}
	}
	rowCalls.next++
	id := rowCalls.next
	rowCalls.waits[id] = f
	rowCalls.Unlock()
	C.rowMain(id)
}

// dockIcon shows or hides the app in the Dock and the app switcher; a variable so tests see it.
var dockIcon = func(show bool) {
	n := C.int(0)
	if show {
		n = 1
	}
	C.rowDock(n)
}

// nudge has the main thread notice that it was asked to stop; a variable so tests see it.
var nudge = func() { C.rowNudge() }

// endPage ends the process of a page put away, and pageBack loads it again; each unless the window's state changed by the
// time the main thread gets to it. Variables so tests see them.
var (
	endPage = func(away func() bool) {
		onMain(func() {
			if away() {
				C.rowEndPage()
			}
		})
	}
	pageBack = func(reload func()) {
		onMain(func() {
			if C.rowBackPage() == 0 {
				go reload() // still there: Wails' own way, which waits for the main thread
			}
		})
	}
)

// rowWindow readies Wails' window for a process that stays.
func rowWindow(a *App) {
	rowApp = a
	if C.rowHooks() != 0 {
		log.Print("the window library changed: its window can't be put away")
	}
}

func rowTray(open func(string), ended func()) { tray.InWindow(open, onMain, ended) }

// rowProgram has the background part use what the app has: its own menu bar item, sleep held off in this process, and,
// for each job, the homelab that ships beside this program.
func rowProgram() {
	jobscmd.MenuBar = true
	jobscmd.HoldAwake = holdawake.Hold
	cli.Program = func() (string, error) {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		return filepath.EvalSymlinks(filepath.Join(filepath.Dir(exe), "..", "Helpers", "homelab"))
	}
}

// windowTaken is whether a Homelab Wizard has the single instance's lock, as Wails takes it.
func windowTaken() bool {
	tmp := C.rowTemp()
	defer C.free(unsafe.Pointer(tmp))
	f, err := os.OpenFile(filepath.Join(C.GoString(tmp), singleInstanceID+".lock"), os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.Is(err, syscall.EWOULDBLOCK)
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

// handOver leaves the window to the process macOS keeps running, on a Mac with the login item on, or with the launchd job
// that runs the app where macOS refuses the login item.
func handOver() bool {
	exe, err := os.Executable()
	if err != nil || !bundledLoginItem() {
		return false
	}
	l, err := schedule.For(host.Current())
	if err != nil {
		return false
	}
	jobs, ok := l.(schedule.Launchd)
	if !ok {
		return false
	}
	program := "Contents/MacOS/" + filepath.Base(exe)
	own := jobs.Installed(agentLabel, exe) && !jobs.FromApp(agentLabel)
	// Its own job isn't loaded: this is the login, or homelab quit took it out.
	starts := own && jobs.InSession(agentLabel) && !jobs.Status(agentLabel).Loaded
	if starts && C.rowAtLogin() != 0 {
		if jobs.Resume(agentLabel) == nil {
			exit(0) // no window at login
		}
	}
	askOpen(screenArg(os.Args[1:]))
	handed := handing{
		enabled: func() bool { return own || loginItemState() == itemEnabled },
		current: func() bool { return own || jobs.Runs(agentLabel, program) },
		renew:   func() error { return renewLoginItem(loginItemSet, time.Sleep) },
		start: func() error {
			if own {
				return jobs.Resume(agentLabel) // homelab quit takes a launchd job out until the next login
			}
			return jobs.Start(agentLabel)
		},
		taken: windowTaken,
		wait:  time.Sleep,
	}.to()
	if !handed {
		askedOpen()
	} else if starts {
		exit(0) // the one that stays opens the window, as asked
	}
	return handed
}
