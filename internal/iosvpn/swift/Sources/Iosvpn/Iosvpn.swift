import Foundation
import NetworkExtension

// The tunnel as the Flutter app's CoreHost drove it (mobile/flutter/ios/Runner/CoreHost.swift):
// one NETunnelProviderManager for the extension, saved once, which is when
// iOS asks the user, and loaded again after saving or starting it fails.

/// Where the Flutter app kept its choices, in the app's own UserDefaults
/// (mobile/flutter/ios/Runner/ShellController.swift).
let flutterPrefsKey = "bowel.prefs"

/// Where Keep's data is, in the app's own UserDefaults.
let keptKey = "bowel.kept"

func makeVPN() throws -> any VPN { TunnelVPN() }

final class TunnelVPN: VPN, @unchecked Sendable {
    private let lock = NSLock()
    private var manager: NETunnelProviderManager?
    /// Set by stop: a disconnect then has no reason to give.
    private var stopAsked = false
    /// Whether the tunnel was seen connecting or up since it was last off.
    private var live = false

    /// The extension's identifier: the app's and ".tunnel", as mygo names it
    /// in the development app too (<app>.dev.tunnel).
    private var tunnelID: String { (Bundle.main.bundleIdentifier ?? "com.willingforce.bowel") + ".tunnel" }

    func groupDir() -> String {
        #if targetEnvironment(simulator)
            return "" // no App Group without signing, and no tunnel to share it with
        #else
            guard let group = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: groupID) else { return "" }
            #if os(tvOS)
                // The tunnel looks there too (PacketTunnelProvider.swift).
                return group.appendingPathComponent("Library/Caches/Bowel").path
            #else
                return group.path
            #endif
        #endif
    }

    func keep(data: Data) {
        if data.isEmpty {
            UserDefaults.standard.removeObject(forKey: keptKey)
        } else {
            UserDefaults.standard.set(data, forKey: keptKey)
        }
    }

    func kept() -> Data { UserDefaults.standard.data(forKey: keptKey) ?? Data() }

    func start(onDemand: Bool) async throws {
        lock.withLock { stopAsked = false }
        let m = try await TunnelSwitch.saved() ?? NETunnelProviderManager()
        let proto = m.protocolConfiguration as? NETunnelProviderProtocol ?? NETunnelProviderProtocol()
        proto.providerBundleIdentifier = tunnelID
        proto.serverAddress = "Bowel"
        m.protocolConfiguration = proto
        m.localizedDescription = "Bowel"
        try await TunnelSwitch.ready(m, onDemand: onDemand)
        lock.withLock { manager = m }
        try m.connection.startVPNTunnel()
    }

    func stop() async throws {
        lock.withLock { stopAsked = true }
        guard let m = try await TunnelSwitch.saved() else { return }
        lock.withLock { manager = m }
        try await TunnelSwitch.stop(m)
    }

    func remove() async throws {
        lock.withLock { stopAsked = true }
        for m in try await NETunnelProviderManager.loadAllFromPreferences() {
            try await m.removeFromPreferences()
        }
        lock.withLock { manager = nil }
    }

    func status() async throws -> String {
        guard let m = try await loaded() else { return "off" }
        let status = TunnelSwitch.word(m.connection.status)
        if status != "off" { lock.withLock { live = true } }
        return status
    }

    func onStatus(f: @escaping @Sendable (String, String) -> Void) -> any Closer {
        let token = NotificationCenter.default.addObserver(forName: .NEVPNStatusDidChange, object: nil, queue: nil) { [weak self] note in
            guard let self, let session = note.object as? NETunnelProviderSession else { return }
            let status = session.status, word = TunnelSwitch.word(status)
            // Saving the configuration, which start does first, has the system
            // say again that the VPN is off, with the last disconnect's error.
            // Taken for this start's failure it put takeover off, and the
            // tunnel then started on a config without TUN and failed itself,
            // at every try. Off counts once the tunnel was on its way up, or
            // when asked for.
            let (asked, news) = self.lock.withLock {
                let news = word != "off" || self.live || self.stopAsked
                self.live = word != "off"
                return (self.stopAsked, news)
            }
            guard news else { return }
            TunnelSwitch.showChange()
            guard status == .disconnected, !asked else {
                f(word, "")
                return
            }
            session.fetchLastDisconnectError { error in
                f("off", error?.localizedDescription ?? "")
            }
        }
        return NativeCloser { NotificationCenter.default.removeObserver(token) }
    }

    func setWidget(state: String) {
        guard let file = TunnelSwitch.widgetFile else { return }
        do {
            try Data(state.utf8).write(to: file, options: .atomic)
            TunnelSwitch.showChange()
        } catch {
            NSLog("iosvpn: the widgets' state: %@", "\(error)")
        }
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
        let m = try await TunnelSwitch.saved()
        lock.withLock { manager = m }
        return m
    }
}
