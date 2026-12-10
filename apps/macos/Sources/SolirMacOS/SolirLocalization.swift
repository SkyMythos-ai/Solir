import Foundation

/// Lightweight bilingual helper shared across all native macOS SwiftUI views,
/// kept synchronized with `@solir/stave`'s `locale` (`"en"` | `"zh"`).
enum SolirL10n {
    static var systemDefaultLocale: String {
        let preferred = Locale.preferredLanguages.first?.lowercased() ?? ""
        return preferred.hasPrefix("zh") ? "zh" : "en"
    }

    static func isZh(_ locale: String) -> Bool {
        locale.lowercased().hasPrefix("zh")
    }

    static func t(_ locale: String, _ en: String, _ zh: String) -> String {
        isZh(locale) ? zh : en
    }

    static func effortDisplayTitle(_ level: String, isZh: Bool) -> String {
        switch level.lowercased() {
        case "low": return isZh ? "低" : "Low"
        case "medium": return isZh ? "中" : "Medium"
        case "high": return isZh ? "高" : "High"
        case "xhigh": return isZh ? "极高" : "X-High"
        case "max": return isZh ? "最大" : "Max"
        case "ultra": return isZh ? "极限" : "Ultra"
        default: return level
        }
    }

    static func effortTick(_ level: String, isZh: Bool) -> String {
        switch level.lowercased() {
        case "low": return isZh ? "低" : "low"
        case "medium": return isZh ? "中" : "med"
        case "high": return isZh ? "高" : "high"
        case "xhigh": return isZh ? "极高" : "xhigh"
        case "max": return isZh ? "最大" : "max"
        case "ultra": return isZh ? "极限" : "ultra"
        default: return level
        }
    }
}

extension SolirNativeComponentRegistry {
    var isZh: Bool {
        i18n.locale == .zhCN
    }

    func t(_ en: String, _ zh: String) -> String {
        isZh ? zh : en
    }
}
