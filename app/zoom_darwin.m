#import <Cocoa/Cocoa.h>
#import <objc/runtime.h>
#import "zoom_darwin.h"

// zoom.go's, through zoom_darwin.go.
extern void zoomFrame(double x, double screenX, double screenW, double *toX, double *toW);

static BOOL zoomFill = NO;

static NSRect zoomStandard(NSWindow *w, NSRect screen) {
	if (zoomFill) return screen;
	double x = 0, width = 0;
	zoomFrame(w.frame.origin.x, screen.origin.x, screen.size.width, &x, &width);
	return NSMakeRect(x, screen.origin.y, width, screen.size.height);
}

// The green button: on a wide screen it zooms, and Option gives full screen; elsewhere, and in full screen, it is macOS's.
@interface HomelabZoom : NSObject
@property (assign) id was;
@property (assign) SEL does;
@end

@implementation HomelabZoom
- (void)press:(NSButton *)sender {
	NSWindow *w = sender.window;
	NSRect screen = w.screen.visibleFrame;
	BOOL roomy = zoomStandard(w, screen).size.width < screen.size.width;
	if (!roomy || (w.styleMask & NSWindowStyleMaskFullScreen)) {
		[NSApp sendAction:self.does to:self.was from:sender];
	} else if (NSEvent.modifierFlags & NSEventModifierFlagOption) {
		[w toggleFullScreen:sender];
	} else {
		[w zoom:sender];
	}
}
@end

static NSWindow *zoomWindow(void) {
	for (NSWindow *w in NSApp.windows) if ([w isKindOfClass:NSClassFromString(@"WailsWindow")]) return w;
	return nil;
}

// zoomWails gives the window's delegate the size a zoom goes to, which Wails has no option for. macOS asks it as well to
// say whether the window is zoomed, so a second press goes back. -1 where Wails no longer has the class.
int zoomWails(void) {
	Class delegate = NSClassFromString(@"WindowDelegate");
	if (!delegate) return -1;
	SEL ask = @selector(windowWillUseStandardFrame:defaultFrame:);
	class_replaceMethod(delegate, ask, imp_implementationWithBlock(^NSRect(id me, NSWindow *w, NSRect screen) {
		return zoomStandard(w, screen);
	}), protocol_getMethodDescription(@protocol(NSWindowDelegate), ask, NO, YES).types ?: "{CGRect={CGPoint=dd}{CGSize=dd}}@:@{CGRect={CGPoint=dd}{CGSize=dd}}");
	return 0;
}

// zoomGreen takes the green button once the window is there; again, after the page reloads, changes nothing.
void zoomGreen(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		static HomelabZoom *target = nil;
		NSButton *green = [zoomWindow() standardWindowButton:NSWindowZoomButton];
		if (!green || target) return;
		target = [HomelabZoom new];
		target.was = green.target;
		target.does = green.action;
		green.target = target;
		green.action = @selector(press:);
	});
}

// zoomWhole fills the screen, wide or not, and goes back.
void zoomWhole(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		zoomFill = YES;
		[zoomWindow() zoom:nil];
		zoomFill = NO;
	});
}
