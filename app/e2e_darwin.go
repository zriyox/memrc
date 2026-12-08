//go:build e2e && darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit -framework Carbon
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <Carbon/Carbon.h>

static WKWebView *findWeb(NSView *v) {
	if ([v isKindOfClass:[WKWebView class]]) return (WKWebView *)v;
	for (NSView *s in v.subviews) { WKWebView *w = findWeb(s); if (w) return w; }
	return nil;
}
static NSWindow *mainWin(void) { for (NSWindow *w in NSApp.windows) if (findWeb(w.contentView)) return w; return nil; }

// A picture of our own window. Unlike a screenshot, that needs no permission.
static void shot(const char *path) {
	NSString *to = [NSString stringWithUTF8String:path];
	dispatch_async(dispatch_get_main_queue(), ^{
		WKWebView *web = findWeb(mainWin().contentView);
		[web takeSnapshotWithConfiguration:nil completionHandler:^(NSImage *img, NSError *err) {
			if (!img) return;
			NSBitmapImageRep *rep = [NSBitmapImageRep imageRepWithData:img.TIFFRepresentation];
			[[rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}] writeToFile:to atomically:YES];
		}];
	});
}
// Behind a locked screen a page counts as hidden, and hidden pages are slowed
// down. Measuring how fast it is would be pointless.
static void stayAwake(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		static id activity; activity = [NSProcessInfo.processInfo beginActivityWithOptions:NSActivityUserInitiated | NSActivityLatencyCritical reason:@"test"];
		WKPreferences *prefs = findWeb(mainWin().contentView).configuration.preferences;
		for (NSString *name in @[@"_setHiddenPageDOMTimerThrottlingEnabled:", @"_setHiddenPageDOMTimerThrottlingAutoIncreases:", @"_setPageVisibilityBasedProcessSuppressionEnabled:"]) {
			SEL sel = NSSelectorFromString(name);
			if ([prefs respondsToSelector:sel]) ((void (*)(id, SEL, BOOL))[prefs methodForSelector:sel])(prefs, sel, NO);
			else NSLog(@"no %@", name);
		}
	});
}
static void activate(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSApp activateIgnoringOtherApps:YES];
		[mainWin() makeKeyAndOrderFront:nil];
		[mainWin() makeFirstResponder:findWeb(mainWin().contentView)];
	});
}
// Keys and clicks go through the app's own event queue, as real ones do.
static void key(const char *chars, int code, unsigned long flags) {
	NSString *s = [NSString stringWithUTF8String:chars];
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *w = mainWin();
		for (int up = 0; up < 2; up++) {
			NSEvent *e = [NSEvent keyEventWithType:up ? NSEventTypeKeyUp : NSEventTypeKeyDown location:NSZeroPoint modifierFlags:flags
				timestamp:NSProcessInfo.processInfo.systemUptime windowNumber:w.windowNumber context:nil characters:s
				charactersIgnoringModifiers:s isARepeat:NO keyCode:code];
			[NSApp postEvent:e atStart:NO];
		}
	});
}
static void click(double x, double y) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *w = mainWin(); WKWebView *web = findWeb(w.contentView);
		NSPoint p = [web convertPoint:NSMakePoint(x, web.isFlipped ? y : web.bounds.size.height - y) toView:nil];
		NSEventType types[] = {NSEventTypeMouseMoved, NSEventTypeLeftMouseDown, NSEventTypeLeftMouseUp};
		for (int i = 0; i < 3; i++)
			[NSApp postEvent:[NSEvent mouseEventWithType:types[i] location:p modifierFlags:0 timestamp:NSProcessInfo.processInfo.systemUptime
				windowNumber:w.windowNumber context:nil eventNumber:0 clickCount:i ? 1 : 0 pressure:i == 1] atStart:NO];
	});
}
static char *inputSource(const char *pick) {
	__block char *out = NULL; NSString *want = [NSString stringWithUTF8String:pick];
	dispatch_sync(dispatch_get_main_queue(), ^{
		if (want.length) {
			NSArray *all = CFBridgingRelease(TISCreateInputSourceList((__bridge CFDictionaryRef)@{(__bridge NSString *)kTISPropertyInputSourceID: want}, false));
			if (all.count) TISSelectInputSource((__bridge TISInputSourceRef)all[0]);
		}
		TISInputSourceRef cur = TISCopyCurrentKeyboardInputSource();
		out = strdup([(__bridge NSString *)TISGetInputSourceProperty(cur, kTISPropertyInputSourceID) UTF8String]);
		CFRelease(cur);
	});
	return out;
}
static int isKey(void) { __block int k; dispatch_sync(dispatch_get_main_queue(), ^{ k = mainWin().isKeyWindow && NSApp.isActive; }); return k; }
*/
import "C"

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// This file is only in test builds. It lets a test drive the real window.

var (
	e2eMu      sync.Mutex
	e2eAnswers = map[string]chan string{}
	e2eNext    int
)

func init() {
	wrap = func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/e2e" {
				h.ServeHTTP(w, r)
				return
			}
			body, _ := io.ReadAll(r.Body)
			e2eMu.Lock()
			ch := e2eAnswers[r.URL.Query().Get("id")]
			e2eMu.Unlock()
			if ch != nil {
				ch <- string(body)
			}
		})
	}
	started = func(win *application.WebviewWindow, api *API) {
		port := os.Getenv("MEMRC_E2E")
		if port == "" {
			return
		}
		if dir := os.Getenv("MEMRC_E2E_PICK"); dir != "" { // there's nobody to click in the system's own window
			api.pick = func(string) (string, error) { return dir, nil }
		}
		go http.ListenAndServe("127.0.0.1:"+port, e2eServer(win))
	}
}

func e2eServer(win *application.WebviewWindow) http.Handler {
	num := func(r *http.Request, k string) float64 {
		f, _ := strconv.ParseFloat(r.URL.Query().Get(k), 64)
		return f
	}
	str := func(s string, fn func(*C.char)) { c := C.CString(s); defer C.free(unsafe.Pointer(c)); fn(c) }
	m := http.NewServeMux()
	m.HandleFunc("/eval", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		limit := 20 * time.Second
		if ms := num(r, "ms"); ms > 0 {
			limit = time.Duration(ms) * time.Millisecond
		}
		fmt.Fprint(w, e2eEval(win, string(body), limit))
	})
	m.HandleFunc("/shot", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Query().Get("path")
		os.Remove(path)
		str(path, func(c *C.char) { C.shot(c) })
		for range 50 {
			time.Sleep(100 * time.Millisecond)
			if _, err := os.Stat(path); err == nil {
				return
			}
		}
		w.WriteHeader(500)
	})
	m.HandleFunc("/key", func(w http.ResponseWriter, r *http.Request) {
		str(r.URL.Query().Get("c"), func(c *C.char) { C.key(c, C.int(num(r, "code")), C.ulong(num(r, "flags"))) })
	})
	m.HandleFunc("/click", func(w http.ResponseWriter, r *http.Request) { C.click(C.double(num(r, "x")), C.double(num(r, "y"))) })
	m.HandleFunc("/activate", func(w http.ResponseWriter, r *http.Request) {
		C.activate()
		time.Sleep(300 * time.Millisecond)
		fmt.Fprint(w, C.isKey())
	})
	m.HandleFunc("/input", func(w http.ResponseWriter, r *http.Request) {
		str(r.URL.Query().Get("pick"), func(c *C.char) {
			out := C.inputSource(c)
			defer C.free(unsafe.Pointer(out))
			fmt.Fprint(w, C.GoString(out))
		})
	})
	m.HandleFunc("/awake", func(w http.ResponseWriter, r *http.Request) { C.stayAwake() })
	m.HandleFunc("/size", func(w http.ResponseWriter, r *http.Request) { win.SetSize(int(num(r, "w")), int(num(r, "h"))) })
	m.HandleFunc("/close", func(w http.ResponseWriter, r *http.Request) { go win.Close() })
	return m
}

func e2eEval(win *application.WebviewWindow, js string, limit time.Duration) string {
	e2eMu.Lock()
	e2eNext++
	id := strconv.Itoa(e2eNext)
	ch := make(chan string, 1)
	e2eAnswers[id] = ch
	e2eMu.Unlock()
	win.ExecJS(`(async()=>{let r;try{r={ok:await (async()=>{` + js + `})()}}catch(e){r={error:String(e&&e.message||e)}}await fetch('/e2e?id=` + id + `',{method:'POST',body:JSON.stringify(r)})})()`)
	select {
	case out := <-ch:
		return out
	case <-time.After(limit):
		return `{"error":"no answer"}`
	}
}
