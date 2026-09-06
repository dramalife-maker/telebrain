//! Windows：acp_shim 要把包住的子行程 stderr 同時轉發（tee）到自己的 stderr，
//! 並落地一份到 `TELEBRAIN_LOG_DIR` 下的 `acp-stderr.log.YYYY-MM-DD`。

#![cfg(windows)]

use std::fs;
use std::io::Read;
use std::path::PathBuf;
use std::process::{Command, Stdio};

fn shim_exe() -> PathBuf {
    PathBuf::from(env!("CARGO_BIN_EXE_acp_shim"))
}

fn tempfile_dir() -> PathBuf {
    let dir = std::env::temp_dir().join(format!(
        "acp_shim_stderr_log_test_{}_{}",
        std::process::id(),
        std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .unwrap()
            .as_millis()
    ));
    fs::create_dir_all(&dir).unwrap();
    dir
}

#[test]
fn tee轉發到本行程stderr並落地到當日log檔() {
    let work_dir = tempfile_dir();
    let log_dir = work_dir.join("logs");
    let bat = work_dir.join("print_stderr.cmd");
    let marker = "acp-shim-stderr-tee-marker-12345";

    fs::write(&bat, format!("@echo off\r\necho {marker} 1>&2\r\n")).unwrap();

    let mut child = Command::new(shim_exe())
        .arg("cmd.exe")
        .arg("/c")
        .arg(&bat)
        .env("TELEBRAIN_LOG_DIR", &log_dir)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::piped())
        .spawn()
        .expect("spawn acp_shim");

    let mut captured_stderr = String::new();
    child
        .stderr
        .take()
        .expect("stderr piped")
        .read_to_string(&mut captured_stderr)
        .expect("read shim stderr");
    let status = child.wait().expect("wait acp_shim");
    assert!(status.success(), "acp_shim 應正常結束：{status:?}");

    assert!(
        captured_stderr.contains(marker),
        "shim 的 stderr 應仍轉發子行程輸出，實際：{captured_stderr:?}"
    );

    let today = chrono::Local::now().format("%Y-%m-%d");
    let log_file = log_dir.join(format!("acp-stderr.log.{today}"));
    let content = fs::read_to_string(&log_file)
        .unwrap_or_else(|err| panic!("log 檔應存在 {}：{err}", log_file.display()));
    assert!(
        content.contains(marker),
        "log 檔應含子行程 stderr 內容，實際：{content:?}"
    );
    assert!(
        content
            .lines()
            .find(|l| l.contains(marker))
            .is_some_and(|l| l.starts_with(&today.to_string())),
        "每行應以當日時間戳開頭，實際：{content:?}"
    );

    let _ = fs::remove_dir_all(&work_dir);
}
