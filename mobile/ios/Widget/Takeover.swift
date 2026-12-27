import AppIntents
import Foundation
import NetworkExtension
import SwiftUI

/// What the app left for its widgets to show (widgetState in vpn_widget.go).
struct Shown: Decodable {
    /// Where traffic leaves: a node, with its country's code when that is
    /// known, or a word for how one is picked.
    struct Exit: Decodable, Hashable {
        let name: String
        let flag: String?
    }

    /// A route group, with the color that marks it.
    struct Group: Decodable, Hashable {
        let name: String
        let exit: Exit
        let light, dark: Hex
    }

    /// The colors of the user's skin and theme color.
    struct Look: Decodable {
        let paper, ink, mute, accent, off, knob: Hex
    }

    let lang: String
    let onDemand: Bool
    let mode, title: String
    let exit: Exit
    let groups: [Group]?
    let light, dark: Look

    /// nil until the app has run once.
    static func saved() -> Shown? {
        guard let file = TunnelSwitch.widgetFile, let data = try? Data(contentsOf: file) else { return nil }
        return try? JSONDecoder().decode(Shown.self, from: data)
    }
}

/// A color as the app writes it, "#rrggbb".
struct Hex: Decodable, Hashable {
    let color: Color

    init(from decoder: Decoder) throws {
        let text = try decoder.singleValueContainer().decode(String.self)
        let rgb = Int(text.dropFirst(), radix: 16) ?? 0
        color = Color(red: Double(rgb >> 16 & 255) / 255, green: Double(rgb >> 8 & 255) / 255, blue: Double(rgb & 255) / 255)
    }
}

/// Whether Bowel takes the device's traffic over: its VPN, as the system has
/// it now, whether the app runs or not.
enum Takeover {
    case on, connecting, off
    /// Off, because it did not start a moment ago.
    case failed
    /// The user has not allowed the VPN yet, which only the app can ask for.
    case missing

    var isOn: Bool { self == .on || self == .connecting }

    static func now() async -> Takeover {
        #if targetEnvironment(simulator)
            let now: Takeover = Simulated.on ? .on : .off
        #else
            guard let saved = try? await TunnelSwitch.saved() else { return .missing }
            let now = of(saved.connection.status)
        #endif
        return now == .off && TunnelSwitch.failedUntil != nil ? .failed : now
    }

    private static func of(_ status: NEVPNStatus) -> Takeover {
        switch TunnelSwitch.word(status) {
        case "on": .on
        case "connecting": .connecting
        default: .off
        }
    }

    /// Turns takeover on or off and returns once it is, so that what the
    /// system shows next is so. The app follows by itself, now or when it
    /// opens again (app_ios.go). Done twice, it is as done once.
    static func turn(_ on: Bool) async throws {
        TunnelSwitch.setFailed(false)
        do {
            try await set(on)
        } catch {
            // iOS says nothing of an error of Control Center's switch.
            if case TurnError.notAllowed = error {} else { TunnelSwitch.setFailed(true) }
            TunnelSwitch.showChange()
            throw error
        }
        TunnelSwitch.showChange()
    }

    private static func set(_ on: Bool) async throws {
        #if targetEnvironment(simulator)
            Simulated.on = on
        #else
            guard let saved = try await TunnelSwitch.saved() else { throw TurnError.notAllowed }
            if on {
                guard !of(saved.connection.status).isOn else { return }
                try await TunnelSwitch.ready(saved, onDemand: Shown.saved()?.onDemand ?? false)
                try saved.connection.startVPNTunnel()
                try await up(saved.connection)
            } else {
                try await TunnelSwitch.stop(saved)
                for _ in 0..<20 where TunnelSwitch.word(saved.connection.status) != "off" {
                    try await Task.sleep(for: .milliseconds(250))
                }
            }
        #endif
    }

    /// Waits for the tunnel to come up, or to fail: off after it was on its
    /// way. One that takes longer than the system lets a switch take is left
    /// to go on.
    private static func up(_ connection: NEVPNConnection) async throws {
        var began = false
        for _ in 0..<60 {
            switch of(connection.status) {
            case .on: return
            case .connecting: began = true
            default: if began { throw TurnError.failed }
            }
            try await Task.sleep(for: .milliseconds(250))
        }
    }
}

#if targetEnvironment(simulator)
    /// The simulator has no VPN: a switch that only remembers how it was left.
    enum Simulated {
        private static let store = UserDefaults(suiteName: groupID)
        static var on: Bool {
            get { store?.bool(forKey: "simulatedTakeover") ?? false }
            set { store?.set(newValue, forKey: "simulatedTakeover") }
        }
    }
#endif

enum TurnError: Error, CustomLocalizedStringResourceConvertible {
    case notAllowed, failed

    var localizedStringResource: LocalizedStringResource {
        switch self {
        case .notAllowed: "Open Bowel and take over there once, to allow its VPN."
        case .failed: "The VPN did not start. Open Bowel and try again there."
        }
    }
}

/// What the switch in a widget does.
struct TurnTakeover: AppIntent {
    static let title: LocalizedStringResource = "Turn Bowel on or off"
    static let isDiscoverable = false

    @Parameter(title: "On")
    var on: Bool

    init() {}
    init(on: Bool) { self.on = on }

    func perform() async throws -> some IntentResult {
        try await Takeover.turn(on)
        return .result()
    }
}

/// What the switch in Control Center does.
@available(iOS 18.0, *)
struct SetTakeover: SetValueIntent {
    static let title: LocalizedStringResource = "Turn Bowel on or off"
    static let isDiscoverable = false

    @Parameter(title: "On")
    var value: Bool

    func perform() async throws -> some IntentResult {
        try await Takeover.turn(value)
        return .result()
    }
}
