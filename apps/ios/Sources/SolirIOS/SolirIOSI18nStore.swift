#if canImport(SwiftUI)
import Foundation
import Observation

private struct IOSPersistedI18nOverlay: Codable {
    let epoch: Int
    let manifestSeq: Int
    let locale: String
    let schemaPrefixHash: String
    let revision: String
    let strings: [String]
}

/// iOS Runtime i18n Store backed by unified `SolirUniFFINativeAdapter` (`crates/native-modules` redb ACID L2)
/// and compiled `SolirBundledI18n` flat arrays (0ms first-install cold start, O(1) lookup).
@available(iOS 17.0, *)
@MainActor
@Observable
public final class SolirIOSI18nStore {
    private static let prefKey = "solir.i18n.preference"
    private static let overlayKey = "solir.i18n.ota_overlay"

    private let uniffi: SolirUniFFINativeAdapter?
    public private(set) var locale: String
    public private(set) var prefSeq: Int = 0
    public private(set) var otaEpoch: Int = 1
    public private(set) var revision: String
    private var activeTable: [String]
    private var activeOverlay: IOSPersistedI18nOverlay?

    public init(uniffiAdapter: SolirUniFFINativeAdapter? = nil, activeOtaEpoch: Int = 1) {
        self.uniffi = uniffiAdapter
        self.otaEpoch = activeOtaEpoch

        let osLocale = SolirBundledI18n.normalizeLocale(Locale.preferredLanguages.first ?? "en-US")
        let savedPref = uniffiAdapter?.kvGet(key: Self.prefKey)
        let initialLocale = (savedPref == "en-US" || savedPref == "zh-CN") ? savedPref! : osLocale

        if let raw = uniffiAdapter?.kvGet(key: Self.overlayKey),
           let data = raw.data(using: .utf8),
           let ov = try? JSONDecoder().decode(IOSPersistedI18nOverlay.self, from: data),
           ov.schemaPrefixHash == SolirBundledI18n.schemaHash,
           ov.strings.count >= SolirBundledI18n.keyCount,
           ov.epoch == activeOtaEpoch,
           ov.manifestSeq > SolirBundledI18n.bundledSeq,
           ov.strings.allSatisfy({ !$0.isEmpty }) {
            self.locale = SolirBundledI18n.normalizeLocale(ov.locale)
            self.revision = ov.revision
            self.activeTable = ov.strings
            self.activeOverlay = ov
        } else {
            _ = uniffiAdapter?.kvRemove(key: Self.overlayKey)
            self.locale = initialLocale
            self.revision = SolirBundledI18n.revision
            self.activeTable = SolirBundledI18n.table(for: initialLocale)
            self.activeOverlay = nil
        }
    }

    public func t(_ key: SolirTextKey, _ params: [String: String] = [:]) -> String {
        let idx = key.rawValue
        var out = idx < activeTable.count ? activeTable[idx] : SolirBundledI18n.enUS[idx]
        for (k, v) in params {
            out = out.replacingOccurrences(of: "{{\(k)}}", with: v)
        }
        return out
    }

    public func applySyncMessage(_ body: [String: Any]) {
        guard let rawLocale = body["locale"] as? String else { return }
        let pktLocale = SolirBundledI18n.normalizeLocale(rawLocale)
        let pktPrefSeq = (body["prefSeq"] as? Int) ?? 0
        let pktEpoch = (body["otaEpoch"] as? Int) ?? otaEpoch
        let pktManifestSeq = (body["manifestSeq"] as? Int) ?? SolirBundledI18n.bundledSeq
        let pktSchemaHash = (body["schemaPrefixHash"] as? String) ?? ""
        let pktRevision = (body["revision"] as? String) ?? SolirBundledI18n.revision
        let pktStrings = body["strings"] as? [String]

        let acceptLocale = pktPrefSeq >= prefSeq
        let acceptEpoch = pktEpoch >= otaEpoch
        guard acceptLocale || acceptEpoch else { return }

        let nextLocale = acceptLocale ? pktLocale : locale
        if acceptLocale {
            locale = nextLocale
            prefSeq = pktPrefSeq
            if let pref = body["preference"] as? String {
                if pref == "system" {
                    _ = uniffi?.kvRemove(key: Self.prefKey)
                } else {
                    uniffi?.kvSet(key: Self.prefKey, value: nextLocale)
                }
            }
        }

        if acceptEpoch {
            otaEpoch = pktEpoch
            let canOverlay =
                pktLocale == nextLocale
                && pktSchemaHash == SolirBundledI18n.schemaHash
                && pktManifestSeq > SolirBundledI18n.bundledSeq
                && (pktStrings?.count ?? 0) >= SolirBundledI18n.keyCount
                && (pktStrings?.allSatisfy { !$0.isEmpty } ?? false)
            if canOverlay, let strings = pktStrings {
                let ov = IOSPersistedI18nOverlay(
                    epoch: pktEpoch,
                    manifestSeq: pktManifestSeq,
                    locale: nextLocale,
                    schemaPrefixHash: pktSchemaHash,
                    revision: pktRevision,
                    strings: strings
                )
                activeOverlay = ov
                activeTable = strings
                revision = pktRevision
                if let encoded = try? JSONEncoder().encode(ov),
                   let str = String(data: encoded, encoding: .utf8) {
                    uniffi?.kvSet(key: Self.overlayKey, value: str)
                }
            } else {
                activeOverlay = nil
                activeTable = SolirBundledI18n.table(for: nextLocale)
                revision = SolirBundledI18n.revision
                _ = uniffi?.kvRemove(key: Self.overlayKey)
            }
        } else if activeOverlay?.locale != nextLocale {
            activeOverlay = nil
            activeTable = SolirBundledI18n.table(for: nextLocale)
            revision = SolirBundledI18n.revision
            _ = uniffi?.kvRemove(key: Self.overlayKey)
        }
    }
}
#endif
