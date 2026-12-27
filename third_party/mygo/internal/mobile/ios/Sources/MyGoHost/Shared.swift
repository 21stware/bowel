// What the hosts of iOS and of Apple TV (MyGoHostTV) share: the bridge
// between Go and UIKit, the keychain and what VoiceOver reads. Go runs on a
// thread of its own and makes its calls (HostCalls) through mygo_drain on the
// main thread; events go to Go through mygo_event.

import UIKit
import Security
import os

/// The way to Go.
enum Go {
    /// The descriptor of the process's standard error before Go took it,
    /// where the app's output still goes, as Xcode and simctl show it.
    static var stderr: Int32 = -1
    static let log = OSLog(subsystem: Bundle.main.bundleIdentifier ?? "mygo", category: "app")

    /// Sends an event Go does not answer.
    static func send(_ msg: [UInt8]) { _ = ask(msg) }

    /// Sends an event and returns Go's answer, nil when Go answers none
    /// (the event is not one it answers, or Go is not running yet).
    @discardableResult
    static func ask(_ msg: [UInt8]) -> [UInt8]? {
        var msg = msg
        var reply: UnsafeMutablePointer<UInt8>? = nil
        var n = 0
        msg.withUnsafeMutableBufferPointer { p in
            mygo_event(p.baseAddress, p.count, Thread.isMainThread ? 1 : 0, &reply, &n)
        }
        guard let reply else { return nil }
        defer { mygo_free(reply) }
        return Array(UnsafeBufferPointer(start: reply, count: n))
    }

    /// Decodes Go's answer to an event, or nil when there is none.
    static func answer<T>(_ msg: [UInt8], _ decode: (inout WireReader) -> T) -> T? {
        guard let reply = ask(msg) else { return nil }
        return reply.withUnsafeBytes { buf in
            var r = WireReader(buf)
            return decode(&r)
        }
    }

    static func start() {
        stderr = dup(2)
        var host = mygo_host(
            call: { msg, len, reply, replyLen in
                let out = dispatchCall(Host.shared, UnsafeRawBufferPointer(start: msg, count: len))
                guard let out, let reply, let replyLen else {
                    reply?.pointee = nil
                    replyLen?.pointee = 0
                    return
                }
                let p = malloc(max(out.count, 1))!.assumingMemoryBound(to: UInt8.self)
                out.withUnsafeBufferPointer { b in
                    if let base = b.baseAddress { p.update(from: base, count: out.count) }
                }
                reply.pointee = p
                replyLen.pointee = out.count
            },
            post: {
                DispatchQueue.main.async { mygo_drain() }
            },
            log: { isError, line, len in
                guard let line else { return }
                let s = String(decoding: UnsafeBufferPointer(start: line, count: len), as: UTF8.self)
                os_log("%{public}@", log: Go.log, type: isError != 0 ? .error : .default, s)
                if Go.stderr >= 0 {
                    var b = Array(s.utf8)
                    b.append(10)
                    _ = b.withUnsafeBytes { write(Go.stderr, $0.baseAddress, $0.count) }
                }
            })
        mygo_start(&host)
    }
}

extension UIColor {
    /// The color of 0xRRGGBBAA.
    convenience init(rgba v: Int) {
        self.init(red: CGFloat((v >> 24) & 0xff) / 255, green: CGFloat((v >> 16) & 0xff) / 255,
                  blue: CGFloat((v >> 8) & 0xff) / 255, alpha: CGFloat(v & 0xff) / 255)
    }

    var rgba: Int {
        var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0, a: CGFloat = 0
        getRed(&r, green: &g, blue: &b, alpha: &a)
        func c(_ v: CGFloat) -> Int { Int((min(max(v, 0), 1) * 255).rounded()) }
        return c(r) << 24 | c(g) << 16 | c(b) << 8 | c(a)
    }
}

// The keychain.
extension Host {
    func secretQuery(_ service: String, _ account: String) -> [String: Any] {
        [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service, kSecAttrAccount as String: account]
    }

    func secretGet(_ c: SecretGetCall) -> SecretGetReply {
        var r = SecretGetReply()
        var q = secretQuery(c.service, c.account)
        q[kSecReturnData as String] = true
        q[kSecMatchLimit as String] = kSecMatchLimitOne
        var out: CFTypeRef?
        let status = SecItemCopyMatching(q as CFDictionary, &out)
        switch status {
        case errSecSuccess:
            r.value = Array((out as? Data) ?? Data())
            r.found = true
        case errSecItemNotFound:
            break
        default:
            r.error = "mygo: keychain error \(status)"
        }
        return r
    }

    func secretSet(_ c: SecretSetCall) -> SecretSetReply {
        var r = SecretSetReply()
        let q = secretQuery(c.service, c.account)
        let attrs: [String: Any] = [kSecValueData as String: Data(c.value),
                                    kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlock]
        var status = SecItemUpdate(q as CFDictionary, attrs as CFDictionary)
        if status == errSecItemNotFound {
            status = SecItemAdd(q.merging(attrs) { $1 } as CFDictionary, nil)
        }
        if status != errSecSuccess { r.error = "mygo: keychain error \(status)" }
        return r
    }

    func secretDelete(_ c: SecretDeleteCall) -> SecretDeleteReply {
        var r = SecretDeleteReply()
        let status = SecItemDelete(secretQuery(c.service, c.account) as CFDictionary)
        if status != errSecSuccess, status != errSecItemNotFound { r.error = "mygo: keychain error \(status)" }
        return r
    }
}

/// An element of native UI, as VoiceOver reads it.
final class AccessElement: UIAccessibilityElement {
    var node = 0
    var actions = 0
    var box = CGRect.zero
    weak var surface: SurfaceWindow?

    /// What makes VoiceOver say "text field", which UIKit's text fields have
    /// and names no constant for.
    private static let textEntry = UIAccessibilityTraits(rawValue: 1 << 18)

    // platform.AccessRole and its states, as Go numbers them.
    private enum Role: Int {
        case group = 0, text, button, link, checkBox, radio, toggle, slider, progress, textField, image
        case popUpButton = 16, menuButton = 28
        case tab = 18, toggleButton = 31, menuItem = 40, heading = 43
    }

    static func decode(_ b: [UInt8], in surface: SurfaceWindow) -> [AccessElement] {
        var out: [AccessElement] = []
        b.withUnsafeBytes { buf in
            var r = WireReader(buf)
            while r.at < buf.count {
                let e = AccessElement(accessibilityContainer: surface)
                e.surface = surface
                e.node = r.int()
                _ = r.int() // the parent: VoiceOver reads the elements in order
                let role = r.int()
                let label = r.string(), value = r.string(), hint = r.string()
                e.box = CGRect(x: r.float(), y: r.float(), width: r.float(), height: r.float())
                let states = r.int()
                e.actions = r.int()
                let level = r.int()
                e.accessibilityLabel = label
                e.accessibilityValue = value.isEmpty ? nil : value
                e.accessibilityHint = hint.isEmpty ? nil : hint
                e.accessibilityFrameInContainerSpace = e.box
                var traits: UIAccessibilityTraits = []
                switch Role(rawValue: role) {
                case .button, .popUpButton, .menuButton, .toggleButton, .menuItem, .tab, .checkBox, .radio, .toggle: traits.insert(.button)
                case .link: traits.insert(.link)
                case .slider: traits.insert(.adjustable)
                case .image: traits.insert(.image)
                case .heading: traits.insert(.header)
                case .textField: traits.insert(AccessElement.textEntry)
                case .text: traits.insert(.staticText)
                default: break
                }
                if role == Role.text.rawValue || role == Role.heading.rawValue { _ = level }
                if states & 2 != 0 { traits.insert(.notEnabled) }
                if states & (4 | 16) != 0 { traits.insert(.selected) }
                e.accessibilityTraits = traits
                // Groups without a name of their own hold others, which
                // VoiceOver reads instead.
                if role == Role.group.rawValue && label.isEmpty && value.isEmpty { continue }
                out.append(e)
            }
        }
        return out
    }

    override func accessibilityActivate() -> Bool { surface?.accessAction(node, "press") ?? false }
    override func accessibilityIncrement() { _ = surface?.accessAction(node, "increment") }
    override func accessibilityDecrement() { _ = surface?.accessAction(node, "decrement") }
}
