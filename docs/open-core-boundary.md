# Open-Core Boundary: SkyBot (OSS) vs SkyMythos Enterprise

SkyBot and SkyMythos share the same mental model (**Supervisor + Specialized Employees + Enterprise IM + Human Approval + Skill Distillation**) while serving two distinct stages of adoption:

| Layer | SkyBot Local (Apache-2.0) | SkyMythos Enterprise (Commercial) |
| --- | --- | --- |
| **Target User** | Individual developers & small tech teams | 50–5000+ engineering & business organizations |
| **Execution Boundary** | Local workstation process (`~/.skybot`) | Multi-cluster isolated cloud sandboxes (K8s / microVM / E2B) |
| **Credential Security** | User-managed local env vars / local config | Zero-trust center proxy; upstream API keys & tokens never enter sandboxes |
| **Availability & Recovery** | Runs while user workstation is active | 7×24 unattended durable execution across sleep, pod restarts, and multi-day waits |
| **Identity & Compliance** | Single local user | Enterprise OIDC/SSO, multi-workspace RBAC, offboarding tombstones, full audit log |
| **Knowledge Scope** | Personal employee skills & local task logs | Permission-isolated Repository & Project Knowledge with compiler & recall |
| **Cost & Observability** | Basic local model profile management | Department budgets, ROI dashboards, and distributed OpenTelemetry traces |

## Seamless Upgrade Path (`skybot.bundle/v1`)

Employees and confirmed skills created locally in SkyBot can be exported via:

```bash
skybot employee export <employee-id>
```

This generates a self-contained JSON bundle (`schema: "skybot.bundle/v1"`) containing the employee profile and confirmed skills (explicitly excluding local API keys or private credentials) for team sharing or enterprise import.
