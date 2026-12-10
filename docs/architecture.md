# SkyBot Architecture

## Design Principles

1. **Single-Binary Local First**: One Go binary serves the CLI, terminal TUI, embedded local Web Workbench, and IM webhook/simulation endpoints.
2. **Zero External Go Dependencies**: Core orchestration, persistence, HTTP API, TUI, and OpenAI-compatible HTTP client use Go standard library only.
3. **Human-in-the-Loop Approval & Explicit Knowledge Distillation**:
   - High-risk operations pause the task in `waiting_approval` and emit structured approval cards formatted for the target IM channel.
   - Lessons from completed tasks become `SkillCandidate`s and only promote into an `Employee`'s permanent `Skills` list after explicit user confirmation.
4. **Portable Asset Contract (`skybot.bundle/v1`)**:
   - Employees and their confirmed skills export as clean JSON bundles ready for sharing with teammates or importing into **SkyMythos Enterprise**.

## Package Map

- `cmd/skybot`: CLI entry point routing `tui`, `serve`, `run`, `employee`, `im`, `model`, and `version`.
- `internal/domain`: Core domain structs (`Employee`, `Skill`, `Task`, `Approval`, `ModelProfile`, `IMAdapterConfig`, `PortableBundle`).
- `internal/store`: Concurrency-safe atomic JSON state persistence under `SKYBOT_HOME` (`~/.skybot` by default).
- `internal/runtime`: `Runtime` interface with `local-demo` (zero-config) and `openai-compatible` (`net/http`) drivers.
- `internal/im`: Open `IMPlugin` interface and built-in adapters (`feishu`, `dingtalk`, `wecom`, `slack`).
- `internal/supervisor`: `Engine` coordinating employee routing, execution, approval resume/reject, skill confirmation, and bundle export.
- `internal/tui`: ANSI terminal UI supporting both interactive commands and natural-language goal dispatch.
- `internal/web`: Embedded single-file HTML workbench (`//go:embed static/index.html`) + REST API.

## Path to Native Desktop App

The embedded Web Workbench communicates exclusively with local REST APIs under `/api/v1/*`. Wrapping `skybot serve` in a lightweight desktop shell (such as Tauri or macOS/Windows system tray host) requires zero backend rewrites.
