import AppKit
import Observation
import SwiftUI
import WebKit

struct SolirBrowserTab: Identifiable, Equatable {
    let id: UUID
    var title: String
    var url: String
}

/// Manages multi-tab `WKWebView` instances and navigation state for the docked Workbench Browser.
@MainActor
@Observable
final class SolirBrowserSession {
    var tabs: [SolirBrowserTab] = []
    var activeTabID: UUID? = nil
    var canGoBack = false
    var canGoForward = false
    var isLoading = false
    var estimatedProgress: Double = 0
    var currentURL = ""
    var loadError: String? = nil
    var autoFitEnabled = true
    var currentZoom: Double = 1.0
    var mobileMode = false

    private var webViews: [UUID: WKWebView] = [:]
    private var delegates: [UUID: BrowserTabDelegate] = [:]
    private var observers: [UUID: [NSKeyValueObservation]] = [:]
    private var naturalContentWidths: [UUID: CGFloat] = [:]
    private var lastViewportWidth: CGFloat = 0
    private var resizeMeasureTask: Task<Void, Never>?

    private static let mobileUserAgent =
        "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1"

    init() {}

    var activeTab: SolirBrowserTab? {
        guard let activeTabID else { return tabs.first }
        return tabs.first(where: { $0.id == activeTabID }) ?? tabs.first
    }

    func tab(for id: UUID) -> SolirBrowserTab? {
        tabs.first(where: { $0.id == id })
    }

    static func looksLikeURL(_ raw: String) -> Bool {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, !trimmed.contains(" ") else { return false }
        let lower = trimmed.lowercased()
        if lower.hasPrefix("http://") || lower.hasPrefix("https://") { return true }
        if lower == "localhost" || lower.hasPrefix("localhost:") || lower.hasPrefix("localhost/") {
            return true
        }
        if lower.hasPrefix("127.0.0.1") || lower.hasPrefix("0.0.0.0") { return true }
        if let dot = trimmed.firstIndex(of: "."), dot > trimmed.startIndex {
            let afterDot = trimmed[trimmed.index(after: dot)...]
            return !afterDot.isEmpty
        }
        return false
    }

    static func normalizeURL(_ raw: String) -> URL? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        let lower = trimmed.lowercased()
        if lower.hasPrefix("http://") || lower.hasPrefix("https://") {
            return URL(string: trimmed)
        }
        if lower.hasPrefix("localhost") || lower.hasPrefix("127.0.0.1") || lower.hasPrefix("0.0.0.0") {
            return URL(string: "http://\(trimmed)")
        }
        if looksLikeURL(trimmed) {
            return URL(string: "https://\(trimmed)")
        }
        let encoded = trimmed.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? trimmed
        return URL(string: "https://www.google.com/search?q=\(encoded)")
    }

    func webView(for tabID: UUID) -> WKWebView {
        if let existing = webViews[tabID] {
            return existing
        }
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .default()
        config.preferences.setValue(true, forKey: "developerExtrasEnabled")

        let view = WKWebView(frame: .zero, configuration: config)
        if mobileMode {
            view.customUserAgent = Self.mobileUserAgent
        }
        let del = BrowserTabDelegate(tabID: tabID, session: self)
        view.navigationDelegate = del
        view.uiDelegate = del

        let obs = [
            view.observe(\.title, options: [.new]) { [weak self] wv, _ in
                Task { @MainActor [weak self, weak wv] in
                    guard let wv else { return }
                    self?.updateTabTitle(tabID: tabID, title: wv.title ?? "")
                }
            },
            view.observe(\.url, options: [.new]) { [weak self] wv, _ in
                Task { @MainActor [weak self, weak wv] in
                    guard let wv else { return }
                    self?.updateTabNavigation(
                        tabID: tabID,
                        url: wv.url?.absoluteString ?? "",
                        canGoBack: wv.canGoBack,
                        canGoForward: wv.canGoForward
                    )
                }
            },
            view.observe(\.estimatedProgress, options: [.new]) { [weak self] wv, _ in
                Task { @MainActor [weak self, weak wv] in
                    guard let wv, self?.activeTabID == tabID else { return }
                    self?.estimatedProgress = wv.estimatedProgress
                }
            },
            view.observe(\.isLoading, options: [.new]) { [weak self] wv, _ in
                Task { @MainActor [weak self, weak wv] in
                    guard let wv, self?.activeTabID == tabID else { return }
                    self?.isLoading = wv.isLoading
                }
            },
        ]

        webViews[tabID] = view
        delegates[tabID] = del
        observers[tabID] = obs

        if let tab = tabs.first(where: { $0.id == tabID }),
           let url = Self.normalizeURL(tab.url),
           !tab.url.isEmpty {
            view.load(URLRequest(url: url))
        }
        return view
    }

    func selectTab(_ tabID: UUID) {
        activeTabID = tabID
        syncActiveMeta()
    }

    @discardableResult
    func createTab(url rawURL: String = "") -> UUID {
        let normalized = Self.normalizeURL(rawURL)?.absoluteString ?? ""
        let tab = SolirBrowserTab(
            id: UUID(),
            title: normalized.isEmpty ? "Browser" : (URL(string: normalized)?.host ?? normalized),
            url: normalized
        )
        tabs.append(tab)
        activeTabID = tab.id
        loadError = nil
        if let url = URL(string: normalized), !normalized.isEmpty {
            _ = webView(for: tab.id).load(URLRequest(url: url))
        }
        syncActiveMeta()
        return tab.id
    }

    func addTab(url rawURL: String = "") {
        _ = createTab(url: rawURL)
    }

    func removeTab(id: UUID) {
        observers.removeValue(forKey: id)
        webViews[id]?.stopLoading()
        webViews.removeValue(forKey: id)
        delegates.removeValue(forKey: id)

        tabs.removeAll { $0.id == id }
        naturalContentWidths.removeValue(forKey: id)
        if activeTabID == id {
            activeTabID = tabs.last?.id
        }
        syncActiveMeta()
    }

    func closeTab(id: UUID) {
        removeTab(id: id)
        if tabs.isEmpty {
            _ = createTab()
        }
    }

    func openOrNavigate(_ rawInput: String) {
        if let active = activeTab, active.url.isEmpty {
            navigate(rawInput: rawInput)
        } else {
            _ = createTab(url: rawInput)
        }
    }

    func navigate(rawInput: String) {
        guard let url = Self.normalizeURL(rawInput) else { return }
        let targetID = activeTabID ?? createTab()
        loadError = nil
        if let idx = tabs.firstIndex(where: { $0.id == targetID }) {
            tabs[idx].url = url.absoluteString
            if tabs[idx].title == "New Tab" || tabs[idx].title == "Browser" || tabs[idx].title.isEmpty {
                tabs[idx].title = url.host ?? url.absoluteString
            }
        }
        currentURL = url.absoluteString
        _ = webView(for: targetID).load(URLRequest(url: url))
    }

    func goBack() {
        guard let activeTabID else { return }
        webViews[activeTabID]?.goBack()
    }

    func goForward() {
        guard let activeTabID else { return }
        webViews[activeTabID]?.goForward()
    }

    func reloadOrStop() {
        guard let activeTabID, let wv = webViews[activeTabID] else { return }
        if wv.isLoading {
            wv.stopLoading()
        } else {
            loadError = nil
            wv.reload()
        }
    }

    func handleNavigationStart(tabID: UUID) {
        naturalContentWidths.removeValue(forKey: tabID)
        if autoFitEnabled {
            webViews[tabID]?.pageZoom = 1.0
            if activeTabID == tabID {
                currentZoom = 1.0
            }
        }
    }

    func handleNavigationFailure(tabID: UUID, message: String) {
        if activeTabID == tabID {
            loadError = message
            isLoading = false
        }
    }

    func handleNavigationSuccess(tabID: UUID) {
        if activeTabID == tabID {
            loadError = nil
        }
        syncActiveMeta()
        if autoFitEnabled {
            measureAndApplyAutoFit(tabID: tabID)
            Task { @MainActor [weak self] in
                try? await Task.sleep(nanoseconds: 350_000_000)
                self?.measureAndApplyAutoFit(tabID: tabID)
            }
        }
    }

    func handleViewportWidthChanged(_ width: CGFloat) {
        guard width > 40 else { return }
        lastViewportWidth = width
        guard autoFitEnabled, let activeTabID else { return }
        if naturalContentWidths[activeTabID] != nil {
            applyZoom(tabID: activeTabID)
            return
        }
        resizeMeasureTask?.cancel()
        let tabID = activeTabID
        resizeMeasureTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 220_000_000)
            guard !Task.isCancelled else { return }
            self?.measureAndApplyAutoFit(tabID: tabID)
        }
    }

    func setAutoFit(_ enabled: Bool) {
        autoFitEnabled = enabled
        guard let activeTabID else { return }
        if enabled {
            naturalContentWidths.removeValue(forKey: activeTabID)
            webViews[activeTabID]?.pageZoom = 1.0
            currentZoom = 1.0
            measureAndApplyAutoFit(tabID: activeTabID)
        } else {
            webViews[activeTabID]?.pageZoom = 1.0
            currentZoom = 1.0
        }
    }

    func setManualZoom(_ zoom: Double) {
        autoFitEnabled = false
        let clamped = min(max(zoom, 0.35), 2.0)
        if let activeTabID {
            webViews[activeTabID]?.pageZoom = clamped
        }
        currentZoom = clamped
    }

    func toggleMobileMode() {
        mobileMode.toggle()
        guard let activeTabID else { return }
        naturalContentWidths.removeValue(forKey: activeTabID)
        if let wv = webViews[activeTabID] {
            wv.customUserAgent = mobileMode ? Self.mobileUserAgent : nil
            if autoFitEnabled {
                wv.pageZoom = 1.0
                currentZoom = 1.0
            }
            loadError = nil
            wv.reload()
        }
    }

    private func measureAndApplyAutoFit(tabID: UUID) {
        guard autoFitEnabled, let wv = webViews[tabID] else { return }
        if wv.pageZoom < 0.99 {
            applyZoom(tabID: tabID)
            return
        }
        let js = """
        (() => {
          const de = document.documentElement;
          const b = document.body;
          const sw = Math.max(de ? de.scrollWidth : 0, b ? b.scrollWidth : 0);
          return [sw, window.innerWidth || 0];
        })();
        """
        wv.evaluateJavaScript(js) { [weak self] result, _ in
            guard let arr = result as? [NSNumber], arr.count == 2 else { return }
            let scrollW = arr[0].doubleValue
            let innerW = arr[1].doubleValue
            Task { @MainActor [weak self] in
                self?.finishMeasure(tabID: tabID, scrollWidth: scrollW, innerWidth: innerW)
            }
        }
    }

    private func finishMeasure(tabID: UUID, scrollWidth: Double, innerWidth: Double) {
        guard autoFitEnabled, let wv = webViews[tabID], wv.pageZoom >= 0.99 else { return }
        if scrollWidth > innerWidth + 16 {
            naturalContentWidths[tabID] = CGFloat(scrollWidth)
            applyZoom(tabID: tabID)
        } else if naturalContentWidths[tabID] == nil {
            wv.pageZoom = 1.0
            if activeTabID == tabID {
                currentZoom = 1.0
            }
        }
    }

    private func applyZoom(tabID: UUID) {
        guard let wv = webViews[tabID] else { return }
        guard autoFitEnabled else { return }
        let viewW = max(lastViewportWidth > 0 ? lastViewportWidth : wv.bounds.width, 1)
        if let natW = naturalContentWidths[tabID], natW > viewW + 12 {
            let zoom = min(1.0, max(0.35, Double(viewW / natW)))
            wv.pageZoom = zoom
            if activeTabID == tabID {
                currentZoom = zoom
            }
        } else {
            wv.pageZoom = 1.0
            if activeTabID == tabID {
                currentZoom = 1.0
            }
        }
    }

    private func updateTabTitle(tabID: UUID, title: String) {
        guard !title.isEmpty, let idx = tabs.firstIndex(where: { $0.id == tabID }) else { return }
        tabs[idx].title = title
    }

    private func updateTabNavigation(tabID: UUID, url: String, canGoBack: Bool, canGoForward: Bool) {
        if !url.isEmpty, let idx = tabs.firstIndex(where: { $0.id == tabID }) {
            tabs[idx].url = url
        }
        if activeTabID == tabID {
            if !url.isEmpty { currentURL = url }
            self.canGoBack = canGoBack
            self.canGoForward = canGoForward
        }
    }

    private func syncActiveMeta() {
        let wv = activeTabID.flatMap { webViews[$0] }
        currentURL = wv?.url?.absoluteString ?? activeTab?.url ?? ""
        canGoBack = wv?.canGoBack ?? false
        canGoForward = wv?.canGoForward ?? false
        isLoading = wv?.isLoading ?? false
        estimatedProgress = wv?.estimatedProgress ?? 0
        currentZoom = Double(wv?.pageZoom ?? 1.0)
        loadError = nil
    }
}

private final class BrowserTabDelegate: NSObject, WKNavigationDelegate, WKUIDelegate {
    let tabID: UUID
    weak var session: SolirBrowserSession?

    init(tabID: UUID, session: SolirBrowserSession) {
        self.tabID = tabID
        self.session = session
    }

    func webView(_ webView: WKWebView, didStartProvisionalNavigation navigation: WKNavigation!) {
        let id = tabID
        Task { @MainActor [weak session] in
            session?.handleNavigationStart(tabID: id)
        }
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        let id = tabID
        Task { @MainActor [weak session] in
            session?.handleNavigationSuccess(tabID: id)
        }
    }

    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
        let nsErr = error as NSError
        guard nsErr.code != NSURLErrorCancelled else { return }
        let id = tabID
        let msg = error.localizedDescription
        Task { @MainActor [weak session] in
            session?.handleNavigationFailure(tabID: id, message: msg)
        }
    }

    func webView(
        _ webView: WKWebView,
        didFailProvisionalNavigation navigation: WKNavigation!,
        withError error: Error
    ) {
        let nsErr = error as NSError
        guard nsErr.code != NSURLErrorCancelled else { return }
        let id = tabID
        let msg = error.localizedDescription
        Task { @MainActor [weak session] in
            session?.handleNavigationFailure(tabID: id, message: msg)
        }
    }

    func webView(
        _ webView: WKWebView,
        createWebViewWith configuration: WKWebViewConfiguration,
        for navigationAction: WKNavigationAction,
        windowFeatures: WKWindowFeatures
    ) -> WKWebView? {
        if navigationAction.targetFrame == nil {
            webView.load(navigationAction.request)
        }
        return nil
    }
}

private struct SolirBrowserWebViewHost: NSViewRepresentable {
    let session: SolirBrowserSession
    let tabID: UUID

    func makeNSView(context: Context) -> NSView {
        let container = NSView()
        embedWebView(in: container)
        return container
    }

    func updateNSView(_ container: NSView, context: Context) {
        embedWebView(in: container)
    }

    private func embedWebView(in container: NSView) {
        let target = session.webView(for: tabID)
        if container.subviews.first === target { return }
        container.subviews.forEach { $0.removeFromSuperview() }
        target.translatesAutoresizingMaskIntoConstraints = false
        container.addSubview(target)
        NSLayoutConstraint.activate([
            target.leadingAnchor.constraint(equalTo: container.leadingAnchor),
            target.trailingAnchor.constraint(equalTo: container.trailingAnchor),
            target.topAnchor.constraint(equalTo: container.topAnchor),
            target.bottomAnchor.constraint(equalTo: container.bottomAnchor),
        ])
    }
}

/// Embedded Browser View inside the docked Workbench pane.
struct SolirEmbeddedBrowserView: View {
    @Bindable var session: SolirBrowserSession
    let isDark: Bool
    let isZh: Bool
    let surfaceBg: Color
    let subtleCardBg: Color
    let dividerColor: Color
    let brandAccent: Color
    var showInternalTabStrip: Bool = false
    var onNewBrowserTab: (() -> Void)? = nil

    private func t(_ en: String, _ zh: String) -> String { isZh ? zh : en }

    @State private var urlDraft = ""

    private let quickPresets: [(label: String, url: String)] = [
        ("localhost:3000", "http://localhost:3000"),
        ("localhost:5173", "http://localhost:5173"),
        ("localhost:8080", "http://localhost:8080"),
    ]

    var body: some View {
        VStack(spacing: 0) {
            if showInternalTabStrip && session.tabs.count > 1 {
                tabStrip
                Rectangle().fill(dividerColor).frame(height: 1)
            }

            navigationBar

            if session.isLoading {
                GeometryReader { geo in
                    Rectangle()
                        .fill(brandAccent.opacity(0.65))
                        .frame(width: max(18, geo.size.width * session.estimatedProgress), height: 2)
                }
                .frame(height: 2)
            } else {
                Rectangle().fill(dividerColor).frame(height: 1)
            }

            if let err = session.loadError {
                HStack(spacing: 8) {
                    Image(systemName: "exclamationmark.triangle")
                        .font(.system(size: 11.5))
                        .foregroundStyle(.orange)
                    Text(err)
                        .font(.system(size: 11.5))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                    Spacer()
                    Button("Retry") {
                        session.reloadOrStop()
                    }
                    .font(.system(size: 11, weight: .semibold))
                    .buttonStyle(.plain)
                    .foregroundStyle(.primary)
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 7)
                .background(subtleCardBg)
                Rectangle().fill(dividerColor).frame(height: 1)
            }

            if let tab = session.activeTab, !tab.url.isEmpty {
                GeometryReader { geo in
                    SolirBrowserWebViewHost(session: session, tabID: tab.id)
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                        .onAppear {
                            session.handleViewportWidthChanged(geo.size.width)
                        }
                        .onChange(of: geo.size.width) { _, nextWidth in
                            session.handleViewportWidthChanged(nextWidth)
                        }
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                emptyBrowserLanding
            }
        }
        .onAppear {
            urlDraft = session.currentURL.isEmpty ? (session.activeTab?.url ?? "") : session.currentURL
        }
        .onChange(of: session.currentURL) { _, next in
            if !next.isEmpty {
                urlDraft = next
            }
        }
        .onChange(of: session.activeTabID) { _, _ in
            urlDraft = session.currentURL.isEmpty ? (session.activeTab?.url ?? "") : session.currentURL
        }
    }

    private var tabStrip: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 4) {
                ForEach(session.tabs) { tab in
                    let isActive = tab.id == session.activeTabID
                    HStack(spacing: 5) {
                        Button {
                            session.selectTab(tab.id)
                        } label: {
                            Text(tab.title.isEmpty ? "New Tab" : tab.title)
                                .font(.system(size: 11.5, weight: isActive ? .semibold : .regular))
                                .foregroundStyle(isActive ? .primary : .secondary)
                                .lineLimit(1)
                                .frame(maxWidth: 130, alignment: .leading)
                        }
                        .buttonStyle(.plain)

                        Button {
                            session.closeTab(id: tab.id)
                        } label: {
                            Image(systemName: "xmark")
                                .font(.system(size: 9, weight: .semibold))
                                .foregroundStyle(.tertiary)
                        }
                        .buttonStyle(.plain)
                    }
                    .padding(.horizontal, 9)
                    .padding(.vertical, 5)
                    .background(
                        isActive ? subtleCardBg : Color.clear,
                        in: RoundedRectangle(cornerRadius: 7, style: .continuous)
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: 7, style: .continuous)
                            .stroke(isActive ? dividerColor : Color.clear, lineWidth: 1)
                    )
                }
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
        }
        .background(surfaceBg)
    }

    private var navigationBar: some View {
        HStack(spacing: 6) {
            navIconButton(icon: "chevron.left", disabled: !session.canGoBack, help: t("Back", "后退")) {
                session.goBack()
            }
            navIconButton(icon: "chevron.right", disabled: !session.canGoForward, help: t("Forward", "前进")) {
                session.goForward()
            }
            navIconButton(
                icon: session.isLoading ? "xmark" : "arrow.clockwise",
                disabled: session.activeTab?.url.isEmpty ?? true,
                help: session.isLoading ? t("Stop", "停止") : t("Reload", "刷新")
            ) {
                session.reloadOrStop()
            }

            HStack(spacing: 6) {
                Image(systemName: "globe")
                    .font(.system(size: 11.5))
                    .foregroundStyle(.tertiary)
                TextField(
                    t("Enter URL (e.g. localhost:3000 or https://...)", "输入网址（如 localhost:3000 或 https://...）"),
                    text: $urlDraft
                )
                    .textFieldStyle(.plain)
                    .font(.system(size: 12, design: .monospaced))
                    .onSubmit {
                        session.navigate(rawInput: urlDraft)
                    }
                if !urlDraft.isEmpty {
                    Button {
                        urlDraft = ""
                    } label: {
                        Image(systemName: "xmark.circle.fill")
                            .font(.system(size: 11))
                            .foregroundStyle(.tertiary)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, 9)
            .frame(height: 28)
            .background(
                isDark ? subtleCardBg : Color.white.opacity(0.75),
                in: RoundedRectangle(cornerRadius: 8, style: .continuous)
            )
            .overlay(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(dividerColor, lineWidth: 1)
            )

            Menu {
                Button {
                    session.setAutoFit(!session.autoFitEnabled)
                } label: {
                    if session.autoFitEnabled {
                        Label(t("Auto-Fit Width", "自适应宽度"), systemImage: "checkmark")
                    } else {
                        Text(t("Auto-Fit Width", "自适应宽度"))
                    }
                }

                Button(t("Actual Size (100%)", "实际大小 (100%)")) {
                    session.setManualZoom(1.0)
                }

                Button(t("Zoom In (+10%)", "放大 (+10%)")) {
                    session.setManualZoom(session.currentZoom + 0.1)
                }

                Button(t("Zoom Out (-10%)", "缩小 (-10%)")) {
                    session.setManualZoom(session.currentZoom - 0.1)
                }

                Divider()

                Button {
                    session.toggleMobileMode()
                } label: {
                    if session.mobileMode {
                        Label(t("Mobile View", "移动端视图"), systemImage: "checkmark")
                    } else {
                        Text(t("Mobile View", "移动端视图"))
                    }
                }
            } label: {
                HStack(spacing: 3) {
                    if session.mobileMode {
                        Image(systemName: "iphone")
                            .font(.system(size: 10.5))
                    }
                    Text(
                        session.autoFitEnabled && session.currentZoom >= 0.99
                            ? t("Fit", "适配")
                            : "\(Int(round(session.currentZoom * 100)))%"
                    )
                        .font(.system(size: 10.5, weight: .medium, design: .monospaced))
                }
                .foregroundStyle((session.autoFitEnabled || session.mobileMode) ? .primary : .secondary)
                .padding(.horizontal, 7)
                .frame(height: 24)
                .background(subtleCardBg, in: RoundedRectangle(cornerRadius: 6, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 6, style: .continuous)
                        .stroke(dividerColor, lineWidth: 1)
                )
            }
            .menuStyle(.borderlessButton)
            .fixedSize()
            .help(t("Page Zoom & Responsive Mode", "页面缩放与自适应模式"))

            navIconButton(
                icon: "arrow.up.right.square",
                disabled: URL(string: urlDraft) == nil && URL(string: session.currentURL) == nil,
                help: t("Open in Default Browser", "在系统默认浏览器中打开")
            ) {
                if let url = SolirBrowserSession.normalizeURL(urlDraft.isEmpty ? session.currentURL : urlDraft) {
                    NSWorkspace.shared.open(url)
                }
            }

            navIconButton(icon: "plus", disabled: false, help: t("New Browser Tab", "新建浏览器标签页")) {
                if let onNewBrowserTab {
                    onNewBrowserTab()
                } else {
                    _ = session.createTab()
                }
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 7)
        .background(surfaceBg)
    }

    private func navIconButton(
        icon: String,
        disabled: Bool,
        help: String,
        action: @escaping () -> Void
    ) -> some View {
        Button(action: action) {
            Image(systemName: icon)
                .font(.system(size: 11.5, weight: .medium))
                .foregroundStyle(disabled ? Color.secondary.opacity(0.35) : Color.secondary)
                .frame(width: 26, height: 26)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(disabled)
        .help(help)
    }

    private var emptyBrowserLanding: some View {
        VStack(spacing: 14) {
            Spacer(minLength: 24)
            Image(systemName: "globe")
                .font(.system(size: 26, weight: .light))
                .foregroundStyle(.tertiary)
            Text(t("Embedded Browser", "内置浏览器"))
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(.primary)
            Text(
                t(
                    "Enter a URL above to preview local dev servers or web pages directly inside Solir.",
                    "在上方输入网址，即可在 Solir 侧栏直接预览本地开发服务或网页。"
                )
            )
                .font(.system(size: 12))
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)
                .frame(maxWidth: 280)

            HStack(spacing: 8) {
                ForEach(quickPresets, id: \.url) { preset in
                    Button {
                        urlDraft = preset.url
                        session.navigate(rawInput: preset.url)
                    } label: {
                        Text(preset.label)
                            .font(.system(size: 11.5, design: .monospaced))
                            .foregroundStyle(.secondary)
                            .padding(.horizontal, 10)
                            .padding(.vertical, 5)
                            .background(subtleCardBg, in: Capsule())
                            .overlay(Capsule().stroke(dividerColor, lineWidth: 1))
                    }
                    .buttonStyle(.plain)
                }
            }
            Spacer(minLength: 24)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .padding(20)
    }
}
