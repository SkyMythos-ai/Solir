import AppKit
import SwiftUI

/// Pure geometry helpers for non-fullscreen window maximize/restore against `NSScreen.visibleFrame`.
enum SolirWindowMaximizeGeometry {
    static func isMaximized(frame: CGRect, visibleFrame: CGRect, tolerance: CGFloat = 8) -> Bool {
        guard visibleFrame.width > 0, visibleFrame.height > 0 else { return false }
        return abs(frame.minX - visibleFrame.minX) <= tolerance &&
            abs(frame.minY - visibleFrame.minY) <= tolerance &&
            abs(frame.width - visibleFrame.width) <= tolerance &&
            abs(frame.height - visibleFrame.height) <= tolerance
    }

    static func nextFrame(
        currentFrame: CGRect,
        visibleFrame: CGRect,
        savedRestoreFrame: CGRect?,
        defaultSize: CGSize = CGSize(width: 1380, height: 880)
    ) -> (target: CGRect, nextSavedRestore: CGRect?, isMaximized: Bool) {
        if !isMaximized(frame: currentFrame, visibleFrame: visibleFrame) {
            return (visibleFrame, currentFrame, true)
        }
        if let saved = savedRestoreFrame, !isMaximized(frame: saved, visibleFrame: visibleFrame) {
            let clampedW = min(max(saved.width, 640), visibleFrame.width)
            let clampedH = min(max(saved.height, 480), visibleFrame.height)
            let clampedX = min(max(saved.minX, visibleFrame.minX), visibleFrame.maxX - clampedW)
            let clampedY = min(max(saved.minY, visibleFrame.minY), visibleFrame.maxY - clampedH)
            return (CGRect(x: clampedX, y: clampedY, width: clampedW, height: clampedH), nil, false)
        }
        let targetW = min(defaultSize.width, max(640, visibleFrame.width - 80))
        let targetH = min(defaultSize.height, max(480, visibleFrame.height - 60))
        let targetX = visibleFrame.minX + (visibleFrame.width - targetW) / 2.0
        let targetY = visibleFrame.minY + (visibleFrame.height - targetH) / 2.0
        return (CGRect(x: targetX, y: targetY, width: targetW, height: targetH), nil, false)
    }
}

@MainActor
@Observable
final class SolirWindowMaximizeController {
    static let shared = SolirWindowMaximizeController()
    private(set) var isMaximized = false
    private var savedRestoreFrames: [ObjectIdentifier: NSRect] = [:]

    private init() {}

    func toggleMaximize(window explicitWindow: NSWindow? = nil) {
        guard let window = explicitWindow ?? NSApp.keyWindow ?? NSApp.mainWindow else { return }
        guard !window.styleMask.contains(.fullScreen) else { return }
        guard let screen = window.screen ?? NSScreen.main else { return }

        let key = ObjectIdentifier(window)
        let decision = SolirWindowMaximizeGeometry.nextFrame(
            currentFrame: window.frame,
            visibleFrame: screen.visibleFrame,
            savedRestoreFrame: savedRestoreFrames[key]
        )
        if let nextSaved = decision.nextSavedRestore {
            savedRestoreFrames[key] = nextSaved
        } else {
            savedRestoreFrames.removeValue(forKey: key)
        }
        isMaximized = decision.isMaximized
        window.setFrame(decision.target, display: true, animate: true)
    }

    func syncState(for window: NSWindow?) {
        guard let window, let screen = window.screen ?? NSScreen.main else { return }
        if window.styleMask.contains(.fullScreen) {
            isMaximized = false
            return
        }
        let maxNow = SolirWindowMaximizeGeometry.isMaximized(frame: window.frame, visibleFrame: screen.visibleFrame)
        if isMaximized != maxNow {
            isMaximized = maxNow
        }
        if !maxNow {
            savedRestoreFrames.removeValue(forKey: ObjectIdentifier(window))
        }
    }

    func clearSavedFrame(for window: NSWindow) {
        savedRestoreFrames.removeValue(forKey: ObjectIdentifier(window))
    }
}

/// Interactive top-bar strip: single-drag moves the window, double-click toggles maximize/restore.
struct SolirTitlebarDragZoomRegion: NSViewRepresentable {
    func makeNSView(context: Context) -> SolirTitlebarDragZoomNSView {
        SolirTitlebarDragZoomNSView()
    }
    func updateNSView(_ nsView: SolirTitlebarDragZoomNSView, context: Context) {}
}

final class SolirTitlebarDragZoomNSView: NSView {
    private var initialMouseDownEvent: NSEvent?

    override var mouseDownCanMoveWindow: Bool { false }
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }

    override func mouseDown(with event: NSEvent) {
        if event.clickCount >= 2 {
            initialMouseDownEvent = nil
            MainActor.assumeIsolated {
                SolirWindowMaximizeController.shared.toggleMaximize(window: window)
            }
            return
        }
        initialMouseDownEvent = event
    }

    override func mouseDragged(with event: NSEvent) {
        if let downEvent = initialMouseDownEvent {
            initialMouseDownEvent = nil
            window?.performDrag(with: downEvent)
            return
        }
        super.mouseDragged(with: event)
    }

    override func mouseUp(with event: NSEvent) {
        initialMouseDownEvent = nil
        super.mouseUp(with: event)
    }
}

/// Configures NSWindow for a transparent full-size content view and positions native macOS
/// Close / Minimize / Zoom traffic lights along the y=28pt centerline concentric with the
/// 10pt-inset floating Liquid Glass sidebar & TopFloatingBar (1:1 with WindowChromeConfigurator.swift).
struct SolirWindowChromeConfigurator: NSViewRepresentable {
    func makeNSView(context: Context) -> SolirChromeConfiguratorNSView {
        SolirChromeConfiguratorNSView()
    }
    func updateNSView(_ nsView: SolirChromeConfiguratorNSView, context: Context) {
        nsView.applyWindowChrome()
    }
}

final class SolirChromeConfiguratorNSView: NSView {
    private weak var configuredWindow: NSWindow?
    private var observers: [NSObjectProtocol] = []

    isolated deinit {
        for tok in observers {
            NotificationCenter.default.removeObserver(tok)
        }
    }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        applyWindowChrome()
    }

    func applyWindowChrome() {
        guard let window else { return }

        if configuredWindow !== window {
            configuredWindow = window
            for tok in observers {
                NotificationCenter.default.removeObserver(tok)
            }
            observers.removeAll()

            window.titleVisibility = .hidden
            window.titlebarAppearsTransparent = true
            window.isOpaque = false
            window.backgroundColor = .clear
            window.styleMask.insert(.fullSizeContentView)

            let nc = NotificationCenter.default
            for name in [
                NSWindow.didResizeNotification,
                NSWindow.didEndLiveResizeNotification,
                NSWindow.didMoveNotification,
                NSWindow.didBecomeKeyNotification,
                NSWindow.didExitFullScreenNotification,
            ] {
                let tok = nc.addObserver(forName: name, object: window, queue: .main) { [weak self, weak window] _ in
                    MainActor.assumeIsolated {
                        self?.positionTrafficLights()
                        SolirWindowMaximizeController.shared.syncState(for: window)
                    }
                }
                observers.append(tok)
            }

            if let container = window.standardWindowButton(.closeButton)?.superview {
                container.postsFrameChangedNotifications = true
                let frameTok = nc.addObserver(forName: NSView.frameDidChangeNotification, object: container, queue: .main) { [weak self] _ in
                    MainActor.assumeIsolated {
                        self?.positionTrafficLights()
                    }
                }
                observers.append(frameTok)
            }
        }

        positionTrafficLights()
        SolirWindowMaximizeController.shared.syncState(for: window)
        DispatchQueue.main.async { [weak self, weak window] in
            self?.positionTrafficLights()
            SolirWindowMaximizeController.shared.syncState(for: window)
        }
    }

    private func positionTrafficLights() {
        guard let window,
              let closeBtn = window.standardWindowButton(.closeButton),
              let miniBtn = window.standardWindowButton(.miniaturizeButton),
              let zoomBtn = window.standardWindowButton(.zoomButton),
              let container = closeBtn.superview else {
            return
        }

        let targetCenterYFromTop: CGFloat = 28.0
        let winHeight = window.frame.height
        let buttons = [closeBtn, miniBtn, zoomBtn]
        let xOffsets: [CGFloat] = [24.0, 44.0, 64.0]

        for (idx, btn) in buttons.enumerated() {
            let winPoint = NSPoint(x: xOffsets[idx], y: winHeight - targetCenterYFromTop)
            let localCenter = container.convert(winPoint, from: nil)
            let targetOrigin = NSPoint(
                x: round(localCenter.x),
                y: round(localCenter.y - btn.frame.height / 2.0)
            )
            if abs(btn.frame.origin.x - targetOrigin.x) > 0.5 || abs(btn.frame.origin.y - targetOrigin.y) > 0.5 {
                btn.setFrameOrigin(targetOrigin)
            }
        }
    }
}
