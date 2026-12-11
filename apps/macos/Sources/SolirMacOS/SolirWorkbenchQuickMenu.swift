import SwiftUI

/// Clean Antigravity-grade floating Overview card toggled strictly by the `[⊞]` button.
/// Structure:
/// - Quiet header (`Overview` + `⋮` overflow menu for Side Chat, Browser, Approvals, Plugins)
/// - Crisp flat main rows (`Review +N -M`, `Files`, `Terminal`, `MCP >`)
/// - Single hairline divider above a quiet `Threads [count]` footer row (expandable when active)
struct SolirWorkbenchQuickMenu: View {
    let registry: SolirNativeComponentRegistry
    let tabStore: SolirWorkbenchTabStore
    let pendingApprovalCount: Int
    let onSelectReview: () -> Void
    let onSelectThread: (String) -> Void
    let onSelectSessionMcp: () -> Void
    let onSelectApprovals: () -> Void
    let onSelectFiles: () -> Void
    let onSelectTerminal: () -> Void
    let onSelectBrowser: () -> Void
    let onSelectSideChat: () -> Void
    let onSelectPlugins: () -> Void

    @Environment(\.colorScheme) private var colorScheme
    @State private var hoveredID: String?
    @State private var threadsExpanded = true

    private var totalAdded: Int {
        registry.projection.diffs.reduce(0) { $0 + $1.added }
    }

    private var totalDeleted: Int {
        registry.projection.diffs.reduce(0) { $0 + $1.deleted }
    }

    private var threads: [SolirSessionThreadProjection] {
        registry.projection.sessionThreads ?? []
    }

    private var mcpUsage: [SolirSessionMcpUsageProjection] {
        registry.projection.sessionMcpUsage ?? []
    }

    private var isDarkNow: Bool {
        if registry.projection.themePreference == .dark { return true }
        if registry.projection.themePreference == .light { return false }
        return colorScheme == .dark
    }

    private var cardBg: Color {
        isDarkNow
            ? Color(red: 28 / 255, green: 28 / 255, blue: 31 / 255).opacity(0.98)
            : Color.white.opacity(0.98)
    }

    private var borderStroke: Color {
        isDarkNow ? Color.white.opacity(0.11) : Color.black.opacity(0.08)
    }

    private var dividerColor: Color {
        isDarkNow ? Color.white.opacity(0.09) : Color.black.opacity(0.07)
    }

    private var activeBg: Color {
        isDarkNow ? Color.white.opacity(0.085) : Color.black.opacity(0.055)
    }

    private func isActiveKind(_ match: (SolirWorkbenchTabKind) -> Bool) -> Bool {
        guard registry.projection.workbenchOpen, let active = tabStore.activeTab else { return false }
        return match(active.kind)
    }

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: 16, style: .continuous)

        VStack(alignment: .leading, spacing: 0) {
            headerRow
                .padding(.horizontal, 14)
                .padding(.top, 11)
                .padding(.bottom, 5)

            VStack(alignment: .leading, spacing: 2) {
                overviewRow(
                    id: "review",
                    icon: "doc.text.magnifyingglass",
                    title: registry.t("Review", "变更审查"),
                    isActive: isActiveKind { $0 == .diff },
                    inlineContent: {
                        if !registry.projection.diffs.isEmpty {
                            HStack(spacing: 5) {
                                Text("+\(totalAdded)")
                                    .foregroundStyle(Color(red: 34 / 255, green: 139 / 255, blue: 74 / 255))
                                Text("-\(totalDeleted)")
                                    .foregroundStyle(Color(red: 205 / 255, green: 56 / 255, blue: 56 / 255))
                            }
                            .font(.system(size: 13, weight: .regular).monospacedDigit())
                        }
                    },
                    trailingContent: { EmptyView() },
                    action: onSelectReview
                )

                overviewRow(
                    id: "files",
                    icon: "doc",
                    title: registry.t("Files", "文件"),
                    isActive: isActiveKind { $0 == .files },
                    inlineContent: { EmptyView() },
                    trailingContent: { EmptyView() },
                    action: onSelectFiles
                )

                overviewRow(
                    id: "terminal",
                    icon: "terminal",
                    title: registry.t("Terminal", "终端"),
                    isActive: isActiveKind {
                        if case .terminal = $0 { return true }
                        return false
                    },
                    inlineContent: {
                        if tabStore.openTerminalCount > 0 {
                            quietBadge("\(tabStore.openTerminalCount)")
                        }
                    },
                    trailingContent: { EmptyView() },
                    action: onSelectTerminal
                )

                overviewRow(
                    id: "mcp",
                    icon: "puzzlepiece.extension",
                    title: "MCP",
                    isActive: isActiveKind { $0 == .sessionMcp },
                    inlineContent: {
                        if !mcpUsage.isEmpty {
                            HStack(spacing: 4) {
                                quietBadge("\(mcpUsage.count)")
                                if mcpUsage.contains(where: { $0.hasError }) {
                                    Circle()
                                        .fill(Color.red)
                                        .frame(width: 5, height: 5)
                                }
                            }
                        }
                    },
                    trailingContent: {
                        Image(systemName: "chevron.right")
                            .font(.system(size: 10.5, weight: .medium))
                            .foregroundStyle(.tertiary)
                    },
                    action: onSelectSessionMcp
                )
            }
            .padding(.horizontal, 6)
            .padding(.bottom, 8)

            Rectangle()
                .fill(dividerColor)
                .frame(height: 1)

            footerSection
                .padding(.horizontal, 6)
                .padding(.vertical, 6)
        }
        .frame(width: 276)
        .background(cardBg, in: shape)
        .overlay(shape.stroke(borderStroke, lineWidth: 1))
        .shadow(color: .black.opacity(isDarkNow ? 0.42 : 0.10), radius: 20, y: 8)
    }

    private var headerRow: some View {
        HStack(spacing: 6) {
            Text(registry.t("Overview", "会话概览"))
                .font(.system(size: 12.5, weight: .medium))
                .foregroundStyle(.secondary)

            if registry.projection.isStreaming {
                Circle()
                    .fill(Color.green)
                    .frame(width: 5.5, height: 5.5)
            }

            Spacer()

            Menu {
                Button(action: onSelectSideChat) {
                    Label(registry.t("Side Chat", "旁路对话"), systemImage: "bubble.left.and.text.bubble.right")
                }
                Button(action: onSelectBrowser) {
                    Label(registry.t("Browser", "浏览器"), systemImage: "globe")
                }
                Button(action: onSelectApprovals) {
                    let label = pendingApprovalCount > 0
                        ? "\(registry.t("Approvals", "审批队列")) (\(pendingApprovalCount))"
                        : registry.t("Approvals", "审批队列")
                    Label(label, systemImage: "checklist")
                }
                Divider()
                Button(action: onSelectPlugins) {
                    Label(registry.t("Plugins & Skills", "技能与插件"), systemImage: "shippingbox")
                }
            } label: {
                Image(systemName: "ellipsis")
                    .font(.system(size: 12.5, weight: .medium))
                    .foregroundStyle(.secondary)
                    .rotationEffect(.degrees(90))
                    .frame(width: 24, height: 24)
                    .background(
                        hoveredID == "hdr-menu" ? activeBg : Color.clear,
                        in: RoundedRectangle(cornerRadius: 6, style: .continuous)
                    )
                    .contentShape(Rectangle())
            }
            .menuStyle(.borderlessButton)
            .menuIndicator(.hidden)
            .fixedSize()
            .onHover { inside in hoveredID = inside ? "hdr-menu" : (hoveredID == "hdr-menu" ? nil : hoveredID) }
        }
    }

    private var footerSection: some View {
        let hasRunning = threads.contains { $0.status == "running" }

        return VStack(alignment: .leading, spacing: 2) {
            HStack(spacing: 7) {
                Button {
                    if !threads.isEmpty {
                        withAnimation(.easeOut(duration: 0.15)) {
                            threadsExpanded.toggle()
                        }
                    }
                } label: {
                    HStack(spacing: 7) {
                        Text(registry.t("Threads", "子代理线程"))
                            .font(.system(size: 12.5, weight: .medium))
                            .foregroundStyle(.secondary)
                        quietBadge("\(threads.count)")
                        if hasRunning {
                            Circle()
                                .fill(Color.green)
                                .frame(width: 5, height: 5)
                        }
                        Spacer(minLength: 4)
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)

                if pendingApprovalCount > 0 {
                    Button(action: onSelectApprovals) {
                        Text("\(pendingApprovalCount)")
                            .font(.system(size: 10.5, weight: .semibold).monospacedDigit())
                            .foregroundStyle(Color.orange)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(Color.orange.opacity(0.14), in: Capsule())
                    }
                    .buttonStyle(.plain)
                    .help(registry.t("Pending Approvals", "待审批"))
                }

                if !threads.isEmpty {
                    Button {
                        withAnimation(.easeOut(duration: 0.15)) {
                            threadsExpanded.toggle()
                        }
                    } label: {
                        Image(systemName: threadsExpanded ? "chevron.down" : "chevron.right")
                            .font(.system(size: 9.5, weight: .semibold))
                            .foregroundStyle(.tertiary)
                            .frame(width: 18, height: 18)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, 10)
            .frame(height: 34)
            .background(
                hoveredID == "footer-threads" ? activeBg : Color.clear,
                in: RoundedRectangle(cornerRadius: 10, style: .continuous)
            )
            .onHover { inside in
                hoveredID = inside ? "footer-threads" : (hoveredID == "footer-threads" ? nil : hoveredID)
            }

            if !threads.isEmpty && threadsExpanded {
                ScrollView(.vertical, showsIndicators: false) {
                    VStack(alignment: .leading, spacing: 2) {
                        ForEach(threads) { th in
                            threadRow(th)
                        }
                    }
                }
                .frame(maxHeight: 160)
            }
        }
    }

    private func threadRow(_ th: SolirSessionThreadProjection) -> some View {
        let rowId = "th-\(th.id)"
        let isActive = isActiveKind { $0 == .thread(th.id) }
        let isHovered = hoveredID == rowId

        return Button {
            registry.dispatchIntent(["kind": "session.select", "sessionId": th.id])
            onSelectThread(th.id)
        } label: {
            HStack(spacing: 8) {
                Circle()
                    .fill(threadDotColor(th.status))
                    .frame(width: 5.5, height: 5.5)
                    .padding(.leading, 4)

                Text(th.title)
                    .font(.system(size: 12.5, weight: isActive ? .semibold : .regular))
                    .foregroundStyle(.primary)
                    .lineLimit(1)
                    .truncationMode(.tail)

                Spacer(minLength: 6)

                if th.added > 0 || th.deleted > 0 {
                    HStack(spacing: 4) {
                        Text("+\(th.added)")
                            .foregroundStyle(Color(red: 34 / 255, green: 139 / 255, blue: 74 / 255))
                        Text("-\(th.deleted)")
                            .foregroundStyle(Color(red: 205 / 255, green: 56 / 255, blue: 56 / 255))
                    }
                    .font(.system(size: 11).monospacedDigit())
                } else {
                    Text(th.employeeName ?? th.cli)
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundStyle(.tertiary)
                }

                Image(systemName: "chevron.right")
                    .font(.system(size: 9.5, weight: .semibold))
                    .foregroundStyle(.tertiary)
            }
            .padding(.horizontal, 10)
            .frame(height: 30)
            .background(
                (isActive || isHovered) ? activeBg : Color.clear,
                in: RoundedRectangle(cornerRadius: 8, style: .continuous)
            )
            .contentShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        }
        .buttonStyle(.plain)
        .onHover { inside in hoveredID = inside ? rowId : (hoveredID == rowId ? nil : hoveredID) }
    }

    private func overviewRow<InlineContent: View, TrailingContent: View>(
        id: String,
        icon: String,
        title: String,
        isActive: Bool,
        @ViewBuilder inlineContent: () -> InlineContent,
        @ViewBuilder trailingContent: () -> TrailingContent,
        action: @escaping () -> Void
    ) -> some View {
        let isHovered = hoveredID == id

        return Button(action: action) {
            HStack(spacing: 8) {
                Image(systemName: icon)
                    .font(.system(size: 14.5, weight: .regular))
                    .foregroundStyle(isActive ? .primary : .secondary)
                    .frame(width: 20, alignment: .center)

                Text(title)
                    .font(.system(size: 13.5, weight: .medium))
                    .foregroundStyle(.primary)
                    .lineLimit(1)

                inlineContent()

                Spacer(minLength: 8)

                trailingContent()
            }
            .padding(.horizontal, 10)
            .frame(height: 36)
            .background(
                (isActive || isHovered) ? activeBg : Color.clear,
                in: RoundedRectangle(cornerRadius: 10, style: .continuous)
            )
            .contentShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        }
        .buttonStyle(.plain)
        .onHover { inside in hoveredID = inside ? id : (hoveredID == id ? nil : hoveredID) }
    }

    private func quietBadge(_ text: String) -> some View {
        Text(text)
            .font(.system(size: 11, weight: .medium).monospacedDigit())
            .foregroundStyle(.secondary)
            .padding(.horizontal, 7)
            .padding(.vertical, 2)
            .background(Color.primary.opacity(0.06), in: Capsule())
    }

    private func threadDotColor(_ status: String) -> Color {
        switch status {
        case "running": return .green
        case "failed": return .red
        case "stopped": return .orange
        default: return .secondary
        }
    }
}
