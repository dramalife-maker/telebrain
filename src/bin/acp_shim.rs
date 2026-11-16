//! Windows Job Object wrapper：把本行程與後續子孫納入 kill-on-job-close Job，
//! 並以 inherit stdio 轉發目標指令；stderr 額外 tee 一份到每日輪替 log 檔
//! （`acp-stderr.log.YYYY-MM-DD`），因為 stdout/stdin 走 ACP JSON-RPC 協定不能碰，
//! 只有 stderr 落地才能保留 agent CLI 印在畫面上、稍縱即逝的原始錯誤（例如登入過期）。

#[cfg(windows)]
fn main() {
    use std::ffi::OsString;
    use std::process::{Command, Stdio};

    let mut args = std::env::args_os();
    let _shim = args.next();
    let program = match args.next() {
        Some(p) => p,
        None => {
            eprintln!("usage: acp_shim <command> [args...]");
            std::process::exit(2);
        }
    };
    let rest: Vec<OsString> = args.collect();

    if let Err(err) = enter_kill_on_close_job() {
        eprintln!("acp_shim: failed to enter job object: {err}");
        std::process::exit(1);
    }

    let mut child = match Command::new(&program)
        .args(&rest)
        .env_remove("MSYSTEM")
        .env_remove("EXEPATH")
        .env_remove("SHELL")
        .stdin(Stdio::inherit())
        .stdout(Stdio::inherit())
        .stderr(Stdio::piped())
        .spawn()
    {
        Ok(child) => child,
        Err(err) => {
            eprintln!("acp_shim: failed to spawn {program:?}: {err}");
            std::process::exit(1);
        }
    };

    let stderr = child.stderr.take().expect("stderr 已設為 piped");
    let tee = std::thread::spawn(move || tee_stderr(stderr));

    let status = match child.wait() {
        Ok(status) => status,
        Err(err) => {
            eprintln!("acp_shim: failed to wait for {program:?}: {err}");
            std::process::exit(1);
        }
    };
    let _ = tee.join();

    std::process::exit(status.code().unwrap_or(1));
}

/// `TELEBRAIN_LOG_DIR` 若已設定就沿用（跟主行程 tracing 同一個目錄），
/// 否則退回相對於目前工作目錄的 `logs`。
#[cfg(windows)]
fn log_dir() -> std::path::PathBuf {
    std::env::var_os("TELEBRAIN_LOG_DIR")
        .map(std::path::PathBuf::from)
        .unwrap_or_else(|| std::path::PathBuf::from("logs"))
}

#[cfg(windows)]
fn stderr_log_path() -> std::path::PathBuf {
    let dir = log_dir();
    let _ = std::fs::create_dir_all(&dir);
    let today = chrono::Local::now().format("%Y-%m-%d");
    dir.join(format!("acp-stderr.log.{today}"))
}

/// 逐行把子行程 stderr 轉發到本行程 stderr（維持原本可見度），
/// 同時 append 帶時間戳的一份到 `stderr_log_path()`。非 UTF-8 位元組用
/// lossy 轉換處理，不因為單行壞掉就整條 tee 斷掉。
#[cfg(windows)]
fn tee_stderr(reader: impl std::io::Read) {
    use std::io::{BufRead, Write};

    let mut log_file = std::fs::OpenOptions::new()
        .create(true)
        .append(true)
        .open(stderr_log_path())
        .ok();

    let mut reader = std::io::BufReader::new(reader);
    let mut buf = Vec::new();
    loop {
        buf.clear();
        match reader.read_until(b'\n', &mut buf) {
            Ok(0) | Err(_) => break,
            Ok(_) => {}
        }
        let line = String::from_utf8_lossy(&buf);
        let line = line.trim_end_matches(['\r', '\n']);
        eprintln!("{line}");
        if let Some(file) = log_file.as_mut() {
            let ts = chrono::Local::now().format("%Y-%m-%dT%H:%M:%S%.3f");
            let _ = writeln!(file, "{ts} {line}");
        }
    }
}

#[cfg(windows)]
fn enter_kill_on_close_job() -> Result<(), String> {
    use std::mem::{size_of, zeroed};
    use windows_sys::Win32::Foundation::{CloseHandle, HANDLE};
    use windows_sys::Win32::System::JobObjects::{
        AssignProcessToJobObject, CreateJobObjectW, JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
        JOBOBJECT_EXTENDED_LIMIT_INFORMATION, JobObjectExtendedLimitInformation,
        SetInformationJobObject,
    };
    use windows_sys::Win32::System::Threading::GetCurrentProcess;

    let name = format!("Local\\telebrain-acp-shim-{}\0", std::process::id());
    let name_wide: Vec<u16> = name.encode_utf16().collect();

    // SAFETY: name_wide is null-terminated; NULL security attributes is valid.
    let job: HANDLE = unsafe { CreateJobObjectW(std::ptr::null(), name_wide.as_ptr()) };
    if job.is_null() {
        return Err(format!(
            "CreateJobObjectW failed ({})",
            std::io::Error::last_os_error()
        ));
    }

    // SAFETY: freshly zeroed EXTENDED_LIMIT_INFORMATION; only LimitFlags is set.
    let mut info: JOBOBJECT_EXTENDED_LIMIT_INFORMATION = unsafe { zeroed() };
    info.BasicLimitInformation.LimitFlags = JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE;

    // SAFETY: job is a valid Job handle; info size matches the class.
    let ok = unsafe {
        SetInformationJobObject(
            job,
            JobObjectExtendedLimitInformation,
            &raw const info as *const _ as *const _,
            size_of::<JOBOBJECT_EXTENDED_LIMIT_INFORMATION>() as u32,
        )
    };
    if ok == 0 {
        let err = std::io::Error::last_os_error();
        unsafe { CloseHandle(job) };
        return Err(format!("SetInformationJobObject failed ({err})"));
    }

    // SAFETY: GetCurrentProcess pseudo-handle; job is valid and configured.
    let ok = unsafe { AssignProcessToJobObject(job, GetCurrentProcess()) };
    if ok == 0 {
        let err = std::io::Error::last_os_error();
        unsafe { CloseHandle(job) };
        return Err(format!("AssignProcessToJobObject failed ({err})"));
    }

    // Keep the Job handle open for the process lifetime. Closing it would
    // trigger KILL_ON_JOB_CLOSE against this process and its descendants.
    // Process exit closes the handle and kills any remaining job members.
    std::mem::forget(JobHandle(job));
    Ok(())
}

#[cfg(windows)]
struct JobHandle(windows_sys::Win32::Foundation::HANDLE);

#[cfg(windows)]
impl Drop for JobHandle {
    fn drop(&mut self) {
        // SAFETY: handle was created by CreateJobObjectW and not yet closed.
        unsafe {
            windows_sys::Win32::Foundation::CloseHandle(self.0);
        }
    }
}

#[cfg(not(windows))]
fn main() {
    eprintln!("acp_shim is Windows-only");
    std::process::exit(1);
}
