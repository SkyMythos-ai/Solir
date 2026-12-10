import Foundation
import Security

/// Native macOS Keychain secret vault (INV-03).
/// WebView JS can ONLY call write-only `setSecret`/`deleteSecret` and boolean `hasKey`.
/// Plaintext secrets are read strictly inside the Swift host process to hydrate `solird`
/// over the private OS stdin pipe and are NEVER returned to WebView JS.
final class SolirKeychainVault: @unchecked Sendable {
    private let service = "ai.solir.desktop.secrets"
    private let indexKey = "solir.keychain.secretIndex.v1"
    private let lock = NSLock()

    func hasKey(_ key: String) -> Bool {
        let clean = key.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return false }
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: clean,
            kSecMatchLimit as String: kSecMatchLimitOne,
        ]
        return SecItemCopyMatching(query as CFDictionary, nil) == errSecSuccess
    }

    func setSecret(_ key: String, value: String) -> Bool {
        let clean = key.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty, let data = value.data(using: .utf8) else { return false }
        _ = deleteSecretItem(clean)
        let add: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: clean,
            kSecValueData as String: data,
            kSecAttrAccessible as String: kSecAttrAccessibleWhenUnlockedThisDeviceOnly,
        ]
        let ok = SecItemAdd(add as CFDictionary, nil) == errSecSuccess
        if ok {
            recordIndexedKey(clean, present: true)
        }
        return ok
    }

    func deleteSecret(_ key: String) -> Bool {
        let clean = key.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return false }
        let ok = deleteSecretItem(clean)
        recordIndexedKey(clean, present: false)
        return ok
    }

    /// Reads all indexed Keychain secrets strictly inside the trusted Swift host process
    /// so `SolirdSidecarManager` can inject them into `solird` via the private stdin pipe.
    func exportAllForSidecar() -> [String: String] {
        var result: [String: String] = [:]
        for key in loadIndexedKeys() {
            if let val = readSecretInternal(key) {
                result[key] = val
            }
        }
        return result
    }

    private func readSecretInternal(_ key: String) -> String? {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: key,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne,
        ]
        var item: AnyObject?
        guard SecItemCopyMatching(query as CFDictionary, &item) == errSecSuccess,
              let data = item as? Data,
              let str = String(data: data, encoding: .utf8) else {
            return nil
        }
        return str
    }

    private func deleteSecretItem(_ key: String) -> Bool {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: key,
        ]
        let status = SecItemDelete(query as CFDictionary)
        return status == errSecSuccess || status == errSecItemNotFound
    }

    private func loadIndexedKeys() -> [String] {
        lock.lock()
        defer { lock.unlock() }
        return UserDefaults.standard.stringArray(forKey: indexKey) ?? []
    }

    private func recordIndexedKey(_ key: String, present: Bool) {
        lock.lock()
        defer { lock.unlock() }
        var keys = Set(UserDefaults.standard.stringArray(forKey: indexKey) ?? [])
        if present {
            keys.insert(key)
        } else {
            keys.remove(key)
        }
        UserDefaults.standard.set(Array(keys).sorted(), forKey: indexKey)
    }
}
