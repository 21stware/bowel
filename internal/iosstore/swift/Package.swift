// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Iosstore",
    platforms: [.iOS(.v17), .tvOS(.v17)],
    products: [.library(name: "Iosstore", type: .dynamic, targets: ["Iosstore"])],
    dependencies: [],
    targets: [
        .target(name: "Iosstore"),
    ],
    swiftLanguageModes: [.v5]
)
