import AppKit
import CoreGraphics
import Foundation

/// Semantic state for the macOS menu bar icon.
public enum SkyBotMenuBarState: String, Equatable, CaseIterable, Sendable {
    case ready
    case running
    case needsAttention
    case starting
    case offline

    public var accessibilitySummary: String {
        switch self {
        case .ready:
            return "就绪"
        case .running:
            return "执行中"
        case .needsAttention:
            return "待审批或需关注"
        case .starting:
            return "启动中"
        case .offline:
            return "离线"
        }
    }
}

/// Official Solir Prism-S & legacy brand vector renderer for App badge and macOS template icons.
@MainActor
public enum BrandIconRenderer {
    /// Builds the Solir geometric interlocking Prism-S vector path in the 24×24 reference coordinate space.
    public static func makeSolirPrismSPath(transform: CGAffineTransform = .identity) -> CGPath {
        var tx = transform
        let p = CGMutablePath()

        p.move(to: CGPoint(x: 19.2, y: 7.7))
        p.addLine(to: CGPoint(x: 12.0, y: 3.3))
        p.addLine(to: CGPoint(x: 4.8, y: 7.7))
        p.addLine(to: CGPoint(x: 4.8, y: 11.3))
        p.addLine(to: CGPoint(x: 11.3, y: 15.2))
        p.addLine(to: CGPoint(x: 11.3, y: 11.7))
        p.addLine(to: CGPoint(x: 7.9, y: 9.6))
        p.addLine(to: CGPoint(x: 12.0, y: 7.1))
        p.addLine(to: CGPoint(x: 16.1, y: 9.6))
        p.closeSubpath()

        p.move(to: CGPoint(x: 4.8, y: 16.3))
        p.addLine(to: CGPoint(x: 12.0, y: 20.7))
        p.addLine(to: CGPoint(x: 19.2, y: 16.3))
        p.addLine(to: CGPoint(x: 19.2, y: 12.7))
        p.addLine(to: CGPoint(x: 12.7, y: 8.8))
        p.addLine(to: CGPoint(x: 12.7, y: 12.3))
        p.addLine(to: CGPoint(x: 16.1, y: 14.4))
        p.addLine(to: CGPoint(x: 12.0, y: 16.9))
        p.addLine(to: CGPoint(x: 7.9, y: 14.4))
        p.closeSubpath()

        return p.copy(using: &tx) ?? p
    }

    /// Renders a crisp monochrome template Solir Prism-S image for toolbars and capsule pills.
    public static func solirTemplateMark(size: CGFloat = 14) -> NSImage {
        let imgSize = NSSize(width: size, height: size)
        let image = NSImage(size: imgSize, flipped: true) { _ in
            guard let ctx = NSGraphicsContext.current?.cgContext else {
                return false
            }
            let scale = size / 24.0
            let path = makeSolirPrismSPath(transform: CGAffineTransform(scaleX: scale, y: scale))
            ctx.setFillColor(NSColor.black.cgColor)
            ctx.addPath(path)
            ctx.fillPath()
            return true
        }
        image.isTemplate = true
        return image
    }

    /// Builds the official SkyMythos twin-wing vector path in the 256×306 reference coordinate space.
    public static func makeSkyMythosWingPath(transform: CGAffineTransform = .identity) -> CGPath {
        var tx = transform
        let p = CGMutablePath()
        p.move(to: CGPoint(x: 202, y: 1))
        p.addQuadCurve(to: CGPoint(x: 211, y: 8), control: CGPoint(x: 211, y: -3))
        p.addLine(to: CGPoint(x: 211, y: 56))
        p.addQuadCurve(to: CGPoint(x: 206, y: 64), control: CGPoint(x: 211, y: 61))
        p.addLine(to: CGPoint(x: 60, y: 128))
        p.addLine(to: CGPoint(x: 104, y: 148))
        p.addQuadCurve(to: CGPoint(x: 108, y: 154), control: CGPoint(x: 108, y: 150))
        p.addLine(to: CGPoint(x: 108, y: 197))
        p.addQuadCurve(to: CGPoint(x: 101, y: 201), control: CGPoint(x: 108, y: 204))
        p.addLine(to: CGPoint(x: 5, y: 158))
        p.addQuadCurve(to: CGPoint(x: 0, y: 150), control: CGPoint(x: 0, y: 156))
        p.addLine(to: CGPoint(x: 0, y: 99))
        p.addQuadCurve(to: CGPoint(x: 7, y: 90), control: CGPoint(x: 0, y: 93))
        p.closeSubpath()

        p.move(to: CGPoint(x: 165, y: 106))
        p.addLine(to: CGPoint(x: 249, y: 147))
        p.addQuadCurve(to: CGPoint(x: 255, y: 156), control: CGPoint(x: 255, y: 149))
        p.addLine(to: CGPoint(x: 255, y: 207))
        p.addQuadCurve(to: CGPoint(x: 249, y: 215), control: CGPoint(x: 255, y: 212))
        p.addLine(to: CGPoint(x: 46, y: 304))
        p.addQuadCurve(to: CGPoint(x: 35, y: 297), control: CGPoint(x: 35, y: 309))
        p.addLine(to: CGPoint(x: 35, y: 250))
        p.addQuadCurve(to: CGPoint(x: 42, y: 241), control: CGPoint(x: 35, y: 244))
        p.addLine(to: CGPoint(x: 202, y: 175))
        p.addLine(to: CGPoint(x: 161, y: 156))
        p.addQuadCurve(to: CGPoint(x: 157, y: 150), control: CGPoint(x: 157, y: 155))
        p.addLine(to: CGPoint(x: 157, y: 110))
        p.addQuadCurve(to: CGPoint(x: 165, y: 106), control: CGPoint(x: 157, y: 102))
        p.closeSubpath()
        return p.copy(using: &tx) ?? p
    }

    /// Renders an 18×18pt macOS menu bar template icon (`isTemplate = true`).
    public static func menuBarImage(for state: SkyBotMenuBarState) -> NSImage {
        let size = NSSize(width: 18, height: 18)
        let image = NSImage(size: size, flipped: true) { _ in
            guard let ctx = NSGraphicsContext.current?.cgContext else {
                return false
            }
            drawMenuBarVector(in: ctx, state: state)
            return true
        }
        image.isTemplate = true
        return image
    }

    /// Renders the Solir Prism-S app badge image for Light or Dark mode.
    public static func appBadgeImage(size: CGFloat = 64, isDark: Bool = true) -> NSImage {
        let imageSize = NSSize(width: size, height: size)
        let image = NSImage(size: imageSize, flipped: true) { _ in
            guard let ctx = NSGraphicsContext.current?.cgContext else {
                return false
            }
            drawAppBadgeVector(in: ctx, canvasSize: size, isDark: isDark)
            return true
        }
        image.isTemplate = false
        return image
    }

    /// Loads the theme-appropriate 1024px AppIcon PNG bundled in Resources, with vector fallback.
    public static func appIconImage(isDark: Bool) -> NSImage {
        let resourceName = isDark ? "AppIcon-Dark" : "AppIcon-Light"
        if let url = Bundle.main.url(forResource: resourceName, withExtension: "png"),
           let image = NSImage(contentsOf: url) {
            return image
        }
        return appBadgeImage(size: 512, isDark: isDark)
    }

    private static func drawMenuBarVector(in ctx: CGContext, state: SkyBotMenuBarState) {
        ctx.saveGState()
        ctx.beginTransparencyLayer(auxiliaryInfo: nil)

        let wingAlpha: CGFloat
        switch state {
        case .ready, .running, .needsAttention:
            wingAlpha = 1.0
        case .starting:
            wingAlpha = 0.72
        case .offline:
            wingAlpha = 0.45
        }

        let markTx = CGAffineTransform(translationX: 1.5, y: 1.5).scaledBy(x: 0.625, y: 0.625)
        let markPath = makeSolirPrismSPath(transform: markTx)

        ctx.saveGState()
        ctx.setAlpha(wingAlpha)
        ctx.beginTransparencyLayer(auxiliaryInfo: nil)
        ctx.setFillColor(NSColor.black.cgColor)
        ctx.addPath(markPath)
        ctx.fillPath()
        ctx.endTransparencyLayer()
        ctx.restoreGState()

        drawMenuBarStateCutoutAndOverlay(in: ctx, state: state)

        ctx.endTransparencyLayer()
        ctx.restoreGState()
    }

    private static func drawMenuBarStateCutoutAndOverlay(in ctx: CGContext, state: SkyBotMenuBarState) {
        if state == .ready {
            return
        }

        ctx.saveGState()
        ctx.setBlendMode(.clear)
        switch state {
        case .ready:
            break
        case .running, .starting, .needsAttention:
            ctx.fillEllipse(in: CGRect(x: 13.8 - 4.3, y: 13.8 - 4.3, width: 8.6, height: 8.6))
        case .offline:
            ctx.setLineWidth(3.2)
            ctx.setLineCap(.round)
            ctx.move(to: CGPoint(x: 2.2, y: 2.2))
            ctx.addLine(to: CGPoint(x: 15.8, y: 15.8))
            ctx.strokePath()
        }
        ctx.restoreGState()

        ctx.saveGState()
        ctx.setBlendMode(.normal)
        ctx.setFillColor(NSColor.black.cgColor)
        ctx.setStrokeColor(NSColor.black.cgColor)

        switch state {
        case .ready:
            break
        case .running, .starting:
            ctx.setLineWidth(1.4)
            ctx.setLineCap(.round)
            addArcPolyline(to: ctx, center: CGPoint(x: 13.8, y: 13.8), radius: 2.25, startAngle: -.pi, endAngle: -0.22 * .pi)
            ctx.strokePath()
            addArcPolyline(to: ctx, center: CGPoint(x: 13.8, y: 13.8), radius: 2.25, startAngle: 0, endAngle: 0.78 * .pi)
            ctx.strokePath()
            ctx.fillEllipse(in: CGRect(x: 13.8 - 0.95, y: 13.8 - 0.95, width: 1.9, height: 1.9))
        case .needsAttention:
            let stem = CGPath(roundedRect: CGRect(x: 13.05, y: 10.9, width: 1.5, height: 3.1), cornerWidth: 0.75, cornerHeight: 0.75, transform: nil)
            ctx.addPath(stem)
            ctx.fillPath()
            ctx.fillEllipse(in: CGRect(x: 13.8 - 0.9, y: 15.6 - 0.9, width: 1.8, height: 1.8))
        case .offline:
            ctx.setLineWidth(1.65)
            ctx.setLineCap(.round)
            ctx.move(to: CGPoint(x: 2.5, y: 2.5))
            ctx.addLine(to: CGPoint(x: 15.5, y: 15.5))
            ctx.strokePath()
        }
        ctx.restoreGState()
    }

    private static func addArcPolyline(
        to ctx: CGContext,
        center: CGPoint,
        radius: CGFloat,
        startAngle: CGFloat,
        endAngle: CGFloat
    ) {
        let steps = 16
        for i in 0...steps {
            let t = CGFloat(i) / CGFloat(steps)
            let angle = startAngle + (endAngle - startAngle) * t
            let pt = CGPoint(x: center.x + cos(angle) * radius, y: center.y + sin(angle) * radius)
            if i == 0 {
                ctx.move(to: pt)
            } else {
                ctx.addLine(to: pt)
            }
        }
    }

    private static func drawAppBadgeVector(in ctx: CGContext, canvasSize: CGFloat, isDark: Bool) {
        let cs = CGColorSpace(name: CGColorSpace.sRGB) ?? CGColorSpaceCreateDeviceRGB()
        ctx.saveGState()
        let scale = canvasSize / 128.0
        ctx.scaleBy(x: scale, y: scale)

        let tileRect = CGRect(x: 4, y: 4, width: 120, height: 120)
        let cornerRadius: CGFloat = 27.0
        let tilePath = CGPath(roundedRect: tileRect, cornerWidth: cornerRadius, cornerHeight: cornerRadius, transform: nil)

        ctx.saveGState()
        ctx.addPath(tilePath)
        ctx.clip()

        let bgColors: CFArray = isDark
            ? [
                CGColor(colorSpace: cs, components: [0.165, 0.169, 0.180, 1.0])!,
                CGColor(colorSpace: cs, components: [0.102, 0.106, 0.114, 1.0])!,
                CGColor(colorSpace: cs, components: [0.067, 0.067, 0.075, 1.0])!,
            ] as CFArray
            : [
                CGColor(colorSpace: cs, components: [0.988, 0.984, 0.976, 1.0])!,
                CGColor(colorSpace: cs, components: [0.953, 0.941, 0.922, 1.0])!,
                CGColor(colorSpace: cs, components: [0.914, 0.898, 0.871, 1.0])!,
            ] as CFArray
        if let grad = CGGradient(colorsSpace: cs, colors: bgColors, locations: [0.0, 0.45, 1.0]) {
            ctx.drawLinearGradient(grad, start: CGPoint(x: 64, y: 4), end: CGPoint(x: 64, y: 124), options: [.drawsBeforeStartLocation, .drawsAfterEndLocation])
        }

        let glowColors: CFArray = isDark
            ? [
                CGColor(colorSpace: cs, components: [1.0, 1.0, 1.0, 0.12])!,
                CGColor(colorSpace: cs, components: [1.0, 1.0, 1.0, 0.0])!,
            ] as CFArray
            : [
                CGColor(colorSpace: cs, components: [1.0, 1.0, 1.0, 0.65])!,
                CGColor(colorSpace: cs, components: [1.0, 1.0, 1.0, 0.0])!,
            ] as CFArray
        if let glow = CGGradient(colorsSpace: cs, colors: glowColors, locations: [0.0, 1.0]) {
            let center = CGPoint(x: tileRect.midX, y: tileRect.minY + tileRect.height * 0.18)
            ctx.drawRadialGradient(glow, startCenter: center, startRadius: 0, endCenter: center, endRadius: tileRect.width * 0.65, options: [])
        }
        ctx.restoreGState()

        ctx.saveGState()
        let borderRect = tileRect.insetBy(dx: 1.0, dy: 1.0)
        let borderPath = CGPath(roundedRect: borderRect, cornerWidth: cornerRadius - 1.0, cornerHeight: cornerRadius - 1.0, transform: nil)
        ctx.setStrokeColor(
            isDark
                ? CGColor(colorSpace: cs, components: [1.0, 1.0, 1.0, 0.22])!
                : CGColor(colorSpace: cs, components: [0.086, 0.082, 0.075, 0.12])!
        )
        ctx.setLineWidth(1.8)
        ctx.addPath(borderPath)
        ctx.strokePath()
        ctx.restoreGState()

        ctx.saveGState()
        let markTx = CGAffineTransform(translationX: 25, y: 25).scaledBy(x: 3.25, y: 3.25)
        ctx.setFillColor(
            isDark
                ? CGColor(colorSpace: cs, components: [0.957, 0.957, 0.965, 1.0])!
                : CGColor(colorSpace: cs, components: [0.086, 0.082, 0.075, 1.0])!
        )
        ctx.addPath(makeSolirPrismSPath(transform: markTx))
        ctx.fillPath()
        ctx.restoreGState()

        ctx.restoreGState()
    }

    private static let iconCache = NSCache<NSString, NSImage>()

    /// Renders a crisp brand logo icon for the specified local Agent CLI (`claude`, `codex`, `agy`, `qwen`, `pi`, `dsh`, `auto`).
    public static func cliIcon(for cliID: String, size: CGFloat = 15, isDark: Bool = false) -> NSImage {
        let normalized = cliID.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let key = "cli:\(normalized):\(Int(round(size * 10))):\(isDark)" as NSString
        if let cached = iconCache.object(forKey: key) {
            return cached
        }
        let imageSize = NSSize(width: size, height: size)
        let image = NSImage(size: imageSize, flipped: true) { _ in
            guard let ctx = NSGraphicsContext.current?.cgContext else {
                return false
            }
            switch normalized {
            case "claude":
                drawClaudeStarburst(in: ctx, size: size)
            case "codex":
                drawOpenAIBlossom(in: ctx, size: size, isDark: isDark)
            case "agy":
                drawAntigravityDelta(in: ctx, size: size)
            case "qwen":
                drawQwenCrystal(in: ctx, size: size)
            case "pi":
                drawPiBadge(in: ctx, size: size)
            case "dsh", "deepseek":
                drawDeepSeekWhale(in: ctx, size: size, isDark: isDark)
            case "gemini":
                drawGeminiSparkle(in: ctx, size: size)
            default:
                drawAppBadgeVector(in: ctx, canvasSize: size, isDark: isDark)
            }
            return true
        }
        image.isTemplate = false
        iconCache.setObject(image, forKey: key)
        return image
    }

    /// Renders a brand vendor logo inferred from the model ID (OpenAI, Anthropic, Gemini, Qwen, DeepSeek), falling back to the CLI logo.
    public static func modelVendorIcon(
        for modelID: String,
        fallbackCLI: String,
        size: CGFloat = 14,
        isDark: Bool = false
    ) -> NSImage {
        let lower = modelID.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if lower.contains("claude") {
            return cliIcon(for: "claude", size: size, isDark: isDark)
        }
        if lower.contains("gpt") || lower.contains("codex")
            || lower.hasPrefix("o1") || lower.hasPrefix("o3") || lower.hasPrefix("o4")
        {
            return cliIcon(for: "codex", size: size, isDark: isDark)
        }
        if lower.contains("gemini") || lower.contains("orchestrator") {
            return cliIcon(for: "gemini", size: size, isDark: isDark)
        }
        if lower.contains("qwen") {
            return cliIcon(for: "qwen", size: size, isDark: isDark)
        }
        if lower.contains("deepseek") {
            return cliIcon(for: "dsh", size: size, isDark: isDark)
        }
        return cliIcon(for: fallbackCLI, size: size, isDark: isDark)
    }

    // MARK: - CLI & Model Brand Vector Drawers (24×24 reference grid)

    private static func drawClaudeStarburst(in ctx: CGContext, size: CGFloat) {
        let cs = CGColorSpace(name: CGColorSpace.sRGB) ?? CGColorSpaceCreateDeviceRGB()
        ctx.saveGState()
        let scale = size / 24.0
        ctx.scaleBy(x: scale, y: scale)

        let coral = CGColor(colorSpace: cs, components: [0.851, 0.467, 0.341, 1.0])!
        ctx.setFillColor(coral)
        ctx.setStrokeColor(coral)
        ctx.setLineCap(.round)

        // 12-ray Anthropic Claude spark with alternating ray lengths
        let center = CGPoint(x: 12, y: 12)
        let rayAngles: [(deg: CGFloat, len: CGFloat, width: CGFloat)] = [
            (-90, 9.6, 2.2),
            (-58, 7.6, 1.9),
            (-28, 9.5, 2.2),
            (2, 7.4, 1.9),
            (32, 9.6, 2.2),
            (62, 7.6, 1.9),
            (92, 9.5, 2.2),
            (122, 7.5, 1.9),
            (152, 9.4, 2.2),
            (182, 7.4, 1.9),
            (212, 9.5, 2.2),
            (242, 7.5, 1.9),
        ]
        for ray in rayAngles {
            let rad = ray.deg * .pi / 180.0
            let endPt = CGPoint(x: center.x + cos(rad) * ray.len, y: center.y + sin(rad) * ray.len)
            ctx.setLineWidth(ray.width)
            ctx.move(to: center)
            ctx.addLine(to: endPt)
            ctx.strokePath()
        }
        ctx.fillEllipse(in: CGRect(x: center.x - 2.6, y: center.y - 2.6, width: 5.2, height: 5.2))
        ctx.restoreGState()
    }

    private static func drawOpenAIBlossom(in ctx: CGContext, size: CGFloat, isDark: Bool) {
        let cs = CGColorSpace(name: CGColorSpace.sRGB) ?? CGColorSpaceCreateDeviceRGB()
        ctx.saveGState()
        let scale = size / 24.0
        ctx.scaleBy(x: scale, y: scale)

        let ink = isDark
            ? CGColor(colorSpace: cs, components: [0.949, 0.957, 0.973, 1.0])!
            : CGColor(colorSpace: cs, components: [0.094, 0.102, 0.122, 1.0])!
        ctx.setStrokeColor(ink)
        ctx.setLineWidth(1.65)
        ctx.setLineCap(.round)
        ctx.setLineJoin(.round)

        // 6 interlocking rounded loops rotating cleanly around (12, 12)
        for i in 0..<6 {
            ctx.saveGState()
            ctx.translateBy(x: 12, y: 12)
            ctx.rotate(by: CGFloat(i) * (.pi / 3.0))
            let loop = CGMutablePath()
            loop.move(to: CGPoint(x: -2.2, y: -1.3))
            loop.addLine(to: CGPoint(x: -2.2, y: -6.1))
            loop.addCurve(
                to: CGPoint(x: 4.5, y: -6.1),
                control1: CGPoint(x: -2.2, y: -9.8),
                control2: CGPoint(x: 4.5, y: -9.8)
            )
            loop.addLine(to: CGPoint(x: 4.5, y: -2.6))
            ctx.addPath(loop)
            ctx.strokePath()
            ctx.restoreGState()
        }
        ctx.restoreGState()
    }

    private static func drawAntigravityDelta(in ctx: CGContext, size: CGFloat) {
        let cs = CGColorSpace(name: CGColorSpace.sRGB) ?? CGColorSpaceCreateDeviceRGB()
        ctx.saveGState()
        let scale = size / 24.0
        ctx.scaleBy(x: scale, y: scale)

        // Google Antigravity A-delta arch with orbital cutout
        let delta = CGMutablePath()
        delta.move(to: CGPoint(x: 12.0, y: 2.6))
        delta.addCurve(
            to: CGPoint(x: 20.6, y: 19.8),
            control1: CGPoint(x: 14.4, y: 2.6),
            control2: CGPoint(x: 18.6, y: 13.0)
        )
        delta.addQuadCurve(to: CGPoint(x: 19.1, y: 21.2), control: CGPoint(x: 20.9, y: 21.1))
        delta.addCurve(
            to: CGPoint(x: 12.0, y: 15.2),
            control1: CGPoint(x: 16.9, y: 18.2),
            control2: CGPoint(x: 14.4, y: 15.2)
        )
        delta.addCurve(
            to: CGPoint(x: 4.9, y: 21.2),
            control1: CGPoint(x: 9.6, y: 15.2),
            control2: CGPoint(x: 7.1, y: 18.2)
        )
        delta.addQuadCurve(to: CGPoint(x: 3.4, y: 19.8), control: CGPoint(x: 3.1, y: 21.1))
        delta.addCurve(
            to: CGPoint(x: 12.0, y: 2.6),
            control1: CGPoint(x: 5.4, y: 13.0),
            control2: CGPoint(x: 9.6, y: 2.6)
        )
        delta.closeSubpath()

        ctx.saveGState()
        ctx.addPath(delta)
        ctx.clip()

        let colors = [
            CGColor(colorSpace: cs, components: [0.259, 0.522, 0.957, 1.0])!, // #4285F4
            CGColor(colorSpace: cs, components: [0.427, 0.365, 0.965, 1.0])!, // #6D5DF6
            CGColor(colorSpace: cs, components: [0.133, 0.827, 0.933, 1.0])!, // #22D3EE
        ] as CFArray
        if let grad = CGGradient(colorsSpace: cs, colors: colors, locations: [0.0, 0.52, 1.0]) {
            ctx.drawLinearGradient(grad, start: CGPoint(x: 4, y: 3), end: CGPoint(x: 20, y: 21), options: [.drawsBeforeStartLocation, .drawsAfterEndLocation])
        }
        ctx.restoreGState()

        // Inner levitating crescent core
        let core = CGMutablePath()
        core.move(to: CGPoint(x: 12.0, y: 7.7))
        core.addLine(to: CGPoint(x: 14.9, y: 13.3))
        core.addQuadCurve(to: CGPoint(x: 9.1, y: 13.3), control: CGPoint(x: 12.0, y: 11.7))
        core.closeSubpath()
        ctx.setFillColor(CGColor(colorSpace: cs, components: [1.0, 1.0, 1.0, 0.92])!)
        ctx.addPath(core)
        ctx.fillPath()
        ctx.restoreGState()
    }

    private static func drawQwenCrystal(in ctx: CGContext, size: CGFloat) {
        let cs = CGColorSpace(name: CGColorSpace.sRGB) ?? CGColorSpaceCreateDeviceRGB()
        ctx.saveGState()
        let scale = size / 24.0
        ctx.scaleBy(x: scale, y: scale)

        // Outer 6-point rounded crystal hexagon
        let outer = CGMutablePath()
        let center = CGPoint(x: 12, y: 12)
        for i in 0..<6 {
            let a1 = (CGFloat(i) * 60.0 - 90.0) * .pi / 180.0
            let aMid = (CGFloat(i) * 60.0 - 60.0) * .pi / 180.0
            let pOuter = CGPoint(x: center.x + cos(a1) * 9.8, y: center.y + sin(a1) * 9.8)
            let pInner = CGPoint(x: center.x + cos(aMid) * 8.1, y: center.y + sin(aMid) * 8.1)
            if i == 0 {
                outer.move(to: pOuter)
            } else {
                outer.addLine(to: pOuter)
            }
            outer.addLine(to: pInner)
        }
        outer.closeSubpath()

        ctx.saveGState()
        ctx.addPath(outer)
        ctx.clip()
        let colors = [
            CGColor(colorSpace: cs, components: [0.380, 0.361, 0.929, 1.0])!, // #615CED
            CGColor(colorSpace: cs, components: [0.545, 0.361, 0.965, 1.0])!, // #8B5CF6
        ] as CFArray
        if let grad = CGGradient(colorsSpace: cs, colors: colors, locations: [0.0, 1.0]) {
            ctx.drawLinearGradient(grad, start: CGPoint(x: 3, y: 3), end: CGPoint(x: 21, y: 21), options: [.drawsBeforeStartLocation, .drawsAfterEndLocation])
        }
        ctx.restoreGState()

        // Inner crisp white 4-point star
        let star = CGMutablePath()
        star.move(to: CGPoint(x: 12, y: 6.2))
        star.addQuadCurve(to: CGPoint(x: 17.8, y: 12), control: CGPoint(x: 13.6, y: 10.4))
        star.addQuadCurve(to: CGPoint(x: 12, y: 17.8), control: CGPoint(x: 13.6, y: 13.6))
        star.addQuadCurve(to: CGPoint(x: 6.2, y: 12), control: CGPoint(x: 10.4, y: 13.6))
        star.addQuadCurve(to: CGPoint(x: 12, y: 6.2), control: CGPoint(x: 10.4, y: 10.4))
        star.closeSubpath()
        ctx.setFillColor(CGColor(colorSpace: cs, components: [1.0, 1.0, 1.0, 0.95])!)
        ctx.addPath(star)
        ctx.fillPath()
        ctx.restoreGState()
    }

    private static func drawGeminiSparkle(in ctx: CGContext, size: CGFloat) {
        let cs = CGColorSpace(name: CGColorSpace.sRGB) ?? CGColorSpaceCreateDeviceRGB()
        ctx.saveGState()
        let scale = size / 24.0
        ctx.scaleBy(x: scale, y: scale)

        let spark = CGMutablePath()
        spark.move(to: CGPoint(x: 12.0, y: 2.0))
        spark.addCurve(to: CGPoint(x: 22.0, y: 12.0), control1: CGPoint(x: 13.1, y: 8.1), control2: CGPoint(x: 15.9, y: 10.9))
        spark.addCurve(to: CGPoint(x: 12.0, y: 22.0), control1: CGPoint(x: 15.9, y: 13.1), control2: CGPoint(x: 13.1, y: 15.9))
        spark.addCurve(to: CGPoint(x: 2.0, y: 12.0), control1: CGPoint(x: 10.9, y: 15.9), control2: CGPoint(x: 8.1, y: 13.1))
        spark.addCurve(to: CGPoint(x: 12.0, y: 2.0), control1: CGPoint(x: 8.1, y: 10.9), control2: CGPoint(x: 10.9, y: 8.1))
        spark.closeSubpath()

        ctx.saveGState()
        ctx.addPath(spark)
        ctx.clip()
        let colors = [
            CGColor(colorSpace: cs, components: [0.259, 0.522, 0.957, 1.0])!, // #4285F4
            CGColor(colorSpace: cs, components: [0.545, 0.361, 0.965, 1.0])!, // #8B5CF6
            CGColor(colorSpace: cs, components: [0.133, 0.827, 0.933, 1.0])!, // #22D3EE
        ] as CFArray
        if let grad = CGGradient(colorsSpace: cs, colors: colors, locations: [0.0, 0.55, 1.0]) {
            ctx.drawLinearGradient(grad, start: CGPoint(x: 3, y: 3), end: CGPoint(x: 21, y: 21), options: [.drawsBeforeStartLocation, .drawsAfterEndLocation])
        }
        ctx.restoreGState()
        ctx.restoreGState()
    }

    private static func drawPiBadge(in ctx: CGContext, size: CGFloat) {
        let cs = CGColorSpace(name: CGColorSpace.sRGB) ?? CGColorSpaceCreateDeviceRGB()
        ctx.saveGState()
        let scale = size / 24.0
        ctx.scaleBy(x: scale, y: scale)

        let bgRect = CGRect(x: 2, y: 2, width: 20, height: 20)
        let bgPath = CGPath(roundedRect: bgRect, cornerWidth: 5.5, cornerHeight: 5.5, transform: nil)
        ctx.saveGState()
        ctx.addPath(bgPath)
        ctx.clip()
        let colors = [
            CGColor(colorSpace: cs, components: [0.145, 0.388, 0.922, 1.0])!, // #2563EB
            CGColor(colorSpace: cs, components: [0.231, 0.510, 0.965, 1.0])!, // #3B82F6
        ] as CFArray
        if let grad = CGGradient(colorsSpace: cs, colors: colors, locations: [0.0, 1.0]) {
            ctx.drawLinearGradient(grad, start: CGPoint(x: 2, y: 2), end: CGPoint(x: 22, y: 22), options: [])
        }
        ctx.restoreGState()

        ctx.setStrokeColor(CGColor(colorSpace: cs, components: [1.0, 1.0, 1.0, 1.0])!)
        ctx.setLineWidth(2.1)
        ctx.setLineCap(.round)
        ctx.setLineJoin(.round)
        // Top horizontal crossbar of pi
        ctx.move(to: CGPoint(x: 6.5, y: 8.2))
        ctx.addLine(to: CGPoint(x: 17.5, y: 8.2))
        ctx.strokePath()
        // Left leg
        ctx.move(to: CGPoint(x: 9.6, y: 8.2))
        ctx.addLine(to: CGPoint(x: 8.8, y: 16.5))
        ctx.strokePath()
        // Right leg with slight flare
        ctx.move(to: CGPoint(x: 14.5, y: 8.2))
        ctx.addQuadCurve(to: CGPoint(x: 16.3, y: 16.5), control: CGPoint(x: 14.4, y: 15.2))
        ctx.strokePath()
        ctx.restoreGState()
    }

    private static func drawDeepSeekWhale(in ctx: CGContext, size: CGFloat, isDark: Bool) {
        let cs = CGColorSpace(name: CGColorSpace.sRGB) ?? CGColorSpaceCreateDeviceRGB()
        ctx.saveGState()
        let scale = size / 24.0
        ctx.scaleBy(x: scale, y: scale)

        let path = CGMutablePath()
        path.move(to: CGPoint(x: 23.748, y: 4.482))
        path.addCurve(to: CGPoint(x: 23.236, y: 4.716), control1: CGPoint(x: 23.494, y: 4.358), control2: CGPoint(x: 23.384, y: 4.595))
        path.addCurve(to: CGPoint(x: 23.099, y: 4.852), control1: CGPoint(x: 23.185, y: 4.755), control2: CGPoint(x: 23.142, y: 4.806))
        path.addCurve(to: CGPoint(x: 21.726, y: 5.478), control1: CGPoint(x: 22.727, y: 5.249), control2: CGPoint(x: 22.293, y: 5.509))
        path.addCurve(to: CGPoint(x: 19.563, y: 6.326), control1: CGPoint(x: 20.897, y: 5.432), control2: CGPoint(x: 20.189, y: 5.692))
        path.addCurve(to: CGPoint(x: 18.316, y: 4.778), control1: CGPoint(x: 19.430, y: 5.544), control2: CGPoint(x: 18.988, y: 5.078))
        path.addCurve(to: CGPoint(x: 17.361, y: 4.128), control1: CGPoint(x: 17.964, y: 4.622), control2: CGPoint(x: 17.608, y: 4.467))
        path.addCurve(to: CGPoint(x: 17.056, y: 3.354), control1: CGPoint(x: 17.189, y: 3.887), control2: CGPoint(x: 17.142, y: 3.618))
        path.addCurve(to: CGPoint(x: 16.763, y: 3.004), control1: CGPoint(x: 17.001, y: 3.194), control2: CGPoint(x: 16.946, y: 3.031))
        path.addCurve(to: CGPoint(x: 16.407, y: 3.280), control1: CGPoint(x: 16.563, y: 2.973), control2: CGPoint(x: 16.485, y: 3.140))
        path.addCurve(to: CGPoint(x: 15.985, y: 5.120), control1: CGPoint(x: 16.094, y: 3.852), control2: CGPoint(x: 15.973, y: 4.482))
        path.addCurve(to: CGPoint(x: 17.823, y: 8.513), control1: CGPoint(x: 16.012, y: 6.556), control2: CGPoint(x: 16.618, y: 7.700))
        path.addCurve(to: CGPoint(x: 17.952, y: 8.836), control1: CGPoint(x: 17.960, y: 8.606), control2: CGPoint(x: 17.995, y: 8.700))
        path.addCurve(to: CGPoint(x: 17.686, y: 9.669), control1: CGPoint(x: 17.870, y: 9.116), control2: CGPoint(x: 17.772, y: 9.388))
        path.addCurve(to: CGPoint(x: 17.357, y: 9.809), control1: CGPoint(x: 17.631, y: 9.848), control2: CGPoint(x: 17.549, y: 9.886))
        path.addCurve(to: CGPoint(x: 15.621, y: 8.629), control1: CGPoint(x: 16.708, y: 9.530), control2: CGPoint(x: 16.119, y: 9.130))
        path.addCurve(to: CGPoint(x: 13.024, y: 6.171), control1: CGPoint(x: 14.764, y: 7.801), control2: CGPoint(x: 13.990, y: 6.887))
        path.addCurve(to: CGPoint(x: 12.335, y: 5.700), control1: CGPoint(x: 12.800, y: 6.006), control2: CGPoint(x: 12.570, y: 5.849))
        path.addCurve(to: CGPoint(x: 12.723, y: 3.864), control1: CGPoint(x: 11.350, y: 4.743), control2: CGPoint(x: 12.465, y: 3.957))
        path.addCurve(to: CGPoint(x: 11.944, y: 3.436), control1: CGPoint(x: 12.993, y: 3.766), control2: CGPoint(x: 12.816, y: 3.432))
        path.addCurve(to: CGPoint(x: 9.257, y: 4.120), control1: CGPoint(x: 11.072, y: 3.440), control2: CGPoint(x: 10.274, y: 3.731))
        path.addCurve(to: CGPoint(x: 8.792, y: 4.257), control1: CGPoint(x: 9.106, y: 4.178), control2: CGPoint(x: 8.950, y: 4.224))
        path.addCurve(to: CGPoint(x: 5.909, y: 4.155), control1: CGPoint(x: 7.842, y: 4.078), control2: CGPoint(x: 6.870, y: 4.044))
        path.addCurve(to: CGPoint(x: 1.412, y: 6.778), control1: CGPoint(x: 4.024, y: 4.365), control2: CGPoint(x: 2.519, y: 5.257))
        path.addCurve(to: CGPoint(x: 0.152, y: 12.850), control1: CGPoint(x: 0.082, y: 8.606), control2: CGPoint(x: -0.231, y: 10.684))
        path.addCurve(to: CGPoint(x: 3.512, y: 18.503), control1: CGPoint(x: 0.555, y: 15.134), control2: CGPoint(x: 1.721, y: 17.025))
        path.addCurve(to: CGPoint(x: 9.950, y: 20.643), control1: CGPoint(x: 5.370, y: 20.036), control2: CGPoint(x: 7.509, y: 20.787))
        path.addCurve(to: CGPoint(x: 14.944, y: 18.783), control1: CGPoint(x: 11.432, y: 20.558), control2: CGPoint(x: 13.083, y: 20.359))
        path.addCurve(to: CGPoint(x: 16.724, y: 19.180), control1: CGPoint(x: 15.414, y: 19.017), control2: CGPoint(x: 15.906, y: 19.110))
        path.addCurve(to: CGPoint(x: 18.429, y: 19.052), control1: CGPoint(x: 17.354, y: 19.239), control2: CGPoint(x: 17.960, y: 19.150))
        path.addCurve(to: CGPoint(x: 18.848, y: 18.091), control1: CGPoint(x: 19.164, y: 18.896), control2: CGPoint(x: 19.113, y: 18.215))
        path.addCurve(to: CGPoint(x: 16.735, y: 17.165), control1: CGPoint(x: 16.693, y: 17.087), control2: CGPoint(x: 17.166, y: 17.496))
        path.addCurve(to: CGPoint(x: 20.127, y: 10.162), control1: CGPoint(x: 17.831, y: 15.869), control2: CGPoint(x: 19.481, y: 14.523))
        path.addCurve(to: CGPoint(x: 20.127, y: 9.317), control1: CGPoint(x: 20.177, y: 9.815), control2: CGPoint(x: 20.134, y: 9.597))
        path.addCurve(to: CGPoint(x: 20.357, y: 9.061), control1: CGPoint(x: 20.123, y: 9.147), control2: CGPoint(x: 20.162, y: 9.080))
        path.addCurve(to: CGPoint(x: 21.902, y: 8.586), control1: CGPoint(x: 20.898, y: 9.005), control2: CGPoint(x: 21.423, y: 8.844))
        path.addCurve(to: CGPoint(x: 23.995, y: 5.069), control1: CGPoint(x: 23.298, y: 7.823), control2: CGPoint(x: 23.862, y: 6.571))
        path.addCurve(to: CGPoint(x: 23.748, y: 4.481), control1: CGPoint(x: 24.015, y: 4.839), control2: CGPoint(x: 23.991, y: 4.602))
        path.closeSubpath()

        path.move(to: CGPoint(x: 11.581, y: 18.000))
        path.addCurve(to: CGPoint(x: 8.061, y: 15.840), control1: CGPoint(x: 9.492, y: 16.358), control2: CGPoint(x: 8.479, y: 15.817))
        path.addCurve(to: CGPoint(x: 7.826, y: 16.603), control1: CGPoint(x: 7.669, y: 15.864), control2: CGPoint(x: 7.740, y: 16.311))
        path.addCurve(to: CGPoint(x: 8.197, y: 17.342), control1: CGPoint(x: 7.916, y: 16.891), control2: CGPoint(x: 8.033, y: 17.089))
        path.addCurve(to: CGPoint(x: 8.084, y: 17.945), control1: CGPoint(x: 8.311, y: 17.509), control2: CGPoint(x: 8.389, y: 17.758))
        path.addCurve(to: CGPoint(x: 6.187, y: 17.778), control1: CGPoint(x: 7.411, y: 18.361), control2: CGPoint(x: 6.242, y: 17.805))
        path.addCurve(to: CGPoint(x: 2.886, y: 14.471), control1: CGPoint(x: 4.826, y: 16.976), control2: CGPoint(x: 3.687, y: 15.918))
        path.addCurve(to: CGPoint(x: 1.588, y: 9.989), control1: CGPoint(x: 2.112, y: 13.078), control2: CGPoint(x: 1.662, y: 11.584))
        path.addCurve(to: CGPoint(x: 2.065, y: 9.397), control1: CGPoint(x: 1.568, y: 9.603), control2: CGPoint(x: 1.681, y: 9.467))
        path.addCurve(to: CGPoint(x: 3.594, y: 9.358), control1: CGPoint(x: 2.569, y: 9.301), control2: CGPoint(x: 3.086, y: 9.287))
        path.addCurve(to: CGPoint(x: 9.062, y: 12.132), control1: CGPoint(x: 5.726, y: 9.670), control2: CGPoint(x: 7.540, y: 10.623))
        path.addCurve(to: CGPoint(x: 11.264, y: 15.023), control1: CGPoint(x: 9.930, y: 12.992), control2: CGPoint(x: 10.587, y: 14.019))
        path.addCurve(to: CGPoint(x: 13.744, y: 17.937), control1: CGPoint(x: 11.984, y: 16.089), control2: CGPoint(x: 12.758, y: 17.105))
        path.addCurve(to: CGPoint(x: 14.635, y: 18.614), control1: CGPoint(x: 14.092, y: 18.229), control2: CGPoint(x: 14.369, y: 18.451))
        path.addCurve(to: CGPoint(x: 11.581, y: 18.000), control1: CGPoint(x: 13.833, y: 18.704), control2: CGPoint(x: 12.495, y: 18.724))
        path.closeSubpath()

        path.move(to: CGPoint(x: 12.581, y: 11.560))
        path.addCurve(to: CGPoint(x: 12.713, y: 11.307), control1: CGPoint(x: 12.581, y: 11.459), control2: CGPoint(x: 12.630, y: 11.365))
        path.addCurve(to: CGPoint(x: 12.996, y: 11.273), control1: CGPoint(x: 12.796, y: 11.250), control2: CGPoint(x: 12.902, y: 11.237))
        path.addCurve(to: CGPoint(x: 13.196, y: 11.561), control1: CGPoint(x: 13.117, y: 11.317), control2: CGPoint(x: 13.198, y: 11.432))
        path.addCurve(to: CGPoint(x: 13.105, y: 11.779), control1: CGPoint(x: 13.196, y: 11.643), control2: CGPoint(x: 13.164, y: 11.722))
        path.addCurve(to: CGPoint(x: 12.886, y: 11.868), control1: CGPoint(x: 13.047, y: 11.837), control2: CGPoint(x: 12.968, y: 11.869))
        path.addCurve(to: CGPoint(x: 12.669, y: 11.778), control1: CGPoint(x: 12.805, y: 11.868), control2: CGPoint(x: 12.726, y: 11.836))
        path.addCurve(to: CGPoint(x: 12.582, y: 11.560), control1: CGPoint(x: 12.612, y: 11.720), control2: CGPoint(x: 12.581, y: 11.641))
        path.closeSubpath()

        path.move(to: CGPoint(x: 15.691, y: 13.156))
        path.addCurve(to: CGPoint(x: 15.101, y: 13.316), control1: CGPoint(x: 15.491, y: 13.237), control2: CGPoint(x: 15.292, y: 13.307))
        path.addCurve(to: CGPoint(x: 14.303, y: 13.062), control1: CGPoint(x: 14.814, y: 13.326), control2: CGPoint(x: 14.532, y: 13.236))
        path.addCurve(to: CGPoint(x: 13.751, y: 12.304), control1: CGPoint(x: 14.029, y: 12.832), control2: CGPoint(x: 13.833, y: 12.704))
        path.addCurve(to: CGPoint(x: 13.767, y: 11.716), control1: CGPoint(x: 13.723, y: 12.109), control2: CGPoint(x: 13.728, y: 11.910))
        path.addCurve(to: CGPoint(x: 13.528, y: 10.989), control1: CGPoint(x: 13.837, y: 11.389), control2: CGPoint(x: 13.759, y: 11.179))
        path.addCurve(to: CGPoint(x: 12.840, y: 10.790), control1: CGPoint(x: 13.341, y: 10.833), control2: CGPoint(x: 13.102, y: 10.790))
        path.addCurve(to: CGPoint(x: 12.586, y: 10.712), control1: CGPoint(x: 12.750, y: 10.785), control2: CGPoint(x: 12.663, y: 10.758))
        path.addCurve(to: CGPoint(x: 12.472, y: 10.354), control1: CGPoint(x: 12.476, y: 10.658), control2: CGPoint(x: 12.386, y: 10.522))
        path.addCurve(to: CGPoint(x: 12.664, y: 10.144), control1: CGPoint(x: 12.500, y: 10.300), control2: CGPoint(x: 12.632, y: 10.168))
        path.addCurve(to: CGPoint(x: 13.810, y: 10.160), control1: CGPoint(x: 13.020, y: 9.942), control2: CGPoint(x: 13.431, y: 10.008))
        path.addCurve(to: CGPoint(x: 14.811, y: 10.942), control1: CGPoint(x: 14.162, y: 10.304), control2: CGPoint(x: 14.428, y: 10.568))
        path.addCurve(to: CGPoint(x: 15.496, y: 11.856), control1: CGPoint(x: 15.202, y: 11.393), control2: CGPoint(x: 15.273, y: 11.518))
        path.addCurve(to: CGPoint(x: 15.941, y: 12.704), control1: CGPoint(x: 15.672, y: 12.121), control2: CGPoint(x: 15.832, y: 12.393))
        path.addCurve(to: CGPoint(x: 15.691, y: 13.156), control1: CGPoint(x: 16.008, y: 12.899), control2: CGPoint(x: 15.922, y: 13.058))
        path.closeSubpath()

        // Signature DeepSeek brand blue (#4D6BFE), brightened slightly on dark backgrounds for contrast.
        let fillColor = isDark
            ? CGColor(colorSpace: cs, components: [0.424, 0.529, 1.000, 1.0])! // #6C87FF
            : CGColor(colorSpace: cs, components: [0.302, 0.420, 0.996, 1.0])! // #4D6BFE
        ctx.setFillColor(fillColor)
        ctx.addPath(path)
        ctx.fillPath(using: .winding)
        ctx.restoreGState()
    }
}
