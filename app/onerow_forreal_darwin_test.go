//go:build forreal

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/host"
)

// oneRowProgram stands in for Homelab Wizard as one program: launchd's job runs the app's own main program, which stays,
// with a menu bar item and no Dock icon. Opening the app shows its window (and Dock icon); closing it puts both away,
// empties the page and ends it, with the app's own code (rowpage_darwin.h). SIGUSR1 stands for the click that closes it. What happens is a line in the log.
const oneRowProgram = `#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include ROWPAGE
static void note(NSString *what) {
	FILE *f = fopen(LOGFILE, "a");
	if (f) { fprintf(f, "%s:%d\n", what.UTF8String, getpid()); fclose(f); }
}
// A page about as heavy as the app's.
#define HEAVY @"<script>window.kept=[];for(let i=0;i<60;i++){const a=new Uint8Array(1<<20);for(let j=0;j<a.length;j+=512)a[j]=i+j;kept.push(a)}</script>one row"
@interface Row : NSObject <NSApplicationDelegate, WKNavigationDelegate, WKURLSchemeHandler>
@property (strong) NSStatusItem *item;
@property (strong) NSWindow *window;
@property (strong) WKWebView *web;
@property (strong) dispatch_source_t click;
@property (strong) dispatch_source_t back;
@property BOOL shown;
@end
@implementation Row
- (void)load:(NSString *)html { [self.web loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:html]]]; }
- (void)webView:(WKWebView *)w startURLSchemeTask:(id<WKURLSchemeTask>)task {
	// The app's address is one, whose page is empty while the window is closed.
	NSData *page = [(self.shown ? HEAVY : @"") dataUsingEncoding:NSUTF8StringEncoding];
	[task didReceiveResponse:[[NSURLResponse alloc] initWithURL:task.request.URL MIMEType:@"text/html" expectedContentLength:page.length textEncodingName:@"utf-8"]];
	[task didReceiveData:page];
	[task didFinish];
}
- (void)webView:(WKWebView *)w stopURLSchemeTask:(id<WKURLSchemeTask>)task {}
- (void)applicationDidFinishLaunching:(NSNotification *)n {
	self.window = [[NSWindow alloc] initWithContentRect:NSMakeRect(100, 100, 800, 600)
		styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable backing:NSBackingStoreBuffered defer:YES];
	self.window.releasedWhenClosed = NO;
	WKWebViewConfiguration *own = [WKWebViewConfiguration new];
	[own setURLSchemeHandler:self forURLScheme:@"row"];
	self.web = [[WKWebView alloc] initWithFrame:NSMakeRect(0, 0, 800, 600) configuration:own];
	self.web.navigationDelegate = self;
	self.window.contentView = self.web;
	self.item = [NSStatusBar.systemStatusBar statusItemWithLength:NSVariableStatusItemLength];
	self.item.button.title = @"row";
	signal(SIGUSR1, SIG_IGN);
	self.click = dispatch_source_create(DISPATCH_SOURCE_TYPE_SIGNAL, SIGUSR1, 0, dispatch_get_main_queue());
	dispatch_source_set_event_handler(self.click, ^{
		self.shown = NO;
		[self.window orderOut:nil];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
		[self load:@"row://app/"];
	});
	dispatch_resume(self.click);
	// SIGUSR2: the closed window's page comes back by itself, as macOS brings one back whose process it lost.
	signal(SIGUSR2, SIG_IGN);
	self.back = dispatch_source_create(DISPATCH_SOURCE_TYPE_SIGNAL, SIGUSR2, 0, dispatch_get_main_queue());
	dispatch_source_set_event_handler(self.back, ^{ [self load:@"row://app/"]; });
	dispatch_resume(self.back);
	note(@"quiet");
}
- (void)webView:(WKWebView *)w didFinishNavigation:(WKNavigation *)n {
	BOOL dock = NSApp.activationPolicy == NSApplicationActivationPolicyRegular;
	note(self.shown && self.window.visible && dock ? @"window" : !self.shown && !self.window.visible && !dock ? @"closed" : @"neither");
	if (self.shown) return;
	if (!rowPageEnd(w)) note(@"kept");
	else if (rowPageRuns(w)) note(@"runs");
	// What the app says to its page as it runs doesn't bring one back.
	[w evaluateJavaScript:@"1" completionHandler:nil];
}
- (BOOL)applicationShouldHandleReopen:(NSApplication *)a hasVisibleWindows:(BOOL)v {
	self.shown = YES;
	[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
	[self.window makeKeyAndOrderFront:nil];
	if (!rowPageBack(self.web)) [self load:@"row://app/"];
	return NO;
}
@end
int main(int argc, char **argv) {
	@autoreleasepool {
		if (argc < 2) { note(@"second"); return 0; } // Finder or the Dock started another
		Row *row = [Row new];
		[NSApplication sharedApplication];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
		NSApp.delegate = row;
		[NSApp run];
	}
	return 0;
}
`

// One Homelab Wizard, window open or closed: what it rests on, tried with macOS itself. launchd runs the app's own
// program and it stays, one process with one number, as its window opens and closes; the Dock's or Finder's open reaches
// it; closing gives back what the page used; and one that crashes comes back by itself.
func TestOneRowForReal(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const label, name = "com.snooper42.homelab-wizard.onerow", "onerow-test"
	log := filepath.Join(dir, "log")
	bundle := filepath.Join(dir, "One Row.app")
	exe := filepath.Join(bundle, "Contents", "MacOS", name)
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(name string, args ...string) string {
		t.Helper()
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
		return string(out)
	}
	src := filepath.Join(dir, "row.m")
	header, err := filepath.Abs("rowpage_darwin.h")
	if err != nil {
		t.Fatal(err)
	}
	write(src, oneRowProgram)
	run("clang", "-fobjc-arc", "-framework", "Cocoa", "-framework", "WebKit", fmt.Sprintf("-DLOGFILE=%q", log), fmt.Sprintf("-DROWPAGE=%q", header), "-o", exe, src)
	write(filepath.Join(bundle, "Contents", "Info.plist"), `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleExecutable</key><string>`+name+`</string><key>CFBundleIdentifier</key><string>`+label+`</string>
<key>CFBundleName</key><string>One Row</string><key>CFBundlePackageType</key><string>APPL</string></dict></plist>`)
	run("codesign", "--force", "--sign", "-", bundle)
	job := filepath.Join(dir, label+".plist")
	write(job, `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>Label</key><string>`+label+`</string><key>ProgramArguments</key><array><string>`+exe+`</string><string>--agent</string></array>
<key>RunAtLoad</key><true/><key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict></dict></plist>`)
	domain := "gui/" + strconv.Itoa(os.Getuid())
	run("launchctl", "bootstrap", domain, job)
	t.Cleanup(func() { _ = exec.Command("launchctl", "bootout", domain+"/"+label).Run() })

	seen := 0
	// next waits for the log's next line, and returns what it says and whose it is.
	next := func(limit time.Duration) (string, int) {
		t.Helper()
		var lines []string
		for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			data, _ := os.ReadFile(log)
			if lines = strings.Fields(string(data)); len(lines) > seen {
				what, pid, _ := strings.Cut(lines[seen], ":")
				seen++
				id, _ := strconv.Atoi(pid)
				return what, id
			}
		}
		t.Fatalf("nothing more in %s: %v", limit, lines)
		return "", 0
	}
	what, pid := next(30 * time.Second)
	if what != "quiet" {
		t.Fatalf("at login: %s", what)
	}
	// is checks that what comes next is want, from the one program there is.
	is := func(when, want string) int {
		t.Helper()
		began := time.Now()
		what, id := next(20 * time.Second)
		if what != want || id != pid {
			t.Errorf("%s: %s from %d, want %s from %d", when, what, id, want, pid)
		}
		if got := strings.Fields(run("pgrep", "-x", name)); len(got) != 1 || got[0] != strconv.Itoa(pid) {
			t.Errorf("%s: %v run, want only %d", when, got, pid)
		}
		time.Sleep(2 * time.Second)
		mb := func(ps string) int {
			total, pages := 0, 0
			for _, l := range strings.Split(ps, "\n") {
				if f := strings.Fields(l); len(f) > 1 && (f[0] == strconv.Itoa(pid) || strings.Contains(l, "com.apple.WebKit.WebContent")) {
					kb, _ := strconv.Atoi(f[1])
					total += kb
					// Analytics counts the page as the app's by this (internal/host/footprint.go).
					if id, _ := strconv.Atoi(f[0]); id != pid && host.ResponsibleFor(id) == pid {
						pages++
					}
				}
			}
			if want == "window" && pages == 0 {
				t.Errorf("%s: macOS names no page as %d's", when, pid)
			}
			return total / 1024
		}(run("ps", "-axo", "pid=,rss=,comm="))
		t.Logf("%s: after %s; it and its page use %d MB", when, time.Since(began).Round(10*time.Millisecond), mb)
		return mb
	}
	for _, turn := range []string{"first", "second"} {
		run("open", bundle)
		open := is("the "+turn+" open", "window")
		if err := syscall.Kill(pid, syscall.SIGUSR1); err != nil {
			t.Fatal(err)
		}
		// The page alone keeps 60 MB.
		if closed := is("the "+turn+" close", "closed"); closed > open-60 {
			t.Errorf("the %s close gave back %d MB of %d, less than its page kept", turn, open-closed, open)
		}
		// A page that comes back is ended too: a "kept" line would be next, in place of what follows.
		if err := syscall.Kill(pid, syscall.SIGUSR2); err != nil {
			t.Fatal(err)
		}
		is("the "+turn+" page come back", "closed")
	}

	// A crash: launchd starts it again, by itself.
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	old := pid
	if what, pid = next(40 * time.Second); what != "quiet" || pid == old {
		t.Errorf("after a crash: %s from %d", what, pid)
	}
}

// stoppedProgram is the app with its window put away, told to stop as Wails does it: from a thread of its own.
const stoppedProgram = `#include ROWQUIT
int main(int argc, char **argv) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
		dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 3 * NSEC_PER_SEC), dispatch_get_global_queue(0, 0), ^{
			[NSApp stop:nil];
			if (argc > 1) rowNudge();
		});
		[NSApp run];
	}
	return 0;
}
`

// An app whose window is put away ends when told to: macOS leaves one that is only told to stop running until something
// happens to it, which kept an update started from a phone out (Dec 29).
func TestOneRowForRealEndsWhenTold(t *testing.T) {
	dir := t.TempDir()
	src, exe := filepath.Join(dir, "stop.m"), filepath.Join(dir, "stop")
	header, err := filepath.Abs("rowquit_darwin.h")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte(stoppedProgram), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("clang", "-fobjc-arc", "-framework", "Cocoa", fmt.Sprintf("-DROWQUIT=%q", header), "-o", exe, src).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	ends := func(args ...string) bool {
		t.Helper()
		c := exec.Command(exe, args...)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { _ = c.Wait(); close(done) }()
		select {
		case <-done:
			return true
		case <-time.After(15 * time.Second):
			_ = c.Process.Kill()
			<-done
			return false
		}
	}
	t.Logf("only told to stop, it ends by itself: %v", ends())
	if !ends("nudge") {
		t.Error("told to stop and nudged, it still runs")
	}
}
