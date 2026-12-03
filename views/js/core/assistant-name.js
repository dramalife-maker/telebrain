// 助理的顯示名稱（設定 brain.display_name，空白＝助理）。畫面上含名稱的節點做標記，改名時就地重填：
// data-assistant-name 的整段文字是名稱；data-name-text、data-name-aria-label、data-name-placeholder 是含 {assistant} 的範本。

const DEFAULT_ASSISTANT_NAME = '助理';
const ASSISTANT_NAME_TOKEN = '{assistant}';
const ASSISTANT_NAME_ATTRIBUTES = ['aria-label', 'placeholder'];
let assistantName = DEFAULT_ASSISTANT_NAME;

// 範本裡的 {assistant} 換成名稱；直接用回傳值的文字改名時不會重填。
function withAssistantName(template) {
  return template.split(ASSISTANT_NAME_TOKEN).join(assistantName);
}

// setNamedText 把含名稱的文字放進 element 並記住範本。改名時整段 textContent 重寫：element 不可有子元素，
// 有子元素時改用 assistantNameNode。
function setNamedText(element, template) {
  element.setAttribute('data-name-text', template);
  element.textContent = withAssistantName(template);
}

function setNamedAttribute(element, attribute, template) {
  element.setAttribute('data-name-' + attribute, template);
  element.setAttribute(attribute, withAssistantName(template));
}

function assistantNameNode() {
  const node = document.createElement('span');
  node.setAttribute('data-assistant-name', '');
  node.textContent = assistantName;
  return node;
}

function fillAssistantName(root) {
  for (const node of root.querySelectorAll('[data-assistant-name]')) node.textContent = assistantName;
  for (const node of root.querySelectorAll('[data-name-text]')) node.textContent = withAssistantName(node.getAttribute('data-name-text'));
  for (const attribute of ASSISTANT_NAME_ATTRIBUTES) {
    for (const node of root.querySelectorAll(`[data-name-${attribute}]`)) {
      node.setAttribute(attribute, withAssistantName(node.getAttribute('data-name-' + attribute)));
    }
  }
}

function applyAssistantName(name) {
  assistantName = String(name || '').trim() || DEFAULT_ASSISTANT_NAME;
  fillAssistantName(document);
}
