//! 登入時自動啟動：讀寫 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
//! 底下名為 `telebrain` 的值。per-user，不需 admin 權限。

use windows_sys::Win32::System::Registry::{
    HKEY, HKEY_CURRENT_USER, KEY_QUERY_VALUE, KEY_SET_VALUE, REG_SZ, RegCloseKey, RegDeleteValueW,
    RegOpenKeyExW, RegQueryValueExW, RegSetValueExW,
};

const RUN_KEY_PATH: &str = "Software\\Microsoft\\Windows\\CurrentVersion\\Run";
const VALUE_NAME: &str = "telebrain";

fn to_wide(s: &str) -> Vec<u16> {
    s.encode_utf16().chain(std::iter::once(0)).collect()
}

/// 打開 Run key；`access` 是 `KEY_QUERY_VALUE`／`KEY_SET_VALUE` 之類的旗標。
fn open_run_key(access: u32) -> Option<HKEY> {
    let path = to_wide(RUN_KEY_PATH);
    let mut hkey: HKEY = std::ptr::null_mut();
    // SAFETY：path 是本函式持有的、NUL 結尾寬字串；hkey 是本函式擁有的
    // 輸出位置；HKEY_CURRENT_USER 是固定的 predefined handle，不需要關閉。
    let status = unsafe { RegOpenKeyExW(HKEY_CURRENT_USER, path.as_ptr(), 0, access, &mut hkey) };
    if status == 0 { Some(hkey) } else { None }
}

/// 目前是否已註冊自動啟動（`telebrain` 值存在於 Run key 下）。
pub fn is_enabled() -> bool {
    let Some(hkey) = open_run_key(KEY_QUERY_VALUE) else {
        return false;
    };
    let name = to_wide(VALUE_NAME);
    let mut buf_len: u32 = 0;
    // SAFETY：hkey 剛由 open_run_key 開啟且尚未關閉；name 是本函式持有的
    // NUL 結尾寬字串；傳 null 資料指標只查長度是合法用法。
    let status = unsafe {
        RegQueryValueExW(
            hkey,
            name.as_ptr(),
            std::ptr::null_mut(),
            std::ptr::null_mut(),
            std::ptr::null_mut(),
            &mut buf_len,
        )
    };
    // SAFETY：hkey 是本函式開啟、尚未使用過的有效 handle，用完即關閉。
    unsafe {
        RegCloseKey(hkey);
    }
    status == 0
}

/// 設定或移除自動啟動；`exe_path` 應為目前執行檔的完整路徑（呼叫端負責
/// 附加 `--tray`）。`enabled=false` 時刪除該值（不存在也視為成功）。
pub fn set_enabled(enabled: bool, exe_command: &str) -> Result<(), String> {
    let Some(hkey) = open_run_key(KEY_SET_VALUE) else {
        return Err("無法開啟登入自動啟動的 registry key".to_string());
    };
    let name = to_wide(VALUE_NAME);
    let status = if enabled {
        let value = to_wide(exe_command);
        let bytes: &[u8] =
            unsafe { std::slice::from_raw_parts(value.as_ptr() as *const u8, value.len() * 2) };
        // SAFETY：hkey 有效；name／bytes 皆為本函式持有的緩衝區，呼叫期間
        // 不會被釋放；REG_SZ 搭配 UTF-16LE bytes 是合法用法。
        unsafe {
            RegSetValueExW(
                hkey,
                name.as_ptr(),
                0,
                REG_SZ,
                bytes.as_ptr(),
                bytes.len() as u32,
            )
        }
    } else {
        // SAFETY：hkey 有效，name 是本函式持有的 NUL 結尾寬字串。
        unsafe { RegDeleteValueW(hkey, name.as_ptr()) }
    };
    // SAFETY：hkey 是本函式開啟、尚未使用過的有效 handle，用完即關閉。
    unsafe {
        RegCloseKey(hkey);
    }
    // 刪除一個本來就不存在的值，Windows 回 ERROR_FILE_NOT_FOUND（2）；
    // 對「關閉自動啟動」這個操作而言等同已達成目的，不是錯誤。
    if status == 0 || (!enabled && status == 2) {
        Ok(())
    } else {
        Err(format!("registry 操作失敗（狀態碼 {status}）"))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    /// 動到真實 HKCU registry，不進常規 `cargo test`；手動冒烟驗證用：
    /// `cargo test --lib tray::autostart::tests -- --ignored`
    #[test]
    #[ignore]
    fn set_enabled_與_is_enabled_雙向同步() {
        // 確保測試開始前是乾淨狀態，不受前次失敗測試殘留影響。
        let _ = set_enabled(false, "");
        assert!(!is_enabled());

        set_enabled(true, r"C:\fake\telebrain.exe --tray").expect("寫入應成功");
        assert!(is_enabled());

        set_enabled(false, "").expect("刪除應成功");
        assert!(!is_enabled());

        // 刪除已不存在的值視為成功，不是錯誤。
        set_enabled(false, "").expect("刪除不存在的值仍應視為成功");
    }
}
