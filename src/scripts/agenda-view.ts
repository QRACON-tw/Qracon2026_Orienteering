// Agenda panel: the full programme with the same depth as the official site's agenda — phases, session types,
// rooms, durations, speakers, keywords, notes, live status on the event day and a personal saved list — laid out
// for a phone. app.ts owns the dialog and opens details through [data-agenda-id]; this file only builds the
// markup and handles its own filter and save controls.
import agendaData from '../data/agenda.json';
import sessionKeywordData from '../data/session-keywords.json';
import { categoryTone, toneAttr } from './category-tone';

export type AgendaEntry = (typeof agendaData.entries)[number] & { audience?: string; group?: string };

const EVENT_DATE = '2026-12-13';
const EVENT_DATE_LABEL = '2026.12.13（日）';
const VENUE = '中央研究院南部院區';
const OFFICIAL_AGENDA = 'https://qracon.entangletech.tw/2026/agenda/';
const SAVED_KEY = 'qracon2026:orienteering:saved';

// Same phases as the official agenda (Website/main src/data/sessions.ts).
const phases = [
  { id: 'arrival', label: '報到與開場', from: '08:00', to: '10:10' },
  { id: 'morning', label: '上午分軌', from: '10:10', to: '12:15' },
  { id: 'noon', label: '午間', from: '12:15', to: '13:45' },
  { id: 'afternoon', label: '下午分軌', from: '13:45', to: '16:45' },
  { id: 'closing', label: '閉幕與賦歸', from: '16:45', to: '17:30' },
] as const;
const mainRooms = ['國際會議廳', '關鍵中心演講廳'];
const roomShort: Record<string, string> = { 國際會議廳: '國際會議廳', 關鍵中心演講廳: '關鍵中心', 全體: '全體' };
const sideTypes = new Set(['規則展示', '場外遊戲', '參訪', '體驗活動']);

const sessionKeywords = sessionKeywordData.sessions as Record<string, { keyword: string; category: string }[]>;
const esc = (value: string) => value.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!);
const minutes = (hhmm: string) => {
  const [h, m] = hhmm.split(':').map(Number);
  return h * 60 + m;
};
const duration = (entry: AgendaEntry) => (entry.to ? minutes(entry.to) - minutes(entry.from) : 0);
const durationLabel = (entry: AgendaEntry) => {
  const total = duration(entry);
  if (!total) return '';
  const h = Math.floor(total / 60);
  const m = total % 60;
  return `${h ? `${h} 小時` : ''}${h && m ? ' ' : ''}${m ? `${m} 分鐘` : ''}`;
};
const when = (entry: AgendaEntry) => `${entry.from}${entry.to ? `–${entry.to}` : ''}`;
const isBreak = (entry: AgendaEntry) => entry.type === '休息';
const isSide = (entry: AgendaEntry) => sideTypes.has(entry.type) || (!!entry.place && !entry.place.split('、').some((room) => mainRooms.includes(room) || room === '全體'));
const rooms = (entry: AgendaEntry) => entry.place.split('、').filter(Boolean);
const placeLabel = (entry: AgendaEntry) => rooms(entry).map((room) => roomShort[room] ?? room).join('、') || '地點待公布';
const canSave = (entry: AgendaEntry) => !isBreak(entry);

// ---- Saved sessions (local only) ---------------------------------------------------------------------------
function readSaved(): Set<string> {
  try {
    const raw = localStorage.getItem(SAVED_KEY);
    return new Set(raw ? (JSON.parse(raw) as string[]) : []);
  } catch {
    return new Set();
  }
}
function writeSaved(saved: Set<string>) {
  try {
    localStorage.setItem(SAVED_KEY, JSON.stringify([...saved]));
  } catch {
    // Private mode or storage blocked: saving just does not persist.
  }
}

// ---- Live status on the event day --------------------------------------------------------------------------
function nowInTaipei() {
  const parts = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Taipei', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).formatToParts(new Date());
  const get = (type: string) => parts.find((part) => part.type === type)?.value ?? '';
  return { date: `${get('year')}-${get('month')}-${get('day')}`, minutes: Number(get('hour')) * 60 + Number(get('minute')) };
}
function statusOf(entry: AgendaEntry): 'live' | 'soon' | 'done' | '' {
  const now = nowInTaipei();
  if (now.date !== EVENT_DATE || !entry.to) return '';
  const start = minutes(entry.from);
  const end = minutes(entry.to);
  if (now.minutes >= end) return 'done';
  if (now.minutes >= start) return 'live';
  if (start - now.minutes <= 15) return 'soon';
  return '';
}
const statusCopy = { live: '進行中', soon: '即將開始', done: '已結束' } as const;

// ---- Filters -------------------------------------------------------------------------------------------------
type Filters = { room: string; type: string; savedOnly: boolean; showBreaks: boolean };
const filters: Filters = { room: '', type: '', savedOnly: false, showBreaks: true };

function matches(entry: AgendaEntry, saved: Set<string>) {
  if (filters.savedOnly && !saved.has(entry.id)) return false;
  if (!filters.showBreaks && isBreak(entry)) return false;
  if (filters.type && entry.type !== filters.type) return false;
  if (filters.room && !(rooms(entry).includes(filters.room) || entry.place === '全體')) return false;
  return true;
}

function saveButton(entry: AgendaEntry, saved: Set<string>, variant: 'card' | 'full' = 'card') {
  if (!canSave(entry)) return '';
  const on = saved.has(entry.id);
  const text = variant === 'full' ? `<span>${on ? '已收藏' : '收藏此場次'}</span>` : '';
  return `<button class="agenda-save${variant === 'full' ? ' is-full' : ''}" type="button" data-agenda-save="${esc(entry.id)}" aria-pressed="${on}" aria-label="${on ? '取消收藏' : '收藏'}：${esc(entry.title)}"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3.5l2.6 5.3 5.9.9-4.3 4.1 1 5.8L12 16.9l-5.2 2.7 1-5.8-4.3-4.1 5.9-.9z" /></svg>${text}</button>`;
}

function card(entry: AgendaEntry, saved: Set<string>) {
  const status = statusOf(entry);
  const keywords = sessionKeywords[entry.id] ?? [];
  if (isBreak(entry)) {
    return `<article class="agenda-item is-break${status === 'done' ? ' is-done' : ''}"><button class="agenda-item-open" type="button" data-agenda-id="${esc(entry.id)}"><span class="agenda-item-title">${esc(entry.title)}</span><span class="agenda-item-time">${esc(when(entry))}</span><span class="agenda-item-place">${esc(placeLabel(entry))}</span></button></article>`;
  }
  return `<article class="agenda-item${saved.has(entry.id) ? ' is-saved' : ''}${status ? ` is-${status}` : ''}" data-type="${esc(entry.type)}">
    <p class="agenda-item-meta"><span class="agenda-type">${esc(entry.type)}</span>${status ? `<span class="agenda-status">${statusCopy[status]}</span>` : ''}<span class="agenda-item-time">${esc(when(entry))}</span><span class="agenda-item-duration">${esc(durationLabel(entry))}</span></p>
    <button class="agenda-item-open" type="button" data-agenda-id="${esc(entry.id)}"><span class="agenda-item-title">${esc(entry.title)}</span></button>
    <p class="agenda-item-facts"><span class="agenda-fact-place">${esc(placeLabel(entry))}</span>${entry.speaker ? `<span class="agenda-fact-speaker">${esc(entry.speaker)}</span>` : ''}</p>
    ${keywords.length ? `<ul class="agenda-item-keywords" aria-label="關鍵字">${keywords.map((item) => `<li${toneAttr(categoryTone(item.category))}${item.category ? ` title="${esc(item.category)}"` : ''}>${esc(item.keyword)}</li>`).join('')}</ul>` : ''}
    ${entry.note ? `<p class="agenda-item-note">${esc(entry.note)}</p>` : ''}
    ${saveButton(entry, saved)}
  </article>`;
}

function list(entries: AgendaEntry[]) {
  const saved = readSaved();
  const main = entries.filter((entry) => !isSide(entry) && matches(entry, saved));
  const side = entries.filter((entry) => isSide(entry) && !isBreak(entry) && matches(entry, saved));
  const phaseBlocks = phases.map((phase) => {
    const inPhase = main.filter((entry) => minutes(entry.from) >= minutes(phase.from) && minutes(entry.from) < minutes(phase.to));
    if (!inPhase.length) return '';
    const slots = [...new Set(inPhase.map((entry) => entry.from))].sort();
    return `<section class="agenda-phase" id="agenda-phase-${phase.id}" aria-labelledby="agenda-phase-${phase.id}-title"><h4 class="agenda-phase-title" id="agenda-phase-${phase.id}-title"><span>${phase.label}</span><time>${phase.from}–${phase.to}</time></h4>${slots.map((slot) => {
      const inSlot = inPhase.filter((entry) => entry.from === slot).sort((a, b) => mainRooms.indexOf(rooms(a)[0]) - mainRooms.indexOf(rooms(b)[0]));
      return `<div class="agenda-slot"><time class="agenda-slot-time">${slot}</time><div class="agenda-slot-items">${inSlot.map((entry) => card(entry, saved)).join('')}</div></div>`;
    }).join('')}</section>`;
  }).join('');
  const sideBlock = side.length
    ? `<section class="agenda-phase agenda-side" id="agenda-phase-side" aria-labelledby="agenda-phase-side-title"><h4 class="agenda-phase-title" id="agenda-phase-side-title"><span>場外活動</span><small>與主議程同時進行</small></h4><div class="agenda-side-items">${side.sort((a, b) => minutes(a.from) - minutes(b.from)).map((entry) => card(entry, saved)).join('')}</div></section>`
    : '';
  const empty = !phaseBlocks && !sideBlock ? `<p class="agenda-empty">${filters.savedOnly ? '還沒有收藏的場次。點場次右上角的星號即可收藏。' : '沒有符合條件的場次。'}</p>` : '';
  return `${phaseBlocks}${sideBlock}${empty}`;
}

function chip(group: string, value: string, label: string, active: boolean) {
  return `<button class="agenda-chip" type="button" data-agenda-filter="${group}" data-value="${esc(value)}" aria-pressed="${active}">${esc(label)}</button>`;
}

function controls(entries: AgendaEntry[]) {
  const types = [...new Set(entries.filter((entry) => !isBreak(entry)).map((entry) => entry.type))];
  const roomList = [...new Set(entries.flatMap(rooms))].filter((room) => room !== '全體').sort((a, b) => {
    const ia = mainRooms.indexOf(a);
    const ib = mainRooms.indexOf(b);
    return (ia < 0 ? 99 : ia) - (ib < 0 ? 99 : ib) || a.localeCompare(b, 'zh-Hant');
  });
  return `<nav class="agenda-jump" aria-label="跳至時段">${phases.map((phase) => `<a href="#agenda-phase-${phase.id}" data-agenda-jump="${phase.id}"><time>${phase.from}</time>${phase.label}</a>`).join('')}<a href="#agenda-phase-side" data-agenda-jump="side"><time>全日</time>場外活動</a></nav>
  <div class="agenda-controls">
    <div class="agenda-filter-row" role="group" aria-label="依場地篩選"><span class="agenda-filter-label">場地</span><div class="agenda-chips">${chip('room', '', '全部', !filters.room)}${roomList.map((room) => chip('room', room, roomShort[room] ?? room, filters.room === room)).join('')}</div></div>
    <div class="agenda-filter-row" role="group" aria-label="依類型篩選"><span class="agenda-filter-label">類型</span><div class="agenda-chips">${chip('type', '', '全部', !filters.type)}${types.map((type) => chip('type', type, type, filters.type === type)).join('')}</div></div>
    <div class="agenda-toggles"><label><input type="checkbox" data-agenda-toggle="savedOnly"${filters.savedOnly ? ' checked' : ''} />只看收藏</label><label><input type="checkbox" data-agenda-toggle="showBreaks"${filters.showBreaks ? ' checked' : ''} />顯示休息時段</label></div>
  </div>`;
}

export function agendaListHtml(entries: AgendaEntry[], spaces: { name: string; detail: string | null; place: string }[]) {
  const talkCount = entries.filter((entry) => entry.type === '演講' || entry.type === '主題演講').length;
  const speakerCount = new Set(entries.flatMap((entry) => entry.speaker.split('、').filter(Boolean))).size;
  const spaceCards = spaces.map((space) => `<li><strong>${esc(space.name)}</strong><span>${esc(space.place)}${space.detail ? `・${esc(space.detail)}` : ''}</span></li>`).join('');
  return `<div class="agenda-view">
    <header class="agenda-hero"><p class="eyebrow">YOUR JOURNEY / 01</p><h3>QRACON 2026 當日議程</h3><dl class="agenda-hero-facts"><div><dt>日期</dt><dd>${EVENT_DATE_LABEL}</dd></div><div><dt>地點</dt><dd>${VENUE}</dd></div><div><dt>報到</dt><dd>08:00 起</dd></div><div><dt>規模</dt><dd>${talkCount} 場演講・${speakerCount} 位講者</dd></div></dl><p>點場次查看講者、摘要、關鍵字與場地；按星號收藏，收藏只存在這支手機。兩個演講廳同時段進行，請留意場地。</p></header>
    ${controls(entries)}
    <div class="agenda-list" data-agenda-list>${list(entries)}</div>
    <section class="agenda-spaces-v2"><h4>會場常設空間</h4><ul>${spaceCards}</ul><p>官方資料未列出個別開放時段。</p></section>
    <p class="agenda-credit">議程依大會官網與 11/16 議程表整理；最新異動以 <a href="${OFFICIAL_AGENDA}" target="_blank" rel="noopener noreferrer">大會官網</a> 公告為準。</p>
  </div>`;
}

export function agendaDetailHtml(entry: AgendaEntry, entries: AgendaEntry[], options: { backLabel?: string; participationHtml?: string; related?: AgendaEntry[] }) {
  const saved = readSaved();
  const status = statusOf(entry);
  const keywords = sessionKeywords[entry.id] ?? [];
  const parallel = isSide(entry) ? [] : entries.filter((other) => other.id !== entry.id && !isBreak(other) && !isBreak(entry) && other.to && entry.to && minutes(other.from) < minutes(entry.to) && minutes(entry.from) < minutes(other.to) && !isSide(other));
  const showSpeaker = !isBreak(entry) && !(isSide(entry) && !entry.speaker);
  const facts = [
    ['時間', `<span class="agenda-nowrap">12/13（日）${when(entry)}</span>${durationLabel(entry) ? `<small>${durationLabel(entry)}</small>` : ''}`],
    ['場地', esc(rooms(entry).join('、') || '待公布')],
    ...(showSpeaker ? [['講者', entry.speaker ? esc(entry.speaker) : '<span class="agenda-pending">待公布</span>']] : []),
  ];
  const related = options.related ?? [];
  return `${options.backLabel ? `<button class="agenda-back" type="button" data-agenda-back>← ${esc(options.backLabel)}</button>` : ''}
  <article class="agenda-detail-v2${status ? ` is-${status}` : ''}">
    <p class="agenda-detail-type"><span class="agenda-type">${esc(entry.type)}</span>${status ? `<span class="agenda-status">${statusCopy[status]}</span>` : ''}<span class="agenda-detail-brand">QRACON 2026</span></p>
    <h3>${esc(entry.title)}</h3>
    <dl class="agenda-detail-facts">${facts.map(([label, value]) => `<div><dt>${label}</dt><dd>${value}</dd></div>`).join('')}</dl>
    ${options.participationHtml ?? ''}
    ${isBreak(entry) || (isSide(entry) && !entry.abstract) ? '' : `<section><h4>摘要</h4>${entry.abstract ? `<p>${esc(entry.abstract)}</p>` : '<p class="agenda-pending">待公布</p>'}</section>`}
    ${keywords.length ? `<section><h4>關鍵字</h4><ul class="agenda-detail-keywords">${keywords.map((item) => `<li${toneAttr(categoryTone(item.category))}><strong>${esc(item.keyword)}</strong>${item.category ? `<span>${esc(item.category)}</span>` : ''}</li>`).join('')}</ul></section>` : ''}
    ${entry.note ? `<section><h4>備註</h4><p>${esc(entry.note)}</p></section>` : ''}
    ${related.length ? `<section><h4>相關場次</h4><div class="agenda-parallel">${related.map((other) => `<button class="agenda-parallel-item" type="button" data-agenda-id="${esc(other.id)}"><span>${esc(other.type)}・${esc(placeLabel(other))}・${esc(when(other))}</span><strong>${esc(other.title)}</strong></button>`).join('')}</div></section>` : ''}
    ${parallel.length ? `<section><h4>同時段其他場次</h4><div class="agenda-parallel">${parallel.map((other) => `<button class="agenda-parallel-item" type="button" data-agenda-id="${esc(other.id)}"><span>${esc(placeLabel(other))}・${esc(when(other))}</span><strong>${esc(other.title)}</strong></button>`).join('')}</div></section>` : ''}
    <div class="agenda-detail-actions">${saveButton(entry, saved, 'full')}<a class="agenda-official" href="${OFFICIAL_AGENDA}${isBreak(entry) || isSide(entry) ? '' : `${esc(entry.id)}/`}" target="_blank" rel="noopener noreferrer">在大會官網查看</a></div>
  </article>`;
}

// Filter, jump and save controls. Bound once on the dialog content; app.ts keeps handling [data-agenda-id].
export function bindAgendaControls(content: HTMLElement, entries: () => AgendaEntry[]) {
  const refreshList = () => {
    const host = content.querySelector<HTMLElement>('[data-agenda-list]');
    if (host) host.innerHTML = list(entries());
  };
  content.addEventListener('click', (event) => {
    const target = event.target instanceof Element ? event.target : null;
    const save = target?.closest<HTMLButtonElement>('[data-agenda-save]');
    if (save) {
      event.stopPropagation();
      const id = save.dataset.agendaSave!;
      const saved = readSaved();
      if (saved.has(id)) saved.delete(id);
      else saved.add(id);
      writeSaved(saved);
      const on = saved.has(id);
      content.querySelectorAll<HTMLButtonElement>(`[data-agenda-save="${CSS.escape(id)}"]`).forEach((button) => {
        button.setAttribute('aria-pressed', String(on));
        button.setAttribute('aria-label', `${on ? '取消收藏' : '收藏'}：${button.getAttribute('aria-label')?.split('：').slice(1).join('：') ?? ''}`);
        const text = button.querySelector('span');
        if (text) text.textContent = on ? '已收藏' : '收藏此場次';
        button.closest('.agenda-item')?.classList.toggle('is-saved', on);
      });
      if (filters.savedOnly) refreshList();
      return;
    }
    const chipButton = target?.closest<HTMLButtonElement>('[data-agenda-filter]');
    if (chipButton) {
      const group = chipButton.dataset.agendaFilter as 'room' | 'type';
      filters[group] = chipButton.dataset.value ?? '';
      content.querySelectorAll<HTMLButtonElement>(`[data-agenda-filter="${group}"]`).forEach((button) => button.setAttribute('aria-pressed', String(button === chipButton)));
      refreshList();
      return;
    }
    const jump = target?.closest<HTMLAnchorElement>('[data-agenda-jump]');
    if (jump) {
      event.preventDefault();
      const section = content.querySelector<HTMLElement>(`#agenda-phase-${jump.dataset.agendaJump}`);
      if (section) section.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' });
    }
  });
  content.addEventListener('change', (event) => {
    const input = event.target instanceof HTMLInputElement ? event.target : null;
    const key = input?.dataset.agendaToggle as 'savedOnly' | 'showBreaks' | undefined;
    if (!input || !key) return;
    filters[key] = input.checked;
    refreshList();
  });
}

// Sessions belonging to a realm island (agenda colour legend), as compact cards that open the agenda detail.
export function realmSessionsHtml(agendaIds: string[], entries: AgendaEntry[], extra?: (entry: AgendaEntry) => string) {
  const saved = readSaved();
  const list = agendaIds.map((id) => entries.find((entry) => entry.id === id)).filter((entry): entry is AgendaEntry => !!entry).sort((a, b) => minutes(a.from) - minutes(b.from));
  if (!list.length) return '';
  return `<div class="agenda-realm-list">${list.map((entry) => `<div class="agenda-realm-entry">${card(entry, saved)}${extra?.(entry) ?? ''}</div>`).join('')}</div>`;
}
