/** 控制台所有時間一律是台灣時間。 */
const TAIWAN_TIMEZONE = 'Asia/Taipei';
const form = document.getElementById('form');
const banner = document.getElementById('banner');
let chatPlatform = 'telegram';
let simpleMode = false;
let activeTool = 'overview';
let dataSection = 'memories';
let selectedInboxSection = null;
let savedBaseline = null;
let savedConfig = null;
/** GET /settings/api/config 的 source；template 表示下一次儲存是首次啟動。 */
let settingsSource = '';
/** 首次啟動時原本要用、被伺服器換掉的 MCP port；沒換為 0。 */
let setupRequestedPort = 0;
let pendingApply = false;
let settingsBusy = '';
let settingsSection = 'chat';
const settingsChannel = typeof BroadcastChannel === 'function' ? new BroadcastChannel('telebrain-settings') : null;
let controlSequence = 0;
/** GET /settings/api/config 的唯讀 defaults；載入預設按鈕從此取值。 */
let settingsDefaults = null;
