//! User-client session：MemorySession 語意＋本機 JSON 檔（不依賴 libsql／SqliteSession）。
//!
//! telebrain 已用 sqlx→libsqlite3-sys；grammers SqliteSession 會再拉 libsql，Windows 連結重複符號。

use std::collections::HashMap;
use std::path::{Path, PathBuf};
use std::sync::Mutex;

use grammers_session::types::{DcOption, PeerId, PeerInfo, UpdateState, UpdatesState};
use grammers_session::{BoxFuture, Session, SessionData};
use serde::{Deserialize, Serialize};

use super::auth::LoginError;

/// 本機 session 檔魔數（與舊 mock 純文字 blob 區隔）。
pub const SESSION_FILE_MAGIC: &[u8] = b"TELEBRAIN_GRAMMERS_SESSION_V1\n";

#[derive(Serialize, Deserialize)]
struct WireSession {
    home_dc: i32,
    dc_options: Vec<DcOption>,
    peer_infos: Vec<PeerInfo>,
    updates_state: UpdatesState,
}

impl From<&SessionData> for WireSession {
    fn from(data: &SessionData) -> Self {
        Self {
            home_dc: data.home_dc,
            dc_options: data.dc_options.values().cloned().collect(),
            peer_infos: data.peer_infos.values().cloned().collect(),
            updates_state: data.updates_state.clone(),
        }
    }
}

impl From<WireSession> for SessionData {
    fn from(wire: WireSession) -> Self {
        let dc_options: HashMap<i32, DcOption> = wire
            .dc_options
            .into_iter()
            .map(|dc| (dc.id, dc))
            .collect();
        let peer_infos: HashMap<PeerId, PeerInfo> = wire
            .peer_infos
            .into_iter()
            .map(|peer| (peer.id(), peer))
            .collect();
        Self {
            home_dc: wire.home_dc,
            dc_options,
            peer_infos,
            updates_state: wire.updates_state,
        }
    }
}

/// 檔案存在且為 telebrain grammers session 格式。
pub fn is_grammers_session_file(path: impl AsRef<Path>) -> bool {
    let path = path.as_ref();
    if !path.is_file() {
        return false;
    }
    let Ok(bytes) = std::fs::read(path) else {
        return false;
    };
    bytes.starts_with(SESSION_FILE_MAGIC)
}

/// 寫入可重開的預設（未授權）session 檔——mock 登入成功路徑用。
pub fn write_empty_session_file(path: impl AsRef<Path>) -> Result<(), LoginError> {
    let path = path.as_ref();
    if let Some(parent) = path.parent() {
        std::fs::create_dir_all(parent)?;
    }
    let session = FileBackedSession {
        data: Mutex::new(SessionData::default()),
        path: path.to_path_buf(),
    };
    session.persist()?;
    Ok(())
}

/// 實作 grammers [`Session`]，每次變更後寫回 path。
pub struct FileBackedSession {
    data: Mutex<SessionData>,
    path: PathBuf,
}

impl FileBackedSession {
    /// 開啟或建立 path 上的 session。
    pub fn open(path: impl AsRef<Path>) -> Result<Self, LoginError> {
        let path = path.as_ref().to_path_buf();
        let data = if path.is_file() {
            let bytes = std::fs::read(&path)?;
            if !bytes.starts_with(SESSION_FILE_MAGIC) {
                return Err(LoginError::Message(
                    "session 檔不是 grammers 可重開格式".into(),
                ));
            }
            let json = &bytes[SESSION_FILE_MAGIC.len()..];
            let wire: WireSession = serde_json::from_slice(json)
                .map_err(|e| LoginError::Message(format!("讀取 session 失敗：{e}")))?;
            SessionData::from(wire)
        } else {
            if let Some(parent) = path.parent() {
                std::fs::create_dir_all(parent)?;
            }
            SessionData::default()
        };
        Ok(Self {
            data: Mutex::new(data),
            path,
        })
    }

    fn lock(&self) -> Result<std::sync::MutexGuard<'_, SessionData>, LoginError> {
        self.data
            .lock()
            .map_err(|_| LoginError::Message("session lock poisoned".into()))
    }

    /// 將目前狀態寫入 path。
    pub fn persist(&self) -> Result<(), LoginError> {
        let data = self.lock()?;
        let wire = WireSession::from(&*data);
        let json = serde_json::to_vec(&wire)
            .map_err(|e| LoginError::Message(format!("序列化 session 失敗：{e}")))?;
        let mut out = SESSION_FILE_MAGIC.to_vec();
        out.extend_from_slice(&json);
        let tmp = self.path.with_extension("session.tmp");
        std::fs::write(&tmp, &out)?;
        std::fs::rename(&tmp, &self.path)?;
        Ok(())
    }
}

impl Session for FileBackedSession {
    type Error = LoginError;

    fn home_dc_id(&self) -> Result<i32, LoginError> {
        Ok(self.lock()?.home_dc)
    }

    fn set_home_dc_id(&self, dc_id: i32) -> BoxFuture<'_, Result<(), LoginError>> {
        Box::pin(async move {
            self.lock()?.home_dc = dc_id;
            self.persist()
        })
    }

    fn dc_option(&self, dc_id: i32) -> Result<Option<DcOption>, LoginError> {
        Ok(self.lock()?.dc_options.get(&dc_id).cloned())
    }

    fn set_dc_option(&self, dc_option: &DcOption) -> BoxFuture<'_, Result<(), LoginError>> {
        let dc_option = dc_option.clone();
        Box::pin(async move {
            self.lock()?.dc_options.insert(dc_option.id, dc_option);
            self.persist()
        })
    }

    fn peer(&self, peer: PeerId) -> BoxFuture<'_, Result<Option<PeerInfo>, LoginError>> {
        Box::pin(async move { Ok(self.lock()?.peer_infos.get(&peer).cloned()) })
    }

    fn cache_peer(&self, peer: &PeerInfo) -> BoxFuture<'_, Result<(), LoginError>> {
        let peer = peer.clone();
        Box::pin(async move {
            self.lock()?
                .peer_infos
                .entry(peer.id())
                .or_insert_with(|| peer.clone())
                .extend_info(&peer);
            self.persist()
        })
    }

    fn updates_state(&self) -> BoxFuture<'_, Result<UpdatesState, LoginError>> {
        Box::pin(async move { Ok(self.lock()?.updates_state.clone()) })
    }

    fn set_update_state(&self, update: UpdateState) -> BoxFuture<'_, Result<(), LoginError>> {
        Box::pin(async move {
            let mut data = self.lock()?;
            match update {
                UpdateState::All(updates_state) => {
                    data.updates_state = updates_state;
                }
                UpdateState::Primary { pts, date, seq } => {
                    data.updates_state.pts = pts;
                    data.updates_state.date = date;
                    data.updates_state.seq = seq;
                }
                UpdateState::Secondary { qts } => {
                    data.updates_state.qts = qts;
                }
                UpdateState::Channel { id, pts } => {
                    data.updates_state.channels.retain(|c| c.id != id);
                    data.updates_state
                        .channels
                        .push(grammers_session::types::ChannelState { id, pts });
                }
            }
            drop(data);
            self.persist()
        })
    }
}
