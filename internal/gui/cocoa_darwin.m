#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include <stdlib.h>
#include <string.h>
#include "cocoa_darwin.h"

// Implemented in Go (mac_darwin.go).
extern void goAction(char *name, char *arg);

static void act(NSString *name, NSString *arg) {
    goAction((char *)[name UTF8String], (char *)[(arg ? arg : @"") UTF8String]);
}

static NSString *S(const char *c) { return c ? [NSString stringWithUTF8String:c] : @""; }

static void onMain(void (^block)(void)) {
    if ([NSThread isMainThread]) {
        block();
    } else {
        dispatch_sync(dispatch_get_main_queue(), block);
    }
}

static void later(void (^block)(void)) {
    dispatch_async(dispatch_get_main_queue(), block);
}

// ---------------------------------------------------------------- tables

@interface HSTable : NSObject <NSTableViewDataSource, NSTableViewDelegate>
@property(strong) NSArray<NSArray<NSString *> *> *rows;
@property(copy) void (^onSelect)(NSInteger row);
@end

@implementation HSTable
- (NSInteger)numberOfRowsInTableView:(NSTableView *)t { return (NSInteger)self.rows.count; }
- (id)tableView:(NSTableView *)t objectValueForTableColumn:(NSTableColumn *)c row:(NSInteger)r {
    NSInteger i = [t.tableColumns indexOfObject:c];
    NSArray *cells = self.rows[r];
    return i >= 0 && (NSUInteger)i < cells.count ? cells[i] : @"";
}
- (void)tableViewSelectionDidChange:(NSNotification *)n {
    NSTableView *t = n.object;
    if (self.onSelect) self.onSelect(t.selectedRow);
}
@end

// ---------------------------------------------------------------- controller

@interface HSCtl : NSObject <NSApplicationDelegate, NSWindowDelegate, WKScriptMessageHandler, WKNavigationDelegate, NSPopoverDelegate>
@end

static NSWindow *win;
static NSTextField *statusLabel, *jobLabel;
static NSTextView *jobLog, *healthText, *logText, *settingsText;
static NSTableView *siteTable, *svcTable;
static HSTable *siteData, *svcData;
static NSArray<NSString *> *siteNames;
static NSString *selectedName;
static NSMutableDictionary<NSString *, NSButton *> *buttons;
static NSPopUpButton *phpPop, *logPop;
static NSButton *siteAuto, *loginCheck, *lanCheck;
static NSArray<NSString *> *shownPHP, *shownLogs;
static NSStatusItem *statusItem;
static HSCtl *ctl;
static BOOL quitting;
static NSURL *pageURL;
static WKWebView *web;
static NSURL *panelURL;
static WKWebView *panelWeb;   // created the first time the panel opens
static NSPopover *popover;
static NSTimeInterval panelClosed; // when it last closed
static BOOL pageReady;
static NSString *reviewRoot;  // a project folder to show once the page is ready

static void makePanel(void);
static NSMenu *statusMenu(void);

@implementation HSCtl
- (void)clicked:(NSButton *)b {
    if ([b.identifier isEqualToString:@"switchphp"]) {
        act(b.identifier, phpPop.titleOfSelectedItem);
    } else if ([b.identifier isEqualToString:@"logrefresh"]) {
        act(b.identifier, logPop.titleOfSelectedItem);
    } else {
        act(b.identifier, @"");
    }
}
- (void)checked:(NSButton *)b { act(b.identifier, b.state == NSControlStateValueOn ? @"1" : @"0"); }
- (void)picked:(NSPopUpButton *)p { act(p.identifier, p.titleOfSelectedItem); }
- (void)menuItem:(NSMenuItem *)m { act(m.representedObject, @""); }
- (BOOL)windowShouldClose:(NSWindow *)w {
    // Closing the window keeps the servers (and the menu bar icon) running.
    [win orderOut:nil];
    [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
    return NO;
}
// What the page tells the window.
- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)m {
    if (![m.body isKindOfClass:[NSString class]]) return;
    NSString *s = m.body;
    if (m.webView == panelWeb) {
        [self panelMessage:s];
        return;
    }
    if ([s hasPrefix:@"theme:"]) {
        // Following the system needs no appearance of its own, so a later change is seen.
        if ([s hasSuffix:@":system"]) win.appearance = nil;
        else win.appearance = [NSAppearance appearanceNamed:[s hasPrefix:@"theme:dark"] ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
        [self keepPageOnSystem];
    } else if ([s hasPrefix:@"ready:"]) {
        act(@"ready", [s substringFromIndex:6]);
        pageReady = YES;
        [self showReview];
    }
}
- (void)panelMessage:(NSString *)s {
    if ([s hasPrefix:@"theme:"]) {
        if ([s hasSuffix:@":system"]) popover.appearance = nil;
        else popover.appearance = [NSAppearance appearanceNamed:[s hasPrefix:@"theme:dark"] ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
        [self keepPageOnSystem];
    } else if ([s hasPrefix:@"height:"]) {
        CGFloat h = MIN(MAX([[s substringFromIndex:7] doubleValue], 160), 640);
        popover.contentSize = NSMakeSize(360, h);
    } else if ([s hasPrefix:@"ready:"]) {
        act(@"panelready", [s substringFromIndex:6]);
    } else if ([s isEqualToString:@"hide"]) {
        [popover performClose:nil];
    } else if ([s isEqualToString:@"show"]) {
        [popover performClose:nil];
        hs_show();
    } else if ([s hasPrefix:@"review:"]) {
        [popover performClose:nil];
        reviewRoot = [s substringFromIndex:7];
        hs_show();
        [self showReview];
    } else if ([s isEqualToString:@"quit"]) {
        act(@"quit", @"");
    }
}
// Shows a project whose first start has commands to agree to.
- (void)showReview {
    if (!pageReady || !reviewRoot) return;
    NSData *d = [NSJSONSerialization dataWithJSONObject:@[reviewRoot] options:0 error:nil];
    reviewRoot = nil;
    NSString *list = [[NSString alloc] initWithData:d encoding:NSUTF8StringEncoding];
    [web evaluateJavaScript:[NSString stringWithFormat:@"review(%@[0])", list] completionHandler:nil];
}
- (void)popoverWillClose:(NSNotification *)n { panelClosed = NSProcessInfo.processInfo.systemUptime; }
// A click opens or closes the panel, and a right click (or Control) the menu.
- (void)iconClicked:(NSStatusBarButton *)b {
    NSEvent *e = NSApp.currentEvent;
    if (e.type == NSEventTypeRightMouseUp || (e.modifierFlags & NSEventModifierFlagControl)) {
        [popover performClose:nil];
        statusItem.menu = statusMenu(); // while it has a menu, a click opens that
        [b performClick:nil];
        statusItem.menu = nil;
        return;
    }
    if (popover.shown) {
        [popover performClose:nil];
        return;
    }
    // Pressing the button already closed it, as a click outside the panel does.
    if (NSProcessInfo.processInfo.systemUptime - panelClosed < 0.4) return;
    if (!popover) makePanel();
    [NSApp activateIgnoringOtherApps:YES]; // so that a click elsewhere closes it, and keys reach it
    [popover showRelativeToRect:b.bounds ofView:b preferredEdge:NSRectEdgeMinY];
    [panelWeb.window makeFirstResponder:panelWeb];
}
// The page asks what the system uses. A window with an appearance of its own
// would answer for it, so the page is given the system's one then.
- (void)keepPageOnSystem {
    web.appearance = win.appearance ? NSApp.effectiveAppearance : nil;
    panelWeb.appearance = popover.appearance ? NSApp.effectiveAppearance : nil;
}
- (void)observeValueForKeyPath:(NSString *)k ofObject:(id)o change:(NSDictionary *)c context:(void *)x { [self keepPageOnSystem]; }
- (void)webView:(WKWebView *)v didFailProvisionalNavigation:(WKNavigation *)n withError:(NSError *)e {
    if (v == panelWeb) {
        [popover performClose:nil];
        popover = nil; // tried again the next time
        panelWeb = nil;
        hs_show();
        return;
    }
    act(@"pagefailed", e.localizedDescription);
}
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)v {
    if (v == web) pageReady = NO;
    [v loadRequest:[NSURLRequest requestWithURL:v == panelWeb ? panelURL : pageURL]];
}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)s {
    if (quitting) return NSTerminateNow;
    act(@"quit", @"");
    return NSTerminateCancel;
}
// Opening Hyper Stack.app again (Finder, Launchpad) shows the window.
- (BOOL)applicationShouldHandleReopen:(NSApplication *)s hasVisibleWindows:(BOOL)visible {
    hs_show();
    return NO;
}
@end

// ---------------------------------------------------------------- building blocks

static NSButton *makeButton(NSString *title, NSString *action) {
    NSButton *b = [NSButton buttonWithTitle:title target:ctl action:@selector(clicked:)];
    b.identifier = action;
    b.bezelStyle = NSBezelStyleRounded;
    if (action) buttons[action] = b;
    return b;
}

static NSButton *makeCheck(NSString *title, NSString *action) {
    NSButton *b = [NSButton checkboxWithTitle:title target:ctl action:@selector(checked:)];
    b.identifier = action;
    return b;
}

static NSTextField *makeLabel(NSString *s) {
    NSTextField *l = [NSTextField labelWithString:s];
    l.lineBreakMode = NSLineBreakByTruncatingTail;
    return l;
}

static NSScrollView *makeText(NSTextView *__strong *out) {
    NSScrollView *sv = [[NSScrollView alloc] initWithFrame:NSMakeRect(0, 0, 400, 100)];
    sv.hasVerticalScroller = YES;
    sv.borderType = NSBezelBorder;
    NSTextView *tv = [[NSTextView alloc] initWithFrame:NSMakeRect(0, 0, 400, 100)];
    tv.editable = NO;
    tv.selectable = YES;
    tv.font = [NSFont monospacedSystemFontOfSize:12 weight:NSFontWeightRegular];
    tv.autoresizingMask = NSViewWidthSizable;
    tv.verticallyResizable = YES;
    tv.horizontallyResizable = NO;
    tv.textContainer.widthTracksTextView = YES;
    sv.documentView = tv;
    *out = tv;
    return sv;
}

static NSScrollView *makeTable(NSTableView *__strong *out, HSTable *data, NSArray *titles, NSArray *widths) {
    NSScrollView *sv = [[NSScrollView alloc] initWithFrame:NSMakeRect(0, 0, 500, 300)];
    sv.hasVerticalScroller = YES;
    sv.borderType = NSBezelBorder;
    NSTableView *t = [[NSTableView alloc] initWithFrame:sv.bounds];
    for (NSUInteger i = 0; i < titles.count; i++) {
        NSTableColumn *c = [[NSTableColumn alloc] initWithIdentifier:[NSString stringWithFormat:@"c%lu", (unsigned long)i]];
        c.title = titles[i];
        c.width = [widths[i] doubleValue];
        c.minWidth = 40;
        [t addTableColumn:c];
    }
    t.dataSource = data;
    t.delegate = data;
    t.allowsEmptySelection = NO;
    t.usesAlternatingRowBackgroundColors = YES;
    sv.documentView = t;
    *out = t;
    return sv;
}

static NSStackView *vstack(NSArray *views, CGFloat spacing) {
    NSStackView *s = [NSStackView stackViewWithViews:views];
    s.orientation = NSUserInterfaceLayoutOrientationVertical;
    s.alignment = NSLayoutAttributeLeading;
    s.spacing = spacing;
    return s;
}

static NSStackView *hstack(NSArray *views, CGFloat spacing) {
    NSStackView *s = [NSStackView stackViewWithViews:views];
    s.orientation = NSUserInterfaceLayoutOrientationHorizontal;
    s.alignment = NSLayoutAttributeCenterY;
    s.spacing = spacing;
    return s;
}

static void pin(NSView *child, NSView *parent, CGFloat inset) {
    child.translatesAutoresizingMaskIntoConstraints = NO;
    [parent addSubview:child];
    [NSLayoutConstraint activateConstraints:@[
        [child.leadingAnchor constraintEqualToAnchor:parent.leadingAnchor constant:inset],
        [child.trailingAnchor constraintEqualToAnchor:parent.trailingAnchor constant:-inset],
        [child.topAnchor constraintEqualToAnchor:parent.topAnchor constant:inset],
        [child.bottomAnchor constraintEqualToAnchor:parent.bottomAnchor constant:-inset],
    ]];
}

static void grow(NSView *v) {
    v.translatesAutoresizingMaskIntoConstraints = NO;
    [v setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    [v setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationVertical];
    [v setContentCompressionResistancePriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    [v setContentCompressionResistancePriority:1 forOrientation:NSLayoutConstraintOrientationVertical];
}

static NSTabViewItem *tab(NSString *title, NSView *content) {
    NSTabViewItem *it = [[NSTabViewItem alloc] initWithIdentifier:title];
    it.label = title;
    NSView *host = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 600, 400)];
    pin(content, host, 10);
    it.view = host;
    return it;
}

// ---------------------------------------------------------------- the window

static WKWebView *makePage(NSRect frame, NSURL *url) {
    WKWebViewConfiguration *conf = [WKWebViewConfiguration new];
    [conf.userContentController addScriptMessageHandler:ctl name:@"hyper"];
    WKWebView *v = [[WKWebView alloc] initWithFrame:frame configuration:conf];
    v.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    v.navigationDelegate = ctl;
    v.underPageBackgroundColor = NSColor.windowBackgroundColor;
    [v loadRequest:[NSURLRequest requestWithURL:url]];
    return v;
}

static void makePanel(void) {
    popover = [NSPopover new];
    popover.delegate = ctl;
    popover.behavior = NSPopoverBehaviorTransient; // a click anywhere else closes it
    popover.contentSize = NSMakeSize(360, 480);
    panelWeb = makePage(NSMakeRect(0, 0, 360, 480), panelURL);
    NSViewController *c = [NSViewController new];
    c.view = panelWeb;
    popover.contentViewController = c;
}

static void buildPageWindow(void) {
    win = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1240, 740)
                                      styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
                                        backing:NSBackingStoreBuffered
                                          defer:NO];
    win.title = @"Hyper Stack";
    win.delegate = ctl;
    win.releasedWhenClosed = NO;
    win.minSize = NSMakeSize(880, 600);
    [win center];
    web = makePage(win.contentView.bounds, pageURL);
    [win.contentView addSubview:web];
    win.initialFirstResponder = web;
    [NSApp addObserver:ctl forKeyPath:@"effectiveAppearance" options:0 context:NULL];
}

static void buildWindow(void) {
    if (pageURL) {
        buildPageWindow();
        return;
    }
    buttons = [NSMutableDictionary dictionary];
    siteData = [HSTable new];
    svcData = [HSTable new];
    siteData.rows = @[];
    svcData.rows = @[];
    siteNames = @[];
    siteData.onSelect = ^(NSInteger row) {
        if (row >= 0 && (NSUInteger)row < siteNames.count) {
            selectedName = siteNames[row];
            act(@"select", selectedName);
        }
    };

    win = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 960, 640)
                                      styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
                                        backing:NSBackingStoreBuffered
                                          defer:NO];
    win.title = @"Hyper Stack";
    win.delegate = ctl;
    win.releasedWhenClosed = NO;
    win.minSize = NSMakeSize(820, 560);
    [win center];

    // header
    statusLabel = makeLabel(@"Loading...");
    [statusLabel setContentCompressionResistancePriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    NSView *spacer = [NSView new];
    [spacer setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    NSStackView *header = hstack(@[statusLabel, spacer, makeButton(@"Install...", @"install"), makeButton(@"Start all", @"startall"),
                                    makeButton(@"Stop all", @"stopall"), makeButton(@"Open www folder", @"www"),
                                    makeButton(@"Mail inbox", @"mail"), makeButton(@"Check for updates", @"update")], 8);
    header.distribution = NSStackViewDistributionFill;
    buttons[@"install"].hidden = YES;

    // Projects
    NSScrollView *sites = makeTable(&siteTable, siteData, @[@"Project", @"Address", @"PHP", @"Status", @"Auto-start"], @[@150, @210, @50, @120, @80]);
    grow(sites);
    phpPop = [[NSPopUpButton alloc] initWithFrame:NSZeroRect pullsDown:NO];
    phpPop.identifier = @"phpchoice";
    siteAuto = makeCheck(@"Start with Hyper Stack", @"siteauto");
    NSStackView *side = vstack(@[makeButton(@"Start", @"start"), makeButton(@"Stop", @"stop"), makeButton(@"Open site", @"open"),
                                  makeButton(@"phpMyAdmin", @"pma"), makeButton(@"Import SQL...", @"import"),
                                  makeButton(@"Snapshots...", @"snapshots"), makeButton(@"Share on the internet...", @"share"),
                                  makeButton(@"Copy public address", @"copyshare"), makeButton(@"Open folder", @"folder"),
                                  makeLabel(@"PHP version:"), phpPop, makeButton(@"Switch PHP", @"switchphp"), siteAuto,
                                  makeButton(@"Remove from list", @"forget")], 8);
    for (NSView *v in side.views) {
        if ([v isKindOfClass:[NSButton class]] && v != siteAuto) {
            [v.widthAnchor constraintEqualToConstant:170].active = YES;
        }
    }
    [phpPop.widthAnchor constraintEqualToConstant:170].active = YES;
    NSStackView *projects = hstack(@[sites, side], 12);
    projects.alignment = NSLayoutAttributeTop;

    // Services
    NSScrollView *svcs = makeTable(&svcTable, svcData, @[@"Service", @"Status", @"Port", @"Process"], @[@220, @120, @90, @90]);
    grow(svcs);

    // Health
    NSScrollView *healthScroll = makeText(&healthText);
    grow(healthScroll);
    NSStackView *health = vstack(@[hstack(@[makeButton(@"Check now", @"check"), makeButton(@"Apply safe fixes", @"fix")], 8), healthScroll], 8);

    // Logs
    logPop = [[NSPopUpButton alloc] initWithFrame:NSZeroRect pullsDown:NO];
    logPop.identifier = @"logfile";
    logPop.target = ctl;
    logPop.action = @selector(picked:);
    NSScrollView *logScroll = makeText(&logText);
    grow(logScroll);
    NSStackView *logs = vstack(@[hstack(@[makeLabel(@"File:"), logPop, makeButton(@"Refresh", @"logrefresh")], 8), logScroll], 8);

    // Settings
    loginCheck = makeCheck(@"Start Hyper Stack when I sign in", @"login");
    NSScrollView *setScroll = makeText(&settingsText);
    grow(setScroll);
    lanCheck = makeCheck(@"Let other devices on my network open my projects (phpMyAdmin always stays on this Mac)", @"lan");
    NSStackView *settings = vstack(@[loginCheck, lanCheck, setScroll, makeButton(@"PHP settings...", @"phpsettings"), makeLabel(@"To change ports run: hyper config set http_port 8080 (or https_port, mysql_port), then restart the services.")], 8);

    NSTabView *tabs = [[NSTabView alloc] initWithFrame:NSMakeRect(0, 0, 900, 400)];
    NSArray *pairs = @[@[@"Projects", projects], @[@"Services", svcs], @[@"Health check", health], @[@"Logs", logs], @[@"Settings", settings]];
    for (NSArray *p in pairs) [tabs addTabViewItem:tab(p[0], p[1])];
    grow(tabs);

    jobLabel = makeLabel(@"");
    NSScrollView *jobScroll = makeText(&jobLog);
    jobScroll.translatesAutoresizingMaskIntoConstraints = NO;
    [jobScroll.heightAnchor constraintEqualToConstant:120].active = YES;

    NSStackView *root = vstack(@[header, tabs, jobLabel, jobScroll], 8);
    root.alignment = NSLayoutAttributeWidth;
    root.edgeInsets = NSEdgeInsetsMake(12, 12, 12, 12);
    root.translatesAutoresizingMaskIntoConstraints = NO;
    NSView *content = win.contentView;
    [content addSubview:root];
    [NSLayoutConstraint activateConstraints:@[
        [root.leadingAnchor constraintEqualToAnchor:content.leadingAnchor],
        [root.trailingAnchor constraintEqualToAnchor:content.trailingAnchor],
        [root.topAnchor constraintEqualToAnchor:content.topAnchor],
        [root.bottomAnchor constraintEqualToAnchor:content.bottomAnchor],
    ]];

}

static void buildMenus(void) {
    NSMenu *bar = [NSMenu new];
    NSMenuItem *appItem = [NSMenuItem new];
    [bar addItem:appItem];
    NSMenu *appMenu = [[NSMenu alloc] initWithTitle:@"Hyper Stack"];
    [appMenu addItemWithTitle:@"Hide Hyper Stack" action:@selector(hide:) keyEquivalent:@"h"];
    [appMenu addItem:[NSMenuItem separatorItem]];
    [appMenu addItemWithTitle:@"Quit Hyper Stack" action:@selector(terminate:) keyEquivalent:@"q"];
    appItem.submenu = appMenu;

    NSMenuItem *editItem = [NSMenuItem new];
    [bar addItem:editItem];
    NSMenu *edit = [[NSMenu alloc] initWithTitle:@"Edit"];
    [edit addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
    [edit addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
    [edit addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
    [edit addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];
    editItem.submenu = edit;

    NSMenuItem *winItem = [NSMenuItem new];
    [bar addItem:winItem];
    NSMenu *wm = [[NSMenu alloc] initWithTitle:@"Window"];
    [wm addItemWithTitle:@"Close" action:@selector(performClose:) keyEquivalent:@"w"];
    [wm addItemWithTitle:@"Minimize" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
    winItem.submenu = wm;
    [NSApp setMainMenu:bar];
    [NSApp setWindowsMenu:wm];
}

static NSMenu *statusMenu(void) {
    NSMenu *m = [NSMenu new];
    NSArray *items = @[@[@"Open Hyper Stack", @"show"], @[@"Open in the browser", @"web"], @[@"Stop all services", @"stopall"]];
    for (NSArray *it in items) {
        NSMenuItem *mi = [[NSMenuItem alloc] initWithTitle:it[0] action:@selector(menuItem:) keyEquivalent:@""];
        mi.target = ctl;
        mi.representedObject = it[1];
        [m addItem:mi];
    }
    [m addItem:[NSMenuItem separatorItem]];
    NSMenuItem *q = [[NSMenuItem alloc] initWithTitle:@"Quit" action:@selector(menuItem:) keyEquivalent:@""];
    q.target = ctl;
    q.representedObject = @"quit";
    [m addItem:q];
    return m;
}

static void buildStatusItem(void) {
    statusItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
    statusItem.button.toolTip = @"Hyper Stack";
    if (statusItem.button.image == nil) statusItem.button.title = @"H";
    if (!panelURL) {
        statusItem.menu = statusMenu();
        return;
    }
    statusItem.button.target = ctl;
    statusItem.button.action = @selector(iconClicked:);
    [statusItem.button sendActionOn:NSEventMaskLeftMouseUp | NSEventMaskRightMouseUp];
}

// ---------------------------------------------------------------- public API

void hs_set_page(const char *url) { pageURL = [NSURL URLWithString:S(url)]; }

void hs_set_panel(const char *url) { panelURL = [NSURL URLWithString:S(url)]; }

void hs_run(int showAtStart) {
    @autoreleasepool {
        [[NSProcessInfo processInfo] setProcessName:@"Hyper Stack"];
        [NSApplication sharedApplication];
        ctl = [HSCtl new];
        NSApp.delegate = ctl;
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        buildMenus();
        buildWindow();
        buildStatusItem();
        [NSApp finishLaunching];
        if (showAtStart) hs_show();
        [NSApp run];
    }
}

void hs_quit(void) {
    later(^{
        quitting = YES;
        [NSApp stop:nil];
        NSEvent *e = [NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint modifierFlags:0 timestamp:0
                                    windowNumber:0 context:nil subtype:0 data1:0 data2:0];
        [NSApp postEvent:e atStart:YES];
    });
}

void hs_show(void) {
    later(^{
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
        [win makeKeyAndOrderFront:nil];
        [NSApp activateIgnoringOtherApps:YES];
    });
}

void hs_set_icon(const void *png, int len) {
    NSData *d = [NSData dataWithBytes:png length:(NSUInteger)len];
    later(^{
        NSImage *img = [[NSImage alloc] initWithData:d];
        if (!img) return;
        [NSApp setApplicationIconImage:img];
        NSImage *small = [img copy];
        small.size = NSMakeSize(18, 18);
        statusItem.button.image = small;
        statusItem.button.title = @"";
    });
}

static void fillPopup(NSPopUpButton *p, NSArray<NSString *> *items, NSArray<NSString *> *__strong *shown) {
    if (*shown && [*shown isEqualToArray:items]) return;
    NSString *keep = p.titleOfSelectedItem;
    [p removeAllItems];
    [p addItemsWithTitles:items];
    if (keep && [items containsObject:keep]) [p selectItemWithTitle:keep];
    *shown = items;
}

// An empty list arrives from Go as null (NSNull here), which cannot be iterated.
static NSArray *list(id v) { return [v isKindOfClass:[NSArray class]] ? v : @[]; }

void hs_update(const char *json) {
    NSData *d = [S(json) dataUsingEncoding:NSUTF8StringEncoding];
    later(^{
        NSDictionary *o = [NSJSONSerialization JSONObjectWithData:d options:0 error:nil];
        if (![o isKindOfClass:[NSDictionary class]]) return;
        statusLabel.stringValue = o[@"status"] ?: @"";
        if ([o[@"updateTitle"] isKindOfClass:[NSString class]]) buttons[@"update"].title = o[@"updateTitle"];
        buttons[@"install"].hidden = ![o[@"installVisible"] boolValue];
        BOOL all = [o[@"allEnabled"] boolValue];
        buttons[@"startall"].enabled = all;
        buttons[@"stopall"].enabled = all;
        lanCheck.state = [o[@"lanOn"] boolValue] ? NSControlStateValueOn : NSControlStateValueOff;
        lanCheck.enabled = [o[@"allEnabled"] boolValue];
        loginCheck.state = [o[@"loginOn"] boolValue] ? NSControlStateValueOn : NSControlStateValueOff;
        settingsText.string = o[@"settings"] ?: @"";
        fillPopup(phpPop, list(o[@"php"]), &shownPHP);
        NSArray *logs = list(o[@"logs"]);
        BOOL first = shownLogs == nil || shownLogs.count == 0;
        fillPopup(logPop, logs, &shownLogs);
        if (first && logs.count > 0) act(@"logfile", logs[0]);

        NSMutableArray *names = [NSMutableArray array], *rows = [NSMutableArray array];
        for (NSDictionary *s in list(o[@"sites"])) {
            [names addObject:s[@"name"] ?: @""];
            [rows addObject:list(s[@"cells"])];
        }
        siteNames = names;
        siteData.rows = rows;
        NSString *want = selectedName;
        [siteTable reloadData];
        NSInteger idx = want ? (NSInteger)[names indexOfObject:want] : NSNotFound;
        if (idx == NSNotFound) idx = names.count > 0 ? 0 : -1;
        if (idx >= 0) {
            [siteTable selectRowIndexes:[NSIndexSet indexSetWithIndex:(NSUInteger)idx] byExtendingSelection:NO];
        }
        svcData.rows = list(o[@"services"]);
        [svcTable reloadData];
    });
}

void hs_set_selection(const char *json) {
    NSData *d = [S(json) dataUsingEncoding:NSUTF8StringEncoding];
    later(^{
        NSDictionary *o = [NSJSONSerialization JSONObjectWithData:d options:0 error:nil];
        if (![o isKindOfClass:[NSDictionary class]]) return;
        for (NSString *k in @[@"start", @"stop", @"open", @"pma", @"import", @"folder", @"switchphp", @"forget", @"snapshots", @"share", @"copyshare"]) {
            buttons[k].enabled = [o[k] boolValue];
        }
        if ([o[@"shareTitle"] isKindOfClass:[NSString class]]) buttons[@"share"].title = o[@"shareTitle"];
        siteAuto.enabled = [o[@"siteauto"] boolValue];
        phpPop.enabled = [o[@"switchphp"] boolValue];
        siteAuto.state = [o[@"siteautoOn"] boolValue] ? NSControlStateValueOn : NSControlStateValueOff;
        NSNumber *pi = o[@"phpIndex"];
        // -1 clears it: the project wants a version this Mac does not have (7.4).
        if (pi && [pi integerValue] < phpPop.numberOfItems) [phpPop selectItemAtIndex:[pi integerValue]];
    });
}

void hs_set_job(const char *title, const char *log) {
    NSString *t = S(title), *l = S(log);
    later(^{
        jobLabel.stringValue = t;
        if (![jobLog.string isEqualToString:l]) {
            jobLog.string = l;
            [jobLog scrollRangeToVisible:NSMakeRange(l.length, 0)];
        }
    });
}

void hs_set_text(int which, const char *text) {
    NSString *t = S(text);
    later(^{
        NSTextView *tv = which == 0 ? healthText : logText;
        tv.string = t;
        [tv scrollRangeToVisible:NSMakeRange(t.length, 0)];
    });
}

// ---------------------------------------------------------------- dialogs

int hs_alert(const char *title, const char *msg, int warn, const char *b1, const char *b2, const char *b3) {
    __block int result = 0;
    NSString *t = S(title), *m = S(msg), *s1 = S(b1), *s2 = b2 ? S(b2) : nil, *s3 = b3 ? S(b3) : nil;
    onMain(^{
        NSAlert *a = [NSAlert new];
        a.messageText = t;
        a.informativeText = m;
        a.alertStyle = warn ? NSAlertStyleWarning : NSAlertStyleInformational;
        [a addButtonWithTitle:s1];
        if (s2) [a addButtonWithTitle:s2];
        if (s3) [a addButtonWithTitle:s3];
        [NSApp activateIgnoringOtherApps:YES];
        result = (int)([a runModal] - NSAlertFirstButtonReturn);
    });
    return result;
}

static char *panel(NSString *title, BOOL folders) {
    __block char *out = NULL;
    onMain(^{
        NSOpenPanel *p = [NSOpenPanel openPanel];
        p.title = title;
        p.canChooseFiles = !folders;
        p.canChooseDirectories = folders;
        p.canCreateDirectories = folders;
        p.allowsMultipleSelection = NO;
        [NSApp activateIgnoringOtherApps:YES];
        if ([p runModal] == NSModalResponseOK && p.URL.path) out = strdup(p.URL.path.UTF8String);
    });
    return out;
}

char *hs_open_file(const char *title) { return panel(S(title), NO); }
char *hs_open_folder(const char *title) { return panel(S(title), YES); }

@interface HSBrowse : NSObject
@property(strong) NSTextField *field;
- (void)browse:(id)sender;
@end
@implementation HSBrowse
- (void)browse:(id)sender {
    NSOpenPanel *p = [NSOpenPanel openPanel];
    p.title = @"Choose the install folder";
    p.canChooseFiles = NO;
    p.canChooseDirectories = YES;
    p.canCreateDirectories = YES;
    if ([p runModal] == NSModalResponseOK && p.URL.path) self.field.stringValue = p.URL.path;
}
@end

int hs_snapshot_dialog(const char *title, const char *msg, const char *items, char **outLabel, int *outIndex) {
    __block int result = -1;
    NSString *t = S(title), *m = S(msg);
    NSData *d = [S(items) dataUsingEncoding:NSUTF8StringEncoding];
    onMain(^{
        NSArray *entries = list([NSJSONSerialization JSONObjectWithData:d options:0 error:nil]);
        NSAlert *a = [NSAlert new];
        a.messageText = t;
        a.informativeText = m;
        NSView *acc = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 440, 64)];
        NSTextField *label = [NSTextField textFieldWithString:@""];
        label.placeholderString = @"Label for a new snapshot (optional)";
        label.frame = NSMakeRect(0, 36, 440, 24);
        NSPopUpButton *pop = [[NSPopUpButton alloc] initWithFrame:NSMakeRect(0, 0, 440, 28) pullsDown:NO];
        for (id it in entries) {
            if ([it isKindOfClass:[NSString class]]) [pop addItemWithTitle:it];
        }
        if (pop.numberOfItems == 0) {
            [pop addItemWithTitle:@"No snapshots yet"];
            pop.enabled = NO;
        }
        [acc addSubview:label];
        [acc addSubview:pop];
        a.accessoryView = acc;
        [a addButtonWithTitle:@"Save a snapshot now"];
        NSButton *restore = [a addButtonWithTitle:@"Restore selected"];
        NSButton *del = [a addButtonWithTitle:@"Delete selected"];
        [a addButtonWithTitle:@"Close"];
        restore.enabled = del.enabled = pop.enabled;
        [NSApp activateIgnoringOtherApps:YES];
        NSModalResponse r = [a runModal];
        int choice = (int)(r - NSAlertFirstButtonReturn);
        if (choice >= 0 && choice <= 2) {
            result = choice;
            *outLabel = strdup(label.stringValue.UTF8String);
            *outIndex = (int)pop.indexOfSelectedItem;
        }
    });
    return result;
}

int hs_php_dialog(int *vals) {
    __block int accepted = 0;
    onMain(^{
        NSAlert *a = [NSAlert new];
        a.messageText = @"PHP settings";
        a.informativeText = @"For every project. Saving restarts PHP, which takes a few seconds.";
        NSArray *names = @[@"Memory limit (MB)", @"Largest upload (MB)", @"Time limit (seconds, 0 for none)", @"Form fields (max_input_vars)"];
        NSView *acc = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 340, 124)];
        NSMutableArray<NSTextField *> *fields = [NSMutableArray array];
        for (int i = 0; i < 4; i++) {
            CGFloat y = 96 - i * 32;
            NSTextField *l = [NSTextField labelWithString:names[i]];
            l.frame = NSMakeRect(0, y + 2, 220, 20);
            NSTextField *f = [NSTextField textFieldWithString:[NSString stringWithFormat:@"%d", vals[i]]];
            f.frame = NSMakeRect(230, y, 110, 24);
            [acc addSubview:l];
            [acc addSubview:f];
            [fields addObject:f];
        }
        a.accessoryView = acc;
        [a addButtonWithTitle:@"Save"];
        [a addButtonWithTitle:@"Cancel"];
        [NSApp activateIgnoringOtherApps:YES];
        if ([a runModal] == NSAlertFirstButtonReturn) {
            accepted = 1;
            // Anything that is not a whole number becomes -1, which Go refuses with a message.
            for (int i = 0; i < 4; i++) {
                NSScanner *sc = [NSScanner scannerWithString:fields[i].stringValue];
                int n;
                vals[i] = [sc scanInt:&n] && sc.isAtEnd ? n : -1;
            }
        }
    });
    return accepted;
}

int hs_install_dialog(const char *dir, int dirEditable, int httpPort, int httpsPort, int mysqlPort, char **outDir, int *outPorts) {
    __block int accepted = 0;
    NSString *d0 = S(dir);
    onMain(^{
        NSAlert *a = [NSAlert new];
        a.messageText = @"Install Hyper Stack";
        a.informativeText = @"Choose one folder. Everything goes inside it, with a www folder for your projects. "
                             "It downloads about 400 MB and asks for your password once, to trust the local certificate and edit the hosts file.";
        NSView *acc = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 460, 96)];
        NSTextField *df = [NSTextField textFieldWithString:d0];
        df.frame = NSMakeRect(0, 66, 360, 24);
        df.editable = dirEditable != 0;
        NSButton *br = [NSButton buttonWithTitle:@"Browse..." target:nil action:nil];
        br.frame = NSMakeRect(366, 64, 94, 28);
        br.enabled = dirEditable != 0;
        HSBrowse *bh = [HSBrowse new];
        bh.field = df;
        br.target = bh;
        br.action = @selector(browse:);
        [acc addSubview:df];
        [acc addSubview:br];
        NSArray *names = @[@"http", @"https", @"mysql"];
        int vals[3] = {httpPort, httpsPort, mysqlPort};
        NSMutableArray<NSTextField *> *fields = [NSMutableArray array];
        for (int i = 0; i < 3; i++) {
            NSTextField *l = [NSTextField labelWithString:names[i]];
            l.frame = NSMakeRect(i * 150, 30, 50, 20);
            NSTextField *f = [NSTextField textFieldWithString:[NSString stringWithFormat:@"%d", vals[i]]];
            f.frame = NSMakeRect(i * 150 + 52, 28, 80, 24);
            [acc addSubview:l];
            [acc addSubview:f];
            [fields addObject:f];
        }
        NSTextField *note = [NSTextField labelWithString:@"Change the ports only if Laragon or XAMPP is running."];
        note.frame = NSMakeRect(0, 2, 460, 18);
        [acc addSubview:note];
        a.accessoryView = acc;
        [a addButtonWithTitle:@"Install"];
        [a addButtonWithTitle:@"Cancel"];
        [NSApp activateIgnoringOtherApps:YES];
        if ([a runModal] == NSAlertFirstButtonReturn) {
            accepted = 1;
            *outDir = strdup(df.stringValue.UTF8String);
            for (int i = 0; i < 3; i++) outPorts[i] = fields[i].intValue;
        }
    });
    return accepted;
}
