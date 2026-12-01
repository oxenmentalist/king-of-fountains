// AppKit boundary and menu idioms adapted from King of Lunch, MIT.
// Copyright (c) 2026 oxenmentalist. See THIRD_PARTY_NOTICES.md.
#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import <PDFKit/PDFKit.h>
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

// Export a frozen copy in its own web view. The reader can keep watching and
// navigating while this job captures vector pages at their physical size.
@interface KOFPDFExport : NSObject <WKNavigationDelegate>
@property (strong) WKWebView *web;
@property (strong) NSMutableData *data;
@property (copy) NSString *path;
@property (copy) void (^completion)(NSString *);
@property NSUInteger pageCount,pageIndex,activity;
@property CGContextRef context;
@property BOOL finished;
- (void)start:(NSString *)html pages:(NSUInteger)pages path:(NSString *)path completion:(void (^)(NSString *))completion;
- (void)finish:(NSString *)error;
- (void)watchProgress;
@end
@implementation KOFPDFExport
- (void)dealloc { if(self.context) CGContextRelease(self.context); }
- (void)finish:(NSString *)error {
 if(self.finished) return; self.finished=YES;
 [self.web stopLoading]; self.web.navigationDelegate=nil; self.web=nil;
 if(self.context) { CGPDFContextClose(self.context); CGContextRelease(self.context); self.context=NULL; }
 void (^completion)(NSString *)=self.completion; self.completion=nil;
 if(completion) completion(error);
}
- (void)start:(NSString *)html pages:(NSUInteger)pages path:(NSString *)path completion:(void (^)(NSString *))completion {
 self.path=path; self.pageCount=pages; self.completion=completion;
 WKWebViewConfiguration *configuration=[WKWebViewConfiguration new]; configuration.websiteDataStore=documentDataStore; configuration.defaultWebpagePreferences.allowsContentJavaScript=NO;
 self.web=[[WKWebView alloc] initWithFrame:NSMakeRect(0,0,816,1056) configuration:configuration]; self.web.navigationDelegate=self; self.web.appearance=[NSAppearance appearanceNamed:NSAppearanceNameAqua];
 [self.web loadHTMLString:html baseURL:[NSURL URLWithString:@"kof-document://export/"]];
 [self watchProgress];
}
- (void)watchProgress {
 NSUInteger activity=++self.activity; __weak KOFPDFExport *weakSelf=self;
 dispatch_after(dispatch_time(DISPATCH_TIME_NOW,45*NSEC_PER_SEC),dispatch_get_main_queue(),^{ KOFPDFExport *job=weakSelf; if(job && !job.finished && job.activity==activity) [job finish:@"PDF export timed out. Try exporting again."]; });
}
- (void)webView:(WKWebView *)web didFinishNavigation:(WKNavigation *)navigation {
 [self watchProgress];
 [web callAsyncJavaScript:@"await document.fonts.ready; const faces=await Promise.all(['16px \\\"Courier Prime\\\"','bold 16px \\\"Courier Prime\\\"','italic 16px \\\"Courier Prime\\\"','bold italic 16px \\\"Courier Prime\\\"'].map(face=>document.fonts.load(face))); if(faces.some(face=>!face.length||face.some(font=>font.status!=='loaded')))throw new Error('Courier Prime could not load for PDF export.'); return document.querySelectorAll('.page-slot').length;" arguments:@{} inFrame:nil inContentWorld:world() completionHandler:^(id value,NSError *error) {
  if(self.finished) return;
  if(error || ![value isKindOfClass:NSNumber.class] || [value unsignedIntegerValue]!=self.pageCount) { [self finish:error.localizedDescription ?: @"The PDF layout could not be prepared."]; return; }
  self.data=[NSMutableData data]; CGDataConsumerRef consumer=CGDataConsumerCreateWithCFData((__bridge CFMutableDataRef)self.data); CGRect letter=CGRectMake(0,0,612,792);
  NSDictionary *metadata=@{(__bridge NSString *)kCGPDFContextCreator:@"KING OF FOUNTAINS",(__bridge NSString *)kCGPDFContextTitle:self.path.lastPathComponent.stringByDeletingPathExtension};
  self.context=CGPDFContextCreate(consumer,&letter,(__bridge CFDictionaryRef)metadata); CGDataConsumerRelease(consumer);
  if(!self.context) { [self finish:@"Could not create the PDF document."]; return; }
  [self capturePage];
 }];
}
- (void)capturePage {
 if(self.finished) return;
 if(self.pageIndex==self.pageCount) {
  CGPDFContextClose(self.context); CGContextRelease(self.context); self.context=NULL;
  NSError *error=nil; BOOL saved=[self.data writeToFile:self.path options:NSDataWritingAtomic error:&error];
  [self finish:saved ? nil : error.localizedDescription ?: @"Could not save the PDF file."]; return;
 }
 [self watchProgress];
 [self.web callAsyncJavaScript:@"const pages=[...document.querySelectorAll('.page-slot')]; pages.forEach((page,i)=>page.hidden=i!==index); const rect=pages[index].getBoundingClientRect(); if(Math.abs(rect.x)>.1||Math.abs(rect.y)>.1||Math.abs(rect.width-816)>.1||Math.abs(rect.height-1056)>.1)throw new Error('Unexpected PDF page dimensions.'); return true;" arguments:@{@"index":@(self.pageIndex)} inFrame:nil inContentWorld:world() completionHandler:^(id value,NSError *error) {
  if(self.finished) return;
  if(error) { [self finish:error.localizedDescription]; return; }
  WKPDFConfiguration *configuration=[WKPDFConfiguration new]; configuration.rect=CGRectMake(0,0,816,1056);
  [self watchProgress];
  [self.web createPDFWithConfiguration:configuration completionHandler:^(NSData *data,NSError *error) {
   if(self.finished) return;
   CGDataProviderRef provider=data ? CGDataProviderCreateWithCFData((__bridge CFDataRef)data) : NULL;
   CGPDFDocumentRef pdf=provider ? CGPDFDocumentCreateWithProvider(provider) : NULL;
   if(provider) CGDataProviderRelease(provider);
   CGPDFPageRef page=pdf && CGPDFDocumentGetNumberOfPages(pdf)==1 ? CGPDFDocumentGetPage(pdf,1) : NULL;
   if(error || !page) { if(pdf) CGPDFDocumentRelease(pdf); [self finish:error.localizedDescription ?: @"WebKit could not export a screenplay page."]; return; }
   CGPDFContextBeginPage(self.context,NULL); CGContextSaveGState(self.context);
   CGRect letter=CGRectMake(0,0,612,792); CGContextSetRGBFillColor(self.context,1,1,1,1); CGContextFillRect(self.context,letter);
   CGContextConcatCTM(self.context,CGPDFPageGetDrawingTransform(page,kCGPDFMediaBox,letter,0,true)); CGContextDrawPDFPage(self.context,page);
   CGContextRestoreGState(self.context); CGPDFContextEndPage(self.context); CGPDFDocumentRelease(pdf);
   self.pageIndex++; [self capturePage];
  }];
 }];
}
- (void)webView:(WKWebView *)web decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))decision { NSString *url=action.request.URL.absoluteString; decision(action.navigationType==WKNavigationTypeOther && ([url isEqual:@"about:blank"]||[url isEqual:@"kof-document://export/"]) ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel); }
- (void)webView:(WKWebView *)web didFailNavigation:(WKNavigation *)navigation withError:(NSError *)error { [self finish:error.localizedDescription]; }
- (void)webView:(WKWebView *)web didFailProvisionalNavigation:(WKNavigation *)navigation withError:(NSError *)error { [self finish:error.localizedDescription]; }
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)web { [self finish:@"The PDF renderer stopped. Try exporting again."]; }
@end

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
@property BOOL exporting,outlineVisible,followNeovim;
@property NSInteger followLine;
@property (copy) NSString *path,*pendingPayload,*statusText;
@property (strong) KOFWebView *web;
@property (strong) NSTextField *statusLabel;
@property (strong) NSButton *issueButton,*zoomButton;
@property (strong) KOFPDFExport *pdfExport;
- (void)command:(NSString *)name value:(id)value;
- (void)flush;
- (void)setStatus:(NSString *)text;
- (void)openEditor:(BOOL)choose;
- (void)exportPDF:(NSString *)path token:(uint64_t)token;
- (void)choosePDFDestination;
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
- (void)exportPDF:(id)sender;
- (void)chooseTheme:(NSMenuItem *)sender;
@end
static KOFDocument *focused(void) { for (KOFDocument *d in delegate.documents.allValues) if (d.window==NSApp.keyWindow) return d; return nil; }
static KOFDocument *actionDocument(id sender) { return [sender isKindOfClass:KOFDocument.class] ? sender : focused(); }

@implementation KOFDocument
- (instancetype)init {
 NSWindow *w=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,940,800) styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskMiniaturizable|NSWindowStyleMaskResizable backing:NSBackingStoreBuffered defer:NO];
 self=[super initWithWindow:w]; if (self) {
 self.followNeovim=YES;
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
- (void)windowWillClose:(NSNotification *)notification { if (self.closed) return; self.closed=YES; [self.pdfExport finish:@"PDF export cancelled because its document was closed."]; [self.web stopLoading]; self.web.navigationDelegate=nil; [self.web.configuration.userContentController removeScriptMessageHandlerForName:@"kof" contentWorld:world()]; emit(@"closed",self.identifier,@"",0); [delegate.documents removeObjectForKey:@(self.identifier)]; }
- (NSArray<NSToolbarItemIdentifier> *)toolbarDefaultItemIdentifiers:(NSToolbar *)toolbar { return @[@"open",@"outline",@"reload",@"editor",NSToolbarFlexibleSpaceItemIdentifier,@"status",@"issues",@"zoom-out",@"zoom-reset",@"zoom-in"]; }
- (NSArray<NSToolbarItemIdentifier> *)toolbarAllowedItemIdentifiers:(NSToolbar *)toolbar { return @[@"open",@"outline",@"follow-neovim",@"export-pdf",@"reload",@"editor",@"status",@"issues",@"zoom-out",@"zoom-reset",@"zoom-in",@"zoom-fit",NSToolbarFlexibleSpaceItemIdentifier,NSToolbarSpaceItemIdentifier]; }
- (NSToolbarItem *)toolbar:(NSToolbar *)toolbar itemForItemIdentifier:(NSToolbarItemIdentifier)identifier willBeInsertedIntoToolbar:(BOOL)flag {
 NSToolbarItem *item=[[NSToolbarItem alloc] initWithItemIdentifier:identifier];
 if ([identifier isEqual:@"status"]) { self.statusLabel=[NSTextField labelWithString:self.statusText ?: @"Opening…"]; self.statusLabel.font=[NSFont systemFontOfSize:11]; self.statusLabel.textColor=NSColor.secondaryLabelColor; self.statusLabel.lineBreakMode=NSLineBreakByTruncatingTail; self.statusLabel.frame=NSMakeRect(0,0,170,18); self.statusLabel.accessibilityLabel=@"File watch status"; item.view=self.statusLabel; item.label=@"Watch status"; return item; }
 NSDictionary *labels=@{@"open":@"Open",@"outline":@"Scene outline",@"follow-neovim":@"Follow Neovim",@"export-pdf":@"Export PDF",@"reload":@"Reload",@"editor":@"Open in editor",@"issues":@"Issues",@"zoom-out":@"Zoom out",@"zoom-reset":@"Actual size",@"zoom-in":@"Zoom in",@"zoom-fit":@"Fit width"};
 NSDictionary *symbols=@{@"open":@"folder",@"outline":@"sidebar.left",@"follow-neovim":@"scope",@"export-pdf":@"square.and.arrow.up",@"reload":@"arrow.clockwise",@"editor":@"square.and.pencil",@"issues":@"exclamationmark.bubble",@"zoom-out":@"minus.magnifyingglass",@"zoom-in":@"plus.magnifyingglass",@"zoom-fit":@"arrow.left.and.right"};
 NSString *label=labels[identifier] ?: identifier; item.label=label; item.paletteLabel=label; item.toolTip=label;
 NSButton *button=[NSButton buttonWithTitle:[identifier isEqual:@"zoom-reset"] ? @"100%" : @"" target:self action:@selector(toolbarAction:)]; button.identifier=identifier; button.bezelStyle=NSBezelStyleTexturedRounded; button.toolTip=label; button.accessibilityLabel=label;
 if (symbols[identifier]) button.image=[NSImage imageWithSystemSymbolName:symbols[identifier] accessibilityDescription:label];
 if ([identifier isEqual:@"issues"]) { self.issueButton=button; button.title=@"0"; button.imagePosition=NSImageLeft; }
 if ([identifier isEqual:@"zoom-reset"]) self.zoomButton=button;
 [button sizeToFit]; item.view=button; return item;
}
- (void)toolbarAction:(NSButton *)sender { NSString *name=sender.identifier; if ([name isEqual:@"open"]) [delegate openDocument:nil]; else if ([name isEqual:@"reload"]) emit(@"reload",self.identifier,@"",0); else if ([name isEqual:@"editor"]) [self openEditor:NO]; else if ([name isEqual:@"export-pdf"]) [self choosePDFDestination]; else [self command:name value:nil]; }
- (void)command:(NSString *)name value:(id)value { if (!self.ready || self.closed) return; [self.web callAsyncJavaScript:@"return KOF.command(name, value)" arguments:@{@"name":name,@"value":value ?: NSNull.null} inFrame:nil inContentWorld:world() completionHandler:nil]; }
- (void)setStatus:(NSString *)text { self.statusText=text; self.statusLabel.stringValue=text; self.statusLabel.toolTip=text; if (self.ready) [self.web callAsyncJavaScript:@"KOF.status(text)" arguments:@{@"text":text} inFrame:nil inContentWorld:world() completionHandler:nil]; }
- (void)flush {
 if (self.closed || !self.ready) return;
 [self.web callAsyncJavaScript:@"KOF.begin(revision)" arguments:@{@"revision":@(self.revision)} inFrame:nil inContentWorld:world() completionHandler:nil];
 [self command:@"theme" value:themePreference()];
 [self command:@"follow-line" value:@(self.followLine)];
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
 if([body[@"outlineVisible"] isKindOfClass:NSNumber.class]) self.outlineVisible=[body[@"outlineVisible"] boolValue];
 if([body[@"followNeovim"] isKindOfClass:NSNumber.class]) self.followNeovim=[body[@"followNeovim"] boolValue];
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
- (void)choosePDFDestination {
 if(self.window.attachedSheet || self.exporting) return;
 if(!self.ready || !self.committedRevision || self.committedRevision!=self.revision) return;
 NSSavePanel *panel=[NSSavePanel savePanel]; panel.allowedContentTypes=@[UTTypePDF]; panel.canCreateDirectories=YES; panel.extensionHidden=NO;
 panel.nameFieldStringValue=[self.path.lastPathComponent.stringByDeletingPathExtension stringByAppendingPathExtension:@"pdf"];
 panel.directoryURL=[NSURL fileURLWithPath:self.path.stringByDeletingLastPathComponent isDirectory:YES]; panel.prompt=@"Export"; panel.message=@"Export the completed screenplay as US Letter pages, with black text on white paper.";
 [panel beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse response) { if(response==NSModalResponseOK && !self.closed) [self exportPDF:panel.URL.path token:0]; }];
}
- (void)exportPDF:(NSString *)path token:(uint64_t)token {
 void (^failure)(NSString *)=^(NSString *error) {
  emit(@"pdf",self.identifier,error,token);
  if(!token && !self.closed && !self.window.attachedSheet) { NSAlert *alert=[NSAlert new]; alert.messageText=@"Could not export PDF"; alert.informativeText=error; [alert beginSheetModalForWindow:self.window completionHandler:nil]; }
 };
 if(self.closed || !self.ready || !self.committedRevision || self.committedRevision!=self.revision) { failure(@"Wait for the screenplay to finish updating, then export again."); return; }
 if(self.exporting) { failure(@"A PDF export is already in progress for this screenplay."); return; }
 NSString *destination=path.stringByStandardizingPath.stringByResolvingSymlinksInPath;
 NSString *source=self.path.stringByStandardizingPath.stringByResolvingSymlinksInPath;
 NSDictionary *a=[NSFileManager.defaultManager attributesOfItemAtPath:destination error:nil],*b=[NSFileManager.defaultManager attributesOfItemAtPath:source error:nil];
 BOOL sameFile=a && b && [a[NSFileSystemNumber] isEqual:b[NSFileSystemNumber]] && [a[NSFileSystemFileNumber] isEqual:b[NSFileSystemFileNumber]];
 if(!path.isAbsolutePath || ![path.pathExtension.lowercaseString isEqual:@"pdf"] || [destination isEqual:source] || sameFile) { failure(@"Choose a separate file with a .pdf extension. The screenplay source cannot be replaced."); return; }
 self.exporting=YES; uint64_t revision=self.committedRevision;
 [self.web callAsyncJavaScript:@"return KOF.exportDocument()" arguments:@{} inFrame:nil inContentWorld:world() completionHandler:^(id value,NSError *error) {
  if(self.closed) { self.exporting=NO; failure(@"PDF export cancelled because its document was closed."); return; }
  NSDictionary *snapshot=[value isKindOfClass:NSDictionary.class] ? value : nil;
  NSString *html=[snapshot[@"html"] isKindOfClass:NSString.class] ? snapshot[@"html"] : nil;
  NSNumber *pages=[snapshot[@"pages"] isKindOfClass:NSNumber.class] ? snapshot[@"pages"] : nil;
  if(error || !html || !pages || pages.integerValue<1 || pages.integerValue>5000 || ![snapshot[@"revision"] isKindOfClass:NSNumber.class] || [snapshot[@"revision"] unsignedLongLongValue]!=revision) { self.exporting=NO; failure(error.localizedDescription ?: @"The screenplay changed before export started. Try exporting again."); return; }
  KOFPDFExport *job=[KOFPDFExport new]; self.pdfExport=job;
  __weak KOFDocument *weakSelf=self;
  [job start:html pages:pages.unsignedIntegerValue path:path completion:^(NSString *error) {
   KOFDocument *document=weakSelf; if(!document) return; document.pdfExport=nil; document.exporting=NO;
   if(error) failure(error); else { emit(@"pdf",document.identifier,path,token); if(!document.closed) { document.statusLabel.stringValue=@"PDF exported"; document.statusLabel.toolTip=path; } }
  }];
 }];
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
- (void)exportPDF:(id)sender { [actionDocument(sender) choosePDFDestination]; }
- (void)performCommand:(NSMenuItem *)sender { [focused() command:sender.representedObject value:nil]; }
- (void)selectAllInContext:(id)sender { KOFDocument *d=focused(); if(d) [d command:@"select-all" value:nil]; else [NSApp.keyWindow.firstResponder tryToPerform:@selector(selectAll:) with:sender]; }
- (void)chooseTheme:(NSMenuItem *)sender { NSString *s=sender.representedObject; if(![@[@"system",@"light",@"dark"] containsObject:s ?: @""]) return; [NSUserDefaults.standardUserDefaults setObject:s forKey:@"Theme"]; applyTheme(); for(KOFDocument *d in self.documents.allValues) [d command:@"theme" value:s]; }
- (BOOL)validateMenuItem:(NSMenuItem *)item { if(item.action==@selector(chooseTheme:)) { item.state=[item.representedObject isEqual:themePreference()] ? NSControlStateValueOn : NSControlStateValueOff; return YES; } KOFDocument *document=focused(); if(item.action==@selector(exportPDF:)) return document && document.ready && document.committedRevision>0 && document.committedRevision==document.revision && !document.exporting; if(item.action==@selector(performCommand:)) { if([item.representedObject isEqual:@"outline"]) item.state=document.outlineVisible ? NSControlStateValueOn : NSControlStateValueOff; if([item.representedObject isEqual:@"follow-neovim"]) item.state=document.followNeovim ? NSControlStateValueOn : NSControlStateValueOff; } if(item.action==@selector(reloadDocument:) || item.action==@selector(performCommand:) || item.action==@selector(openEditor:) || item.action==@selector(chooseEditor:)) return document!=nil; return YES; }
@end

static NSMenu *submenu(NSMenu *bar,NSString *title) { NSMenuItem *p=[bar addItemWithTitle:title action:nil keyEquivalent:@""]; NSMenu *m=[[NSMenu alloc] initWithTitle:title]; p.submenu=m; return m; }
static NSMenuItem *item(NSMenu *m,NSString *title,SEL action,NSString *key,id target) { NSMenuItem *i=[m addItemWithTitle:title action:action keyEquivalent:key]; i.target=target; return i; }
static NSMenuItem *command(NSMenu *m,NSString *title,NSString *name,NSString *key) { NSMenuItem *i=item(m,title,@selector(performCommand:),key,delegate); i.representedObject=name; return i; }
void kof_run(const char *html,const char *controls) { @autoreleasepool {
 shellHTML=copied(html); controlScript=copied(controls); [NSApplication sharedApplication]; applyTheme(); [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular]; documentDataStore=[WKWebsiteDataStore nonPersistentDataStore]; delegate=[KOFDelegate new]; NSApp.delegate=delegate; [NSWorkspace.sharedWorkspace.notificationCenter addObserver:delegate selector:@selector(didWake:) name:NSWorkspaceDidWakeNotification object:nil];
 NSMenu *bar=[NSMenu new]; NSMenu *app=submenu(bar,@"KING OF FOUNTAINS"); item(app,@"About KING OF FOUNTAINS",@selector(orderFrontStandardAboutPanel:),@"",NSApp); [app addItem:NSMenuItem.separatorItem]; item(app,@"Hide KING OF FOUNTAINS",@selector(hide:),@"h",NSApp); NSMenuItem *others=item(app,@"Hide Others",@selector(hideOtherApplications:),@"h",NSApp); others.keyEquivalentModifierMask=NSEventModifierFlagCommand|NSEventModifierFlagOption; item(app,@"Show All",@selector(unhideAllApplications:),@"",NSApp); [app addItem:NSMenuItem.separatorItem]; item(app,@"Quit KING OF FOUNTAINS",@selector(terminate:),@"q",NSApp);
 NSMenu *file=submenu(bar,@"File"); item(file,@"Open…",@selector(openDocument:),@"o",delegate); item(file,@"Reload",@selector(reloadDocument:),@"r",delegate); item(file,@"Open in Editor",@selector(openEditor:),@"e",delegate); item(file,@"Choose Editor…",@selector(chooseEditor:),@"",delegate); [file addItem:NSMenuItem.separatorItem]; NSMenuItem *export=item(file,@"Export PDF…",@selector(exportPDF:),@"e",delegate); export.keyEquivalentModifierMask=NSEventModifierFlagCommand|NSEventModifierFlagShift; [file addItem:NSMenuItem.separatorItem]; item(file,@"Close Window",@selector(performClose:),@"w",nil);
 NSMenu *edit=submenu(bar,@"Edit"); item(edit,@"Cut",@selector(cut:),@"x",nil); item(edit,@"Copy",@selector(copy:),@"c",nil); item(edit,@"Paste",@selector(paste:),@"v",nil); item(edit,@"Select All",@selector(selectAllInContext:),@"a",delegate); [edit addItem:NSMenuItem.separatorItem]; command(edit,@"Find…",@"find",@"f"); command(edit,@"Find Next",@"find-next",@"g"); NSMenuItem *prev=command(edit,@"Find Previous",@"find-previous",@"g"); prev.keyEquivalentModifierMask=NSEventModifierFlagCommand|NSEventModifierFlagShift;
 NSMenu *view=submenu(bar,@"View"); command(view,@"Scene Outline",@"outline",@"o").keyEquivalentModifierMask=NSEventModifierFlagCommand|NSEventModifierFlagShift; command(view,@"Follow Neovim",@"follow-neovim",@""); [view addItem:NSMenuItem.separatorItem]; command(view,@"Zoom In",@"zoom-in",@"+"); NSMenuItem *alt=command(view,@"Zoom In",@"zoom-in",@"="); alt.hidden=YES; alt.allowsKeyEquivalentWhenHidden=YES; command(view,@"Zoom Out",@"zoom-out",@"-"); command(view,@"Actual Size",@"zoom-reset",@"0"); command(view,@"Fit to Width",@"zoom-fit",@"9"); [view addItem:NSMenuItem.separatorItem]; command(view,@"Show Issues",@"issues",@"i"); command(view,@"Show Source",@"source",@"u"); command(view,@"Next Issue",@"next-issue",@"]").keyEquivalentModifierMask=NSEventModifierFlagCommand|NSEventModifierFlagOption; command(view,@"Previous Issue",@"previous-issue",@"[").keyEquivalentModifierMask=NSEventModifierFlagCommand|NSEventModifierFlagOption;
 NSMenu *theme=submenu(view,@"Appearance"); for(NSString *s in @[@"System",@"Light",@"Dark"]) item(theme,s,@selector(chooseTheme:),@"",delegate).representedObject=s.lowercaseString;
 NSMenu *window=submenu(bar,@"Window"); item(window,@"Minimize",@selector(performMiniaturize:),@"m",nil); item(window,@"Zoom",@selector(performZoom:),@"",nil); NSApp.windowsMenu=window; NSApp.mainMenu=bar; [NSApp run];
 for(KOFDocument *d in delegate.documents.allValues.copy) [d.window close]; [NSWorkspace.sharedWorkspace.notificationCenter removeObserver:delegate]; NSApp.delegate=nil; delegate=nil; documentDataStore=nil; controlScript=nil; shellHTML=nil;
} }
void kof_show(uint64_t identifier,const char *path) { @autoreleasepool { NSString *name=copied(path); dispatch_async(dispatch_get_main_queue(),^{ delegate.receivedOpen=YES; KOFDocument *d=delegate.documents[@(identifier)]; if(!d) { d=[KOFDocument new]; d.identifier=identifier; d.path=name; d.window.title=name.lastPathComponent; d.window.representedURL=[NSURL fileURLWithPath:name]; delegate.documents[@(identifier)]=d; [d.web loadHTMLString:shellHTML baseURL:[NSURL URLWithString:@"kof-document://viewer/"]]; emit(@"opened",identifier,name,0); } [d.window makeKeyAndOrderFront:nil]; [NSApp activateIgnoringOtherApps:YES]; }); } }
void kof_focus(uint64_t identifier) { dispatch_async(dispatch_get_main_queue(),^{ [delegate.documents[@(identifier)].window makeKeyAndOrderFront:nil]; [NSApp activateIgnoringOtherApps:YES]; }); }
void kof_begin(uint64_t identifier,uint64_t revision) { dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(!d || d.closed || revision<d.revision) return; d.revision=revision; d.pendingPayload=nil; if(d.ready) [d.web callAsyncJavaScript:@"KOF.begin(revision)" arguments:@{@"revision":@(revision)} inFrame:nil inContentWorld:world() completionHandler:nil]; }); }
void kof_unchanged(uint64_t identifier,uint64_t revision) { dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(!d || d.closed || !d.ready || d.revision!=revision || !d.committedRevision) return; d.committedRevision=revision; [d.web callAsyncJavaScript:@"KOF.unchanged(revision)" arguments:@{@"revision":@(revision)} inFrame:nil inContentWorld:world() completionHandler:nil]; }); }
void kof_update(uint64_t identifier,uint64_t revision,const char *payload) { @autoreleasepool { NSString *p=copied(payload); dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(!d || d.closed || d.revision!=revision) return; d.pendingPayload=p; [d flush]; }); } }
void kof_status(uint64_t identifier,uint64_t revision,const char *message) { @autoreleasepool { NSString *text=copied(message); dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(d && !d.closed && d.revision==revision) [d setStatus:text]; }); } }
void kof_evaluate(uint64_t identifier,uint64_t token,const char *script) { @autoreleasepool { NSString *code=copied(script); dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(!d || d.closed) return; [d.web evaluateJavaScript:code inFrame:nil inContentWorld:world() completionHandler:^(id value,NSError *error){ if(!d.closed) emit(@"evaluated",identifier,error ? json(@{@"error":error.localizedDescription}) : json(value),token); }]; }); } }
void kof_action(uint64_t identifier,const char *action) { @autoreleasepool { NSString *name=copied(action); dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(!d || d.closed) return; if([name isEqual:@"close"]) [d.window performClose:nil]; else if([name isEqual:@"reload"]) emit(@"reload",identifier,@"",0); else if([name hasPrefix:@"theme-"]) { NSString *s=[name substringFromIndex:6]; NSMenuItem *i=[NSMenuItem new]; i.representedObject=s; [delegate chooseTheme:i]; } else [d command:name value:nil]; }); } }
void kof_resize(uint64_t identifier,int width,int height) { dispatch_async(dispatch_get_main_queue(),^{ [delegate.documents[@(identifier)].window setContentSize:NSMakeSize(width,height)]; }); }
void kof_snapshot(uint64_t identifier,uint64_t token,const char *path) { @autoreleasepool { NSString *destination=copied(path); dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(!d || d.closed) return; WKSnapshotConfiguration *config=[WKSnapshotConfiguration new]; [d.web takeSnapshotWithConfiguration:config completionHandler:^(NSImage *image,NSError *error){ if(d.closed) return; NSData *data=image ? [[[NSBitmapImageRep alloc] initWithData:image.TIFFRepresentation] representationUsingType:NSBitmapImageFileTypePNG properties:@{}] : nil; BOOL success=data && [data writeToFile:destination atomically:YES]; emit(@"snapshot",identifier,success ? destination : error.localizedDescription ?: @"Snapshot failed",token); }]; }); } }
void kof_stop(void) { dispatch_async(dispatch_get_main_queue(),^{ [NSApp stop:nil]; [NSApp postEvent:[NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0] atStart:NO]; }); }

void kof_follow(uint64_t identifier,int line) { dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(!d || d.closed || line<1) return; d.followLine=line; [d command:@"follow-line" value:@(line)]; }); }
void kof_export_pdf(uint64_t identifier,uint64_t token,const char *path) { @autoreleasepool { NSString *destination=copied(path); dispatch_async(dispatch_get_main_queue(),^{ KOFDocument *d=delegate.documents[@(identifier)]; if(!d) { emit(@"pdf",identifier,@"No open screenplay is available to export.",token); return; } [d exportPDF:destination token:token]; }); } }
void kof_inspect_pdf(uint64_t token,const char *path) { @autoreleasepool { NSString *source=copied(path); dispatch_async(dispatch_get_main_queue(),^{ PDFDocument *document=[[PDFDocument alloc] initWithURL:[NSURL fileURLWithPath:source]]; if(!document) { emit(@"pdf-inspected",0,json(@{@"error":@"Could not read PDF"}),token); return; } NSMutableArray *sizes=[NSMutableArray array],*texts=[NSMutableArray array],*normalizedTexts=[NSMutableArray array]; for(NSUInteger index=0;index<document.pageCount;index++) { PDFPage *page=[document pageAtIndex:index]; NSRect box=[page boundsForBox:kPDFDisplayBoxMediaBox]; [sizes addObject:@[@(box.size.width),@(box.size.height)]]; [texts addObject:page.string ?: @""]; [normalizedTexts addObject:[page.string precomposedStringWithCompatibilityMapping] ?: @""]; } emit(@"pdf-inspected",0,json(@{@"pages":@(document.pageCount),@"sizes":sizes,@"texts":texts,@"normalizedTexts":normalizedTexts}),token); }); } }
