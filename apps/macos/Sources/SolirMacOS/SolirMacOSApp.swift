import AppKit
import SwiftUI

final class SolirMacOSAppDelegate: NSObject, NSApplicationDelegate {
    let sidecar = SolirdSidecarManager()

    func applicationDidFinishLaunching(_ notification: Notification) {
        let initialDark = NSApp.effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
        NSApp.applicationIconImage = BrandIconRenderer.appIconImage(isDark: initialDark)
        NSApp.setActivationPolicy(.regular)
        NSApp.activate(ignoringOtherApps: true)
    }

    func applicationWillTerminate(_ notification: Notification) {
        sidecar.stop()
    }
}

@main
struct SolirMacOSApp: App {
    @NSApplicationDelegateAdaptor(SolirMacOSAppDelegate.self) private var delegate
    @State private var registry = SolirNativeComponentRegistry()
    @State private var windowMaximize = SolirWindowMaximizeController.shared

    var body: some Scene {
        WindowGroup("Solir") {
            SolirMacOSShellView(
                sidecar: delegate.sidecar,
                registry: registry
            )
            .frame(minWidth: 520, minHeight: 560)
        }
        .windowStyle(.hiddenTitleBar)
        .defaultSize(width: 1380, height: 880)
        .commands {
            CommandMenu("Solir") {
                Button(registry.i18n.t(.toolbarQuickCommand)) {
                    registry.dispatchIntent(["kind": "ui.setSpotlight", "open": true])
                }
                .keyboardShortcut("k", modifiers: .command)

                Button(
                    windowMaximize.isMaximized
                        ? registry.i18n.t(.toolbarRestoreWindow)
                        : registry.i18n.t(.toolbarMaximizeWindow)
                ) {
                    windowMaximize.toggleMaximize()
                }

                Divider()

                Button(registry.i18n.t(.toolbarSwitchToLight)) {
                    registry.applyNativeAppearance(for: .light)
                    registry.dispatchIntent(["kind": "ui.setTheme", "preference": SolirColorScheme.light.rawValue])
                }

                Button(registry.i18n.t(.toolbarSwitchToDark)) {
                    registry.applyNativeAppearance(for: .dark)
                    registry.dispatchIntent(["kind": "ui.setTheme", "preference": SolirColorScheme.dark.rawValue])
                }
            }
        }
    }
}

/// 1:1 macOS 27 Liquid Glass Shell driven by the Stave `SolirNativeComponentRegistry`
/// over a single shared React 19 + `@solir/stave` WKWebView detail canvas.
struct SolirMacOSShellView: View {
    let sidecar: SolirdSidecarManager
    @Bindable var registry: SolirNativeComponentRegistry
    @State private var searchText = ""
    @State private var sidebarCollapsed = false
    @State private var composerHeight: CGFloat = 112
    @State private var customWorkbenchWidth: CGFloat? = nil
    @State private var dragStartWorkbenchWidth: CGFloat? = nil
    @State private var workbenchTabStore = SolirWorkbenchTabStore()
    @State private var showWorkbenchQuickMenu = false
    @Environment(\.colorScheme) private var colorScheme

    private var isDarkNow: Bool {
        switch registry.projection.themePreference {
        case .dark:
            return true
        case .light:
            return false
        case .system:
            return colorScheme == .dark
        }
    }

    private var canvasBg: Color {
        isDarkNow
            ? Color(red: 19 / 255, green: 19 / 255, blue: 20 / 255)
            : Color(red: 247 / 255, green: 243 / 255, blue: 236 / 255)
    }

    private var filteredSessions: [SolirSessionProjection] {
        let quickChats = registry.projection.sessions.filter { ($0.projectId ?? "").isEmpty }
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !q.isEmpty else { return quickChats }
        return quickChats.filter {
            $0.title.lowercased().contains(q) || $0.cli.lowercased().contains(q)
        }
    }

    private var filteredProjects: [SolirProjectProjection] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !q.isEmpty else { return registry.projection.projects }
        return registry.projection.projects.filter {
            $0.name.lowercased().contains(q)
                || $0.dir.lowercased().contains(q)
                || $0.branch.lowercased().contains(q)
        }
    }

    private var pendingApprovals: [SolirApprovalProjection] {
        registry.projection.approvals.filter { $0.status == "pending" }
    }

    private var activeApproval: SolirApprovalProjection? {
        guard let id = registry.projection.activeApprovalModalId else { return nil }
        return registry.projection.approvals.first { $0.id == id }
    }

    private var showRightWorkbench: Bool {
        registry.projection.activeTab == "chat"
            && (registry.projection.workbenchOpen || registry.projection.sideChatOpen)
    }

    private var resolvedWorkspaceCwd: String {
        let activeDir = registry.projection.projects
            .first { $0.id == registry.projection.activeProjectId }?.dir
            ?? registry.projection.projects.first?.dir
        return SolirPTYProcess.resolveValidDirectory(activeDir)
    }

    private func toggleQuickMenu() {
        withAnimation(.spring(response: 0.22, dampingFraction: 0.88)) {
            showWorkbenchQuickMenu.toggle()
        }
    }

    private func ensureWorkbenchVisible(webTab: String? = nil) {
        if registry.projection.activeTab != "chat" {
            registry.dispatchIntent(["kind": "nav.setTab", "tab": "chat"])
        }
        let targetTab = webTab ?? registry.projection.workbenchTab
        registry.dispatchIntent(["kind": "ui.setWorkbenchTab", "tab": targetTab])
    }

    var body: some View {
        GeometryReader { geo in
            let isCompact = geo.size.width < 768
            let isWide = geo.size.width >= 1180
            let sidebarVisible = !sidebarCollapsed && !isCompact
            let workbenchVisible = showRightWorkbench && isWide
            let composerVisible = registry.projection.activeTab == "chat"
            let leadingSafeInset: CGFloat = sidebarVisible ? 266 : 0
            let minWorkbenchWidth: CGFloat = 340
            let maxWorkbenchWidth = max(420, min(geo.size.width * 0.56, geo.size.width - leadingSafeInset - 440))
            let defaultWorkbenchWidth = min(max(420, geo.size.width * 0.38), 780)
            let workbenchWidth = min(max(customWorkbenchWidth ?? defaultWorkbenchWidth, minWorkbenchWidth), maxWorkbenchWidth)
            let trailingSafeInset: CGFloat = workbenchVisible ? workbenchWidth : 0
            let bottomSafeInset: CGFloat = composerVisible ? (composerHeight + 20) : 0
            let modalActive = registry.projection.hasWebModalOpen

            ZStack(alignment: .topLeading) {
                // Layer 0 (100% Full-Window Edge-to-Edge): Shared React 19 + @solir/stave WKWebView Canvas
                // React canvas fills 100% of the window so modals/dialogs center full-window and content
                // refracts authentically behind floating macOS 27 Liquid Glass panes, while `<main>`
                // dynamically reserves `--solir-safe-{top,left,bottom,right}` responsive safe areas.
                canvasBg
                    .ignoresSafeArea()
                    .zIndex(0)

                SolirDetailWebCanvas(sidecar: sidecar, registry: registry)
                    .ignoresSafeArea(.container, edges: [.top, .bottom])
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .zIndex(modalActive ? 20 : 1)

                // Layer 1A: Floating Top Liquid Glass Header Bar (dynamically inset between sidebar & workbench)
                SolirTopFloatingHeaderBar(
                    registry: registry,
                    sidebarCollapsed: $sidebarCollapsed,
                    isCompact: isCompact,
                    pendingApprovalCount: pendingApprovals.count,
                    isQuickMenuOpen: showWorkbenchQuickMenu,
                    onToggleQuickMenu: {
                        toggleQuickMenu()
                    },
                    onWorkbenchClicked: {
                        if registry.projection.sideChatOpen {
                            registry.dispatchIntent(["kind": "ui.toggleSideChat"])
                        } else {
                            registry.dispatchIntent(["kind": "ui.toggleWorkbench"])
                        }
                    }
                )
                .padding(.leading, leadingSafeInset)
                .padding(.trailing, trailingSafeInset)
                .allowsHitTesting(!modalActive)
                .zIndex(2)

                // Layer 1A-Menu: Floating Current-Session Overview Card (strictly toggled by clicking `[⊞]`)
                if showWorkbenchQuickMenu && registry.projection.activeTab == "chat" && !modalActive {
                    HStack(spacing: 0) {
                        Spacer(minLength: 0)
                        SolirWorkbenchQuickMenu(
                            registry: registry,
                            tabStore: workbenchTabStore,
                            pendingApprovalCount: pendingApprovals.count,
                            onSelectReview: {
                                _ = workbenchTabStore.openSingletonTab(.diff)
                                ensureWorkbenchVisible(webTab: "diff")
                            },
                            onSelectThread: { threadId in
                                _ = workbenchTabStore.openSingletonTab(.thread(threadId))
                                ensureWorkbenchVisible()
                            },
                            onSelectSessionMcp: {
                                _ = workbenchTabStore.openSingletonTab(.sessionMcp)
                                ensureWorkbenchVisible()
                            },
                            onSelectApprovals: {
                                _ = workbenchTabStore.openSingletonTab(.approvals)
                                ensureWorkbenchVisible(webTab: "tasks")
                            },
                            onSelectFiles: {
                                _ = workbenchTabStore.openSingletonTab(.files)
                                ensureWorkbenchVisible(webTab: "files")
                            },
                            onSelectTerminal: {
                                if let existing = workbenchTabStore.tabs.first(where: {
                                    if case .terminal = $0.kind { return true }
                                    return false
                                }) {
                                    workbenchTabStore.selectTab(existing.id)
                                } else {
                                    _ = workbenchTabStore.openTerminalTab(cwd: resolvedWorkspaceCwd)
                                }
                                ensureWorkbenchVisible()
                            },
                            onSelectBrowser: {
                                if let existing = workbenchTabStore.tabs.first(where: {
                                    if case .browser = $0.kind { return true }
                                    return false
                                }) {
                                    workbenchTabStore.selectTab(existing.id)
                                } else {
                                    _ = workbenchTabStore.openBrowserTab()
                                }
                                ensureWorkbenchVisible()
                            },
                            onSelectSideChat: {
                                _ = workbenchTabStore.openSingletonTab(.sideChat)
                                if !registry.projection.sideChatOpen {
                                    registry.dispatchIntent(["kind": "ui.toggleSideChat"])
                                }
                            },
                            onSelectPlugins: {
                                registry.dispatchIntent(["kind": "nav.setTab", "tab": "market"])
                            }
                        )
                    }
                    .padding(.top, 52)
                    .padding(.trailing, trailingSafeInset + 14)
                    .transition(.opacity.combined(with: .scale(scale: 0.96, anchor: .topTrailing)))
                    .zIndex(8)
                }

                // Layer 1B: Floating Concentric macOS 27 Liquid Glass Sidebar (solir.sidebar)
                if sidebarVisible {
                    SolirFloatingSidebarPane(
                        registry: registry,
                        sessions: filteredSessions,
                        allSessions: registry.projection.sessions,
                        projects: filteredProjects,
                        searchText: $searchText,
                        pendingCount: pendingApprovals.count,
                        onCollapse: {
                            withAnimation(.spring(response: 0.24, dampingFraction: 0.88)) {
                                sidebarCollapsed = true
                            }
                        }
                    )
                    .allowsHitTesting(!modalActive)
                    .transition(.move(edge: .leading).combined(with: .opacity))
                    .zIndex(3)
                }

                // Layer 0/1C: Docked Edge-to-Edge Native macOS Workbench Split Pane (solir.inspector)
                if workbenchVisible {
                    HStack(spacing: 0) {
                        Spacer(minLength: 0)
                        SolirDockedWorkbenchPane(
                            registry: registry,
                            tabStore: workbenchTabStore,
                            width: workbenchWidth,
                            composerHeight: composerHeight,
                            isResizing: dragStartWorkbenchWidth != nil,
                            onResizeChanged: { delta in
                                if dragStartWorkbenchWidth == nil {
                                    dragStartWorkbenchWidth = workbenchWidth
                                }
                                let base = dragStartWorkbenchWidth ?? workbenchWidth
                                customWorkbenchWidth = min(max(base - delta, minWorkbenchWidth), maxWorkbenchWidth)
                            },
                            onResizeEnded: {
                                dragStartWorkbenchWidth = nil
                            },
                            onResetWidth: {
                                customWorkbenchWidth = nil
                            }
                        )
                    }
                    .ignoresSafeArea(.container, edges: [.top, .bottom])
                    .allowsHitTesting(!modalActive)
                    .transition(.move(edge: .trailing))
                    .zIndex(4)
                }

                // Layer 1D: Floating Native macOS 27 Liquid Glass Composer Dock (solir.composer)
                if composerVisible {
                    SolirNativeComposerDock(
                        registry: registry,
                        onDockHeightChanged: { nextHeight in
                            if abs(composerHeight - nextHeight) > 1 {
                                composerHeight = nextHeight
                            }
                        }
                    )
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottom)
                    .padding(.leading, leadingSafeInset + 24)
                    .padding(.trailing, trailingSafeInset + 24)
                    .padding(.bottom, 14)
                    .allowsHitTesting(!modalActive)
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                    .zIndex(5)
                }
            }
            .animation(.spring(response: 0.24, dampingFraction: 0.88), value: sidebarVisible)
            .animation(.easeInOut(duration: 0.2), value: workbenchVisible)
            .animation(.easeInOut(duration: 0.18), value: composerVisible)
            .onAppear {
                NSApp.applicationIconImage = BrandIconRenderer.appIconImage(isDark: isDarkNow)
                registry.updateCanvasSafeAreaInsets(
                    top: 60,
                    leading: leadingSafeInset,
                    bottom: bottomSafeInset,
                    trailing: trailingSafeInset
                )
            }
            .onChange(of: isDarkNow) { _, dark in
                NSApp.applicationIconImage = BrandIconRenderer.appIconImage(isDark: dark)
            }
            .onChange(of: leadingSafeInset) { _, nextLeading in
                registry.updateCanvasSafeAreaInsets(
                    top: 60,
                    leading: nextLeading,
                    bottom: bottomSafeInset,
                    trailing: trailingSafeInset
                )
            }
            .onChange(of: trailingSafeInset) { _, nextTrailing in
                registry.updateCanvasSafeAreaInsets(
                    top: 60,
                    leading: leadingSafeInset,
                    bottom: bottomSafeInset,
                    trailing: nextTrailing
                )
            }
            .onChange(of: bottomSafeInset) { _, nextBottom in
                registry.updateCanvasSafeAreaInsets(
                    top: 60,
                    leading: leadingSafeInset,
                    bottom: nextBottom,
                    trailing: trailingSafeInset
                )
            }
        }
        .ignoresSafeArea(.container, edges: .top)
        .background(SolirWindowChromeConfigurator())
        .sheet(
            isPresented: Binding(
                get: { activeApproval != nil },
                set: { open in
                    if !open {
                        registry.dispatchIntent(["kind": "approval.openModal", "approvalId": NSNull()])
                    }
                }
            )
        ) {
            if let item = activeApproval {
                SolirNativeSecurityApprovalSheet(approval: item, registry: registry)
            }
        }
    }
}

/// 1:1 Parity with `TopFloatingBar.swift` — Real macOS 27 `GlassEffectContainer` + floating capsules:
/// - Left: Expand button (when collapsed) + Floating Module Switcher Capsule (Solir / Automation / Agents / Marketplace)
/// - Middle: Transparent drag & double-click maximize titlebar region
/// - Right: Minimalist 2-icon Floating Liquid Glass Pill (Session Overview / Workbench)
struct SolirTopFloatingHeaderBar: View {
    let registry: SolirNativeComponentRegistry
    @Binding var sidebarCollapsed: Bool
    let isCompact: Bool
    let pendingApprovalCount: Int
    var isQuickMenuOpen: Bool = false
    var onToggleQuickMenu: (() -> Void)? = nil
    var onWorkbenchClicked: (() -> Void)? = nil

    @Environment(\.colorScheme) private var colorScheme

    private let modules: [(id: String, titleKey: SolirTextKey, icon: String)] = [
        ("chat", .navChat, "bubble.left.and.bubble.right"),
        ("automation", .navAutomation, "bolt.horizontal"),
        ("employees", .navEmployees, "person.2"),
        ("market", .navMarket, "shippingbox"),
    ]

    private var isDarkNow: Bool {
        switch registry.projection.themePreference {
        case .dark:
            return true
        case .light:
            return false
        case .system:
            return colorScheme == .dark
        }
    }

    private var brandAccent: Color {
        isDarkNow
            ? Color(red: 244 / 255, green: 244 / 255, blue: 245 / 255)
            : Color(red: 22 / 255, green: 21 / 255, blue: 19 / 255)
    }

    private var activePillBg: Color {
        isDarkNow
            ? Color.white.opacity(0.11)
            : Color(red: 22 / 255, green: 21 / 255, blue: 19 / 255).opacity(0.09)
    }

    var body: some View {
        GlassEffectContainer(spacing: 10) {
            HStack(spacing: 12) {
                // Left cluster: sidebar expand button + Floating Liquid Glass Module Switcher Capsule
                HStack(spacing: 8) {
                    if sidebarCollapsed || isCompact {
                        Button {
                            withAnimation(.spring(response: 0.24, dampingFraction: 0.88)) {
                                sidebarCollapsed.toggle()
                            }
                        } label: {
                            Image(systemName: "sidebar.leading")
                                .font(.system(size: 13, weight: .medium))
                                .foregroundStyle(.secondary)
                                .frame(width: 36, height: 36)
                                .glassEffect(.regular.interactive(), in: .circle)
                        }
                        .buttonStyle(.plain)
                        .help(registry.i18n.t(.toolbarToggleSidebar))
                    }

                    HStack(spacing: 2) {
                        ForEach(modules, id: \.id) { mod in
                            let isActive = registry.projection.activeTab == mod.id
                            let showLabel = !isCompact || isActive
                            Button {
                                registry.dispatchIntent(["kind": "nav.setTab", "tab": mod.id])
                            } label: {
                                HStack(spacing: 5) {
                                    if mod.id == "chat" {
                                        Image(nsImage: BrandIconRenderer.solirTemplateMark(size: 13))
                                            .renderingMode(.template)
                                            .frame(width: 13, height: 13)
                                    } else {
                                        Image(systemName: mod.icon)
                                            .font(.system(size: 11.5, weight: .medium))
                                    }
                                    if showLabel {
                                        Text(registry.i18n.t(mod.titleKey))
                                            .font(.system(size: 12, weight: isActive ? .semibold : .medium))
                                    }
                                    if mod.id == "chat" && pendingApprovalCount > 0 {
                                        Circle()
                                            .fill(brandAccent)
                                            .frame(width: 5.5, height: 5.5)
                                    }
                                }
                                .padding(.horizontal, 10)
                                .frame(height: 28)
                                .foregroundStyle(isActive ? brandAccent : Color.secondary)
                                .background(
                                    isActive ? activePillBg : Color.clear,
                                    in: Capsule()
                                )
                                .contentShape(Capsule())
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .frame(height: 36)
                    .padding(.horizontal, 4)
                    .glassEffect(.regular.interactive(), in: .capsule)
                }
                .padding(.leading, (sidebarCollapsed || isCompact) ? 72 : 0)

                Spacer(minLength: 8)

                // Right cluster: Minimalist 2-icon Floating Liquid Glass Pill (Session Overview / Split-Pane Workbench)
                if registry.projection.activeTab == "chat" {
                    HStack(spacing: 2) {
                        SolirHeaderPillButton(
                            icon: "square.grid.2x2",
                            isActive: isQuickMenuOpen,
                            showBadgeDot: pendingApprovalCount > 0
                        ) {
                            onToggleQuickMenu?()
                        }
                        .help(registry.i18n.t(.toolbarSessionOverview))

                        SolirHeaderPillButton(
                            icon: "sidebar.right",
                            isActive: registry.projection.workbenchOpen || registry.projection.sideChatOpen
                        ) {
                            onWorkbenchClicked?()
                        }
                        .help(registry.i18n.t(.toolbarWorkbenchTooltip))
                    }
                    .frame(height: 36)
                    .padding(.horizontal, 4)
                    .glassEffect(.regular.interactive(), in: .capsule)
                }
            }
        }
        .padding(.leading, sidebarCollapsed ? 14 : 6)
        .padding(.trailing, 14)
        .padding(.top, 10)
        .padding(.bottom, 12)
        .background(SolirTitlebarDragZoomRegion())
    }
}

struct SolirHeaderPillButton: View {
    var title: String? = nil
    var icon: String? = nil
    var isActive: Bool = false
    var showBadgeDot: Bool = false
    let action: () -> Void
    @Environment(\.colorScheme) private var colorScheme
    @State private var isHovered = false

    private var activeFg: Color {
        colorScheme == .dark
            ? Color(red: 244 / 255, green: 244 / 255, blue: 245 / 255)
            : Color(red: 22 / 255, green: 21 / 255, blue: 19 / 255)
    }

    private var activeBg: Color {
        colorScheme == .dark
            ? Color.white.opacity(0.11)
            : Color(red: 22 / 255, green: 21 / 255, blue: 19 / 255).opacity(0.09)
    }

    private var hoverBg: Color {
        colorScheme == .dark
            ? Color.white.opacity(0.07)
            : Color.black.opacity(0.05)
    }

    var body: some View {
        Button(action: action) {
            HStack(spacing: 5) {
                if let icon {
                    Image(systemName: icon)
                        .font(.system(size: title == nil ? 13 : 12, weight: .medium))
                }
                if let title {
                    Text(title)
                        .font(.system(size: 12, weight: isActive ? .semibold : .medium))
                }
            }
            .padding(.horizontal, title == nil ? 0 : 9)
            .frame(minWidth: title == nil ? 30 : nil)
            .frame(height: 28)
            .foregroundStyle(isActive || isHovered ? activeFg : Color.secondary)
            .background(isActive ? activeBg : (isHovered ? hoverBg : Color.clear), in: Capsule())
            .overlay(alignment: .topTrailing) {
                if showBadgeDot {
                    Circle()
                        .fill(Color.orange)
                        .frame(width: 5, height: 5)
                        .offset(x: -5, y: 5)
                }
            }
            .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .onHover { isHovered = $0 }
    }
}

/// 1:1 Floating Concentric macOS 27 Liquid Glass Sidebar (`solir.sidebar`, matching `SidebarView.swift`)
struct SolirFloatingSidebarPane: View {
    let registry: SolirNativeComponentRegistry
    let sessions: [SolirSessionProjection]
    let allSessions: [SolirSessionProjection]
    let projects: [SolirProjectProjection]
    @Binding var searchText: String
    let pendingCount: Int
    let onCollapse: () -> Void
    @Environment(\.colorScheme) private var colorScheme

    private var sidebarTint: Color {
        colorScheme == .dark
            ? Color(red: 22 / 255, green: 22 / 255, blue: 24 / 255).opacity(0.55)
            : Color(red: 252 / 255, green: 249 / 255, blue: 243 / 255).opacity(0.72)
    }

    private var activeRowBg: Color {
        colorScheme == .dark
            ? Color.white.opacity(0.09)
            : Color(red: 22 / 255, green: 21 / 255, blue: 19 / 255).opacity(0.09)
    }

    private var brandAccent: Color {
        colorScheme == .dark
            ? Color(red: 244 / 255, green: 244 / 255, blue: 245 / 255)
            : Color(red: 22 / 255, green: 21 / 255, blue: 19 / 255)
    }

    var body: some View {
        let paneShape = RoundedRectangle(cornerRadius: 20, style: .continuous)

        VStack(spacing: 0) {
            // Top bar concentric with macOS traffic lights (y=28pt centerline inside 10pt-inset card)
            HStack(spacing: 4) {
                Spacer().frame(width: 72)
                Spacer()

                Button {
                    registry.dispatchIntent(["kind": "session.create", "title": registry.i18n.t(.sidebarNewChat)])
                } label: {
                    Image(systemName: "square.and.pencil")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(.secondary)
                        .frame(width: 28, height: 28)
                }
                .buttonStyle(.plain)
                .help(registry.i18n.t(.sidebarNewChat))

                Button(action: onCollapse) {
                    Image(systemName: "sidebar.leading")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(.secondary)
                        .frame(width: 28, height: 28)
                }
                .buttonStyle(.plain)
                .help(registry.i18n.t(.toolbarCollapseSidebar))
            }
            .frame(height: 36)
            .padding(.horizontal, 10)
            .padding(.bottom, 4)
            .background(SolirTitlebarDragZoomRegion())

            // "+ New Chat" & Search capsule
            VStack(spacing: 7) {
                Button {
                    registry.dispatchIntent(["kind": "session.create", "title": registry.i18n.t(.sidebarNewChat)])
                } label: {
                    HStack(spacing: 7) {
                        Image(systemName: "plus")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(brandAccent)
                        Text(registry.i18n.t(.sidebarNewChat))
                            .font(.system(size: 12.5, weight: .medium))
                        Spacer()
                    }
                    .foregroundStyle(.primary)
                    .padding(.horizontal, 11)
                    .frame(height: 32)
                    .background(Color.primary.opacity(0.06), in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .stroke(Color.primary.opacity(0.09), lineWidth: 1)
                    )
                }
                .buttonStyle(.plain)

                HStack(spacing: 6) {
                    Image(systemName: "magnifyingglass")
                        .font(.system(size: 11.5))
                        .foregroundStyle(.tertiary)
                    TextField(registry.i18n.t(.sidebarSearchPlaceholder), text: $searchText)
                        .textFieldStyle(.plain)
                        .font(.system(size: 12.5))
                }
                .padding(.horizontal, 11)
                .frame(height: 30)
                .background(Color.primary.opacity(0.05), in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .stroke(Color.primary.opacity(0.08), lineWidth: 1)
                )
            }
            .padding(.horizontal, 10)
            .padding(.bottom, 10)

            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    VStack(alignment: .leading, spacing: 3) {
                        Text(registry.i18n.t(.sidebarQuickChats).uppercased())
                            .font(.system(size: 10.5, weight: .semibold))
                            .foregroundStyle(.tertiary)
                            .padding(.horizontal, 8)
                            .padding(.bottom, 2)

                        if sessions.isEmpty {
                            Text(registry.i18n.t(.sidebarNoChatsYet))
                                .font(.system(size: 12))
                                .foregroundStyle(.tertiary)
                                .padding(.horizontal, 9)
                                .padding(.vertical, 6)
                        } else {
                            ForEach(sessions) { sess in
                                SolirSidebarSessionRow(
                                    registry: registry,
                                    sess: sess,
                                    isActive: sess.id == registry.projection.activeSessionId,
                                    activeRowBg: activeRowBg
                                )
                            }
                        }
                    }

                    VStack(alignment: .leading, spacing: 3) {
                        HStack {
                            Text(registry.i18n.t(.sidebarWorkspaces).uppercased())
                                .font(.system(size: 10.5, weight: .semibold))
                                .foregroundStyle(.tertiary)
                            Spacer()
                            Button {
                                registry.dispatchIntent(["kind": "ui.setNewProjectDialog", "open": true])
                            } label: {
                                Image(systemName: "plus")
                                    .font(.system(size: 10.5, weight: .semibold))
                                    .foregroundStyle(.secondary)
                                    .frame(width: 20, height: 20)
                                    .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            .help(registry.i18n.t(.sidebarAddProjectAria))
                        }
                        .padding(.horizontal, 8)
                        .padding(.bottom, 2)

                        if projects.isEmpty {
                            Button {
                                registry.dispatchIntent(["kind": "ui.setNewProjectDialog", "open": true])
                            } label: {
                                HStack(spacing: 6) {
                                    Image(systemName: "folder.badge.plus")
                                        .font(.system(size: 11.5))
                                        .foregroundStyle(.secondary)
                                    Text(registry.i18n.t(.sidebarNoProjectsYet))
                                        .font(.system(size: 12))
                                        .foregroundStyle(.secondary)
                                    Spacer()
                                }
                                .padding(.horizontal, 9)
                                .padding(.vertical, 6)
                                .contentShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
                            }
                            .buttonStyle(.plain)
                        } else {
                            ForEach(projects) { proj in
                                SolirSidebarProjectRow(
                                    registry: registry,
                                    proj: proj,
                                    allSessions: allSessions,
                                    isActive: proj.id == registry.projection.activeProjectId,
                                    activeRowBg: activeRowBg,
                                    brandAccent: brandAccent
                                )
                            }
                        }
                    }
                }
                .padding(.horizontal, 8)
            }

            // Bottom Settings footer (flush-left Settings, trailing Pending badge when active)
            HStack(spacing: 8) {
                Button {
                    registry.dispatchIntent(["kind": "nav.setTab", "tab": "settings"])
                } label: {
                    let isSettingsActive = registry.projection.activeTab == "settings"
                    HStack(spacing: 5) {
                        Image(systemName: "gearshape")
                            .font(.system(size: 12))
                        Text(registry.i18n.t(.sidebarSettings))
                            .font(.system(size: 12.5, weight: isSettingsActive ? .semibold : .medium))
                    }
                    .foregroundStyle(isSettingsActive ? .primary : .secondary)
                    .padding(.horizontal, 8)
                    .frame(height: 28)
                    .background(
                        isSettingsActive ? activeRowBg : Color.clear,
                        in: RoundedRectangle(cornerRadius: 8, style: .continuous)
                    )
                    .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                }
                .buttonStyle(.plain)

                Spacer(minLength: 4)

                if pendingCount > 0 {
                    Button {
                        registry.dispatchIntent(["kind": "ui.setWorkbenchTab", "tab": "tasks"])
                    } label: {
                        HStack(spacing: 5) {
                            Circle()
                                .fill(Color.red)
                                .frame(width: 6, height: 6)
                            Text(registry.i18n.tCount(one: .sidebarPendingCountOne, other: .sidebarPendingCountOther, count: pendingCount))
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundStyle(.red)
                        }
                        .padding(.horizontal, 8)
                        .frame(height: 24)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 8)
            .overlay(alignment: .top) {
                Rectangle().fill(Color.primary.opacity(0.08)).frame(height: 1)
            }
        }
        .clipShape(paneShape)
        .glassEffect(.regular.tint(sidebarTint), in: paneShape)
        .shadow(color: .black.opacity(colorScheme == .dark ? 0.18 : 0.10), radius: 18, y: 6)
        .padding(.top, 10)
        .padding(.bottom, 10)
        .padding(.leading, 10)
        .padding(.trailing, 8)
        .frame(width: 266)
    }
}

private struct SolirSidebarSessionRow: View {
    let registry: SolirNativeComponentRegistry
    let sess: SolirSessionProjection
    let isActive: Bool
    let activeRowBg: Color
    @State private var isHovered = false

    var body: some View {
        let rowBg = isActive ? activeRowBg : (isHovered ? Color.primary.opacity(0.05) : Color.clear)
        Button {
            registry.dispatchIntent(["kind": "session.select", "sessionId": sess.id])
        } label: {
            HStack(spacing: 6) {
                Text(sess.title)
                    .lineLimit(1)
                    .font(.system(size: 12.5, weight: isActive ? .semibold : .regular))
                    .foregroundStyle(isActive ? .primary : .secondary)
                Spacer(minLength: 4)
                Text(sess.cli)
                    .font(.system(size: 10, design: .monospaced))
                    .foregroundStyle(.tertiary)
                    .opacity(isHovered ? 0 : 1)
            }
            .padding(.horizontal, 9)
            .frame(height: 30)
            .background(rowBg, in: RoundedRectangle(cornerRadius: 9, style: .continuous))
            .contentShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
        }
        .buttonStyle(.plain)
        .overlay(alignment: .trailing) {
            Button {
                registry.dispatchIntent([
                    "kind": "session.setArchived",
                    "sessionId": sess.id,
                    "archived": true,
                ])
            } label: {
                Image(systemName: "archivebox")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(.secondary)
                    .frame(width: 24, height: 24)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .help(registry.i18n.t(.sidebarArchiveChat))
            .padding(.trailing, 5)
            .opacity(isHovered ? 1 : 0)
            .allowsHitTesting(isHovered)
        }
        .onHover { hovering in
            withAnimation(.easeInOut(duration: 0.12)) {
                isHovered = hovering
            }
        }
        .contextMenu {
            Button {
                registry.dispatchIntent(["kind": "session.select", "sessionId": sess.id])
            } label: {
                Label(registry.i18n.t(.sidebarOpenChat), systemImage: "bubble.left")
            }
            Button {
                registry.dispatchIntent([
                    "kind": "session.setArchived",
                    "sessionId": sess.id,
                    "archived": true,
                ])
            } label: {
                Label(registry.i18n.t(.sidebarArchiveChat), systemImage: "archivebox")
            }
            Divider()
            Button(role: .destructive) {
                registry.dispatchIntent(["kind": "session.delete", "sessionId": sess.id])
            } label: {
                Label(registry.i18n.t(.sidebarDeleteChat), systemImage: "trash")
            }
        }
    }
}

private struct SolirSidebarProjectRow: View {
    let registry: SolirNativeComponentRegistry
    let proj: SolirProjectProjection
    let allSessions: [SolirSessionProjection]
    let isActive: Bool
    let activeRowBg: Color
    let brandAccent: Color
    @State private var isHovered = false
    @State private var isExpanded = true

    private var projectSessions: [SolirSessionProjection] {
        allSessions.filter { $0.projectId == proj.id }
    }

    private var mainSession: SolirSessionProjection? {
        if let mainId = proj.mainSessionId,
           let match = projectSessions.first(where: { $0.id == mainId }) {
            return match
        }
        return projectSessions.first(where: { ($0.parentSessionId ?? "").isEmpty && $0.worktreeMode != "worktree" })
    }

    private var childThreads: [SolirSessionProjection] {
        let mainId = mainSession?.id
        return projectSessions.filter { $0.id != mainId }
    }

    private func createThread() {
        isExpanded = true
        var payload: [String: Any] = [
            "kind": "session.create",
            "projectId": proj.id,
            "useWorktree": proj.isGitRepo ?? true,
            "title": "Thread #\(childThreads.count + 1)",
        ]
        if let mainId = mainSession?.id {
            payload["parentSessionId"] = mainId
        }
        registry.dispatchIntent(payload)
    }

    var body: some View {
        let rowBg = isActive ? activeRowBg : (isHovered ? Color.primary.opacity(0.05) : Color.clear)
        let dirCount = proj.dirs?.count ?? 1
        let resolvedDirs = (proj.dirs?.isEmpty == false) ? (proj.dirs ?? [proj.dir]) : [proj.dir]
        let dirTooltip = resolvedDirs.joined(separator: "\n")

        VStack(alignment: .leading, spacing: 2) {
            HStack(spacing: 2) {
                Button {
                    withAnimation(.easeInOut(duration: 0.14)) {
                        isExpanded.toggle()
                    }
                } label: {
                    Image(systemName: isExpanded ? "chevron.down" : "chevron.right")
                        .font(.system(size: 9.5, weight: .semibold))
                        .foregroundStyle(.tertiary)
                        .frame(width: 16, height: 24)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)

                Button {
                    registry.dispatchIntent(["kind": "project.select", "projectId": proj.id])
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: "folder")
                            .font(.system(size: 12))
                            .foregroundStyle(isActive ? brandAccent : .secondary)
                        Text(proj.name)
                            .lineLimit(1)
                            .font(.system(size: 12.5, weight: isActive ? .semibold : .regular))
                            .foregroundStyle(isActive ? .primary : .secondary)
                        Spacer(minLength: 4)
                        HStack(spacing: 5) {
                            if dirCount > 1 {
                                Text("\(dirCount) \(registry.i18n.t(.sidebarDirsUnit))")
                                    .font(.system(size: 10, design: .monospaced))
                                    .foregroundStyle(.secondary)
                            }
                            Text(proj.branch)
                                .font(.system(size: 10, design: .monospaced))
                                .foregroundStyle(.tertiary)
                        }
                        .opacity(isHovered ? 0 : 1)
                    }
                    .padding(.trailing, 9)
                    .frame(maxWidth: .infinity)
                    .frame(height: 30)
                    .contentShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
                }
                .buttonStyle(.plain)
            }
            .padding(.leading, 4)
            .background(rowBg, in: RoundedRectangle(cornerRadius: 9, style: .continuous))
            .overlay(alignment: .trailing) {
                HStack(spacing: 2) {
                    Button(action: createThread) {
                        Image(systemName: "plus")
                            .font(.system(size: 10.5, weight: .semibold))
                            .foregroundStyle(.secondary)
                            .frame(width: 22, height: 22)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .help(registry.t("New Thread", "新建线程"))

                    Button {
                        registry.dispatchIntent([
                            "kind": "project.setArchived",
                            "projectId": proj.id,
                            "archived": true,
                        ])
                    } label: {
                        Image(systemName: "archivebox")
                            .font(.system(size: 10.5, weight: .medium))
                            .foregroundStyle(.secondary)
                            .frame(width: 22, height: 22)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .help(registry.i18n.t(.sidebarArchiveProject))
                }
                .padding(.trailing, 5)
                .opacity(isHovered ? 1 : 0)
                .allowsHitTesting(isHovered)
            }
            .help(dirTooltip)
            .onHover { hovering in
                withAnimation(.easeInOut(duration: 0.12)) {
                    isHovered = hovering
                }
            }
            .contextMenu {
                Button(registry.i18n.t(.sidebarOpenProject)) {
                    registry.dispatchIntent(["kind": "project.select", "projectId": proj.id])
                }
                Button {
                    createThread()
                } label: {
                    Label(registry.t("New Thread", "新建线程"), systemImage: "plus")
                }
                Button {
                    registry.dispatchIntent([
                        "kind": "project.setArchived",
                        "projectId": proj.id,
                        "archived": true,
                    ])
                } label: {
                    Label(registry.i18n.t(.sidebarArchiveProject), systemImage: "archivebox")
                }
                Divider()
                Button(role: .destructive) {
                    registry.dispatchIntent(["kind": "project.delete", "projectId": proj.id])
                } label: {
                    Label(registry.i18n.t(.sidebarDeleteProject), systemImage: "trash")
                }
            }

            if isExpanded && (mainSession != nil || !childThreads.isEmpty) {
                VStack(alignment: .leading, spacing: 2) {
                    if let main = mainSession {
                        SolirSidebarProjectMainChatRow(
                            registry: registry,
                            sess: main,
                            isActive: main.id == registry.projection.activeSessionId,
                            activeRowBg: activeRowBg
                        )
                    }
                    ForEach(childThreads) { th in
                        SolirSidebarProjectThreadRow(
                            registry: registry,
                            sess: th,
                            isActive: th.id == registry.projection.activeSessionId,
                            activeRowBg: activeRowBg
                        )
                    }
                }
                .padding(.leading, 14)
                .overlay(alignment: .leading) {
                    Rectangle()
                        .fill(Color.primary.opacity(0.09))
                        .frame(width: 1)
                        .padding(.leading, 10)
                        .padding(.vertical, 2)
                }
            }
        }
        .onChange(of: isActive) { _, active in
            if active { isExpanded = true }
        }
    }
}

private struct SolirSidebarProjectMainChatRow: View {
    let registry: SolirNativeComponentRegistry
    let sess: SolirSessionProjection
    let isActive: Bool
    let activeRowBg: Color
    @State private var isHovered = false

    var body: some View {
        let rowBg = isActive ? activeRowBg : (isHovered ? Color.primary.opacity(0.05) : Color.clear)
        Button {
            registry.dispatchIntent(["kind": "session.select", "sessionId": sess.id])
        } label: {
            HStack(spacing: 6) {
                Image(systemName: "bubble.left.and.bubble.right")
                    .font(.system(size: 10.5))
                    .foregroundStyle(isActive ? .primary : .secondary)
                Text(registry.t("Main Chat", "主对话"))
                    .lineLimit(1)
                    .font(.system(size: 12, weight: isActive ? .semibold : .regular))
                    .foregroundStyle(isActive ? .primary : .secondary)
                if sess.running == true {
                    Circle()
                        .fill(Color.green)
                        .frame(width: 6, height: 6)
                }
                Spacer(minLength: 4)
                Text(sess.cli)
                    .font(.system(size: 9.5, design: .monospaced))
                    .foregroundStyle(.tertiary)
            }
            .padding(.horizontal, 8)
            .frame(maxWidth: .infinity)
            .frame(height: 26)
            .background(rowBg, in: RoundedRectangle(cornerRadius: 7, style: .continuous))
            .contentShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
        }
        .buttonStyle(.plain)
        .onHover { isHovered = $0 }
    }
}

private struct SolirSidebarProjectThreadRow: View {
    let registry: SolirNativeComponentRegistry
    let sess: SolirSessionProjection
    let isActive: Bool
    let activeRowBg: Color
    @State private var isHovered = false

    private var isWorktree: Bool {
        sess.worktreeMode == "worktree"
    }

    private var caption: String {
        if let branch = sess.branch, !branch.isEmpty {
            return branch.replacingOccurrences(of: "solir/", with: "")
        }
        return sess.cli
    }

    var body: some View {
        let rowBg = isActive ? activeRowBg : (isHovered ? Color.primary.opacity(0.05) : Color.clear)
        Button {
            registry.dispatchIntent(["kind": "session.select", "sessionId": sess.id])
        } label: {
            HStack(spacing: 6) {
                Image(systemName: isWorktree ? "arrow.triangle.branch" : "bubble.left")
                    .font(.system(size: 10.5))
                    .foregroundStyle(isActive ? .primary : .secondary)
                Text(sess.title)
                    .lineLimit(1)
                    .font(.system(size: 12, weight: isActive ? .semibold : .regular))
                    .foregroundStyle(isActive ? .primary : .secondary)
                if sess.running == true {
                    Circle()
                        .fill(Color.green)
                        .frame(width: 6, height: 6)
                }
                Spacer(minLength: 4)
                Text(caption)
                    .lineLimit(1)
                    .font(.system(size: 9.5, design: .monospaced))
                    .foregroundStyle(.tertiary)
                    .opacity(isHovered ? 0 : 1)
            }
            .padding(.horizontal, 8)
            .frame(maxWidth: .infinity)
            .frame(height: 26)
            .background(rowBg, in: RoundedRectangle(cornerRadius: 7, style: .continuous))
            .contentShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
        }
        .buttonStyle(.plain)
        .overlay(alignment: .trailing) {
            Button {
                registry.dispatchIntent([
                    "kind": "session.setArchived",
                    "sessionId": sess.id,
                    "archived": true,
                ])
            } label: {
                Image(systemName: "archivebox")
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(.secondary)
                    .frame(width: 20, height: 20)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .help(registry.i18n.t(.sidebarArchiveChat))
            .padding(.trailing, 4)
            .opacity(isHovered ? 1 : 0)
            .allowsHitTesting(isHovered)
        }
        .onHover { isHovered = $0 }
        .contextMenu {
            Button(registry.i18n.t(.sidebarOpenChat)) {
                registry.dispatchIntent(["kind": "session.select", "sessionId": sess.id])
            }
            if isWorktree {
                Button {
                    registry.dispatchIntent([
                        "kind": "session.merge",
                        "sessionId": sess.id,
                        "cleanupWorktree": false,
                    ])
                } label: {
                    Label(registry.t("Merge to Main", "合并到主分支"), systemImage: "arrow.triangle.merge")
                }
            }
            Button {
                registry.dispatchIntent([
                    "kind": "session.setArchived",
                    "sessionId": sess.id,
                    "archived": true,
                ])
            } label: {
                Label(registry.i18n.t(.sidebarArchiveChat), systemImage: "archivebox")
            }
            Divider()
            Button(role: .destructive) {
                registry.dispatchIntent(["kind": "session.delete", "sessionId": sess.id])
            } label: {
                Label(registry.i18n.t(.sidebarDeleteChat), systemImage: "trash")
            }
        }
    }
}

/// Layer 2 Native SecuritySurface (`solir.security-modal`, INV-09)
struct SolirNativeSecurityApprovalSheet: View {
    let approval: SolirApprovalProjection
    let registry: SolirNativeComponentRegistry
    @State private var isSubmitting = false

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            Label(registry.i18n.t(.approvalTitle), systemImage: "exclamationmark.shield.fill")
                .font(.system(size: 16, weight: .semibold))
                .foregroundStyle(.red)

            Text(approval.title)
                .font(.system(size: 15, weight: .medium))

            VStack(alignment: .leading, spacing: 6) {
                LabeledContent(registry.i18n.t(.approvalActionLabel), value: approval.action)
                LabeledContent(registry.i18n.t(.approvalImpactScopeLabel), value: approval.impactScope)
                LabeledContent(registry.i18n.t(.approvalChannelLabel), value: approval.channel)
            }
            .font(.system(size: 12))
            .padding(12)
            .background(Color.secondary.opacity(0.08), in: RoundedRectangle(cornerRadius: 10))

            Text(registry.i18n.t(.approvalDescription))
                .font(.system(size: 11.5))
                .foregroundStyle(.secondary)

            HStack {
                if approval.status != "pending" {
                    Spacer()
                    Button(registry.i18n.t(.workbenchCloseAria)) {
                        registry.dispatchIntent(["kind": "approval.openModal", "approvalId": NSNull()])
                    }
                    .buttonStyle(.borderedProminent)
                } else {
                    Button(registry.i18n.t(.approvalDeferButton)) {
                        registry.dispatchIntent(["kind": "approval.openModal", "approvalId": NSNull()])
                    }
                    .buttonStyle(.bordered)
                    .disabled(isSubmitting)

                    Spacer()

                    Button(registry.i18n.t(.approvalRejectButton), role: .destructive) {
                        resolve(decision: "rejected", comment: "Rejected in native security modal")
                    }
                    .buttonStyle(.bordered)
                    .disabled(isSubmitting)

                    Button(isSubmitting ? registry.i18n.t(.approvalAwaitingSignature) : registry.i18n.t(.approvalApproveButton)) {
                        resolve(decision: "approved", comment: "Approved in native security modal")
                    }
                    .buttonStyle(.borderedProminent)
                    .disabled(isSubmitting)
                }
            }
        }
        .padding(22)
        .frame(width: 460)
        .onChange(of: approval.id) { _, _ in
            isSubmitting = false
        }
    }

    private func resolve(decision: String, comment: String) {
        guard !isSubmitting else { return }
        isSubmitting = true
        registry.dispatchIntent([
            "kind": "approval.resolve",
            "approvalId": approval.id,
            "decision": decision,
            "actor": "macOS Native Owner",
            "comment": comment,
            "idempotencyKey": "mac-ap-\(approval.id)-\(UUID().uuidString.prefix(8))",
        ])
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 2_500_000_000)
            isSubmitting = false
        }
    }
}
