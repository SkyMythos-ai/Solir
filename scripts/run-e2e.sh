#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT_DIR"

export DEVELOPER_DIR="/Applications/Xcode.app/Contents/Developer"

echo "==> [1/6] Go vet & race test suite (including TestSkyBotFullSkyMythosParityE2E)"
go vet ./...
go test -count=1 -race ./...

echo "==> [2/6] Swift macOS shell build (apps/macos)"
(cd apps/macos && swift build)

echo "==> [3/6] Building native Solir.app (macOS 27 Liquid Glass)"
./scripts/build-solir-macos-app.sh

echo "==> [4/6] Installing /Applications/Solir.app"
pkill -x Solir || true
pkill -f '/Applications/Solir.app/' || true
sleep 1
rm -rf /Applications/Solir.app
ditto "$ROOT_DIR/dist/Solir.app" /Applications/Solir.app

echo "==> [5/6] Launching /Applications/Solir.app & waiting for embedded solird"
open -a /Applications/Solir.app

DAEMON_PID=""
DAEMON_PORT=""
for _ in $(seq 1 40); do
  DAEMON_PID="$(pgrep -f '/Applications/Solir.app/Contents/Helpers/solird' | head -n1 || true)"
  if [[ -n "$DAEMON_PID" ]]; then
    DAEMON_PORT="$(lsof -Pan -p "$DAEMON_PID" -iTCP -sTCP:LISTEN 2>/dev/null | awk 'NR>1 {print $9}' | sed 's/.*://' | head -n1 || true)"
    if [[ -n "$DAEMON_PORT" ]]; then
      break
    fi
  fi
  sleep 0.5
done

if [[ -z "$DAEMON_PID" || -z "$DAEMON_PORT" ]]; then
  echo "ERROR: SkyBot embedded skybot serve daemon did not listen within 20s" >&2
  exit 1
fi

BASE_URL="http://127.0.0.1:${DAEMON_PORT}"
echo "    Live daemon ready: pid=${DAEMON_PID} url=${BASE_URL}"

echo "==> [6/6] Running live black-box HTTP & SSE E2E checks (with cleanup trap)"
TMP_REPO="$(mktemp -d /tmp/skybot-live-e2e.XXXXXX)"
TEMP_PROJECT_ID=""
TEMP_PM_ITEM_ID=""

cleanup() {
  set +e
  if [[ -n "${TEMP_PROJECT_ID:-}" ]]; then
    curl -sS -X DELETE "${BASE_URL}/api/v1/desktop/projects/${TEMP_PROJECT_ID}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${TEMP_PM_ITEM_ID:-}" ]]; then
    curl -sS -X DELETE "${BASE_URL}/api/v1/desktop/personal-memory/items/${TEMP_PM_ITEM_ID}" >/dev/null 2>&1 || true
  fi
  rm -rf "$TMP_REPO" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# 6.1 Health & Bootstrap check
HEALTH_JSON="$(curl -fsS "${BASE_URL}/api/v1/health")"
echo "    Health: ${HEALTH_JSON}"
BOOT_JSON="$(curl -fsS "${BASE_URL}/api/v1/desktop/bootstrap")"
python3 - "$BOOT_JSON" <<'PY'
import json, os, sys
data = json.loads(sys.argv[1])
for key in ("envVars", "envSecrets", "projects", "mcpServers", "automations", "automationRuns", "automationTriggers", "authorizedDirs", "clis", "skills"):
    assert isinstance(data.get(key), list), f"{key} must be a JSON array, got {type(data.get(key))}"
assert isinstance(data.get("personalMemory"), dict), "personalMemory missing"
assert isinstance(data.get("piRuntime"), dict), "piRuntime missing"
assert isinstance(data.get("defaultCoordinatorCli"), str) and data.get("defaultCoordinatorCli"), "defaultCoordinatorCli missing"
codex_cache_path = os.path.expanduser("~/.codex/models_cache.json")
for c in data["clis"]:
    if c.get("found"):
        assert c.get("defaultModel"), f"missing defaultModel for found CLI {c.get('id')}"
        assert isinstance(c.get("models"), list) and len(c["models"]) > 0, f"missing models list for {c.get('id')}"
        if c["id"] == "agy":
            assert c["defaultModel"] != "gemini-2.5-pro", f"agy should not use hardcoded fallback model: {c}"
            assert len(c["models"]) >= 5, f"expected >=5 real agy models, got {c['models']}"
        if c["id"] == "codex" and os.path.exists(codex_cache_path):
            assert "gpt-5.4" not in c["models"], f"codex should not inject hardcoded gpt-5.4 when models_cache.json exists: {c['models']}"
            assert len(c["models"]) >= 2, f"expected >=2 real codex models, got {c['models']}"
        if c["id"] in ("claude", "codex", "agy"):
            effs = c.get("effortLevels") or []
            assert len(effs) >= 3, f"expected effortLevels for {c['id']}, got {c}"
        print(f"      CLI {c['id']}: defaultModel={c['defaultModel']} ({len(c['models'])} models: {c['models'][:4]}), defaultEffort={c.get('defaultEffort') or '-'} ({len(c.get('effortLevels') or [])} efforts)")
print("    Bootstrap JSON contract verified:", len(data["clis"]), "CLIs,", len(data["skills"]), "Skills, defaultCoordinatorCli=", data["defaultCoordinatorCli"])
PY

# 6.2 Personal Memory live upsert + delete
PM_RESP="$(curl -fsS -X POST -H "Content-Type: application/json" \
  -d '{"category":"preference","content":"__e2e_live_temp_rule__","enabled":true}' \
  "${BASE_URL}/api/v1/desktop/personal-memory/items")"
TEMP_PM_ITEM_ID="$(python3 - "$PM_RESP" <<'PY'
import json, sys
pm = json.loads(sys.argv[1])
matches = [it["id"] for it in pm.get("items", []) if it.get("content") == "__e2e_live_temp_rule__"]
assert len(matches) == 1, f"expected created pm item, got {pm}"
print(matches[0])
PY
)"
curl -fsS -X DELETE "${BASE_URL}/api/v1/desktop/personal-memory/items/${TEMP_PM_ITEM_ID}" >/dev/null
TEMP_PM_ITEM_ID=""

# 6.3 Temporary Git Repo -> Project CRUD + AGENTS.md + memory.md + Session Files + /clean + Archive + SSE
git -C "$TMP_REPO" init -b main >/dev/null
git -C "$TMP_REPO" config user.email "e2e@skybot.local"
git -C "$TMP_REPO" config user.name "SkyBot E2E"
printf "# Live E2E\n" > "${TMP_REPO}/README.md"
git -C "$TMP_REPO" add README.md
git -C "$TMP_REPO" commit -m "init" >/dev/null

PROJ_RESP="$(curl -fsS -X POST -H "Content-Type: application/json" \
  -d "{\"name\":\"Live-E2E-Temp\",\"dir\":\"${TMP_REPO}\",\"description\":\"live blackbox check\"}" \
  "${BASE_URL}/api/v1/desktop/projects")"
TEMP_PROJECT_ID="$(python3 - "$PROJ_RESP" <<'PY'
import json, sys
p = json.loads(sys.argv[1])
assert p.get("id") and p.get("isGitRepo") is True, f"unexpected project: {p}"
print(p["id"])
PY
)"
echo "    Created temporary project: ${TEMP_PROJECT_ID}"

curl -fsS -X PUT -H "Content-Type: application/json" \
  -d '{"agentsMd":"# Live E2E Agents Rules\n"}' \
  "${BASE_URL}/api/v1/desktop/projects/${TEMP_PROJECT_ID}/agents-md" >/dev/null

curl -fsS -X PUT -H "Content-Type: application/json" \
  -d '{"memory":"- Live E2E memory\n"}' \
  "${BASE_URL}/api/v1/desktop/projects/${TEMP_PROJECT_ID}/memory" >/dev/null

curl -fsS -X PUT -H "Content-Type: application/json" \
  -d '{"scope":"inputs","path":"live-spec.md","content":"hello live input"}' \
  "${BASE_URL}/api/v1/desktop/projects/${TEMP_PROJECT_ID}/file" >/dev/null

curl -fsS -X PUT -H "Content-Type: application/json" \
  -d '{"scope":"artifacts","path":"live-out.md","content":"hello live artifact"}' \
  "${BASE_URL}/api/v1/desktop/projects/${TEMP_PROJECT_ID}/file" >/dev/null

FILES_JSON="$(curl -fsS "${BASE_URL}/api/v1/desktop/projects/${TEMP_PROJECT_ID}/files")"
python3 - "$FILES_JSON" <<'PY'
import json, sys
files = json.loads(sys.argv[1]).get("files", [])
keys = {(f["scope"], f["path"]) for f in files}
assert ("inputs", "live-spec.md") in keys and ("artifacts", "live-out.md") in keys, f"missing files: {keys}"
PY

CLEAN_JSON="$(curl -fsS -X POST "${BASE_URL}/api/v1/desktop/projects/${TEMP_PROJECT_ID}/context/clean")"
python3 - "$CLEAN_JSON" <<'PY'
import json, sys
c = json.loads(sys.argv[1])
assert c.get("cleaned") is True and c.get("contextStartAt"), f"clean failed: {c}"
PY

ARCH_JSON="$(curl -fsS -X PATCH -H "Content-Type: application/json" -d '{"archived":true,"coordinatorCli":"codex"}' "${BASE_URL}/api/v1/desktop/projects/${TEMP_PROJECT_ID}")"
python3 - "$ARCH_JSON" <<'PY'
import json, sys
p = json.loads(sys.argv[1])
assert p.get("archived") is True, "expected archived=true"
assert p.get("coordinatorCli") == "codex", f"expected coordinatorCli=codex, got {p}"
PY

STATE_JSON="$(curl -fsS "${BASE_URL}/api/v1/desktop/projects/${TEMP_PROJECT_ID}/state")"
python3 - "$STATE_JSON" <<'PY'
import json, sys
s = json.loads(sys.argv[1])
assert "Live E2E Agents Rules" in s.get("agentsMd", ""), "agentsMd not persisted"
assert "Live E2E memory" in s.get("memory", ""), "memory not persisted"
assert s.get("contextStartAt"), "contextStartAt missing"
PY

SSE_SAMPLE="$(curl -sN --max-time 2 "${BASE_URL}/api/v1/desktop/projects/${TEMP_PROJECT_ID}/events" || true)"
if [[ "$SSE_SAMPLE" != *": connected ${TEMP_PROJECT_ID}"* ]]; then
  echo "ERROR: SSE stream did not emit connected heartbeat for ${TEMP_PROJECT_ID}: ${SSE_SAMPLE}" >&2
  exit 1
fi

curl -fsS -X DELETE "${BASE_URL}/api/v1/desktop/projects/${TEMP_PROJECT_ID}/file?scope=inputs&path=live-spec.md" >/dev/null
curl -fsS -X DELETE "${BASE_URL}/api/v1/desktop/projects/${TEMP_PROJECT_ID}/file?scope=artifacts&path=live-out.md" >/dev/null
curl -fsS -X DELETE "${BASE_URL}/api/v1/desktop/projects/${TEMP_PROJECT_ID}" >/dev/null
TEMP_PROJECT_ID=""

APP_PID="$(pgrep -x Solir | head -n1 || true)"
echo "==> ALL E2E CHECKS PASSED!"
echo "    App: /Applications/Solir.app (Solir pid=${APP_PID:-running}, solird pid=${DAEMON_PID}, url=${BASE_URL})"
