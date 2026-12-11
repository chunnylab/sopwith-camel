#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include "webview_darwin.h"

@interface SopwithAppDelegate : NSObject <NSApplicationDelegate, NSWindowDelegate>
@property (strong, nonatomic) NSWindow *window;
@property (strong, nonatomic) WKWebView *webView;
@property (copy, nonatomic) NSString *targetURL;
@property (copy, nonatomic) NSString *windowTitle;
@property (assign, nonatomic) int winWidth;
@property (assign, nonatomic) int winHeight;
@end

@implementation SopwithAppDelegate

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    NSRect frame = NSMakeRect(0, 0, self.winWidth, self.winHeight);
    NSWindowStyleMask style = NSWindowStyleMaskTitled |
                              NSWindowStyleMaskClosable |
                              NSWindowStyleMaskMiniaturizable |
                              NSWindowStyleMaskResizable;
    self.window = [[NSWindow alloc] initWithContentRect:frame
                                              styleMask:style
                                                backing:NSBackingStoreBuffered
                                                  defer:NO];
    [self.window setTitle:self.windowTitle];
    [self.window center];
    [self.window setDelegate:self];

    WKWebViewConfiguration *config = [[WKWebViewConfiguration alloc] init];
    self.webView = [[WKWebView alloc] initWithFrame:[[self.window contentView] bounds] configuration:config];
    [self.webView setAutoresizingMask:(NSViewWidthSizable | NSViewHeightSizable)];
    [[self.window contentView] addSubview:self.webView];

    NSURL *nsurl = [NSURL URLWithString:self.targetURL];
    [self.webView loadRequest:[NSURLRequest requestWithURL:nsurl]];

    [self.window makeKeyAndOrderFront:nil];
    [NSApp activateIgnoringOtherApps:YES];
}

- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender {
    return YES;
}

@end

void sopwith_open_webview(const char *url, const char *title, int width, int height) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];

        SopwithAppDelegate *delegate = [[SopwithAppDelegate alloc] init];
        delegate.targetURL = [NSString stringWithUTF8String:url];
        delegate.windowTitle = [NSString stringWithUTF8String:title];
        delegate.winWidth = width;
        delegate.winHeight = height;

        [NSApp setDelegate:delegate];
        [NSApp run];
    }
}
