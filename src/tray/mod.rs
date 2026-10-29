//! Windows 系統匣常駐模式。
//!
//! 對應 openspec change `add-windows-tray-mode`；tray icon／選單／視窗殼
//! 由 Tauri v2 提供（見 `add-tauri-desktop-shell`），tokio runtime 仍搬到
//! 背景 thread 跑，log 寫檔、單一實例、自動啟動、graceful shutdown 與
//! 前景 Ctrl+C 匯流的既有設計不變。

use std::path::{Path, PathBuf};

use tauri::AppHandle;
use tauri::menu::{CheckMenuItem, Menu, MenuId, MenuItem, PredefinedMenuItem};
use tauri::tray::TrayIcon;
use tauri::tray::TrayIconBuilder;
use tauri::tray::{MouseButton, MouseButtonState, TrayIconEvent};
use windows_sys::Win32::Foundation::HWND;
use windows_sys::Win32::System::Console::{FreeConsole, SetConsoleCtrlHandler};
use windows_sys::Win32::UI::WindowsAndMessaging::{
    MB_ICONERROR, MB_ICONINFORMATION, MB_OK, MessageBoxW,
};

mod autostart;
mod mutex;
mod window;

pub use autostart::{is_enabled as autostart_is_enabled, set_enabled as autostart_set_enabled};
pub use mutex::{AlreadyRunning, SingleInstanceGuard, acquire as acquire_single_instance};
pub use window::show_settings_window_or_report;

/// 決定 tray 模式下要開啟的 SQLite 資料庫路徑。
///
/// positional 參數優先；沒有的話用 `%APPDATA%\telebrain\telebrain.db`
/// （`appdata` 由呼叫端傳入，方便測試，不在此處讀環境變數）。
pub fn resolve_db_path(positional: Option<&Path>, appdata: &Path) -> PathBuf {
    match positional {
        Some(path) => path.to_path_buf(),
        None => appdata.join("telebrain").join("telebrain.db"),
    }
}

/// 脫離 console。必須是 tray 模式最早呼叫的動作之一，早於任何 tracing
/// 輸出，否則已經寫出的 stdout 內容會在脫離時遺失、且之後的輸出會消失
/// 得不明不白。
pub fn free_console() {
    // SAFETY：FreeConsole 沒有前置條件，回傳值只用於判斷成功與否；
    // 失敗（例如本來就沒 console）不影響後續流程，故意忽略回傳值。
    unsafe {
        let _ = FreeConsole();
    }
}

/// 清除本 process 的「忽略 Ctrl+C」旗標。以 `CREATE_NEW_PROCESS_GROUP`
/// 建立的父行程（例如 psmux 的 pane）底下的子行程會繼承該旗標，
/// `tokio::signal::ctrl_c` 收不到事件；前景 console 模式啟動時呼叫。
pub fn enable_ctrl_c() {
    // SAFETY：`SetConsoleCtrlHandler(None, 0)` 只改本 process 的旗標，
    // 沒有指標前置條件；失敗時維持原狀，不影響後續流程。
    unsafe {
        let _ = SetConsoleCtrlHandler(None, 0);
    }
}

/// 用 `MessageBoxW` 顯示一個資訊或錯誤對話框（阻塞直到使用者關閉）。可從
/// 任何執行緒呼叫（`MessageBoxW` 本身是執行緒安全的，不需要在主執行緒／
/// Tauri event loop 上執行）。
pub fn show_message_box(title: &str, message: &str, is_error: bool) {
    let title_w = to_wide(title);
    let message_w = to_wide(message);
    let icon = if is_error {
        MB_ICONERROR
    } else {
        MB_ICONINFORMATION
    };
    // SAFETY：hwnd 傳 0（無 owner window）是合法用法；兩個字串都是本函式
    // 持有的、以 NUL 結尾的 `Vec<u16>`，呼叫期間不會被釋放。
    unsafe {
        MessageBoxW(
            0 as HWND,
            message_w.as_ptr(),
            title_w.as_ptr(),
            MB_OK | icon,
        );
    }
}

fn to_wide(s: &str) -> Vec<u16> {
    s.encode_utf16().chain(std::iter::once(0)).collect()
}

/// tray 選單／左鍵點擊後對應的動作；由呼叫端（main）決定實際行為。
pub enum TrayAction {
    OpenSettings,
    OpenBrowser,
    ToggleAutoStart,
    Exit,
}

struct TrayMenuIds {
    open_settings: MenuId,
    open_browser: MenuId,
    auto_start: MenuId,
    exit: MenuId,
}

/// 建立 tray icon 與選單（視窗／瀏覽器／自動啟動勾選／結束）。左鍵點圖示
/// 等同「開啟視窗」；右鍵才出選單。點擊時把事件轉譯成 [`TrayAction`]
/// 交給 `on_action`。
/// `on_action` 在 Tauri 的主執行緒（event loop 執行緒）上被呼叫；`Exit`
/// 分支需要阻塞等既有收工路徑跑完才能保證 process 退出前 brain／
/// backends／MCP server 都已關閉，其餘分支不應長時間阻塞。
///
/// `auto_start_checked` 是啟動當下從 registry 讀回的初始勾選狀態。回傳的
/// `TrayIcon` 必須由呼叫端保留（例如 `app.manage(..)`）——一旦被 drop，
/// tray icon 就會從通知區消失。
pub fn build_tray(
    app: &AppHandle,
    auto_start_checked: bool,
    on_action: impl Fn(&AppHandle, TrayAction) + Send + Sync + 'static,
) -> tauri::Result<TrayIcon> {
    let open_settings = MenuItem::new(app, "開啟視窗", true, None::<&str>)?;
    let open_browser = MenuItem::new(app, "在瀏覽器開啟", true, None::<&str>)?;
    let auto_start = CheckMenuItem::new(
        app,
        "登入時自動啟動",
        true,
        auto_start_checked,
        None::<&str>,
    )?;
    let exit = MenuItem::new(app, "結束", true, None::<&str>)?;

    let menu = Menu::new(app)?;
    menu.append(&open_settings)?;
    menu.append(&open_browser)?;
    menu.append(&PredefinedMenuItem::separator(app)?)?;
    menu.append(&auto_start)?;
    menu.append(&PredefinedMenuItem::separator(app)?)?;
    menu.append(&exit)?;

    let ids = TrayMenuIds {
        open_settings: open_settings.id().clone(),
        open_browser: open_browser.id().clone(),
        auto_start: auto_start.id().clone(),
        exit: exit.id().clone(),
    };

    let on_action = std::sync::Arc::new(on_action);
    let on_menu = on_action.clone();
    let on_click = on_action;

    let icon = app
        .default_window_icon()
        .cloned()
        .ok_or_else(|| tauri::Error::AssetNotFound("default window icon".into()))?;

    TrayIconBuilder::new()
        .icon(icon)
        .tooltip("telebrain")
        .menu(&menu)
        .show_menu_on_left_click(false)
        .on_menu_event(move |app_handle, event| {
            let id = event.id();
            let action = if *id == ids.open_settings {
                Some(TrayAction::OpenSettings)
            } else if *id == ids.open_browser {
                Some(TrayAction::OpenBrowser)
            } else if *id == ids.auto_start {
                Some(TrayAction::ToggleAutoStart)
            } else if *id == ids.exit {
                Some(TrayAction::Exit)
            } else {
                None
            };
            if let Some(action) = action {
                on_menu(app_handle, action);
            }
        })
        .on_tray_icon_event(move |tray, event| {
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = event
            {
                on_click(tray.app_handle(), TrayAction::OpenSettings);
            }
        })
        .build(app)
}

/// 已在執行中的提示對話框文案，Duplicate launch 情境用。
pub const ALREADY_RUNNING_MESSAGE: &str = "telebrain 已在執行中。";

fn open_browser_with(
    url: Option<&str>,
    launch: impl FnOnce(&str) -> Result<(), String>,
) -> Result<(), String> {
    let url = url.ok_or_else(|| "介面尚未就緒，請稍後再試。".to_string())?;
    launch(url).map_err(|error| format!("無法開啟瀏覽器：{error}"))
}

/// 在預設瀏覽器開啟當下服務網址，失敗時顯示訊息。
pub fn open_browser_or_report(url: Option<&str>) {
    if let Err(message) = open_browser_with(url, |url| {
        open::that(url).map_err(|error| error.to_string())
    }) {
        tracing::error!(%message, "開啟瀏覽器失敗");
        show_message_box("telebrain", &message, true);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn browser入口使用目前網址且未就緒時不啟動() {
        let mut opened = String::new();
        open_browser_with(Some("http://127.0.0.1:49152/?view=settings"), |url| {
            opened = url.to_string();
            Ok(())
        })
        .unwrap();
        assert_eq!(opened, "http://127.0.0.1:49152/?view=settings");
        let error = open_browser_with(None, |_| panic!("網址未就緒不可啟動瀏覽器")).unwrap_err();
        assert!(error.contains("尚未就緒"));
    }

    #[test]
    fn browser入口回報啟動失敗() {
        let error = open_browser_with(Some("http://127.0.0.1:8765/?view=status"), |_| {
            Err("找不到瀏覽器".to_string())
        })
        .unwrap_err();
        assert!(error.contains("找不到瀏覽器"));
    }

    #[test]
    fn 有positional路徑時優先採用() {
        let result = resolve_db_path(
            Some(Path::new("my-telebrain.db")),
            Path::new(r"C:\Users\test\AppData\Roaming"),
        );
        assert_eq!(result, PathBuf::from("my-telebrain.db"));
    }

    #[test]
    fn 選單文案為開啟視窗() {
        let src = include_str!("mod.rs");
        assert!(
            src.contains("MenuItem::new(app, \"開啟視窗\""),
            "tray 選單應為「開啟視窗」"
        );
        assert!(
            !src.contains("MenuItem::new(app, \"開啟設定頁\""),
            "不得再用「開啟設定頁」"
        );
    }

    #[test]
    fn 選單不含開檔與開目錄() {
        let src = include_str!("mod.rs");
        assert!(
            src.contains("MenuItem::new(app, \"開啟視窗\""),
            "仍應有「開啟視窗」"
        );
        for label in ["開啟設定檔", "開啟 log 目錄"] {
            let needle = format!("MenuItem::new(app, \"{label}\"");
            assert!(!src.contains(&needle), "不得含選單項 {label}");
        }
        let open_config = format!("{}::{}", "TrayAction", "OpenConfig");
        let open_log_dir = format!("{}::{}", "TrayAction", "OpenLogDir");
        assert!(!src.contains(&open_config), "不得含 {open_config}");
        assert!(!src.contains(&open_log_dir), "不得含 {open_log_dir}");
    }

    #[test]
    fn 左鍵開窗右鍵出選單() {
        let src = include_str!("mod.rs");
        assert!(
            src.contains(&format!("show_menu_on_left_click({})", false)),
            "左鍵不得出選單"
        );
        assert!(
            src.contains(&format!("{}::Left", "MouseButton")),
            "左鍵應開視窗"
        );
    }

    #[test]
    fn 無positional路徑時用appdata預設() {
        let result = resolve_db_path(None, Path::new(r"C:\Users\test\AppData\Roaming"));
        assert_eq!(
            result,
            PathBuf::from(r"C:\Users\test\AppData\Roaming\telebrain\telebrain.db")
        );
    }

    #[test]
    fn tray圖示用應用程式預設而非純色方塊() {
        let src = include_str!("mod.rs");
        assert!(
            src.contains(&format!("{}()", "default_window_icon")),
            "tray 應使用應用程式預設圖示"
        );
        assert!(
            !src.contains(&format!("{}{}", "placeholder", "_icon")),
            "不得再畫 placeholder 方塊"
        );
        let blue = format!("0x2b, 0x6c, 0x{}", "b0");
        assert!(!src.contains(&blue), "不得含純色 {blue}");
    }
}
