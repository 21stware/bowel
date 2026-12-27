// Windows showing native UI on an Apple TV. Go's Metal renderer draws into a
// CAMetalLayer it adds to the view's layer; the view gives Go the display's
// refreshes, the remote, and what is typed in the system's keyboard.
//
// The view is the one thing the system's focus finds here, so the presses and
// swipes of the remote are all its own: they become the keys of a remote,
// which move the focus of Go's UI (ui/spatial.go), as Android TV's do.

import UIKit
import QuartzCore

final class SurfaceWindow: HostWindow, UITextFieldDelegate {
    private var link: CADisplayLink?

    /// What Go's renderer adds its layer to, from its thread. The view's own
    /// layer is UIKit's, which allows changes on the main thread alone.
    let drawHost = CALayer()

    override init(id: Int) {
        super.init(id: id)
        layer.addSublayer(drawHost)
        drawHost.frame = bounds
        backgroundColor = .black
        let l = CADisplayLink(target: self, selector: #selector(tick))
        l.isPaused = true
        l.add(to: .main, forMode: .common)
        link = l
        let pan = UIPanGestureRecognizer(target: self, action: #selector(swiped(_:)))
        pan.allowedTouchTypes = [NSNumber(value: UITouch.TouchType.indirect.rawValue)]
        pan.allowedPressTypes = []
        pan.cancelsTouchesInView = false
        addGestureRecognizer(pan)
        NotificationCenter.default.addObserver(self, selector: #selector(voiceOverChanged), name: UIAccessibility.voiceOverStatusDidChangeNotification, object: nil)
    }

    required init?(coder: NSCoder) { fatalError() }

    override func layoutSubviews() {
        super.layoutSubviews()
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        drawHost.frame = bounds
        CATransaction.commit()
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        guard let w = window else {
            letGo()
            return
        }
        Go.send(Event.surfaceChanged(id: id, handle: Int(bitPattern: Unmanaged.passUnretained(drawHost).toOpaque()),
                                     width: Double(bounds.width / HostWindow.points), height: Double(bounds.height / HostWindow.points),
                                     scale: scale, refresh: Double(w.screen.maximumFramesPerSecond)))
        voiceOverChanged()
    }

    override func close() {
        letGo()
        link?.invalidate()
        link = nil
        dropField()
        super.close()
    }

    // The display's refreshes.

    /// The refreshes that found no frame wanted, in a row, and how many of
    /// those the link goes on for: a frame that took longer than a refresh
    /// asks for the next a moment after it.
    private var idleTicks = 0
    private static let idleTicksKept = 3

    func requestFrame() {
        idleTicks = 0
        link?.isPaused = false
    }

    func setFrameRate(_ fps: Double) {
        let f = Float(fps)
        link?.preferredFrameRateRange = fps > 0 ? CAFrameRateRange(minimum: f, maximum: f, preferred: f) : .default
    }

    @objc private func tick() {
        if mygo_tick(Int64(id)) != 0 {
            idleTicks = 0
            return
        }
        idleTicks += 1
        if idleTicks >= SurfaceWindow.idleTicksKept { link?.isPaused = true }
    }

    // The remote.

    override var canBecomeFocused: Bool { true }

    /// Whether the content has a step back to take: the button that goes back
    /// leaves the app where it has none, which the system does itself.
    var backAvailable = false

    /// The presses of that button the content takes, which end here.
    private var backs = Set<ObjectIdentifier>()

    /// The key held down, and the timer that repeats an arrow: UIKit repeats
    /// no press.
    private var held = ""
    private var heldBy: ObjectIdentifier?
    private var again: Timer?
    private static let repeatAfter = 0.4, repeatEvery = 0.1

    /// The keys of the remote's presses, and of a keyboard's, as Go names them.
    private static let presses: [UIPress.PressType: String] = [
        .upArrow: "ArrowUp", .downArrow: "ArrowDown", .leftArrow: "ArrowLeft", .rightArrow: "ArrowRight",
        .select: "Enter", .pageUp: "PageUp", .pageDown: "PageDown",
    ]
    private static let keys: [UIKeyboardHIDUsage: String] = [
        .keyboardUpArrow: "ArrowUp", .keyboardDownArrow: "ArrowDown", .keyboardLeftArrow: "ArrowLeft", .keyboardRightArrow: "ArrowRight",
        .keyboardReturnOrEnter: "Enter", .keypadEnter: "Enter", .keyboardTab: "Tab", .keyboardSpacebar: "Space",
        .keyboardHome: "Home", .keyboardEnd: "End", .keyboardPageUp: "PageUp", .keyboardPageDown: "PageDown",
        .keyboardDeleteOrBackspace: "Backspace", .keyboardDeleteForward: "Delete",
    ]

    private static func key(_ p: UIPress) -> String? {
        presses[p.type] ?? p.key.flatMap { keys[$0.keyCode] }
    }

    private static func isBack(_ p: UIPress) -> Bool { p.type == .menu || p.key?.keyCode == .keyboardEscape }

    private func send(_ key: String, down: Bool, repeated: Bool = false) {
        Go.ask(Event.key(id: id, down: down, key: key, text: "", mods: 0, repeated: repeated))
    }

    /// Lets the key held go, without what it would have done as it came up
    /// where the view is going away.
    private func letGo() {
        again?.invalidate()
        again = nil
        if !held.isEmpty { send(held, down: false) }
        held = ""
        heldBy = nil
    }

    override func pressesBegan(_ presses: Set<UIPress>, with e: UIPressesEvent?) {
        var rest = Set<UIPress>()
        for p in presses {
            if SurfaceWindow.isBack(p) {
                if backAvailable { backs.insert(ObjectIdentifier(p)) } else { rest.insert(p) }
                continue
            }
            guard let key = SurfaceWindow.key(p) else { rest.insert(p); continue }
            letGo()
            held = key
            heldBy = ObjectIdentifier(p)
            send(key, down: true)
            guard key.hasPrefix("Arrow") else { continue }
            again = Timer.scheduledTimer(withTimeInterval: SurfaceWindow.repeatAfter, repeats: false) { [weak self] _ in
                self?.again = Timer.scheduledTimer(withTimeInterval: SurfaceWindow.repeatEvery, repeats: true) { [weak self] _ in
                    guard let self, !self.held.isEmpty else { return }
                    self.send(self.held, down: true, repeated: true)
                }
            }
        }
        if !rest.isEmpty { super.pressesBegan(rest, with: e) }
    }

    override func pressesEnded(_ presses: Set<UIPress>, with e: UIPressesEvent?) {
        var rest = Set<UIPress>()
        for p in presses {
            if SurfaceWindow.isBack(p) {
                if backs.remove(ObjectIdentifier(p)) != nil { Go.ask(Event.backPressed(id: id)) } else { rest.insert(p) }
            } else if SurfaceWindow.key(p) == nil {
                rest.insert(p)
            } else if heldBy == ObjectIdentifier(p) {
                letGo()
            }
        }
        if !rest.isEmpty { super.pressesEnded(rest, with: e) }
    }

    override func pressesCancelled(_ presses: Set<UIPress>, with e: UIPressesEvent?) {
        for p in presses {
            backs.remove(ObjectIdentifier(p))
            if heldBy == ObjectIdentifier(p) { letGo() }
        }
        super.pressesCancelled(presses, with: e)
    }

    /// How far a finger slides on the remote for one step of the focus, in the
    /// points UIKit gives of it, the whole surface being about the screen.
    private static let swipeStep = CGSize(width: 380, height: 260)
    /// Where the finger was at its last step, and whether it took any.
    private var swipeFrom = CGPoint.zero
    private var swipeStepped = false

    /// A finger sliding on the remote moves the focus as the arrows do: a step
    /// for each length it goes, one at least for a flick.
    @objc private func swiped(_ g: UIPanGestureRecognizer) {
        let at = g.translation(in: self)
        if g.state == .began {
            swipeFrom = .zero
            swipeStepped = false
        }
        // A finger rolls as it presses the surface down.
        if !held.isEmpty {
            swipeFrom = at
            swipeStepped = true
            return
        }
        var x = (at.x - swipeFrom.x) / SurfaceWindow.swipeStep.width
        var y = (at.y - swipeFrom.y) / SurfaceWindow.swipeStep.height
        if g.state == .ended && !swipeStepped {
            let v = g.velocity(in: self)
            if max(abs(v.x), abs(v.y)) > 800 { (x, y) = (v.x, v.y) }
        }
        guard g.state == .changed || g.state == .ended, max(abs(x), abs(y)) >= 1 else { return }
        swipeFrom = at
        swipeStepped = true
        let key = abs(x) > abs(y) ? (x < 0 ? "ArrowLeft" : "ArrowRight") : (y < 0 ? "ArrowUp" : "ArrowDown")
        send(key, down: true)
        send(key, down: false)
    }

    // Text: the system's keyboard fills the screen on a television, over a
    // text field of its own, which starts with what the input has and gives it
    // what was typed once done.

    private final class Field: UITextField {
        override var canBecomeFocused: Bool { false }
    }

    private var field: Field?
    private var editing = false
    private var length = 0
    private var shows = 0

    func setTextInput(_ c: SetTextInputCall) {
        let open = c.active && (!editing || c.show != shows)
        editing = c.active
        shows = c.show
        length = c.length
        if !c.active { dropField() }
        if open && field == nil { openField(c) }
    }

    private func openField(_ c: SetTextInputCall) {
        letGo()
        let f = Field(frame: CGRect(x: 0, y: 0, width: 1, height: 1))
        f.alpha = 0
        f.delegate = self
        f.text = c.base == 0 && c.text.utf16.count == c.length ? c.text
            : Go.answer(Event.textRange(id: id, start: 0, end: c.length)) { TextRangeReply(&$0).text } ?? c.text
        f.placeholder = focused()?.accessibilityLabel
        f.isSecureTextEntry = c.secure
        switch c.keyboard {
        case "email": f.keyboardType = .emailAddress
        case "number", "phone": f.keyboardType = .numberPad
        case "decimal": f.keyboardType = .decimalPad
        case "url": f.keyboardType = .URL
        case "ascii": f.keyboardType = .asciiCapable
        default: break
        }
        switch c.returnKey {
        case "go": f.returnKeyType = .go
        case "next": f.returnKeyType = .next
        case "search": f.returnKeyType = .search
        case "send": f.returnKeyType = .send
        default: f.returnKeyType = .done
        }
        f.autocapitalizationType = c.capitalize == "words" ? .words : c.capitalize == "sentences" ? .sentences : .none
        f.autocorrectionType = c.autocorrect == "on" ? .yes : .no
        addSubview(f)
        field = f
        f.becomeFirstResponder()
    }

    /// Takes the keyboard away with nothing told: the content ended the typing,
    /// or was told already.
    private func dropField() {
        guard let f = field else { return }
        field = nil
        f.delegate = nil
        f.resignFirstResponder()
        f.removeFromSuperview()
    }

    func textFieldShouldReturn(_ f: UITextField) -> Bool {
        f.resignFirstResponder()
        return true
    }

    func textFieldDidEndEditing(_ f: UITextField, reason: UITextField.DidEndEditingReason) {
        guard f === field else { return }
        let text = f.text ?? ""
        dropField()
        if reason == .committed {
            Go.ask(Event.textReplace(id: id, hasRange: true, start: 0, end: length, text: text))
        }
        Go.send(Event.textInputEnded(id: id))
        // Back closes the input OK opened, which keeps the focus: the arrows
        // move on from it, and OK opens it again.
        if editing { Go.ask(Event.backPressed(id: id)) }
    }

    // VoiceOver: what has Go's focus is what the view, which has the system's,
    // says it is.

    @objc private func voiceOverChanged() {
        // Go gives the changes of a tree it was once asked for.
        if UIAccessibility.isVoiceOverRunning { said = focused() }
    }

    private var said: AccessElement?
    private var focus = 0

    private func focused() -> AccessElement? {
        guard let nodes = Go.answer(Event.accessibilityTree(id: id), { AccessibilityTreeReply(&$0).nodes }) else { return nil }
        return AccessElement.decode(nodes, in: self).first { $0.node == focus }
    }

    func accessibilityChanged(focus node: Int) {
        let moved = node != focus
        focus = node
        guard UIAccessibility.isVoiceOverRunning else { return }
        said = focused()
        if moved { UIAccessibility.post(notification: .layoutChanged, argument: self) }
    }

    override var isAccessibilityElement: Bool {
        get { true }
        set {}
    }
    override var accessibilityLabel: String? {
        get { said?.accessibilityLabel }
        set {}
    }
    override var accessibilityValue: String? {
        get { said?.accessibilityValue }
        set {}
    }
    override var accessibilityHint: String? {
        get { said?.accessibilityHint }
        set {}
    }
    override var accessibilityTraits: UIAccessibilityTraits {
        get { said?.accessibilityTraits ?? [] }
        set {}
    }

    func accessAction(_ node: Int, _ action: String) -> Bool {
        Go.answer(Event.accessibilityAction(id: id, node: node, action: action)) { AccessibilityActionReply(&$0).handled } ?? false
    }
}
