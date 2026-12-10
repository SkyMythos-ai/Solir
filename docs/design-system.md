# Solir Design System

Solir pairs **editorial warmth in Light Mode** with **precision neutral graphite in Dark Mode**, built on pure sans-serif typography and strict three-layer material separation.

---

## 1. Dual Theme Palette

### Light Mode — Warm Beige Paper & Deep Ink Black
Warm, calm, high-legibility paper tones anchored by deep editorial ink black (zero orange tint):

| Token | Value | Role |
| --- | --- | --- |
| `--background` | `#F7F3EC` | Layer 0 primary reading and chat canvas |
| `--sidebar` / `--secondary` | `#EFE9DF` | Oat-beige side rails, inputs, and secondary pills |
| `--card` / `--popover` | `#FBF8F3` | Elevated cards, code containers, popovers |
| `--foreground` | `#161513` | Primary editorial ink |
| `--muted-foreground` | `#5C564E` | Secondary metadata and captions |
| `--primary` | `#161513` | Brand emphasis & primary buttons (`#FAF7F2` text) |
| `--accent` | `rgba(22, 21, 19, 0.08)` | Active nav pills and selected sidebar rows |
| `--border` / `--border-strong` | `#E4DDD1` / `#D3C9B9` | 1px crisp warm hairlines |

### Dark Mode — Achromatic Carbon Graphite
Pure neutral dark surfaces inspired by flagship engineering tools (zero blue cast, zero muddy brown, zero ambient glow smears):

| Token | Value | Role |
| --- | --- | --- |
| `--background` | `#131314` | Layer 0 matte neutral carbon canvas |
| `--sidebar` | `#0E0E0F` | Deep neutral side rail |
| `--card` / `--popover` | `#1B1B1D` / `#1E1E20` | Elevated cards, code blocks, popovers |
| `--foreground` | `#F2F2F3` | Crisp off-white primary ink |
| `--muted-foreground` | `#9A9AA0` | Neutral zinc secondary copy |
| `--primary` | `#F4F4F5` | Crisp monochrome primary emphasis (`#0D0D0E` text) |
| `--accent` | `rgba(255, 255, 255, 0.09)` | Active nav pills and selected rows |
| `--border` / `--border-strong` | `rgba(255, 255, 255, 0.08)` / `0.14` | 1px precision hairlines |

Semantic indicators stay restrained across both themes: emerald (`--ok`), amber (`--warn`), and high-contrast red (`--destructive` for Layer 2 security gates).

---

## 2. Typography

- **UI & Long-Form Prose**: Pure sans-serif stack (`Inter`, `-apple-system`, `SF Pro Text`, `SF Pro Display`, system sans-serif). No serif fonts are used anywhere in the product.
- **Code, Telemetry & Timestamps**: `JetBrains Mono`, `SF Mono`, `ui-monospace` with `font-variant-numeric: tabular-nums`.

---

## 3. Three-Layer Material Hierarchy

1. **Layer 0 — Solid Content Canvas (100% Opaque)**:
   - Chat messages, diffs, code editors, and terminals render on solid `--background` / `--card` surfaces so long engineering sessions stay razor-sharp.
2. **Layer 1 — Floating Navigation Chrome (Liquid Glass)**:
   - Reserved exclusively for floating navigation elements: sidebar, top module/toolbar capsules, floating composer dock, and popovers.
   - **macOS 26/27 (`apps/macos`)**: Uses genuine Apple `GlassEffectContainer` and `.glassEffect(.regular.interactive(), in: ...)` compiled with `LC_BUILD_VERSION sdk = 27.2` inside `dist/Solir.app`.
   - **Canvas Dev/Demo Only**: Mounts MIT `bilalgursen/liquid-glass` WebGL2 refraction strictly in `vite dev` and `design/macos-liquid-glass-demo.html`; tree-shaken to **0 KB** in production embed builds (`apps/canvas/dist/`), enforced by `pnpm check:prod-glass`.
3. **Layer 2 — `SecuritySurface` (`INV-09`, Strictly Opaque)**:
   - High-risk approval dialogs are physically isolated from glass blur and theme overrides so risk metadata, command scope, and authorization buttons remain 100% legible.

---

## 4. Brand Policy

- **External Brand**: **`Solir`** is the sole user-facing brand across all window titles, badges, menus, dialogs, and CLI output.
- **Internal Architecture Codename**: `Stave` (`@solir/stave`) is restricted strictly to internal package names, source paths, and engineering documentation.
