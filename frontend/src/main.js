import './style.css';
import logo from './assets/logo.png';
import {EventsOn, BrowserOpenURL} from '../wailsjs/runtime/runtime';
import {
  Sections, State, StartScan, Ignore, Unignore, ExportReport, Reveal, OpenFullDiskAccess, FinishOnboarding, HasFullDiskAccess,
} from '../wailsjs/go/main/App';

const app = document.getElementById('app');
if (/Mac/.test(navigator.platform)) document.body.classList.add('mac');

const esc = (s) => String(s ?? '').replace(/[&<>"]/g, (c) => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;'}[c]));
const RANK = {high: 3, medium: 2, low: 1, info: 0};
const icon = {
  shield: '<svg viewBox="0 0 24 24"><path d="M12 3 5 6v5c0 5 3 8 7 10 4-2 7-5 7-10V6z"/><path d="m9 12 2 2 4-4"/></svg>',
  alert: '<svg viewBox="0 0 24 24"><path d="M12 4 2.5 20h19z"/><path d="M12 10v4M12 17.5v.01"/></svg>',
  play: '<svg viewBox="0 0 24 24"><path d="M7 5v14l12-7z"/></svg>',
  export: '<svg viewBox="0 0 24 24"><path d="M12 15V4M8 8l4-4 4 4M5 14v5h14v-5"/></svg>',
};

const S = {
  sections: [],          // [{id,title,description,needsAdmin}]
  results: {},           // id -> Section result
  view: 'overview',
  scanning: false,
  admin: false,
  usedAdmin: false,
  showInfo: true,
  showIgnored: false,
  ignored: new Set(),
  previous: new Set(),
  hasPrevious: false,
  lastScan: 0,
  scanned: false,
  warning: '',
  welcome: null,         // {step} while the guide is showing
  fda: false,
  meta: {host: '', os: '', version: ''},
};

let toastTimer;
function toast(msg) {
  document.querySelector('.toast')?.remove();
  const t = document.createElement('div');
  t.className = 'toast';
  t.textContent = msg;
  document.body.append(t);
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.remove(), 2600);
}

// ---------- data helpers ----------
const visible = (res) => (res?.findings ?? []).filter((f) => !S.ignored.has(f.id));
const worst = (fs) => fs.reduce((w, f) => (RANK[f.severity] > RANK[w] ? f.severity : w), 'info');
const countSev = (sev) => Object.values(S.results).reduce((n, r) => n + visible(r).filter((f) => f.severity === sev).length, 0);
const isNew = (f) => S.hasPrevious && f.severity !== 'info' && !S.previous.has(f.id);

function sectionDot(sec) {
  const r = S.results[sec.id];
  if (!r) return S.scanning ? 'pending' : '';
  if (r.skipped) return 'skip';
  const w = worst(visible(r));
  return w === 'info' ? 'ok' : w;
}

// ---------- rendering ----------
function render() {
  if (S.welcome) return renderWelcome();
  const keepScroll = document.querySelector('.body')?.scrollTop ?? 0;
  app.innerHTML = `
    <div class="shell">
      <aside class="side">
        <div class="brand drag"><img src="${logo}" alt="" /><div><b>Mohtaat</b><small>Read-only Mac audit</small></div></div>
        <nav class="nav no-drag">${navHTML()}</nav>
        <div class="foot"><button class="lnk" id="guide">How Mohtaat works</button><br>Nothing is changed and nothing leaves this Mac.<br><button class="lnk" id="about">About</button> · macOS ${esc(S.meta.os)} · ${esc(S.meta.version)}</div>
      </aside>
      <main class="main">
        <header class="top drag">${headerHTML()}</header>
        <div class="body">${S.view === 'overview' ? overviewHTML() : sectionHTML(S.view)}</div>
      </main>
    </div>`;
  document.querySelector('.body').scrollTop = keepScroll;
  bind();
}

function navHTML() {
  const item = (id, label, dot, count) => `
    <button data-view="${id}" class="${S.view === id ? 'active' : ''}">
      <span class="dot ${dot}"></span><span class="name">${esc(label)}</span>${count ? `<span class="count">${count}</span>` : ''}
    </button>`;
  let h = item('overview', 'Overview', S.scanned ? verdict().cls : '', '');
  h += '<h6>Checks</h6>';
  for (const sec of S.sections) {
    const r = S.results[sec.id];
    const n = r ? visible(r).filter((f) => f.severity !== 'info').length : 0;
    h += item(sec.id, sec.title, sectionDot(sec), n || '');
  }
  return h;
}

function headerHTML() {
  const sec = S.sections.find((s) => s.id === S.view);
  const title = sec ? sec.title : 'Overview';
  const sub = S.scanning ? 'Scanning…' : S.lastScan ? 'Last scan ' + new Date(S.lastScan * 1000).toLocaleString() : 'Not scanned yet';
  return `
    <h1>${esc(title)}<span class="sub">${esc(sub)}</span></h1>
    <label class="check no-drag" title="Shows the standard macOS password prompt once. Needed for all-user network view, background items, profiles, root cron and system privacy permissions.">
      <input type="checkbox" id="admin" ${S.admin ? 'checked' : ''} ${S.scanning ? 'disabled' : ''}/> Include admin checks
    </label>
    <button class="btn no-drag" id="export" ${S.scanned && !S.scanning ? '' : 'disabled'}>${icon.export} Export</button>
    <button class="btn primary no-drag" id="scan" ${S.scanning ? 'disabled' : ''}>${icon.play} ${S.scanning ? 'Scanning…' : S.scanned ? 'Scan again' : 'Run audit'}</button>`;
}

function verdict() {
  const h = countSev('high'), m = countSev('medium'), l = countSev('low');
  if (h) return {cls: 'high', title: `${h} high-risk ${h === 1 ? 'item' : 'items'} to review`, text: 'These deserve attention first. They may be harmless, but nothing legitimate usually looks like this.'};
  if (m) return {cls: 'medium', title: `${m} ${m === 1 ? 'item needs' : 'items need'} a look`, text: 'Nothing is clearly malicious, but these are the kinds of things malware uses. Check that you recognise each one.'};
  if (l) return {cls: 'low', title: 'Nothing alarming found', text: `${l} minor ${l === 1 ? 'note' : 'notes'} for awareness.`};
  return {cls: 'ok', title: 'Looks clean', text: 'No suspicious items found by these checks.'};
}

function overviewHTML() {
  if (!S.scanned && !S.scanning) {
    return `<div class="empty"><img src="${logo}" alt="" />
      <h2>Check this Mac for signs of compromise</h2>
      <p>Mohtaat looks at network connections, unsigned or oddly-placed programs, login and launch items, profiles, proxy and DNS tampering, SSH keys, shell startup files, privacy permissions and core security settings.</p>
      <p style="margin-top:10px">It only reads. It changes nothing and sends nothing over the network.</p>
      <button class="btn primary" id="scan2">${icon.play} Run audit</button></div>`;
  }
  const v = verdict();
  const done = Object.keys(S.results).length, total = S.sections.length;
  let h = '';
  if (S.warning) h += `<div class="warn">${esc(S.warning)}</div>`;
  h += `<div class="hero ${S.scanning ? 'low' : v.cls}"><div class="badge">${v.cls === 'ok' && !S.scanning ? icon.shield : icon.alert}</div>
    <div><h2>${S.scanning ? `Scanning… ${done} of ${total} checks done` : esc(v.title)}</h2><p>${S.scanning ? 'Results appear as each check finishes.' : esc(v.text)}</p></div></div>
    <div class="tiles">
      <div class="tile high"><b>${countSev('high')}</b><span>High</span></div>
      <div class="tile medium"><b>${countSev('medium')}</b><span>Medium</span></div>
      <div class="tile low"><b>${countSev('low')}</b><span>Low</span></div>
      <div class="tile"><b>${countSev('info')}</b><span>Informational</span></div>
    </div>`;

  const all = [];
  for (const sec of S.sections) for (const f of visible(S.results[sec.id])) if (f.severity !== 'info') all.push({sec, f});
  all.sort((a, b) => RANK[b.f.severity] - RANK[a.f.severity]);
  if (all.length) {
    h += '<div class="h">Needs attention</div>';
    h += all.slice(0, 12).map(({sec, f}) => findingHTML(f, sec.id, true)).join('');
    if (all.length > 12) h += `<p class="desc">…and ${all.length - 12} more in the sections on the left.</p>`;
  }
  const skipped = S.sections.filter((s) => S.results[s.id]?.skipped);
  const partial = S.sections.filter((s) => S.results[s.id]?.partial);
  if (S.scanned && !S.scanning && (skipped.length || partial.length)) {
    h += `<div class="note">${skipped.length ? `${skipped.length} ${skipped.length === 1 ? 'check was' : 'checks were'} skipped` : ''}${skipped.length && partial.length ? ' and ' : ''}${partial.length ? `${partial.length} ran with partial coverage` : ''}
      because admin rights were not used. Tick <b>Include admin checks</b> and scan again for the full picture.</div>`;
  }
  if (S.results.privacy?.error) {
    h += `<div class="note">${esc(S.results.privacy.error)} <button id="fda">Open Full Disk Access settings</button></div>`;
  }
  return h;
}

// Detail lines: "! warning", "~ hint", "Label: value", "Heading:" followed by "- item" chips.
function detailHTML(detail, sev) {
  const lines = (detail || '').split('\n').map((l) => l.trimEnd()).filter(Boolean);
  let h = '', chips = [];
  const flush = () => {
    if (chips.length) h += `<div class="chips">${chips.map((c) => `<code>${esc(c)}</code>`).join('')}</div>`;
    chips = [];
  };
  for (const l of lines) {
    if (l.startsWith('- ')) {chips.push(l.slice(2)); continue;}
    flush();
    if (l.startsWith('! ')) h += `<div class="warnline ${sev}"><i></i>${esc(l.slice(2))}</div>`;
    else if (l.startsWith('~ ')) h += `<div class="hint">${esc(l.slice(2))}</div>`;
    else if (/^[^:]{1,22}:$/.test(l)) h += `<div class="kv"><span class="k">${esc(l.slice(0, -1))}</span></div>`;
    else {
      const m = l.match(/^([A-Za-z][A-Za-z ]{0,21}): (.+)$/);
      if (m) h += `<div class="kv"><span class="k">${esc(m[1])}</span><span class="v">${esc(m[2])}</span></div>`;
      else h += `<div class="plain">${esc(l)}</div>`;
    }
  }
  flush();
  return h;
}

function findingHTML(f, secId, showSec) {
  const ig = S.ignored.has(f.id);
  const secName = showSec ? S.sections.find((s) => s.id === secId)?.title : '';
  return `<div class="f ${f.severity} ${ig ? 'ignored' : ''}">
    <div class="row"><span class="sev ${f.severity}" title="${f.severity}"></span>
      <span class="t">${esc(f.title)}</span>
      ${isNew(f) ? '<span class="tag new">new</span>' : ''}
      ${secName ? `<span class="tag">${esc(secName)}</span>` : ''}
      <span class="lvl ${f.severity}">${f.severity}</span></div>
    ${f.detail ? `<div class="detail">${detailHTML(f.detail, f.severity)}</div>` : ''}
    <div class="acts no-drag">
      ${f.path ? `<button class="lnk" data-reveal="${esc(f.path)}">Show in Finder</button>` : ''}
      ${f.severity !== 'info' || ig ? `<button class="lnk" data-${ig ? 'unignore' : 'ignore'}="${esc(f.id)}">${ig ? 'Stop ignoring' : 'Mark as reviewed'}</button>` : ''}
    </div></div>`;
}

function sectionHTML(id) {
  const sec = S.sections.find((s) => s.id === id);
  const r = S.results[id];
  let h = `<p class="desc">${esc(sec.description)}</p>`;
  if (!r) return h + (S.scanning ? '<p class="desc">Checking…</p>' : '<p class="desc">Run an audit to see results.</p>');
  if (r.skipped) return h + `<div class="warn">${esc(r.skipped)} Tick <b>Include admin checks</b> and scan again.</div>`;
  if (r.partial) h += '<div class="warn">Partial results: this check can see more with admin rights. Tick <b>Include admin checks</b> and scan again.</div>';
  if (r.error) h += `<div class="warn">${esc(r.error)}</div>`;
  const all = (r.findings ?? []).slice().sort((a, b) => RANK[b.severity] - RANK[a.severity]);
  const shown = all.filter((f) => (S.showIgnored || !S.ignored.has(f.id)) && (S.showInfo || f.severity !== 'info'));
  h += `<div class="filters"><label class="check"><input type="checkbox" id="showinfo" ${S.showInfo ? 'checked' : ''}/> Show informational</label>
        <label class="check"><input type="checkbox" id="showign" ${S.showIgnored ? 'checked' : ''}/> Show reviewed</label></div>`;
  h += shown.length
    ? shown.map((f) => findingHTML(f, id, false)).join('')
    : `<div class="clean">${icon.shield} Nothing to report here.</div>`;
  if (r.raw) h += `<details class="raw"><summary>Raw output</summary><pre>${esc(r.raw)}</pre></details>`;
  return h;
}

function bind() {
  const $ = (s) => document.querySelector(s);
  document.querySelectorAll('[data-view]').forEach((b) => b.onclick = () => {S.view = b.dataset.view; render();});
  const scan = () => startScan();
  if ($('#scan')) $('#scan').onclick = scan;
  if ($('#scan2')) $('#scan2').onclick = scan;
  if ($('#admin')) $('#admin').onchange = (e) => {S.admin = e.target.checked;};
  if ($('#guide')) $('#guide').onclick = () => openWelcome();
  if ($('#about')) $('#about').onclick = () => openAbout();
  if ($('#fda')) $('#fda').onclick = () => OpenFullDiskAccess();
  if ($('#showinfo')) $('#showinfo').onchange = (e) => {S.showInfo = e.target.checked; render();};
  if ($('#showign')) $('#showign').onchange = (e) => {S.showIgnored = e.target.checked; render();};
  if ($('#export')) $('#export').onclick = async () => {
    try {
      const p = await ExportReport();
      if (p) toast('Report saved');
    } catch (e) {toast(String(e));}
  };
  document.querySelectorAll('[data-reveal]').forEach((b) => b.onclick = () => Reveal(b.dataset.reveal).catch((e) => toast(String(e))));
  document.querySelectorAll('[data-ignore]').forEach((b) => b.onclick = async () => {
    await Ignore(b.dataset.ignore); S.ignored.add(b.dataset.ignore); render();
  });
  document.querySelectorAll('[data-unignore]').forEach((b) => b.onclick = async () => {
    await Unignore(b.dataset.unignore); S.ignored.delete(b.dataset.unignore); render();
  });
}


// ---------- About ----------
const DATUMBRAIN_URL = 'https://datumbrain.com';

function openAbout() {
  const el = document.createElement('div');
  el.className = 'about-back';
  el.innerHTML = `
    <div class="about" role="dialog" aria-label="About Mohtaat">
      <img src="${logo}" alt="" />
      <h2>Mohtaat</h2>
      <div class="ver">Version ${esc(S.meta.version)}</div>
      <p>Read-only macOS security audit. Changes nothing, sends nothing.</p>
      <p class="by">Powered by <button class="lnk" data-url="${DATUMBRAIN_URL}">Datum Brain</button><br>Product developer: <button class="lnk" data-url="${DATUMBRAIN_URL}">datumbrain.com</button></p>
      <button class="btn" id="about-close">Close</button>
    </div>`;
  const close = () => el.remove();
  el.onclick = (e) => {if (e.target === el) close();};
  el.querySelector('#about-close').onclick = close;
  el.querySelectorAll('[data-url]').forEach((b) => b.onclick = () => BrowserOpenURL(b.dataset.url));
  document.body.appendChild(el);
}

// ---------- Welcome guide ----------
const tick = '<svg viewBox="0 0 24 24"><path d="m5 12 4.5 4.5L19 7"/></svg>';
const cross = '<svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6 6 18"/></svg>';

async function openWelcome() {
  S.welcome = {step: 0};
  S.fda = await HasFullDiskAccess();
  render();
}

function welcomeHTML() {
  const step = S.welcome.step;
  if (step === 0) return `
    <div class="w-hero">
      <div class="radar"><span></span><span></span><span></span><img class="core" src="${logo}" alt="" /></div>
      <h1>Know what's running<br>on your Mac.</h1>
      <p class="lead"><b>Mohtaat</b> means <i>cautious</i>. In under a minute it inspects the places malware hides, and tells you in plain words what looks off.</p>
      <div class="vows">
        <div><b>Read-only</b><span>Changes nothing, ever</span></div>
        <div><b>Offline</b><span>Nothing leaves this Mac</span></div>
        <div><b>No telemetry</b><span>No accounts, no tracking</span></div>
      </div>
    </div>`;
  if (step === 1) return `
    <div class="w-page">
      <h2>What it asks for</h2>
      <p class="lead">Two optional permissions. The scan works without them, but sees less.</p>
      <div class="perm">
        <div class="pi"><svg viewBox="0 0 24 24"><rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/></svg></div>
        <div class="pb"><b>Administrator password <span class="st opt">Optional · asked per scan</span></b>
          <p>Tick <i>Include admin checks</i> and macOS shows its own password dialog once. Mohtaat never sees your password.</p>
          <p class="unl">Unlocks: all-user network view · login &amp; background items · configuration profiles · root cron · system privacy grants</p></div>
      </div>
      <div class="perm">
        <div class="pi"><svg viewBox="0 0 24 24"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg></div>
        <div class="pb"><b>Full Disk Access <span class="st ${S.fda ? 'on' : 'opt'}">${S.fda ? 'Granted' : 'Not granted'}</span></b>
          <p>Lets Mohtaat read the privacy database to list which apps can record your screen or watch your keyboard.</p>
          <p class="unl"><button class="lnk" id="w-fda">Open Full Disk Access settings</button> · <button class="lnk" id="w-recheck">Check again</button></p></div>
      </div>
      <div class="perm">
        <div class="pi none"><svg viewBox="0 0 24 24"><path d="M12 3 5 6v5c0 5 3 8 7 10 4-2 7-5 7-10V6z"/></svg></div>
        <div class="pb"><b>Nothing else <span class="st on">Guaranteed</span></b>
          <p>No network access, no files modified, no processes touched. Every command is a fixed, read-only inspection. See <i>docs/checks.md</i> for the full list.</p></div>
      </div>
    </div>`;
  return `
    <div class="w-page">
      <h2>Do and don't</h2>
      <p class="lead">A finding is a question, not a verdict.</p>
      <div class="dd">
        <div class="do"><h3>${tick} Do</h3><ul>
          <li>Start with <b>high</b> findings, then <b>medium</b>.</li>
          <li>Ask <i>"do I recognise this?"</i> If yes, press <b>Mark as reviewed</b>.</li>
          <li>Scan again after installing software or if the Mac feels off. <b>New</b> badges show what changed.</li>
          <li>Export a report before asking someone for help.</li>
          <li>Include admin checks for the full picture.</li></ul></div>
        <div class="dont"><h3>${cross} Don't</h3><ul>
          <li>Panic over low or informational items. They are context.</li>
          <li>Delete something only because it's flagged. Search its name first.</li>
          <li>Touch anything signed by Apple, or under <code>/System</code>.</li>
          <li>Read "clean" as "safe". This is triage, not antivirus.</li>
          <li>Grant permissions to apps you don't recognise.</li></ul></div>
      </div>
    </div>`;
}

function renderWelcome() {
  const step = S.welcome.step, last = step === 2;
  app.innerHTML = `
    <div class="welcome">
      <div class="w-drag drag"></div>
      <div class="w-body">${welcomeHTML()}</div>
      <div class="w-foot no-drag">
        <button class="lnk" id="w-skip">${last ? '' : 'Skip'}</button>
        <div class="w-dots">${[0, 1, 2].map((i) => `<span class="${i === step ? 'on' : ''}"></span>`).join('')}</div>
        <div class="w-nav">
          ${step > 0 ? '<button class="btn" id="w-back">Back</button>' : ''}
          <button class="btn primary" id="w-next">${last ? icon.play + ' Run first audit' : 'Continue'}</button>
        </div>
      </div>
    </div>`;
  const $ = (q) => document.querySelector(q);
  const done = async (scan) => {
    S.welcome = null;
    await FinishOnboarding();
    render();
    if (scan) startScan();
  };
  $('#w-next').onclick = () => (last ? done(true) : (S.welcome.step++, render()));
  if ($('#w-back')) $('#w-back').onclick = () => (S.welcome.step--, render());
  if (!last) $('#w-skip').onclick = () => done(false);
  if ($('#w-fda')) $('#w-fda').onclick = () => OpenFullDiskAccess();
  if ($('#w-recheck')) $('#w-recheck').onclick = async () => {S.fda = await HasFullDiskAccess(); render();};
}

// ---------- scan lifecycle ----------
async function startScan() {
  try {
    if (Object.keys(S.results).length) {
      S.previous = new Set(Object.values(S.results).flatMap((r) => r.findings ?? []).filter((f) => f.severity !== 'info').map((f) => f.id));
      S.hasPrevious = true;
    }
    S.results = {};
    S.warning = '';
    S.scanning = true;
    S.scanned = true;
    render();
    await StartScan(S.admin);
  } catch (e) {
    S.scanning = false;
    toast(String(e));
    render();
  }
}

EventsOn('scan:warning', (m) => {S.warning = m; render();});
EventsOn('scan:begin', (adm) => {S.usedAdmin = adm; render();});
EventsOn('scan:section', (sec) => {S.results[sec.id] = sec; render();});
EventsOn('scan:done', (ts) => {
  S.scanning = false;
  S.lastScan = ts;
  render();
  // The backend records this scan as the new baseline; mirror that locally after the diff was shown.
  setTimeout(refreshState, 300);
});

async function refreshState() {
  const st = await State();
  S.ignored = new Set(st.ignored ?? []);
  S.meta = {host: st.host, os: st.os, version: st.version};
  S.lastScan = st.lastScan || S.lastScan;
  return st;
}

(async function init() {
  S.sections = await Sections();
  const st = await refreshState();
  // Findings seen in the last scan are the baseline for "new" badges in the next one.
  S.previous = new Set(st.previous ?? []);
  S.hasPrevious = (st.previous ?? []).length > 0 || !!st.lastScan;
  if (!st.onboarded) await openWelcome(); else render();
})();
