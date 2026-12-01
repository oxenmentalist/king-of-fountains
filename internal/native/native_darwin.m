// AppKit boundary and menu idioms adapted from King of Lunch, MIT.
// Copyright (c) 2026 oxenmentalist. See THIRD_PARTY_NOTICES.md.
#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import "native.h"

extern void goNativeEvent(char *, uint64_t, char *, uint64_t);
static void emit(NSString *kind,uint64_t identifier,NSString *value,uint64_t token) { goNativeEvent((char *)kind.UTF8String,identifier,(char *)(value ?: @"").UTF8String,token); }
static NSString *copied(const char *text) { return text ? [NSString stringWithUTF8String:text] : @""; }
static NSString *json(id value) { NSData *d=[NSJSONSerialization dataWithJSONObject:value ?: NSNull.null options:NSJSONWritingFragmentsAllowed error:nil]; return d ? [[NSString alloc] initWithData:d encoding:NSUTF8StringEncoding] : @"null"; }
static NSString *shellHTML,*controlScript;
static WKWebsiteDataStore *documentDataStore;
static WKContentWorld *world(void) { return [WKContentWorld worldWithName:@"KING OF FOUNTAINS controls"]; }
static NSString *themePreference(void) { id s=[NSUserDefaults.standardUserDefaults objectForKey:@"Theme"]; return [@[@"system",@"light",@"dark"] containsObject:s ?: @""] ? s : @"system"; }
static void applyTheme(void) { NSString *s=themePreference(); NSApp.appearance=[s isEqual:@"light"] ? [NSAppearance appearanceNamed:NSAppearanceNameAqua] : [s isEqual:@"dark"] ? [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua] : nil; }

@interface KOFWebView : WKWebView
@end
@implementation KOFWebView
- (void)viewDidChangeEffectiveAppearance { [super viewDidChangeEffectiveAppearance]; BOOL dark=[[self.effectiveAppearance bestMatchFromAppearancesWithNames:@[NSAppearanceNameAqua,NSAppearanceNameDarkAqua]] isEqual:NSAppearanceNameDarkAqua]; self.underPageBackgroundColor=dark ? [NSColor colorWithSRGBRed:31./255 green:31./255 blue:40./255 alpha:1] : [NSColor colorWithSRGBRed:242./255 green:236./255 blue:188./255 alpha:1]; self.window.backgroundColor=self.underPageBackgroundColor; }
- (NSDragOperation)draggingEntered:(id<NSDraggingInfo>)sender { return [sender.draggingPasteboard canReadObjectForClasses:@[NSURL.class] options:@{NSPasteboardURLReadingFileURLsOnlyKey:@YES}] ? NSDragOperationCopy : NSDragOperationNone; }
- (NSDragOperation)draggingUpdated:(id<NSDraggingInfo>)sender { return [self draggingEntered:sender]; }
- (BOOL)prepareForDragOperation:(id<NSDraggingInfo>)sender { return [self draggingEntered:sender]!=NSDragOperationNone; }
- (BOOL)performDragOperation:(id<NSDraggingInfo>)sender { NSArray *urls=[sender.draggingPasteboard readObjectsForClasses:@[NSURL.class] options:@{NSPasteboardURLReadingFileURLsOnlyKey:@YES}]; for (NSURL *url in urls) emit(@"open",0,url.path,0); return urls.count>0; }
@end

@class KOFDelegate;
static KOFDelegate *delegate;
@interface KOFDocument : NSWindowController <NSWindowDelegate,WKNavigationDelegate,WKScriptMessageHandler,NSToolbarDelegate>
@property uint64_t identifier;
@property uint64_t revision;
@property uint64_t committedRevision;
@property BOOL ready,closed;
@property (copy) NSString *path,*pendingPayload,*statusText;
@property (strong) KOFWebView *web;
@property (strong) NSTextField *statusLabel;
@property (strong) NSButton *issueButton,*zoomButton;
- (void)command:(NSString *)name value:(id)value;
- (void)flush;
- (void)setStatus:(NSString *)text;
- (void)openEditor:(BOOL)choose;
@end
@interface KOFDelegate : NSObject <NSApplicationDelegate,NSMenuItemValidation>
@property (strong) NSMutableDictionary<NSNumber *,KOFDocument *> *documents;
@property BOOL receivedOpen;
- (void)openDocument:(id)sender;
- (void)reloadDocument:(id)sender;
- (void)performCommand:(id)sender;
- (void)selectAllInContext:(id)sender;
- (void)openEditor:(id)sender;
- (void)chooseEditor:(id)sender;
- (void)chooseTheme:(NSMenuItem *)sender;
@end
static KOFDocument *focused(void) { for (KOFDocument *d in delegate.documents.allValues) if (d.window==NSApp.keyWindow) return d; return nil; }
static KOFDocument *actionDocument(id sender) { return [sender isKindOfClass:KOFDocument.class] ? sender : focused(); }

@implementation KOFDocument
- (instancetype)init {
 NSWindow *w=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,940,800) styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskMiniaturizable|NSWindowStyleMaskResizable backing:NSBackingStoreBuffered defer:NO];
 self=[super initWithWindow:w]; if (self) {
 w.delegate=self; w.releasedWhenClosed=NO; w.minSize=NSMakeSize(400,300); w.tabbingMode=NSWindowTabbingModeDisallowed;
 WKWebViewConfiguration *config=[WKWebViewConfiguration new]; config.websiteDataStore=documentDataStore; config.defaultWebpagePreferences.allowsContentJavaScript=NO; config.preferences.javaScriptCanOpenWindowsAutomatically=NO;
 [config.userContentController addUserScript:[[WKUserScript alloc] initWithSource:controlScript injectionTime:WKUserScriptInjectionTimeAtDocumentEnd forMainFrameOnly:YES inContentWorld:world()]];
 [config.userContentController addScriptMessageHandler:self contentWorld:world() name:@"kof"];
 self.web=[[KOFWebView alloc] initWithFrame:w.contentView.bounds configuration:config]; self.web.autoresizingMask=NSViewWidthSizable|NSViewHeightSizable; self.web.navigationDelegate=self; self.web.allowsBackForwardNavigationGestures=NO; [self.web registerForDraggedTypes:@[NSPasteboardTypeFileURL]];
 [w.contentView addSubview:self.web];
 NSToolbar *toolbar=[[NSToolbar alloc] initWithIdentifier:@"ReaderToolbar"]; toolbar.delegate=self; toolbar.displayMode=NSToolbarDisplayModeIconOnly; toolbar.allowsUserCustomization=YES; toolbar.autosavesConfiguration=YES; w.toolbar=toolbar; w.toolbarStyle=NSWindowToolbarStyleUnifiedCompact;
 [w center]; [w setFrameAutosaveName:@"DocumentWindow"];
 } return self;
}
- (void)dealloc { emit(@"disposed",self.identifier,@"",0); }
- (void)windowWillClose:(NSNotification *)notification { if (self.closed) return; self.closed=YES; [self.web stopLoading]; self.web.navigationDelegate=nil; [self.web.configuration.userContentController removeScriptMessageHandlerForName:@"kof" contentWorld:world()]; emit(@"closed",self.identifier,@"",0); [delegate.documents removeObjectForKey:@(self.identifier)]; }
- (NSArray<NSToolbarItemIdentifier> *)toolbarDefaultItemIdentifiers:(NSToolbar *)toolbar { return @[@"open",@"reload",@"editor",NSToolbarFlexibleSpaceItemIdentifier,@"status",@"issues",@"zoom-out",@"zoom-reset",@"zoom-in"]; }
- (NSArray<NSToolbarItemIdentifier> *)toolbarAllowedItemIdentifiers:(NSToolbar *)toolbar { return @[@"open",@"reload",@"editor",@"status",@"issues",@"zoom-out",@"zoom-reset",@"zoom-in",@"zoom-fit",NSToolbarFlexibleSpaceItemIdentifier,NSToolbarSpaceItemIdentifier]; }
- (NSToolbarItem *)toolbar:(NSToolbar *)toolbar itemForItemIdentifier:(NSToolbarItemIdentifier)identifier willBeInsertedIntoToolbar:(BOOL)flag {
 NSToolbarItem *item=[[NSToolbarItem alloc] initWithItemIdentifier:identifier];
 if ([identifier isEqual:@"status"]) { self.statusLabel=[NSTextField labelWithString:self.statusText ?: @"Opening…"]; self.statusLabel.font=[NSFont systemFontOfSize:11]; self.statusLabel.textColor=NSColor.secondaryLabelColor; self.statusLabel.lineBreakMode=NSLineBreakByTruncatingTail; self.statusLabel.frame=NSMakeRect(0,0,170,18); self.statusLabel.accessibilityLabel=@"File watch status"; item.view=self.statusLabel; item.label=@"Watch status"; return item; }
 NSDictionary *labels=@{@"open":@"Open",@"reload":@"Reload",@"editor":@"Open in editor",@"issues":@"Issues",@"zoom-out":@"Zoom out",@"zoom-reset":@"Actual size",@"zoom-in":@"Zoom in",@"zoom-fit":@"Fit width"};
 NSDictionary *symbols=@{@"open":@"folder",@"reload":@"arrow.clockwise",@"editor":@"square.and.pencil",@"issues":@"exclamationmark.bubble",@"zoom-out":@"minus.magnifyingglass",@"zoom-in":@"plus.magnifyingglass",@"zoom-fit":@"arrow.left.and.right"};
 NSString *label=labels[identifier] ?: identifier; item.label=label; item.paletteLabel=label; item.toolTip=label;
 NSButton *button=[NSButton buttonWithTitle:[identifier isEqual:@"zoom-reset"] ? @"100%" : @"" target:self action:@selector(toolbarAction:)]; button.identifier=identifier; button.bezelStyle=NSBezelStyleTexturedRounded; button.toolTip=label; button.accessibilityLabel=label;
 if (symbols[identifier]) button.image=[NSImage imageWithSystemSymbolName:symbols[identifier] accessibilityDescription:label];
 if ([identifier isEqual:@"issues"]) { self.issueButton=button; button.title=@"0"; button.imagePosition=NSImageLeft; }
 if ([identifier isEqual:@"zoom-reset"]) self.zoomButton=button;
 [button sizeToFit]; item.view=button; return item;
}
- (void)toolbarAction:(NSButton *)sender { NSString *name=sender.identifier; if ([name isEqual:@"open"]) [delegate openDocument:nil]; else if ([name isEqual:@"reload"]) emit(@"reload",self.identifier,@"",0); else if ([name isEqual:@"editor"]) [self openEditor:NO]; else [self command:name value:nil]; }
- (void)command:(NSString *)name value:(id)value { if (!self.ready || self.closed) return; [self.web callAsyncJavaScript:@"return KOF.command(name, value)" arguments:@{@"name":name,@"value":value ?: NSNull.null} inFrame:nil inContentWorld:world() completionHandler:nil]; }
- (void)setStatus:(NSString *)text { self.statusText=text; self.statusLabel.stringValue=text; self.statusLabel.toolTip=text; if (self.ready) [self.web callAsyncJavaScript:@"KOF.status(text)" arguments:@{@"text":text} inFrame:nil inContentWorld:world() completionHandler:nil]; }
- (void)flush {
 if (self.closed || !self.ready) return;
 [self.web callAsyncJavaScript:@"KOF.begin(revision)" arguments:@{@"revision":@(self.revision)} inFrame:nil inContentWorld:world() completionHandler:nil];
 [self command:@"theme" value:themePreference()];
 if (self.statusText) [self setStatus:self.statusText];
 if (!self.pendingPayload) return;
 NSString *payload=self.pendingPayload; self.pendingPayload=nil; uint64_t revision=self.revision;
 [self.web callAsyncJavaScript:@"return await KOF.update(JSON.parse(payload))" arguments:@{@"payload":payload} inFrame:nil inContentWorld:world() completionHandler:^(id value,NSError *error) { if (self.closed || revision!=self.revision) return; if (error) { [self setStatus:@"Render failed — press ⌘R to retry"]; emit(@"error",self.identifier,error.localizedDescription,revision); } }];
}
- (void)userContentController:(WKUserContentController *)controller didReceiveScriptMessage:(WKScriptMessage *)message {
 if (self.closed || !message.frameInfo.mainFrame || ![message.name isEqual:@"kof"] || ![message.body isKindOfClass:NSDictionary.class]) return;
 NSDictionary *body=message.body; NSString *name=body[@"name"]; if (![name isKindOfClass:NSString.class]) return;
 if ([name isEqual:@"ready"]) { self.ready=YES; [self flush]; emit(@"web-ready",self.identifier,@"",0); return; }
 if ([name isEqual:@"layout"] || [name isEqual:@"view"] || [name isEqual:@"error"]) {
 id number=body[@"revision"]; if (![number isKindOfClass:NSNumber.class]) return; uint64_t expected=[name isEqual:@"view"] ? self.committedRevision : self.revision; if ([number unsignedLongLongValue]!=expected) return;
 if ([name isEqual:@"layout"] || [name isEqual:@"view"]) {
 if (![body[@"pages"] isKindOfClass:NSNumber.class] || ![body[@"issues"] isKindOfClass:NSNumber.class] || ![body[@"zoom"] isKindOfClass:NSNumber.class]) return;
 self.issueButton.title=[body[@"issues"] stringValue]; self.issueButton.accessibilityLabel=[NSString stringWithFormat:@"%@ issues. Show source inspector",body[@"issues"]];
 double zoom=[body[@"zoom"] doubleValue]; self.zoomButton.title=[NSString stringWithFormat:@"%.0f%%",zoom<=3 ? zoom*100 : zoom];
 if ([name isEqual:@"layout"]) { self.committedRevision=self.revision; emit(@"loaded",self.identifier,json(body),self.revision); }
 } else { NSString *text=body[@"message"]; if (![text isKindOfClass:NSString.class] || text.length>4096) return; [self setStatus:text]; emit(@"error",self.identifier,text,self.revision); }
 return;
 }
 if ([name isEqual:@"action"]) {
 NSString *action=body[@"action"]; if (![action isKindOfClass:NSString.class]) return;
 if ([action isEqual:@"open"]) [delegate openDocument:nil];
 else if ([action isEqual:@"reload"]) emit(@"reload",self.identifier,@"",0);
 else if ([action isEqual:@"editor"]) [self openEditor:NO];
 else if ([action isEqual:@"copy-location"]) { NSString *location=body[@"location"]; if ([location isKindOfClass:NSString.class] && location.length<=8192 && [location hasPrefix:[self.path stringByAppendingString:@":"]]) { [NSPasteboard.generalPasteboard clearContents]; [NSPasteboard.generalPasteboard setString:location forType:NSPasteboardTypeString]; } }
 }
}
- (void)openEditor:(BOOL)choose {
 NSString *saved=[NSUserDefaults.standardUserDefaults stringForKey:@"EditorApplication"];
 if (!choose && saved.length && [NSFileManager.defaultManager fileExistsAtPath:saved]) { [self launchEditor:saved]; return; }
 if (self.window.attachedSheet) return;
 NSOpenPanel *panel=[NSOpenPanel openPanel]; panel.canChooseDirectories=NO; panel.canChooseFiles=YES; panel.allowsMultipleSelection=NO; panel.allowedContentTypes=@[UTTypeApplicationBundle]; panel.directoryURL=[NSURL fileURLWithPath:@"/Applications"]; panel.prompt=@"Choose editor"; panel.message=@"Choose the application you use to edit Fountain files. The screenplay remains read-only here.";
 [panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse response) { if (response!=NSModalResponseOK || self.closed) return; NSString *path=panel.URL.path; NSBundle *app=[NSBundle bundleWithPath:path]; if ([app.bundleIdentifier isEqual:@"dev.kingoffountains.app"] || [path isEqual:NSBundle.mainBundle.bundlePath]) { [self setStatus:@"Choose a text editor rather than KING OF FOUNTAINS."]; return; } [NSUserDefaults.standardUserDefaults setObject:path forKey:@"EditorApplication"]; [self launchEditor:path]; }];
}
- (void)launchEditor:(NSString *)application {
 NSWorkspaceOpenConfiguration *config=[NSWorkspaceOpenConfiguration configuration]; config.activates=YES;
 [[NSWorkspace sharedWorkspace] openURLs:@[[NSURL fileURLWithPath:self.path]] withApplicationAtURL:[NSURL fileURLWithPath:application] configuration:config completionHandler:^(NSRunningApplication *app,NSError *error) { if (error) dispatch_async(dispatch_get_main_queue(),^{ if (!self.closed) [self setStatus:[@"Could not open editor: " stringByAppendingString:error.localizedDescription]]; }); }];
}
- (void)webView:(WKWebView *)web decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))decision {
 NSString *url=action.request.URL.absoluteString; BOOL allowed=action.navigationType==WKNavigationTypeOther && ([url isEqual:@"about:blank"] || [url isEqual:@"kof-document://viewer/"]); decision(allowed ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}
- (void)webView:(WKWebView *)web didFailNavigation:(WKNavigation *)navigation withError:(NSError *)error { if (!self.closed && error.code!=NSURLErrorCancelled) { [self setStatus:@"Renderer could not load — press ⌘R to retry"]; emit(@"error",self.identifier,error.localizedDescription,self.revision); } }
- (void)webView:(WKWebView *)web didFailProvisionalNavigation:(WKNavigation *)navigation withError:(NSError *)error { [self webView:web didFailNavigation:navigation withError:error]; }
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)web { self.ready=NO; [self setStatus:@"Renderer stopped — press ⌘R to reload"]; emit(@"renderer-reset",self.identifier,@"The WebKit process stopped. Reloading the file.",self.revision); [self.web loadHTMLString:shellHTML baseURL:[NSURL URLWithString:@"kof-document://viewer/"]]; }
@end

@implementation KOFDelegate
- (instancetype)init { self=[super init]; if(self) self.documents=[NSMutableDictionary dictionary]; return self; }
- (void)applicationDidFinishLaunching:(NSNotification *)notification { emit(@"ready",0,@"",0); [NSApp activateIgnoringOtherApps:YES]; dispatch_after(dispatch_time(DISPATCH_TIME_NOW,250*NSEC_PER_MSEC),dispatch_get_main_queue(),^{ if (!self.receivedOpen && self.documents.count==0 && !getenv("KOF_CHECK")) [self openDocument:nil]; }); }
- (void)applicationDidBecomeActive:(NSNotification *)notification { emit(@"activated",0,@"",0); }
- (void)didWake:(NSNotification *)notification { emit(@"activated",0,@"",0); }
- (void)applicationWillTerminate:(NSNotification *)notification { emit(@"quit",0,@"",0); }
- (void)application:(NSApplication *)application openURLs:(NSArray<NSURL *> *)urls { self.receivedOpen=YES; for(NSURL *url in urls) if(url.isFileURL) emit(@"open",0,url.path,0); }
- (BOOL)applicationShouldHandleReopen:(NSApplication *)application hasVisibleWindows:(BOOL)visible { if(!visible) [self openDocument:nil]; return YES; }
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)application { return NO; }
- (void)openDocument:(id)sender { NSOpenPanel *p=[NSOpenPanel openPanel]; p.canChooseDirectories=NO; p.allowsMultipleSelection=YES; p.allowedContentTypes=@[[UTType typeWithFilenameExtension:@"fountain"] ?: UTTypePlainText,UTTypePlainText]; p.allowsOtherFileTypes=NO; p.message=@"Choose a Fountain screenplay or a plain-text script."; [p beginWithCompletionHandler:^(NSModalResponse r){ if(r==NSModalResponseOK) for(NSURL *url in p.URLs) emit(@"open",0,url.path,0); }]; }
- (void)reloadDocument:(id)sender { KOFDocument *d=actionDocument(sender); if(d) emit(@"reload",d.identifier,@"",0); }
- (void)openEditor:(id)sender { [actionDocument(sender) openEditor:NO]; }
- (void)chooseEditor:(id)sender { [actionDocument(sender) openEditor:YES]; }
- (void)performCommand:(NSMenuItem *)sender { [focused() command:sender.representedObject value:nil]; }
- (void)selectAllInContext:(id)sender { KOFDocument *d=focused(); if(d) [d command:@"select-all" value:nil]; else [NSApp.keyWindow.firstResponder tryToPerform:@selector(selectAll:) with:sender]; }
- (void)chooseTheme:(NSMenuItem *)sender { NSString *s=sender.representedObject; if(![@[@"system",@"light",@"dark"] containsObject:s ?: @""]) return; [NSUserDefaults.standardUserDefaults setObject:s forKey:@"Theme"]; applyTheme(); for(KOFDocument *d in self.documents.allValues) [d command:@"theme" value:s]; }
- (BOOL)validateMenuItem:(NSMenuItem *)item { if(item.action==@selector(chooseTheme:)) { item.state=[item.representedObject isEqual:themePreference()] ? NSControlStateValueOn : NSControlStateValueOff; return YES; } if(item.action==@selector(reloadDocument:) || item.action==@selector(performCommand:) || item.action==@selector(openEditor:) || item.action==@selector(chooseEditor:)) return focused()!=nil; return YES; }
@end

static NSMenu *submenu(NSMenu *bar,NSString *title) { NSMenuItem *p=[bar addItemWithTitle:title action:nil keyEquivalent:@""]; NSMenu *m=[[NSMenu alloc] initWithTitle:title]; p.submenu=m; return m; }
static NSMenuItem *item(NSMenu *m,NSString *title,SEL action,NSString *key,id target) { NSMenuItem *i=[m addItemWithTitle:title action:action keyEquivalent:key]; i.target=target; return i; }
static NSMenuItem *command(NSMenu *m,NSString *title,NSString *name,NSString *key) { NSMenuItem *i=item(m,title,@selector(performCommand:),key,delegate); i.representedObject=name; return i; }
void kof_run(const char *html,const char *controls) { @autoreleasepool {
 shellHTML=copied(html); controlScript=copied(controls); [NSApplication sharedApplication]; applyTheme(); [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular]; documentDataStore=[WKWebsiteDataStore nonPersistentDataStore]; delegate=[KOFDelegate new]; NSApp.delegate=delegate; [NSWorkspace.sharedWorkspace.notificationCenter addObserver:delegate selector:@selector(didWake:) name:NSWorkspaceDidWakeNotification object:nil];
 NSMenu *bar=[NSMenu new]; NSMenu *app=submenu(bar,@"KING OF FOUNTAINS"); item(app,@"About KING OF FOUNTAINS",@selector(orderFrontStandardAboutPanel:),@"",NSApp); [app addItem:NSMenuItem.separatorItem]; item(app,@"Hide KING OF FOUNTAINS",@selector(hide:),@"h",NSApp); NSMenuItem *others=item(app,@"Hide Others",@selector(hideOtherApplications:),@"h",NSApp); others.keyEquivalentModifierMask=NSEventModifierFlagCommand|NSEventModifierFlagOption; item(app,@"Show All",@selector(unhideAllApplications:),@"",NSApp); [app addItem:NSMenuItem.separatorItem]; item(app,@"Quit KING OF FOUNTAINS",@selector(terminate:),@"q",NSApp);
 NSMenu *file=submenu(bar,@"File"); item(file,@"Open…",@selector(openDocument:),@"o",delegate); item(file,@"Reload",@selector(reloadDocument:),@"r",delegate); item(file,@"Open in Editor",@selector(openEditor:),@"e",delegate); item(file,@"Choose Editor…",@selector(chooseEditor:),@"",delegate); [file addItem:NSMenuItem.separatorItem]; item(file,@"Close Window",@selector(performClose:),@"w",nil);
 NSMenu *edit=submenu(bar,@"Edit"); item(edit,@"Cut",@selector(cut:),@"x",nil); item(edit,@"Copy",@selector(copy:),@"c",nil); item(edit,@"Paste",@selector(paste:),@"v",nil); item(edit,@"Select All",@selector(selectAllInContext:),@"a",delegate); [edit addItem:NSMenuItem.separatorItem]; command(edit,@"Find…",@"find",@"f"); command(edit,@"Find Next",@"find-next",@"g"); NSMenuItem *prev=command(edit,@"Find Previous",@"find-previous",@"g"); prev.keyEquivalentModifierMask=NSEventModifierFlagCommand|NSEventModifierFlagShift;
 NSMenu *view=submenu(bar,@"View"); command(view,@"Zoom In",@"zoom-in",@"+"); NSMenuItem *alt=command(view,@"Zoom In",@"zoom-in",@"="); alt.hidden=YES; alt.allowsKeyEquivalentWhenHidden=YES; command(view,@"Zoom Out",@"zoom-out",@"-"); command(view,@"Actual Size",@"zoom-reset",@"0"); command(view,@"Fit to Width",@"zoom-fit",@"9"); [view addItem:NSMenuItem.separatorItem]; command(view,@"Show Issues",@"issues",@"i"); command(view,@"Show Source",@"source",@"u"); command(view,@"Next Issue",@"next-issue",@"]").keyEquivalentModifierMask=NSEventModifierFlagCommand|NSEventModifierFlagOption; command(view,@"Previous Issue",@"previous-issue",@"[").keyEquivalentModifierMask=NSEventModifierFlagCommand|NSEventModifierFlagOption;
 NSMenu *theme=submenu(view,@"Appearance"); for(NSString *s in @[@"System",@"Light",@"Dark"]) item(theme,s,@selector(chooseTheme:),@"",delegate).representedObject=s.lowercaseString;
 NSMenu *window=submenu(bar,@"Window"); item(window,@"Minimize",@selector(performMiniaturize:),@"m",nil); item(window,@"Zoom",@selector(performZoom:),@"",nil); NSApp.windowsMenu=window; NSApp.mainMenu=bar; [NSApp run];
 for(KOFDocument *d in delegate.documents.allValues.copy) [d.window close]; [NSWorkspace.sharedWorkspace.notificationCenter removeObserver:delegate]; NSApp.delegate=nil; delegate=nil; documentDataStore=nil; controlScript=nil; shellHTML=nil;
} }
void kof_show(uint64_t identifier,const char *path) { @autoreleasepool { NSString *name=copied(path); dispatch_async(dispatch_get_main_queue(),^{ delegate.receivedOpen=YES; KOFDocument *d=delegate.documents[@(identifier)]; if(!d) { d=[KOFDocument new]; d.identifier=identifier; d.path=name; d.window.title=name.lastPathComponent; d.window.representedURL=[NSURL fileURLWithPath:name]; delegate.documents[@(identifier)]=d; [d.web loadHTMLString:shellHTML baseURL:[NSURL URLWithString:@"kof-document://viewer/"]]; emit(@"opened",identifier,name,0); } [d.window makeKeyAndOrderFront:nil]; [NSApp activateIgnoringOtherApps:YES]; }); } }
void kof_focus(uint64_t identifier) { dispatch_async(dispatch_get_main_queue(),^{ [delegate.documents[@(identifier)].window makeKeyAndOrderFront:nil]; [NSApp activateIgnoringOtherApps:YES]; }); }
void kof_begin(uint64_t identifier,uint64_t revision) { dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(!d || d.closed || revision<d.revision) return; d.revision=revision; d.pendingPayload=nil; if(d.ready) [d.web callAsyncJavaScript:@"KOF.begin(revision)" arguments:@{@"revision":@(revision)} inFrame:nil inContentWorld:world() completionHandler:nil]; }); }
void kof_update(uint64_t identifier,uint64_t revision,const char *payload) { @autoreleasepool { NSString *p=copied(payload); dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(!d || d.closed || d.revision!=revision) return; d.pendingPayload=p; [d flush]; }); } }
void kof_status(uint64_t identifier,uint64_t revision,const char *message) { @autoreleasepool { NSString *text=copied(message); dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(d && !d.closed && d.revision==revision) [d setStatus:text]; }); } }
void kof_evaluate(uint64_t identifier,uint64_t token,const char *script) { @autoreleasepool { NSString *code=copied(script); dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(!d || d.closed) return; [d.web evaluateJavaScript:code inFrame:nil inContentWorld:world() completionHandler:^(id value,NSError *error){ if(!d.closed) emit(@"evaluated",identifier,error ? json(@{@"error":error.localizedDescription}) : json(value),token); }]; }); } }
void kof_action(uint64_t identifier,const char *action) { @autoreleasepool { NSString *name=copied(action); dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(!d || d.closed) return; if([name isEqual:@"close"]) [d.window performClose:nil]; else if([name isEqual:@"reload"]) emit(@"reload",identifier,@"",0); else if([name hasPrefix:@"theme-"]) { NSString *s=[name substringFromIndex:6]; NSMenuItem *i=[NSMenuItem new]; i.representedObject=s; [delegate chooseTheme:i]; } else [d command:name value:nil]; }); } }
void kof_resize(uint64_t identifier,int width,int height) { dispatch_async(dispatch_get_main_queue(),^{ [delegate.documents[@(identifier)].window setContentSize:NSMakeSize(width,height)]; }); }
void kof_snapshot(uint64_t identifier,uint64_t token,const char *path) { @autoreleasepool { NSString *destination=copied(path); dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(!d || d.closed) return; WKSnapshotConfiguration *config=[WKSnapshotConfiguration new]; [d.web takeSnapshotWithConfiguration:config completionHandler:^(NSImage *image,NSError *error){ if(d.closed) return; NSData *data=image ? [[[NSBitmapImageRep alloc] initWithData:image.TIFFRepresentation] representationUsingType:NSBitmapImageFileTypePNG properties:@{}] : nil; BOOL success=data && [data writeToFile:destination atomically:YES]; emit(@"snapshot",identifier,success ? destination : error.localizedDescription ?: @"Snapshot failed",token); }]; }); } }
void kof_stop(void) { dispatch_async(dispatch_get_main_queue(),^{ [NSApp stop:nil]; [NSApp postEvent:[NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0] atStart:NO]; }); }
