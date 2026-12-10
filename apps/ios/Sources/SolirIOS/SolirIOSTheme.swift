#if canImport(SwiftUI)
import SwiftUI

/// 1:1 Solir Design Tokens for iOS
/// Light: Warm Beige Paper (#F7F3EC) + Ink Black (#161513)
/// Dark: Codex / Antigravity Monochrome Graphite (#131314) + White (#F4F4F5)
@available(iOS 17.0, *)
public enum SolirIOSTheme {
    public static let vellumPaper = Color(red: 247 / 255, green: 243 / 255, blue: 236 / 255)
    public static let warmCharcoal = Color(red: 19 / 255, green: 19 / 255, blue: 20 / 255)
    public static let lightInk = Color(red: 22 / 255, green: 21 / 255, blue: 19 / 255)
    public static let darkInk = Color(red: 242 / 255, green: 242 / 255, blue: 243 / 255)
    public static let mutedInk = Color(red: 154 / 255, green: 154 / 255, blue: 160 / 255)
    public static let terracotta = Color(red: 22 / 255, green: 21 / 255, blue: 19 / 255)
    public static let terracottaDark = Color(red: 244 / 255, green: 244 / 255, blue: 245 / 255)
    public static let danger = Color(red: 196 / 255, green: 50 / 255, blue: 37 / 255)
    public static let securityDanger = Color(red: 239 / 255, green: 68 / 255, blue: 68 / 255)
}
#endif
