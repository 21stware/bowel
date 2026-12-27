// The navigation of phones: each window in a view controller of its own,
// in a navigation controller (a stack, whose bar shows once a window is
// pushed), the navigation controllers of a bar of tabs in a tab bar
// controller, all children of the root view controller, the one shown
// last in front. A window's router may show its pages as screens of the
// stack (SetStack), one view controller each past the window's: the window
// moves into the one shown, and the others hold a snapshot of their page
// as it last showed, as Hotwire Native does with its web view.

import UIKit

/// A screen of a stack, which holds the window while it shows, and else
/// may hold a snapshot of what it showed.
class ScreenController: UIViewController, UIScrollViewDelegate {
    let window: HostWindow
    /// snapshot shows the page as it last showed, over the window, or in
    /// place of it.
    var snapshot: UIView?
    /// noBar shows the page of a router without the navigation bar.
    var noBar = false
    /// titles is the scroll view UIKit takes for the page's content, over
    /// the window, in which iOS 26 shows a large title.
    var titles: UIScrollView?
    private var expandedTopInset: CGFloat = 0
    private var titleScrollY: CGFloat = 0

    init(_ w: HostWindow) {
        window = w
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError() }

    override func loadView() {
        let v = UIView(frame: window.frame)
        v.backgroundColor = window.backgroundColor
        view = v
        if window is SurfaceWindow {
            // Native UI's scrolls are its own: this one, empty, clear and
            // over the window, which nothing scrolls, stands for them as the
            // page's content (contentScrollView). iOS 26 shows a large title
            // in it, at its top, and moves it with the page under the one a
            // finger takes back, beneath it; without one, it shows the title
            // at once, over that page.
            let t = UIScrollView(frame: v.bounds)
            t.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            t.isUserInteractionEnabled = false
            // The status bar's tap goes to the one scroll view that takes it,
            // the root's, which tells Go.
            t.scrollsToTop = false
            t.backgroundColor = .clear
            t.showsVerticalScrollIndicator = false
            t.showsHorizontalScrollIndicator = false
            t.alwaysBounceVertical = true
            if #available(iOS 26, *) {
                // What goes under the bar fades there, with no line at its foot.
                t.topEdgeEffect.style = .soft
            }
            t.contentSize = CGSize(width: v.bounds.width, height: max(v.bounds.height * 3, 4000))
            t.delegate = self
            v.addSubview(t)
            setContentScrollView(t, for: .top)
            titles = t
        }
    }

    /// add puts a view of the page in it, under the large title.
    func add(_ sub: UIView) {
        if let t = titles { view.insertSubview(sub, belowSubview: t) } else { view.addSubview(sub) }
    }

    /// topInset is how far down the bars and a large title cover the page.
    var topInset: CGFloat? {
        guard let t = titles else { return nil }
        if titleScrollY <= 0.5 {
            let cur = t.adjustedContentInset.top
            if cur > 0 { expandedTopInset = cur }
        }
        return expandedTopInset > 0 ? expandedTopInset : t.adjustedContentInset.top
    }

    func setTitleScroll(_ y: Double) {
        guard let t = titles else { return }
        let needH = max(view.bounds.height * 3, CGFloat(y) + view.bounds.height + 500)
        if t.contentSize.height < needH || t.contentSize.width != view.bounds.width {
            t.contentSize = CGSize(width: view.bounds.width, height: max(t.contentSize.height, needH))
        }
        let base = expandedTopInset > 0 ? expandedTopInset : t.adjustedContentInset.top
        if expandedTopInset == 0 && base > 0 { expandedTopInset = base }
        titleScrollY = CGFloat(y)
        let target = -base + CGFloat(y)
        if abs(t.contentOffset.y - target) >= 0.25 {
            t.contentOffset = CGPoint(x: 0, y: target)
        }
    }

    func scrollViewDidChangeAdjustedContentInset(_ s: UIScrollView) {
        if window.superview === view { window.reportSize() }
    }

    /// hidesBar tells that it shows without the navigation bar.
    var hidesBar: Bool { noBar }

    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        guard let nav = navigationController else { return }
        // A swipe back given up: UIKit puts the bar back as it was, and set
        // here as well, it came back again after the next swipe.
        if nav.transitionCoordinator?.isCancelled == true { return }
        nav.setNavigationBarHidden(hidesBar, animated: animated)
        nav.transitionCoordinator?.animate(alongsideTransition: nil) { [weak nav] _ in
            guard let nav, let top = nav.topViewController as? ScreenController, nav.isNavigationBarHidden != top.hidesBar else { return }
            nav.setNavigationBarHidden(top.hidesBar, animated: false)
        }
    }

    override func viewWillTransition(to size: CGSize, with coordinator: any UIViewControllerTransitionCoordinator) {
        super.viewWillTransition(to: size, with: coordinator)
        expandedTopInset = 0
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        if let t = titles {
            let wantH = max(view.bounds.height * 3, titleScrollY + view.bounds.height + 500)
            if t.contentSize.width != view.bounds.width || t.contentSize.height < wantH {
                t.contentSize = CGSize(width: view.bounds.width, height: max(t.contentSize.height, wantH))
            }
        }
        if window.superview === view { window.reportSize() }
    }
}

/// The view controller of a window, whose view holds the window.
final class WindowController: ScreenController {
    /// barAtRoot shows the navigation bar at the bottom of a stack, as a
    /// tab's, with the window's title.
    var barAtRoot = false
    /// routed is set while the window's router shows its pages as screens
    /// of the stack, this the first: the bar shows its title.
    var routed = false

    override func loadView() {
        super.loadView()
        window.frame = view.bounds
        window.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.insertSubview(window, at: 0)
    }

    /// The window shows without the navigation bar at the bottom of a stack,
    /// or as its router's page asks.
    override var hidesBar: Bool {
        if routed { return noBar }
        return navigationController?.viewControllers.first === self && !barAtRoot
    }
}

/// A page of a window's router past its first, a screen of its stack.
final class RouteController: ScreenController {
    let key: String

    init(_ w: HostWindow, key: String, title: String, hideTabs: Bool = false, noBar: Bool = false) {
        self.key = key
        super.init(w)
        self.title = title
        self.noBar = noBar
        // As pushed windows: the bar's small title.
        navigationItem.largeTitleDisplayMode = .never
        // The bar of tabs hides while this screen shows, as UIKit's
        // hidesBottomBarWhenPushed.
        hidesBottomBarWhenPushed = hideTabs
    }

    required init?(coder: NSCoder) { fatalError() }
}

/// The navigation controller of a stack, which keeps the gates of its swipes
/// back: recognizers don't keep their delegates.
private final class StackController: UINavigationController {
    var gates: [BackGate] = []
}

/// BackGate stands between a swipe back of UIKit's and the delegate it comes
/// with, which it asks first: the swipe begins where the page lets the finger
/// have it too, as on no slider, nor while something is open over the page.
private final class BackGate: NSObject, UIGestureRecognizerDelegate {
    private weak var nav: UINavigationController?
    private weak var own: (NSObjectProtocol & UIGestureRecognizerDelegate)?
    private let edge: Bool

    init(_ g: UIGestureRecognizer, of nav: UINavigationController, edge: Bool) {
        self.nav = nav
        self.edge = edge
        own = g.delegate
        super.init()
        g.delegate = self
    }

    // What else UIKit asks its own delegate, it still does.
    override func responds(to s: Selector!) -> Bool { super.responds(to: s) || own?.responds(to: s) == true }
    override func forwardingTarget(for s: Selector!) -> Any? { own }

    func gestureRecognizerShouldBegin(_ g: UIGestureRecognizer) -> Bool {
        if own?.gestureRecognizerShouldBegin?(g) == false { return false }
        guard let w = (nav?.topViewController as? ScreenController)?.window as? SurfaceWindow else { return true }
        return Go.answer(Event.goesBack(id: w.id, edge: edge)) { GoesBackReply(&$0).ok } ?? true
    }
}

final class Navigation: NSObject, UINavigationControllerDelegate, UITabBarControllerDelegate, UISheetPresentationControllerDelegate {
    static let shared = Navigation()

    /// A window presented modally as a native sheet.
    private final class Sheet {
        let window: HostWindow
        let nav: UINavigationController
        let detents: [Double]
        let ids: [UISheetPresentationController.Detent.Identifier]
        let maxDetent: Double
        var currentIndex = 0
        var dismissed = false

        init(window: HostWindow, nav: UINavigationController, detents: [Double], ids: [UISheetPresentationController.Detent.Identifier]) {
            self.window = window
            self.nav = nav
            self.detents = detents
            self.ids = ids
            self.maxDetent = detents.max() ?? 1
        }
    }

    private var controllers: [Int: WindowController] = [:]
    /// The windows of each stack, as it last showed them, to tell which
    /// went (Popped).
    private var stacks: [ObjectIdentifier: [Int]] = [:]
    var tabs: [Int: UITabBarController] = [:]
    private var tabIDs: [ObjectIdentifier: Int] = [:]
    /// Native sheets currently presented, by root window id and by their navigation controller.
    private var sheets: [Int: Sheet] = [:]
    private var sheetByNav: [ObjectIdentifier: Sheet] = [:]
    /// The screens of each window's router past its first (SetStack).
    private var routes: [Int: [RouteController]] = [:]
    /// moves counts each window's moves from screen to screen, which a
    /// reveal that comes late must not follow.
    private var moves: [Int: Int] = [:]
    /// The stack a window's router asked for while UIKit was moving its
    /// screens, which goes on once they stand: UIKit moves one at a time.
    private var waiting: [Int: Waiting] = [:]
    private struct Waiting {
        let set: () -> Void
        /// Go presented the page of it already (stackShown).
        var shown = false
    }
    private var root: RootViewController { Host.shared.root }

    func controller(_ w: HostWindow) -> WindowController {
        if let c = controllers[w.id] { return c }
        let c = WindowController(w)
        controllers[w.id] = c
        return c
    }

    func forget(_ w: HostWindow) {
        controllers[w.id] = nil
        routes[w.id] = nil
        moves[w.id] = nil
        waiting[w.id] = nil
    }

    private func stack(_ root: UIViewController) -> UINavigationController {
        let nav = StackController(rootViewController: root)
        nav.delegate = self
        nav.navigationBar.prefersLargeTitles = true
        stacks[ObjectIdentifier(nav)] = [(root as? WindowController)?.window.id ?? 0]
        nav.loadViewIfNeeded()
        if let g = nav.interactivePopGestureRecognizer { nav.gates.append(BackGate(g, of: nav, edge: true)) }
        if #available(iOS 26.0, *), let g = nav.interactiveContentPopGestureRecognizer { nav.gates.append(BackGate(g, of: nav, edge: false)) }
        return nav
    }

    /// add puts a child view controller of the root in front.
    private func add(_ vc: UIViewController) {
        if vc.parent !== root {
            vc.willMove(toParent: nil)
            vc.view.removeFromSuperview()
            vc.removeFromParent()
            root.addChild(vc)
            vc.view.frame = root.view.bounds
            vc.view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            root.view.addSubview(vc.view)
            vc.didMove(toParent: root)
        } else {
            root.view.bringSubviewToFront(vc.view)
        }
    }

    private func remove(_ vc: UIViewController) {
        vc.willMove(toParent: nil)
        vc.view.removeFromSuperview()
        vc.removeFromParent()
    }

    /// show brings a window to the front: its tab, its stack, or a stack of
    /// its own.
    func show(_ w: HostWindow) {
        let c = controller(w)
        if let nav = c.navigationController {
            if let tbc = nav.tabBarController {
                tbc.selectedViewController = nav
                add(tbc)
            } else {
                add(nav)
            }
            return
        }
        add(stack(c))
    }

    /// hide takes a window off the screen: its sheet, its stack, or the
    /// windows above it in its stack.
    func hide(_ w: HostWindow) {
        if let s = sheets[w.id] {
            let gone = dropSheetTree(s)
            if let presenting = s.nav.presentingViewController {
                presenting.dismiss(animated: false)
            }
            for g in gone where g !== s {
                Go.send(Event.sheetDismissed(id: g.window.id))
            }
            return
        }
        guard let c = controllers[w.id], let nav = c.navigationController else { return }
        if nav.viewControllers.first === c {
            if nav.tabBarController == nil {
                stacks[ObjectIdentifier(nav)] = nil
                remove(nav)
            }
        } else if let i = nav.viewControllers.firstIndex(of: c) {
            nav.setViewControllers(Array(nav.viewControllers[..<i]), animated: false)
        }
    }

    func push(_ w: HostWindow, over parent: HostWindow, title: String, animated: Bool, hideTabs: Bool) {
        let p = controller(parent)
        let nav = p.navigationController ?? {
            let n = stack(p)
            add(n)
            return n
        }()
        let c = controller(w)
        c.title = title
        c.hidesBottomBarWhenPushed = hideTabs
        // Pushed windows take the bar's small title, as Settings' pages.
        c.navigationItem.largeTitleDisplayMode = .never
        // Above the window it is pushed over, as it was pushed from it: above
        // the screens of its router.
        let over: UIViewController = routes[parent.id]?.last ?? p
        if let i = nav.viewControllers.firstIndex(of: over), i < nav.viewControllers.count - 1 {
            nav.setViewControllers(Array(nav.viewControllers[...i]), animated: false)
        }
        nav.pushViewController(c, animated: animated)
    }

    func pop(_ w: HostWindow, animated: Bool) {
        guard let c = controllers[w.id], let nav = c.navigationController,
              let i = nav.viewControllers.firstIndex(of: c), i > 0 else { return }
        nav.popToViewController(nav.viewControllers[i - 1], animated: animated)
    }

    func navigationController(_ nav: UINavigationController, didShow vc: UIViewController, animated: Bool) {
        // Screens of routers the user took off, with the back button or a
        // swipe: the window goes into the screen shown, and its router back.
        for (id, rs) in routes {
            guard !rs.isEmpty, controllers[id]?.navigationController === nav else { continue }
            let left = Array(rs.prefix { nav.viewControllers.contains($0) })
            if left.count == rs.count { continue }
            routes[id] = left
            waiting[id] = nil // Go hears where it is, and says where to go on
            let w = rs[0].window
            let target: ScreenController = left.last ?? controller(w)
            move(w, into: target, back: true)
            CATransaction.flush()
            Go.send(Event.stackPopped(id: id, depth: left.count + 1))
        }
        let ids = nav.viewControllers.compactMap { ($0 as? WindowController)?.window.id }
        let key = ObjectIdentifier(nav)
        for id in stacks[key] ?? [] where !ids.contains(id) {
            Go.send(Event.popped(id: id))
        }
        stacks[key] = ids
    }

    // The screens of routers.

    /// setStack shows the pages of w's router as screens of its stack: the
    /// window's own first, then a RouteController each. The screens of the
    /// keys it shows stay; a page deeper is pushed, one less deep popped
    /// back to, and others replace theirs at once. No titles take them away.
    /// hideTabs tells, per screen, that the bar of tabs hides while it shows.
    /// noBar tells, per screen, that it shows without the navigation bar.
    func setStack(_ w: HostWindow, titles: [String], keys: [String], hideTabs: [Bool], noBar: [Bool]) {
        let wc = controller(w)
        guard let nav = wc.navigationController, let at = nav.viewControllers.firstIndex(of: wc) else { return }
        if let tc = nav.transitionCoordinator, !titles.isEmpty {
            let first = waiting[w.id] == nil
            waiting[w.id] = Waiting { [weak self, weak w] in
                if let self, let w { self.setStack(w, titles: titles, keys: keys, hideTabs: hideTabs, noBar: noBar) }
            }
            if first {
                tc.animate(alongsideTransition: nil) { [weak self, weak w] _ in
                    // After didShow, which tells Go of screens the user took off.
                    DispatchQueue.main.async {
                        guard let self, let w, let next = self.waiting.removeValue(forKey: w.id) else { return }
                        next.set()
                        if next.shown { self.stackShown(w) }
                    }
                }
            }
            return
        }
        let old = routes[w.id] ?? []
        let base = Array(nav.viewControllers[...at])
        if titles.isEmpty {
            routes[w.id] = nil
            wc.routed = false
            wc.navigationItem.title = wc.title
            waiting[w.id] = nil
            uncover(wc)
            move(w, into: wc)
            w.isHidden = false
            if !old.isEmpty { nav.setViewControllers(base, animated: false) }
            if nav.topViewController === wc {
                nav.setNavigationBarHidden(at == 0 && !wc.barAtRoot, animated: false)
            }
            return
        }
        if !wc.routed || wc.noBar != (noBar.first ?? false) {
            let was = wc.routed
            wc.routed = true
            wc.noBar = noBar.first ?? false
            if nav.topViewController === wc { nav.setNavigationBarHidden(wc.noBar, animated: was) }
        }
        wc.navigationItem.title = titles[0]
        // want are the screens past the window's own: their titles, their
        // keys, and whether the bar of tabs hides while they show. It hides
        // while a screen shows that asked for it, and while a screen below
        // it in the stack did, which keeps the bar hidden until that page
        // goes off the stack.
        var want: [(String, String, Bool, Bool)] = []
        var hide = false
        for i in 1..<titles.count {
            let h = i < hideTabs.count ? hideTabs[i] : false
            hide = hide || h
            want.append((titles[i], i < keys.count ? keys[i] : "", hide, i < noBar.count ? noBar[i] : false))
        }
        // A screen's flag stays as it was pushed: UIKit reads it as the
        // stack moves, as Go does (Route.HideTabs).
        var common = 0
        while common < old.count, common < want.count, old[common].key == want[common].1 {
            let s = old[common]
            s.title = want[common].0
            if s.noBar != want[common].3 {
                s.noBar = want[common].3
                if nav.topViewController === s { nav.setNavigationBarHidden(s.noBar, animated: true) }
            }
            common += 1
        }
        if common == old.count, common == want.count { return } // titles alone
        let top: ScreenController = old.last ?? wc
        let fresh = want[common...].map { RouteController(w, key: $0.1, title: $0.0, hideTabs: $0.2, noBar: $0.3) }
        let now = Array(old[..<common]) + fresh
        routes[w.id] = now
        let target: ScreenController = now.last ?? wc
        let animated = nav.view.window != nil && (common == old.count || common == want.count)
        if animated {
            // The page going out of sight stays in its screen, as it last
            // showed: the surface shows the page coming next.
            cover(top, w)
        }
        if !fresh.isEmpty { uncover(target) }
        move(w, into: target, back: fresh.isEmpty)
        // A move is UIKit's own push or pop: setViewControllers, animated,
        // lost the title of the page coming on an iPhone now and then.
        if animated, fresh.isEmpty {
            nav.popToViewController(target, animated: true)
        } else if animated {
            if fresh.count > 1 { nav.setViewControllers(base + now.dropLast(), animated: false) }
            nav.pushViewController(target, animated: true)
        } else {
            nav.setViewControllers(base + now, animated: false)
        }
        // On screen before Go presents the page coming: Metal's frames show
        // as they come, not with UIKit's next commit.
        CATransaction.flush()
    }

    /// stackShown shows the window over the snapshot of its screen, once Go
    /// presented its page there: a frame later, as the frame presents.
    func stackShown(_ w: HostWindow) {
        waiting[w.id]?.shown = true
        let n = moves[w.id] ?? 0
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.0 / 30) { [weak self, weak w] in
            guard let self, let w, (self.moves[w.id] ?? 0) == n,
                  let vc = w.superview?.next as? ScreenController else { return }
            self.uncover(vc)
            w.isHidden = false
        }
    }

    func setTitleScroll(_ w: HostWindow, y: Double) {
        guard let vc = w.superview?.next as? ScreenController else { return }
        vc.setTitleScroll(y)
    }

    /// cover leaves in vc a snapshot of what the window shows, over it.
    private func cover(_ vc: ScreenController, _ w: HostWindow) {
        uncover(vc)
        guard w.superview === vc.view, !w.isHidden, let s = w.snapshotView(afterScreenUpdates: false) else { return }
        s.frame = w.frame
        s.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        vc.add(s)
        vc.snapshot = s
    }

    private func uncover(_ vc: ScreenController) {
        vc.snapshot?.removeFromSuperview()
        vc.snapshot = nil
    }

    /// move puts the window in vc, under its snapshot. Going back to a screen
    /// without one, it hides, as it shows another page: StackShown shows it.
    private func move(_ w: HostWindow, into vc: ScreenController, back: Bool = false) {
        guard w.superview !== vc.view else { return }
        moves[w.id, default: 0] += 1
        let from = w.superview
        let page = vc.view!
        if page.bounds.isEmpty, let from { page.frame = from.bounds }
        w.frame = page.bounds
        w.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        page.insertSubview(w, at: 0)
        w.isHidden = back && vc.snapshot == nil
    }

    // Tabs.

    func createTabs(_ id: Int) {
        let tbc = UITabBarController()
        tbc.delegate = self
        tbc.viewControllers = []
        tabs[id] = tbc
        tabIDs[ObjectIdentifier(tbc)] = id
    }

    func addTab(_ id: Int, _ w: HostWindow, title: String, symbol: String, icon: [UInt8]) {
        guard let tbc = tabs[id] else { return }
        let c = controller(w)
        if let old = c.navigationController {
            // Shown on its own before: the tab takes it.
            remove(old)
            old.setViewControllers([], animated: false)
        }
        c.title = title
        c.barAtRoot = !title.isEmpty
        let nav = stack(c)
        var image = symbol.isEmpty ? nil : UIImage(systemName: symbol)
        if image == nil, !icon.isEmpty {
            image = UIImage(data: Data(icon), scale: 3)?.withRenderingMode(.alwaysTemplate)
        }
        nav.tabBarItem = UITabBarItem(title: title, image: image, tag: tbc.viewControllers?.count ?? 0)
        tbc.viewControllers = (tbc.viewControllers ?? []) + [nav]
    }

    func showTabs(_ id: Int) {
        guard let tbc = tabs[id] else { return }
        add(tbc)
    }

    /// setTabTitle changes what tab index's item reads, and the title the
    /// tab's stack shows while its window is at the root.
    func setTabTitle(_ id: Int, index: Int, title: String) {
        guard let tbc = tabs[id], let nav = tbc.viewControllers?[safe: index] as? UINavigationController,
              let c = nav.viewControllers.first as? WindowController else { return }
        nav.tabBarItem.title = title
        c.title = title
        c.barAtRoot = !title.isEmpty
        if nav.topViewController === c {
            nav.setNavigationBarHidden(c.hidesBar, animated: false)
            // Hiding a large title lets the page reach the top again, but the
            // window's own safeAreaInsets does not re-evaluate on the hide
            // alone: it keeps the bar's height, and reportSize takes the max
            // of it and the content scroll view's. Laying the window's view
            // out readjusts it, so the page is not left pushed down by where
            // the bar was.
            c.view.setNeedsLayout()
            c.view.layoutIfNeeded()
            c.window.reportSize()
        }
    }

    func closeTabs(_ id: Int) {
        guard let tbc = tabs.removeValue(forKey: id) else { return }
        tabIDs[ObjectIdentifier(tbc)] = nil
        remove(tbc)
    }

    func tabBarController(_ tbc: UITabBarController, didSelect vc: UIViewController) {
        guard let id = tabIDs[ObjectIdentifier(tbc)], let i = tbc.viewControllers?.firstIndex(of: vc) else { return }
        Go.send(Event.tabSelected(id: id, index: i))
    }

    // Native sheets (UISheetPresentationController).

    /// sheetAtLargest reports nil when w is not inside a presented sheet, or
    /// whether that sheet currently rests at its tallest detent.
    func sheetAtLargest(for w: HostWindow) -> Bool? {
        guard let nav = controllers[w.id]?.navigationController,
              let s = sheetByNav[ObjectIdentifier(nav)], !s.dismissed else { return nil }
        let cur = s.detents[safe: s.currentIndex] ?? s.maxDetent
        return cur >= s.maxDetent - 0.005
    }

    func presentSheet(_ w: HostWindow, over parent: HostWindow, detents: [Double], noGrabber: Bool,
                      noDismiss: Bool, cornerRadius: Double, undimmedUpTo: Double, animated: Bool) {
        let c = controller(w)
        if let old = c.navigationController {
            if old.tabBarController == nil && old.presentingViewController == nil {
                stacks[ObjectIdentifier(old)] = nil
                remove(old)
            }
            old.setViewControllers([], animated: false)
        }
        if let web = w as? WebWindow {
            c.setContentScrollView(web.webView.scrollView, for: .bottom)
        }
        let nav = stack(c)
        nav.modalPresentationStyle = .pageSheet
        nav.isModalInPresentation = noDismiss

        let list = detents.isEmpty ? [1.0] : detents
        var uiDetents: [UISheetPresentationController.Detent] = []
        var ids: [UISheetPresentationController.Detent.Identifier] = []
        var usedMedium = false, usedLarge = false
        for (i, d) in list.enumerated() {
            if abs(d - 0.5) < 0.005 && !usedMedium {
                usedMedium = true
                uiDetents.append(.medium())
                ids.append(.medium)
            } else if d >= 0.995 && !usedLarge {
                usedLarge = true
                uiDetents.append(.large())
                ids.append(.large)
            } else {
                let id = UISheetPresentationController.Detent.Identifier("mygo.detent.\(w.id).\(i)")
                let frac = CGFloat(d)
                uiDetents.append(.custom(identifier: id) { ctx in ctx.maximumDetentValue * frac })
                ids.append(id)
            }
        }

        if let spc = nav.sheetPresentationController {
            spc.detents = uiDetents
            spc.selectedDetentIdentifier = ids[0]
            spc.prefersGrabberVisible = !noGrabber
            spc.prefersScrollingExpandsWhenScrolledToEdge = true
            spc.prefersEdgeAttachedInCompactHeight = true
            if cornerRadius > 0 { spc.preferredCornerRadius = CGFloat(cornerRadius) }
            if undimmedUpTo > 0 {
                var best = -1
                for (i, d) in list.enumerated() {
                    if d <= undimmedUpTo + 0.005 && (best < 0 || d > list[best]) { best = i }
                }
                if best >= 0 { spc.largestUndimmedDetentIdentifier = ids[best] }
            }
            spc.delegate = self
        }

        let s = Sheet(window: w, nav: nav, detents: list, ids: ids)
        sheets[w.id] = s
        sheetByNav[ObjectIdentifier(nav)] = s
        presentSheetVC(s, over: parent, animated: animated, tries: 20)
    }

    private func presentSheetVC(_ s: Sheet, over parent: HostWindow, animated: Bool, tries: Int) {
        guard sheets[s.window.id] === s, !s.dismissed else { return }
        let p = controller(parent)
        var top: UIViewController = p.viewIfLoaded?.window != nil ? p : Host.shared.presenter
        while let next = top.presentedViewController { top = next }
        if (top.isBeingDismissed || top.isBeingPresented) && tries > 0 {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.05) {
                self.presentSheetVC(s, over: parent, animated: animated, tries: tries - 1)
            }
            return
        }
        top.present(s.nav, animated: animated)
    }

    /// dropSheetTree removes s and any sheets stacked above it from tracking,
    /// notifies pushed child windows inside each sheet, and returns the sheets
    /// removed (innermost first).
    private func dropSheetTree(_ s: Sheet) -> [Sheet] {
        var chain: [Sheet] = []
        var cur: UIViewController? = s.nav
        while let vc = cur {
            if let sh = sheetByNav[ObjectIdentifier(vc)], !sh.dismissed {
                chain.append(sh)
            }
            cur = vc.presentedViewController
        }
        for sh in chain.reversed() {
            sh.dismissed = true
            sheets[sh.window.id] = nil
            sheetByNav[ObjectIdentifier(sh.nav)] = nil
            let key = ObjectIdentifier(sh.nav)
            let pushed = (stacks.removeValue(forKey: key) ?? []).filter { $0 != sh.window.id }
            for id in pushed { Go.send(Event.popped(id: id)) }
        }
        return chain.reversed()
    }

    func dismissSheet(_ w: HostWindow, animated: Bool) {
        guard let s = sheets[w.id], !s.dismissed else {
            Go.send(Event.sheetDismissed(id: w.id))
            return
        }
        let gone = dropSheetTree(s)
        if let presenting = s.nav.presentingViewController {
            presenting.dismiss(animated: animated) {
                for sh in gone { Go.send(Event.sheetDismissed(id: sh.window.id)) }
            }
        } else {
            for sh in gone { Go.send(Event.sheetDismissed(id: sh.window.id)) }
        }
    }

    func setSheetDetent(_ w: HostWindow, index: Int, animated: Bool) {
        guard let s = sheets[w.id], !s.dismissed,
              let id = s.ids[safe: index],
              let spc = s.nav.sheetPresentationController else { return }
        s.currentIndex = index
        if animated {
            spc.animateChanges { spc.selectedDetentIdentifier = id }
        } else {
            spc.selectedDetentIdentifier = id
        }
    }

    func presentationControllerDidDismiss(_ presentationController: UIPresentationController) {
        guard let s = sheetByNav[ObjectIdentifier(presentationController.presentedViewController)], !s.dismissed else { return }
        let gone = dropSheetTree(s)
        for sh in gone { Go.send(Event.sheetDismissed(id: sh.window.id)) }
    }

    func sheetPresentationControllerDidChangeSelectedDetentIdentifier(_ spc: UISheetPresentationController) {
        guard let s = sheetByNav[ObjectIdentifier(spc.presentedViewController)], !s.dismissed,
              let sel = spc.selectedDetentIdentifier,
              let idx = s.ids.firstIndex(of: sel) else { return }
        s.currentIndex = idx
        Go.send(Event.sheetDetent(id: s.window.id, index: idx))
    }
}

extension Array {
    subscript(safe i: Int) -> Element? { i >= 0 && i < count ? self[i] : nil }
}
