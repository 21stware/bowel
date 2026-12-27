// The Apple TV host of MyGo: what of the iOS host is another on tvOS, which
// has one window filling the screen, no fingers on it and no web views. The
// files here take the places of those of the same names in MyGoHost, whose
// others the two share (cmd/mygo/tvos.go).

import UIKit
import UserNotifications

@main
final class AppDelegate: UIResponder, UIApplicationDelegate {
    func application(_ application: UIApplication, didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil) -> Bool {
        registerPlugins()
        Go.start()
        return true
    }

    func application(_ application: UIApplication, configurationForConnecting session: UISceneSession, options: UIScene.ConnectionOptions) -> UISceneConfiguration {
        let c = UISceneConfiguration(name: nil, sessionRole: session.role)
        c.delegateClass = SceneDelegate.self
        return c
    }

    func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken token: Data) {
        PluginHost.applicationEvent(.pushToken(token))
    }

    func application(_ application: UIApplication, didFailToRegisterForRemoteNotificationsWithError error: Error) {
        PluginHost.applicationEvent(.pushError(error))
    }

    func applicationDidReceiveMemoryWarning(_ application: UIApplication) { Go.send(Event.memoryWarning()) }
    func applicationWillTerminate(_ application: UIApplication) { Go.ask(Event.terminating()) }
}

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?

    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options: UIScene.ConnectionOptions) {
        guard let scene = scene as? UIWindowScene else { return }
        let w = UIWindow(windowScene: scene)
        w.rootViewController = Host.shared.root
        w.makeKeyAndVisible()
        window = w
        Host.shared.window = w
        let urls = options.urlContexts.map { $0.url.absoluteString } + options.userActivities.compactMap { $0.webpageURL?.absoluteString }
        if !urls.isEmpty { Go.send(Event.openURLs(urls: urls)) }
    }

    func scene(_ scene: UIScene, openURLContexts contexts: Set<UIOpenURLContext>) {
        Go.send(Event.openURLs(urls: contexts.map { $0.url.absoluteString }))
    }

    func scene(_ scene: UIScene, continue activity: NSUserActivity) {
        if let url = activity.webpageURL { Go.send(Event.openURLs(urls: [url.absoluteString])) }
    }

    func sceneDidDisconnect(_ scene: UIScene) {
        window?.rootViewController = nil
        window = nil
        if Host.shared.window?.windowScene === scene { Host.shared.window = nil }
    }

    func sceneDidBecomeActive(_ scene: UIScene) { Go.send(Event.active(active: true)) }
    func sceneWillResignActive(_ scene: UIScene) { Go.send(Event.active(active: false)) }

    // Waits for Go, which must stop drawing first: tvOS ends apps that use
    // the GPU in the background, as iOS does.
    func sceneDidEnterBackground(_ scene: UIScene) { Go.ask(Event.background(background: true)) }
    func sceneWillEnterForeground(_ scene: UIScene) { Go.ask(Event.background(background: false)) }
}

/// The view controller of the app's window, whose view holds the app's
/// windows, the one in front last.
final class RootViewController: UIViewController {
    override func loadView() {
        view = UIView()
        view.backgroundColor = .black
        let nc = NotificationCenter.default
        nc.addObserver(self, selector: #selector(settingsChanged), name: UIAccessibility.reduceMotionStatusDidChangeNotification, object: nil)
        nc.addObserver(self, selector: #selector(settingsChanged), name: UIContentSizeCategory.didChangeNotification, object: nil)
        nc.addObserver(self, selector: #selector(localeChanged), name: NSLocale.currentLocaleDidChangeNotification, object: nil)
        nc.addObserver(self, selector: #selector(timeZoneChanged), name: .NSSystemTimeZoneDidChange, object: nil)
        registerForTraitChanges([UITraitUserInterfaceStyle.self]) { (_: RootViewController, _) in
            Go.send(Event.themeChanged())
        }
    }

    @objc func settingsChanged() { Go.send(Event.themeChanged()) }
    @objc func localeChanged() { Go.send(Event.localeChanged()) }
    @objc func timeZoneChanged() {
        NSTimeZone.resetSystemTimeZone()
        Go.send(Event.timeZoneChanged(id: TimeZone.current.identifier))
    }

    // The window in front has the system's focus, and with it the remote.
    override var preferredFocusEnvironments: [UIFocusEnvironment] {
        Navigation.shared.shown.last.map { [$0] } ?? super.preferredFocusEnvironments
    }
}

/// A window of the app: a view filling the screen, which shows native UI.
class HostWindow: UIView {
    /// How many of UIKit's points a DIP is. A television's window is 960 by 540
    /// DIPs, as Android TV's is, for one layout to fit both and to be read
    /// from as far: UIKit has 1920 by 1080 points there, and has everyone draw
    /// everything twice as large.
    static let points: CGFloat = 2

    let id: Int
    private var lastSize: [Double] = []

    init(id: Int) {
        self.id = id
        super.init(frame: Host.shared.root.view.bounds)
        autoresizingMask = [.flexibleWidth, .flexibleHeight]
    }

    required init?(coder: NSCoder) { fatalError() }

    /// The pixels of a DIP.
    var scale: Double {
        Double(max(window?.screen.scale ?? traitCollection.displayScale, 1) * HostWindow.points)
    }

    /// Tells Go the window's size, when it changed. What the system would have
    /// kept clear at the edges is not the safe area of a phone, which nothing
    /// may be drawn under: Android TV tells nothing of it either, and a
    /// layout for televisions has margins of its own.
    func reportSize() {
        let size = [Double(bounds.width / HostWindow.points), Double(bounds.height / HostWindow.points), scale]
        if size == lastSize || bounds.width == 0 { return }
        lastSize = size
        Go.send(Event.resized(id: id, width: size[0], height: size[1], scale: size[2], safeTop: 0,
                              safeLeft: 0, safeBottom: 0, safeRight: 0, keyboard: 0))
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        reportSize()
    }

    func close() { removeFromSuperview() }
    func setBackground(_ color: UIColor) { backgroundColor = color }
}
