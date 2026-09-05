//! Telegram user-client 登入狀態機（可 mock；正式後端為 grammers）。

use std::path::{Path, PathBuf};

use async_trait::async_trait;
use thiserror::Error;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum LoginStep {
    NeedCode,
    NeedPassword,
    Authorized,
}

#[derive(Debug, Error)]
pub enum LoginError {
    #[error("{0}")]
    Message(String),
    #[error("io: {0}")]
    Io(#[from] std::io::Error),
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SignInOutcome {
    Authorized,
    PasswordRequired,
}

/// 登入後端種類（工廠／測試辨識用）。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum LoginBackendKind {
    Grammers,
    Mock,
    Unimplemented,
}

/// 登入後端：測試用 mock，或正式 grammers。
#[async_trait]
pub trait LoginBackend: Send + Sync {
    /// 設定本輪登入要寫入的 session 路徑。
    fn prepare_session_path(&mut self, _path: PathBuf) {}

    fn backend_kind(&self) -> LoginBackendKind;

    async fn request_code(
        &mut self,
        api_id: i32,
        api_hash: &str,
        phone: &str,
    ) -> Result<(), LoginError>;

    async fn submit_code(&mut self, code: &str) -> Result<SignInOutcome, LoginError>;

    async fn submit_password(&mut self, password: &str) -> Result<(), LoginError>;

    /// 匯出可寫入本機的 session 位元組（mock 路徑；grammers 走 finalize_session）。
    fn session_bytes(&self) -> Result<Vec<u8>, LoginError>;

    /// 授權成功後確保 session 落在 path。
    async fn finalize_session(&self, path: &Path) -> Result<(), LoginError>;
}

/// 測試用後端：`code=00000` → 直接授權；`code=2fa` → 需密碼 `secret`。
pub struct MockLoginBackend {
    phone: String,
    api_id: i32,
    awaiting_password: bool,
    authorized: bool,
}

impl Default for MockLoginBackend {
    fn default() -> Self {
        Self {
            phone: String::new(),
            api_id: 0,
            awaiting_password: false,
            authorized: false,
        }
    }
}

#[async_trait]
impl LoginBackend for MockLoginBackend {
    fn backend_kind(&self) -> LoginBackendKind {
        LoginBackendKind::Mock
    }

    async fn request_code(
        &mut self,
        api_id: i32,
        api_hash: &str,
        phone: &str,
    ) -> Result<(), LoginError> {
        if api_id <= 0 || api_hash.trim().is_empty() || phone.trim().is_empty() {
            return Err(LoginError::Message(
                "api_id、api_hash、phone 皆必填".into(),
            ));
        }
        self.api_id = api_id;
        self.phone = phone.trim().to_string();
        self.awaiting_password = false;
        self.authorized = false;
        Ok(())
    }

    async fn submit_code(&mut self, code: &str) -> Result<SignInOutcome, LoginError> {
        if self.phone.is_empty() {
            return Err(LoginError::Message("尚未送出登入碼請求".into()));
        }
        match code.trim() {
            "00000" => {
                self.authorized = true;
                Ok(SignInOutcome::Authorized)
            }
            "2fa" => {
                self.awaiting_password = true;
                Ok(SignInOutcome::PasswordRequired)
            }
            _ => Err(LoginError::Message("驗證碼無效".into())),
        }
    }

    async fn submit_password(&mut self, password: &str) -> Result<(), LoginError> {
        if !self.awaiting_password {
            return Err(LoginError::Message("目前不需要 2FA 密碼".into()));
        }
        if password.trim() != "secret" {
            return Err(LoginError::Message("2FA 密碼錯誤".into()));
        }
        self.awaiting_password = false;
        self.authorized = true;
        Ok(())
    }

    fn session_bytes(&self) -> Result<Vec<u8>, LoginError> {
        if !self.authorized {
            return Err(LoginError::Message("尚未完成登入".into()));
        }
        Ok(format!("mock-session:{}:{}", self.api_id, self.phone).into_bytes())
    }

    async fn finalize_session(&self, path: &Path) -> Result<(), LoginError> {
        if !self.authorized {
            return Err(LoginError::Message("尚未完成登入".into()));
        }
        // 測試 mock 寫入 grammers 可重開格式（非舊 mock 純文字 blob）。
        crate::telegram_user::session_store::write_empty_session_file(path)
    }
}

/// 尚未接上真實 MTProto 時的後端。
pub struct UnimplementedLoginBackend;

#[async_trait]
impl LoginBackend for UnimplementedLoginBackend {
    fn backend_kind(&self) -> LoginBackendKind {
        LoginBackendKind::Unimplemented
    }

    async fn request_code(
        &mut self,
        _api_id: i32,
        _api_hash: &str,
        _phone: &str,
    ) -> Result<(), LoginError> {
        Err(LoginError::Message(
            "真實 Telegram user-client 登入尚未接上（請用測試 mock 或後續 grammers 實作）".into(),
        ))
    }

    async fn submit_code(&mut self, _code: &str) -> Result<SignInOutcome, LoginError> {
        Err(LoginError::Message("尚未開始登入".into()))
    }

    async fn submit_password(&mut self, _password: &str) -> Result<(), LoginError> {
        Err(LoginError::Message("尚未開始登入".into()))
    }

    fn session_bytes(&self) -> Result<Vec<u8>, LoginError> {
        Err(LoginError::Message("尚未開始登入".into()))
    }

    async fn finalize_session(&self, _path: &Path) -> Result<(), LoginError> {
        Err(LoginError::Message("尚未開始登入".into()))
    }
}

/// 將 session 寫入本機檔並回傳路徑。
pub fn persist_session_file(path: impl AsRef<Path>, bytes: &[u8]) -> Result<(), LoginError> {
    if let Some(parent) = path.as_ref().parent() {
        std::fs::create_dir_all(parent)?;
    }
    std::fs::write(path.as_ref(), bytes)?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::inbox::gate::session_file_path;

    #[tokio::test]
    async fn successful_login_persists_session() {
        let mut backend = MockLoginBackend::default();
        backend
            .request_code(12345, "hash", "+886900000000")
            .await
            .unwrap();
        assert_eq!(
            backend.submit_code("00000").await.unwrap(),
            SignInOutcome::Authorized
        );
        let dir = std::env::temp_dir().join(format!(
            "telebrain-login-ok-{}",
            uuid::Uuid::new_v4()
        ));
        let path = session_file_path(&dir);
        backend.finalize_session(&path).await.unwrap();
        assert!(path.is_file());
        assert!(crate::inbox::gate::is_grammers_session_file(&path));
    }

    #[tokio::test]
    async fn two_fa_required_then_password() {
        let mut backend = MockLoginBackend::default();
        backend
            .request_code(1, "h", "+886911111111")
            .await
            .unwrap();
        assert_eq!(
            backend.submit_code("2fa").await.unwrap(),
            SignInOutcome::PasswordRequired
        );
        assert!(backend.submit_password("wrong").await.is_err());
        backend.submit_password("secret").await.unwrap();
        assert!(!backend.session_bytes().unwrap().is_empty());
    }
}
