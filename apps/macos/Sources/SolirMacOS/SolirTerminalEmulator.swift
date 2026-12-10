import AppKit
import Darwin
import Foundation

// MARK: - Darwin PTY Process Host

/// Spawns and manages an interactive system login shell attached to a real macOS pseudo-terminal (`forkpty`).
final class SolirPTYProcess: @unchecked Sendable {
    private let ioQueue = DispatchQueue(label: "ai.solir.pty.io", qos: .userInitiated)
    private var masterFD: Int32 = -1
    private var childPID: pid_t = -1
    private var readSource: DispatchSourceRead?
    private var processSource: DispatchSourceProcess?
    private var terminated = false
    private var exitNotified = false

    let shellPath: String
    let initialCwd: String

    var onOutput: (@Sendable (Data) -> Void)?
    var onExit: (@Sendable (Int32) -> Void)?

    init(shellPath: String, initialCwd: String) {
        self.shellPath = shellPath
        self.initialCwd = initialCwd
    }

    deinit {
        if masterFD >= 0 {
            Darwin.close(masterFD)
        }
    }

    static func resolveSystemShell() -> String {
        if let envShell = ProcessInfo.processInfo.environment["SHELL"]?.trimmingCharacters(in: .whitespacesAndNewlines),
           !envShell.isEmpty,
           FileManager.default.isExecutableFile(atPath: envShell)
        {
            return envShell
        }
        if let pw = getpwuid(getuid()), let raw = pw.pointee.pw_shell {
            let pwShell = String(cString: raw)
            if !pwShell.isEmpty, FileManager.default.isExecutableFile(atPath: pwShell) {
                return pwShell
            }
        }
        if FileManager.default.isExecutableFile(atPath: "/bin/zsh") {
            return "/bin/zsh"
        }
        return "/bin/sh"
    }

    static func resolveValidDirectory(_ preferred: String?) -> String {
        let fm = FileManager.default
        if let preferred, !preferred.isEmpty {
            var isDir: ObjCBool = false
            if fm.fileExists(atPath: preferred, isDirectory: &isDir), isDir.boolValue {
                return preferred
            }
        }
        return NSHomeDirectory()
    }

    @discardableResult
    func start(cols: Int, rows: Int) -> Bool {
        let clampedCols = UInt16(max(2, min(cols, 500)))
        let clampedRows = UInt16(max(1, min(rows, 200)))
        var ws = winsize(ws_row: clampedRows, ws_col: clampedCols, ws_xpixel: 0, ws_ypixel: 0)

        let cwd = Self.resolveValidDirectory(initialCwd)
        let shellName = URL(fileURLWithPath: shellPath).lastPathComponent
        let loginArg0 = "-\(shellName.isEmpty ? "zsh" : shellName)"

        var env = ProcessInfo.processInfo.environment
        env["TERM"] = "xterm-256color"
        env["COLORTERM"] = "truecolor"
        env["TERM_PROGRAM"] = "Solir"
        if env["LANG"]?.isEmpty ?? true {
            env["LANG"] = "en_US.UTF-8"
        }
        if env["HOME"]?.isEmpty ?? true {
            env["HOME"] = NSHomeDirectory()
        }
        env["SHELL"] = shellPath

        // Pre-allocate all C buffers before forkpty so the child executes strictly async-signal-safe C calls.
        guard let cExecPath = strdup(shellPath),
              let cCwd = strdup(cwd),
              let cArg0 = strdup(loginArg0)
        else {
            return false
        }

        let argvPtr = UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>.allocate(capacity: 2)
        argvPtr[0] = cArg0
        argvPtr[1] = nil

        let envStrings = env.map { "\($0.key)=\($0.value)" }
        let envPtr = UnsafeMutablePointer<UnsafeMutablePointer<CChar>?>.allocate(capacity: envStrings.count + 1)
        var allocatedEnvCount = 0
        for item in envStrings {
            envPtr[allocatedEnvCount] = strdup(item)
            allocatedEnvCount += 1
        }
        envPtr[allocatedEnvCount] = nil

        defer {
            free(cExecPath)
            free(cCwd)
            free(cArg0)
            argvPtr.deallocate()
            for idx in 0..<allocatedEnvCount {
                if let ptr = envPtr[idx] {
                    free(ptr)
                }
            }
            envPtr.deallocate()
        }

        var fd: Int32 = -1
        let pid = Darwin.forkpty(&fd, nil, nil, &ws)
        if pid < 0 {
            return false
        }

        if pid == 0 {
            _ = Darwin.chdir(cCwd)
            Darwin.signal(SIGPIPE, SIG_DFL)
            Darwin.signal(SIGINT, SIG_DFL)
            Darwin.signal(SIGQUIT, SIG_DFL)
            Darwin.signal(SIGTSTP, SIG_DFL)
            Darwin.signal(SIGTTIN, SIG_DFL)
            Darwin.signal(SIGTTOU, SIG_DFL)
            Darwin.execve(cExecPath, argvPtr, envPtr)
            Darwin._exit(127)
        }

        let currentFlags = Darwin.fcntl(fd, F_GETFL, 0)
        if currentFlags >= 0 {
            _ = Darwin.fcntl(fd, F_SETFL, currentFlags | O_NONBLOCK)
        }
        let cloFlags = Darwin.fcntl(fd, F_GETFD, 0)
        if cloFlags >= 0 {
            _ = Darwin.fcntl(fd, F_SETFD, cloFlags | FD_CLOEXEC)
        }

        ioQueue.sync {
            self.masterFD = fd
            self.childPID = pid
            self.terminated = false
            self.exitNotified = false
            self.installSourcesLocked(fd: fd, pid: pid)
        }
        return true
    }

    private func installSourcesLocked(fd: Int32, pid: pid_t) {
        let reader = DispatchSource.makeReadSource(fileDescriptor: fd, queue: ioQueue)
        reader.setEventHandler { [weak self] in
            self?.drainReadableLocked()
        }
        reader.setCancelHandler { [weak self] in
            guard let self else { return }
            if self.masterFD >= 0 {
                Darwin.close(self.masterFD)
                self.masterFD = -1
            }
        }
        self.readSource = reader
        reader.resume()

        let procSource = DispatchSource.makeProcessSource(identifier: pid, eventMask: .exit, queue: ioQueue)
        procSource.setEventHandler { [weak self] in
            self?.handleChildExitLocked()
        }
        self.processSource = procSource
        procSource.resume()
    }

    private func drainReadableLocked() {
        guard masterFD >= 0 else { return }
        var buffer = [UInt8](repeating: 0, count: 16_384)
        var aggregated = Data()

        while true {
            let count = buffer.withUnsafeMutableBytes { rawBuf in
                Darwin.read(masterFD, rawBuf.baseAddress, rawBuf.count)
            }
            if count > 0 {
                aggregated.append(contentsOf: buffer[0..<count])
                if aggregated.count >= 65_536 {
                    break
                }
            } else if count == 0 {
                if !aggregated.isEmpty {
                    onOutput?(aggregated)
                }
                readSource?.cancel()
                readSource = nil
                return
            } else {
                let err = errno
                if err == EINTR {
                    continue
                }
                if err == EAGAIN || err == EWOULDBLOCK {
                    break
                }
                if !aggregated.isEmpty {
                    onOutput?(aggregated)
                }
                readSource?.cancel()
                readSource = nil
                return
            }
        }

        if !aggregated.isEmpty {
            onOutput?(aggregated)
        }
    }

    private func handleChildExitLocked() {
        drainReadableLocked()
        guard childPID > 0 else { return }
        var status: Int32 = 0
        let waited = Darwin.waitpid(childPID, &status, WNOHANG)
        if waited == childPID || waited < 0 {
            let code = Self.decodeExitStatus(status)
            processSource?.cancel()
            processSource = nil
            readSource?.cancel()
            readSource = nil
            childPID = -1
            if !exitNotified {
                exitNotified = true
                onExit?(code)
            }
        }
    }

    private static func decodeExitStatus(_ status: Int32) -> Int32 {
        let low7 = status & 0x7F
        if low7 == 0 {
            return (status >> 8) & 0xFF
        }
        return 128 + low7
    }

    func write(_ data: Data) {
        guard !data.isEmpty else { return }
        ioQueue.async { [weak self] in
            guard let self, !self.terminated, self.masterFD >= 0 else { return }
            data.withUnsafeBytes { raw in
                guard let base = raw.baseAddress else { return }
                var offset = 0
                var retries = 0
                while offset < raw.count {
                    let written = Darwin.write(self.masterFD, base.advanced(by: offset), raw.count - offset)
                    if written > 0 {
                        offset += written
                        retries = 0
                    } else if written < 0 && (errno == EINTR || errno == EAGAIN || errno == EWOULDBLOCK) {
                        retries += 1
                        if retries > 64 {
                            break
                        }
                        usleep(1_000)
                    } else {
                        break
                    }
                }
            }
        }
    }

    func resize(cols: Int, rows: Int) {
        let clampedCols = UInt16(max(2, min(cols, 500)))
        let clampedRows = UInt16(max(1, min(rows, 200)))
        ioQueue.async { [weak self] in
            guard let self, !self.terminated, self.masterFD >= 0 else { return }
            var ws = winsize(ws_row: clampedRows, ws_col: clampedCols, ws_xpixel: 0, ws_ypixel: 0)
            _ = Darwin.ioctl(self.masterFD, TIOCSWINSZ, &ws)
        }
    }

    func terminate() {
        ioQueue.async { [weak self] in
            guard let self, !self.terminated else { return }
            self.terminated = true
            let pid = self.childPID
            self.processSource?.cancel()
            self.processSource = nil
            self.readSource?.cancel()
            self.readSource = nil
            if self.masterFD >= 0 {
                Darwin.close(self.masterFD)
                self.masterFD = -1
            }
            if pid > 0 {
                _ = Darwin.kill(-pid, SIGHUP)
                _ = Darwin.kill(pid, SIGHUP)
                var status: Int32 = 0
                _ = Darwin.waitpid(pid, &status, WNOHANG)
                self.childPID = -1
            }
        }
    }
}

// MARK: - Cell Style & Buffer Types

enum SolirTerminalColor: Equatable {
    case defaultFg
    case defaultBg
    case ansi(UInt8)
    case rgb(UInt8, UInt8, UInt8)
}

struct SolirCellStyle: Equatable {
    var fg: SolirTerminalColor = .defaultFg
    var bg: SolirTerminalColor = .defaultBg
    var bold: Bool = false
    var dim: Bool = false
    var italic: Bool = false
    var underline: Bool = false
    var inverse: Bool = false
    var strikethrough: Bool = false

    static let `default` = SolirCellStyle()
}

struct SolirTerminalCell: Equatable {
    var char: Character = " "
    var width: UInt8 = 1
    var isContinuation: Bool = false
    var style: SolirCellStyle = .default

    static let empty = SolirTerminalCell()
}

// MARK: - VT100 / xterm-256color Screen Buffer & Parser

@MainActor
final class SolirTerminalBuffer {
    private enum ParserState {
        case normal
        case esc
        case escIntermediate
        case charsetDesignation
        case csi
        case osc
        case oscEsc
        case dcs
        case dcsEsc
    }

    private struct SavedCursor {
        var row: Int = 0
        var col: Int = 0
        var style: SolirCellStyle = .default
        var pendingWrap: Bool = false
    }

    private(set) var cols: Int
    private(set) var rows: Int
    private(set) var grid: [[SolirTerminalCell]]
    private(set) var scrollback: [[SolirTerminalCell]] = []

    private let maxScrollback = 5000

    private var primaryGrid: [[SolirTerminalCell]]?
    private var primaryCursorRow = 0
    private var primaryCursorCol = 0
    private var primaryScrollTop = 0
    private var primaryScrollBottom = 23
    private(set) var usingAltScreen = false

    private(set) var cursorRow = 0
    private(set) var cursorCol = 0
    private var pendingWrap = false
    private(set) var cursorVisible = true

    private var scrollTop = 0
    private var scrollBottom: Int

    private var currentStyle = SolirCellStyle.default
    private var savedMainCursor = SavedCursor()
    private var savedAltCursor = SavedCursor()

    private(set) var applicationCursorKeys = false
    private(set) var bracketedPasteMode = false
    var isDarkTheme = false

    private var parserState: ParserState = .normal
    private var csiBuffer: [UInt8] = []
    private var oscBuffer: [UInt8] = []
    private var escIntermediateByte: UInt8 = 0
    private var pendingUTF8: [UInt8] = []

    var onTitleChange: ((String) -> Void)?
    var onCwdChange: ((String) -> Void)?
    var onReply: ((Data) -> Void)?
    var onScrollbackTrimmed: ((Int) -> Void)?

    init(cols: Int = 80, rows: Int = 24) {
        let safeCols = max(2, cols)
        let safeRows = max(1, rows)
        self.cols = safeCols
        self.rows = safeRows
        self.scrollBottom = safeRows - 1
        self.grid = Self.makeGrid(cols: safeCols, rows: safeRows)
    }

    var totalLineCount: Int {
        usingAltScreen ? rows : (scrollback.count + rows)
    }

    func line(atAbsoluteRow index: Int) -> [SolirTerminalCell] {
        if usingAltScreen {
            guard index >= 0 && index < grid.count else { return Self.makeRow(cols: cols) }
            return grid[index]
        }
        if index < scrollback.count {
            return scrollback[max(0, index)]
        }
        let gridIdx = index - scrollback.count
        guard gridIdx >= 0 && gridIdx < grid.count else { return Self.makeRow(cols: cols) }
        return grid[gridIdx]
    }

    func feed(_ data: Data) {
        if data.isEmpty { return }
        var combined = [UInt8]()
        if !pendingUTF8.isEmpty {
            combined.append(contentsOf: pendingUTF8)
            pendingUTF8.removeAll(keepingCapacity: true)
        }
        combined.append(contentsOf: data)

        var idx = 0
        let count = combined.count
        while idx < count {
            let b = combined[idx]
            if b < 0x80 || parserState != .normal {
                processByte(b, oscTextAccumulator: nil)
                idx += 1
                continue
            }

            // Decode multi-byte UTF-8 sequence across read chunks cleanly.
            let expectedLen: Int
            if (b & 0xE0) == 0xC0 {
                expectedLen = 2
            } else if (b & 0xF0) == 0xE0 {
                expectedLen = 3
            } else if (b & 0xF8) == 0xF0 {
                expectedLen = 4
            } else {
                // Invalid leading byte
                putCharacter("\u{FFFD}")
                idx += 1
                continue
            }

            if idx + expectedLen > count {
                pendingUTF8.append(contentsOf: combined[idx..<count])
                break
            }

            let slice = combined[idx..<(idx + expectedLen)]
            if let str = String(bytes: slice, encoding: .utf8), let ch = str.first {
                putCharacter(ch)
                idx += expectedLen
            } else {
                putCharacter("\u{FFFD}")
                idx += 1
            }
        }
    }

    func clearAll() {
        scrollback.removeAll(keepingCapacity: false)
        grid = Self.makeGrid(cols: cols, rows: rows)
        cursorRow = 0
        cursorCol = 0
        pendingWrap = false
        scrollTop = 0
        scrollBottom = rows - 1
    }

    func resetForRestart(cols: Int, rows: Int) {
        let safeCols = max(2, cols)
        let safeRows = max(1, rows)
        self.cols = safeCols
        self.rows = safeRows
        self.usingAltScreen = false
        self.primaryGrid = nil
        self.scrollback.removeAll(keepingCapacity: false)
        self.grid = Self.makeGrid(cols: safeCols, rows: safeRows)
        self.cursorRow = 0
        self.cursorCol = 0
        self.pendingWrap = false
        self.cursorVisible = true
        self.scrollTop = 0
        self.scrollBottom = safeRows - 1
        self.currentStyle = .default
        self.applicationCursorKeys = false
        self.bracketedPasteMode = false
        self.parserState = .normal
        self.csiBuffer.removeAll(keepingCapacity: false)
        self.oscBuffer.removeAll(keepingCapacity: false)
        self.pendingUTF8.removeAll(keepingCapacity: false)
    }

    func resize(cols newColsRaw: Int, rows newRowsRaw: Int) {
        let newCols = max(2, min(newColsRaw, 500))
        let newRows = max(1, min(newRowsRaw, 200))
        if newCols == cols && newRows == rows { return }

        var nextGrid = Self.makeGrid(cols: newCols, rows: newRows)
        let copyRows = min(rows, newRows)

        // When shrinking vertically on primary screen, push top excess lines into scrollback.
        var rowOffset = 0
        if !usingAltScreen && newRows < rows {
            let overflow = min(rows - newRows, max(0, cursorRow - (newRows - 1)))
            for r in 0..<overflow {
                appendScrollbackLine(grid[r])
            }
            rowOffset = overflow
        }

        for r in 0..<copyRows {
            let srcRowIdx = r + rowOffset
            guard srcRowIdx < grid.count else { break }
            let copyCols = min(cols, newCols)
            for c in 0..<copyCols {
                nextGrid[r][c] = grid[srcRowIdx][c]
            }
            if newCols < cols && nextGrid[r][newCols - 1].width == 2 {
                nextGrid[r][newCols - 1] = .empty
            }
        }

        if let saved = primaryGrid {
            var resizedSaved = Self.makeGrid(cols: newCols, rows: newRows)
            for r in 0..<min(saved.count, newRows) {
                for c in 0..<min(saved[r].count, newCols) {
                    resizedSaved[r][c] = saved[r][c]
                }
            }
            primaryGrid = resizedSaved
            primaryCursorRow = min(primaryCursorRow, newRows - 1)
            primaryCursorCol = min(primaryCursorCol, newCols - 1)
            primaryScrollTop = 0
            primaryScrollBottom = newRows - 1
        }

        cols = newCols
        rows = newRows
        grid = nextGrid
        cursorRow = max(0, min(cursorRow - rowOffset, newRows - 1))
        cursorCol = max(0, min(cursorCol, newCols - 1))
        pendingWrap = false
        scrollTop = 0
        scrollBottom = newRows - 1
    }

    func extractText(from start: (row: Int, col: Int), to end: (row: Int, col: Int)) -> String {
        let total = totalLineCount
        guard total > 0 else { return "" }

        let normStart: (row: Int, col: Int)
        let normEnd: (row: Int, col: Int)
        if start.row < end.row || (start.row == end.row && start.col <= end.col) {
            normStart = start
            normEnd = end
        } else {
            normStart = end
            normEnd = start
        }

        let r0 = max(0, min(normStart.row, total - 1))
        let r1 = max(0, min(normEnd.row, total - 1))
        var lines: [String] = []

        for r in r0...r1 {
            let cells = line(atAbsoluteRow: r)
            let cStart = (r == r0) ? max(0, min(normStart.col, cells.count - 1)) : 0
            let cEnd = (r == r1) ? max(0, min(normEnd.col, cells.count - 1)) : (cells.count - 1)
            if cStart > cEnd {
                lines.append("")
                continue
            }
            var str = ""
            for c in cStart...cEnd {
                let cell = cells[c]
                if !cell.isContinuation {
                    str.append(cell.char)
                }
            }
            while str.last == " " {
                str.removeLast()
            }
            lines.append(str)
        }
        return lines.joined(separator: "\n")
    }

    // MARK: - Byte State Machine

    private func processByte(_ b: UInt8, oscTextAccumulator: [UInt8]?) {
        _ = oscTextAccumulator
        switch parserState {
        case .normal:
            handleNormalByte(b)
        case .esc:
            handleEscByte(b)
        case .escIntermediate:
            if b >= 0x20 && b <= 0x2F {
                escIntermediateByte = b
            } else {
                // Ignore unsupported multi-byte ESC sequence cleanly.
                _ = escIntermediateByte
                parserState = .normal
            }
        case .charsetDesignation:
            parserState = .normal
        case .csi:
            if b == 0x1B {
                csiBuffer.removeAll(keepingCapacity: true)
                parserState = .esc
                return
            }
            if b == 0x07 {
                return
            }
            // Control chars inside CSI execute immediately in VT terminals.
            if b < 0x20 {
                handleControlByte(b)
                return
            }
            csiBuffer.append(b)
            if b >= 0x40 && b <= 0x7E {
                let raw = String(bytes: csiBuffer, encoding: .utf8) ?? ""
                csiBuffer.removeAll(keepingCapacity: true)
                parserState = .normal
                dispatchCSI(raw)
            } else if csiBuffer.count > 256 {
                csiBuffer.removeAll(keepingCapacity: true)
                parserState = .normal
            }
        case .osc:
            if b == 0x07 {
                let bytes = oscBuffer
                oscBuffer.removeAll(keepingCapacity: true)
                parserState = .normal
                dispatchOSC(bytes)
            } else if b == 0x1B {
                parserState = .oscEsc
            } else {
                if oscBuffer.count < 8192 {
                    oscBuffer.append(b)
                }
            }
        case .oscEsc:
            if b == 0x5C { // '\'
                let bytes = oscBuffer
                oscBuffer.removeAll(keepingCapacity: true)
                parserState = .normal
                dispatchOSC(bytes)
            } else {
                let bytes = oscBuffer
                oscBuffer.removeAll(keepingCapacity: true)
                dispatchOSC(bytes)
                parserState = .esc
                handleEscByte(b)
            }
        case .dcs:
            if b == 0x1B {
                parserState = .dcsEsc
            } else if b == 0x07 {
                parserState = .normal
            }
        case .dcsEsc:
            parserState = (b == 0x5C) ? .normal : .dcs
        }
    }

    private func handleNormalByte(_ b: UInt8) {
        if b < 0x20 || b == 0x7F {
            handleControlByte(b)
        } else {
            putCharacter(Character(UnicodeScalar(b)))
        }
    }

    private func handleControlByte(_ b: UInt8) {
        switch b {
        case 0x1B: // ESC
            parserState = .esc
        case 0x0D: // CR
            cursorCol = 0
            pendingWrap = false
        case 0x0A, 0x0B, 0x0C: // LF, VT, FF
            lineFeed()
        case 0x08: // BS
            pendingWrap = false
            if cursorCol > 0 {
                cursorCol -= 1
            }
        case 0x09: // TAB
            pendingWrap = false
            let nextTab = min(cols - 1, ((cursorCol / 8) + 1) * 8)
            cursorCol = nextTab
        case 0x07, 0x0E, 0x0F: // BEL, SO, SI
            break
        default:
            break
        }
    }

    private func handleEscByte(_ b: UInt8) {
        switch b {
        case 0x5B: // '[' CSI
            csiBuffer.removeAll(keepingCapacity: true)
            parserState = .csi
        case 0x5D: // ']' OSC
            oscBuffer.removeAll(keepingCapacity: true)
            parserState = .osc
        case 0x50, 0x58, 0x5E, 0x5F: // DCS, SOS, PM, APC
            parserState = .dcs
        case 0x28, 0x29, 0x2A, 0x2B, 0x2D, 0x2E, 0x2F: // G0..G3 charset designation
            parserState = .charsetDesignation
        case 0x37: // '7' DECSC
            saveCursor()
            parserState = .normal
        case 0x38: // '8' DECRC
            restoreCursor()
            parserState = .normal
        case 0x44: // 'D' IND
            lineFeed()
            parserState = .normal
        case 0x45: // 'E' NEL
            cursorCol = 0
            lineFeed()
            parserState = .normal
        case 0x4D: // 'M' RI
            reverseIndex()
            parserState = .normal
        case 0x63: // 'c' RIS
            resetForRestart(cols: cols, rows: rows)
        case 0x20...0x2F:
            escIntermediateByte = b
            parserState = .escIntermediate
        default:
            parserState = .normal
        }
    }

    // MARK: - Character Placement & Scrolling

    private func putCharacter(_ ch: Character) {
        let charWidth = Self.terminalColumnWidth(of: ch)
        if charWidth == 0 {
            // Combining character: attach to previous cell if possible
            let targetRow = cursorRow
            let targetCol = pendingWrap ? (cols - 1) : max(0, cursorCol - 1)
            if targetRow >= 0 && targetRow < rows && targetCol >= 0 && targetCol < cols {
                var baseCol = targetCol
                if grid[targetRow][baseCol].isContinuation && baseCol > 0 {
                    baseCol -= 1
                }
                var existing = String(grid[targetRow][baseCol].char)
                existing.append(ch)
                if let combined = existing.first {
                    grid[targetRow][baseCol].char = combined
                }
            }
            return
        }

        if pendingWrap {
            cursorCol = 0
            lineFeed()
            pendingWrap = false
        }

        if charWidth == 2 && cursorCol == cols - 1 {
            grid[cursorRow][cursorCol] = .empty
            cursorCol = 0
            lineFeed()
        }

        // Clear any overwritten half of an existing wide character.
        clearWideOverlap(row: cursorRow, col: cursorCol)
        if charWidth == 2 && cursorCol + 1 < cols {
            clearWideOverlap(row: cursorRow, col: cursorCol + 1)
        }

        grid[cursorRow][cursorCol] = SolirTerminalCell(
            char: ch,
            width: charWidth,
            isContinuation: false,
            style: currentStyle
        )

        if charWidth == 2 && cursorCol + 1 < cols {
            grid[cursorRow][cursorCol + 1] = SolirTerminalCell(
                char: " ",
                width: 0,
                isContinuation: true,
                style: currentStyle
            )
            if cursorCol + 2 >= cols {
                cursorCol = cols - 1
                pendingWrap = true
            } else {
                cursorCol += 2
            }
        } else {
            if cursorCol + 1 >= cols {
                cursorCol = cols - 1
                pendingWrap = true
            } else {
                cursorCol += 1
            }
        }
    }

    private func clearWideOverlap(row: Int, col: Int) {
        guard row >= 0 && row < rows && col >= 0 && col < cols else { return }
        let existing = grid[row][col]
        if existing.width == 2 && col + 1 < cols && grid[row][col + 1].isContinuation {
            grid[row][col + 1] = .empty
        } else if existing.isContinuation && col > 0 {
            grid[row][col - 1] = .empty
        }
    }

    private func lineFeed() {
        pendingWrap = false
        if cursorRow == scrollBottom {
            scrollUp(lines: 1, top: scrollTop, bottom: scrollBottom, recordScrollback: !usingAltScreen && scrollTop == 0)
        } else if cursorRow < rows - 1 {
            cursorRow += 1
        }
    }

    private func reverseIndex() {
        pendingWrap = false
        if cursorRow == scrollTop {
            scrollDown(lines: 1, top: scrollTop, bottom: scrollBottom)
        } else if cursorRow > 0 {
            cursorRow -= 1
        }
    }

    private func scrollUp(lines: Int, top: Int, bottom: Int, recordScrollback: Bool) {
        let count = max(1, min(lines, bottom - top + 1))
        for _ in 0..<count {
            if recordScrollback {
                appendScrollbackLine(grid[top])
            }
            if top < bottom {
                for r in top..<bottom {
                    grid[r] = grid[r + 1]
                }
            }
            grid[bottom] = Self.makeRow(cols: cols, style: currentStyle.bg == .defaultBg ? .default : backgroundEraseStyle())
        }
    }

    private func scrollDown(lines: Int, top: Int, bottom: Int) {
        let count = max(1, min(lines, bottom - top + 1))
        for _ in 0..<count {
            if top < bottom {
                for r in stride(from: bottom, to: top, by: -1) {
                    grid[r] = grid[r - 1]
                }
            }
            grid[top] = Self.makeRow(cols: cols, style: currentStyle.bg == .defaultBg ? .default : backgroundEraseStyle())
        }
    }

    private func backgroundEraseStyle() -> SolirCellStyle {
        var s = SolirCellStyle.default
        s.bg = currentStyle.bg
        return s
    }

    private func appendScrollbackLine(_ line: [SolirTerminalCell]) {
        scrollback.append(line)
        if scrollback.count > maxScrollback {
            let overflow = scrollback.count - maxScrollback
            scrollback.removeFirst(overflow)
            onScrollbackTrimmed?(overflow)
        }
    }

    private func saveCursor() {
        let snap = SavedCursor(row: cursorRow, col: cursorCol, style: currentStyle, pendingWrap: pendingWrap)
        if usingAltScreen {
            savedAltCursor = snap
        } else {
            savedMainCursor = snap
        }
    }

    private func restoreCursor() {
        let snap = usingAltScreen ? savedAltCursor : savedMainCursor
        cursorRow = max(0, min(snap.row, rows - 1))
        cursorCol = max(0, min(snap.col, cols - 1))
        currentStyle = snap.style
        pendingWrap = snap.pendingWrap
    }

    // MARK: - CSI Dispatch

    private func dispatchCSI(_ raw: String) {
        guard let final = raw.last else { return }
        var body = String(raw.dropLast())

        var privatePrefix: Character?
        if let first = body.first, first == "?" || first == ">" || first == "!" || first == "<" {
            privatePrefix = first
            body.removeFirst()
        }

        // Strip trailing intermediate bytes (e.g. space in DECSCUSR '2 q')
        var intermediateSuffix = ""
        while let last = body.last, let ascii = last.asciiValue, ascii >= 0x20 && ascii <= 0x2F {
            intermediateSuffix.insert(last, at: intermediateSuffix.startIndex)
            body.removeLast()
        }

        if privatePrefix == "?" {
            handlePrivateCSI(body: body, final: final)
            return
        }
        if privatePrefix != nil || !intermediateSuffix.isEmpty {
            return
        }

        let params = Self.parseCSIParams(body)
        func param(_ index: Int, default def: Int) -> Int {
            guard index < params.count else { return def }
            let val = params[index]
            return val > 0 ? val : def
        }

        switch final {
        case "A": // CUU
            pendingWrap = false
            cursorRow = max(scrollTop, cursorRow - param(0, default: 1))
        case "B", "e": // CUD, VPR
            pendingWrap = false
            cursorRow = min(scrollBottom, cursorRow + param(0, default: 1))
        case "C", "a": // CUF, HPR
            pendingWrap = false
            cursorCol = min(cols - 1, cursorCol + param(0, default: 1))
        case "D": // CUB
            pendingWrap = false
            cursorCol = max(0, cursorCol - param(0, default: 1))
        case "E": // CNL
            pendingWrap = false
            cursorCol = 0
            cursorRow = min(scrollBottom, cursorRow + param(0, default: 1))
        case "F": // CPL
            pendingWrap = false
            cursorCol = 0
            cursorRow = max(scrollTop, cursorRow - param(0, default: 1))
        case "G", "`": // CHA, HPA
            pendingWrap = false
            cursorCol = max(0, min(cols - 1, param(0, default: 1) - 1))
        case "d": // VPA
            pendingWrap = false
            cursorRow = max(0, min(rows - 1, param(0, default: 1) - 1))
        case "H", "f": // CUP, HVP
            pendingWrap = false
            cursorRow = max(0, min(rows - 1, param(0, default: 1) - 1))
            cursorCol = max(0, min(cols - 1, param(1, default: 1) - 1))
        case "s":
            saveCursor()
        case "u":
            restoreCursor()
        case "J":
            handleEraseInDisplay(params.first ?? 0)
        case "K":
            handleEraseInLine(params.first ?? 0)
        case "X": // ECH
            let count = min(cols - cursorCol, param(0, default: 1))
            let blank = SolirTerminalCell(char: " ", width: 1, isContinuation: false, style: backgroundEraseStyle())
            for c in cursorCol..<(cursorCol + count) {
                grid[cursorRow][c] = blank
            }
        case "P": // DCH
            let count = min(cols - cursorCol, param(0, default: 1))
            grid[cursorRow].removeSubrange(cursorCol..<(cursorCol + count))
            let blank = SolirTerminalCell(char: " ", width: 1, isContinuation: false, style: backgroundEraseStyle())
            grid[cursorRow].append(contentsOf: repeatElement(blank, count: count))
        case "@": // ICH
            let count = min(cols - cursorCol, param(0, default: 1))
            let blank = SolirTerminalCell(char: " ", width: 1, isContinuation: false, style: backgroundEraseStyle())
            grid[cursorRow].insert(contentsOf: repeatElement(blank, count: count), at: cursorCol)
            grid[cursorRow].removeLast(count)
        case "L": // IL
            guard cursorRow >= scrollTop && cursorRow <= scrollBottom else { break }
            scrollDown(lines: param(0, default: 1), top: cursorRow, bottom: scrollBottom)
        case "M": // DL
            guard cursorRow >= scrollTop && cursorRow <= scrollBottom else { break }
            scrollUp(lines: param(0, default: 1), top: cursorRow, bottom: scrollBottom, recordScrollback: false)
        case "S": // SU
            scrollUp(lines: param(0, default: 1), top: scrollTop, bottom: scrollBottom, recordScrollback: !usingAltScreen && scrollTop == 0)
        case "T": // SD
            scrollDown(lines: param(0, default: 1), top: scrollTop, bottom: scrollBottom)
        case "r": // DECSTBM
            let top = max(0, min(rows - 1, param(0, default: 1) - 1))
            let bottom = max(0, min(rows - 1, param(1, default: rows) - 1))
            if top < bottom {
                scrollTop = top
                scrollBottom = bottom
            } else {
                scrollTop = 0
                scrollBottom = rows - 1
            }
            cursorRow = 0
            cursorCol = 0
            pendingWrap = false
        case "m": // SGR
            applySGR(body: body, params: params)
        case "n": // DSR
            let code = params.first ?? 0
            if code == 6 {
                let reply = "\u{1B}[\(cursorRow + 1);\(cursorCol + 1)R"
                onReply?(Data(reply.utf8))
            } else if code == 5 {
                onReply?(Data("\u{1B}[0n".utf8))
            }
        case "c": // DA1
            if (params.first ?? 0) == 0 {
                onReply?(Data("\u{1B}[?62;22c".utf8))
            }
        default:
            break
        }
    }

    private func handleEraseInDisplay(_ mode: Int) {
        let blank = SolirTerminalCell(char: " ", width: 1, isContinuation: false, style: backgroundEraseStyle())
        switch mode {
        case 0: // cursor to end
            for c in cursorCol..<cols {
                grid[cursorRow][c] = blank
            }
            if cursorRow + 1 < rows {
                for r in (cursorRow + 1)..<rows {
                    grid[r] = Self.makeRow(cols: cols, style: blank.style)
                }
            }
        case 1: // start to cursor
            if cursorRow > 0 {
                for r in 0..<cursorRow {
                    grid[r] = Self.makeRow(cols: cols, style: blank.style)
                }
            }
            for c in 0...min(cursorCol, cols - 1) {
                grid[cursorRow][c] = blank
            }
        case 2: // entire screen
            for r in 0..<rows {
                grid[r] = Self.makeRow(cols: cols, style: blank.style)
            }
        case 3: // entire screen + scrollback
            scrollback.removeAll(keepingCapacity: false)
            for r in 0..<rows {
                grid[r] = Self.makeRow(cols: cols, style: blank.style)
            }
        default:
            break
        }
    }

    private func handleEraseInLine(_ mode: Int) {
        let blank = SolirTerminalCell(char: " ", width: 1, isContinuation: false, style: backgroundEraseStyle())
        switch mode {
        case 0:
            for c in cursorCol..<cols {
                grid[cursorRow][c] = blank
            }
        case 1:
            for c in 0...min(cursorCol, cols - 1) {
                grid[cursorRow][c] = blank
            }
        case 2:
            grid[cursorRow] = Self.makeRow(cols: cols, style: blank.style)
        default:
            break
        }
    }

    private func handlePrivateCSI(body: String, final: Character) {
        guard final == "h" || final == "l" else { return }
        let enable = (final == "h")
        let modes = Self.parseCSIParams(body)
        for mode in modes {
            switch mode {
            case 1:
                applicationCursorKeys = enable
            case 25:
                cursorVisible = enable
            case 47, 1047, 1049:
                setAlternateScreen(enable, saveCursorFirst: mode == 1049)
            case 2004:
                bracketedPasteMode = enable
            default:
                break
            }
        }
    }

    private func setAlternateScreen(_ enable: Bool, saveCursorFirst: Bool) {
        if enable {
            if !usingAltScreen {
                if saveCursorFirst {
                    saveCursor()
                }
                primaryGrid = grid
                primaryCursorRow = cursorRow
                primaryCursorCol = cursorCol
                primaryScrollTop = scrollTop
                primaryScrollBottom = scrollBottom
                usingAltScreen = true
                grid = Self.makeGrid(cols: cols, rows: rows)
                cursorRow = 0
                cursorCol = 0
                pendingWrap = false
                scrollTop = 0
                scrollBottom = rows - 1
            } else {
                grid = Self.makeGrid(cols: cols, rows: rows)
                cursorRow = 0
                cursorCol = 0
                pendingWrap = false
            }
        } else if usingAltScreen {
            usingAltScreen = false
            if let saved = primaryGrid {
                grid = saved
                primaryGrid = nil
            } else {
                grid = Self.makeGrid(cols: cols, rows: rows)
            }
            cursorRow = max(0, min(primaryCursorRow, rows - 1))
            cursorCol = max(0, min(primaryCursorCol, cols - 1))
            scrollTop = max(0, min(primaryScrollTop, rows - 1))
            scrollBottom = max(scrollTop, min(primaryScrollBottom, rows - 1))
            if saveCursorFirst {
                restoreCursor()
            }
            pendingWrap = false
        }
    }

    private func applySGR(body: String, params: [Int]) {
        if body.isEmpty {
            currentStyle = .default
            return
        }

        // Normalize colon-delimited subparameters (e.g. `38:2::r:g:b`) into sequential tokens.
        let tokens: [Int]
        if body.contains(":") {
            let expanded = body.split(separator: ";", omittingEmptySubsequences: false).flatMap { group -> [Int] in
                let sub = group.split(separator: ":", omittingEmptySubsequences: false)
                if sub.count >= 5 && (sub[0] == "38" || sub[0] == "48") && sub[1] == "2" {
                    let head = Int(sub[0]) ?? 0
                    let r = Int(sub[sub.count - 3]) ?? 0
                    let g = Int(sub[sub.count - 2]) ?? 0
                    let b = Int(sub[sub.count - 1]) ?? 0
                    return [head, 2, r, g, b]
                }
                return [Int(sub.first ?? "") ?? 0]
            }
            tokens = expanded
        } else {
            tokens = params.isEmpty ? [0] : params
        }

        var idx = 0
        while idx < tokens.count {
            let code = tokens[idx]
            switch code {
            case 0:
                currentStyle = .default
            case 1:
                currentStyle.bold = true
            case 2:
                currentStyle.dim = true
            case 3:
                currentStyle.italic = true
            case 4:
                currentStyle.underline = true
            case 7:
                currentStyle.inverse = true
            case 9:
                currentStyle.strikethrough = true
            case 21, 22:
                currentStyle.bold = false
                currentStyle.dim = false
            case 23:
                currentStyle.italic = false
            case 24:
                currentStyle.underline = false
            case 27:
                currentStyle.inverse = false
            case 29:
                currentStyle.strikethrough = false
            case 30...37:
                currentStyle.fg = .ansi(UInt8(code - 30))
            case 38:
                if idx + 2 < tokens.count && tokens[idx + 1] == 5 {
                    let n = UInt8(max(0, min(255, tokens[idx + 2])))
                    currentStyle.fg = .ansi(n)
                    idx += 2
                } else if idx + 4 < tokens.count && tokens[idx + 1] == 2 {
                    let r = UInt8(max(0, min(255, tokens[idx + 2])))
                    let g = UInt8(max(0, min(255, tokens[idx + 3])))
                    let b = UInt8(max(0, min(255, tokens[idx + 4])))
                    currentStyle.fg = .rgb(r, g, b)
                    idx += 4
                }
            case 39:
                currentStyle.fg = .defaultFg
            case 40...47:
                currentStyle.bg = .ansi(UInt8(code - 40))
            case 48:
                if idx + 2 < tokens.count && tokens[idx + 1] == 5 {
                    let n = UInt8(max(0, min(255, tokens[idx + 2])))
                    currentStyle.bg = .ansi(n)
                    idx += 2
                } else if idx + 4 < tokens.count && tokens[idx + 1] == 2 {
                    let r = UInt8(max(0, min(255, tokens[idx + 2])))
                    let g = UInt8(max(0, min(255, tokens[idx + 3])))
                    let b = UInt8(max(0, min(255, tokens[idx + 4])))
                    currentStyle.bg = .rgb(r, g, b)
                    idx += 4
                }
            case 49:
                currentStyle.bg = .defaultBg
            case 90...97:
                currentStyle.fg = .ansi(UInt8(code - 90 + 8))
            case 100...107:
                currentStyle.bg = .ansi(UInt8(code - 100 + 8))
            default:
                break
            }
            idx += 1
        }
    }

    // MARK: - OSC Dispatch

    private func dispatchOSC(_ bytes: [UInt8]) {
        guard let str = String(bytes: bytes, encoding: .utf8),
              let semi = str.firstIndex(of: ";")
        else { return }
        let codeStr = String(str[..<semi])
        let payload = String(str[str.index(after: semi)...])

        switch codeStr {
        case "0", "2":
            onTitleChange?(payload)
        case "7":
            if let url = URL(string: payload), url.scheme == "file" {
                let path = url.path
                if !path.isEmpty {
                    onCwdChange?(path)
                }
            } else if payload.hasPrefix("/") {
                onCwdChange?(payload)
            }
        case "10":
            if payload == "?" {
                let fgReply = isDarkTheme ? "rgb:ecec/ecec/e8e8" : "rgb:1c1c/1b1b/1919"
                onReply?(Data("\u{1B}]10;\(fgReply)\u{1B}\\".utf8))
            }
        case "11":
            if payload == "?" {
                let bgReply = isDarkTheme ? "rgb:1616/1616/1818" : "rgb:fbfb/f8f8/f3f3"
                onReply?(Data("\u{1B}]11;\(bgReply)\u{1B}\\".utf8))
            }
        default:
            break
        }
    }

    // MARK: - Helpers

    private static func makeRow(cols: Int, style: SolirCellStyle = .default) -> [SolirTerminalCell] {
        let cell = SolirTerminalCell(char: " ", width: 1, isContinuation: false, style: style)
        return Array(repeating: cell, count: cols)
    }

    private static func makeGrid(cols: Int, rows: Int) -> [[SolirTerminalCell]] {
        Array(repeating: makeRow(cols: cols), count: rows)
    }

    private static func parseCSIParams(_ body: String) -> [Int] {
        if body.isEmpty { return [] }
        return body.split(separator: ";", omittingEmptySubsequences: false).map { part in
            let main = part.split(separator: ":").first ?? ""
            return Int(main) ?? 0
        }
    }

    private static func terminalColumnWidth(of ch: Character) -> UInt8 {
        let scalars = ch.unicodeScalars
        if scalars.count == 1, let s = scalars.first {
            if s.value < 0x80 {
                return 1
            }
            if s.properties.generalCategory == .nonspacingMark
                || s.properties.generalCategory == .enclosingMark
                || s.properties.generalCategory == .format
            {
                return 0
            }
            if isWideScalar(s) {
                return 2
            }
            return 1
        }
        if scalars.contains(where: { isWideScalar($0) || $0.properties.isEmojiPresentation }) {
            return 2
        }
        return 1
    }

    private static func isWideScalar(_ s: UnicodeScalar) -> Bool {
        let v = s.value
        if s.properties.isEmojiPresentation {
            return true
        }
        switch v {
        case 0x1100...0x115F,
             0x2329...0x232A,
             0x2E80...0x303E,
             0x3040...0x33FF,
             0x3400...0x4DBF,
             0x4E00...0x9FFF,
             0xA000...0xA4CF,
             0xAC00...0xD7A3,
             0xF900...0xFAFF,
             0xFE10...0xFE19,
             0xFE30...0xFE6F,
             0xFF00...0xFF60,
             0xFFE0...0xFFE6,
             0x1F300...0x1F64F,
             0x1F900...0x1F9FF,
             0x20000...0x2FFFD,
             0x30000...0x3FFFD:
            return true
        default:
            return false
        }
    }
}
