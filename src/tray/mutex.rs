//! 單一實例：具名 mutex `Local\telebrain-single-instance`。
//!
//! Process 被強殺時 OS 會回收具名 mutex（lock file 不會），所以不用
//! lock file 判斷「是否已在執行」。

use windows_sys::Win32::Foundation::{ERROR_ALREADY_EXISTS, GetLastError, HANDLE};
use windows_sys::Win32::System::Threading::CreateMutexW;

const MUTEX_NAME: &str = "Local\\telebrain-single-instance";

/// 持有這個 guard 期間 mutex 保持存活；drop 時（process 結束）由 OS 釋放。
pub struct SingleInstanceGuard {
    _handle: HANDLE,
}

/// 已有其他實例持有單一實例 mutex。
#[derive(Debug)]
pub struct AlreadyRunning;

/// 嘗試取得單一實例 mutex。
///
/// 回傳 `Ok(guard)` 表示這是唯一實例；回傳 `Err(AlreadyRunning)` 表示已有其他實例在跑
/// （`ERROR_ALREADY_EXISTS`），呼叫端應顯示提示後結束，不持有這個 handle。
pub fn acquire() -> Result<SingleInstanceGuard, AlreadyRunning> {
    let name = to_wide(MUTEX_NAME);
    // SAFETY：name 是本函式持有的、NUL 結尾的 `Vec<u16>`，呼叫期間存活；
    // 其餘參數（bInitialOwner=0, lpSecurityAttributes=null）為合法用法。
    let handle = unsafe { CreateMutexW(std::ptr::null(), 0, name.as_ptr()) };
    if handle.is_null() {
        // 建立本身失敗（非「已存在」）；當作「無法確認單一實例」，一律
        // 視為已有實例在跑，避免在無法判斷的情況下允許並存兩個 telebrain。
        return Err(AlreadyRunning);
    }
    // SAFETY：GetLastError 緊接在上一個 Win32 呼叫之後呼叫，遵守其
    // 「呼叫後立即查詢」的慣例。
    let already_exists = unsafe { GetLastError() } == ERROR_ALREADY_EXISTS;
    if already_exists {
        return Err(AlreadyRunning);
    }
    Ok(SingleInstanceGuard { _handle: handle })
}

fn to_wide(s: &str) -> Vec<u16> {
    s.encode_utf16().chain(std::iter::once(0)).collect()
}
