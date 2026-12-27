// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Iosbars",
    platforms: [.iOS(.v17)],
    products: [.library(name: "Iosbars", type: .dynamic, targets: ["Iosbars"])],
    dependencies: [],
    targets: [
        .target(name: "Iosbars"),
    ],
    swiftLanguageModes: [.v5]
)
