//! Managed `solird` Clef sidecar lifecycle for Tauri 2 Desktop Client (INV-03).
//! Launches `solird --socket <path> --handshake-stdin` over a 0600 Unix domain socket (zero TCP ports)
//! with ExitWithParent stdin lifecycle and raw Clef binary frame relay.

use std::collections::HashMap;
use std::io::{Read, Write};
use std::path::PathBuf;
use std::process::{Child, ChildStdin, Command, Stdio};
use std::sync::Mutex;
use std::thread;
use std::time::{Duration, Instant};

use ed25519_dalek::{Signer, SigningKey};
use rand::rngs::OsRng;
use serde::Serialize;

pub struct SolirdSidecar {
    pub socket_path: String,
    pub boot_secret: String,
    pub device_public_key_hex: String,
    signing_key: SigningKey,
    stdin_guard: Mutex<Option<ChildStdin>>,
    child: Mutex<Option<Child>>,
    #[cfg(unix)]
    sock_writer: Mutex<Option<std::os::unix::net::UnixStream>>,
}

impl SolirdSidecar {
    pub fn start(initial_secrets: &HashMap<String, String>) -> Result<Self, String> {
        let mut rng = OsRng;
        let signing_key = SigningKey::generate(&mut rng);
        let device_public_key_hex = hex::encode(signing_key.verifying_key().to_bytes());
        let mut secret_bytes = [0u8; 32];
        rand::RngCore::fill_bytes(&mut rng, &mut secret_bytes);
        let boot_secret = hex::encode(secret_bytes);

        let socket_path = std::env::temp_dir()
            .join(format!("solir-tauri-{}.sock", std::process::id()))
            .to_string_lossy()
            .into_owned();

        let bin = resolve_solird_binary()?;
        let mut child = Command::new(&bin)
            .args(["--socket", &socket_path, "--handshake-stdin"])
            .stdin(Stdio::piped())
            .stdout(Stdio::null())
            .stderr(Stdio::inherit())
            .spawn()
            .map_err(|e| format!("failed to spawn solird ({}): {e}", bin.display()))?;

        let mut stdin = child
            .stdin
            .take()
            .ok_or_else(|| "solird stdin unavailable".to_string())?;
        let hs_payload = serde_json::json!({
            "bootSecret": boot_secret,
            "devicePubKey": device_public_key_hex,
            "hostName": "TauriDesktop",
            "secrets": initial_secrets,
        });
        let hs = format!("{hs_payload}\n");
        stdin
            .write_all(hs.as_bytes())
            .map_err(|e| format!("write solird handshake: {e}"))?;
        let _ = stdin.flush();

        wait_for_socket_ready(&socket_path, Duration::from_secs(4))?;

        Ok(Self {
            socket_path,
            boot_secret,
            device_public_key_hex,
            signing_key,
            stdin_guard: Mutex::new(Some(stdin)),
            child: Mutex::new(Some(child)),
            #[cfg(unix)]
            sock_writer: Mutex::new(None),
        })
    }

    /// Streams live Keychain secret updates to `solird` strictly over the OS-private stdin pipe.
    pub fn sync_secrets(
        &self,
        set: &HashMap<String, String>,
        delete: &[String],
    ) -> Result<(), String> {
        let mut guard = self
            .stdin_guard
            .lock()
            .map_err(|_| "solird stdin lock poisoned".to_string())?;
        let stdin = guard
            .as_mut()
            .ok_or_else(|| "solird stdin pipe closed".to_string())?;
        let line = serde_json::json!({
            "op": "secrets.sync",
            "set": set,
            "delete": delete,
        });
        let encoded = format!("{line}\n");
        stdin
            .write_all(encoded.as_bytes())
            .map_err(|e| format!("write solird secrets.sync: {e}"))?;
        stdin
            .flush()
            .map_err(|e| format!("flush solird secrets.sync: {e}"))
    }

    /// Streams host-owned embedded `cua-driver` endpoint status to `solird` over stdin.
    pub fn sync_computer_use(
        &self,
        active: bool,
        socket_path: &str,
        binary_path: &str,
        host_bundle_id: &str,
    ) -> Result<(), String> {
        let mut guard = self
            .stdin_guard
            .lock()
            .map_err(|_| "solird stdin lock poisoned".to_string())?;
        let stdin = guard
            .as_mut()
            .ok_or_else(|| "solird stdin pipe closed".to_string())?;
        let line = serde_json::json!({
            "op": "computer_use.sync",
            "computerUse": {
                "active": active,
                "socketPath": socket_path,
                "binaryPath": binary_path,
                "hostBundleId": host_bundle_id,
            },
        });
        let encoded = format!("{line}\n");
        stdin
            .write_all(encoded.as_bytes())
            .map_err(|e| format!("write solird computer_use.sync: {e}"))?;
        stdin
            .flush()
            .map_err(|e| format!("flush solird computer_use.sync: {e}"))
    }

    pub fn sign_approval(&self, challenge_hash: &str, nonce: &str, grant_scope: &str) -> String {
        let msg = format!(
            "solir.clef.approval.v1|{}|{}|{}",
            challenge_hash.trim(),
            nonce.trim(),
            grant_scope.trim().to_lowercase()
        );
        hex::encode(self.signing_key.sign(msg.as_bytes()).to_bytes())
    }

    #[cfg(unix)]
    pub fn connect_stream<F>(&self, on_frame: F) -> Result<(), String>
    where
        F: Fn(Vec<u8>) + Send + 'static,
    {
        use std::os::unix::net::UnixStream;
        let mut stream =
            UnixStream::connect(&self.socket_path).map_err(|e| format!("connect UDS: {e}"))?;
        let line = format!("{}\n", self.boot_secret);
        stream
            .write_all(line.as_bytes())
            .map_err(|e| format!("write bootSecret: {e}"))?;
        let mut reader = stream.try_clone().map_err(|e| format!("clone UDS: {e}"))?;
        if let Ok(mut guard) = self.sock_writer.lock() {
            *guard = Some(stream);
        }
        thread::spawn(move || {
            let mut header = [0u8; 5];
            while reader.read_exact(&mut header).is_ok() {
                let len = u32::from_be_bytes([header[1], header[2], header[3], header[4]]) as usize;
                if len > 16 * 1024 * 1024 {
                    break;
                }
                let mut payload = vec![0u8; len];
                if len > 0 && reader.read_exact(&mut payload).is_err() {
                    break;
                }
                let mut full = Vec::with_capacity(5 + len);
                full.extend_from_slice(&header);
                full.extend_from_slice(&payload);
                on_frame(full);
            }
        });
        Ok(())
    }

    #[cfg(unix)]
    pub fn send_frame(&self, bytes: &[u8]) -> Result<(), String> {
        let mut guard = self
            .sock_writer
            .lock()
            .map_err(|_| "socket writer lock poisoned".to_string())?;
        let stream = guard
            .as_mut()
            .ok_or_else(|| "Clef socket not connected".to_string())?;
        stream
            .write_all(bytes)
            .map_err(|e| format!("write Clef frame: {e}"))
    }

    #[cfg(not(unix))]
    pub fn send_frame(&self, _bytes: &[u8]) -> Result<(), String> {
        Ok(())
    }

    pub fn stop(&self) {
        if let Ok(mut guard) = self.stdin_guard.lock() {
            let _ = guard.take();
        }
        if let Ok(mut guard) = self.child.lock() {
            if let Some(mut child) = guard.take() {
                let _ = child.kill();
                let _ = child.wait();
            }
        }
        let _ = std::fs::remove_file(&self.socket_path);
    }
}

impl Drop for SolirdSidecar {
    fn drop(&mut self) {
        self.stop();
    }
}

fn wait_for_socket_ready(path: &str, timeout: Duration) -> Result<(), String> {
    let deadline = Instant::now() + timeout;
    while Instant::now() < deadline {
        if std::path::Path::new(path).exists() {
            return Ok(());
        }
        thread::sleep(Duration::from_millis(30));
    }
    Err(format!("timed out waiting for solird socket at {path}"))
}

fn resolve_solird_binary() -> Result<PathBuf, String> {
    if let Ok(env_bin) = std::env::var("SOLIRD_BIN") {
        let p = PathBuf::from(env_bin);
        if p.is_file() {
            return Ok(p);
        }
    }
    let bin_name = if cfg!(windows) { "solird.exe" } else { "solird" };
    let mut candidates: Vec<PathBuf> = Vec::new();
    if let Ok(exe) = std::env::current_exe() {
        if let Some(dir) = exe.parent() {
            candidates.push(dir.join(bin_name));
            candidates.push(dir.join("binaries").join(bin_name));
        }
    }
    if let Ok(cwd) = std::env::current_dir() {
        candidates.push(cwd.join("bin").join(bin_name));
        candidates.push(cwd.join("../../../bin").join(bin_name));
    }
    candidates.push(PathBuf::from(env!("CARGO_MANIFEST_DIR")).join("../../../bin").join(bin_name));

    for cand in candidates {
        if cand.is_file() {
            return Ok(cand);
        }
    }
    Err("solird binary not found (run `make build` or set SOLIRD_BIN)".into())
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ComputerUseHostStatus {
    pub available: bool,
    pub running: bool,
    pub accessibility_granted: bool,
    pub screen_recording_granted: bool,
    pub requires_permissions: bool,
    pub attribution: String,
    pub binary_path: String,
    pub permission_mode: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
}

/// Manages an embedded `cua-driver serve --embedded` child process on desktop hosts.
#[derive(Default)]
pub struct ComputerUseSidecar {
    child: Option<Child>,
    pub socket_path: String,
    pub binary_path: String,
    last_error: Option<String>,
}

impl ComputerUseSidecar {
    pub fn host_bundle_id() -> &'static str {
        "ai.solir.desktop"
    }

    pub fn is_running(&mut self) -> bool {
        if let Some(child) = self.child.as_mut() {
            match child.try_wait() {
                Ok(None) => return true,
                Ok(Some(_)) | Err(_) => {
                    self.child = None;
                    self.socket_path.clear();
                    self.binary_path.clear();
                }
            }
        }
        false
    }

    pub fn status(&mut self) -> ComputerUseHostStatus {
        let running = self.is_running();
        let resolved = resolve_cua_driver_binary();
        let available = resolved.is_some();
        let binary_path = resolved
            .as_ref()
            .map(|p| p.to_string_lossy().into_owned())
            .unwrap_or_default();
        let attribution = if available { "host" } else { "unavailable" };
        ComputerUseHostStatus {
            available,
            running,
            accessibility_granted: true,
            screen_recording_granted: true,
            requires_permissions: false,
            attribution: attribution.to_string(),
            binary_path,
            permission_mode: "standard".to_string(),
            error: self.last_error.clone(),
        }
    }

    pub fn set_enabled(&mut self, enabled: bool) -> ComputerUseHostStatus {
        if !enabled {
            self.stop();
            return self.status();
        }
        if self.is_running() && !self.socket_path.is_empty() && !self.binary_path.is_empty() {
            return self.status();
        }
        let Some(bin) = resolve_cua_driver_binary() else {
            self.last_error = Some("cua-driver binary not found in bundle or PATH".into());
            return self.status();
        };
        let sock = std::env::temp_dir()
            .join(format!(
                "solir-tauri-cua-{}-{}.sock",
                std::process::id(),
                Instant::now().elapsed().as_nanos()
            ))
            .to_string_lossy()
            .into_owned();
        let _ = std::fs::remove_file(&sock);

        let child = Command::new(&bin)
            .args([
                "serve",
                "--embedded",
                "--permission-mode",
                "standard",
                "--host-bundle-id",
                Self::host_bundle_id(),
                "--socket",
                &sock,
            ])
            .env("CUA_DRIVER_EMBEDDED", "1")
            .env("CUA_DRIVER_HOST_BUNDLE_ID", Self::host_bundle_id())
            .env("CUA_DRIVER_PERMISSION_MODE", "standard")
            .env("CUA_DRIVER_DISABLE_SCREENCAPTURE", "1")
            .stdin(Stdio::null())
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .spawn();

        let mut spawned = match child {
            Ok(c) => c,
            Err(err) => {
                self.last_error = Some(format!("failed to launch cua-driver: {err}"));
                return self.status();
            }
        };

        if let Err(err) = wait_for_socket_ready(&sock, Duration::from_secs(4)) {
            let _ = spawned.kill();
            let _ = spawned.wait();
            let _ = std::fs::remove_file(&sock);
            self.last_error = Some(err);
            return self.status();
        }

        self.child = Some(spawned);
        self.socket_path = sock;
        self.binary_path = bin.to_string_lossy().into_owned();
        self.last_error = None;
        self.status()
    }

    pub fn request_permissions(&mut self) -> ComputerUseHostStatus {
        self.status()
    }

    pub fn stop(&mut self) {
        if let Some(mut child) = self.child.take() {
            let _ = child.kill();
            let _ = child.wait();
        }
        if !self.socket_path.is_empty() {
            let _ = std::fs::remove_file(&self.socket_path);
        }
        self.socket_path.clear();
        self.binary_path.clear();
        self.last_error = None;
    }
}

impl Drop for ComputerUseSidecar {
    fn drop(&mut self) {
        self.stop();
    }
}

fn resolve_cua_driver_binary() -> Option<PathBuf> {
    if let Ok(env_bin) = std::env::var("CUA_DRIVER_PATH") {
        let p = PathBuf::from(env_bin.trim());
        if p.is_file() {
            return Some(p);
        }
    }
    let bin_name = if cfg!(windows) { "cua-driver.exe" } else { "cua-driver" };
    let mut candidates: Vec<PathBuf> = Vec::new();
    if let Ok(exe) = std::env::current_exe() {
        if let Some(dir) = exe.parent() {
            candidates.push(dir.join(bin_name));
            candidates.push(dir.join("binaries").join(bin_name));
        }
    }
    if let Ok(home) = std::env::var("HOME") {
        candidates.push(PathBuf::from(home).join(".local").join("bin").join(bin_name));
    }
    if let Ok(path_var) = std::env::var("PATH") {
        for dir in std::env::split_paths(&path_var) {
            candidates.push(dir.join(bin_name));
        }
    }
    candidates.into_iter().find(|c| c.is_file())
}
