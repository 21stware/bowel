import SwiftUI
import WidgetKit

@main
struct BowelWidgets: WidgetBundle {
    var body: some Widget {
        TakeoverWidget()
        if #available(iOS 18.0, *) {
            TakeoverControl()
        }
    }
}

/// Whether Bowel takes over, with a switch for it, and where the traffic
/// leaves: on the Home Screen, in StandBy and, without the switch, on the
/// Lock Screen.
struct TakeoverWidget: Widget {
    var body: some WidgetConfiguration {
        StaticConfiguration(kind: "com.willingforce.bowel.widget.takeover", provider: Provider()) { entry in
            TakeoverView(entry: entry)
        }
        .configurationDisplayName("Takeover")
        .description("Turns Bowel's VPN on and off, and shows where your traffic leaves.")
        .supportedFamilies([.systemSmall, .systemMedium, .accessoryCircular, .accessoryRectangular, .accessoryInline])
    }

    struct Entry: TimelineEntry {
        let date: Date
        let takeover: Takeover
        let shown: Shown?
    }

    struct Provider: TimelineProvider {
        func placeholder(in context: Context) -> Entry { Entry(date: .now, takeover: .on, shown: nil) }

        func getSnapshot(in context: Context, completion: @escaping @Sendable (Entry) -> Void) {
            Task { completion(await entry()) }
        }

        /// The app and the tunnel say when something changed (showChange). The
        /// half hour is for a tunnel the system ended without a word.
        func getTimeline(in context: Context, completion: @escaping @Sendable (Timeline<Entry>) -> Void) {
            Task {
                var entries = [await entry()]
                if entries[0].takeover == .failed, let until = TunnelSwitch.failedUntil {
                    entries.append(Entry(date: until, takeover: .off, shown: entries[0].shown))
                }
                completion(Timeline(entries: entries, policy: .after(.now + 30 * 60)))
            }
        }

        private func entry() async -> Entry { Entry(date: .now, takeover: await Takeover.now(), shown: Shown.saved()) }
    }
}

struct TakeoverView: View {
    let entry: TakeoverWidget.Entry
    @Environment(\.widgetFamily) private var family
    @Environment(\.widgetRenderingMode) private var rendering
    @Environment(\.colorScheme) private var scheme

    private var on: Bool { entry.takeover.isOn }

    /// The skin's colors, which iOS leaves alone only in full color: a tinted
    /// or clear Home Screen and the Lock Screen draw in one of their own.
    private var paint: Paint {
        guard rendering == .fullColor else { return .plain }
        guard let shown = entry.shown else { return .system }
        return Paint(scheme == .dark ? shown.dark : shown.light)
    }

    var body: some View {
        content.containerBackground(paint.paper, for: .widget)
    }

    @ViewBuilder private var content: some View {
        switch family {
        case .accessoryInline:
            Label { Text(verbatim: on ? entry.shown?.exit.name ?? state : state) } icon: { Image("bowel") }
        case .accessoryCircular:
            ZStack {
                AccessoryWidgetBackground()
                Image("bowel").font(.system(size: 26, weight: .semibold)).opacity(on ? 1 : 0.45).widgetAccentable()
                if on { Circle().strokeBorder(lineWidth: 3).widgetAccentable() }
            }
            .accessibilityElement()
            .accessibilityLabel(Text(verbatim: "Bowel, " + state))
        case .accessoryRectangular:
            VStack(alignment: .leading, spacing: 1) {
                HStack(spacing: 4) {
                    Image("bowel")
                    Text(verbatim: state)
                }
                .font(.headline)
                .widgetAccentable()
                if let shown {
                    HStack(spacing: 4) {
                        if let flag = shown.exit.flag { Flag(country: flag, size: 13) }
                        Text(verbatim: shown.exit.name)
                    }
                    Text(verbatim: under(shown)).foregroundStyle(.secondary)
                } else {
                    Text(verbatim: hint).foregroundStyle(.secondary)
                }
            }
            .lineLimit(1)
            .frame(maxWidth: .infinity, alignment: .leading)
        case .systemMedium:
            HStack(spacing: 16) {
                card
                if let groups = shown?.groups, !groups.isEmpty {
                    Rectangle().fill(paint.ink.opacity(0.1)).frame(width: 1)
                    list(groups)
                }
            }
        default:
            card
        }
    }

    /// The small widget, and the medium one's left half.
    private var card: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .top) {
                Image("bowel").font(.system(size: 24, weight: .semibold)).foregroundStyle(paint.ink).accessibilityHidden(true)
                Spacer(minLength: 8)
                if entry.takeover != .missing {
                    Toggle(isOn: on, intent: TurnTakeover(on: !on)) { Text(verbatim: words("Takeover")) }
                        .toggleStyle(Switch(paint: paint))
                }
            }
            Spacer(minLength: 6)
            Text(verbatim: state).font(.caption.weight(.medium)).foregroundStyle(entry.takeover == .failed ? paint.ink : paint.mute)
            if let shown {
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    if let flag = shown.exit.flag {
                        Flag(country: flag, size: 16)
                            .alignmentGuide(.firstTextBaseline) { $0.height - 1 }
                            .opacity(on ? 1 : 0.5)
                    }
                    Text(verbatim: shown.exit.name)
                        .font(.title3.weight(.semibold))
                        .foregroundStyle(on ? paint.ink : paint.mute)
                        .lineLimit(2)
                        .minimumScaleFactor(0.75)
                }
                .padding(.top, 2)
                Text(verbatim: under(shown)).font(.caption2).foregroundStyle(paint.mute).padding(.top, 3)
            } else {
                Text(verbatim: hint).font(.subheadline.weight(.medium)).foregroundStyle(paint.ink).lineLimit(3).minimumScaleFactor(0.8)
            }
        }
        .lineLimit(1)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    /// The groups, each marked with its color as the app's list marks it.
    private func list(_ groups: [Shown.Group]) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            ForEach(groups, id: \.self) { group in
                Grid(alignment: .leading, horizontalSpacing: 6, verticalSpacing: 2) {
                    GridRow {
                        RoundedRectangle(cornerRadius: 2)
                            .fill(rendering == .fullColor ? (scheme == .dark ? group.dark : group.light).color : paint.mute)
                            .frame(width: 7, height: 7)
                            .gridColumnAlignment(.center)
                        Text(verbatim: group.name).font(.caption2).foregroundStyle(paint.mute)
                    }
                    GridRow {
                        if let flag = group.exit.flag {
                            Flag(country: flag, size: 12).opacity(on ? 1 : 0.5)
                        } else {
                            Color.clear.frame(width: 12, height: 12)
                        }
                        Text(verbatim: group.exit.name).font(.footnote.weight(.medium)).foregroundStyle(on ? paint.ink : paint.mute)
                    }
                }
                .lineLimit(1)
                .frame(maxHeight: .infinity)
                .accessibilityElement(children: .combine)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    /// What there is to say of the exits, which is nothing before the VPN has
    /// been allowed.
    private var shown: Shown? { entry.takeover == .missing ? nil : entry.shown }

    private var state: String {
        switch entry.takeover {
        case .on: words("Taking over")
        case .connecting: words("Turning on…")
        case .off: words("Off")
        case .failed: words("Didn't start")
        case .missing: "Bowel"
        }
    }

    /// The line under the exit: which traffic it is of, or what to do about a
    /// VPN that did not start.
    private func under(_ shown: Shown) -> String {
        entry.takeover == .failed ? words("Try again in Bowel") : shown.title + " · " + shown.mode
    }

    private var hint: String { words(entry.takeover == .missing ? "Open Bowel and take over there once." : "Open Bowel once to show where your traffic leaves.") }

    /// A widget's words are the app's language, which may not be the system's:
    /// the names beside them are.
    private func words(_ key: String) -> String {
        let bundle = (entry.shown?.lang).flatMap { Bundle.main.path(forResource: $0, ofType: "lproj") }.flatMap(Bundle.init(path:))
        return (bundle ?? .main).localizedString(forKey: key, value: nil, table: nil)
    }
}

/// What a widget is drawn with. The accent is the switch's alone, so that it
/// is what stands out.
private struct Paint {
    var paper = Color(uiColor: .systemBackground)
    var ink = Color.primary, mute = Color.secondary
    var accent = Color.primary, off = Color.primary.opacity(0.25)
    /// The knob of a switch that is on. nil cuts it out of the switch: where
    /// iOS draws all in one color, a knob on it would not show.
    var knob: Color?

    /// Before the app has said what its skin is.
    static let system = Paint(knob: Color(uiColor: .systemBackground))
    static let plain = Paint()
}

extension Paint {
    init(_ look: Shown.Look) {
        self.init(paper: look.paper.color, ink: look.ink.color, mute: look.mute.color, accent: look.accent.color, off: look.off.color, knob: look.knob.color)
    }
}

/// The app's round flag of a country (assets/flags, which build-widget.sh
/// puts in as flag-hk), with its hairline, for a white flag on white.
private struct Flag: View {
    let country: String
    let size: CGFloat

    var body: some View {
        if let picture = UIImage(named: "flag-" + country.lowercased()) {
            Group {
                if #available(iOS 18.0, *) {
                    // Else a plain disc where iOS draws all in one color.
                    Image(uiImage: picture).resizable().widgetAccentedRenderingMode(.desaturated)
                } else {
                    Image(uiImage: picture).resizable()
                }
            }
            .frame(width: size, height: size)
            .clipShape(Circle())
            .overlay(Circle().strokeBorder(.primary.opacity(0.12), lineWidth: 0.75))
            .accessibilityHidden(true)
        }
    }
}

/// The app's switch: a pill in the theme color, gray when off.
private struct Switch: ToggleStyle {
    let paint: Paint

    func makeBody(configuration: Configuration) -> some View {
        let on = configuration.isOn
        return ZStack(alignment: on ? .trailing : .leading) {
            Capsule().fill(on ? paint.accent : paint.off)
            Circle()
                .fill(on ? paint.knob ?? .primary : .white)
                .padding(2.5)
                .blendMode(on && paint.knob == nil ? .destinationOut : .normal)
        }
        .compositingGroup()
        .frame(width: 50, height: 30)
        // As large as a finger, out into the widget's margin.
        .padding(8)
        .contentShape(Rectangle())
        .padding(-8)
    }
}
