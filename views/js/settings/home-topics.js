// 設定 › 聊天「主場話題 ID」的單選對話框：清單來自 GET /settings/api/chat/home-threads，開著時每 2 秒重抓。
// 「使用」只填欄位，仍要「儲存並套用」。

const HOME_TOPIC_POLL_MS = 2000;

// chosen 是目前選的話題 ID（空字串＝不使用話題）；request 在開關對話框時遞增，讓舊的回應作廢。
const homeTopicPicker = { chosen: '', current: '', topics: [], names: new Map(), rendered: '', request: 0, timer: null };

// 清單的選項：不使用話題、API 回的話題（General 即「不使用話題」，不另列）、欄位目前的話題（API 沒回時補上）。
function homeTopicOptions() {
  const ids = homeTopicPicker.topics.filter(topic => topic.thread_id != null).map(topic => String(topic.thread_id));
  if (homeTopicPicker.current && !ids.includes(homeTopicPicker.current)) ids.push(homeTopicPicker.current);
  if (homeTopicPicker.chosen && !ids.includes(homeTopicPicker.chosen)) ids.push(homeTopicPicker.chosen);
  const labelled = ids.map(id => {
    const name = homeTopicPicker.names.get(id);
    return { id, label: name ? `${name}（${id}）` : `話題 ${id}` };
  });
  return [{ id: '', label: '不使用話題' }, ...labelled];
}

function renderHomeTopics() {
  const options = homeTopicOptions();
  const signature = JSON.stringify(options);
  if (signature === homeTopicPicker.rendered) return;
  homeTopicPicker.rendered = signature;
  const list = el('home-topic-list');
  const hadFocus = list.contains(document.activeElement);
  list.replaceChildren(...options.map(option => {
    const label = document.createElement('label');
    label.className = 'home-topic-option';
    const radio = document.createElement('input');
    radio.type = 'radio';
    radio.name = 'home-topic';
    radio.value = option.id;
    radio.checked = option.id === homeTopicPicker.chosen;
    radio.addEventListener('change', () => { homeTopicPicker.chosen = option.id; });
    const text = document.createElement('span');
    text.textContent = option.label;
    label.append(radio, text);
    return label;
  }));
  if (hadFocus) list.querySelector('input:checked')?.focus();
}

async function pollHomeTopics() {
  const request = homeTopicPicker.request;
  let body = null;
  try {
    const res = await fetch('/settings/api/chat/home-threads');
    if (res.ok) body = await res.json();
  } catch (_) {}
  if (request !== homeTopicPicker.request) return;
  const failed = !body || !body.ok;
  el('home-topic-error').hidden = !failed;
  if (!failed) {
    homeTopicPicker.topics = body.threads || [];
    for (const topic of homeTopicPicker.topics) {
      if (topic.thread_id != null && topic.name) homeTopicPicker.names.set(String(topic.thread_id), topic.name);
    }
    renderHomeTopics();
  }
  homeTopicPicker.timer = setTimeout(pollHomeTopics, HOME_TOPIC_POLL_MS);
}

function openHomeTopicPicker() {
  const current = el('f-chat.home_thread_id').value.trim();
  Object.assign(homeTopicPicker, { current, chosen: current, topics: [], rendered: '' });
  homeTopicPicker.request += 1;
  el('home-topic-error').hidden = true;
  el('home-topic-overlay').hidden = false;
  const shell = document.querySelector('.shell');
  if (shell) shell.inert = true;
  renderHomeTopics();
  el('home-topic-list').querySelector('input:checked')?.focus();
  pollHomeTopics();
}

function closeHomeTopicPicker() {
  if (el('home-topic-overlay').hidden) return;
  homeTopicPicker.request += 1;
  clearTimeout(homeTopicPicker.timer);
  el('home-topic-overlay').hidden = true;
  const shell = document.querySelector('.shell');
  if (shell) shell.inert = false;
  el('home-topic-open').focus();
}

function useHomeTopic() {
  const field = el('f-chat.home_thread_id');
  field.value = homeTopicPicker.chosen;
  // 表單的變更偵測與唯讀列的顯示值靠這兩個事件更新
  field.dispatchEvent(new Event('input', { bubbles: true }));
  field.dispatchEvent(new Event('change', { bubbles: true }));
  closeHomeTopicPicker();
}

el('home-topic-open').addEventListener('click', openHomeTopicPicker);
el('home-topic-cancel').addEventListener('click', closeHomeTopicPicker);
el('home-topic-use').addEventListener('click', useHomeTopic);
el('home-topic-overlay').addEventListener('keydown', event => {
  if (event.key !== 'Escape') return;
  event.preventDefault();
  closeHomeTopicPicker();
});
