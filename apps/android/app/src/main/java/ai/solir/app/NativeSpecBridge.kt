package ai.solir.app

/**
 * Android NativeModules single-source bridge (INV-03, INV-10).
 * Verified against `packages/native-spec/src/index.ts` by `scripts/check-native-spec.mjs`.
 * Connects WebView requests to AndroidKeyStore + UniFFI (`crates/native-modules` & `crates/pqc-updater`).
 */
interface SolirUniFFIKotlinAdapter {
    fun cachePut(handle: String, bytes: ByteArray)
    fun cacheGet(handle: String): ByteArray?
    fun cacheEvict(handle: String): Boolean
    fun kvSet(key: String, value: String)
    fun kvGet(key: String): String?
    fun kvRemove(key: String): Boolean
    fun linkSend(frame: ByteArray)
    fun trustPublicKey(): String
    fun trustSignApproval(challengeHash: String, nonce: String, grantScope: String): String
}

object NativeSpecBridge {
    val supportedMethods: List<String> = listOf(
        "cache.get",
        "cache.put",
        "cache.evict",
        "storage.getString",
        "storage.setString",
        "storage.remove",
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
    )
}
