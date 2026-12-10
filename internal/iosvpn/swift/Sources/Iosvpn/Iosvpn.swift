import Foundation
import NetworkExtension

// The tunnel as the Flutter app's CoreHost drove it (mobile/flutter/ios/Runner/CoreHost.swift):
// one NETunnelProviderManager for the extension, saved once, which is when
// iOS asks the user, and loaded again after saving or starting it fails.

/// The App Group the app and the extension share (their entitlements).
let groupID = "group.com.oboo.bowel"

/// Where the Flutter app kept its choices, in the app's own UserDefaults
/// (mobile/flutter/ios/Runner/ShellController.swift).
let flutterPrefsKey = "bowel.prefs"

func makeVPN() throws -> any VPN { TunnelVPN() }

final class TunnelVPN: VPN, @unchecked Sendable {
    private let lock = NSLock()
    private var manager: NETunnelProviderManager?
    /// Set by stop: a disconnect then has no reason to give.
    private var stopAsked = false

    /// The extension's identifier: the app's and ".tunnel", as mygo names it
    /// in the development app too (<app>.dev.tunnel).
    private var tunnelID: String { (Bundle.main.bundleIdentifier ?? "com.oboo.bowel") + ".tunnel" }

    func groupDir() -> String {
        #if targetEnvironment(simulator)
            return "" // no App Group without signing, and no tunnel to share it with
        #else
            return FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: groupID)?.path ?? ""
        #endif
    }

    func start(onDemand: Bool) async throws {
        lock.withLock { stopAsked = false }
        let m = try await saved(onDemand: onDemand)
        try m.connection.startVPNTunnel()
    }

    func stop() async throws {
        lock.withLock { stopAsked = true }
        guard let m = try await loaded() else { return }
        if m.isOnDemandEnabled {
            // iOS would otherwise connect it straight back.
            m.isOnDemandEnabled = false
            try await m.saveToPreferences()
        }
        m.connection.stopVPNTunnel()
    }

    func status() async throws -> String {
        guard let m = try await loaded() else { return "off" }
        return Self.word(m.connection.status)
    }

    func onStatus(f: @escaping @Sendable (String, String) -> Void) -> any Closer {
        let token = NotificationCenter.default.addObserver(forName: .NEVPNStatusDidChange, object: nil, queue: nil) { [weak self] note in
            guard let self, let session = note.object as? NETunnelProviderSession else { return }
            let status = session.status
            let asked = self.lock.withLock { self.stopAsked }
            guard status == .disconnected, !asked else {
                f(Self.word(status), "")
                return
            }
            // A failure counts only when it happens now: the system keeps the
            // last disconnect's error around.
            session.fetchLastDisconnectError { error in
                f("off", error?.localizedDescription ?? "")
            }
        }
        return NativeCloser { NotificationCenter.default.removeObserver(token) }
    }

    /// What the Flutter app's ShellController kept: a dictionary of strings.
    func flutterPrefs() -> String {
        guard let all = UserDefaults.standard.dictionary(forKey: flutterPrefsKey) else { return "" }
        let strings = all.compactMapValues { $0 as? String }
        guard !strings.isEmpty, let data = try? JSONSerialization.data(withJSONObject: strings) else { return "" }
        return String(data: data, encoding: .utf8) ?? ""
    }

    func forgetFlutterPrefs() {
        UserDefaults.standard.removeObject(forKey: flutterPrefsKey)
    }

    /// The saved configuration, nil when there is none yet.
    private func loaded() async throws -> NETunnelProviderManager? {
        if let m = lock.withLock({ manager }) { return m }
        let m = try await NETunnelProviderManager.loadAllFromPreferences().first
        lock.withLock { manager = m }
        return m
    }

    /// The configuration, saved and loaded again: saving is what makes iOS
    /// ask the user the first time, and starting fails until it is loaded.
    private func saved(onDemand: Bool) async throws -> NETunnelProviderManager {
        let m = try await NETunnelProviderManager.loadAllFromPreferences().first ?? NETunnelProviderManager()
        let proto = m.protocolConfiguration as? NETunnelProviderProtocol ?? NETunnelProviderProtocol()
        proto.providerBundleIdentifier = tunnelID
        proto.serverAddress = "Bowel"
        m.protocolConfiguration = proto
        m.localizedDescription = "Bowel"
        m.isEnabled = true
        // 断线后自动接管, as the Flutter app's CoreHost set it: connect
        // whenever there is a network, until stop takes it away.
        m.isOnDemandEnabled = onDemand
        m.onDemandRules = onDemand ? [NEOnDemandRuleConnect()] : nil
        try await m.saveToPreferences()
        try await m.loadFromPreferences()
        lock.withLock { manager = m }
        return m
    }

    private static func word(_ s: NEVPNStatus) -> String {
        switch s {
        case .connected: return "on"
        case .connecting, .reasserting: return "connecting"
        case .disconnecting: return "disconnecting"
        default: return "off"
        }
    }
}
