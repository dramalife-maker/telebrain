//! Windows：殺掉 acp_shim 會連坐清掉整棵 process tree（含 `.cmd` 中介層與子孫）。

#![cfg(windows)]

use std::fs;
use std::path::PathBuf;
use std::process::{Command, Stdio};
use std::thread;
use std::time::{Duration, Instant};

fn shim_exe() -> PathBuf {
    PathBuf::from(env!("CARGO_BIN_EXE_acp_shim"))
}

fn process_alive(pid: u32) -> bool {
    let output = Command::new("tasklist")
        .args(["/FI", &format!("PID eq {pid}"), "/NH", "/FO", "CSV"])
        .output()
        .expect("tasklist");
    let stdout = String::from_utf8_lossy(&output.stdout);
    stdout.contains(&format!("\"{pid}\""))
}

fn wait_until_dead(pids: &[u32], timeout: Duration) {
    let deadline = Instant::now() + timeout;
    loop {
        let alive: Vec<u32> = pids.iter().copied().filter(|p| process_alive(*p)).collect();
        if alive.is_empty() {
            return;
        }
        if Instant::now() >= deadline {
            panic!("processes still alive after {timeout:?}: {alive:?}");
        }
        thread::sleep(Duration::from_millis(100));
    }
}

fn read_pids(marker: &PathBuf) -> Vec<u32> {
    fs::read_to_string(marker)
        .unwrap_or_default()
        .lines()
        .filter_map(|l| l.trim().parse().ok())
        .collect()
}

fn tempfile_dir() -> PathBuf {
    let dir = std::env::temp_dir().join(format!(
        "acp_shim_job_test_{}_{}",
        std::process::id(),
        std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .unwrap()
            .as_millis()
    ));
    fs::create_dir_all(&dir).unwrap();
    dir
}

/// 情境：`.cmd` → cmd.exe 中介層 → 再衍生長跑子行程（ping）。
#[test]
fn killing_shim_kills_cmd_wrapper_and_child() {
    let dir = tempfile_dir();
    let marker = dir.join("pids.txt");
    let marker_str = marker.to_string_lossy().replace('\'', "''");
    let bat = dir.join("spawn_child.cmd");

    // cmd.exe 解讀本 bat；bat 內再 Start-Process 一個 ping 子孫，並把 PID 寫入 marker。
    fs::write(
        &bat,
        format!(
            "@echo off\r\n\
             powershell -NoProfile -Command \"$c = Start-Process -FilePath ping -ArgumentList '-n','120','127.0.0.1' -PassThru -WindowStyle Hidden; @($PID, $c.Id) -join \\\"`n\\\" | Set-Content -Path '{marker_str}' -Encoding ascii; Start-Sleep -Seconds 120\"\r\n"
        ),
    )
    .unwrap();

    let mut child = Command::new(shim_exe())
        .arg(&bat)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
        .expect("spawn acp_shim");

    let shim_pid = child.id();

    let deadline = Instant::now() + Duration::from_secs(20);
    let descendant_pids = loop {
        let pids = read_pids(&marker);
        if pids.len() >= 2 && pids.iter().all(|p| process_alive(*p)) {
            break pids;
        }
        if Instant::now() >= deadline {
            let _ = child.kill();
            panic!(
                "marker pids not ready; marker={} content={:?}",
                marker.display(),
                fs::read_to_string(&marker).ok()
            );
        }
        thread::sleep(Duration::from_millis(100));
    };

    assert!(process_alive(shim_pid), "shim should be alive before kill");

    child.kill().expect("kill shim");
    let _ = child.wait();

    let mut all = vec![shim_pid];
    all.extend(descendant_pids);
    wait_until_dead(&all, Duration::from_secs(5));
}

/// 情境：shim 直接包一層會再 spawn 子行程的可執行檔（powershell），不經 `.cmd`。
#[test]
fn killing_shim_kills_cli_spawned_children() {
    let dir = tempfile_dir();
    let marker = dir.join("pids.txt");
    let marker_str = marker.to_string_lossy().replace('\'', "''");
    let ps1 = dir.join("spawn_child.ps1");

    fs::write(
        &ps1,
        format!(
            "$c = Start-Process -FilePath ping -ArgumentList '-n','120','127.0.0.1' -PassThru -WindowStyle Hidden\n\
             @($PID, $c.Id) -join \"`n\" | Set-Content -Path '{marker_str}' -Encoding ascii\n\
             Start-Sleep -Seconds 120\n"
        ),
    )
    .unwrap();

    let mut child = Command::new(shim_exe())
        .arg("powershell")
        .arg("-NoProfile")
        .arg("-ExecutionPolicy")
        .arg("Bypass")
        .arg("-File")
        .arg(&ps1)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
        .expect("spawn acp_shim");

    let shim_pid = child.id();

    let deadline = Instant::now() + Duration::from_secs(20);
    let descendant_pids = loop {
        let pids = read_pids(&marker);
        if pids.len() >= 2 && pids.iter().all(|p| process_alive(*p)) {
            break pids;
        }
        if Instant::now() >= deadline {
            let _ = child.kill();
            panic!(
                "marker pids not ready; marker={} content={:?}",
                marker.display(),
                fs::read_to_string(&marker).ok()
            );
        }
        thread::sleep(Duration::from_millis(100));
    };

    child.kill().expect("kill shim");
    let _ = child.wait();

    let mut all = vec![shim_pid];
    all.extend(descendant_pids);
    wait_until_dead(&all, Duration::from_secs(5));
}
