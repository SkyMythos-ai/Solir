import SwiftUI

enum SolirSlashItem: Identifiable, Equatable {
    case skill(SolirSkillProjection)
    case mcp(SolirMCPServerProjection)

    var id: String {
        switch self {
        case .skill(let s): return "skill:\(s.id)"
        case .mcp(let m): return "mcp:\(m.id)"
        }
    }

    var name: String {
        switch self {
        case .skill(let s): return s.name
        case .mcp(let m): return m.name
        }
    }

    var isSkill: Bool {
        if case .skill = self { return true }
        return false
    }
}

enum SolirSlashQueryParser {
    /// Extracts active `/` slash filter query when the draft ends with `/<token>` (start of text or after whitespace).
    static func extractTrailingQuery(from draft: String) -> String? {
        guard let slashIdx = draft.lastIndex(of: "/") else { return nil }
        if slashIdx > draft.startIndex {
            let prevChar = draft[draft.index(before: slashIdx)]
            if !prevChar.isWhitespace && !prevChar.isNewline {
                return nil
            }
        }
        let afterSlash = String(draft[draft.index(after: slashIdx)...])
        if afterSlash.contains(where: { $0.isWhitespace || $0.isNewline }) {
            return nil
        }
        return afterSlash
    }

    static func stripTrailingSlashToken(from draft: String) -> String {
        guard let slashIdx = draft.lastIndex(of: "/"),
              extractTrailingQuery(from: draft) != nil else {
            return draft
        }
        return String(draft[..<slashIdx])
    }

    static func filteredItems(
        query: String,
        skills: [SolirSkillProjection],
        mcps: [SolirMCPServerProjection]
    ) -> [SolirSlashItem] {
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let matchedSkills = skills
            .filter { $0.enabled }
            .filter { q.isEmpty || $0.name.lowercased().contains(q) || $0.desc.lowercased().contains(q) }
            .map { SolirSlashItem.skill($0) }
        let matchedMcps = mcps
            .filter { $0.enabled }
            .filter {
                q.isEmpty
                    || $0.name.lowercased().contains(q)
                    || ($0.source ?? "").lowercased().contains(q)
                    || ($0.command ?? "").lowercased().contains(q)
            }
            .map { SolirSlashItem.mcp($0) }
        return matchedSkills + matchedMcps
    }
}

/// Floating Slash Command Palette for `/` mounting Skills (`~/.agents/skills`, `~/.claude/skills`)
/// and local MCP servers (`~/.claude.json`, `~/.codex/config.toml`, persisted servers).
struct SolirSlashPickerView: View {
    let registry: SolirNativeComponentRegistry
    let query: String
    let items: [SolirSlashItem]
    @Binding var selectedIndex: Int
    let accentColor: Color
    let onSelect: (SolirSlashItem) -> Void
    let onDismiss: () -> Void

    @Environment(\.colorScheme) private var colorScheme
    @State private var hoveredID: String?

    private var skillItems: [(idx: Int, skill: SolirSkillProjection)] {
        items.enumerated().compactMap { offset, item in
            if case .skill(let s) = item { return (offset, s) }
            return nil
        }
    }

    private var mcpItems: [(idx: Int, mcp: SolirMCPServerProjection)] {
        items.enumerated().compactMap { offset, item in
            if case .mcp(let m) = item { return (offset, m) }
            return nil
        }
    }

    private var cardBg: Color {
        colorScheme == .dark
            ? Color(red: 28 / 255, green: 28 / 255, blue: 31 / 255).opacity(0.96)
            : Color(red: 252 / 255, green: 249 / 255, blue: 244 / 255).opacity(0.97)
    }

    private var borderStroke: Color {
        colorScheme == .dark ? Color.white.opacity(0.11) : Color.black.opacity(0.09)
    }

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: 16, style: .continuous)

        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 8) {
                Image(systemName: "slash.circle")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(.secondary)
                Text(registry.t("Mount Skill or MCP", "选择 Skill 或 MCP"))
                    .font(.system(size: 12, weight: .semibold))
                if !query.isEmpty {
                    Text("/\(query)")
                        .font(.system(size: 11, weight: .medium, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2)
                        .background(Color.primary.opacity(0.06), in: Capsule())
                }
                Spacer()
                Text("↑↓ · ↵ · Esc")
                    .font(.system(size: 10.5, design: .monospaced))
                    .foregroundStyle(.tertiary)
                Button(action: onDismiss) {
                    Image(systemName: "xmark")
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(.secondary)
                        .frame(width: 20, height: 20)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 9)

            Divider()

            if items.isEmpty {
                VStack(spacing: 4) {
                    Text(registry.t("No matching Skills or MCP servers", "未匹配到可用的 Skill 或 MCP"))
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(.secondary)
                    Text(registry.t("Skills load from ~/.agents/skills & ~/.claude/skills; MCPs from CLI configs.", "Skill 来自 ~/.agents/skills 与 ~/.claude/skills；MCP 自动读取本机 CLI 配置。"))
                        .font(.system(size: 11))
                        .foregroundStyle(.tertiary)
                        .multilineTextAlignment(.center)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 20)
                .padding(.horizontal, 12)
            } else {
                ScrollViewReader { proxy in
                    ScrollView {
                        VStack(alignment: .leading, spacing: 2) {
                            if !skillItems.isEmpty {
                                sectionHeader(registry.t("Skills", "技能 Skills"), count: skillItems.count)
                                ForEach(skillItems, id: \.skill.id) { entry in
                                    let mounted = registry.projection.composerMountedSkills.contains(entry.skill.name)
                                    rowView(
                                        itemID: "skill:\(entry.skill.id)",
                                        index: entry.idx,
                                        icon: "sparkles",
                                        title: entry.skill.name,
                                        subtitle: entry.skill.desc,
                                        tag: entry.skill.source,
                                        mounted: mounted,
                                        item: .skill(entry.skill)
                                    )
                                }
                            }

                            if !mcpItems.isEmpty {
                                sectionHeader(registry.t("MCP Servers", "MCP 服务"), count: mcpItems.count)
                                    .padding(.top, skillItems.isEmpty ? 0 : 6)
                                ForEach(mcpItems, id: \.mcp.id) { entry in
                                    let mounted = registry.projection.composerMountedMcps.contains(entry.mcp.name)
                                    let detail = entry.mcp.url ?? entry.mcp.command ?? entry.mcp.sourceType
                                    rowView(
                                        itemID: "mcp:\(entry.mcp.id)",
                                        index: entry.idx,
                                        icon: "puzzlepiece.extension",
                                        title: entry.mcp.name,
                                        subtitle: detail,
                                        tag: entry.mcp.source ?? entry.mcp.sourceType,
                                        mounted: mounted,
                                        item: .mcp(entry.mcp)
                                    )
                                }
                            }
                        }
                        .padding(6)
                    }
                    .frame(maxHeight: 250)
                    .onChange(of: selectedIndex) { _, idx in
                        if idx >= 0 && idx < items.count {
                            proxy.scrollTo(items[idx].id, anchor: .center)
                        }
                    }
                }
            }
        }
        .frame(maxWidth: 520)
        .background(cardBg, in: shape)
        .overlay(shape.stroke(borderStroke, lineWidth: 1))
        .shadow(color: .black.opacity(colorScheme == .dark ? 0.36 : 0.14), radius: 18, y: 6)
    }

    private func sectionHeader(_ title: String, count: Int) -> some View {
        HStack {
            Text(title)
                .font(.system(size: 10.5, weight: .semibold))
                .foregroundStyle(.secondary)
            Spacer()
            Text("\(count)")
                .font(.system(size: 10, design: .monospaced))
                .foregroundStyle(.tertiary)
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 3)
    }

    private func rowView(
        itemID: String,
        index: Int,
        icon: String,
        title: String,
        subtitle: String,
        tag: String,
        mounted: Bool,
        item: SolirSlashItem
    ) -> some View {
        let isFocused = index == selectedIndex
        let isHovered = hoveredID == itemID

        return Button {
            onSelect(item)
        } label: {
            HStack(spacing: 9) {
                Image(systemName: icon)
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(mounted ? accentColor : .secondary)
                    .frame(width: 18)

                VStack(alignment: .leading, spacing: 1) {
                    Text(title)
                        .font(.system(size: 12.5, weight: mounted || isFocused ? .semibold : .medium))
                        .foregroundStyle(.primary)
                        .lineLimit(1)
                    if !subtitle.isEmpty {
                        Text(subtitle)
                            .font(.system(size: 11))
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    }
                }

                Spacer(minLength: 8)

                if !tag.isEmpty {
                    Text(tag)
                        .font(.system(size: 10, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2)
                        .background(Color.primary.opacity(0.05), in: Capsule())
                }

                Image(systemName: mounted ? "checkmark.circle.fill" : "plus.circle")
                    .font(.system(size: 13))
                    .foregroundStyle(mounted ? Color.green : Color.secondary.opacity(0.55))
            }
            .padding(.horizontal, 9)
            .padding(.vertical, 6)
            .background(
                (isFocused || isHovered) ? Color.primary.opacity(0.08) : Color.clear,
                in: RoundedRectangle(cornerRadius: 9, style: .continuous)
            )
            .contentShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
        }
        .buttonStyle(.plain)
        .id(itemID)
        .onHover { inside in
            hoveredID = inside ? itemID : (hoveredID == itemID ? nil : hoveredID)
        }
    }
}
