import AppKit
import Observation
import SwiftUI

// MARK: - Terminal Tab & Session Models

@MainActor
@Observable
final class SolirTerminalTab: Identifiable {
    let id = UUID()
    var title: String
    var cwd: String
    var shellName: String
    var isRunning = false
    var exitCode: Int32? = nil
    var fontSize: CGFloat = 12.5
    var scrollOffset: Int = 0

    let buffer: SolirTerminalBuffer
    private var pty: SolirPTYProcess?
    private let shellPath: String

    @ObservationIgnored
    var onRedrawNeeded: (() -> Void)?

    init(shellPath: String, initialCwd: String) {
        self.shellPath = shellPath
        let name = URL(fileURLWithPath: shellPath).lastPathComponent
        let resolvedName = name.isEmpty ? "zsh" : name
        self.shellName = resolvedName
        self.title = resolvedName
        self.cwd = SolirPTYProcess.resolveValidDirectory(initialCwd)
        self.buffer = SolirTerminalBuffer(cols: 80, rows: 24)
        wireBufferCallbacks()
    }

    private func wireBufferCallbacks() {
        buffer.onReply = { [weak self] data in
            self?.pty?.write(data)
        }
        buffer.onTitleChange = { [weak self] nextTitle in
            let cleaned = nextTitle.trimmingCharacters(in: .whitespacesAndNewlines)
            if !cleaned.isEmpty {
                self?.title = cleaned
            }
        }
        buffer.onCwdChange = { [weak self] nextCwd in
            let valid = SolirPTYProcess.resolveValidDirectory(nextCwd)
            if valid != self?.cwd {
                self?.cwd = valid
            }
        }
        buffer.onScrollbackTrimmed = { [weak self] dropped in
            guard let self, self.scrollOffset > 0 else { return }
            let maxOffset = self.buffer.scrollback.count
            self.scrollOffset = max(0, min(self.scrollOffset - dropped, maxOffset))
        }
    }

    func start(cols: Int = 80, rows: Int = 24) {
        guard !isRunning else { return }
        let safeCols = max(2, cols)
        let safeRows = max(1, rows)
        buffer.resize(cols: safeCols, rows: safeRows)

        let proc = SolirPTYProcess(shellPath: shellPath, initialCwd: cwd)
        proc.onOutput = { [weak self] data in
            Task { @MainActor [weak self] in
                self?.receiveOutput(data)
            }
        }
        proc.onExit = { [weak self] code in
            Task { @MainActor [weak self] in
                guard let self else { return }
                self.isRunning = false
                self.exitCode = code
                self.onRedrawNeeded?()
            }
        }

        if proc.start(cols: safeCols, rows: safeRows) {
            self.pty = proc
            self.isRunning = true
            self.exitCode = nil
        } else {
            self.isRunning = false
            self.exitCode = -1
        }
    }

    private func receiveOutput(_ data: Data) {
        let prevScrollback = buffer.scrollback.count
        buffer.feed(data)
        if scrollOffset > 0 {
            let added = buffer.scrollback.count - prevScrollback
            if added > 0 {
                scrollOffset = min(scrollOffset + added, buffer.scrollback.count)
            }
        }
        onRedrawNeeded?()
    }

    func send(_ data: Data) {
        guard isRunning, !data.isEmpty else { return }
        if scrollOffset != 0 {
            scrollOffset = 0
            onRedrawNeeded?()
        }
        pty?.write(data)
    }

    func send(_ string: String) {
        guard !string.isEmpty else { return }
        send(Data(string.utf8))
    }

    func resize(cols: Int, rows: Int) {
        let safeCols = max(2, cols)
        let safeRows = max(1, rows)
        if safeCols == buffer.cols && safeRows == buffer.rows { return }
        buffer.resize(cols: safeCols, rows: safeRows)
        scrollOffset = min(scrollOffset, buffer.scrollback.count)
        pty?.resize(cols: safeCols, rows: safeRows)
        onRedrawNeeded?()
    }

    func clear() {
        buffer.clearAll()
        scrollOffset = 0
        if isRunning {
            // Send Ctrl+L so zsh/bash redraws the prompt at the cleared top row cleanly.
            pty?.write(Data([0x0C]))
        }
        onRedrawNeeded?()
    }

    func restart() {
        pty?.terminate()
        pty = nil
        isRunning = false
        exitCode = nil
        scrollOffset = 0
        buffer.resetForRestart(cols: buffer.cols, rows: buffer.rows)
        start(cols: buffer.cols, rows: buffer.rows)
        onRedrawNeeded?()
    }

    func terminate() {
        pty?.terminate()
        pty = nil
        isRunning = false
    }
}

@MainActor
@Observable
final class SolirTerminalSession {
    var tabs: [SolirTerminalTab] = []
    var activeTabID: UUID? = nil

    @ObservationIgnored
    private var willTerminateObserver: NSObjectProtocol?

    init() {
        willTerminateObserver = NotificationCenter.default.addObserver(
            forName: NSApplication.willTerminateNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            Task { @MainActor [weak self] in
                self?.terminateAll()
            }
        }
    }

    static var defaultShellPath: String {
        SolirPTYProcess.resolveSystemShell()
    }

    static var defaultShellName: String {
        let name = URL(fileURLWithPath: defaultShellPath).lastPathComponent
        return name.isEmpty ? "zsh" : name
    }

    var activeTab: SolirTerminalTab? {
        tabs.first(where: { $0.id == activeTabID }) ?? tabs.first
    }

    func tab(for id: UUID) -> SolirTerminalTab? {
        tabs.first(where: { $0.id == id })
    }

    func selectTab(_ id: UUID) {
        if tabs.contains(where: { $0.id == id }) {
            activeTabID = id
        }
    }

    func ensureTab(defaultCwd: String) {
        if tabs.isEmpty {
            _ = addTab(cwd: defaultCwd)
        } else if activeTabID == nil {
            activeTabID = tabs.first?.id
        }
    }

    @discardableResult
    func addTab(cwd: String? = nil) -> SolirTerminalTab {
        let targetDir = cwd ?? activeTab?.cwd ?? NSHomeDirectory()
        let tab = SolirTerminalTab(shellPath: Self.defaultShellPath, initialCwd: targetDir)
        tabs.append(tab)
        activeTabID = tab.id
        tab.start(cols: 80, rows: 24)
        return tab
    }

    func closeTab(_ id: UUID) {
        guard let index = tabs.firstIndex(where: { $0.id == id }) else { return }
        let removed = tabs.remove(at: index)
        removed.terminate()
        if activeTabID == id {
            let nextIdx = min(index, tabs.count - 1)
            activeTabID = nextIdx >= 0 ? tabs[nextIdx].id : nil
        }
    }

    func openInSystemTerminalApp(cwd: String?) {
        let targetDir = SolirPTYProcess.resolveValidDirectory(cwd ?? activeTab?.cwd)
        let proc = Process()
        proc.executableURL = URL(fileURLWithPath: "/usr/bin/open")
        proc.arguments = ["-a", "Terminal", targetDir]
        try? proc.run()
    }

    func terminateAll() {
        for tab in tabs {
            tab.terminate()
        }
    }
}

// MARK: - AppKit Terminal Canvas (NSView + NSTextInputClient)

@MainActor
final class SolirTerminalCanvasNSView: NSView, @preconcurrency NSTextInputClient {
    weak var tab: SolirTerminalTab? {
        didSet {
            if oldValue !== tab {
                oldValue?.onRedrawNeeded = nil
                wireTab()
                recomputeGridSize()
                needsDisplay = true
            }
        }
    }

    var isDark: Bool = false {
        didSet {
            if oldValue != isDark {
                tab?.buffer.isDarkTheme = isDark
                needsDisplay = true
            }
        }
    }

    private let horizontalInset: CGFloat = 10
    private let verticalInset: CGFloat = 8

    private var cellWidth: CGFloat = 7.5
    private var cellHeight: CGFloat = 17
    private var baselineOffset: CGFloat = 13

    private var redrawScheduled = false
    private var markedTextStorage = NSMutableAttributedString()
    private var selectionStart: (row: Int, col: Int)?
    private var selectionEnd: (row: Int, col: Int)?

    override var isFlipped: Bool { true }
    override var acceptsFirstResponder: Bool { true }

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        wantsLayer = true
        clipsToBounds = true
        layer?.masksToBounds = true
        updateFontMetrics(fontSize: 12.5)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    private func wireTab() {
        guard let tab else { return }
        tab.buffer.isDarkTheme = isDark
        updateFontMetrics(fontSize: tab.fontSize)
        tab.onRedrawNeeded = { [weak self] in
            self?.scheduleRedraw()
        }
    }

    func scheduleRedraw() {
        guard !redrawScheduled else { return }
        redrawScheduled = true
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            self.redrawScheduled = false
            self.needsDisplay = true
        }
    }

    private func updateFontMetrics(fontSize: CGFloat) {
        let font = NSFont.monospacedSystemFont(ofSize: fontSize, weight: .regular)
        let attr: [NSAttributedString.Key: Any] = [.font: font]
        let sampleWidth = ("W" as NSString).size(withAttributes: attr).width
        cellWidth = max(5.0, ceil(sampleWidth * 2.0) / 2.0)
        let ascent = font.ascender
        let descent = abs(font.descender)
        let leading = max(2.0, font.leading + 3.0)
        cellHeight = ceil(ascent + descent + leading)
        baselineOffset = ceil(ascent + leading * 0.5)
    }

    override func setFrameSize(_ newSize: NSSize) {
        super.setFrameSize(newSize)
        recomputeGridSize()
    }

    override func layout() {
        super.layout()
        recomputeGridSize()
    }

    private func recomputeGridSize() {
        guard let tab else { return }
        guard bounds.width >= 40, bounds.height >= 40 else { return }
        updateFontMetrics(fontSize: tab.fontSize)
        let usableWidth = max(cellWidth * 4, bounds.width - horizontalInset * 2)
        let usableHeight = max(cellHeight * 2, bounds.height - verticalInset * 2)
        let cols = max(12, Int(floor(usableWidth / cellWidth)))
        let rows = max(4, Int(floor(usableHeight / cellHeight)))
        tab.resize(cols: cols, rows: rows)
    }

    override func becomeFirstResponder() -> Bool {
        needsDisplay = true
        return super.becomeFirstResponder()
    }

    override func resignFirstResponder() -> Bool {
        needsDisplay = true
        return super.resignFirstResponder()
    }

    // MARK: - Drawing

    override func draw(_ dirtyRect: NSRect) {
        let clipRect = bounds.intersection(dirtyRect)
        guard !clipRect.isEmpty else { return }

        let bgColor = isDark
            ? NSColor(red: 22 / 255, green: 22 / 255, blue: 24 / 255, alpha: 1)
            : NSColor(red: 251 / 255, green: 248 / 255, blue: 243 / 255, alpha: 1)
        bgColor.setFill()
        clipRect.fill()

        guard let tab else { return }
        let buffer = tab.buffer
        let total = buffer.totalLineCount
        let scrollbackCount = buffer.usingAltScreen ? 0 : buffer.scrollback.count
        let topAbsRow = max(0, scrollbackCount - tab.scrollOffset)

        let baseFont = NSFont.monospacedSystemFont(ofSize: tab.fontSize, weight: .regular)
        let boldFont = NSFont.monospacedSystemFont(ofSize: tab.fontSize, weight: .semibold)
        let defaultFg = isDark
            ? NSColor(red: 236 / 255, green: 236 / 255, blue: 232 / 255, alpha: 1)
            : NSColor(red: 28 / 255, green: 27 / 255, blue: 25 / 255, alpha: 1)
        let selectionColor = isDark
            ? NSColor.white.withAlphaComponent(0.20)
            : NSColor.black.withAlphaComponent(0.14)

        let normalizedSel = normalizedSelection()

        for rowIdx in 0..<buffer.rows {
            let absRow = topAbsRow + rowIdx
            guard absRow >= 0 && absRow < total else { continue }
            let rowCells = buffer.line(atAbsoluteRow: absRow)
            let y = verticalInset + CGFloat(rowIdx) * cellHeight

            if y + cellHeight < clipRect.minY || y > clipRect.maxY {
                continue
            }

            // First pass: cell background and selection highlight
            for colIdx in 0..<min(buffer.cols, rowCells.count) {
                let cell = rowCells[colIdx]
                let x = horizontalInset + CGFloat(colIdx) * cellWidth

                var resolvedBg: NSColor? = nil
                if cell.style.inverse {
                    resolvedBg = resolveColor(cell.style.fg, defaultFg: defaultFg, defaultBg: bgColor, bold: cell.style.bold, isDark: isDark)
                } else if cell.style.bg != .defaultBg {
                    resolvedBg = resolveColor(cell.style.bg, defaultFg: defaultFg, defaultBg: bgColor, bold: false, isDark: isDark)
                }

                if let resolvedBg {
                    resolvedBg.setFill()
                    NSRect(x: x, y: y, width: cellWidth + 0.5, height: cellHeight).fill()
                }

                if let sel = normalizedSel, isCellSelected(absRow: absRow, col: colIdx, selection: sel) {
                    selectionColor.setFill()
                    NSRect(x: x, y: y, width: cellWidth + 0.5, height: cellHeight).fill()
                }
            }

            // Second pass: foreground glyphs and text decorations
            for colIdx in 0..<min(buffer.cols, rowCells.count) {
                let cell = rowCells[colIdx]
                if cell.isContinuation { continue }
                let x = horizontalInset + CGFloat(colIdx) * cellWidth
                let spanCols = CGFloat(max(1, Int(cell.width)))

                var fgColor: NSColor
                if cell.style.inverse {
                    fgColor = cell.style.bg == .defaultBg
                        ? bgColor
                        : resolveColor(cell.style.bg, defaultFg: defaultFg, defaultBg: bgColor, bold: false, isDark: isDark)
                } else {
                    fgColor = resolveColor(cell.style.fg, defaultFg: defaultFg, defaultBg: bgColor, bold: cell.style.bold, isDark: isDark)
                }
                if cell.style.dim {
                    fgColor = fgColor.withAlphaComponent(0.62)
                }

                if cell.char != " " {
                    var font = cell.style.bold ? boldFont : baseFont
                    if cell.style.italic {
                        font = NSFontManager.shared.convert(font, toHaveTrait: .italicFontMask)
                    }
                    let attrs: [NSAttributedString.Key: Any] = [
                        .font: font,
                        .foregroundColor: fgColor,
                    ]
                    (String(cell.char) as NSString).draw(
                        at: NSPoint(x: x, y: y + baselineOffset - font.ascender),
                        withAttributes: attrs
                    )
                }

                if cell.style.underline {
                    fgColor.setFill()
                    NSRect(x: x, y: y + baselineOffset + 1.5, width: cellWidth * spanCols, height: 1).fill()
                }
                if cell.style.strikethrough {
                    fgColor.setFill()
                    NSRect(x: x, y: y + cellHeight * 0.5, width: cellWidth * spanCols, height: 1).fill()
                }
            }
        }

        // Draw cursor when pinned to bottom & visible
        if buffer.cursorVisible && tab.scrollOffset == 0 && tab.isRunning {
            let cx = horizontalInset + CGFloat(buffer.cursorCol) * cellWidth
            let cy = verticalInset + CGFloat(buffer.cursorRow) * cellHeight
            let cursorRect = NSRect(x: cx, y: cy + 1, width: max(2, cellWidth), height: max(4, cellHeight - 2))
            let isFocused = (window?.firstResponder === self)

            if isFocused {
                let cursorFill = isDark
                    ? NSColor.white.withAlphaComponent(0.72)
                    : NSColor.black.withAlphaComponent(0.72)
                cursorFill.setFill()
                cursorRect.fill()

                // Redraw character underneath cursor in contrasting color for legibility.
                let rowCells = buffer.line(atAbsoluteRow: topAbsRow + buffer.cursorRow)
                if buffer.cursorCol < rowCells.count {
                    let ch = rowCells[buffer.cursorCol].char
                    if ch != " " {
                        let attrs: [NSAttributedString.Key: Any] = [
                            .font: baseFont,
                            .foregroundColor: bgColor,
                        ]
                        (String(ch) as NSString).draw(
                            at: NSPoint(x: cx, y: cy + baselineOffset - baseFont.ascender),
                            withAttributes: attrs
                        )
                    }
                }
            } else {
                let outline = isDark
                    ? NSColor.white.withAlphaComponent(0.45)
                    : NSColor.black.withAlphaComponent(0.45)
                outline.setStroke()
                let path = NSBezierPath(rect: cursorRect.insetBy(dx: 0.5, dy: 0.5))
                path.lineWidth = 1
                path.stroke()
            }
        }

        // Draw active IME marked text overlay if composing
        if markedTextStorage.length > 0 {
            let cx = horizontalInset + CGFloat(buffer.cursorCol) * cellWidth
            let cy = verticalInset + CGFloat(buffer.cursorRow) * cellHeight
            let textSize = markedTextStorage.size()
            let boxRect = NSRect(x: cx, y: cy, width: textSize.width + 6, height: cellHeight)
            (isDark ? NSColor(white: 0.22, alpha: 0.96) : NSColor.white).setFill()
            boxRect.fill()
            NSColor.controlAccentColor.setStroke()
            NSBezierPath(rect: boxRect).stroke()
            markedTextStorage.draw(at: NSPoint(x: cx + 3, y: cy + baselineOffset - baseFont.ascender))
        }
    }

    // MARK: - Selection Helpers

    private func gridPosition(for windowPoint: NSPoint) -> (row: Int, col: Int)? {
        guard let tab else { return nil }
        let local = convert(windowPoint, from: nil)
        let buffer = tab.buffer
        let scrollbackCount = buffer.usingAltScreen ? 0 : buffer.scrollback.count
        let topAbsRow = max(0, scrollbackCount - tab.scrollOffset)

        let relRow = max(0, min(buffer.rows - 1, Int(floor((local.y - verticalInset) / cellHeight))))
        let col = max(0, min(buffer.cols - 1, Int(floor((local.x - horizontalInset) / cellWidth))))
        let absRow = max(0, min(buffer.totalLineCount - 1, topAbsRow + relRow))
        return (absRow, col)
    }

    private func normalizedSelection() -> (start: (row: Int, col: Int), end: (row: Int, col: Int))? {
        guard let s = selectionStart, let e = selectionEnd else { return nil }
        if s.row == e.row && s.col == e.col { return nil }
        if s.row < e.row || (s.row == e.row && s.col <= e.col) {
            return (s, e)
        }
        return (e, s)
    }

    private func isCellSelected(absRow: Int, col: Int, selection: (start: (row: Int, col: Int), end: (row: Int, col: Int))) -> Bool {
        if absRow < selection.start.row || absRow > selection.end.row {
            return false
        }
        if selection.start.row == selection.end.row {
            return col >= selection.start.col && col <= selection.end.col
        }
        if absRow == selection.start.row {
            return col >= selection.start.col
        }
        if absRow == selection.end.row {
            return col <= selection.end.col
        }
        return true
    }

    private func selectWord(at pos: (row: Int, col: Int)) {
        guard let tab else { return }
        let cells = tab.buffer.line(atAbsoluteRow: pos.row)
        guard pos.col < cells.count else { return }
        let isWordChar: (Character) -> Bool = { ch in
            ch.isLetter || ch.isNumber || ch == "_" || ch == "-" || ch == "." || ch == "/" || ch == "~"
        }
        if !isWordChar(cells[pos.col].char) {
            selectionStart = pos
            selectionEnd = pos
            return
        }
        var c0 = pos.col
        var c1 = pos.col
        while c0 > 0 && isWordChar(cells[c0 - 1].char) {
            c0 -= 1
        }
        while c1 + 1 < cells.count && isWordChar(cells[c1 + 1].char) {
            c1 += 1
        }
        selectionStart = (pos.row, c0)
        selectionEnd = (pos.row, c1)
    }

    private func copySelection() {
        guard let tab, let sel = normalizedSelection() else { return }
        let text = tab.buffer.extractText(from: sel.start, to: sel.end)
        guard !text.isEmpty else { return }
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
    }

    private func pasteFromClipboard() {
        guard let tab,
              let text = NSPasteboard.general.string(forType: .string),
              !text.isEmpty
        else { return }
        selectionStart = nil
        selectionEnd = nil
        if tab.buffer.bracketedPasteMode {
            tab.send("\u{1B}[200~\(text)\u{1B}[201~")
        } else {
            tab.send(text)
        }
    }

    // MARK: - Mouse & Scroll Events

    override func mouseDown(with event: NSEvent) {
        window?.makeFirstResponder(self)
        guard let pos = gridPosition(for: event.locationInWindow) else { return }
        if event.clickCount >= 3, let tab {
            selectionStart = (pos.row, 0)
            selectionEnd = (pos.row, max(0, tab.buffer.cols - 1))
        } else if event.clickCount == 2 {
            selectWord(at: pos)
        } else {
            selectionStart = pos
            selectionEnd = pos
        }
        needsDisplay = true
    }

    override func mouseDragged(with event: NSEvent) {
        guard let pos = gridPosition(for: event.locationInWindow) else { return }
        selectionEnd = pos
        needsDisplay = true
    }

    override func rightMouseDown(with event: NSEvent) {
        window?.makeFirstResponder(self)
        let menu = NSMenu()
        if normalizedSelection() != nil {
            menu.addItem(withTitle: "Copy", action: #selector(contextCopy(_:)), keyEquivalent: "")
        }
        menu.addItem(withTitle: "Paste", action: #selector(contextPaste(_:)), keyEquivalent: "")
        menu.addItem(.separator())
        menu.addItem(withTitle: "Clear Scrollback", action: #selector(contextClear(_:)), keyEquivalent: "")
        NSMenu.popUpContextMenu(menu, with: event, for: self)
    }

    @objc private func contextCopy(_ sender: Any?) { copySelection() }
    @objc private func contextPaste(_ sender: Any?) { pasteFromClipboard() }
    @objc private func contextClear(_ sender: Any?) {
        selectionStart = nil
        selectionEnd = nil
        tab?.clear()
    }

    override func scrollWheel(with event: NSEvent) {
        guard let tab else { return }
        let deltaY = event.hasPreciseScrollingDeltas ? event.scrollingDeltaY : (event.scrollingDeltaY * 3.0)
        if abs(deltaY) < 0.5 { return }

        let lines = max(1, Int(abs(deltaY) / 10.0))
        if tab.buffer.usingAltScreen {
            // Forward scroll gestures as arrow keys for less / man / vim / htop.
            let seq = deltaY > 0
                ? (tab.buffer.applicationCursorKeys ? "\u{1B}OA" : "\u{1B}[A")
                : (tab.buffer.applicationCursorKeys ? "\u{1B}OB" : "\u{1B}[B")
            tab.send(String(repeating: seq, count: min(lines, 5)))
            return
        }

        let maxScroll = tab.buffer.scrollback.count
        if deltaY > 0 {
            tab.scrollOffset = min(maxScroll, tab.scrollOffset + lines)
        } else {
            tab.scrollOffset = max(0, tab.scrollOffset - lines)
        }
        needsDisplay = true
    }

    // MARK: - Keyboard Input & Shortcuts

    override func performKeyEquivalent(with event: NSEvent) -> Bool {
        guard window?.firstResponder === self else {
            return super.performKeyEquivalent(with: event)
        }
        let flags = event.modifierFlags.intersection(.deviceIndependentFlagsMask)
        guard flags.contains(.command), !flags.contains(.control) else {
            return super.performKeyEquivalent(with: event)
        }
        let key = event.charactersIgnoringModifiers?.lowercased() ?? ""
        switch key {
        case "c":
            if normalizedSelection() != nil {
                copySelection()
                return true
            }
            return false
        case "v":
            pasteFromClipboard()
            return true
        case "k":
            selectionStart = nil
            selectionEnd = nil
            tab?.clear()
            return true
        case "a":
            if let tab {
                let scrollbackCount = tab.buffer.usingAltScreen ? 0 : tab.buffer.scrollback.count
                let top = max(0, scrollbackCount - tab.scrollOffset)
                let bottom = max(top, top + tab.buffer.rows - 1)
                selectionStart = (top, 0)
                selectionEnd = (bottom, max(0, tab.buffer.cols - 1))
                needsDisplay = true
                return true
            }
        case "=", "+":
            adjustFontSize(delta: 1.0)
            return true
        case "-":
            adjustFontSize(delta: -1.0)
            return true
        case "0":
            resetFontSize()
            return true
        default:
            break
        }
        return super.performKeyEquivalent(with: event)
    }

    private func adjustFontSize(delta: CGFloat) {
        guard let tab else { return }
        tab.fontSize = max(10.0, min(20.0, tab.fontSize + delta))
        recomputeGridSize()
        needsDisplay = true
    }

    private func resetFontSize() {
        guard let tab else { return }
        tab.fontSize = 12.5
        recomputeGridSize()
        needsDisplay = true
    }

    override func keyDown(with event: NSEvent) {
        guard let tab else { return }
        if normalizedSelection() != nil {
            selectionStart = nil
            selectionEnd = nil
            needsDisplay = true
        }

        let mods = event.modifierFlags.intersection(.deviceIndependentFlagsMask)

        if mods.contains(.control), let chars = event.charactersIgnoringModifiers, let first = chars.lowercased().unicodeScalars.first {
            if let ctrlByte = Self.controlByte(for: first) {
                tab.send(Data([ctrlByte]))
                return
            }
        }

        if let special = Self.specialKeySequence(
            keyCode: event.keyCode,
            mods: mods,
            appCursor: tab.buffer.applicationCursorKeys
        ) {
            tab.send(special)
            return
        }

        if mods.contains(.option),
           let chars = event.charactersIgnoringModifiers,
           !chars.isEmpty,
           !mods.contains(.command)
        {
            tab.send("\u{1B}\(chars)")
            return
        }

        interpretKeyEvents([event])
    }

    private static func controlByte(for scalar: UnicodeScalar) -> UInt8? {
        let v = scalar.value
        if v >= 0x61 && v <= 0x7A { // a-z
            return UInt8(v - 0x60)
        }
        switch v {
        case 0x40, 0x20, 0x32: return 0x00 // @, space, 2
        case 0x5B, 0x33: return 0x1B // [, 3
        case 0x5C, 0x34: return 0x1C // \, 4
        case 0x5D, 0x35: return 0x1D // ], 5
        case 0x5E, 0x36: return 0x1E // ^, 6
        case 0x5F, 0x2D, 0x37: return 0x1F // _, -, 7
        case 0x38: return 0x7F // 8
        default: return nil
        }
    }

    private static func specialKeySequence(
        keyCode: UInt16,
        mods: NSEvent.ModifierFlags,
        appCursor: Bool
    ) -> String? {
        switch keyCode {
        case 36, 76: return "\r" // Return / Enter
        case 51: return mods.contains(.option) ? "\u{1B}\u{7F}" : "\u{7F}" // Backspace
        case 117: return "\u{1B}[3~" // Forward Delete
        case 53: return "\u{1B}" // Escape
        case 48: return mods.contains(.shift) ? "\u{1B}[Z" : "\t" // Tab / Shift-Tab
        case 126: return appCursor ? "\u{1B}OA" : "\u{1B}[A" // Up
        case 125: return appCursor ? "\u{1B}OB" : "\u{1B}[B" // Down
        case 124:
            if mods.contains(.option) { return "\u{1B}f" }
            if mods.contains(.command) { return "\u{1B}[F" }
            return appCursor ? "\u{1B}OC" : "\u{1B}[C" // Right
        case 123:
            if mods.contains(.option) { return "\u{1B}b" }
            if mods.contains(.command) { return "\u{1B}[H" }
            return appCursor ? "\u{1B}OD" : "\u{1B}[D" // Left
        case 115: return "\u{1B}[H" // Home
        case 119: return "\u{1B}[F" // End
        case 116: return "\u{1B}[5~" // PageUp
        case 121: return "\u{1B}[6~" // PageDown
        case 122: return "\u{1B}OP" // F1
        case 120: return "\u{1B}OQ" // F2
        case 99: return "\u{1B}OR" // F3
        case 118: return "\u{1B}OS" // F4
        case 96: return "\u{1B}[15~" // F5
        case 97: return "\u{1B}[17~" // F6
        case 98: return "\u{1B}[18~" // F7
        case 100: return "\u{1B}[19~" // F8
        case 101: return "\u{1B}[20~" // F9
        case 109: return "\u{1B}[21~" // F10
        case 103: return "\u{1B}[23~" // F11
        case 111: return "\u{1B}[24~" // F12
        default: return nil
        }
    }

    // MARK: - NSTextInputClient (Keyboard + IME Composition)

    func insertText(_ string: Any, replacementRange: NSRange) {
        markedTextStorage.mutableString.setString("")
        let plain: String
        if let str = string as? String {
            plain = str
        } else if let attr = string as? NSAttributedString {
            plain = attr.string
        } else {
            return
        }
        tab?.send(plain)
        needsDisplay = true
    }

    override func doCommand(by selector: Selector) {
        // Intercept AppKit selectors (insertNewline:, deleteBackward:, etc.) handled above.
    }

    func setMarkedText(_ string: Any, selectedRange: NSRange, replacementRange: NSRange) {
        if let attr = string as? NSAttributedString {
            markedTextStorage.setAttributedString(attr)
        } else if let str = string as? String {
            markedTextStorage.setAttributedString(NSAttributedString(string: str))
        }
        needsDisplay = true
    }

    func unmarkText() {
        markedTextStorage.mutableString.setString("")
        needsDisplay = true
    }

    func selectedRange() -> NSRange { NSRange(location: NSNotFound, length: 0) }
    func markedRange() -> NSRange {
        markedTextStorage.length > 0
            ? NSRange(location: 0, length: markedTextStorage.length)
            : NSRange(location: NSNotFound, length: 0)
    }
    func hasMarkedText() -> Bool { markedTextStorage.length > 0 }
    func attributedSubstring(forProposedRange range: NSRange, actualRange: NSRangePointer?) -> NSAttributedString? { nil }
    func validAttributesForMarkedText() -> [NSAttributedString.Key] { [] }
    func characterIndex(for point: NSPoint) -> Int { NSNotFound }

    func firstRect(forCharacterRange range: NSRange, actualRange: NSRangePointer?) -> NSRect {
        guard let tab, let win = window else { return .zero }
        let cx = horizontalInset + CGFloat(tab.buffer.cursorCol) * cellWidth
        let cy = verticalInset + CGFloat(tab.buffer.cursorRow) * cellHeight
        let localRect = NSRect(x: cx, y: cy, width: cellWidth, height: cellHeight)
        let winRect = convert(localRect, to: nil)
        return win.convertToScreen(winRect)
    }

    // MARK: - ANSI Color Palette

    private func resolveColor(
        _ color: SolirTerminalColor,
        defaultFg: NSColor,
        defaultBg: NSColor,
        bold: Bool,
        isDark: Bool
    ) -> NSColor {
        switch color {
        case .defaultFg:
            return defaultFg
        case .defaultBg:
            return defaultBg
        case .rgb(let r, let g, let b):
            return NSColor(red: CGFloat(r) / 255, green: CGFloat(g) / 255, blue: CGFloat(b) / 255, alpha: 1)
        case .ansi(var idx):
            if bold && idx < 8 {
                idx += 8
            }
            return Self.ansiColor(index: idx, isDark: isDark)
        }
    }

    private static func ansiColor(index: UInt8, isDark: Bool) -> NSColor {
        let lightPalette: [(CGFloat, CGFloat, CGFloat)] = [
            (0.11, 0.11, 0.10), // 0 black
            (0.76, 0.21, 0.18), // 1 red
            (0.14, 0.52, 0.27), // 2 green
            (0.65, 0.45, 0.06), // 3 yellow/amber
            (0.16, 0.42, 0.74), // 4 blue
            (0.58, 0.24, 0.62), // 5 magenta
            (0.08, 0.50, 0.56), // 6 cyan
            (0.42, 0.40, 0.37), // 7 white (dim ink on light paper)
            (0.45, 0.43, 0.40), // 8 bright black
            (0.86, 0.24, 0.20), // 9 bright red
            (0.16, 0.60, 0.30), // 10 bright green
            (0.76, 0.52, 0.04), // 11 bright yellow
            (0.18, 0.48, 0.85), // 12 bright blue
            (0.68, 0.28, 0.72), // 13 bright magenta
            (0.09, 0.58, 0.65), // 14 bright cyan
            (0.15, 0.14, 0.13), // 15 bright white
        ]
        let darkPalette: [(CGFloat, CGFloat, CGFloat)] = [
            (0.18, 0.18, 0.20), // 0 black
            (0.92, 0.36, 0.34), // 1 red
            (0.35, 0.80, 0.48), // 2 green
            (0.92, 0.75, 0.32), // 3 yellow
            (0.38, 0.66, 0.96), // 4 blue
            (0.80, 0.50, 0.90), // 5 magenta
            (0.32, 0.80, 0.84), // 6 cyan
            (0.80, 0.80, 0.78), // 7 white
            (0.46, 0.46, 0.48), // 8 bright black
            (0.98, 0.46, 0.44), // 9 bright red
            (0.45, 0.90, 0.56), // 10 bright green
            (0.98, 0.84, 0.42), // 11 bright yellow
            (0.50, 0.75, 1.00), // 12 bright blue
            (0.88, 0.60, 0.98), // 13 bright magenta
            (0.42, 0.90, 0.94), // 14 bright cyan
            (0.98, 0.98, 0.96), // 15 bright white
        ]
        if index < 16 {
            let (r, g, b) = isDark ? darkPalette[Int(index)] : lightPalette[Int(index)]
            return NSColor(red: r, green: g, blue: b, alpha: 1)
        }
        if index < 232 {
            let n = Int(index - 16)
            let ri = n / 36
            let gi = (n % 36) / 6
            let bi = n % 6
            let scale: (Int) -> CGFloat = { v in v == 0 ? 0 : (CGFloat(v * 40 + 55) / 255.0) }
            return NSColor(red: scale(ri), green: scale(gi), blue: scale(bi), alpha: 1)
        }
        let gray = CGFloat(Int(index - 232) * 10 + 8) / 255.0
        return NSColor(red: gray, green: gray, blue: gray, alpha: 1)
    }
}

// MARK: - NSViewRepresentable Wrapper

private struct SolirTerminalViewRepresentable: NSViewRepresentable {
    let tab: SolirTerminalTab
    let isDark: Bool

    func makeNSView(context: Context) -> SolirTerminalCanvasNSView {
        let view = SolirTerminalCanvasNSView(frame: .zero)
        view.isDark = isDark
        view.tab = tab
        DispatchQueue.main.async {
            view.window?.makeFirstResponder(view)
        }
        return view
    }

    func sizeThatFits(_ proposal: ProposedViewSize, nsView: SolirTerminalCanvasNSView, context: Context) -> CGSize? {
        proposal.replacingUnspecifiedDimensions(by: CGSize(width: 400, height: 300))
    }

    func updateNSView(_ nsView: SolirTerminalCanvasNSView, context: Context) {
        let switchingTab = (nsView.tab !== tab)
        nsView.isDark = isDark
        nsView.tab = tab
        if switchingTab {
            DispatchQueue.main.async {
                nsView.window?.makeFirstResponder(nsView)
            }
        }
    }
}

// MARK: - SwiftUI System Terminal Workbench View

struct SolirSystemTerminalView: View {
    @Bindable var tab: SolirTerminalTab
    let isDark: Bool
    let isZh: Bool
    let surfaceBg: Color
    let subtleCardBg: Color
    let dividerColor: Color
    let brandAccent: Color
    var onNewTerminalTab: (() -> Void)? = nil
    var onOpenInTerminalApp: (() -> Void)? = nil

    @State private var copiedCwd = false

    private func t(_ en: String, _ zh: String) -> String { isZh ? zh : en }

    var body: some View {
        VStack(spacing: 0) {
            toolbarStrip
            Rectangle().fill(dividerColor).frame(height: 1)

            SolirTerminalViewRepresentable(tab: tab, isDark: isDark)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .clipped()
                .background(surfaceBg)

            if !tab.isRunning {
                Rectangle().fill(dividerColor).frame(height: 1)
                exitedBanner
            }
        }
    }

    private var toolbarStrip: some View {
        HStack(spacing: 8) {
            HStack(spacing: 6) {
                Circle()
                    .fill(tab.isRunning ? Color.green : Color.orange)
                    .frame(width: 6.5, height: 6.5)

                Text(tab.shellName)
                    .font(.system(size: 11, weight: .semibold, design: .monospaced))
                    .foregroundStyle(.secondary)

                Button {
                    NSPasteboard.general.clearContents()
                    NSPasteboard.general.setString(tab.cwd, forType: .string)
                    copiedCwd = true
                    Task { @MainActor in
                        try? await Task.sleep(nanoseconds: 1_100_000_000)
                        copiedCwd = false
                    }
                } label: {
                    Text(copiedCwd ? t("Copied", "已复制") : abbreviatePath(tab.cwd))
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .truncationMode(.head)
                        .padding(.horizontal, 7)
                        .frame(height: 22)
                        .background(subtleCardBg, in: RoundedRectangle(cornerRadius: 6, style: .continuous))
                }
                .buttonStyle(.plain)
                .help("\(t("Click to copy working directory", "点击复制工作目录")): \(tab.cwd)")
            }

            Spacer(minLength: 4)

            if let onNewTerminalTab {
                Button {
                    onNewTerminalTab()
                } label: {
                    Image(systemName: "plus")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(.secondary)
                        .frame(width: 24, height: 24)
                        .background(subtleCardBg.opacity(0.65), in: RoundedRectangle(cornerRadius: 6, style: .continuous))
                }
                .buttonStyle(.plain)
                .help(t("New System Shell Tab", "新建系统终端标签页"))
            }

            Button {
                tab.clear()
            } label: {
                Image(systemName: "eraser")
                    .font(.system(size: 11))
                    .foregroundStyle(.secondary)
                    .frame(width: 24, height: 24)
                    .background(subtleCardBg.opacity(0.65), in: RoundedRectangle(cornerRadius: 6, style: .continuous))
            }
            .buttonStyle(.plain)
            .help(t("Clear Terminal (⌘K)", "清空终端 (⌘K)"))

            if let onOpenInTerminalApp {
                Button {
                    onOpenInTerminalApp()
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "arrow.up.forward.app")
                            .font(.system(size: 11))
                        Text("Terminal.app")
                            .font(.system(size: 11, weight: .medium))
                    }
                    .foregroundStyle(.secondary)
                    .padding(.horizontal, 7)
                    .frame(height: 24)
                    .background(subtleCardBg.opacity(0.85), in: RoundedRectangle(cornerRadius: 6, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 6, style: .continuous)
                            .stroke(dividerColor, lineWidth: 1)
                    )
                }
                .buttonStyle(.plain)
                .help(t("Open current directory in macOS Terminal.app", "在系统 Terminal.app 中打开当前目录"))
            }
        }
        .padding(.horizontal, 10)
        .frame(height: 34)
        .background(surfaceBg)
    }

    private var exitedBanner: some View {
        HStack(spacing: 10) {
            Circle()
                .fill(Color.orange)
                .frame(width: 7, height: 7)
            Text(t("Shell exited (code \(tab.exitCode ?? 0))", "终端已退出（退出码 \(tab.exitCode ?? 0)）"))
                .font(.system(size: 11.5, design: .monospaced))
                .foregroundStyle(.secondary)
            Spacer()
            Button {
                tab.restart()
            } label: {
                Label(t("Restart Shell", "重启终端"), systemImage: "arrow.clockwise")
                    .font(.system(size: 11.5, weight: .semibold))
                    .foregroundStyle(brandAccent)
                    .padding(.horizontal, 10)
                    .frame(height: 26)
                    .background(subtleCardBg, in: RoundedRectangle(cornerRadius: 7, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 7, style: .continuous)
                            .stroke(dividerColor, lineWidth: 1)
                    )
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 12)
        .frame(height: 38)
        .background(surfaceBg)
    }

    private func abbreviatePath(_ path: String) -> String {
        let home = NSHomeDirectory()
        if path == home { return "~" }
        if path.hasPrefix(home + "/") {
            return "~/" + path.dropFirst(home.count + 1)
        }
        return path
    }
}
