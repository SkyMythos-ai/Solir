# Enterprise IM Plugin Guide

SkyBot treats enterprise IM channels as first-class collaboration surfaces through the `IMPlugin` interface in `internal/im/plugin.go`:

```go
type IMPlugin interface {
    ID() string
    Name() string
    BuildApprovalCard(task domain.Task) ApprovalCard
    ParseInbound(payload []byte) (InboundMessage, error)
}
```

## Built-in Reference Adapters

| ID | Platform | Key Capabilities |
| --- | --- | --- |
| `feishu` | Feishu / Lark | Interactive card JSON structure + `@Solir` / `@SkyBot` mention parsing |
| `dingtalk` | DingTalk | ActionCard payload + group `@` command normalization |
| `wecom` | WeCom | Template card payload + markdown summary & approval actions |
| `slack` | Slack | Block Kit approval card + slash/mention payload parsing |

## Adding a New Adapter

1. Implement `IMPlugin` in `internal/im/adapters.go` (or a dedicated file inside `internal/im/`).
2. Register the adapter in `NewRegistry()` and add a default `IMAdapterConfig` entry in `internal/store`.
3. Add unit tests in `internal/im/im_test.go` verifying both `BuildApprovalCard` and `ParseInbound`.
4. Test end-to-end via CLI (`skybot im simulate <id> "<message>"`) or the Web UI **Enterprise IM Hub**.
