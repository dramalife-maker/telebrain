//! 正式環境以 grammers 完成 user-client 登入。

use std::path::{Path, PathBuf};
use std::sync::Arc;

use async_trait::async_trait;
use grammers_client::client::{LoginToken, PasswordToken};
use grammers_client::{Client, SignInError};
use grammers_mtsender::{SenderPool, SenderPoolFatHandle};
use grammers_session::updates::UpdatesLike;
use tokio::task::JoinHandle;

use super::auth::{LoginBackend, LoginError, SignInOutcome};
use super::session_store::{FileBackedSession, write_empty_session_file};

/// 驗證碼錯誤（設定 API 顯示用）。
pub const ERR_INVALID_CODE: &str = "驗證碼無效";
/// 需先在官方 App 註冊。
pub const ERR_SIGN_UP_REQUIRED: &str =
    "此手機號碼尚未在官方 Telegram App 註冊，請先以官方 App 註冊後再登入";
/// 2FA 密碼錯誤。
pub const ERR_INVALID_PASSWORD: &str = "2FA 密碼錯誤";
/// 網路／API 失敗前綴。
pub const ERR_NETWORK_PREFIX: &str = "連線 Telegram 失敗";

/// 可替換的 MTProto 登入驅動（正式用 grammers；單元測試注入腳本）。
#[async_trait]
pub trait LoginMtProto: Send + Sync {
    async fn request_code(
        &mut self,
        api_id: i32,
        api_hash: &str,
        phone: &str,
        session_path: &Path,
    ) -> Result<(), LoginError>;

    async fn submit_code(&mut self, code: &str) -> Result<SignInOutcome, LoginError>;

    async fn submit_password(&mut self, password: &str) -> Result<(), LoginError>;

    /// 確認授權完成且 session 已在 path。
    async fn ensure_session(&self, path: &Path) -> Result<(), LoginError>;
}

/// 正式 grammers MTProto 驅動。
pub struct RealGrammersMtProto {
    client: Option<Client>,
    pool_handle: Option<SenderPoolFatHandle>,
    runner_task: Option<JoinHandle<()>>,
    /// 持有 updates channel，避免 runner 端塞滿。
    _updates: Option<tokio::sync::mpsc::UnboundedReceiver<UpdatesLike>>,
    login_token: Option<LoginToken>,
    password_token: Option<PasswordToken>,
    authorized: bool,
    session_path: Option<PathBuf>,
}

impl Default for RealGrammersMtProto {
    fn default() -> Self {
        Self {
            client: None,
            pool_handle: None,
            runner_task: None,
            _updates: None,
            login_token: None,
            password_token: None,
            authorized: false,
            session_path: None,
        }
    }
}

impl Drop for RealGrammersMtProto {
    fn drop(&mut self) {
        if let Some(handle) = self.pool_handle.take() {
            let _ = handle.quit();
        }
        if let Some(task) = self.runner_task.take() {
            task.abort();
        }
    }
}

fn map_invocation(err: grammers_mtsender::InvocationError) -> LoginError {
    LoginError::Message(format!("{ERR_NETWORK_PREFIX}：{err}"))
}

fn map_sign_in_error(err: SignInError) -> LoginError {
    match err {
        SignInError::PasswordRequired(_) => {
            LoginError::Message("內部錯誤：未處理的 2FA 要求".into())
        }
        SignInError::InvalidCode => LoginError::Message(ERR_INVALID_CODE.into()),
        SignInError::SignUpRequired => LoginError::Message(ERR_SIGN_UP_REQUIRED.into()),
        SignInError::InvalidPassword(_) => LoginError::Message(ERR_INVALID_PASSWORD.into()),
        SignInError::Other(e) => map_invocation(e),
    }
}

#[async_trait]
impl LoginMtProto for RealGrammersMtProto {
    async fn request_code(
        &mut self,
        api_id: i32,
        api_hash: &str,
        phone: &str,
        session_path: &Path,
    ) -> Result<(), LoginError> {
        if api_id <= 0 || api_hash.trim().is_empty() || phone.trim().is_empty() {
            return Err(LoginError::Message(
                "api_id、api_hash、phone 皆必填".into(),
            ));
        }

        // 新一輪登入：清掉舊 runner。
        if let Some(handle) = self.pool_handle.take() {
            let _ = handle.quit();
        }
        if let Some(task) = self.runner_task.take() {
            task.abort();
        }
        self.client = None;
        self.login_token = None;
        self.password_token = None;
        self.authorized = false;
        self._updates = None;

        if let Some(parent) = session_path.parent() {
            std::fs::create_dir_all(parent)?;
        }
        if session_path.exists() {
            let _ = std::fs::remove_file(session_path);
        }

        let session = Arc::new(FileBackedSession::open(session_path)?);
        session.persist()?;
        let pool = SenderPool::new(Arc::clone(&session), api_id);
        let SenderPool {
            runner,
            handle,
            updates,
        } = pool;
        let client = Client::new(handle.clone());
        let runner_task = tokio::spawn(async move {
            runner.run().await;
        });

        let token = client
            .request_login_code(phone.trim(), api_hash.trim())
            .await
            .map_err(map_invocation)?;

        self.client = Some(client);
        self.pool_handle = Some(handle);
        self.runner_task = Some(runner_task);
        self._updates = Some(updates);
        self.login_token = Some(token);
        self.session_path = Some(session_path.to_path_buf());
        Ok(())
    }

    async fn submit_code(&mut self, code: &str) -> Result<SignInOutcome, LoginError> {
        let client = self
            .client
            .as_ref()
            .ok_or_else(|| LoginError::Message("尚未送出登入碼請求".into()))?;
        let token = self
            .login_token
            .as_ref()
            .ok_or_else(|| LoginError::Message("尚未送出登入碼請求".into()))?;

        match client.sign_in(token, code.trim()).await {
            Ok(_) => {
                self.authorized = true;
                self.password_token = None;
                Ok(SignInOutcome::Authorized)
            }
            Err(SignInError::PasswordRequired(password_token)) => {
                self.password_token = Some(password_token);
                Ok(SignInOutcome::PasswordRequired)
            }
            Err(err) => Err(map_sign_in_error(err)),
        }
    }

    async fn submit_password(&mut self, password: &str) -> Result<(), LoginError> {
        let client = self
            .client
            .as_ref()
            .ok_or_else(|| LoginError::Message("尚未送出登入碼請求".into()))?;
        let token = self
            .password_token
            .take()
            .ok_or_else(|| LoginError::Message("目前不需要 2FA 密碼".into()))?;

        match client.check_password(token, password.trim().as_bytes()).await {
            Ok(_) => {
                self.authorized = true;
                Ok(())
            }
            Err(SignInError::InvalidPassword(token)) => {
                self.password_token = Some(token);
                Err(LoginError::Message(ERR_INVALID_PASSWORD.into()))
            }
            Err(SignInError::PasswordRequired(token)) => {
                self.password_token = Some(token);
                Err(LoginError::Message(ERR_INVALID_PASSWORD.into()))
            }
            Err(err) => Err(map_sign_in_error(err)),
        }
    }

    async fn ensure_session(&self, path: &Path) -> Result<(), LoginError> {
        if !self.authorized {
            return Err(LoginError::Message("尚未完成登入".into()));
        }
        if !path.is_file() {
            return Err(LoginError::Message("session 檔不存在".into()));
        }
        if let Some(expected) = &self.session_path
            && expected != path
        {
            return Err(LoginError::Message("session 路徑不一致".into()));
        }
        Ok(())
    }
}

/// 腳本化 MTProto（單元測試用，不打真實 Telegram）。
pub struct ScriptedMtProto {
    /// `None` = Ok(()); `Some(msg)` = Err。
    pub request_code_error: Option<String>,
    pub submit_code: ScriptedCodeOutcome,
    pub submit_password_error: Option<String>,
    /// 授權成功後在 path 建立可重開 session。
    pub write_session_on_ensure: bool,
    authorized: bool,
}

/// 腳本化 submit_code 結果。
pub enum ScriptedCodeOutcome {
    Authorized,
    PasswordRequired,
    Err(String),
}

impl Default for ScriptedMtProto {
    fn default() -> Self {
        Self {
            request_code_error: None,
            submit_code: ScriptedCodeOutcome::Authorized,
            submit_password_error: None,
            write_session_on_ensure: true,
            authorized: false,
        }
    }
}

#[async_trait]
impl LoginMtProto for ScriptedMtProto {
    async fn request_code(
        &mut self,
        api_id: i32,
        api_hash: &str,
        phone: &str,
        session_path: &Path,
    ) -> Result<(), LoginError> {
        if api_id <= 0 || api_hash.trim().is_empty() || phone.trim().is_empty() {
            return Err(LoginError::Message(
                "api_id、api_hash、phone 皆必填".into(),
            ));
        }
        if let Some(parent) = session_path.parent() {
            std::fs::create_dir_all(parent)?;
        }
        self.authorized = false;
        match &self.request_code_error {
            Some(msg) => Err(LoginError::Message(msg.clone())),
            None => Ok(()),
        }
    }

    async fn submit_code(&mut self, _code: &str) -> Result<SignInOutcome, LoginError> {
        match &self.submit_code {
            ScriptedCodeOutcome::Authorized => {
                self.authorized = true;
                Ok(SignInOutcome::Authorized)
            }
            ScriptedCodeOutcome::PasswordRequired => Ok(SignInOutcome::PasswordRequired),
            ScriptedCodeOutcome::Err(msg) => Err(LoginError::Message(msg.clone())),
        }
    }

    async fn submit_password(&mut self, _password: &str) -> Result<(), LoginError> {
        match &self.submit_password_error {
            Some(msg) => Err(LoginError::Message(msg.clone())),
            None => {
                self.authorized = true;
                Ok(())
            }
        }
    }

    async fn ensure_session(&self, path: &Path) -> Result<(), LoginError> {
        if !self.authorized {
            return Err(LoginError::Message("尚未完成登入".into()));
        }
        if self.write_session_on_ensure {
            write_empty_session_file(path)?;
        }
        Ok(())
    }
}

/// grammers 登入後端（實作 [`LoginBackend`]）。
pub struct GrammersLoginBackend {
    mtproto: Box<dyn LoginMtProto>,
    session_path: Option<PathBuf>,
}

impl GrammersLoginBackend {
    pub fn new() -> Self {
        Self::with_mtproto(Box::new(RealGrammersMtProto::default()))
    }

    pub fn with_mtproto(mtproto: Box<dyn LoginMtProto>) -> Self {
        Self {
            mtproto,
            session_path: None,
        }
    }
}

impl Default for GrammersLoginBackend {
    fn default() -> Self {
        Self::new()
    }
}

#[async_trait]
impl LoginBackend for GrammersLoginBackend {
    fn prepare_session_path(&mut self, path: PathBuf) {
        self.session_path = Some(path);
    }

    fn backend_kind(&self) -> super::auth::LoginBackendKind {
        super::auth::LoginBackendKind::Grammers
    }

    async fn request_code(
        &mut self,
        api_id: i32,
        api_hash: &str,
        phone: &str,
    ) -> Result<(), LoginError> {
        let path = self
            .session_path
            .clone()
            .ok_or_else(|| LoginError::Message("未設定 session 路徑".into()))?;
        self.mtproto
            .request_code(api_id, api_hash, phone, &path)
            .await
    }

    async fn submit_code(&mut self, code: &str) -> Result<SignInOutcome, LoginError> {
        self.mtproto.submit_code(code).await
    }

    async fn submit_password(&mut self, password: &str) -> Result<(), LoginError> {
        self.mtproto.submit_password(password).await
    }

    fn session_bytes(&self) -> Result<Vec<u8>, LoginError> {
        // grammers 以 SqliteSession 落檔；handlers 走 finalize_session。
        Err(LoginError::Message(
            "grammers 後端請使用 finalize_session".into(),
        ))
    }

    async fn finalize_session(&self, path: &Path) -> Result<(), LoginError> {
        self.mtproto.ensure_session(path).await
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::inbox::gate::{is_grammers_session_file, session_file_path};
    use crate::settings::default_login_backend_factory;
    use crate::telegram_user::auth::LoginBackendKind;

    fn temp_session_dir(label: &str) -> PathBuf {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-grammers-{label}-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        dir
    }

    #[test]
    fn default_factory_is_not_the_unimplemented_stub() {
        let backend = (default_login_backend_factory())();
        assert_eq!(backend.backend_kind(), LoginBackendKind::Grammers);
        assert_ne!(backend.backend_kind(), LoginBackendKind::Unimplemented);
    }

    #[tokio::test]
    async fn invalid_login_code_surfaces_clear_error() {
        let mut backend = GrammersLoginBackend::with_mtproto(Box::new(ScriptedMtProto {
            submit_code: ScriptedCodeOutcome::Err(ERR_INVALID_CODE.into()),
            ..ScriptedMtProto::default()
        }));
        let dir = temp_session_dir("bad-code");
        let path = session_file_path(&dir);
        backend.prepare_session_path(path.clone());
        backend
            .request_code(12345, "hash", "+886900000000")
            .await
            .unwrap();
        let err = backend.submit_code("99999").await.unwrap_err();
        assert_eq!(err.to_string(), ERR_INVALID_CODE);
        assert!(!path.is_file() || !is_grammers_session_file(&path));
    }

    #[tokio::test]
    async fn password_required_then_submit_password() {
        let mut backend = GrammersLoginBackend::with_mtproto(Box::new(ScriptedMtProto {
            submit_code: ScriptedCodeOutcome::PasswordRequired,
            ..ScriptedMtProto::default()
        }));
        let dir = temp_session_dir("2fa");
        let path = session_file_path(&dir);
        backend.prepare_session_path(path.clone());
        backend
            .request_code(1, "h", "+886911111111")
            .await
            .unwrap();
        assert_eq!(
            backend.submit_code("12345").await.unwrap(),
            SignInOutcome::PasswordRequired
        );
        backend.submit_password("secret").await.unwrap();
        backend.finalize_session(&path).await.unwrap();
        assert!(is_grammers_session_file(&path));
    }

    #[tokio::test]
    async fn unregistered_phone_rejected_without_signup() {
        let mut backend = GrammersLoginBackend::with_mtproto(Box::new(ScriptedMtProto {
            submit_code: ScriptedCodeOutcome::Err(ERR_SIGN_UP_REQUIRED.into()),
            ..ScriptedMtProto::default()
        }));
        let dir = temp_session_dir("signup");
        let path = session_file_path(&dir);
        backend.prepare_session_path(path.clone());
        backend
            .request_code(1, "h", "+886900000099")
            .await
            .unwrap();
        let err = backend.submit_code("00000").await.unwrap_err();
        assert_eq!(err.to_string(), ERR_SIGN_UP_REQUIRED);
        assert!(!is_grammers_session_file(&path));
    }

    #[tokio::test]
    async fn network_failure_surfaces_readable_chinese() {
        let mut backend = GrammersLoginBackend::with_mtproto(Box::new(ScriptedMtProto {
            request_code_error: Some(format!("{ERR_NETWORK_PREFIX}：timeout")),
            ..ScriptedMtProto::default()
        }));
        let dir = temp_session_dir("net");
        let path = session_file_path(&dir);
        backend.prepare_session_path(path);
        let err = backend
            .request_code(1, "h", "+886900000010")
            .await
            .unwrap_err();
        assert!(err.to_string().starts_with(ERR_NETWORK_PREFIX));
    }

    #[tokio::test]
    async fn successful_grammers_login_persists_reopenable_session() {
        let mut backend = GrammersLoginBackend::with_mtproto(Box::new(ScriptedMtProto::default()));
        let dir = temp_session_dir("ok");
        let path = session_file_path(&dir);
        backend.prepare_session_path(path.clone());
        backend
            .request_code(12345, "hash", "+886900000001")
            .await
            .unwrap();
        assert_eq!(
            backend.submit_code("00000").await.unwrap(),
            SignInOutcome::Authorized
        );
        backend.finalize_session(&path).await.unwrap();
        assert!(is_grammers_session_file(&path));

        // 同路徑可再開（格式相容；不要求已授權／外網）。
        let reopened = FileBackedSession::open(&path);
        assert!(reopened.is_ok(), "session 應可被 grammers 重開");
    }
}
