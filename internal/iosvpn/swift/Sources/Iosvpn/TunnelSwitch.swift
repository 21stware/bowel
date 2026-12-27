import Foundation
import NetworkExtension
#if canImport(WidgetKit)
    import WidgetKit
#endif

/// The App Group the app, its widgets and the tunnel share (their
/// entitlements).
let groupID = "group.com.willingforce.bowel"

/// Turning the tunnel on and off, for the app (Iosvpn.swift) and for its
/// widgets and Control Center's switch (mobile/ios/Widget), which are
/// compiled with this file too: a process of their own, with the app gone or
/// not. Either may have changed the saved configuration since the other read
/// it, so both read it anew each time.
enum TunnelSwitch {
    /// The saved configuration, nil when the user has allowed none yet, which
    /// only the app can ask for.
    static func saved() async throws -> NETunnelProviderManager? {
        try await NETunnelProviderManager.loadAllFromPreferences().first
    }

    /// Saves m as it must be for its tunnel to start (startVPNTunnel). Saving
    /// is what makes iOS ask the user the first time, and starting fails until
    /// m is loaded again. With onDemand (断线后自动接管) iOS connects whenever
    /// there is a network, until stop.
    static func ready(_ m: NETunnelProviderManager, onDemand: Bool) async throws {
        m.isEnabled = true
        m.isOnDemandEnabled = onDemand
        m.onDemandRules = onDemand ? [NEOnDemandRuleConnect()] : nil
        try await m.saveToPreferences()
        try await m.loadFromPreferences()
    }

    /// Stops the tunnel for good: with its on-demand rule still there iOS
    /// would connect it straight back.
    static func stop(_ m: NETunnelProviderManager) async throws {
        if m.isOnDemandEnabled {
            m.isOnDemandEnabled = false
            try await m.saveToPreferences()
        }
        m.connection.stopVPNTunnel()
    }

    static func word(_ s: NEVPNStatus) -> String {
        switch s {
        case .connected: return "on"
        case .connecting, .reasserting: return "connecting"
        case .disconnecting: return "disconnecting"
        default: return "off"
        }
    }

    /// Where the app leaves what the widgets show (vpn_widget.go), nil without
    /// an App Group: a build signed without the entitlement.
    static var widgetFile: URL? {
        FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: groupID)?.appendingPathComponent("widget.json")
    }

    /// There while the VPN's last start failed (failedFile in app_vpncore.go):
    /// the tunnel leaves it, or whoever found that it did not come up.
    private static var failedMark: URL? {
        FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: groupID)?.appendingPathComponent("core/failed")
    }

    /// Until when the widgets say that the VPN did not start, nil when there
    /// is no such thing to say: ten minutes on it is no news.
    static var failedUntil: Date? {
        guard let mark = failedMark, let at = try? FileManager.default.attributesOfItem(atPath: mark.path)[.modificationDate] as? Date else { return nil }
        let until = at + 10 * 60
        return until > .now ? until : nil
    }

    static func setFailed(_ failed: Bool) {
        guard let mark = failedMark else { return }
        try? FileManager.default.removeItem(at: mark)
        if failed { FileManager.default.createFile(atPath: mark.path, contents: nil) }
    }

    /// Has the widgets and Control Center's switch look again. An Apple TV
    /// has neither, nor WidgetKit.
    static func showChange() {
        #if canImport(WidgetKit)
            WidgetCenter.shared.reloadAllTimelines()
            if #available(iOS 18.0, *) { ControlCenter.shared.reloadAllControls() }
        #endif
    }
}
