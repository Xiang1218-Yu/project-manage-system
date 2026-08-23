// Openfolio 前端逻辑：仪表盘 + 公开页 hydrate + 详情 modal + 图表。
// 仪表盘走 SPA fetch；公开页由 Go SSR 权威渲染，本文件仅从 #page-data island hydrate 交互。
const API_BASE = location.protocol === 'file:' ? 'http://localhost:8080/api/v1' : '/api/v1';
const state = { token: localStorage.getItem('openfolio_token'), user: null, projects: [], stats: null, editing: null, authMode: 'login', isPublic: false, pageData: null };
const $ = (selector) => document.querySelector(selector);
const $$ = (selector) => [...document.querySelectorAll(selector)];

// 经 dataviz skill 校验的 5 色分类色板（白底，含图例满足 relief 规则）。
const STATUS_COLORS = ['#2a78d6', '#eb6834', '#1baf7a', '#eda100', '#e87ba4'];
const STATUS_ORDER = ['规划中', '开发中', '稳定', '已归档', '暂停维护'];

async function api(path, options = {}) {
  const headers = {'Content-Type': 'application/json', ...(options.headers || {})};
  if (state.token) headers.Authorization = `Bearer ${state.token}`;
  const response = await fetch(`${API_BASE}/${path}`, {...options, headers});
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(data.error || '请求失败');
  return data;
}

function toast(message) {
  const node = $('#toast');
  if (!node) return;
  node.textContent = message;
  node.classList.add('show');
  setTimeout(() => node.classList.remove('show'), 2600);
}

function escapeHTML(value) { return String(value ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c])); }
function escapeAttr(value) { return escapeHTML(value).replace(/javascript:/gi, ''); }
function formatDate(value) { if (!value) return '—'; const d = new Date(value); if (isNaN(d)) return '—'; return `${d.getFullYear()}-${String(d.getMonth()+1).padStart(2,'0')}-${String(d.getDate()).padStart(2,'0')}`; }
function relativeTime(value) { if (!value) return '从未'; const diff = Date.now() - new Date(value); if (isNaN(diff)) return '从未'; const m = Math.floor(diff/60000); if (m < 1) return '刚刚'; if (m < 60) return `${m} 分钟前`; const h = Math.floor(m/60); if (h < 24) return `${h} 小时前`; return `${Math.floor(h/24)} 天前`; }

// ===== 仪表盘 =====
function showDashboard() {
  $('#auth-view').hidden = true; $('#auth-view').classList.add('hidden');
  $('#dashboard-view').hidden = false; $('#dashboard-view').classList.remove('hidden');
  loadDashboard();
}
function showSection(name) { $$('.content-section').forEach(s => { const a = s.id === `section-${name}`; s.hidden = !a; s.classList.toggle('hidden', !a); }); }
function showAuth() { $('#auth-view').hidden = false; $('#dashboard-view').hidden = true; $('#auth-view').classList.remove('hidden'); $('#dashboard-view').classList.add('hidden'); }

function applyThemeVars(theme) {
  if (!theme) return;
  const root = document.documentElement;
  root.style.setProperty('--accent', theme.primary || '#ff6b4a');
  root.style.setProperty('--radius', radiusPx(theme.radius));
  root.style.setProperty('--font-scale', fontScale(theme.font_scale));
  if (theme.mode === 'dark') document.body.classList.add('dark-mode'); else document.body.classList.remove('dark-mode');
}
function radiusPx(r) { return r === 'sharp' ? '6px' : r === 'soft' ? '26px' : '18px'; }
function fontScale(f) { return f === 'large' ? '1.12' : f === 'small' ? '0.9' : '1'; }

function renderProfile() {
  if (!state.user) return;
  const u = state.user;
  $('#profile-name').textContent = u.username;
  $('#profile-bio').textContent = u.bio || '还没有个人简介';
  $('#avatar').textContent = u.avatar_url ? '' : (u.username.slice(0,1) || 'O').toUpperCase();
  if (u.avatar_url) $('#avatar').style.background = `url(${u.avatar_url}) center/cover`;
  $('#public-link').href = `/u/${encodeURIComponent(u.username)}`;
  const f = $('#profile-form');
  f.avatar_url.value = u.avatar_url || ''; f.display_name.value = u.username; f.bio.value = u.bio || '';
  f.github.value = u.social?.github || ''; f.gitee.value = u.social?.gitee || '';
  f.website.value = u.social?.website || ''; f.linkedin.value = u.social?.linkedin || '';
  const t = $('#theme-form');
  ['page_title','template','page_summary','primary','mode','radius','font_scale','layout'].forEach(k => { if (t[k]) t[k].value = (u.theme || {})[k] ?? ''; });
  applyThemeVars(u.theme);
  // 徽标预览
  $('#badge-preview').src = `/badge/${encodeURIComponent(u.username)}.svg`;
  $('#badge-markdown').textContent = `![${u.username} 开源徽标](https://${location.host}/badge/${encodeURIComponent(u.username)}.svg)`;
}

async function loadDashboard() {
  try {
    const [user, projectData, stats, logs] = await Promise.all([api('profile'), api('repos'), api('stats'), api('sync-logs')]);
    state.user = user; state.projects = projectData.items || []; state.stats = stats;
    renderProfile(); renderStats(); renderProjects(); fillLanguageFilter(); renderSyncLogs(logs.items || []);
  } catch (error) { localStorage.removeItem('openfolio_token'); state.token = null; showAuth(); toast(error.message); }
}

function renderStats() {
  const s = state.stats || {};
  $('#stat-projects').textContent = s.project_count || 0;
  $('#stat-stars').textContent = s.total_stars || 0;
  $('#stat-forks').textContent = s.total_forks || 0;
  $('#stat-score').textContent = s.influence_score || 0;
  $('#popular-list').innerHTML = (s.popular || []).map((p, i) => `<div class="popular-item"><span class="rank">0${i+1}</span><strong>${escapeHTML(p.name)}</strong><small>★ ${p.stars} · ⑂ ${p.forks}</small></div>`).join('') || '<p class="muted">添加项目后，这里会出现你的热门作品。</p>';
  // 语言柱状图
  const languages = Object.entries(s.language_counts || {}).sort((a,b) => b[1]-a[1]);
  const max = languages[0]?.[1] || 1;
  $('#language-bars').innerHTML = languages.map(([name, count]) => `<div><div class="bar-meta"><span>${escapeHTML(name)}</span><b>${count}</b></div><div class="bar-track"><div class="bar-fill" style="width:${count/max*100}%"></div></div></div>`).join('') || '<p class="muted">暂无语言数据。</p>';
  // 状态环形图（内联 SVG，stroke-dasharray 技术，5 色分类色板 + 图例满足 relief 规则）
  $('#status-chart').innerHTML = renderStatusDonut(s.status_counts || {});
  // 标签词云
  $('#tag-cloud').innerHTML = renderTagCloud(s.tag_counts || {});
  // 活跃度
  $('#activity-chart').innerHTML = (s.activity || []).map(point => `<div class="activity-column" style="height:${Math.max(5, point.count * 14)}px" title="${point.date}：${point.count} 次活动"></div>`).join('') || '<p class="muted">暂无活跃度数据。</p>';
}

function renderStatusDonut(counts) {
  const entries = STATUS_ORDER.map((s, i) => [s, counts[s] || 0, i]).filter(([,c]) => c > 0);
  if (entries.length === 0) return '<p class="muted">暂无项目状态数据。</p>';
  const total = entries.reduce((a, [,c]) => a + c, 0);
  const r = 42, circ = 2 * Math.PI * r;
  let offset = 0;
  const segments = entries.map(([label, count, idx]) => {
    const frac = count / total;
    const seg = frac * circ;
    const color = STATUS_COLORS[idx];
    const dash = `${seg} ${circ - seg}`;
    const ring = `<circle cx="56" cy="56" r="${r}" fill="none" stroke="${color}" stroke-width="14" stroke-dasharray="${dash}" stroke-dashoffset="${-offset}" stroke-linecap="butt"/>`;
    offset += seg;
    return ring;
  }).join('');
  const legend = entries.map(([label, count, idx]) => `<li><span class="dot" style="background:${STATUS_COLORS[idx]}"></span>${escapeHTML(label)} <b>${count}</b></li>`).join('');
  return `<div class="donut-row"><svg viewBox="0 0 112 112" class="donut-svg" role="img" aria-label="状态分布"><circle cx="56" cy="56" r="42" fill="none" stroke="var(--line)" stroke-width="14"/>${segments}<text x="56" y="54" text-anchor="middle" class="donut-total">${total}</text><text x="56" y="68" text-anchor="middle" class="donut-label">项目</text></svg><ul class="donut-legend">${legend}</ul></div>`;
}

function renderTagCloud(counts) {
  const entries = Object.entries(counts || {}).sort((a,b) => b[1]-a[1]);
  if (entries.length === 0) return '<p class="muted">暂无标签数据。</p>';
  const max = entries[0][1] || 1;
  return entries.map(([tag, count]) => `<span class="tag-cloud-item" style="font-size:${12 + count * 2}px;opacity:${0.6 + 0.4 * count / max}">#${escapeHTML(tag)}</span>`).join('');
}

function renderSyncLogs(logs) {
  const list = $('#sync-log-list');
  if (!list) return;
  list.innerHTML = (logs || []).map(log => {
    const ok = log.status === 'success';
    return `<div class="sync-log-item"><span class="sync-status ${ok ? 'ok' : 'fail'}">${ok ? '✓' : '✕'}</span><div class="sync-meta"><strong>项目 ${escapeHTML(log.repository_id?.slice(0,12) || '-')}</strong><span>${escapeHTML(log.message || '')}</span></div><small>${relativeTime(log.created_at)}</small></div>`;
  }).join('') || '<p class="muted">还没有同步记录。同步一个项目试试。</p>';
}

function renderProjects() {
  const query = ($('#search-input')?.value || '').toLowerCase();
  const status = $('#status-filter')?.value || '';
  const language = $('#language-filter')?.value || '';
  const items = state.projects.filter(p => (!query || `${p.name} ${p.description}`.toLowerCase().includes(query)) && (!status || p.status === status) && (!language || p.language === language));
  $('#project-list').innerHTML = items.map(p => `<article class="project-card">
    ${p.cover_url ? `<div class="card-cover" style="background-image:url('${escapeAttr(p.cover_url)}')"></div>` : ''}
    <div class="project-top"><h3>${escapeHTML(p.name)}</h3>${p.is_pinned ? '<span class="pin-mark" title="置顶">✦</span>' : ''}</div>
    <p>${escapeHTML(p.description || '还没有项目描述。')}</p>
    <span class="status">${escapeHTML(p.status)}</span>
    <div class="project-tags">${(p.tags || []).map(t => `<span class="tag">#${escapeHTML(t)}</span>`).join('')}</div>
    <div class="project-meta"><span>${escapeHTML(p.language || '未指定')}</span><span>★ ${p.stars} · ⑂ ${p.forks}</span></div>
    <div class="project-synced">${p.last_synced_at ? `最近同步：${relativeTime(p.last_synced_at)}` : '尚未同步'}</div>
    <div class="card-actions">
      <a class="small-button" href="${escapeAttr(p.url)}" target="_blank" rel="noopener">仓库 ↗</a>
      <button class="small-button" data-detail="${p.id}">详情</button>
      <button class="small-button" data-pin="${p.id}">${p.is_pinned ? '取消置顶' : '置顶'}</button>
      <button class="small-button" data-order="up" data-id="${p.id}">↑</button>
      <button class="small-button" data-order="down" data-id="${p.id}">↓</button>
      <button class="small-button" data-sync="${p.id}">同步</button>
      <button class="small-button" data-edit="${p.id}">编辑</button>
      <button class="small-button danger" data-delete="${p.id}">删除</button>
    </div></article>`).join('') || '<div class="panel"><p class="muted">还没有项目。先添加一个，让这个空间开始生长。</p></div>';
  $$('[data-edit]').forEach(n => n.onclick = () => openProject(n.dataset.edit));
  $$('[data-delete]').forEach(n => n.onclick = () => deleteProject(n.dataset.delete));
  $$('[data-sync]').forEach(n => n.onclick = () => syncProject(n.dataset.sync));
  $$('[data-pin]').forEach(n => n.onclick = () => pinProject(n.dataset.pin));
  $$('[data-detail]').forEach(n => n.onclick = () => openDetailFromState(n.dataset.detail));
  $$('[data-order]').forEach(n => n.onclick = () => moveProject(n.dataset.id, n.dataset.order));
}

function fillLanguageFilter() {
  const langs = [...new Set(state.projects.map(p => p.language).filter(Boolean))].sort();
  $('#language-filter').innerHTML = '<option value="">全部语言</option>' + langs.map(l => `<option>${escapeHTML(l)}</option>`).join('');
}

// ===== 项目对话框（含截图/版本） =====
function screenshotRow(s = {}) {
  const id = `shot_${Math.random().toString(36).slice(2,9)}`;
  return `<div class="repeat-row" data-row="${id}">
    <input class="shot-url" placeholder="截图地址" value="${escapeAttr(s.url || '')}">
    <input class="shot-caption" placeholder="说明（可选）" value="${escapeAttr(s.caption || '')}">
    <button type="button" class="small-button danger" data-remove>移除</button>
  </div>`;
}
function versionRow(v = {}) {
  const id = `ver_${Math.random().toString(36).slice(2,9)}`;
  const date = v.released_at ? formatDate(v.released_at) : '';
  return `<div class="repeat-row" data-row="${id}">
    <input class="ver-version" placeholder="版本号 如 v1.2.0" value="${escapeAttr(v.version || '')}">
    <input class="ver-date" type="date" value="${date}">
    <input class="ver-changelog" placeholder="变更日志" value="${escapeAttr(v.change_log || '')}">
    <button type="button" class="small-button danger" data-remove>移除</button>
  </div>`;
}

function openProject(id = '') {
  state.editing = state.projects.find(p => p.id === id) || null;
  const form = $('#project-form'); form.reset();
  form.id.value = state.editing?.id || '';
  $('#dialog-title').textContent = state.editing ? '编辑项目' : '添加项目';
  $('#screenshots-list').innerHTML = '';
  $('#versions-list').innerHTML = '';
  if (state.editing) {
    const p = state.editing;
    ['name','language','url','description','status','deploy_url','demo_url','cover_url','intro','quick_start'].forEach(k => form[k].value = p[k] || '');
    form.tags_text.value = (p.tags || []).join(', ');
    form.is_pinned.checked = !!p.is_pinned;
    (p.screenshots || []).forEach(s => $('#screenshots-list').insertAdjacentHTML('beforeend', screenshotRow(s)));
    (p.versions || []).forEach(v => $('#versions-list').insertAdjacentHTML('beforeend', versionRow(v)));
  }
  $('#project-dialog').showModal();
}

async function saveProject(event) {
  event.preventDefault();
  const form = event.target;
  const data = Object.fromEntries(new FormData(form));
  delete data.id;
  data.tags = (data.tags_text || '').split(',').map(v => v.trim()).filter(Boolean);
  delete data.tags_text;
  data.is_pinned = form.is_pinned.checked;
  // 收集截图
  data.screenshots = $$('#screenshots-list .repeat-row').map(row => ({
    url: row.querySelector('.shot-url').value.trim(),
    caption: row.querySelector('.shot-caption').value.trim(),
  })).filter(s => s.url);
  // 收集版本
  data.versions = $$('#versions-list .repeat-row').map(row => {
    const d = row.querySelector('.ver-date').value;
    return {
      version: row.querySelector('.ver-version').value.trim(),
      change_log: row.querySelector('.ver-changelog').value.trim(),
      released_at: d ? new Date(d).toISOString() : null,
    };
  }).filter(v => v.version);
  try {
    const result = await api(state.editing ? `repos/${state.editing.id}` : 'repos', {method: state.editing ? 'PUT' : 'POST', body: JSON.stringify(data)});
    if (state.editing) state.projects = state.projects.map(p => p.id === result.id ? result : p); else state.projects.unshift(result);
    $('#project-dialog').close(); renderProjects(); fillLanguageFilter(); toast('项目已保存');
    const stats = await api('stats'); state.stats = stats; renderStats();
  } catch (error) { toast(error.message); }
}

async function deleteProject(id) { if (!confirm('确定删除这个项目吗？')) return; try { await api(`repos/${id}`, {method:'DELETE'}); state.projects = state.projects.filter(p => p.id !== id); renderProjects(); fillLanguageFilter(); toast('项目已删除'); } catch (e) { toast(e.message); } }
async function syncProject(id) { try { const r = await api(`repos/${id}/sync`, {method:'POST'}); state.projects = state.projects.map(p => p.id === id ? r : p); renderProjects(); const stats = await api('stats'); state.stats = stats; renderStats(); toast('GitHub 数据已同步'); } catch (e) { toast(`同步失败：${e.message}`); } }
async function pinProject(id) { try { const r = await api(`repos/${id}/pin`, {method:'POST'}); state.projects = state.projects.map(p => p.id === id ? r : p); renderProjects(); toast(r.is_pinned ? '已置顶' : '已取消置顶'); } catch (e) { toast(e.message); } }
async function moveProject(id, dir) { try { await api(`repos/${id}/order`, {method:'POST', body: JSON.stringify({direction: dir})}); state.projects = (await api('repos')).items || []; renderProjects(); toast(dir === 'up' ? '已上移' : '已下移'); } catch (e) { toast(e.message); } }

// ===== 详情 modal =====
function openDetailFromState(projectID) {
  const project = state.projects.find(p => p.id === projectID);
  if (project) openDetail(project);
}
function openDetail(p) {
  const dialog = $('#detail-dialog');
  if (!dialog) return;
  const shots = (p.screenshots || []).map(s => `<figure class="screenshot-item"><img src="${escapeAttr(s.url)}" alt="${escapeAttr(s.caption)}" loading="lazy">${s.caption ? `<figcaption>${escapeHTML(s.caption)}</figcaption>` : ''}</figure>`).join('');
  const versions = (p.versions || []).map(v => `<tr><td>${escapeHTML(v.version)}</td><td>${formatDate(v.released_at)}</td><td>${escapeHTML(v.change_log)}</td></tr>`).join('');
  dialog.innerHTML = `<article class="detail-card">
    <div class="dialog-heading"><div><p class="eyebrow">PROJECT DETAIL</p><h2>${escapeHTML(p.name)}</h2></div><button type="button" class="close-button" id="close-detail">×</button></div>
    <div class="detail-badges"><span class="status">${escapeHTML(p.status)}</span>${p.language ? `<span class="badge-chip">${escapeHTML(p.language)}</span>` : ''}<span class="badge-chip">★ ${p.stars} · ⑂ ${p.forks}</span></div>
    ${p.cover_url ? `<div class="card-cover detail-cover" style="background-image:url('${escapeAttr(p.cover_url)}')"></div>` : ''}
    ${p.description ? `<p class="detail-description">${escapeHTML(p.description)}</p>` : ''}
    ${p.intro ? `<div class="detail-section"><h3>项目介绍</h3><div class="detail-text">${escapeHTML(p.intro)}</div></div>` : ''}
    ${p.quick_start ? `<div class="detail-section"><h3>快速开始</h3><pre class="detail-code">${escapeHTML(p.quick_start)}</pre></div>` : ''}
    ${shots ? `<div class="detail-section"><h3>项目截图</h3><div class="screenshot-gallery">${shots}</div></div>` : ''}
    ${versions ? `<div class="detail-section"><h3>版本历史</h3><table class="version-table"><thead><tr><th>版本</th><th>发布时间</th><th>变更日志</th></tr></thead><tbody>${versions}</tbody></table></div>` : ''}
    <div class="detail-tags">${(p.tags || []).map(t => `<span class="tag">#${escapeHTML(t)}</span>`).join('')}</div>
    <div class="form-footer">
      <a class="button ghost" href="${escapeAttr(p.url)}" target="_blank" rel="noopener">仓库 ↗</a>
      ${p.deploy_url ? `<a class="button primary" href="${escapeAttr(p.deploy_url)}" target="_blank" rel="noopener">部署 ↗</a>` : ''}
      ${p.demo_url ? `<a class="button ghost" href="${escapeAttr(p.demo_url)}" target="_blank" rel="noopener">示例 ↗</a>` : ''}
    </div>
  </article>`;
  dialog.showModal();
  $('#close-detail').onclick = () => dialog.close();
}

// ===== 公开页 hydrate（SSR 权威，仅绑交互） =====
function hydratePublicPage(data) {
  state.isPublic = true; state.pageData = data;
  applyThemeVars(data.theme);
  // 暗色跟随主题或本地偏好
  if (data.theme?.mode === 'dark') document.body.classList.add('mode-dark','dark-mode');
  // 详情按钮
  $$('[data-detail]').forEach(n => n.onclick = () => {
    const proj = (data.projects || []).find(p => p.id === n.dataset.detail || p.ID === n.dataset.detail);
    if (proj) openDetail(proj);
  });
  // 分享按钮
  const share = $('#share-button');
  if (share) share.onclick = () => openSharePopover(data.user.username);
}

function openSharePopover(username) {
  const pop = $('#share-popover');
  if (!pop) return;
  const link = `${location.origin}/u/${encodeURIComponent(username)}`;
  const badge = `![${username} 开源徽标](${location.origin}/badge/${encodeURIComponent(username)}.svg)`;
  const embed = `<iframe src="${link}" width="100%" height="600" frameborder="0"></iframe>`;
  $('#share-link').value = link; $('#share-badge').value = badge; $('#share-embed').value = embed;
  pop.hidden = false; pop.classList.remove('hidden');
  pop.classList.toggle('open', true);
  $('#copy-share-link').onclick = () => { navigator.clipboard?.writeText(link); toast('链接已复制'); };
  $('#copy-share-badge').onclick = () => { navigator.clipboard?.writeText(badge); toast('徽标 Markdown 已复制'); };
  $('#copy-share-embed').onclick = () => { navigator.clipboard?.writeText(embed); toast('嵌入代码已复制'); };
  $('#native-share').onclick = () => { if (navigator.share) navigator.share({title: username + ' 开源空间', url: link}); else toast('当前环境不支持系统分享'); };
}

// ===== 事件绑定 =====
function bindDashboardEvents() {
  $('#auth-form').addEventListener('submit', async event => {
    event.preventDefault(); const f = event.target; const values = Object.fromEntries(new FormData(f));
    const register = state.authMode === 'register';
    try {
      const result = await api(register ? 'auth/register' : 'auth/login', {method:'POST', body: JSON.stringify(register ? values : {identifier: values.identifier, password: values.password})});
      state.token = result.token; localStorage.setItem('openfolio_token', state.token); state.user = result.user; showDashboard();
    } catch (e) { toast(e.message); }
  });
  $('#toggle-auth').onclick = () => {
    const register = state.authMode !== 'register';
    state.authMode = register ? 'register' : 'login';
    $('#username-field').classList.toggle('hidden', !register);
    $('#email-field').classList.toggle('hidden', !register);
    $('#auth-form [name="identifier"]').parentElement.classList.toggle('hidden', register);
    $('#auth-form [name="username"]').required = register;
    $('#auth-form [name="email"]').required = register;
    $('#auth-form [name="identifier"]').required = !register;
    $('#auth-title').textContent = register ? '建立你的空间' : '欢迎回来';
    $('#auth-subtitle').textContent = register ? '三十秒，开始整理你的开源作品' : '登录后继续整理你的开源空间';
    $('#auth-submit').textContent = register ? '创建账号' : '登录';
    $('#toggle-auth').textContent = register ? '已有账号？返回登录' : '还没有账号？立即注册';
  };
  $('#forgot-password').onclick = () => { $('#auth-form').classList.add('hidden'); $('#reset-request-form').hidden = false; $('#reset-request-form').classList.remove('hidden'); };
  $('#cancel-reset-request').onclick = () => { $('#reset-request-form').classList.add('hidden'); $('#reset-request-form').hidden = true; $('#auth-form').classList.remove('hidden'); };
  $('#reset-request-form').addEventListener('submit', async e => {
    e.preventDefault(); const f = e.target; const v = Object.fromEntries(new FormData(f));
    try { const r = await api('auth/password/reset/request', {method:'POST', body: JSON.stringify({email: v.email})}); if (r.token) { $('#reset-form [name="token"]').value = r.token; $('#reset-request-form').classList.add('hidden'); $('#reset-request-form').hidden = true; $('#reset-form').hidden = false; $('#reset-form').classList.remove('hidden'); toast('已生成重置 token（开发模式）'); } else { toast('若邮箱存在，重置链接已生成'); } } catch (er) { toast(er.message); }
  });
  $('#cancel-reset').onclick = () => { $('#reset-form').classList.add('hidden'); $('#reset-form').hidden = true; $('#auth-form').classList.remove('hidden'); };
  $('#reset-form').addEventListener('submit', async e => {
    e.preventDefault(); const f = e.target; const v = Object.fromEntries(new FormData(f));
    try { const r = await api('auth/password/reset', {method:'POST', body: JSON.stringify(v)}); localStorage.setItem('openfolio_token', r.token); state.token = r.token; state.user = r.user; showDashboard(); toast('密码已重置'); } catch (er) { toast(er.message); }
  });

  $('#logout-button').onclick = () => { localStorage.removeItem('openfolio_token'); state.token = null; showAuth(); };
  $$('.nav-item').forEach(b => b.onclick = () => { $$('.nav-item').forEach(i => i.classList.remove('active')); b.classList.add('active'); showSection(b.dataset.section); });
  $$('[data-action="new-project"]').forEach(b => b.onclick = () => openProject());
  $('#close-dialog').onclick = () => $('#project-dialog').close();
  $('#cancel-dialog').onclick = () => $('#project-dialog').close();
  $('#project-form').addEventListener('submit', saveProject);
  $('#add-screenshot').onclick = () => $('#screenshots-list').insertAdjacentHTML('beforeend', screenshotRow());
  $('#add-version').onclick = () => $('#versions-list').insertAdjacentHTML('beforeend', versionRow());
  $$('.repeat-list').forEach(list => {
    list.addEventListener('click', e => { if (e.target.matches('[data-remove]')) e.target.closest('.repeat-row').remove(); });
  });
  ['search-input','status-filter','language-filter'].forEach(id => $(`#${id}`).addEventListener('input', renderProjects));
  $('#import-github').onclick = async () => { const u = prompt('输入 GitHub 用户名'); if (!u) return; try { const r = await api('repos/github/import', {method:'POST', body: JSON.stringify({username: u})}); state.projects = [...(r.items||[]), ...state.projects]; renderProjects(); fillLanguageFilter(); toast(`已导入 ${r.total} 个项目`); } catch (e) { toast(`导入失败：${e.message}`); } };
  $('#import-gitee').onclick = async () => { const u = prompt('输入 Gitee 用户名'); if (!u) return; try { const r = await api('repos/gitee/import', {method:'POST', body: JSON.stringify({username: u})}); state.projects = [...(r.items||[]), ...state.projects]; renderProjects(); fillLanguageFilter(); toast(`已导入 ${r.total} 个项目`); } catch (e) { toast(`导入失败：${e.message}`); } };
  $('#profile-form').addEventListener('submit', async e => { e.preventDefault(); const f = e.target; try { state.user = await api('profile', {method:'PUT', body: JSON.stringify({bio:f.bio.value, avatar_url:f.avatar_url.value, social:{github:f.github.value,gitee:f.gitee.value,website:f.website.value,linkedin:f.linkedin.value},theme:state.user.theme})}); renderProfile(); toast('个人资料已更新'); } catch (e) { toast(e.message); } });
  $('#password-form').addEventListener('submit', async e => { e.preventDefault(); const f = e.target; try { await api('profile/password', {method:'POST', body: JSON.stringify({current_password:f.current_password.value, new_password:f.new_password.value})}); f.reset(); toast('密码已更新'); } catch (e) { toast(e.message); } });
  $('#theme-form').addEventListener('submit', async e => { e.preventDefault(); const f = e.target; const theme = Object.fromEntries(new FormData(f)); try { state.user = await api('profile', {method:'PUT', body: JSON.stringify({bio:state.user.bio,avatar_url:state.user.avatar_url,social:state.user.social,theme})}); renderProfile(); applyThemeVars(theme); toast('展示设置已保存'); } catch (e) { toast(e.message); } });
  $('#theme-toggle').onclick = () => { document.body.classList.toggle('dark-mode'); localStorage.setItem('openfolio_dark', document.body.classList.contains('dark-mode') ? '1' : '0'); };
  // 分享 popover
  const shareBtn = $('#share-button');
  if (shareBtn) shareBtn.onclick = () => openSharePopover(state.user?.username);
  $('#copy-badge')?.addEventListener('click', () => { navigator.clipboard?.writeText($('#badge-markdown').textContent); toast('徽标 Markdown 已复制'); });
  // 点击 popover 外关闭
  document.addEventListener('click', e => { const pop = $('#share-popover'); if (pop && !pop.classList.contains('hidden') && !pop.contains(e.target) && e.target.id !== 'share-button') { pop.classList.add('hidden'); pop.hidden = true; pop.classList.remove('open'); } });
  if (localStorage.getItem('openfolio_dark') === '1') document.body.classList.add('dark-mode');
}

// ===== 启动：区分仪表盘 / 公开页 SSR hydrate =====
function start() {
  // 公开页 SSR：从 #page-data island hydrate
  const island = document.getElementById('page-data');
  if (island) {
    try {
      const data = JSON.parse(island.textContent);
      hydratePublicPage(data);
    } catch (e) { console.error('hydrate failed', e); }
    return;
  }
  // 仪表盘
  bindDashboardEvents();
  if (state.token) showDashboard(); else showAuth();
}

start();
