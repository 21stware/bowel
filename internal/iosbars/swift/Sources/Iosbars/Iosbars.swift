import UIKit

// The bars as views in the app's window, above the surface MyGo draws in:
// the glass takes in what is drawn under it, as over any other view.

func makeBars() throws -> any Bars { MainActor.assumeIsolated { SystemBars() } }

@MainActor
final class SystemBars: NSObject, Bars {
    private let host = BarsView()
    private var tell: Tell?
    /// What Go asked for, applied together by apply.
    private var look = Look(dark: false, tint: 0x007A_FFFF, rest: 0x0000_00FF, ink: 0x0000_00FF, hint: 0x0000_0080, warn: 0xFF95_00FF)
    private var tabs: [Tab] = []
    private var tab = 0
    private var dock: Dock?
    private var text: String?
    private var shown = false
    private var live = true
    private var over = false
    private var dressed: Look?
    private var isTop = false
    private var side = 0.0
    private var waiting = false

    private struct Tell {
        let tab: @Sendable (Int) -> Void
        let text: @Sendable (String) -> Void
        let focus: @Sendable (Bool) -> Void
        let submit: @Sendable () -> Void
        let erase: @Sendable () -> Void
        let button: @Sendable (String) -> Void
        let size: @Sendable (Double, Double) -> Void
    }

    func listen(onTab: @escaping @Sendable (Int) -> Void, onText: @escaping @Sendable (String) -> Void,
                onFocus: @escaping @Sendable (Bool) -> Void, onSubmit: @escaping @Sendable () -> Void,
                onErase: @escaping @Sendable () -> Void, onButton: @escaping @Sendable (String) -> Void,
                onSize: @escaping @Sendable (Double, Double) -> Void) {
        tell = Tell(tab: onTab, text: onText, focus: onFocus, submit: onSubmit, erase: onErase, button: onButton, size: onSize)
        host.bar.delegate = self
        host.onSize = { [weak self] in self?.tell?.size($0, $1) }
        host.dock.onText = { [weak self] in self?.tell?.text($0) }
        host.dock.onFocus = { [weak self] in self?.tell?.focus($0) }
        host.dock.onSubmit = { [weak self] in self?.tell?.submit() }
        host.dock.onErase = { [weak self] in self?.tell?.erase() }
        host.dock.onButton = { [weak self] in self?.tell?.button($0) }
    }

    func setLook(look: Look) { self.look = look; change() }
    func setTabs(tabs: [Tab], shown: Int) { self.tabs = tabs; tab = shown; change() }
    func setDock(dock: Dock?) { self.dock = dock; change() }
    func setText(text: String) { self.text = text; change() }
    func endEditing() { host.endEditing(true) }
    func setShown(on: Bool) { shown = on; change() }
    func setLive(on: Bool) { live = on; change() }
    func setOver(on: Bool) { over = on; change() }
    func setTop(on: Bool, side: Double) { isTop = on; self.side = side; change() }
    func top() -> Bool {
        if #available(iOS 26, *) { return UIDevice.current.userInterfaceIdiom == .pad }
        return false
    }

    private func change() {
        if waiting { return }
        waiting = true
        DispatchQueue.main.async { [self] in
            waiting = false
            apply()
        }
    }

    private func apply() {
        guard let nav = attach() else {
            // The app's window is still to come.
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.05) { [self] in apply() }
            return
        }
        host.overrideUserInterfaceStyle = look.dark ? .dark : .light
        host.setTop(isTop, side: side)
        host.isLive = live
        host.setTabs(tabs, shown: tab, look: look)
        host.dock.set(dock, look: look)
        host.dock.isStale = false
        if let text { host.dock.text = text }
        text = nil
        host.setShown(shown)
        dress(nav.navigationBar)
    }

    /// attach puts the bars on the first page of the app's stack, over the
    /// surface MyGo draws in, so that they move with it as UIKit pushes a
    /// page over it, or a finger takes one off it.
    private func attach() -> UINavigationController? {
        let windows = UIApplication.shared.connectedScenes.compactMap { ($0 as? UIWindowScene)?.windows }.joined()
        guard let root = (windows.first { $0.isKeyWindow } ?? windows.first)?.rootViewController,
              let nav = root.children.lazy.compactMap({ $0 as? UINavigationController }).last,
              let page = nav.viewControllers.first?.view else { return nil }
        if host.superview !== page {
            host.frame = page.bounds
            host.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            page.addSubview(host)
        }
        return nav
    }

    /// dress gives the navigation bar of the pages pushed the skin's look.
    /// It has no ground of its own: what scrolls under it the system fades.
    private func dress(_ bar: UINavigationBar) {
        if dressed != look {
            dressed = look
            bar.overrideUserInterfaceStyle = look.dark ? .dark : .light
            let a = UINavigationBarAppearance()
            a.configureWithTransparentBackground()
            a.titleTextAttributes = [.foregroundColor: UIColor(rgba: look.ink)]
            bar.scrollEdgeAppearance = a
            if #available(iOS 26, *) {
                bar.standardAppearance = a
                bar.compactAppearance = a
                bar.tintColor = UIColor(rgba: look.ink) // on glass, as the system's own
            } else {
                // Before it, a material over what is scrolled.
                let m = UINavigationBarAppearance()
                m.configureWithDefaultBackground()
                m.titleTextAttributes = a.titleTextAttributes
                bar.standardAppearance = m
                bar.compactAppearance = m
                bar.tintColor = UIColor(rgba: look.tint)
            }
        }
        bar.isUserInteractionEnabled = live
        let alpha: CGFloat = over ? 0.3 : 1
        if bar.alpha != alpha {
            UIView.animate(withDuration: 0.25, delay: 0, options: [.beginFromCurrentState]) { bar.alpha = alpha }
        }
    }
}

extension SystemBars: UITabBarDelegate {
    func tabBar(_ bar: UITabBar, didSelect item: UITabBarItem) {
        // The dock is the other tab's until Go gives this one's.
        if tab != item.tag { host.dock.isStale = true }
        tab = item.tag
        tell?.tab(item.tag)
    }
}

/// BarsView fills the window and holds the bars at its bottom, or the tab bar
/// at its top. What isn't on one of them goes through it, to the surface.
final class BarsView: UIView {
    let bar = UITabBar()
    let dock = DockView()
    var onSize: ((Double, Double) -> Void)?
    private var made: [Tab] = []
    private var madeTop = false
    private var size: CGFloat = 0 // of the titles at the top
    private var shown = false
    private var underKeyboard = false
    private var told = CGSize(width: -1, height: -1) // the bar's height, and the dock's
    /// The bars take touches.
    var isLive = true
    private var top = false
    private var atTop: [NSLayoutConstraint] = []
    private var atBottom: [NSLayoutConstraint] = []

    init() {
        super.init(frame: .zero)
        // Off the screen until they are shown.
        for v in [bar, dock] as [UIView] {
            v.translatesAutoresizingMaskIntoConstraints = false
            v.isHidden = true
            addSubview(v)
        }
        dock.isAway = true
        // The dock stands on the tab bar, or on the keyboard while it is up.
        let onBar = dock.bottomAnchor.constraint(equalTo: bar.topAnchor, constant: -8)
        onBar.priority = .defaultHigh
        keyboardLayoutGuide.usesBottomSafeArea = false
        NSLayoutConstraint.activate([
            dock.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 21), dock.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -21),
            onBar, dock.bottomAnchor.constraint(lessThanOrEqualTo: keyboardLayoutGuide.topAnchor, constant: -8),
        ])
        atBottom = [
            bar.leadingAnchor.constraint(equalTo: leadingAnchor), bar.trailingAnchor.constraint(equalTo: trailingAnchor),
            bar.bottomAnchor.constraint(equalTo: bottomAnchor),
        ]
        atTop = [
            bar.leadingAnchor.constraint(equalTo: leadingAnchor), bar.trailingAnchor.constraint(equalTo: trailingAnchor),
            bar.topAnchor.constraint(equalTo: safeAreaLayoutGuide.topAnchor),
        ]
        NSLayoutConstraint.activate(atBottom)
        NotificationCenter.default.addObserver(self, selector: #selector(keyboardMoves), name: UIResponder.keyboardWillChangeFrameNotification, object: nil)
    }

    func setTop(_ on: Bool, side: CGFloat) {
        atTop[0].constant = side
        atTop[1].constant = -side
        if on == top { return }
        top = on
        NSLayoutConstraint.deactivate(on ? atBottom : atTop)
        NSLayoutConstraint.activate(on ? atTop : atBottom)
        if !shown { bar.transform = away }
    }

    /// The tabs go while the keyboard covers them: it is glass too, and would
    /// show them through.
    @objc private func keyboardMoves(_ n: Notification) {
        guard let end = (n.userInfo?[UIResponder.keyboardFrameEndUserInfoKey] as? NSValue)?.cgRectValue else { return }
        let covers = convert(end, from: nil).minY <= bar.center.y - bar.bounds.height / 2
        if top || covers == underKeyboard { return }
        underKeyboard = covers
        if shown { place() }
    }

    required init?(coder: NSCoder) { fatalError() }

    override func hitTest(_ p: CGPoint, with e: UIEvent?) -> UIView? {
        if !isLive { return nil }
        if dock.isStale, !dock.isHidden, dock.frame.contains(p) { return dock } // and does nothing
        if let v = super.hitTest(p, with: e), v !== self { return v }
        // The page has the touch, and the keyboard goes, but for one on what
        // the page draws over the dock.
        if dock.isTyping, e?.type == .touches, p.y < dock.frame.minY - dock.over {
            DispatchQueue.main.async { [self] in endEditing(true) }
        }
        return nil
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let s = CGSize(width: top ? 0 : bar.bounds.height, height: dock.isEmpty ? 0 : dock.bounds.height)
        if top { fitTitles() }
        if s != told, bar.bounds.height > 0 || top {
            told = s
            onSize?(s.width, s.height)
        }
    }

    func setTabs(_ tabs: [Tab], shown i: Int, look: Look) {
        bar.tintColor = UIColor(rgba: look.tint)
        bar.unselectedItemTintColor = UIColor(rgba: look.rest)
        if tabs.map(\.title) != made.map(\.title) || tabs.map(\.symbol) != made.map(\.symbol) || top != madeTop {
            bar.items = tabs.enumerated().map { UITabBarItem(title: $1.title, image: top ? nil : UIImage(systemName: $1.symbol), tag: $0) }
            size = 0
        }
        made = tabs
        madeTop = top
        if top { fitTitles() }
        for (item, t) in zip(bar.items ?? [], tabs) {
            item.badgeColor = UIColor(rgba: look.warn)
            item.badgeValue = t.badge ? "" : nil
        }
        if let items = bar.items, items.indices.contains(i), bar.selectedItem !== items[i] { bar.selectedItem = items[i] }
    }

    /// At the top the tabs are words, as an iPad's own apps have them, in
    /// their size, or in one that has them all fit.
    private func fitTitles() {
        guard let items = bar.items, !items.isEmpty, bar.bounds.width > 0 else { return }
        func font(_ s: CGFloat) -> UIFont { .systemFont(ofSize: s, weight: .medium) }
        func fits(_ s: CGFloat) -> Bool {
            let words = items.reduce(0) { $0 + (($1.title ?? "") as NSString).size(withAttributes: [.font: font(s)]).width }
            return words + CGFloat(items.count) * 24 <= bar.bounds.width
        }
        let s = [17, 16, 15, 14].first(where: fits) ?? 13
        if s == size { return }
        size = s
        for item in items {
            for state in [UIControl.State.normal, .selected] { item.setTitleTextAttributes([.font: font(s)], for: state) }
        }
    }

    func setShown(_ on: Bool) {
        dock.isAway = !on
        dock.isHidden = dock.isEmpty
        if on == shown { return }
        shown = on
        if !on { endEditing(true) }
        if on {
            for v in [bar, dock] as [UIView] where v.isHidden { v.transform = away }
            bar.isHidden = false
            layoutIfNeeded()
        }
        place()
    }

    private var away: CGAffineTransform { CGAffineTransform(translationX: 0, y: top ? -180 : 180) }

    private func place() {
        let still = UIAccessibility.isReduceMotionEnabled
        // They slide, and the dock's glass gathers and lets go of the light:
        // a view with glass in it that fades shows none.
        UIView.animate(withDuration: still ? 0 : 0.36, delay: 0, usingSpringWithDamping: 1, initialSpringVelocity: 0,
                       options: [.beginFromCurrentState, .allowUserInteraction]) { [self] in
            bar.transform = shown && (top || !underKeyboard) ? .identity : away
            dock.transform = shown ? .identity : away
        } completion: { [self] _ in
            if !shown { bar.isHidden = true }
        }
    }
}

/// DockView is the field of a dock and its buttons, each glass of its own,
/// in one container, which has them run into each other as they move.
final class DockView: UIView {
    var onText: ((String) -> Void)?
    var onFocus: ((Bool) -> Void)?
    var onSubmit: (() -> Void)?
    var onErase: (() -> Void)?
    var onButton: ((String) -> Void)?
    /// The bars are off the screen, or on their way.
    var isAway = false
    /// Another tab was pressed, whose dock is to come.
    var isStale = false
    var isEmpty: Bool { dock == nil }

    private var dock: Dock?
    private var look: Look?
    private var typing = false
    var isTyping: Bool { typing }
    /// How much of the page over it is the dock's too.
    var over: CGFloat { CGFloat(dock?.over ?? 0) + 8 }
    private let box = DockView.container()
    private let row = UIStackView()
    private let pane = DockView.glass()
    private let mark = UIImageView(image: UIImage(systemName: "magnifyingglass", withConfiguration: UIImage.SymbolConfiguration(pointSize: 15, weight: .medium)))
    private let clear = UIButton(type: .system)
    private let line = EraseField()
    private let area = UITextView()
    private let hint = UILabel()
    private var areaHeight: NSLayoutConstraint!
    private var buttons: [UIButton] = []
    private let tall: CGFloat = 48

    init() {
        super.init(frame: .zero)
        box.translatesAutoresizingMaskIntoConstraints = false
        row.translatesAutoresizingMaskIntoConstraints = false
        addSubview(box)
        let inside = (box as? UIVisualEffectView)?.contentView ?? box
        inside.addSubview(row)
        row.spacing = 8
        row.alignment = .bottom
        row.addArrangedSubview(pane)
        pane.setContentHuggingPriority(.defaultLow, for: .horizontal)

        let font = UIFont.systemFont(ofSize: 16)
        mark.setContentHuggingPriority(.required, for: .horizontal)
        clear.setImage(UIImage(systemName: "xmark.circle.fill"), for: .normal)
        clear.addAction(UIAction { [weak self] _ in self?.typed("") }, for: .touchUpInside)
        clear.accessibilityLabel = UIKitWord.clear
        line.font = font
        line.returnKeyType = .search
        line.autocapitalizationType = .none
        line.autocorrectionType = .no
        line.delegate = self
        line.onErase = { [weak self] in self?.onErase?() }
        line.addAction(UIAction { [weak self] _ in self?.edited() }, for: .editingChanged)
        area.font = font
        area.backgroundColor = .clear
        area.autocapitalizationType = .none
        area.autocorrectionType = .no
        area.smartDashesType = .no
        area.smartQuotesType = .no
        area.returnKeyType = .done
        area.textContainerInset = UIEdgeInsets(top: 14, left: 0, bottom: 14, right: 0)
        area.textContainer.lineFragmentPadding = 0
        area.delegate = self
        hint.font = font
        hint.isAccessibilityElement = false

        let c = pane.contentView
        for v in [mark, line, clear, area, hint] as [UIView] {
            v.translatesAutoresizingMaskIntoConstraints = false
            c.addSubview(v)
        }
        areaHeight = pane.heightAnchor.constraint(equalToConstant: tall)
        NSLayoutConstraint.activate([
            box.topAnchor.constraint(equalTo: topAnchor), box.bottomAnchor.constraint(equalTo: bottomAnchor),
            box.leadingAnchor.constraint(equalTo: leadingAnchor), box.trailingAnchor.constraint(equalTo: trailingAnchor),
            row.topAnchor.constraint(equalTo: inside.topAnchor), row.bottomAnchor.constraint(equalTo: inside.bottomAnchor),
            row.leadingAnchor.constraint(equalTo: inside.leadingAnchor), row.trailingAnchor.constraint(equalTo: inside.trailingAnchor),
            areaHeight,
            mark.leadingAnchor.constraint(equalTo: c.leadingAnchor, constant: 15), mark.centerYAnchor.constraint(equalTo: c.centerYAnchor),
            line.leadingAnchor.constraint(equalTo: mark.trailingAnchor, constant: 8), line.trailingAnchor.constraint(equalTo: c.trailingAnchor, constant: -40),
            line.topAnchor.constraint(equalTo: c.topAnchor), line.bottomAnchor.constraint(equalTo: c.bottomAnchor),
            clear.trailingAnchor.constraint(equalTo: c.trailingAnchor, constant: -2), clear.centerYAnchor.constraint(equalTo: c.centerYAnchor),
            clear.widthAnchor.constraint(equalToConstant: 44), clear.heightAnchor.constraint(equalToConstant: 44),
            area.leadingAnchor.constraint(equalTo: c.leadingAnchor, constant: 18), area.trailingAnchor.constraint(equalTo: c.trailingAnchor, constant: -18),
            area.topAnchor.constraint(equalTo: c.topAnchor), area.bottomAnchor.constraint(equalTo: c.bottomAnchor),
            hint.leadingAnchor.constraint(equalTo: area.leadingAnchor), hint.trailingAnchor.constraint(equalTo: area.trailingAnchor),
            hint.topAnchor.constraint(equalTo: c.topAnchor), hint.heightAnchor.constraint(equalToConstant: tall),
        ])
    }

    required init?(coder: NSCoder) { fatalError() }

    /// What the field holds. Set, it isn't told of.
    var text: String {
        get { dock?.search == true ? line.text ?? "" : area.text }
        set {
            if newValue == text { return }
            line.text = newValue
            area.text = newValue
            fit()
        }
    }

    func set(_ d: Dock?, look l: Look) {
        if d == dock, l == look { return }
        let other = d?.id != dock?.id
        defer { superview?.setNeedsLayout() }
        dock = d
        look = l
        isHidden = d == nil
        guard let d else {
            endEditing(true)
            return
        }
        if other {
            endEditing(true)
            line.text = ""
            area.text = ""
        }
        let ink = UIColor(rgba: l.ink), faint = UIColor(rgba: l.hint), tint = UIColor(rgba: l.tint)
        for v in [mark, line, clear] as [UIView] { v.isHidden = !d.search }
        for v in [area, hint] as [UIView] { v.isHidden = d.search }
        mark.tintColor = faint
        clear.tintColor = faint
        line.textColor = ink
        area.textColor = ink
        line.tintColor = tint
        area.tintColor = tint
        line.attributedPlaceholder = NSAttributedString(string: d.placeholder, attributes: [.foregroundColor: faint])
        hint.text = d.placeholder
        hint.textColor = faint
        line.accessibilityLabel = d.label
        area.accessibilityLabel = d.label
        layButtons(animated: !other && !isAway)
        fit()
    }

    // The buttons.

    private func layButtons(animated: Bool) {
        guard let d = dock, let look else { return }
        var want = d.buttons
        if typing, !d.cancel.isEmpty { want = [Button(id: DockView.cancel, title: d.cancel, symbol: "", label: d.cancel, on: false, off: false)] }
        let have = buttons.map { $0.accessibilityIdentifier ?? "" }
        if have != want.map(\.id) {
            let old = buttons
            buttons = want.map { w in old.first { $0.accessibilityIdentifier == w.id } ?? button(w.id) }
            for b in old where !buttons.contains(b) { b.removeFromSuperview() }
            for (i, b) in buttons.enumerated() { row.insertArrangedSubview(b, at: i + 1) }
        }
        for (b, w) in zip(buttons, want) { dress(b, w, look) }
        if animated {
            UIView.animate(withDuration: 0.25, delay: 0, options: [.beginFromCurrentState, .allowUserInteraction]) { self.superview?.layoutIfNeeded() }
        }
    }

    private static let cancel = "cancel"

    private func button(_ id: String) -> UIButton {
        let b = UIButton(type: .system)
        b.accessibilityIdentifier = id
        b.setContentHuggingPriority(.required, for: .horizontal)
        b.setContentCompressionResistancePriority(.required, for: .horizontal)
        NSLayoutConstraint.activate([
            b.heightAnchor.constraint(equalToConstant: tall), b.widthAnchor.constraint(greaterThanOrEqualToConstant: tall),
        ])
        b.addAction(UIAction { [weak self] _ in
            guard let self else { return }
            if id == DockView.cancel { self.endEditing(true) }
            self.onButton?(id)
        }, for: .touchUpInside)
        return b
    }

    private func dress(_ b: UIButton, _ w: Button, _ look: Look) {
        var c: UIButton.Configuration
        if #available(iOS 26, *) {
            c = w.on ? .prominentGlass() : .glass()
        } else {
            c = w.on ? .filled() : .gray()
        }
        c.cornerStyle = .capsule
        c.contentInsets = w.title.isEmpty ? NSDirectionalEdgeInsets(top: 0, leading: 0, bottom: 0, trailing: 0) : NSDirectionalEdgeInsets(top: 0, leading: 14, bottom: 0, trailing: 14)
        c.imagePadding = 5
        if w.on { c.baseBackgroundColor = UIColor(rgba: look.tint) }
        c.baseForegroundColor = w.on ? UIColor(rgba: look.tint).over : UIColor(rgba: look.ink)
        if !w.title.isEmpty {
            var words = AttributeContainer()
            words.font = .systemFont(ofSize: 15, weight: .semibold)
            c.attributedTitle = AttributedString(w.title, attributes: words)
        }
        if !w.symbol.isEmpty {
            c.image = UIImage(systemName: w.symbol, withConfiguration: UIImage.SymbolConfiguration(pointSize: w.title.isEmpty ? 18 : 12, weight: .semibold))
        }
        b.configuration = c
        b.isEnabled = !w.off
        b.accessibilityLabel = w.label
        b.titleLabel?.lineBreakMode = .byClipping
    }

    // The field.

    private func edited() {
        fit()
        // Words still being composed, as pinyin, aren't there yet.
        if (dock?.search == true ? line.markedTextRange : area.markedTextRange) == nil { onText?(text) }
    }

    private func typed(_ s: String) {
        text = s
        onText?(s)
    }

    /// fit has the field as tall as its lines, up to four.
    private func fit() {
        clear.isHidden = dock?.search != true || (line.text ?? "").isEmpty
        hint.isHidden = dock?.search == true || !area.text.isEmpty
        var h = tall
        if dock?.search == false, area.bounds.width > 0 {
            let one = area.font?.lineHeight ?? 19
            h = min(max(area.sizeThatFits(CGSize(width: area.bounds.width, height: .greatestFiniteMagnitude)).height, tall), one * 4 + 28)
        }
        if abs(areaHeight.constant - h) > 0.5 { areaHeight.constant = h }
    }

    private func focus(_ on: Bool) {
        if typing == on { return }
        typing = on
        layButtons(animated: true)
        onFocus?(on)
    }

    // The glass, a blur before iOS 26.

    private static func glass() -> UIVisualEffectView {
        if #available(iOS 26, *) {
            let g = UIGlassEffect(style: .regular)
            g.isInteractive = true
            let v = UIVisualEffectView(effect: g)
            v.cornerConfiguration = .corners(radius: .fixed(24)) // a capsule while it is one line
            return v
        }
        let v = UIVisualEffectView(effect: UIBlurEffect(style: .systemThinMaterial))
        v.layer.cornerRadius = 24
        v.layer.cornerCurve = .continuous
        v.clipsToBounds = true
        return v
    }

    private static func container() -> UIView {
        if #available(iOS 26, *) {
            let g = UIGlassContainerEffect()
            g.spacing = 8
            return UIVisualEffectView(effect: g)
        }
        return UIView()
    }
}

extension DockView: UITextFieldDelegate, UITextViewDelegate {
    func textFieldDidBeginEditing(_ f: UITextField) { focus(true) }
    func textFieldDidEndEditing(_ f: UITextField) { focus(false) }
    func textFieldShouldReturn(_ f: UITextField) -> Bool {
        onSubmit?()
        f.resignFirstResponder()
        return false
    }
    func textViewDidBeginEditing(_ v: UITextView) { focus(true) }
    func textViewDidEndEditing(_ v: UITextView) { focus(false) }
    func textViewDidChange(_ v: UITextView) { edited() }
    func textView(_ v: UITextView, shouldChangeTextIn r: NSRange, replacementText s: String) -> Bool {
        if s != "\n" { return true } // a paste of several lines keeps them
        onSubmit?()
        v.resignFirstResponder()
        return false
    }
}

/// EraseField tells of the delete key in it while it is empty.
final class EraseField: UITextField {
    var onErase: (() -> Void)?
    override func deleteBackward() {
        if (text ?? "").isEmpty { onErase?() }
        super.deleteBackward()
    }
}

private enum UIKitWord {
    /// UIKit's own word for it, in the user's language.
    static var clear: String { Bundle(for: UITextField.self).localizedString(forKey: "Clear text", value: "Clear text", table: nil) }
}

private extension UIColor {
    /// The color of 0xRRGGBBAA.
    convenience init(rgba v: Int64) {
        func part(_ at: Int64) -> CGFloat { CGFloat((v >> at) & 0xFF) / 255 }
        self.init(red: part(24), green: part(16), blue: part(8), alpha: part(0))
    }

    /// The ink that reads on it: black or white.
    var over: UIColor {
        var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0, a: CGFloat = 0
        getRed(&r, green: &g, blue: &b, alpha: &a)
        return 0.299 * r + 0.587 * g + 0.114 * b > 0.62 ? .black : .white
    }
}
