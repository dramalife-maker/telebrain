//! Windows Job Object wrapper：把本行程與後續子孫納入 kill-on-job-close Job，
//! 並以 inherit stdio 轉發目標指令。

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

    let status = match Command::new(&program)
        .args(&rest)
        .stdin(Stdio::inherit())
        .stdout(Stdio::inherit())
        .stderr(Stdio::inherit())
        .status()
    {
        Ok(status) => status,
        Err(err) => {
            eprintln!("acp_shim: failed to spawn {program:?}: {err}");
            std::process::exit(1);
        }
    };

    std::process::exit(status.code().unwrap_or(1));
}

#[cfg(windows)]
fn enter_kill_on_close_job() -> Result<(), String> {
    use std::mem::{size_of, zeroed};
    use windows_sys::Win32::Foundation::{CloseHandle, HANDLE};
    use windows_sys::Win32::System::JobObjects::{
        AssignProcessToJobObject, CreateJobObjectW, JobObjectExtendedLimitInformation,
        SetInformationJobObject, JOBOBJECT_EXTENDED_LIMIT_INFORMATION,
        JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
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
