//! Zero-TCC Pure Path-String FS Watcher Filter, Live Notify Watcher & Canary Health Probe
//! (Research Blueprint §1.2 & §8)
//! Never calls `stat()`/`read_dir()` on ignored directories like node_modules or protected OS folders.

use std::path::{Path, PathBuf};
use std::sync::mpsc::{self, Receiver};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use notify::{Event, RecommendedWatcher, RecursiveMode, Watcher};

const IGNORED_SEGMENTS: [&str; 6] = [
    "node_modules",
    "target",
    ".build",
    "dist",
    ".next",
    "__pycache__",
];

const GIT_ALLOWED_PREFIXES: [&str; 3] = [".git/HEAD", ".git/index", ".git/refs/"];

/// Validated, forward-slash-normalized relative path admitted at the L0 watcher boundary.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct WatchedRelativePath(String);

impl WatchedRelativePath {
    /// Parses and normalizes a raw OS-relative path once at the L0 boundary.
    /// Avoids triggering macOS TCC permission prompts by filtering purely on path strings.
    pub fn parse(rel_path: &str) -> Option<Self> {
        let normalized = rel_path.replace('\\', "/");
        if normalized.is_empty() || normalized.starts_with("../") {
            return None;
        }
        if normalized == ".git" || normalized.starts_with(".git/") {
            return GIT_ALLOWED_PREFIXES
                .iter()
                .any(|p| normalized.starts_with(p))
                .then_some(Self(normalized));
        }
        if normalized
            .split('/')
            .any(|seg| IGNORED_SEGMENTS.contains(&seg))
        {
            return None;
        }
        Some(Self(normalized))
    }

    pub fn as_str(&self) -> &str {
        &self.0
    }

    pub fn into_string(self) -> String {
        self.0
    }
}

/// Pure string-level path filter that avoids triggering macOS TCC permission prompts.
pub fn should_watch_relative_path(rel_path: &str) -> bool {
    WatchedRelativePath::parse(rel_path).is_some()
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct FilteredFsEvent {
    pub relative_path: String,
    pub kind: String,
}

/// Live zero-TCC workspace watcher wrapping `notify::RecommendedWatcher` with pure-string filtering.
pub struct ZeroTccWatcher {
    root: PathBuf,
    _watcher: RecommendedWatcher,
    rx: Receiver<FilteredFsEvent>,
}

impl ZeroTccWatcher {
    pub fn start(root: impl AsRef<Path>) -> Result<Self, notify::Error> {
        let root_path = root.as_ref().to_path_buf();
        let canonical_root = std::fs::canonicalize(&root_path).unwrap_or_else(|_| root_path.clone());
        let filter_root = canonical_root.clone();
        let (tx, rx) = mpsc::channel();

        let mut watcher = notify::recommended_watcher(move |res: Result<Event, notify::Error>| {
            let Ok(event) = res else { return };
            let kind = format!("{:?}", event.kind);
            for path in event.paths {
                let Some(rel) = path
                    .strip_prefix(&filter_root)
                    .or_else(|_| path.strip_prefix(&root_path))
                    .ok()
                    .and_then(|p| p.to_str())
                else {
                    continue;
                };
                if let Some(watched) = WatchedRelativePath::parse(rel) {
                    let _ = tx.send(FilteredFsEvent {
                        relative_path: watched.into_string(),
                        kind: kind.clone(),
                    });
                }
            }
        })?;

        watcher.watch(&canonical_root, RecursiveMode::Recursive)?;
        Ok(Self {
            root: canonical_root,
            _watcher: watcher,
            rx,
        })
    }

    pub fn recv_timeout(&self, timeout: Duration) -> Option<FilteredFsEvent> {
        self.rx.recv_timeout(timeout).ok()
    }

    /// Delivery canary health probe (inspired by Orca's `canary.rs`): writes and removes a
    /// hidden temporary probe file and verifies the OS watcher delivers the event within `timeout`.
    pub fn run_canary_probe(&self, timeout: Duration) -> bool {
        let nonce = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .map(|d| d.as_nanos())
            .unwrap_or(0);
        let probe_name = format!(".solir-watcher-canary-{nonce}");
        let probe_path = self.root.join(&probe_name);
        if std::fs::write(&probe_path, b"canary").is_err() {
            return false;
        }
        let deadline = std::time::Instant::now() + timeout;
        let mut saw_probe = false;
        while std::time::Instant::now() < deadline {
            let remaining = deadline.saturating_duration_since(std::time::Instant::now());
            match self.rx.recv_timeout(remaining) {
                Ok(ev) if ev.relative_path.ends_with(&probe_name) => {
                    saw_probe = true;
                    break;
                }
                Ok(_) => continue,
                Err(_) => break,
            }
        }
        let _ = std::fs::remove_file(&probe_path);
        saw_probe
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn filters_heavy_dirs_and_only_allows_shallow_git_refs() {
        assert!(should_watch_relative_path("src/main.rs"));
        assert!(should_watch_relative_path(".git/HEAD"));
        assert!(should_watch_relative_path(".git/refs/heads/main"));
        assert!(!should_watch_relative_path(".git/objects/ab/123456"));
        assert!(!should_watch_relative_path(
            "packages/ui/node_modules/react/index.js"
        ));
        assert!(!should_watch_relative_path("target/debug/solir"));
    }

    #[test]
    fn watched_relative_path_normalizes_and_rejects_invalid_at_l0() {
        assert_eq!(
            WatchedRelativePath::parse(r"src\nested\main.rs").map(WatchedRelativePath::into_string),
            Some("src/nested/main.rs".to_string())
        );
        assert_eq!(WatchedRelativePath::parse(""), None);
        assert_eq!(WatchedRelativePath::parse("../outside.rs"), None);
        assert_eq!(WatchedRelativePath::parse(".git"), None);
        assert_eq!(WatchedRelativePath::parse(r"a\node_modules\b.js"), None);
    }

    #[test]
    fn live_watcher_delivers_canary_probe() {
        let dir = std::env::temp_dir().join(format!("solir-fswatch-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&dir);
        std::fs::create_dir_all(&dir).unwrap();

        let watcher = ZeroTccWatcher::start(&dir).expect("start watcher");
        assert!(watcher.run_canary_probe(Duration::from_secs(3)));

        let _ = std::fs::remove_dir_all(&dir);
    }
}
