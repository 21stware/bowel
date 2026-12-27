// The calls Go makes of the Apple TV host (HostCalls), on the main thread.
// What a television has none of (web pages, files, a clipboard, a battery,
// haptics, bars of the system's) answers that there is none.

import UIKit
import Network

final class Host: NSObject, HostCalls {
    static let shared = Host()

    let root = RootViewController()
    var window: UIWindow?
    var windows: [Int: HostWindow] = [:]

    /// The view controller to present over: the root, or what it presents.
    var presenter: UIViewController {
        var vc: UIViewController = root
        while let p = vc.presentedViewController { vc = p }
        return vc
    }

    /// Presents over what shows, once what shows stops going away: UIKit only
    /// logs a presentation it refuses, whose answer would never come.
    func present(_ vc: UIViewController, tries: Int = 20) {
        let top = presenter
        if (top.isBeingDismissed || top.isBeingPresented) && tries > 0 {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.05) { self.present(vc, tries: tries - 1) }
            return
        }
        top.present(vc, animated: true)
    }

    func timeZone() -> TimeZoneReply {
        var r = TimeZoneReply()
        r.id = TimeZone.current.identifier
        return r
    }

    func appInfo() -> AppInfoReply {
        var r = AppInfoReply()
        r.background = UIApplication.shared.applicationState == .background
        let b = Bundle.main
        r.name = (b.object(forInfoDictionaryKey: "CFBundleDisplayName") ?? b.object(forInfoDictionaryKey: "CFBundleName")) as? String ?? ""
        r.version = b.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? ""
        r.identifier = b.bundleIdentifier ?? ""
        // tvOS lets an app write in its caches and nowhere else, and takes them
        // away when space is short and the app is not running: what must last
        // goes in UserDefaults, half a megabyte of it, or in iCloud.
        let caches = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first?.path ?? ""
        r.filesDir = caches + "/Files"
        r.cacheDir = caches
        r.tempDir = NSTemporaryDirectory()
        r.documentsDir = caches + "/Documents"
        r.resourcesDir = b.resourcePath ?? ""
        r.languages = Locale.preferredLanguages
        r.regionLocale = Locale.current.identifier
        r.firstWeekday = Calendar.current.firstWeekday - 1
        let j = DateFormatter.dateFormat(fromTemplate: "j", options: 0, locale: .current) ?? ""
        r.hourCycle = j.contains("a") ? 12 : 24
        r.system = UIDevice.current.systemName
        r.systemVersion = UIDevice.current.systemVersion
        r.model = UIDevice.current.model
        r.restoring = true
        return r
    }

    func theme() -> ThemeReply {
        var r = ThemeReply()
        let traits = window?.traitCollection ?? root.traitCollection
        r.dark = traits.userInterfaceStyle == .dark
        r.accent = (window?.tintColor ?? .systemBlue).resolvedColor(with: traits).rgba
        r.reduceMotion = UIAccessibility.isReduceMotionEnabled
        r.reduceTransparency = UIAccessibility.isReduceTransparencyEnabled
        r.increaseContrast = UIAccessibility.isDarkerSystemColorsEnabled
        r.textScale = 1
        return r
    }

    func setAppearance(_ c: SetAppearanceCall) {
        window?.overrideUserInterfaceStyle = c.source == "dark" ? .dark : c.source == "light" ? .light : .unspecified
    }

    func screen() -> ScreenReply {
        var r = ScreenReply()
        let s = window?.windowScene?.screen ?? UIScreen.main
        r.width = Double(s.bounds.width / HostWindow.points)
        r.height = Double(s.bounds.height / HostWindow.points)
        r.scale = Double(s.scale * HostWindow.points)
        return r
    }

    func log(_ c: LogCall) { NSLog("%@", c.line) }
    func firstFrame(_ c: FirstFrameCall) {}

    // Windows.

    func createWindow(_ c: CreateWindowCall) -> CreateWindowReply {
        var r = CreateWindowReply()
        guard c.surface else {
            r.error = c.viewType.isEmpty ? "mygo: an Apple TV has no web views" : "mygo: no native views on an Apple TV"
            return r
        }
        let s = SurfaceWindow(id: c.id)
        r.layer = Int(bitPattern: Unmanaged.passUnretained(s.drawHost).toOpaque())
        if c.hasBackground { s.setBackground(UIColor(rgba: c.background)) }
        windows[c.id] = s
        return r
    }

    func showWindow(_ c: ShowWindowCall) { windows[c.id].map { Navigation.shared.show($0) } }
    func hideWindow(_ c: HideWindowCall) { windows[c.id].map { Navigation.shared.hide($0) } }
    func closeWindow(_ c: CloseWindowCall) {
        guard let w = windows.removeValue(forKey: c.id) else { return }
        Navigation.shared.hide(w)
        w.close()
    }
    func setBackground(_ c: SetBackgroundCall) { windows[c.id]?.setBackground(UIColor(rgba: c.color)) }
    func focus(_ c: FocusCall) {}
    func setTitle(_ c: SetTitleCall) {}
    func placeViews(_ c: PlaceViewsCall) {}

    func pushWindow(_ c: PushWindowCall) { windows[c.child].map { Navigation.shared.show($0) } }
    func popWindow(_ c: PopWindowCall) {
        guard let w = windows[c.id] else { return }
        Navigation.shared.hide(w)
        Go.send(Event.popped(id: c.id))
    }
    func presentSheet(_ c: PresentSheetCall) { windows[c.child].map { Navigation.shared.show($0) } }
    func dismissSheet(_ c: DismissSheetCall) {
        guard let w = windows[c.id] else { return }
        Navigation.shared.hide(w)
        Go.send(Event.sheetDismissed(id: c.id))
    }
    func setSheetDetent(_ c: SetSheetDetentCall) {}

    // Go makes no bar of tabs on an Apple TV, and its routers show their pages
    // themselves (internal/mobile/tv.go).
    func createTabs(_ c: CreateTabsCall) {}
    func addTab(_ c: AddTabCall) {}
    func showTabs(_ c: ShowTabsCall) {}
    func selectTab(_ c: SelectTabCall) {}
    func setTabBadge(_ c: SetTabBadgeCall) {}
    func setTabTitle(_ c: SetTabTitleCall) {}
    func closeTabs(_ c: CloseTabsCall) {}
    func setStack(_ c: SetStackCall) -> SetStackReply { SetStackReply() }
    func stackShown(_ c: StackShownCall) {}
    func setTitleScroll(_ c: SetTitleScrollCall) {}
    func setBarItems(_ c: SetBarItemsCall) {}

    // Pages: none, as createWindow says.

    func loadURL(_ c: LoadURLCall) {}
    func loadHTML(_ c: LoadHTMLCall) {}
    func reload(_ c: ReloadCall) {}
    func stopLoading(_ c: StopLoadingCall) {}
    func goBack(_ c: GoBackCall) {}
    func goForward(_ c: GoForwardCall) {}
    func eval(_ c: EvalCall) {}
    func callAsync(_ c: CallAsyncCall) { Go.send(Event.asyncResult(req: c.req, result: "", error: "mygo: an Apple TV has no web views")) }
    func setZoom(_ c: SetZoomCall) {}
    func setUserAgent(_ c: SetUserAgentCall) {}
    func setUserScripts(_ c: SetUserScriptsCall) {}
    func capturePage(_ c: CapturePageCall) { Go.send(Event.captured(req: c.req, png: [], error: "mygo: an Apple TV has no web views")) }
    func userAgent(_ c: UserAgentCall) -> UserAgentReply { UserAgentReply() }
    func schemeRespond(_ c: SchemeRespondCall) {}
    func schemeData(_ c: SchemeDataCall) {}
    func schemeFinish(_ c: SchemeFinishCall) {}
    func schemeFail(_ c: SchemeFailCall) {}

    // Dialogs, which the remote walks as the system's own.

    func messageBox(_ c: MessageBoxCall) {
        let title = c.title.isEmpty ? c.message : c.title
        var message = c.title.isEmpty ? c.detail : c.message
        if !c.title.isEmpty, !c.detail.isEmpty { message += "\n\n" + c.detail }
        let a = UIAlertController(title: title, message: message.isEmpty ? nil : message, preferredStyle: .alert)
        for (i, label) in c.buttons.enumerated() {
            let style: UIAlertAction.Style = i == c.cancelID && c.buttons.count > 1 ? .cancel : .default
            let action = UIAlertAction(title: label, style: style) { _ in
                Go.send(Event.messageBoxResult(req: c.req, response: i))
            }
            a.addAction(action)
            if i == c.defaultID { a.preferredAction = action }
        }
        present(a)
    }

    func popupMenu(_ c: PopupMenuCall) {
        let sheet = UIAlertController(title: nil, message: nil, preferredStyle: .actionSheet)
        c.items.withUnsafeBytes { buf in
            var r = WireReader(buf)
            while r.at < buf.count {
                let id = r.int(), label = r.string(), enabled = r.bool(), checked = r.bool()
                if id == 0 { continue }
                let a = UIAlertAction(title: checked ? "✓ " + label : label, style: .default) { _ in
                    Go.send(Event.menuPicked(req: c.req, item: id))
                }
                a.isEnabled = enabled
                sheet.addAction(a)
            }
        }
        sheet.addAction(UIAlertAction(title: NSLocalizedString("Cancel", comment: ""), style: .cancel) { _ in
            Go.send(Event.menuPicked(req: c.req, item: 0))
        })
        present(sheet)
    }

    private static let noFiles = "mygo: an Apple TV has no files to pick or share"

    func openFiles(_ c: OpenFilesCall) { Go.send(Event.filesResult(req: c.req, paths: [], error: Host.noFiles)) }
    func saveFile(_ c: SaveFileCall) { Go.send(Event.filesResult(req: c.req, paths: [], error: Host.noFiles)) }
    func share(_ c: ShareCall) { Go.send(Event.shareResult(req: c.req, error: Host.noFiles)) }
    func shareFile(_ c: ShareFileCall) {}

    // The system.

    func clipboardText() -> ClipboardTextReply { ClipboardTextReply() }
    func setClipboardText(_ c: SetClipboardTextCall) {}
    func clipboardImage() -> ClipboardImageReply { ClipboardImageReply() }
    func setClipboardImage(_ c: SetClipboardImageCall) {}

    /// No app of an Apple TV opens a web page: what none takes is not opened.
    func openURL(_ c: OpenURLCall) -> OpenURLReply {
        var r = OpenURLReply()
        guard let u = URL(string: c.url), UIApplication.shared.canOpenURL(u) else { return r }
        UIApplication.shared.open(u)
        r.ok = true
        return r
    }

    // tvOS shows no notification but the number on the app's icon.
    func notify(_ c: NotifyCall) { Go.send(Event.notifyDone(req: c.req, error: "mygo: an Apple TV shows no notifications")) }
    func removeNotification(_ c: RemoveNotificationCall) {}
    func removeAllNotifications() {}

    func keepAwake(_ c: KeepAwakeCall) { UIApplication.shared.isIdleTimerDisabled = c.on }

    /// The background task of Power.KeepRunning, while the app holds one.
    private var backgroundTask: UIBackgroundTaskIdentifier = .invalid

    func keepRunning(_ c: KeepRunningCall) {
        if !c.on {
            endBackgroundTask()
            return
        }
        guard backgroundTask == .invalid else { return }
        backgroundTask = UIApplication.shared.beginBackgroundTask(withName: c.reason.isEmpty ? nil : c.reason) { [weak self] in
            self?.endBackgroundTask()
        }
    }

    private func endBackgroundTask() {
        guard backgroundTask != .invalid else { return }
        UIApplication.shared.endBackgroundTask(backgroundTask)
        backgroundTask = .invalid
    }

    // The network, as the iOS host watches it.

    private var pathMonitor: NWPathMonitor?
    private var path: NWPath?
    private var watchingNetwork = false

    private func monitor() {
        guard pathMonitor == nil else { return }
        let m = NWPathMonitor()
        pathMonitor = m
        let ready = DispatchSemaphore(value: 0)
        var first = true
        m.pathUpdateHandler = { [weak self] p in
            DispatchQueue.main.async { self?.path = p }
            if first {
                first = false
                self?.path = p
                ready.signal()
            } else if self?.watchingNetwork == true {
                Go.send(Event.networkChanged(online: p.status == .satisfied, metered: p.isExpensive || p.isConstrained))
            }
        }
        m.start(queue: DispatchQueue(label: "mygo.network"))
        // Its first answer comes within milliseconds.
        _ = ready.wait(timeout: .now() + 0.5)
    }

    func networkStatus() -> NetworkStatusReply {
        monitor()
        var r = NetworkStatusReply()
        if let p = path {
            r.online = p.status == .satisfied
            r.metered = p.isExpensive || p.isConstrained
        }
        return r
    }

    func watchNetwork() {
        watchingNetwork = true
        monitor()
    }

    func battery() -> BatteryReply {
        var r = BatteryReply()
        r.level = -1 // none
        r.charging = true
        return r
    }

    func setSystemBars(_ c: SetSystemBarsCall) {}
    func setOrientations(_ c: SetOrientationsCall) {}
    func haptic(_ c: HapticCall) {}

    func pluginCall(_ c: PluginCallCall) { PluginHost.call(c) }

    // Sound, called on the audio's thread.
    func audioOpen(_ c: AudioOpenCall) -> AudioOpenReply { Sound.shared.open(c) }
    func audioWrite(_ c: AudioWriteCall) -> AudioWriteReply { Sound.shared.write(c) }
    func audioClose() -> AudioCloseReply {
        Sound.shared.close()
        return AudioCloseReply()
    }

    // Native UI.

    func surface(_ id: Int) -> SurfaceWindow? { windows[id] as? SurfaceWindow }

    func requestFrame(_ c: RequestFrameCall) { surface(c.id)?.requestFrame() }
    func setFrameRate(_ c: SetFrameRateCall) { surface(c.id)?.setFrameRate(c.fps) }
    func setTextInput(_ c: SetTextInputCall) { surface(c.id)?.setTextInput(c) }
    func setCursor(_ c: SetCursorCall) {}
    func accessibilityChanged(_ c: AccessibilityChangedCall) { surface(c.id)?.accessibilityChanged(focus: c.focus) }
    func announce(_ c: AnnounceCall) { UIAccessibility.post(notification: .announcement, argument: c.text) }
    func showMenu(_ c: ShowMenuCall) {}
    func hideMenu(_ c: HideMenuCall) {}
    func setBackAvailable(_ c: SetBackAvailableCall) { surface(c.id)?.backAvailable = c.on }
    func showMagnifier(_ c: ShowMagnifierCall) {}
    func hideMagnifier(_ c: HideMagnifierCall) {}
    // Go lays out and draws text with Core Text.
    func textMetrics(_ c: TextMetricsCall) -> TextMetricsReply { TextMetricsReply() }
    func measureText(_ c: MeasureTextCall) -> MeasureTextReply { MeasureTextReply() }
    func textAdvances(_ c: TextAdvancesCall) -> TextAdvancesReply { TextAdvancesReply() }
    func measureTextRun(_ c: MeasureTextRunCall) -> MeasureTextRunReply { MeasureTextRunReply() }
    func drawText(_ c: DrawTextCall) -> DrawTextReply { DrawTextReply() }
    func registerFont(_ c: RegisterFontCall) -> RegisterFontReply { RegisterFontReply() }
}
