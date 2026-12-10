# Solir 三端打通架构设计 RFC：飞书 × GitHub × 五端客户端

> **状态**：Draft（经 `/grill-me` 需求与架构对齐）  
> **参考借鉴**：[makecindy/cindy](https://github.com/makecindy/cindy) 的本地中枢闭环模式，结合 Solir `Stave × Clef` 架构与 `INV-01`–`INV-13` 工程不变量进行原生重构。  
> **关联文档**：[Stave × Clef Blueprint](architecture-solir-clef.md) · [Stave Invariants](standards/stave-invariants.md) · [IM Plugin Guide](im-plugin-guide.md) · [BYO-Relay](../deploy/byo-relay/README.md) · [Open-Core Boundary](open-core-boundary.md)

---

## 1. 背景与设计目标

当前 Solir（`solird` + `Stave` + `Clef` + `iroh`）已具备完整的本地控制面、零 SQLite 事件日志、Git Worktree 隔离、五端共享客户端内核及 `INV-09` 双签审批底座，但在外部协作闭环上存在三处关键缺口：

1. **飞书通道停留在被动 Webhook 骨架**：`internal/im` 仅支持静态审批卡 JSON 与需要公网入口的 HTTP Webhook 验签，且挂接在旧 `supervisor.Engine`（`domain.Task`）上，尚未接入 Clef `Session`、长连接收发、流式卡片、附件或 Agent 工具。
2. **GitHub 集成与 PR 追踪空白**：尚无原生 GitHub API 客户端、会话-PR 绑定、CI/Review/冲突监控以及合并后自动同步本地分支的能力。
3. **缺少统一调度与回链闭环**：缺少承载 `PrFollowWatch`、Cron 定时任务和三端扇出通知的 `internal/scheduler`，也缺少把“飞书回复通知”精准路由回原 PR 会话的账本机制。

本 RFC 定义如何把 **飞书/Lark、GitHub、Solir 五端客户端** 全部收敛到 `solird` 的 **Clef `Session` + `sessionlog.Store`** 单一真相源之上，同时严格遵守零 SQLite、零 CGO、零云端锁定（`INV-13`）与硬件双签审批（`INV-09`）。

---

## 2. 已锁定的 7 项核心架构决策

| # | 决策维度 | 锁定方案 | 对齐的不变量 |
| --- | --- | --- | --- |
| **D1** | 本地直连 vs 云中继边界 | **纯本地直连优先 + 可插拔 Transport 预留 BYO-Relay 扩展口**：优先通过飞书自建应用 WebSocket 长连接与本机 GitHub API 轮询实现零公网 IP、零云锁定闭环；入站抽象 `InboundTransport`，预留给 `deploy/byo-relay` 或企业版的官方飞书 Hook / GitHub App Webhook WSS 隧道。 | `INV-13` |
| **D2** | 统一真相源实体 | **统一收敛到 Clef `Session` + `sessionlog.Store`（按需关联 `Project` / Worktree）**：飞书私聊/群话题、GitHub PR 追踪与客户端对话共用同一个 `SessionID`，写 JSONL 事件流并经 `SyncTopic` 实时广播五端；涉及代码仓库时绑定 `ProjectID` / Worktree。 | `INV-05`、`INV-08` |
| **D3** | 飞书卡片与审批安全 | **按风险分级双轨**：普通问答/选型/低中风险确认可在飞书交互卡片直接点击（校验 `owner_open_id` + 一次性 nonce，群聊自动私发给 owner）；**高风险 `INV-09` 动作**严守客户端 Ed25519 硬件双签，飞书仅推提醒卡 + `solir://approve/<id>` 深链。 | `INV-09` |
| **D4** | 飞书 V1 能力深度 | **V1 一步到位全对齐 Cindy**：Go 守护进程内置飞书/Lark 长连接通道、CardKit 2.0 流式与交互卡片、30MB 附件暂存管线（复用 `solir://` 64 KiB 落盘）、通知回链（`im_notification_origins`）、客户端插话接管止回灌规则，以及面向 Agent 的内置飞书 MCP 泳道工具（含沙箱版 `call_api`）。 | `INV-08`、`INV-12` |
| **D5** | GitHub 集成与读写策略 | **Go 原生直连客户端 + 二级凭证链 + GHE 支持 + 读写兼备**：自建 `internal/github`（GraphQL 主路 + REST 限流降级 + 同源防重定向），支持 `github.com` 与 GitHub Enterprise；凭证按 `本机/托管 gh CLI -> OS Keychain PAT` 降级（预留 GitHub App OAuth）；MCP 同时暴露 PR 只读/绑定工具与受审批保护的写工具，并将 `gh` 暴露给编码 CLI `PATH`。 | `INV-12`、`INV-13` |
| **D6** | 后台调度与 PR 闭环 | **统一 `internal/scheduler` + 分级响应**：统一承载 `PrFollowWatch`（状态签名 diff + 45s 同仓 sibling PR 冲突刷新）、`PrMergedAutoSync`（合并后自动 fast-forward 本机默认分支）、Cron 与预留 Webhook 触发口；PR 跟踪默认 **`notify_and_draft`（自动诊断并三端/飞书推卡，回复或点按钮再动手修）**，可按 PR/项目开启 **`auto_fix`（自动在 Worktree 修复）**。 | `INV-05`、`INV-09` |
| **D7** | 五端 UI 与移动离网兜底 | **共享 Clef v1 + `@solir/stave` / `@solir/ui-react` 一次覆盖五端**（零新增 `NativeModules`）：补齐飞书通道配置卡、会话 PR 状态条与 Review 抽屉、统一收件箱来源徽标与 `inboxHandledAt` 已处理水位；移动端后台断连 `iroh` 时的离网告警由**飞书通知通道天然兜底**，用户点开客户端或直接回复飞书即可接续。 | `INV-01`–`INV-04`、`INV-06`、`INV-07`、`INV-10` |

---

## 3. 总体架构拓扑

```mermaid
flowchart TD
    subgraph Clients["原生客户端 (共享 @solir/stave + @solir/canvas; macOS Tier 1 主战场)"]
        Desktop["macOS Swift (Tier 1) / Tauri Desktop (骨架)"]
        Mobile["iOS / Android 骨架 (iroh P2P + PQC E2EE)"]
    end

    subgraph Solird["solird 本地控制面 (Go 1.26, 零 SQLite / 零 CGO)"]
        ClefGW["Clef Gateway (internal/clef) + Binary Bus"]
        SessionStore["sessionlog.Store (JSONL + bbolt 派生索引 + solir:// blobs)"]
        FeishuBridge["internal/im/feishu (WS 长连接 / CardKit / 附件 / MCP 泳道工具)"]
        GithubSvc["internal/github (GraphQL+REST / gh+Keychain / GHE / MCP)"]
        Scheduler["internal/scheduler (PrFollowWatch / PrMergedAutoSync / Cron / Notifier)"]
        Projects["internal/projects (Worktree / Diff / Coordinator)"]
        Sandbox["internal/sandbox (OS 沙箱 / NetworkProxy / INV-09 Gate)"]
    end

    subgraph External["外部平台 & 可选扩展"]
        FeishuAPI["飞书 / Lark 开放平台 (feishu.cn / larksuite.com)"]
        GitHubAPI["GitHub / GHE (GraphQL & REST)"]
        BYORelay["可选 deploy/byo-relay (未来 Webhook/Hook WSS 隧道)"]
    end

    Desktop <-->|"0600 Unix Socket / Clef Binary"| ClefGW
    Mobile <-->|"iroh QUIC + X25519+ML-KEM-1024"| ClefGW

    ClefGW <--> SessionStore
    ClefGW <--> Projects
    ClefGW <--> Sandbox

    FeishuAPI <-->|"Mode A: 长连接 WSClient 直连"| FeishuBridge
    FeishuBridge <-->|"Session 泳道路由 / 接管止回灌"| ClefGW
    FeishuBridge <-->|"im_routes / im_notification_origins"| SessionStore

    GitHubAPI <-->|"直连 GraphQL/REST + gh CLI"| GithubSvc
    GithubSvc <-->|"github_observations / pr_refs"| SessionStore
    GithubSvc <-->|"签名 diff / 合并自动 fast-forward"| Scheduler
    Scheduler <-->|"唤醒诊断或 auto_fix 回合"| ClefGW
    Scheduler -->|"三端扇出 + 写入通知回链"| FeishuBridge
    Scheduler -->|"SyncTopic 广播 + 桌面通知"| ClefGW
    Scheduler <-->|"Worktree 同步"| Projects

    BYORelay -.->|"可选 Pluggable Transport (V2)"| FeishuBridge
    BYORelay -.->|"可选 Webhook WSS Batch (V2)"| Scheduler
```

---

## 4. 零 SQLite 存储与索引设计（JSONL + `bbolt`）

Solir 严守零 SQLite / 零 CGO 约束，所有新增持久化拆分为 **可审计源数据（JSON/JSONL 文件）** 与 **`<home>/index/bridge.bbolt` 可重建/原子事务索引**：

### 4.1 持久化文件布局（`<SKYBOT_HOME>`）

| 路径 | 权限 | 用途 |
| --- | --- | --- |
| `sessions/<id>/events.XXXX.jsonl` | `0600` | 单一会话真相源，所有飞书入站、PR 诊断、工具调用与回复均追加为带 `idempotencyKey` 的 `EventEnvelope` |
| `sessions/<id>/summary.json` | `0600` | 扩展轻量元数据：`source`（`client\|feishu\|pr`）、`inboxHandledAt`、`lastActivityAt`、`boundPrUrls[]`、`feishuRouteKey`、`wakeReturnSuppressed` |
| `attachments/<sha256>` | `0600` | 复用 `INV-08` 内容寻址存储：飞书入站/出站附件（最大 30MB）落地后以 `solir://attachments/<sessionId>/<sha256>` 引用，避免污染 JSONL |
| `schedules/schedules.json` | `0600` | 调度任务定义（PR Watch 规则、Cron 表达式、响应模式 `notify_and_draft\|auto_fix`、通知开关） |
| `schedules/feishu-grants.json` | `0600` | 防篡改定时飞书投递授权账本（SHA-256 指纹 `digest(scheduleDef + route + bindingGeneration)`，借鉴 Cindy `feishuDeliveryStore`） |
| `index/bridge.bbolt` | `0600` | 纯 Go `bbolt` 原子索引，存放高频反查与幂等去重表 |

### 4.2 `bridge.bbolt` Bucket 设计

| Bucket 名称 | Key | Value (JSON) | 用途 |
| --- | --- | --- | --- |
| `im_routes` | `feishu:<appId>:<chatId>[:<rootMsgId>]` | `{ sessionId, projectId, role: "canonical"\|"channel", botId, ownerOpenId, updatedAt }` | 飞书私聊主会话与群聊/话题泳道到 Clef `SessionID` 的 O(1) 映射 |
| `im_notification_origins` | `feishu:<appId>:<chatId>:<messageId>` | `{ sessionId, scheduleId, prUrl, ownerOpenId, createdAt }` | **核心回链账本**：记录每条主动发往飞书的 PR/任务通知消息，用户引用回复时反查原 `sessionId` |
| `im_inbound_dedupe` | `feishu:<appId>:<messageId>` | `{ seenAt, sessionId }` | 10 分钟 TTL / 1,000 条滑动窗口去重，防止重连重复入站 |
| `im_file_delivery` | `feishu:<connGen>:<opId>` | `{ messageId, state: "sent"\|"unknown", sentAt }` | 附件与定时卡片幂等投递账本，重试复用回执不双发 |
| `pr_session_refs` | `<sessionId>\|<normalizedPrUrl>` | `{ prUrl, host, owner, repo, number, pinned, mode, attachedAt }` | 会话与 PR 的多对多绑定（支持自动提取与手动 `attach/detach/pin`） |
| `github_observations` | `<host>/<owner>/<repo>#<number>` | `{ signature, headSha, checksJson, threadsCursor, mergeState, observedAt }` | PR 状态签名快照与增量游标（30 天 / 200 key 自动裁剪） |
| `card_nonces` | `<nonce>` | `{ approvalId, sessionId, ownerOpenId, riskTier, expiresAt, consumed }` | 低中风险飞书卡片一次性确认防重放校验 |

---

## 5. 模块拆分与关键机制设计

> 所有 Go 新增包严格遵守 `scripts/go-complexity-check.go`（McCabe 圈复杂度 `<= 12`，单函数 `<= 95` 行）；所有 TS 新增模块严格遵守 `pnpm check:stave`（圈复杂度 `<= 10`，单文件 `<= 260` 行，UI 零 `useEffect`/`switch`）。

### 5.1 飞书双工通道与内置 MCP 工具（`internal/im/feishu/`）

建议在 `internal/im/` 下拆分为清晰子包（保留原有 `IMPlugin` 接口兼容）：

```text
internal/im/
├── transport.go              # Pluggable InboundTransport 接口（直连 WS / 未来 BYO-Relay Hook WSS）
├── router.go                 # 统一会话泳道路由、客户端抢占止回灌（WakeRouteGuard）、防双发信号
├── feishu/
│   ├── client.go             # 飞书/Lark REST + WSClient 生命周期管理（feishu.cn / larksuite.com）
│   ├── inbound.go            # 事件解析、去重、@mention 剥离、群成员白名单、30MB 附件落盘 solir://
│   ├── cardkit.go            # CardKit 2.0 流式卡片（create/stream/update/close）+ 节流分片
│   ├── interactive.go        # 卡片按钮/表单回调校验（owner_open_id + nonce + INV-09 风险分流）
│   ├── notification.go       # 主动通知发送 + 写入 im_notification_origins + 回复反查路由
│   ├── mcp_tools.go          # 面向 Agent 的内置飞书 MCP 工具与泳道作用域隔离
│   └── sandbox_api.go        # call_api 沙箱守卫（硬屏蔽 auth/admin/tenant，强制锁 chat_id）
```

**四个核心运行不变量**：
1. **可插拔传输（`InboundTransport`）**：V1 实现 `PersonalWSTransport`（基于飞书官方 Go SDK 长连接，凭证存于 `internal/localenv.SecretStore` / OS Keychain，支持 `feishu` / `lark` 双域名切换与冲突检测）；接口预留 `HookRelayTransport` 供未来接入 `deploy/byo-relay`。
2. **客户端插话抢占交接（Anti-Leak Handoff）**：
   - 飞书入站消息触发 Agent 回合时，在会话上下文写入 `activeReturnRoute = { channel: "feishu", scopeKey, turnSeq }`。
   - 当用户从任意 Solir 客户端通过 `CLEF_OP_SESSION_SEND` 向同一 `sessionId` 发送新消息时，`Clef Gateway` 立即将 `wakeReturnSuppressed = true` 并清空该会话的飞书回传租约——后续回复**只留在客户端**，不再回灌刷屏飞书，直到用户在飞书侧重新发消息或回复通知。
3. **风险分级审批分流（`INV-09` 保底）**：
   - `riskTier == LOW | MEDIUM`（普通澄清提问、多选方案、PR 诊断确认动手、非破坏性只读/回复工具）：支持在飞书交互卡片直接点击；群聊中敏感确认自动设置 `deliverToOwnerDm = true` 仅私发给绑定的 `owner_open_id`，回调核验 `owner_open_id` + `card_nonces` 一次性消耗。
   - `riskTier == HIGH`（越界写文件、破坏性 Shell、force push、直接合并主分支等 `INV-09` 动作）：严禁飞书直接放行；飞书推送高对比度提醒卡 + `solir://approve/<approvalId>` 深链，强制在 Solir 客户端 Layer 2 审批面板完成硬件 Ed25519 双签。
4. **内置飞书 MCP 工具（`solir_feishu`）**：
   - 通用主人工具：`feishu_send_message`、`feishu_send_file`、`feishu_interactive_card`（支持 `create/update/stream/close` + 表单/按钮）；
   - 飞书回合激活的泳道工具：`feishu_reply_text`、`feishu_reply_markdown`、`feishu_reply_file`（非 owner 经 `filepath.EvalSymlinks` 严限在 `workingDir` 内）、`feishu_react`、`feishu_get_chat`、`feishu_get_message`、`feishu_call_api`（正则硬屏蔽 `auth|authen|application|admin|tenant|passport|mina|apaas`，非 owner 仅允许只读 GET 或限定 `im/v1/messages|reactions|images|files`，并强制锁定目标 `chat_id`）。

### 5.2 GitHub 原生客户端与 PR 上下文引擎（`internal/github/`）

```text
internal/github/
├── auth.go                   # 二级凭证链：gh auth token（含 managed gh）-> Keychain PAT（预留 OAuth）
├── http_safety.go            # 同源防重定向 + 禁止 HTTPS->HTTP 降级 + 响应大小与超时上限
├── client.go                 # 纯 Go GraphQL 主路 + REST 限流降级（原生支持 github.com 与 GHE）
├── pr_reader.go              # 批量 PR 状态、CI Checks、Review Threads、变更游标（github_observations）
├── pr_refs.go                # 消息中 PR URL / owner/repo#N 自动提取 + 会话绑定管理
├── merge_sync.go             # PrMergedAutoSync：PR 合并后定位本地主仓执行 fast-forward（10s 冷却）
└── mcp_tools.go              # PR 只读/绑定 MCP 工具 + 受分级审批保护的写工具
```

**关键工程细节**：
- **GHE 支持**：按仓库 remote URL 自动解析 `host`（`github.com` 或企业自建域名），GraphQL 端点自动按 `host == "github.com"` 映射 `https://api.github.com/graphql`，否则映射 `https://<host>/api/graphql`（REST 为 `https://<host>/api/v3`）；`gh auth token --hostname <host>` 与 Keychain 按 `github_pat:<host>` 隔离。
- **托管 `gh` CLI 与 `INV-12` 沙箱对齐**：利用现有 `internal/tools` 的 opt-in 发现机制（`DiscoveryAccess`），优先发现已登录的宿主 `gh` 或引导安装托管 `gh` 到 `<SandboxRoot>/bin/`，并暴露给编码 CLI（Claude Code / Codex / Pi）的受控 `PATH`。
- **内置 GitHub MCP 工具（`solir_github`）**：
  - 只读与绑定：`github_get_pr_status`、`github_get_pr_changes`（增量游标）、`github_get_pr_details`（`checks|threads|comments|reviews|rules`）、`github_find_pr_sessions`、`github_manage_session_prs`；
  - 受控写工具：`github_create_pr`、`github_reply_review_thread`、`github_resolve_review_thread`、`github_comment_issue`（低中风险可飞书确认）、`github_merge_pr`（高风险强制 `INV-09` 客户端 Ed25519 双签）。

### 5.3 统一调度引擎与三端扇出闭环（`internal/scheduler/`）

```text
internal/scheduler/
├── engine.go                 # 调度主循环：Cron + PrFollowWatch + 预留 WebhookIngress
├── pr_watch.go               # 状态签名 diff（过滤 CI 中间态）、45s sibling PR 冲突刷新、空闲立即唤醒
├── notifier.go               # ScheduleNotifier：Clef 客户端广播 + 飞书通知写入 im_notification_origins
├── grants.go                 # feishu-grants.json SHA-256 指纹授权校验与孤儿清理
└── trigger_webhook.go        # Pluggable WebhookTrigger 接口（供 V2 BYO-Relay WSS 隧道接入）
```

**端到端三方闭环流程**：

```mermaid
sequenceDiagram
    participant GH as GitHub / GHE
    participant Watch as PrFollowWatch & Scheduler
    participant Clef as Clef Gateway & sessionlog
    participant Client as 5 端客户端 (Stave UI)
    participant Feishu as 飞书长连接 (Owner 私聊)

    GH->>Watch: 轮询状态签名变化 (CI 失败 / 新 Review / DIRTY 冲突)
    Watch->>Clef: 在绑定 SessionID 追加诊断事件并执行 Agent 诊断回合
    Note over Watch,Clef: 若模式为 auto_fix 则直接在 Worktree 修改代码
    Clef-->>Client: SyncTopic 实时推送流式块与 PR 徽标更新
    Watch->>Watch: 回合结束 -> ScheduleNotifier.Notify()
    par 多端同步扇出
        Watch->>Client: 桌面系统通知 + 未读收件箱置顶 (清除 inboxHandledAt)
        Watch->>Feishu: 发送诊断/修复卡片 (含「开始修复」按钮或 solir:// 审批深链)
    end
    Watch->>Clef: 写入 bbolt im_notification_origins (msgId -> sessionId)
    alt 用户在飞书回复该通知或点「开始修复」
        Feishu->>Clef: 反查 im_notification_origins -> 注入同一 SessionID
        Clef->>Clef: 唤醒 Agent 在原 Worktree 执行并向飞书与客户端同步结果
    else 用户打开桌面/手机端直接插话或签发 INV-09
        Client->>Clef: CLEF_OP_SESSION_SEND / APPROVAL_REPLY (Ed25519)
        Clef->>Clef: 设置 wakeReturnSuppressed=true (后续对话留在客户端)
    end
```

---

## 6. Clef Protobuf 契约与 `@solir/stave` 五端 UI 扩展

为严格保持 `INV-03`（18 个原生设备原语零扩张），所有新增能力全部通过新增 Protobuf 定义与 `@solir/stave` 控制器承载：

### 6.1 新增 `proto/solir/clef/v1/` 契约草案

1. **`ops.proto` 扩展 `ClefOp` 与 `SyncTopic`**：
   - `SyncTopic` 新增：`SYNC_TOPIC_IM_CHANNELS`、`SYNC_TOPIC_GITHUB_PRS`、`SYNC_TOPIC_SCHEDULES`；
   - `ClefOp` 新增：
     - 飞书控制：`CLEF_OP_IM_FEISHU_STATUS`、`CLEF_OP_IM_FEISHU_CONFIGURE`、`CLEF_OP_IM_FEISHU_RECONNECT`、`CLEF_OP_IM_FEISHU_DISCONNECT`；
     - GitHub 控制：`CLEF_OP_GITHUB_AUTH_STATUS`、`CLEF_OP_GITHUB_SET_PAT`、`CLEF_OP_GITHUB_PR_STATUS`、`CLEF_OP_GITHUB_PR_DETAILS`、`CLEF_OP_GITHUB_PR_MANAGE_REFS`；
     - 调度控制：`CLEF_OP_SCHEDULE_LIST`、`CLEF_OP_SCHEDULE_UPSERT`、`CLEF_OP_SCHEDULE_DELETE`、`CLEF_OP_SCHEDULE_RUN_NOW`；
     - 收件箱水位：`CLEF_OP_SESSION_MARK_HANDLED`、`CLEF_OP_SESSION_TAKEOVER_LOCAL`（显式客户端接管）。
2. **`sessions.proto` 扩展 `Session` 字段**：
   - `string source`（`client | feishu | pr_watch | cron`）
   - `string feishu_route_key`（可选）
   - `bool feishu_return_active`（用于 UI 展示「同步回飞书」徽标与一键接管按钮）
   - `repeated string bound_pr_urls`
   - `string inbox_handled_at`（RFC3339，对齐 Cindy `inboxHandledAt` 语义）
3. **新增 `integrations.proto`**：定义 `FeishuChannelState`、`GitHubAuthState`、`PullRequestSummary`、`PullRequestDetails`、`ScheduleRule`、`ScheduleRunRecord`。

### 6.2 `@solir/stave` 与 `@solir/ui-react` 共享面板（一次覆盖 5 端）

- **控制器层（`packages/stave/src/controllers/`，纯 TS 无 React）**：
  - `imChannelsController.ts`：飞书连接态、域名（`feishu`/`lark`）、Owner 绑定状态与重连 Intent；
  - `githubPrController.ts`：会话绑定 PR 列表、CI/Review 状态快照、跟踪模式切换（`notify_and_draft` / `auto_fix`）；
  - `inboxPriority.ts`：纯函数收件箱分级排序（等待 `INV-09` 审批 > 运行中 > 未处理新结果 > 已处理归档），桌面与移动端完全一致。
- **薄 UI 层（`packages/ui-react/src/components/`，严格遵守 `INV-06`/`INV-07`）**：
  - `FeishuSettingsCard.tsx`：App ID / App Secret（通过 `Clef` 存本机 Keychain，前端脱敏回显）、CN/Global 域名切换、连接健康灯与 Owner 绑定提示；
  - `SessionPrBar.tsx` & `PrDetailsDrawer.tsx`：会话顶部紧凑 PR 状态条（CI / Review / Conflict 徽章 + 跟踪开关）与侧边 Review 线程/Checks 抽屉；
  - `SessionSourceBadge.tsx`：侧边栏会话来源徽标（飞书 / PR）与「当前回传飞书 · 点此本地接管」轻量胶囊。

---

## 7. 分阶段实施路线与可独立验收里程碑

为控制变更半径并保证每个 PR 均通过全量自动化门禁（`go test ./...`、`go run scripts/go-complexity-check.go`、`pnpm check:stave`、`buf lint`），拆分为 **4 个独立可验收阶段**：

### Phase 1：存储底座 + 飞书长连接与 Clef Session 双向打通
- **范围**：
  - 落地 `internal/bridgeindex`（`bridge.bbolt` 统一封装：`im_routes`、`im_notification_origins`、`im_inbound_dedupe`、`im_file_delivery`、`card_nonces`）；
  - 落地 `internal/im/feishu/`（长连接 WS、`feishu`/`lark` 双域名、30MB 附件落 `solir://`、CardKit 流式与交互卡片、客户端插话止回灌守卫、`INV-09` 风险分级分流）；
  - 将飞书入站正式接入 `internal/clef` `Gateway` + `sessionlog.Store`，替换/收编旧 `supervisor` 孤立路径；
  - 落地内置 `solir_feishu` MCP 泳道工具与 `call_api` 沙箱守卫。
- **验收标准**：
  - 本机零公网 IP 启动 `solird`，飞书私聊与群聊 `@` 能实时在 Solir 会话流中出现并流式回卡；
  - 30MB 附件正确转为 `solir://` 句柄，JSONL 单条事件不超过 64 KiB（`INV-08`）；
  - 客户端插话后后续回复不再泄漏回飞书；高风险动作尝试经飞书回调直接放行时被 `INV-09` 拒绝并返回测试断言通过。

### Phase 2：GitHub 原生直连客户端、PR 绑定与受控 MCP 工具
- **范围**：
  - 落地 `internal/github/`（`gh-cli` -> Keychain PAT 二级凭证链、GraphQL 主路 + REST 限流降级、同源防重定向、`github.com` + GHE 支持）；
  - 落地 `pr_refs.go`（消息自动提取 PR URL 与 `attach/detach/pin` 管理）和 `merge_sync.go`（`PrMergedAutoSync`）；
  - 落地内置 `solir_github` MCP 只读 + 受控写工具（`github_merge_pr` 强制走 `INV-09`）。
- **验收标准**：
  - Mock HTTP/GraphQL 单元测试覆盖限流自动降级 REST、跨站重定向拒绝、GHE 自定义域名解析、增量游标 `github_observations` 与合并自动 fast-forward；
  - `slr` CLI 与 Agent 可端到端查询 PR CI/Review 线程并关联至 Clef Session。

### Phase 3：统一 Scheduler、PR 自动跟踪与三方闭环回链
- **范围**：
  - 落地 `internal/scheduler/`（`PrFollowWatch` 状态签名 diff + 45s sibling PR 冲突刷新 + Cron + 预留 `WebhookTrigger` 接口）；
  - 落地 `ScheduleNotifier`（三端扇出 + `im_notification_origins` 写入与飞书引用回复精准续聊）和 `feishu-grants.json` 指纹防篡改账本；
  - 支持 `notify_and_draft`（默认）与 `auto_fix`（独立 Worktree）双模式切换。
- **验收标准**：
  - 集成测试完整跑通端到端场景：`模拟 PR CI 失败 -> PrFollowWatch 触发诊断 -> 飞书收到通知并记录 im_notification_origins -> 飞书引用回复「帮我修一下」 -> 自动路由回原 SessionID & Worktree -> 客户端实时同步可见`。

### Phase 4：Clef Protobuf 契约与 `@solir/stave` 五端共享 UI
- **范围**：
  - 新增 `proto/solir/clef/v1/integrations.proto` 并扩展 `ops.proto` / `sessions.proto`，运行 `buf generate`；
  - 落地 `packages/stave` 三个控制器与 `inboxPriority.ts`；
  - 落地 `packages/ui-react` 的 `FeishuSettingsCard`、`SessionPrBar`、`PrDetailsDrawer`、`SessionSourceBadge` 及 `@solir/i18n` 中英词条。
- **验收标准**：
  - `pnpm check:stave` 全门禁 0 告警通过（含 `check-native-spec` 18 原语零变动、`depcruise`、`oxlint`、`React.Profiler` 0 历史重渲染、0 KB dev glass）；
  - `go test ./...` 与 `go run scripts/go-complexity-check.go` 全绿；macOS / Tauri / Web 可完成飞书配置、PR 状态查看与一键接管验证。

---

## 8. 风险与显式边界

1. **飞书 Go SDK 体积与零 CGO 校验**：Phase 1 引入飞书长连接时需核验所选 SDK/实现零 CGO 且不破坏 `solird` 交叉编译与 `go-complexity-check`；若官方 SDK 依赖过重，可抽离最小 Protobuf WS 帧客户端复用现有 `coder/websocket` + `google.golang.org/protobuf`。
2. **移动端离网限制**：在 `INV-13` 零官方云端模式下，iOS/Android 退后台断开 `iroh` 后依赖飞书通知兜底，不承诺原生系统级 APNs 离线弹窗；如需原生离网推送，留作 `deploy/byo-relay` 的独立 V2 扩展。
3. **官方飞书机器人与 GitHub App Webhook**：本 RFC 在 `InboundTransport` 与 `WebhookTrigger` 留出干净接口，但闭源/自托管中继服务端实现本身不在 V1 范围。
