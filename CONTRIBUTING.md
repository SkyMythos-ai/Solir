# Contributing to SkyBot

Thank you for your interest in contributing to **SkyBot**!

## Development Setup

```bash
go test -race ./...
go vet ./...
make build
```

SkyBot intentionally keeps zero external Go module dependencies in `go.mod` so anyone can build, audit, and hack on the core locally without supply-chain friction.

## High-Impact Contribution Areas

1. **Enterprise IM Plugins (`internal/im/`)**
   - See [docs/im-plugin-guide.md](docs/im-plugin-guide.md) to add or improve adapters (Microsoft Teams, Mattermost, Discord, custom internal IM gateways).
2. **Runtime & Model Drivers (`internal/runtime/`)**
   - Add native streaming, Anthropic Messages API format, or local CLI bridge wrappers while keeping the `Runtime` interface clean.
3. **Desktop Packaging & TUI Polish**
   - Improvements to terminal rendering (`internal/tui`), keyboard navigation, and future native desktop wrappers (Tauri / macOS / Windows) over `skybot serve`.

## Pull Request Checklist

- Include unit tests (`go test -race ./...` must pass cleanly).
- Keep all code and comments self-contained and free of hardcoded secrets or customer-specific endpoints.
- All contributions are licensed under the Apache License 2.0.
