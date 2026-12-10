import AppKit
import ApplicationServices
import CoreGraphics
import Darwin
import Foundation

struct SolirComputerUseHostStatus: Sendable {
    let available: Bool
    let running: Bool
    let accessibilityGranted: Bool
    let screenRecordingGranted: Bool
    let requiresPermissions: Bool
    let attribution: String
    let binaryPath: String
    let permissionMode: String
    let error: String?

    func asDictionary() -> [String: Any] {
        var out: [String: Any] = [
            "available": available,
            "running": running,
            "accessibilityGranted": accessibilityGranted,
            "screenRecordingGranted": screenRecordingGranted,
            "requiresPermissions": requiresPermissions,
            "attribution": attribution,
            "binaryPath": binaryPath,
            "permissionMode": permissionMode,
        ]
        if let error, !error.isEmpty {
            out["error"] = error
        }
        return out
    }
}

/// Directly owns and launches the embedded `cua-driver` daemon as a child of `Solir.app`
/// so macOS TCC Accessibility & Screen Recording grants follow Solir's responsibility chain.
final class SolirComputerUseManager: @unchecked Sendable {
    private let lock = NSLock()
    private var process: Process?
    private var socketPath: String = ""
    private var binaryPath: String = ""
    private var lastError: String = ""

    private var hostBundleId: String {
        let bid = Bundle.main.bundleIdentifier?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return bid.isEmpty ? "ai.solir.macos" : bid
    }

    func status() -> SolirComputerUseHostStatus {
        lock.lock()
        let procRunning = process?.isRunning ?? false
        let errMsg = lastError
        lock.unlock()

        let resolvedBin = resolveBinary() ?? ""
        let ax = AXIsProcessTrusted()
        let sr = CGPreflightScreenCaptureAccess()
        return SolirComputerUseHostStatus(
            available: !resolvedBin.isEmpty,
            running: procRunning,
            accessibilityGranted: ax,
            screenRecordingGranted: sr,
            requiresPermissions: true,
            attribution: resolvedBin.isEmpty ? "unavailable" : "host",
            binaryPath: resolvedBin,
            permissionMode: "standard",
            error: errMsg.isEmpty ? nil : errMsg
        )
    }

    func setEnabled(
        _ enabled: Bool,
        onSync: (Bool, String, String, String) -> Void
    ) -> SolirComputerUseHostStatus {
        if !enabled {
            stop()
            onSync(false, "", "", hostBundleId)
            return status()
        }
        return startIfNeeded(onSync: onSync)
    }

    @MainActor
    func requestPermissions() -> (axGranted: Bool, srGranted: Bool, wasRunning: Bool) {
        let axOpts = ["AXTrustedCheckOptionPrompt": true] as CFDictionary
        let ax = AXIsProcessTrustedWithOptions(axOpts)
        let sr = CGRequestScreenCaptureAccess()
        if !sr, let url = URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture") {
            NSWorkspace.shared.open(url)
        } else if !ax, let url = URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility") {
            NSWorkspace.shared.open(url)
        }
        lock.lock()
        let running = process?.isRunning ?? false
        lock.unlock()
        return (ax, sr, running)
    }

    func restartIfRunning(onSync: (Bool, String, String, String) -> Void) -> SolirComputerUseHostStatus {
        stop()
        return startIfNeeded(onSync: onSync)
    }

    func stop() {
        lock.lock()
        let proc = process
        let sock = socketPath
        process = nil
        socketPath = ""
        binaryPath = ""
        lastError = ""
        lock.unlock()

        if let proc, proc.isRunning {
            proc.terminate()
            proc.waitUntilExit()
        }
        if !sock.isEmpty {
            unlink(sock)
        }
    }

    private func startIfNeeded(
        onSync: (Bool, String, String, String) -> Void
    ) -> SolirComputerUseHostStatus {
        lock.lock()
        if let proc = process, proc.isRunning, !socketPath.isEmpty, !binaryPath.isEmpty {
            let sock = socketPath
            let bin = binaryPath
            lock.unlock()
            onSync(true, sock, bin, hostBundleId)
            return status()
        }
        lock.unlock()

        guard let bin = resolveBinary() else {
            lock.lock()
            lastError = "cua-driver binary not found in bundle or PATH"
            lock.unlock()
            onSync(false, "", "", hostBundleId)
            return status()
        }

        let nextSock = "\(NSTemporaryDirectory())solir-cua-\(getpid())-\(Int(Date().timeIntervalSince1970 * 1000)).sock"
        unlink(nextSock)

        let proc = Process()
        proc.executableURL = URL(fileURLWithPath: bin)
        proc.arguments = [
            "serve",
            "--embedded",
            "--permission-mode", "standard",
            "--host-bundle-id", hostBundleId,
            "--socket", nextSock,
        ]
        var env = ProcessInfo.processInfo.environment
        env["CUA_DRIVER_EMBEDDED"] = "1"
        env["CUA_DRIVER_HOST_BUNDLE_ID"] = hostBundleId
        env["CUA_DRIVER_PERMISSION_MODE"] = "standard"
        env["CUA_DRIVER_DISABLE_SCREENCAPTURE"] = "1"
        proc.environment = env
        proc.standardOutput = FileHandle.nullDevice
        proc.standardError = FileHandle.nullDevice

        do {
            try proc.run()
        } catch {
            lock.lock()
            lastError = "failed to launch cua-driver: \(error.localizedDescription)"
            lock.unlock()
            onSync(false, "", "", hostBundleId)
            return status()
        }

        let ready = Self.waitForSocketReady(path: nextSock, proc: proc, timeoutSeconds: 4.0)
        if !ready {
            if proc.isRunning {
                proc.terminate()
                proc.waitUntilExit()
            }
            unlink(nextSock)
            lock.lock()
            lastError = "cua-driver embedded daemon failed to bind socket"
            lock.unlock()
            onSync(false, "", "", hostBundleId)
            return status()
        }

        lock.lock()
        process = proc
        socketPath = nextSock
        binaryPath = bin
        lastError = ""
        lock.unlock()

        onSync(true, nextSock, bin, hostBundleId)
        return status()
    }

    private func resolveBinary() -> String? {
        var candidates: [String] = []
        if let bundled = Bundle.main.resourceURL?.appendingPathComponent("cua-driver").path {
            candidates.append(bundled)
        }
        if let envBin = ProcessInfo.processInfo.environment["CUA_DRIVER_PATH"],
           !envBin.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            candidates.append(envBin.trimmingCharacters(in: .whitespacesAndNewlines))
        }
        let home = NSHomeDirectory()
        candidates.append("\(home)/.local/bin/cua-driver")
        candidates.append("/usr/local/bin/cua-driver")
        candidates.append("/opt/homebrew/bin/cua-driver")
        return candidates.first { FileManager.default.isExecutableFile(atPath: $0) }
    }

    private static func waitForSocketReady(
        path: String,
        proc: Process,
        timeoutSeconds: TimeInterval
    ) -> Bool {
        let deadline = Date().addingTimeInterval(timeoutSeconds)
        while Date() < deadline {
            if !proc.isRunning {
                return false
            }
            if FileManager.default.fileExists(atPath: path) {
                return true
            }
            Thread.sleep(forTimeInterval: 0.04)
        }
        return false
    }
}
