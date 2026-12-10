import Foundation
import Observation

/// Unified NativeModules.storage interface (INV-03, INV-10).
/// Backed by `crates/native-modules` pure-Rust `redb` ACID L2 KV via UniFFI when linked,
/// or an atomic file-backed store under `~/.solir/meta/` during pure SwiftPM dev builds.
public protocol SolirStorageModule: Sendable {
    func getString(_ key: String) -> String?
    func setString(_ key: String, value: String)
    func remove(_ key: String)
}

/// Atomic file-backed StorageModule fallback when UniFFI `libnative_modules` is not dynamically linked.
public final class SolirLocalFileStorageModule: SolirStorageModule, @unchecked Sendable {
    private let lock = NSLock()
    private let fileURL: URL
    private var cache: [String: String]

    public init() {
        let base = FileManager.default.homeDirectoryForCurrentUser
            .appendingPathComponent(".solir/meta", isDirectory: true)
        self.fileURL = base.appendingPathComponent("storage-l2.json")
        if let data = try? Data(contentsOf: fileURL),
           let decoded = try? JSONDecoder().decode([String: String].self, from: data) {
            self.cache = decoded
        } else {
            self.cache = [:]
        }
    }

    public func getString(_ key: String) -> String? {
        lock.lock()
        defer { lock.unlock() }
        return cache[key]
    }

    public func setString(_ key: String, value: String) {
        lock.lock()
        cache[key] = value
        let snapshot = cache
        lock.unlock()
        persist(snapshot)
    }

    public func remove(_ key: String) {
        lock.lock()
        cache.removeValue(forKey: key)
        let snapshot = cache
        lock.unlock()
        persist(snapshot)
    }

    private func persist(_ snapshot: [String: String]) {
        let dir = fileURL.deletingLastPathComponent()
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        guard let data = try? JSONEncoder().encode(snapshot) else { return }
        try? data.write(to: fileURL, options: .atomic)
    }
}

/// Canonical supported locale parsed once at the L0 boundary.
public enum SolirLocale: String, Codable, Equatable, Sendable {
    case enUS = "en-US"
    case zhCN = "zh-CN"

    public static func normalize(_ raw: String) -> SolirLocale {
        SolirBundledI18n.normalizeLocale(raw) == "zh-CN" ? .zhCN : .enUS
    }

    public static func parseSaved(_ raw: String?) -> SolirLocale? {
        guard let raw else { return nil }
        return SolirLocale(rawValue: raw)
    }

    var bundledTable: ValidatedI18nStringTable {
        switch self {
        case .enUS:
            return ValidatedI18nStringTable(trustedEntries: SolirBundledI18n.enUS)
        case .zhCN:
            return ValidatedI18nStringTable(trustedEntries: SolirBundledI18n.zhCN)
        }
    }
}

public enum SolirLocalePreference: Equatable, Sendable {
    case system
    case explicit(SolirLocale)

    static func parse(_ raw: String) -> SolirLocalePreference {
        if raw == "system" {
            return .system
        }
        return .explicit(SolirLocale.normalize(raw))
    }
}

/// String table guaranteed at L0 construction to hold at least `SolirBundledI18n.keyCount` non-empty entries.
public struct ValidatedI18nStringTable: Equatable, Sendable {
    let entries: [String]

    init?(_ strings: [String]) {
        guard strings.count >= SolirBundledI18n.keyCount,
              strings.allSatisfy({ !$0.isEmpty }) else {
            return nil
        }
        self.entries = strings
    }

    fileprivate init(trustedEntries: [String]) {
        self.entries = trustedEntries
    }

    subscript(_ key: SolirTextKey) -> String {
        entries[key.rawValue]
    }
}

/// Strongly typed `i18n.sync` packet parsed once at the L0 `solirBridge` boundary.
public struct SolirI18nSyncPacket: Equatable, Sendable {
    public let locale: SolirLocale
    public let preference: SolirLocalePreference?
    public let prefSeq: Int
    public let otaEpoch: Int?
    public let manifestSeq: Int
    public let schemaPrefixHash: String
    public let revision: String
    public let strings: ValidatedI18nStringTable?

    public static func parse(_ body: [String: Any]) -> SolirI18nSyncPacket? {
        guard let rawLocale = body["locale"] as? String else { return nil }
        let locale = SolirLocale.normalize(rawLocale)
        let preference = (body["preference"] as? String).map(SolirLocalePreference.parse)
        let prefSeq = (body["prefSeq"] as? Int) ?? 0
        let otaEpoch = body["otaEpoch"] as? Int
        let manifestSeq = (body["manifestSeq"] as? Int) ?? SolirBundledI18n.bundledSeq
        let schemaPrefixHash = (body["schemaPrefixHash"] as? String) ?? ""
        let revision = (body["revision"] as? String) ?? SolirBundledI18n.revision
        let strings = (body["strings"] as? [String]).flatMap(ValidatedI18nStringTable.init)
        return SolirI18nSyncPacket(
            locale: locale,
            preference: preference,
            prefSeq: prefSeq,
            otaEpoch: otaEpoch,
            manifestSeq: manifestSeq,
            schemaPrefixHash: schemaPrefixHash,
            revision: revision,
            strings: strings
        )
    }
}

private struct PersistedI18nOverlay: Codable {
    let epoch: Int
    let manifestSeq: Int
    let locale: String
    let schemaPrefixHash: String
    let revision: String
    let strings: [String]
}

private struct ValidatedI18nOverlay: Sendable {
    let epoch: Int
    let manifestSeq: Int
    let locale: SolirLocale
    let schemaPrefixHash: String
    let revision: String
    let table: ValidatedI18nStringTable

    static func parsePersisted(_ raw: String, activeOtaEpoch: Int) -> ValidatedI18nOverlay? {
        guard let data = raw.data(using: .utf8),
              let ov = try? JSONDecoder().decode(PersistedI18nOverlay.self, from: data),
              ov.schemaPrefixHash == SolirBundledI18n.schemaHash,
              ov.epoch == activeOtaEpoch,
              ov.manifestSeq > SolirBundledI18n.bundledSeq,
              let table = ValidatedI18nStringTable(ov.strings) else {
            return nil
        }
        return ValidatedI18nOverlay(
            epoch: ov.epoch,
            manifestSeq: ov.manifestSeq,
            locale: SolirLocale.normalize(ov.locale),
            schemaPrefixHash: ov.schemaPrefixHash,
            revision: ov.revision,
            table: table
        )
    }

    static func fromSync(
        _ packet: SolirI18nSyncPacket,
        epoch: Int,
        targetLocale: SolirLocale
    ) -> ValidatedI18nOverlay? {
        guard packet.locale == targetLocale,
              packet.schemaPrefixHash == SolirBundledI18n.schemaHash,
              packet.manifestSeq > SolirBundledI18n.bundledSeq,
              let table = packet.strings else {
            return nil
        }
        return ValidatedI18nOverlay(
            epoch: epoch,
            manifestSeq: packet.manifestSeq,
            locale: targetLocale,
            schemaPrefixHash: packet.schemaPrefixHash,
            revision: packet.revision,
            table: table
        )
    }

    func toPersisted() -> PersistedI18nOverlay {
        PersistedI18nOverlay(
            epoch: epoch,
            manifestSeq: manifestSeq,
            locale: locale.rawValue,
            schemaPrefixHash: schemaPrefixHash,
            revision: revision,
            strings: table.entries
        )
    }
}

/// Runtime i18n Store implementing the TLA+/TLC & Lean 4 verified protocol:
/// - 0ms first-install cold start via compiled `SolirBundledI18n` flat arrays
/// - O(1) contiguous array indexing via `SolirTextKey.rawValue`
/// - Orthogonal `(prefSeq, otaEpoch)` admission with anti-mixed-language & stale-KV guards
/// - Unified `SolirStorageModule` persistence (`solir.i18n.preference`, `solir.i18n.ota_overlay`)
@MainActor
@Observable
public final class SolirI18nStore {
    private static let prefStorageKey = "solir.i18n.preference"
    private static let overlayStorageKey = "solir.i18n.ota_overlay"

    private let storage: any SolirStorageModule
    public private(set) var locale: SolirLocale
    public private(set) var prefSeq: Int = 0
    public private(set) var otaEpoch: Int = 1
    public private(set) var revision: String
    private var activeTable: ValidatedI18nStringTable
    private var activeOverlay: ValidatedI18nOverlay?

    public init(storage: any SolirStorageModule = SolirLocalFileStorageModule(), activeOtaEpoch: Int = 1) {
        self.storage = storage
        self.otaEpoch = activeOtaEpoch

        let osLocale = SolirLocale.normalize(Locale.preferredLanguages.first ?? "en-US")
        let initialLocale = SolirLocale.parseSaved(storage.getString(Self.prefStorageKey)) ?? osLocale

        // Lean 4 Theorem 3 & 4: Hydrate overlay ONLY if strictly newer than bundledSeq,
        // matching current otaEpoch and schemaHash, with valid full length.
        if let raw = storage.getString(Self.overlayStorageKey) {
            if let ov = ValidatedI18nOverlay.parsePersisted(raw, activeOtaEpoch: activeOtaEpoch) {
                self.locale = ov.locale
                self.revision = ov.revision
                self.activeTable = ov.table
                self.activeOverlay = ov
                return
            }
            storage.remove(Self.overlayStorageKey)
        }

        self.locale = initialLocale
        self.revision = SolirBundledI18n.revision
        self.activeTable = initialLocale.bundledTable
        self.activeOverlay = nil
    }

    public var cachedMetaJSON: String {
        let obj: [String: Any] = [
            "locale": locale.rawValue,
            "prefSeq": prefSeq,
            "otaEpoch": otaEpoch,
            "bundledSeq": SolirBundledI18n.bundledSeq,
            "bundledKeyCount": SolirBundledI18n.keyCount,
            "bundledSchemaHash": SolirBundledI18n.schemaHash,
            "revision": revision,
        ]
        guard let data = try? JSONSerialization.data(withJSONObject: obj),
              let json = String(data: data, encoding: .utf8) else {
            return "{}"
        }
        return json
    }

    /// O(1) contiguous array lookup with lightweight `{{param}}` interpolation.
    public func t(_ key: SolirTextKey, _ params: [String: String] = [:]) -> String {
        var out = activeTable[key]
        if !params.isEmpty {
            for (k, v) in params {
                out = out.replacingOccurrences(of: "{{\(k)}}", with: v)
            }
        }
        return out
    }

    public func tCount(one: SolirTextKey, other: SolirTextKey, count: Int) -> String {
        let key = (count == 1 && locale == .enUS) ? one : other
        return t(key, ["count": String(count)])
    }

    /// Lean 4 Theorem 5, 6, 7: Orthogonal `(prefSeq, otaEpoch)` admission with anti-poisoning guard.
    /// Receives an already-parsed `SolirI18nSyncPacket` from the L0 `solirBridge` boundary.
    public func applySync(_ packet: SolirI18nSyncPacket) {
        let pktEpoch = packet.otaEpoch ?? otaEpoch
        let acceptLocale = packet.prefSeq >= prefSeq
        let acceptEpoch = pktEpoch >= otaEpoch
        guard acceptLocale || acceptEpoch else { return }

        let nextLocale = acceptLocale ? packet.locale : locale
        if acceptLocale {
            locale = nextLocale
            prefSeq = packet.prefSeq
            if let pref = packet.preference {
                switch pref {
                case .system:
                    storage.remove(Self.prefStorageKey)
                case .explicit:
                    storage.setString(Self.prefStorageKey, value: nextLocale.rawValue)
                }
            }
        }

        if acceptEpoch {
            otaEpoch = pktEpoch
            if let ov = ValidatedI18nOverlay.fromSync(packet, epoch: pktEpoch, targetLocale: nextLocale) {
                activeOverlay = ov
                activeTable = ov.table
                revision = ov.revision
                if let encoded = try? JSONEncoder().encode(ov.toPersisted()),
                   let str = String(data: encoded, encoding: .utf8) {
                    storage.setString(Self.overlayStorageKey, value: str)
                }
            } else {
                resetToBundled(nextLocale)
            }
            return
        }

        if let ov = activeOverlay, ov.locale == nextLocale {
            activeTable = ov.table
        } else {
            resetToBundled(nextLocale)
        }
    }

    private func resetToBundled(_ targetLocale: SolirLocale) {
        activeOverlay = nil
        activeTable = targetLocale.bundledTable
        revision = SolirBundledI18n.revision
        storage.remove(Self.overlayStorageKey)
    }
}
