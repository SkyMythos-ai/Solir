#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

fn main() {
    solir_desktop_shell::run_tauri_app();
}
