import Foundation

/// iOS NativeModules single-source bridge (INV-03, INV-10).
/// Strictly device primitives; domain logic & sessions live in desktop `solird` over LAN/Iroh P2P.
public enum SolirIOSNativeSpecBridge {
    public static let supportedMethods: [String] = [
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
    ]
}

/// UniFFI Swift protocol matching `crates/native-modules` (`SolirNativeCore`) and `crates/pqc-updater`.
/// Generated UniFFI Swift bindings (`scripts/generate-uniffi-bindings.sh`) conform directly to this protocol.
public protocol SolirUniFFINativeAdapter: Sendable {
    func cachePut(handle: String, bytes: Data)
    func cacheGet(handle: String) -> Data?
    func cacheEvict(handle: String) -> Bool
    func kvSet(key: String, value: String)
    func kvGet(key: String) -> String?
    func kvRemove(key: String) -> Bool
    func linkSend(frame: Data)
    func trustPublicKey() -> String
    func trustSignApproval(challengeHash: String, nonce: String, grantScope: String) -> String
    func verifyPqcOtaBundle(
        ed25519Pk: Data,
        mlDsa87Pk: Data,
        version: UInt64,
        manifestSeq: UInt64,
        expiresUnix: UInt64,
        payload: Data
    ) -> Bool
}

public struct SolirRemoteHealth: Decodable, Sendable {
    public let status: String
    public let product: String
}

/// Thin HTTP/P2P client talking to local/LAN/Iroh-bridged `solird`.
public actor SolirDaemonClient {
    private let baseURL: URL
    private let session: URLSession
    private var bearerToken: String?

    public init(
        baseURL: URL = URL(string: "http://127.0.0.1:18790")!,
        bearerToken: String? = nil,
        session: URLSession = .shared
    ) {
        self.baseURL = baseURL
        self.bearerToken = bearerToken
        self.session = session
    }

    public func setBearerToken(_ token: String?) {
        self.bearerToken = token
    }

    public func checkHealth() async throws -> SolirRemoteHealth {
        var req = URLRequest(url: baseURL.appendingPathComponent("api/v1/health"))
        if let token = bearerToken, !token.isEmpty {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        let (data, _) = try await session.data(for: req)
        return try JSONDecoder().decode(SolirRemoteHealth.self, from: data)
    }
}
