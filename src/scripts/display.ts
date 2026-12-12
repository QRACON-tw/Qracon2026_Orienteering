import agendaData from '../data/agenda.json';
import sessionKeywordData from '../data/session-keywords.json';
import { qrSvg } from './qr-svg';
import { categoryTone } from './category-tone';
import { testAgendaEntries } from '../data/test-agenda';
import { base, readToken, request } from './checkin-api';

const MAIN_SESSION_TYPES = new Set(['演講', '主題演講']);
const sessions = [...agendaData.entries, ...testAgendaEntries].filter((entry) => MAIN_SESSION_TYPES.has(entry.type));
const keywords = sessionKeywordData.sessions as Record<string, { keyword: string; category: string }[]>;

const $ = <T extends HTMLElement>(selector: string) => document.querySelector<T>(selector)!;
const root = $('[data-display]');
const typeLabel = $('[data-display-type]');
const stamp = $('[data-display-stamp]');
const title = $('[data-display-title]');
const time = $('[data-display-time]');
const duration = $('[data-display-duration]');
const place = $('[data-display-place]');
const speakerSection = $('[data-display-speaker-section]');
const speaker = $('[data-display-speaker]');
const abstract = $('[data-display-abstract]');
const keywordSection = $('[data-display-keywords]');
const endNote = $('[data-display-end-note]');
const qrBox = $('[data-display-qr]');
const consoleView = $('[data-console]');
const consoleGrid = $('[data-console-grid]');

// Interference fringe along the bottom edge, the same curve family as the official site's hero readout.
const fringe = Array.from({ length: 201 }, (_, i) => {
  const x = (i / 200) * 1000;
  const u = (x - 620) / 1000;
  const y = 80 - 62 * Math.exp(-(u * u) * 9) * Math.cos(u * 42) ** 2;
  return `${x.toFixed(1)},${y.toFixed(1)}`;
});
$('[data-display-fringe]').setAttribute('d', `M${fringe.join(' L')}`);

const params = new URLSearchParams(location.search);
const stationId = location.pathname.slice(`${base}display/`.length).replace(/\/$/, '') || params.get('s');
const selected = sessions.find((entry) => entry.id === stationId);
// Stations that exist only in the database (e.g. preview test stations) render from API data alone.
const current = selected ?? (stationId ? { ...sessions[0], id: stationId, type: '測試據點', speaker: '', abstract: '' } : sessions[0]);
const token = readToken('qracon.worker.session') || readToken();
const staffStatus = $('[data-display-status]');
const staffLogin = $('[data-display-login]');
let ended = false;
const eventTime = new Intl.DateTimeFormat('zh-TW', { timeZone: 'Asia/Taipei', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });

// 開幕 shows check-in + collaborative notes, 閉幕 check-in + quiz. The console links carry ?phase=, which
// is applied once to the station's display state and then dropped from the address bar.
const phase = params.get('phase');
async function applyPhase() {
  if (phase !== 'start' && phase !== 'end') return;
  history.replaceState(null, '', location.pathname);
  try {
    await request(`/api/worker/stations/${encodeURIComponent(current.id)}/display-state`, token, { state: phase });
  } catch {
    /* loadDisplay reports connectivity problems */
  }
}

async function loadDisplay() {
  try {
    const response = await request(`/api/stations/${current.id}/display`, token);
    if (response.status === 401 || response.status === 403) return requireStaff();
    if (!response.ok) throw new Error('display');
    const station = await response.json();
    staffStatus.textContent = '';
    root.hidden = false;
    ended = station.displayState === 'end';
    render(station);
    stamp.textContent = ended ? '已結束' : station.status === 'open' ? '簽到開放中' : station.status === 'closed' ? '簽到已截止' : '即將開始';
    qrBox.innerHTML = station.code ? qrSvg(`${location.origin}${base}c/?k=${station.code}`, `掃描簽到：${station.name}`) : '';
    if (!station.code) qrBox.textContent = station.status === 'closed' ? '簽到已截止' : '簽到尚未開放';
    window.setTimeout(loadDisplay, Math.max(500, station.refreshMs + 100));
  } catch {
    qrBox.textContent = '暫時無法取得簽到 QR Code';
    staffStatus.textContent = '正在重新連線…';
    window.setTimeout(loadDisplay, 3000);
  }
}

function requireStaff() {
  root.hidden = consoleView.hidden = true;
  staffStatus.textContent = '請先感應工作人員或管理員的 NFC 吊牌登入。';
  staffLogin.hidden = false;
}

function render(station: { name: string; place: string; startsAt: string; endsAt: string; status: string }) {
  const start = Date.parse(station.startsAt);
  const end = Date.parse(station.endsAt);
  typeLabel.textContent = current.type;
  stamp.textContent = ended ? '已結束' : '即將開始';
  title.textContent = station.name;
  time.textContent = `${eventTime.format(start)} – ${eventTime.format(end)}`;
  duration.textContent = `${(end - start) / 60000} 分鐘`;
  place.textContent = station.place;
  speakerSection.hidden = !current.speaker;
  speaker.textContent = current.speaker.replace(/、/g, '｜');
  abstract.textContent = current.abstract || '摘要待公布。';
  const list = keywords[current.id] ?? [];
  keywordSection.hidden = list.length === 0;
  keywordSection.querySelector('ul')!.replaceChildren(...list.map((item) => {
    const li = Object.assign(document.createElement('li'), { textContent: item.keyword });
    const tone = categoryTone(item.category);
    if (tone) li.dataset.tone = tone;
    return li;
  }));
  root.classList.toggle('is-ended', ended);
  endNote.hidden = !ended || station.status !== 'open';
  endNote.textContent = '尚未簽到可在開放期間掃描補簽。';
}

const escapeHtml = (value: string) => value.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]!));

// Console: every main session by time slot and hall, each with links to its opening and closing screens.
function renderConsole(records: { stationId: string; checkinCount: number }[]) {
  const halls = [...new Set(sessions.map((entry) => entry.place))];
  const slots = [...new Set(sessions.map((entry) => entry.from))].sort();
  const counts = new Map(records.map((entry) => [entry.stationId, entry.checkinCount]));
  const link = (id: string) => `${base}display/${encodeURIComponent(id)}/`;
  consoleGrid.style.setProperty('--halls', String(halls.length));
  consoleGrid.innerHTML = `<div class="console-row console-row-head"><span></span>${halls.map((hall) => `<span>${escapeHtml(hall)}</span>`).join('')}</div>${slots.map((slot) => `<div class="console-row"><span class="console-time">${slot}</span>${halls.map((hall) => {
    const entry = sessions.find((item) => item.from === slot && item.place === hall);
    if (!entry) return '<span class="console-empty"></span>';
    return `<article class="console-card"><p class="console-card-type">${escapeHtml(entry.type)}・${entry.from}–${entry.to ?? ''}</p><h2>${escapeHtml(entry.title)}</h2>${entry.speaker ? `<p class="console-card-speaker">${escapeHtml(entry.speaker)}</p>` : ''}<p>已簽到 <span data-count="${entry.id}">${counts.get(entry.id) ?? 0}</span> 人</p><div class="console-actions"><a href="${link(entry.id)}?phase=start">開幕</a><a href="${link(entry.id)}?phase=end">閉幕</a></div></article>`;
  }).join('')}</div>`).join('')}`;
}

async function loadConsole() {
  try {
    const response = await request('/api/worker/stations', token);
    if (response.status === 401 || response.status === 403) return requireStaff();
    if (!response.ok) throw new Error('console');
    consoleView.hidden = false;
    staffStatus.textContent = '';
    renderConsole(await response.json());
  } catch {
    staffStatus.textContent = '目前無法載入議程，請重新整理。';
  }
}

if (!token) {
  requireStaff();
} else if (selected) {
  void applyPhase().then(loadDisplay);
  document.addEventListener('keydown', (event) => { if (event.key === 'Escape') location.assign(`${base}display/`); });
} else {
  document.body.classList.add('is-console');
  void loadConsole();
  window.setInterval(async () => {
    if (consoleView.hidden || document.hidden) return;
    try {
      const response = await request('/api/worker/stations', token);
      if (response.status === 401 || response.status === 403) return requireStaff();
      if (!response.ok) return;
      for (const { stationId, checkinCount } of await response.json()) {
        const count = consoleGrid.querySelector<HTMLElement>(`[data-count="${CSS.escape(stationId)}"]`);
        if (count) count.textContent = String(checkinCount);
      }
    } catch { /* Keep the most recent count while disconnected. */ }
  }, 10000);
}
