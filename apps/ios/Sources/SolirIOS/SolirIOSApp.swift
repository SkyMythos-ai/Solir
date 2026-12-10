#if canImport(SwiftUI) && canImport(WebKit)
import SwiftUI
import WebKit

/// Research Blueprint §2.2, §4.3, §5.3 & §6.3:
/// iOS Thin Native Shell = SwiftUI Native Chrome (NavigationStack, iOS 26+ Liquid Glass `.glassEffect()`,
/// FaceID + Keychain, Haptics, Layer 2 INV-09 High-Contrast Approval Sheet)
/// + WKWebView hosting the single shared React 19 + `@solir/stave` canvas via
/// `WKURLSchemeHandler (solir://)` and `WKScriptMessageHandler (solirNativeBridge)`.
@available(iOS 17.0, *)
public final class SolirSchemeHandler: NSObject, WKURLSchemeHandler {
    private var handleCache: [String: Data] = [:]
    private let uniffiAdapter: SolirUniFFINativeAdapter?

    public init(uniffiAdapter: SolirUniFFINativeAdapter? = nil) {
        self.uniffiAdapter = uniffiAdapter
    }

    public func putHandle(_ uri: String, data: Data) {
        handleCache[uri] = data
        uniffiAdapter?.cachePut(handle: uri, bytes: data)
    }

    public func webView(_ webView: WKWebView, start urlSchemeTask: WKURLSchemeTask) {
        guard let url = urlSchemeTask.request.url else {
            urlSchemeTask.didFailWithError(URLError(.badURL))
            return
        }
        let uri = url.absoluteString
        let data: Data
        let mime: String
        if uri.hasPrefix("solir://health") {
            data = Data(#"{"status":"ok","product":"Solir","host":"ios-wkwebview","biometrics":true}"#.utf8)
            mime = "application/json"
        } else if let cached = handleCache[uri] ?? uniffiAdapter?.cacheGet(handle: uri) {
            data = cached
            mime = "application/octet-stream"
        } else {
            data = Data(#"{"error":"solir handle not found"}"#.utf8)
            mime = "application/json"
        }
        let resp = URLResponse(
            url: url,
            mimeType: mime,
            expectedContentLength: data.count,
            textEncodingName: "utf-8"
        )
        urlSchemeTask.didReceive(resp)
        urlSchemeTask.didReceive(data)
        urlSchemeTask.didFinish()
    }

    public func webView(_ webView: WKWebView, stop urlSchemeTask: WKURLSchemeTask) {}
}

@available(iOS 17.0, *)
public struct SolirPendingApproval: Identifiable, Sendable {
    public let id: String
    public let summary: String
    public let impactScope: String
}

@available(iOS 17.0, *)
public struct SolirStaveWebCanvas: UIViewRepresentable {
    public let daemonURL: URL
    public let uniffiAdapter: SolirUniFFINativeAdapter?
    public let i18n: SolirIOSI18nStore
    public let onApprovalRequested: (SolirPendingApproval) -> Void
    public let onWebViewReady: (WKWebView) -> Void

    public init(
        daemonURL: URL,
        uniffiAdapter: SolirUniFFINativeAdapter? = nil,
        i18n: SolirIOSI18nStore,
        onApprovalRequested: @escaping (SolirPendingApproval) -> Void,
        onWebViewReady: @escaping (WKWebView) -> Void = { _ in }
    ) {
        self.daemonURL = daemonURL
        self.uniffiAdapter = uniffiAdapter
        self.i18n = i18n
        self.onApprovalRequested = onApprovalRequested
        self.onWebViewReady = onWebViewReady
    }

    public func makeCoordinator() -> Coordinator {
        Coordinator(
            uniffiAdapter: uniffiAdapter,
            i18n: i18n,
            onApprovalRequested: onApprovalRequested
        )
    }

    public func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.setURLSchemeHandler(context.coordinator.schemeHandler, forURLScheme: "solir")
        config.userContentController.add(context.coordinator, name: "solirNativeBridge")
        config.userContentController.add(context.coordinator, name: "solirComponentBridge")

        let inject = WKUserScript(
            source: "window.solirDaemonUrl = \(String(reflecting: daemonURL.absoluteString)); window.solirHost = 'ios-wkwebview'; window.solirBiometricGate = true;",
            injectionTime: .atDocumentStart,
            forMainFrameOnly: true
        )
        config.userContentController.addUserScript(inject)

        let webView = WKWebView(frame: .zero, configuration: config)
        webView.isOpaque = false
        webView.backgroundColor = .clear
        webView.allowsBackForwardNavigationGestures = true
        webView.load(URLRequest(url: daemonURL))
        DispatchQueue.main.async {
            onWebViewReady(webView)
        }
        return webView
    }

    public func updateUIView(_ uiView: WKWebView, context: Context) {}

    public final class Coordinator: NSObject, WKScriptMessageHandler {
        let schemeHandler: SolirSchemeHandler
        let keychain = SolirKeychainVault()
        let i18n: SolirIOSI18nStore
        let onApprovalRequested: (SolirPendingApproval) -> Void

        init(
            uniffiAdapter: SolirUniFFINativeAdapter?,
            i18n: SolirIOSI18nStore,
            onApprovalRequested: @escaping (SolirPendingApproval) -> Void
        ) {
            self.schemeHandler = SolirSchemeHandler(uniffiAdapter: uniffiAdapter)
            self.i18n = i18n
            self.onApprovalRequested = onApprovalRequested
        }

        public func userContentController(
            _ userContentController: WKUserContentController,
            didReceive message: WKScriptMessage
        ) {
            guard let body = message.body as? [String: Any] else { return }
            if message.name == "solirComponentBridge",
               (body["op"] as? String) == "i18n.sync" {
                Task { @MainActor in
                    self.i18n.applySyncMessage(body)
                }
                return
            }
            guard message.name == "solirNativeBridge",
                  let kind = body["kind"] as? String else { return }

            switch kind {
            case "ui.securityModal":
                if let approvalId = body["approvalId"] as? String {
                    let rawSummary = body["summary"] as? String
                    let rawScope = body["impactScope"] as? String
                    Task { @MainActor in
                        let summary = rawSummary ?? self.i18n.t(.approvalDefaultSummary)
                        let scope = rawScope ?? self.i18n.t(.approvalDefaultScope)
                        self.onApprovalRequested(
                            SolirPendingApproval(id: approvalId, summary: summary, impactScope: scope)
                        )
                    }
                }
            case "native.haptic":
                let style = (body["style"] as? String) ?? "light"
                Task { @MainActor in SolirHaptics.trigger(style) }
            case "secureStorage.setSecret":
                if let key = body["key"] as? String, let val = body["value"] as? String {
                    _ = keychain.setSecret(key, value: val)
                }
            case "secureStorage.deleteSecret":
                if let key = body["key"] as? String {
                    _ = keychain.deleteSecret(key)
                }
            default:
                break
            }
        }
    }
}

/// Applies native iOS 26+ Liquid Glass (`.glassEffect()`) with graceful `.ultraThinMaterial` fallback.
@available(iOS 17.0, *)
private struct SolirNativeGlassChromeModifier: ViewModifier {
    func body(content: Content) -> some View {
        #if swift(>=6.2)
        if #available(iOS 26.0, *) {
            content.glassEffect()
        } else {
            content.background(.ultraThinMaterial, in: Capsule())
        }
        #else
        content.background(.ultraThinMaterial, in: Capsule())
        #endif
    }
}

@available(iOS 17.0, *)
public struct SolirIOSRootView: View {
    public let daemonURL: URL
    public let uniffiAdapter: SolirUniFFINativeAdapter?
    @State private var i18n: SolirIOSI18nStore
    @State private var pendingApproval: SolirPendingApproval? = nil
    @State private var webViewRef: WKWebView? = nil
    @State private var authErrorText: String? = nil
    @Environment(\.colorScheme) private var colorScheme

    public init(
        daemonURL: URL = URL(string: "http://127.0.0.1:18790")!,
        uniffiAdapter: SolirUniFFINativeAdapter? = nil
    ) {
        self.daemonURL = daemonURL
        self.uniffiAdapter = uniffiAdapter
        self._i18n = State(initialValue: SolirIOSI18nStore(uniffiAdapter: uniffiAdapter))
    }

    private var canvasColor: Color {
        colorScheme == .dark ? SolirIOSTheme.warmCharcoal : SolirIOSTheme.vellumPaper
    }

    private var inkColor: Color {
        colorScheme == .dark ? SolirIOSTheme.darkInk : SolirIOSTheme.lightInk
    }

    private var accentColor: Color {
        colorScheme == .dark ? SolirIOSTheme.terracottaDark : SolirIOSTheme.terracotta
    }

    private func notifyWebViewApprovalDecision(approvalId: String, decision: String) {
        let script = """
        window.dispatchEvent(new CustomEvent('solir:approval-decided', {
          detail: { approvalId: \(String(reflecting: approvalId)), decision: \(String(reflecting: decision)), biometricVerified: true }
        }));
        """
        webViewRef?.evaluateJavaScript(script, completionHandler: nil)
    }

    public var body: some View {
        NavigationStack {
            ZStack(alignment: .top) {
                SolirStaveWebCanvas(
                    daemonURL: daemonURL,
                    uniffiAdapter: uniffiAdapter,
                    i18n: i18n,
                    onApprovalRequested: { approval in
                        pendingApproval = approval
                    },
                    onWebViewReady: { wv in
                        webViewRef = wv
                    }
                )
                .background(canvasColor.ignoresSafeArea())
                .ignoresSafeArea(.keyboard, edges: .bottom)
            }
            .navigationTitle("Solir")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Text("Iroh P2P")
                        .font(.system(size: 11, weight: .semibold, design: .default))
                        .padding(.horizontal, 10)
                        .padding(.vertical, 4)
                        .modifier(SolirNativeGlassChromeModifier())
                }
            }
        }
        .sheet(item: $pendingApproval) { approval in
            // Layer 2 Native SecuritySurface (INV-09): strictly opaque, high-contrast, FaceID-gated.
            VStack(alignment: .leading, spacing: 16) {
                Text(i18n.t(.approvalTitle))
                    .font(.system(size: 18, weight: .semibold, design: .default))
                    .foregroundStyle(SolirIOSTheme.securityDanger)
                Text(approval.summary)
                    .font(.system(size: 15, weight: .medium, design: .default))
                    .foregroundStyle(inkColor)
                Text("\(i18n.t(.approvalApprovalIdLabel)): \(approval.id)\n\(i18n.t(.approvalImpactScopeLabel)): \(approval.impactScope)\n\(i18n.t(.approvalDescription))")
                    .font(.system(size: 13, design: .default))
                    .foregroundStyle(SolirIOSTheme.mutedInk)

                if let err = authErrorText {
                    Text(err)
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(SolirIOSTheme.securityDanger)
                }

                Spacer()

                HStack(spacing: 12) {
                    Button(i18n.t(.approvalRejectButton), role: .destructive) {
                        SolirHaptics.trigger("warning")
                        notifyWebViewApprovalDecision(approvalId: approval.id, decision: "rejected")
                        pendingApproval = nil
                    }
                    .buttonStyle(.bordered)

                    Button(i18n.t(.approvalFaceIdApprove)) {
                        Task {
                            let ok = await SolirBiometricGate.authenticate(
                                reason: i18n.t(.approvalBiometricReason, ["id": approval.id])
                            )
                            await MainActor.run {
                                if ok {
                                    SolirHaptics.trigger("success")
                                    notifyWebViewApprovalDecision(approvalId: approval.id, decision: "approved")
                                    authErrorText = nil
                                    pendingApproval = nil
                                } else {
                                    SolirHaptics.trigger("warning")
                                    authErrorText = i18n.t(.approvalBiometricFailed)
                                }
                            }
                        }
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(accentColor)
                }
            }
            .padding(22)
            .background(canvasColor.ignoresSafeArea())
            .presentationDetents([.medium])
        }
    }
}
#endif
