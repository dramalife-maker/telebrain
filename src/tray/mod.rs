//! Windows 系統匣常駐模式。
//!
//! 對應 openspec change `add-windows-tray-mode`：`--tray` 啟動時脫離
//! console、GUI 訊息迴圈跑主執行緒、tokio runtime 搬到背景 thread、
//! log 寫檔、單一實例、自動啟動、graceful shutdown 與前景 Ctrl+C 匯流。

use std::path::{Path, PathBuf};

use tao::event::Event;
use tao::event_loop::{ControlFlow, EventLoop, EventLoopBuilder, EventLoopProxy};
use tray_icon::TrayIconBuilder;
use tray_icon::menu::{CheckMenuItem, Menu, MenuEvent, MenuItem, PredefinedMenuItem};
use windows_sys::Win32::Foundation::HWND;
use windows_sys::Win32::System::Console::FreeConsole;
use windows_sys::Win32::UI::WindowsAndMessaging::{
    MB_ICONERROR, MB_ICONINFORMATION, MB_OK, MessageBoxW,
};

mod autostart;
mod mutex;

pub use autostart::{is_enabled as autostart_is_enabled, set_enabled as autostart_set_enabled};
pub use mutex::{SingleInstanceGuard, acquire as acquire_single_instance};

/// 決定 tray 模式下要載入的設定檔路徑。
///
/// positional 參數優先；沒有的話用 `%APPDATA%\telebrain\config.yaml`
/// （`appdata` 由呼叫端傳入，方便測試，不在此處讀環境變數）。
pub fn resolve_config_path(positional: Option<&Path>, appdata: &Path) -> PathBuf {
    match positional {
        Some(path) => path.to_path_buf(),
        None => appdata.join("telebrain").join("config.yaml"),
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

/// 用 `MessageBoxW` 顯示一個資訊或錯誤對話框（阻塞直到使用者關閉）。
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

/// tray 選單四個項目點擊後對應的動作；由呼叫端（main）決定實際行為。
pub enum TrayAction {
    OpenConfig,
    OpenLogDir,
    ToggleAutoStart,
    Exit,
}

struct TrayMenuIds {
    open_config: muda::MenuId,
    open_log_dir: muda::MenuId,
    auto_start: muda::MenuId,
    exit: muda::MenuId,
}

use tray_icon::menu as muda;

/// 建立 4 選項的 tray 選單：開啟設定檔／開啟 log 目錄／自動啟動勾選／結束。
/// `auto_start_checked` 是啟動當下從 registry 讀回的初始勾選狀態。
fn build_menu(auto_start_checked: bool) -> (Menu, TrayMenuIds, CheckMenuItem) {
    let menu = Menu::new();
    let open_config = MenuItem::new("開啟設定檔", true, None);
    let open_log_dir = MenuItem::new("開啟 log 目錄", true, None);
    let auto_start = CheckMenuItem::new("登入時自動啟動", true, auto_start_checked, None);
    let exit = MenuItem::new("結束", true, None);

    menu.append(&open_config).expect("插入選單項目不應失敗");
    menu.append(&open_log_dir).expect("插入選單項目不應失敗");
    menu.append(&PredefinedMenuItem::separator())
        .expect("插入選單項目不應失敗");
    menu.append(&auto_start).expect("插入選單項目不應失敗");
    menu.append(&PredefinedMenuItem::separator())
        .expect("插入選單項目不應失敗");
    menu.append(&exit).expect("插入選單項目不應失敗");

    let ids = TrayMenuIds {
        open_config: open_config.id().clone(),
        open_log_dir: open_log_dir.id().clone(),
        auto_start: auto_start.id().clone(),
        exit: exit.id().clone(),
    };
    (menu, ids, auto_start)
}

/// 最簡單的單色方塊圖示——首期不附美術資源，之後要換真圖示只需替換
/// 這個函式。
fn placeholder_icon() -> tray_icon::Icon {
    const SIZE: u32 = 32;
    let mut rgba = Vec::with_capacity((SIZE * SIZE * 4) as usize);
    for _ in 0..(SIZE * SIZE) {
        rgba.extend_from_slice(&[0x2b, 0x6c, 0xb0, 0xff]);
    }
    tray_icon::Icon::from_rgba(rgba, SIZE, SIZE).expect("固定尺寸的純色圖示不應建立失敗")
}

enum UserEvent {
    Menu(MenuEvent),
    /// 背景 thread（tokio runtime）啟動或收工期間失敗，附錯誤摘要文字；
    /// 用來讓主執行緒的事件迴圈跳對話框並結束，不必等使用者手動點「結束」。
    WorkerFailed(String),
    /// 進入設定模式，附設定頁 URL 與原因；跳對話框但程式繼續跑。
    SetupMode(String),
}

/// 送到事件迴圈的自訂事件代理；`run_event_loop` 建立好 `EventLoop` 後
/// 透過 `on_created` 回呼把它交給呼叫端，讓背景 thread 能推送
/// `WorkerFailed` 事件。
pub struct TrayEventProxy(EventLoopProxy<UserEvent>);

impl TrayEventProxy {
    /// 通知事件迴圈：背景 thread 失敗，應顯示錯誤對話框並結束程式。
    pub fn notify_worker_failed(&self, message: String) {
        let _ = self.0.send_event(UserEvent::WorkerFailed(message));
    }

    /// 通知事件迴圈：已進入設定模式，應顯示含設定頁 URL 的對話框（不結束程式）。
    pub fn notify_setup_mode(&self, message: String) {
        let _ = self.0.send_event(UserEvent::SetupMode(message));
    }
}

// SAFETY 說明：`EventLoopProxy` 本身即設計為可跨執行緒使用（其存在目的
// 就是讓非事件迴圈執行緒喚醒事件迴圈），這裡包一層只是縮小對外曝露的介面。
unsafe impl Send for TrayEventProxy {}

/// 執行 tray 事件迴圈（**必須在主執行緒呼叫**，且會一直跑到使用者選「結束」
/// 或背景 thread 回報失敗為止；此函式不返回，`!`）。
///
/// `on_ready`：事件迴圈建立完成、尚未開始跑之前呼叫一次，把 `TrayEventProxy`
/// 交給呼叫端，讓背景 thread 能在啟動失敗時推送事件過來。
///
/// `on_action`：選單事件轉譯後的回呼，呼叫在事件迴圈執行緒（主執行緒）上；
/// 需要碰 tokio 資源時請自行派工，不要在這裡長時間阻塞（`Exit` 分支例外：
/// 它必須阻塞等既有收工路徑跑完，才能保證 process 退出前 brain／backends／
/// MCP server 都已關閉）。回呼回傳 `true` 表示應該結束事件迴圈。
pub fn run_event_loop(
    initial_auto_start: bool,
    on_ready: impl FnOnce(TrayEventProxy),
    mut on_action: impl FnMut(TrayAction) -> bool + 'static,
) -> ! {
    let event_loop: EventLoop<UserEvent> = EventLoopBuilder::with_user_event().build();
    let proxy: EventLoopProxy<UserEvent> = event_loop.create_proxy();

    let menu_proxy = proxy.clone();
    MenuEvent::set_event_handler(Some(move |event| {
        let _ = menu_proxy.send_event(UserEvent::Menu(event));
    }));

    on_ready(TrayEventProxy(proxy));

    let (menu, ids, _auto_start_item) = build_menu(initial_auto_start);
    let _tray = TrayIconBuilder::new()
        .with_menu(Box::new(menu))
        .with_tooltip("telebrain")
        .with_icon(placeholder_icon())
        .build()
        .expect("建立 tray icon 失敗");

    event_loop.run(move |event, _target, control_flow| {
        *control_flow = ControlFlow::Wait;

        match event {
            Event::UserEvent(UserEvent::Menu(event)) => {
                let action = if event.id == ids.open_config {
                    Some(TrayAction::OpenConfig)
                } else if event.id == ids.open_log_dir {
                    Some(TrayAction::OpenLogDir)
                } else if event.id == ids.auto_start {
                    Some(TrayAction::ToggleAutoStart)
                } else if event.id == ids.exit {
                    Some(TrayAction::Exit)
                } else {
                    None
                };
                if let Some(action) = action {
                    if on_action(action) {
                        *control_flow = ControlFlow::ExitWithCode(0);
                    }
                }
            }
            Event::UserEvent(UserEvent::WorkerFailed(message)) => {
                show_message_box("telebrain", &message, true);
                *control_flow = ControlFlow::ExitWithCode(1);
            }
            Event::UserEvent(UserEvent::SetupMode(message)) => {
                show_message_box("telebrain", &message, false);
            }
            _ => {}
        }
    })
}

/// 已在執行中的提示對話框文案，Duplicate launch 情境用。
pub const ALREADY_RUNNING_MESSAGE: &str = "telebrain 已在執行中。";

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn 有positional路徑時優先採用() {
        let result = resolve_config_path(
            Some(Path::new("my-config.yaml")),
            Path::new(r"C:\Users\test\AppData\Roaming"),
        );
        assert_eq!(result, PathBuf::from("my-config.yaml"));
    }

    #[test]
    fn 無positional路徑時用appdata預設() {
        let result = resolve_config_path(None, Path::new(r"C:\Users\test\AppData\Roaming"));
        assert_eq!(
            result,
            PathBuf::from(r"C:\Users\test\AppData\Roaming\telebrain\config.yaml")
        );
    }
}
