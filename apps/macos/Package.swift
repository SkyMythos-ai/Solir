// swift-tools-version: 6.2
import PackageDescription

let package = Package(
    name: "SolirMacOS",
    defaultLocalization: "en",
    platforms: [
        .macOS(.v26)
    ],
    products: [
        .executable(
            name: "Solir",
            targets: ["SolirMacOS"]
        )
    ],
    targets: [
        .executableTarget(
            name: "SolirMacOS",
            path: "Sources/SolirMacOS",
            linkerSettings: [
                .unsafeFlags([
                    "-Xlinker", "-platform_version",
                    "-Xlinker", "macos",
                    "-Xlinker", "26.0",
                    "-Xlinker", "27.2",
                ])
            ]
        )
    ]
)
