// Ends the app's run loop once it was asked to stop. Shared by the app (onerow_darwin.go) and by the program that tries it
// on a real Mac (onerow_forreal).
#import <Cocoa/Cocoa.h>

// rowNudge gives the run loop something to handle: AppKit looks at stop: only after an event, and with the window put
// away none may ever come.
static void rowNudge(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSApp postEvent:[NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0] atStart:NO];
	});
}
