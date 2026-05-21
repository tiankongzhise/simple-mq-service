package public

import (
	"html/template"
	"net/http"
)

var pageTemplates = template.Must(template.New("pages").Parse(layoutTemplate + authTemplate + appTemplate))

type pageData struct {
	Title string
	User  string
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondMethodNotAllowed(w)
		return
	}
	session, ok := s.currentSession(w, r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	renderPage(w, "app", pageData{Title: "simple-mq-service", User: session.User.Email})
}

func (s *Server) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondMethodNotAllowed(w)
		return
	}
	renderPage(w, "auth", pageData{Title: "登录"})
}

func renderPage(w http.ResponseWriter, name string, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := pageTemplates.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func respondMethodNotAllowed(w http.ResponseWriter) {
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}

const layoutTemplate = `
{{ define "head" }}
<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{ .Title }}</title>
  <style>
    :root {
      color-scheme: light;
      --bg: #f6f7f9;
      --panel: #ffffff;
      --text: #172026;
      --muted: #60717c;
      --line: #d9e1e6;
      --accent: #0f766e;
      --accent-dark: #0b5f59;
      --danger: #b42318;
      --warn: #b45309;
      --shadow: 0 1px 2px rgba(16, 24, 40, .08);
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
      background: var(--bg);
      color: var(--text);
      font-size: 14px;
    }
    header {
      height: 56px;
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: 0 24px;
      background: var(--panel);
      border-bottom: 1px solid var(--line);
      position: sticky;
      top: 0;
      z-index: 2;
    }
    main {
      max-width: 1280px;
      margin: 0 auto;
      padding: 20px;
    }
    h1 { font-size: 20px; margin: 0; }
    h2 { font-size: 16px; margin: 0 0 12px; }
    h3 { font-size: 14px; margin: 0 0 10px; }
    .muted { color: var(--muted); }
    .grid {
      display: grid;
      grid-template-columns: minmax(260px, 360px) 1fr;
      gap: 16px;
      align-items: start;
    }
    .panel {
      background: var(--panel);
      border: 1px solid var(--line);
      border-radius: 8px;
      box-shadow: var(--shadow);
      padding: 16px;
    }
    .stack { display: grid; gap: 12px; }
    .row { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
    label { display: grid; gap: 6px; font-weight: 600; color: #26343c; }
    input, textarea, select {
      width: 100%;
      border: 1px solid var(--line);
      border-radius: 6px;
      padding: 9px 10px;
      font: inherit;
      background: #fff;
      color: var(--text);
    }
    textarea {
      min-height: 92px;
      resize: vertical;
      font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
    }
    button {
      border: 1px solid transparent;
      border-radius: 6px;
      padding: 8px 12px;
      font: inherit;
      cursor: pointer;
      background: var(--accent);
      color: #fff;
      font-weight: 600;
      min-height: 36px;
    }
    button.secondary { background: #fff; color: var(--text); border-color: var(--line); }
    button.danger { background: var(--danger); }
    button.warn { background: var(--warn); }
    button:disabled { opacity: .6; cursor: not-allowed; }
    table { width: 100%; border-collapse: collapse; }
    th, td { text-align: left; border-bottom: 1px solid var(--line); padding: 10px 8px; vertical-align: top; }
    th { color: var(--muted); font-weight: 700; background: #fbfcfd; }
    code, pre { font-family: ui-monospace, SFMono-Regular, Consolas, monospace; }
    pre {
      white-space: pre-wrap;
      word-break: break-word;
      background: #f2f5f7;
      border: 1px solid var(--line);
      border-radius: 6px;
      padding: 10px;
      max-height: 300px;
      overflow: auto;
    }
    .tabs { display: flex; gap: 6px; border-bottom: 1px solid var(--line); margin-bottom: 12px; }
    .tab {
      background: transparent;
      color: var(--muted);
      border: 0;
      border-bottom: 2px solid transparent;
      border-radius: 0;
      padding: 10px 8px;
    }
    .tab.active { color: var(--accent-dark); border-bottom-color: var(--accent); }
    .hidden { display: none !important; }
    .notice {
      min-height: 20px;
      color: var(--muted);
    }
    .notice.error { color: var(--danger); }
    @media (max-width: 820px) {
      header { padding: 0 14px; }
      main { padding: 14px; }
      .grid { grid-template-columns: 1fr; }
      th, td { padding: 8px 4px; }
    }
  </style>
</head>
<body>
{{ end }}
{{ define "foot" }}
</body>
</html>
{{ end }}
`

const authTemplate = `
{{ define "auth" }}
{{ template "head" . }}
<main style="max-width: 440px; padding-top: 48px;">
  <section class="panel stack">
    <div>
      <h1>simple-mq-service</h1>
      <p class="muted">登录后管理队列、topic 和消息。</p>
    </div>
    <div class="tabs">
      <button class="tab active" id="loginTab" type="button">登录</button>
      <button class="tab" id="registerTab" type="button">注册</button>
    </div>
    <form id="loginForm" class="stack">
      <label>邮箱<input name="email" type="email" autocomplete="email" required></label>
      <label>密码<input name="password" type="password" autocomplete="current-password" required></label>
      <button type="submit">登录</button>
    </form>
    <form id="registerForm" class="stack hidden">
      <label>邮箱<input name="email" type="email" autocomplete="email" required></label>
      <label>密码<input name="password" type="password" autocomplete="new-password" required minlength="8"></label>
      <label>邀请码<input name="invite_code" type="text" required></label>
      <button type="submit">注册</button>
    </form>
    <div id="notice" class="notice"></div>
  </section>
</main>
<script>
const notice = document.querySelector('#notice');
const loginTab = document.querySelector('#loginTab');
const registerTab = document.querySelector('#registerTab');
const loginForm = document.querySelector('#loginForm');
const registerForm = document.querySelector('#registerForm');

function show(mode) {
  loginTab.classList.toggle('active', mode === 'login');
  registerTab.classList.toggle('active', mode === 'register');
  loginForm.classList.toggle('hidden', mode !== 'login');
  registerForm.classList.toggle('hidden', mode !== 'register');
  notice.textContent = '';
  notice.classList.remove('error');
}
loginTab.onclick = () => show('login');
registerTab.onclick = () => show('register');

async function postJSON(url, body) {
  const res = await fetch(url, {
    method: 'POST',
    headers: {'Content-Type': 'application/json'},
    body: JSON.stringify(body)
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error?.message || '请求失败');
  return data;
}

loginForm.onsubmit = async (event) => {
  event.preventDefault();
  const form = new FormData(loginForm);
  try {
    await postJSON('/api/login', Object.fromEntries(form.entries()));
    location.href = '/';
  } catch (err) {
    notice.textContent = err.message;
    notice.classList.add('error');
  }
};

registerForm.onsubmit = async (event) => {
  event.preventDefault();
  const form = new FormData(registerForm);
  try {
    await postJSON('/api/register', Object.fromEntries(form.entries()));
    notice.textContent = '注册成功，请登录。';
    notice.classList.remove('error');
    show('login');
  } catch (err) {
    notice.textContent = err.message;
    notice.classList.add('error');
  }
};
</script>
{{ template "foot" . }}
{{ end }}
`

const appTemplate = `
{{ define "app" }}
{{ template "head" . }}
<header>
  <h1>simple-mq-service</h1>
  <div class="row">
    <span class="muted">{{ .User }}</span>
    <button class="secondary" id="refreshBtn" type="button">刷新</button>
    <button class="secondary" id="logoutBtn" type="button">退出</button>
  </div>
</header>
<main class="grid">
  <section class="panel stack">
    <h2>队列</h2>
    <form id="queueForm" class="stack">
      <label>队列名<input name="name" placeholder="orders" required></label>
      <label>描述<input name="description" placeholder="订单异步任务"></label>
      <button type="submit">创建队列</button>
    </form>
    <table>
      <thead><tr><th>名称</th><th>描述</th><th>操作</th></tr></thead>
      <tbody id="queueRows"></tbody>
    </table>
    <h2>Topic</h2>
    <form id="topicForm" class="stack">
      <label>Topic 名<input name="name" placeholder="order-events" required></label>
      <label>描述<input name="description" placeholder="订单事件"></label>
      <button type="submit">创建 Topic</button>
    </form>
    <table>
      <thead><tr><th>名称</th><th>描述</th><th>操作</th></tr></thead>
      <tbody id="topicRows"></tbody>
    </table>
  </section>
  <section class="stack">
    <section class="panel stack">
      <h2>消息操作</h2>
      <div class="row">
        <label style="min-width:180px;">队列<select id="queueSelect"></select></label>
        <label style="min-width:180px;">Topic<select id="topicSelect"></select></label>
      </div>
      <form id="sendForm" class="stack">
        <div class="row">
          <label style="flex:1;">延迟秒数<input name="delay_seconds" type="number" min="0" value="0"></label>
          <label style="flex:1;">分组 ID<input name="group_id" placeholder="order-123"></label>
        </div>
        <label>Headers JSON<textarea name="headers">{}</textarea></label>
        <label>Body JSON<textarea name="body">{"hello":"world"}</textarea></label>
        <div class="row">
          <button type="submit">发送到队列</button>
          <button id="sendTopicBtn" type="button" class="secondary">发送到 Topic</button>
        </div>
      </form>
      <div class="row">
        <label>可见性秒数<input id="readVT" type="number" min="1" value="30"></label>
        <label>数量<input id="readQty" type="number" min="1" max="100" value="5"></label>
        <button id="readBtn" type="button">读取</button>
        <button id="pollBtn" type="button" class="secondary">长轮询</button>
        <button id="groupReadBtn" type="button" class="secondary">FIFO 读取</button>
        <button id="groupPollBtn" type="button" class="secondary">FIFO 长轮询</button>
      </div>
      <pre id="messagesOut">[]</pre>
    </section>
    <section class="panel stack">
      <h2>运维</h2>
      <div class="row">
        <button id="metricsBtn" type="button">查看指标</button>
        <button id="purgeBtn" type="button" class="warn">清空队列</button>
      </div>
      <form id="messageActionForm" class="row">
        <label>消息 ID<input name="msg_id" type="number" min="1" required></label>
        <label>新可见性秒数<input name="visibility_timeout" type="number" min="1" value="30"></label>
        <button name="action" value="delete" type="submit" class="danger">删除</button>
        <button name="action" value="archive" type="submit" class="secondary">归档</button>
        <button name="action" value="visibility" type="submit" class="secondary">调整可见性</button>
      </form>
      <pre id="opsOut">{}</pre>
    </section>
    <section class="panel stack">
      <h2>Topic 绑定</h2>
      <div class="row">
        <button id="bindBtn" type="button">绑定选中队列</button>
        <button id="unbindBtn" type="button" class="secondary">解绑选中队列</button>
        <button id="bindingsBtn" type="button" class="secondary">查看绑定</button>
      </div>
      <pre id="bindingsOut">[]</pre>
    </section>
    <div id="notice" class="notice"></div>
  </section>
</main>
<script>
let queues = [];
let topics = [];
const notice = document.querySelector('#notice');

function selectedQueue() { return document.querySelector('#queueSelect').value; }
function selectedTopic() { return document.querySelector('#topicSelect').value; }
function showNotice(text, isError = false) {
  notice.textContent = text;
  notice.classList.toggle('error', isError);
}
function parseJSONField(value) {
  if (!value.trim()) return {};
  return JSON.parse(value);
}
async function request(url, options = {}) {
  const res = await fetch(url, options);
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error?.message || '请求失败');
  return data;
}
function jsonOptions(method, body) {
  return {method, headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)};
}
function escapeHTML(value) {
  return String(value || '').replace(/[&<>"']/g, (char) => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[char]));
}
function render() {
  document.querySelector('#queueRows').innerHTML = queues.map(q => '<tr><td><code>' + escapeHTML(q.name) + '</code></td><td>' + escapeHTML(q.description) + '</td><td><button class="secondary" data-delete-queue="' + escapeHTML(q.name) + '">删除</button></td></tr>').join('');
  document.querySelector('#topicRows').innerHTML = topics.map(t => '<tr><td><code>' + escapeHTML(t.name) + '</code></td><td>' + escapeHTML(t.description) + '</td><td><button class="secondary" data-delete-topic="' + escapeHTML(t.name) + '">删除</button></td></tr>').join('');
  document.querySelector('#queueSelect').innerHTML = queues.map(q => '<option value="' + escapeHTML(q.name) + '">' + escapeHTML(q.name) + '</option>').join('');
  document.querySelector('#topicSelect').innerHTML = topics.map(t => '<option value="' + escapeHTML(t.name) + '">' + escapeHTML(t.name) + '</option>').join('');
}
async function refresh() {
  const [queueData, topicData] = await Promise.all([request('/api/queues'), request('/api/topics')]);
  queues = queueData.queues || [];
  topics = topicData.topics || [];
  render();
}
document.querySelector('#refreshBtn').onclick = () => refresh().catch(err => showNotice(err.message, true));
document.querySelector('#logoutBtn').onclick = async () => {
  await request('/api/logout', {method: 'POST'});
  location.href = '/login';
};
document.querySelector('#queueForm').onsubmit = async (event) => {
  event.preventDefault();
  const body = Object.fromEntries(new FormData(event.currentTarget).entries());
  try {
    await request('/api/queues', jsonOptions('POST', body));
    event.currentTarget.reset();
    await refresh();
    showNotice('队列已创建');
  } catch (err) { showNotice(err.message, true); }
};
document.querySelector('#topicForm').onsubmit = async (event) => {
  event.preventDefault();
  const body = Object.fromEntries(new FormData(event.currentTarget).entries());
  try {
    await request('/api/topics', jsonOptions('POST', body));
    event.currentTarget.reset();
    await refresh();
    showNotice('Topic 已创建');
  } catch (err) { showNotice(err.message, true); }
};
document.addEventListener('click', async (event) => {
  const q = event.target.dataset.deleteQueue;
  const t = event.target.dataset.deleteTopic;
  try {
    if (q && confirm('删除队列 ' + q + '？')) {
      await request('/api/queues/' + encodeURIComponent(q), {method: 'DELETE'});
      await refresh();
    }
    if (t && confirm('删除 Topic ' + t + '？')) {
      await request('/api/topics/' + encodeURIComponent(t), {method: 'DELETE'});
      await refresh();
    }
  } catch (err) { showNotice(err.message, true); }
});
function sendPayload(form) {
  const values = Object.fromEntries(new FormData(form).entries());
  return {
    body: parseJSONField(values.body),
    headers: parseJSONField(values.headers),
    delay_seconds: Number(values.delay_seconds || 0),
    group_id: values.group_id || ''
  };
}
document.querySelector('#sendForm').onsubmit = async (event) => {
  event.preventDefault();
  try {
    const data = await request('/api/queues/' + encodeURIComponent(selectedQueue()) + '/messages', jsonOptions('POST', sendPayload(event.currentTarget)));
    document.querySelector('#messagesOut').textContent = JSON.stringify(data, null, 2);
  } catch (err) { showNotice(err.message, true); }
};
document.querySelector('#sendTopicBtn').onclick = async () => {
  try {
    const data = await request('/api/topics/' + encodeURIComponent(selectedTopic()) + '/messages', jsonOptions('POST', sendPayload(document.querySelector('#sendForm'))));
    document.querySelector('#messagesOut').textContent = JSON.stringify(data, null, 2);
  } catch (err) { showNotice(err.message, true); }
};
async function read(path) {
  const body = {
    visibility_timeout: Number(document.querySelector('#readVT').value || 30),
    qty: Number(document.querySelector('#readQty').value || 5)
  };
  const data = await request('/api/queues/' + encodeURIComponent(selectedQueue()) + '/' + path, jsonOptions('POST', body));
  document.querySelector('#messagesOut').textContent = JSON.stringify(data.messages || [], null, 2);
}
document.querySelector('#readBtn').onclick = () => read('read').catch(err => showNotice(err.message, true));
document.querySelector('#pollBtn').onclick = () => read('read/poll').catch(err => showNotice(err.message, true));
document.querySelector('#groupReadBtn').onclick = () => read('read/grouped').catch(err => showNotice(err.message, true));
document.querySelector('#groupPollBtn').onclick = () => read('read/grouped/poll').catch(err => showNotice(err.message, true));
document.querySelector('#metricsBtn').onclick = async () => {
  try {
    const data = await request('/api/queues/' + encodeURIComponent(selectedQueue()) + '/metrics');
    document.querySelector('#opsOut').textContent = JSON.stringify(data.metrics, null, 2);
  } catch (err) { showNotice(err.message, true); }
};
document.querySelector('#purgeBtn').onclick = async () => {
  if (!confirm('清空当前队列？')) return;
  try {
    const data = await request('/api/queues/' + encodeURIComponent(selectedQueue()) + '/purge', {method: 'POST'});
    document.querySelector('#opsOut').textContent = JSON.stringify(data, null, 2);
  } catch (err) { showNotice(err.message, true); }
};
document.querySelector('#messageActionForm').onsubmit = async (event) => {
  event.preventDefault();
  const submitter = event.submitter;
  const form = new FormData(event.currentTarget);
  const id = form.get('msg_id');
  const action = submitter.value;
  let url = '/api/queues/' + encodeURIComponent(selectedQueue()) + '/messages/' + id + '/' + action;
  let options = {method: 'POST'};
  if (action === 'visibility') {
    options = jsonOptions('POST', {visibility_timeout: Number(form.get('visibility_timeout'))});
  }
  try {
    const data = await request(url, options);
    document.querySelector('#opsOut').textContent = JSON.stringify(data, null, 2);
  } catch (err) { showNotice(err.message, true); }
};
document.querySelector('#bindBtn').onclick = async () => {
  try {
    const data = await request('/api/topics/' + encodeURIComponent(selectedTopic()) + '/bindings', jsonOptions('POST', {queue_name: selectedQueue()}));
    document.querySelector('#bindingsOut').textContent = JSON.stringify(data, null, 2);
  } catch (err) { showNotice(err.message, true); }
};
document.querySelector('#unbindBtn').onclick = async () => {
  try {
    const data = await request('/api/topics/' + encodeURIComponent(selectedTopic()) + '/bindings/' + encodeURIComponent(selectedQueue()), {method: 'DELETE'});
    document.querySelector('#bindingsOut').textContent = JSON.stringify(data, null, 2);
  } catch (err) { showNotice(err.message, true); }
};
document.querySelector('#bindingsBtn').onclick = async () => {
  try {
    const data = await request('/api/topics/' + encodeURIComponent(selectedTopic()) + '/bindings');
    document.querySelector('#bindingsOut').textContent = JSON.stringify(data.bindings || [], null, 2);
  } catch (err) { showNotice(err.message, true); }
};
refresh().catch(err => showNotice(err.message, true));
</script>
{{ template "foot" . }}
{{ end }}
`
