// The page of a window put away, ended for good: an emptied page keeps its process, and with it most of the memory it
// ever used. Shared by the app (onerow_darwin.go) and by the program that tries it on a real Mac (onerow_forreal).
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

static NSURL *rowPageWas; // what the ended page had open, nil while a page is there

static WKWebView *rowPageIn(NSView *view) {
	if ([view isKindOfClass:WKWebView.class]) return (WKWebView *)view;
	for (NSView *v in view.subviews) {
		WKWebView *web = rowPageIn(v);
		if (web) return web;
	}
	return nil;
}

// rowPageEnd ends the page's process, on the main thread. 0 where this macOS has no way to: the page is empty by then,
// and gives back what macOS takes of it.
static int rowPageEnd(WKWebView *web) {
	SEL end = NSSelectorFromString(@"_killWebContentProcessAndResetState");
	if (rowPageWas || !web.URL || ![web respondsToSelector:end]) return 0;
	rowPageWas = [web.URL copy];
	((void (*)(id, SEL))[web methodForSelector:end])(web, end);
	return 1;
}

// rowPageBack loads the page again in a process of its own, on the main thread. 0 when it wasn't ended.
static int rowPageBack(WKWebView *web) {
	NSURL *was = rowPageWas;
	if (!web || !was) return 0;
	rowPageWas = nil;
	[web loadRequest:[NSURLRequest requestWithURL:was]];
#if !__has_feature(objc_arc)
	[was release];
#endif
	return 1;
}
