import AppKit
import Foundation

// MARK: - Responsive Breakpoint Classification (Synced with @solir/native-spec)

public enum ResponsiveLayoutClass: String, Equatable, Sendable {
    case compact // < 768pt: Slide-over drawers for sidebar & workbench
    case medium  // 768pt ..< 1180pt: Adaptive 2-column + overlay workbench
    case wide    // >= 1180pt: Full 3-column floating layout

    public static func classify(width: CGFloat) -> ResponsiveLayoutClass {
        if width < 768 {
            return .compact
        }
        if width < 1180 {
            return .medium
        }
        return .wide
    }
}

// MARK: - Stave NativeModules Single-Source Bridge (INV-03, INV-10)

/// Native macOS Swift device primitives implementing the exact contract declared in
/// `packages/native-spec/src/index.ts`. Zero domain RPCs live here.
public enum StaveNativeSpecBridge {
    public static let supportedMethods: [String] = [
        "cache.get",
        "cache.put",
        "cache.evict",
        "storage.getString",
        "storage.setString",
        "storage.remove",
        "file.pickDirectory",
        "file.openInHost",
        "computerUse.status",
        "computerUse.setEnabled",
        "computerUse.requestPermissions",
        "secureStorage.hasKey",
        "secureStorage.setSecret",
        "secureStorage.deleteSecret",
        "hostUI.setColorScheme",
        "hostUI.copyToClipboard",
        "hostUI.notify",
        "link.send",
        "link.onFrame",
        "trust.publicKey",
        "trust.authorize",
    ]

    public static func supportsNativeLiquidGlass() -> Bool {
        if #available(macOS 26.0, *) {
            return !NSWorkspace.shared.accessibilityDisplayShouldReduceTransparency
        }
        return false
    }
}

// MARK: - Single-Source 1:1 Component Parity Registry (Swift side)

/// Checked at CI time against `packages/native-spec/src/component-parity.ts`
/// by `scripts/check-native-spec.mjs`.
public enum NativeComponentParity {
    public static let mappedComponentIDs: [String] = [
        "workspace-shell",
        "liquid-glass-surface",
        "top-glass-bar",
        "floating-sidebar",
        "stream-canvas",
        "composer-dock",
        "workbench-panel",
        "side-chat-drawer",
        "spotlight-command",
        "approval-security-modal",
    ]
}
