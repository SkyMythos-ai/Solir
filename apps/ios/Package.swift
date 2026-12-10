// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "SolirIOS",
    platforms: [.iOS(.v17)],
    products: [
        .library(name: "SolirIOS", targets: ["SolirIOS"])
    ],
    targets: [
        .target(name: "SolirIOS", path: "Sources/SolirIOS")
    ]
)
