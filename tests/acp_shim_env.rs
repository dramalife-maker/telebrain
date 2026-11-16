//! Windows：acp_shim 啟動子行程前必須移除 Git Bash 遺留的環境變數。

#![cfg(windows)]

use std::path::PathBuf;
use std::process::Command;

fn shim_exe() -> PathBuf {
    PathBuf::from(env!("CARGO_BIN_EXE_acp_shim"))
}

#[test]
fn acp_shim_removes_git_bash_shell_env_and_preserves_other_vars() {
    let output = Command::new(shim_exe())
        .arg("cmd.exe")
        .arg("/c")
        .arg("set")
        .env("MSYSTEM", "MINGW64")
        .env("EXEPATH", r"C:\Program Files\Git\bin")
        .env("SHELL", r"C:\Program Files\Git\bin\bash.exe")
        .env("TELEBRAIN_SHIM_PROBE", "probe_val_12345")
        .output()
        .expect("spawn acp_shim cmd /c set");

    assert!(
        output.status.success(),
        "acp_shim 應正常結束：{:?}",
        output.status
    );

    let stdout = String::from_utf8_lossy(&output.stdout);

    assert!(
        stdout.contains("TELEBRAIN_SHIM_PROBE=probe_val_12345"),
        "其他環境變數必須保留，實際：{stdout}"
    );

    let has_msystem = stdout
        .lines()
        .any(|l| l.to_ascii_uppercase().starts_with("MSYSTEM="));
    let has_exepath = stdout
        .lines()
        .any(|l| l.to_ascii_uppercase().starts_with("EXEPATH="));
    let has_shell = stdout
        .lines()
        .any(|l| l.to_ascii_uppercase().starts_with("SHELL="));

    assert!(!has_msystem, "MSYSTEM 必須被移除，實際輸出含：{stdout}");
    assert!(!has_exepath, "EXEPATH 必須被移除，實際輸出含：{stdout}");
    assert!(!has_shell, "SHELL 必須被移除，實際輸出含：{stdout}");
}
