//go:build forreal

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// zoomProgram is a window as Wails makes it, with the app's own zoom_darwin.m. A runner's screen is narrow, so what
// counts as wide is the test's: 800 points, from 900 on, while roomy is set.
const zoomProgram = `#import <Cocoa/Cocoa.h>
#import "zoom_darwin.h"
@interface WailsWindow : NSWindow @end
@implementation WailsWindow @end
@interface WindowDelegate : NSObject <NSWindowDelegate> @end
@implementation WindowDelegate @end
static BOOL roomy = YES;
void zoomFrame(double x, double sx, double sw, double *toX, double *toW) {
	*toX = sx; *toW = sw;
	if (roomy && sw >= 900) { *toX = MIN(MAX(x, sx), sx + sw - 800); *toW = 800; }
}
static int bad = 0;
static void spin(double s) { [NSRunLoop.mainRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:s]]; }
static void is(const char *when, NSWindow *w, NSRect want) {
	spin(1);
	NSRect f = w.frame;
	BOOL full = (w.styleMask & NSWindowStyleMaskFullScreen) != 0;
	BOOL ok = !full && fabs(f.origin.x - want.origin.x) < 2 && fabs(f.size.width - want.size.width) < 2 && fabs(f.size.height - want.size.height) < 2;
	printf("%s: %s%s, want %s%s\n", when, NSStringFromRect(f).UTF8String, full ? " in full screen" : "", NSStringFromRect(want).UTF8String, ok ? "" : "  <-- WRONG");
	if (!ok) bad = 1;
}
int main(void) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
		[NSApp finishLaunching];
		if (zoomWails()) { printf("no delegate\n"); return 1; }
		WailsWindow *w = [[WailsWindow alloc] initWithContentRect:NSMakeRect(60, 120, 700, 400)
			styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
			backing:NSBackingStoreBuffered defer:NO];
		w.releasedWhenClosed = NO;
		WindowDelegate *d = [WindowDelegate new];
		w.delegate = d;
		[w makeKeyAndOrderFront:nil];
		zoomGreen(); zoomGreen();
		spin(1);
		NSRect was = w.frame, screen = w.screen.visibleFrame;
		NSRect fit = NSMakeRect(was.origin.x, screen.origin.y, 800, screen.size.height);
		NSButton *green = [w standardWindowButton:NSWindowZoomButton];
		[green performClick:nil]; is("wide, the green button", w, fit);
		if (!w.zoomed) { printf("the window doesn't say it is zoomed\n"); bad = 1; }
		[green performClick:nil]; is("again", w, was);
		[w performZoom:nil]; is("wide, Window > Zoom", w, fit);
		[w performZoom:nil]; is("again", w, was);
		zoomWhole(); is("wide, filled", w, screen);
		zoomWhole(); is("again", w, was);
		roomy = NO;
		[w performZoom:nil]; is("narrow, Window > Zoom", w, screen);
		[w performZoom:nil]; is("again", w, was);
		[green performClick:nil];
		for (int i = 0; i < 40 && !(w.styleMask & NSWindowStyleMaskFullScreen); i++) spin(0.5);
		if (!(w.styleMask & NSWindowStyleMaskFullScreen)) { printf("narrow, the green button: no full screen\n"); bad = 1; }
		return bad;
	}
}
`

// The green button on a Mac's own window: on a wide screen it fits, and goes back; elsewhere it is macOS's own.
func TestZoomForReal(t *testing.T) {
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	src, exe := filepath.Join(dir, "main.m"), filepath.Join(dir, "zoom")
	if err := os.WriteFile(src, []byte(zoomProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("clang", "-framework", "Cocoa", "-I", here, "-o", exe, src, filepath.Join(here, "zoom_darwin.m")).CombinedOutput(); err != nil {
		t.Fatalf("clang: %v\n%s", err, out)
	}
	out, err := exec.Command(exe).CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Error(err)
	}
}
