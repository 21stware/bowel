import UIKit

/// The app's windows on screen, each over those before it. No bar goes with
/// them on a television: what is pushed or presented fills the screen, and
/// goes as the app takes it away.
final class Navigation {
    static let shared = Navigation()
    private(set) var shown: [HostWindow] = []

    /// The view controller of a window, for native modules.
    func controller(_ w: HostWindow) -> UIViewController { Host.shared.root }

    func show(_ w: HostWindow) {
        let root = Host.shared.root
        shown.removeAll { $0 === w }
        shown.append(w)
        w.frame = root.view.bounds
        root.view.addSubview(w)
        w.reportSize()
        refocus()
    }

    func hide(_ w: HostWindow) {
        guard shown.contains(where: { $0 === w }) else { return }
        shown.removeAll { $0 === w }
        w.removeFromSuperview()
        refocus()
    }

    private func refocus() {
        Host.shared.root.setNeedsFocusUpdate()
        Host.shared.root.updateFocusIfNeeded()
    }
}
