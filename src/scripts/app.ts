import { quantumGuideArt, quantumGuideBody } from './quantum-guide-view';
import { quantumGuideEntries } from '../data/quantum-guide';
import { levelStamp } from './level-stamp';
import agendaData from '../data/agenda.json';
import { mapIslands, type MapIsland } from '../data/map-islands';
import { testAgendaEntries } from '../data/test-agenda';
import { mountReflection, reflectionFormHtml } from './reflection-editor';
import { qrSvg } from './qr-svg';
import { startNotes } from './notes-sync';
import sessionKeywordData from '../data/session-keywords.json';
import { ATTENDEE_SESSION_KEY, readSavedSession, request as apiRequest } from './checkin-api';
import { initNotifications, mountNotificationBox } from './notify';
import { autoStartTour, startTour } from './tour';
import { showAchievement } from './achievement';
import { essentials } from '../data/tutorial';
import { agendaDetailHtml, agendaListHtml, bindAgendaControls, realmSessionsHtml, type AgendaEntry } from './agenda-view';
import realmAgendaData from '../data/realm-agenda.json';
import { conceptTone, toneAttr } from './category-tone';

const menu = document.querySelector<HTMLButtonElement>('.dock-toggle')!;
const items = document.querySelector<HTMLElement>('#dock-items')!;
const dock = document.querySelector<HTMLElement>('.dock')!;
const menuBackdrop = document.querySelector<HTMLButtonElement>('.dock-backdrop')!;
const dialog = document.querySelector<HTMLDialogElement>('#panel')!;
const title = document.querySelector<HTMLElement>('#panel-title')!;
const content = document.querySelector<HTMLElement>('#panel-content')!;
const close = dialog.querySelector<HTMLButtonElement>('.close')!;
const profileEntry = document.querySelector<HTMLButtonElement>('[data-open-profile]')!;
let opener: HTMLElement | null = null;
let activeMenuItem: HTMLButtonElement | null = null;
let menuCloseTimer: number | undefined;
let catalogClickHandler: ((event: MouseEvent) => void) | null = null;

type AcquisitionRecord = { method: string; at: string };
type CatalogEntry = { id: string; name: string; art: string } & (
  | { disclosure: 'public'; description: string }
  | { disclosure: 'description-only'; description: string }
  | { disclosure: 'name-only' }
);
// Concepts: 6 knowledge categories, one entry per main session (session = agenda id) and the venue-fragment badge.
type ConceptEntry = CatalogEntry & { session?: string; howToGet?: string; progressLabel?: string };
type BadgeEntry = CatalogEntry & { kind?: 'badge' | 'achievement'; progressLabel?: string } & (
  | { disclosure: 'public'; howToGet: string }
  | { disclosure: 'description-only' | 'name-only'; howToGet?: never }
);
type TaskAvailability = 'upcoming' | 'available' | 'closed';
type TaskProgress = 'not_started' | 'in_progress' | 'completed';
type ServerTask = {
  id: string;
  iconKey: string;
  title: string;
  qxpReward: number;
  listPosition: number;
  description: string;
  completionMethod: string;
  locationLabel: string;
  locationDetail: string;
  mapNodeId: string | null;
  difficulty: number;
  methodIsSpoiler: boolean;
  openStatus: TaskAvailability;
  progress: TaskProgress;
};
type TaskOverview = { serverTime: string; nextTransitionAt: string | null; tasks: ServerTask[] };

const SESSION_TOKEN_KEY = 'qracon.session';
const CONFIGURED_API_BASE = (import.meta.env.PUBLIC_API_BASE_URL ?? '').trim().replace(/\/+$/, '');
// 'same-origin' lets a reverse-proxied preview reach the API through the page's own origin;
// the https-or-loopback check below still applies to the resolved origin.
const API_BASE_URL = CONFIGURED_API_BASE === 'same-origin' ? window.location.origin : CONFIGURED_API_BASE;
type ApiPath = '/api/auth/logout' | '/api/auth/session' | '/api/me' | '/api/me/avatars' | '/api/me/avatar' | '/api/tasks/overview' | '/api/me/checkins' | '/api/me/reflections/export' | '/api/me/reflections/export.pdf';
const AVATAR_IDS = ['quantum-scout', 'starlight-guide', 'orbit-explorer', 'compass-keeper', 'island-guardian', 'nebula-observer'] as const;
type AvatarId = (typeof AVATAR_IDS)[number];
function avatarImageUrl(id: AvatarId) {
  return `${import.meta.env.BASE_URL}avatars/${id}.webp`;
}
const avatarThemeClasses: Record<AvatarId, string> = {
  'quantum-scout': 'avatar-theme-quantum-scout',
  'starlight-guide': 'avatar-theme-starlight-guide',
  'orbit-explorer': 'avatar-theme-orbit-explorer',
  'compass-keeper': 'avatar-theme-compass-keeper',
  'island-guardian': 'avatar-theme-island-guardian',
  'nebula-observer': 'avatar-theme-nebula-observer',
};

function isAvatarId(value: unknown): value is AvatarId {
  return typeof value === 'string' && AVATAR_IDS.includes(value as AvatarId);
}

function apiEndpoint(path: ApiPath): URL | null {
  if (!API_BASE_URL) return null;
  try {
    const apiOrigin = new URL(API_BASE_URL);
    const isLoopback = ['localhost', '127.0.0.1', '[::1]'].includes(apiOrigin.hostname);
    if (apiOrigin.protocol !== 'https:' && !(apiOrigin.protocol === 'http:' && isLoopback)) return null;
    return new URL(path, apiOrigin.origin);
  } catch {
    return null;
  }
}

const concepts: ConceptEntry[] = [
  { id: 'quantum-basics', name: '量子基礎與資訊', description: '認識量子資訊與古典資訊，以及測量等基本概念。', art: 'atom', disclosure: 'public' },
  { id: 'models-circuits', name: '運算模型與電路', description: '探索量子閘、量子電路與不同的運算模型。', art: 'circuit', disclosure: 'public' },
  { id: 'hardware-control', name: '硬體、控制與系統', description: '認識量子位元的實作、控制與系統。', art: 'chip', disclosure: 'public' },
  { id: 'noise-correction', name: '雜訊、糾錯與效能', description: '了解雜訊、錯誤修正與量子系統的效能。', art: 'shield', disclosure: 'public' },
  { id: 'algorithms-software', name: '演算法與軟體', description: '探索量子演算法、程式設計與雲端運算。', art: 'algorithm', disclosure: 'public' },
  { id: 'industry-ecosystem', name: '產業應用與生態', description: '看看量子技術在科學、產業與生態系的應用。', art: 'network', disclosure: 'public' },
  { id: 'session-keynote-dialogue', session: 'keynote-dialogue', name: '量子與我們的未來', description: '開場嘉賓對談：從研究到產業，聊聊量子計算將如何改變我們的生活與未來。', art: 'entanglement', disclosure: 'public' },
  { id: 'session-quantum-annealing', session: 'quantum-annealing', name: '量子退火', description: '把生活中的選擇問題整理成目標與限制條件，轉成組合最佳化問題，再讓量子系統尋找低能量的解答。', art: 'annealing', disclosure: 'public' },
  { id: 'session-quantum-basics', session: 'quantum-basics', name: '疊加與糾纏', description: '打破 0 與 1 的二元限制：認識量子疊加、量子糾纏，以及量子狀態能維持多久的相干時間。', art: 'superposition', disclosure: 'public' },
  { id: 'session-superconducting', session: 'talk-ke-zhong-ting', name: '超導量子位元', description: '走進低溫腔體裡的晶片物理：約瑟夫森結、高同調位元，以及用 AI 協助量測與校準。', art: 'superconducting', disclosure: 'public' },
  { id: 'session-high-performance', session: 'high-speed-computing', name: '量子與高效能運算', description: '量子電腦如何與高效能運算整合，以及在傳統電腦上模擬量子電路會遇到的挑戰。', art: 'simulation', disclosure: 'public' },
  { id: 'session-error-correction', session: 'error-correction', name: '量子錯誤更正', description: '用症候群量測找出錯誤，以穩定碼與表面碼保護量子資訊；解碼還要又準又快。', art: 'measurement', disclosure: 'public' },
  { id: 'session-quantum-games', session: 'quantum-games', name: '從遊戲學量子', description: '透過互動遊戲體驗可逆運算、電路合成與最佳化，以及量子通訊的安全性。', art: 'communication', disclosure: 'public' },
  { id: 'session-quantum-journey', session: 'quantum-journey', name: '量子學習之旅', description: '聽學長姐分享一路學習量子的心路歷程，看看踏進量子領域可以從哪裡開始。', art: 'curious-explorer', disclosure: 'public' },
  { id: 'session-cloud-quantum', session: 'talk-huang-yi-de', name: '雲端量子電腦', description: '透過 Amazon Braket 與 Microsoft Azure Quantum，在雲端使用真正的量子電腦、設計量子電路並進行模擬。', art: 'ions', disclosure: 'public' },
  { id: 'session-quantum-compilers', session: 'quantum-compilers', name: '量子軟體編譯', description: '量子程式如何編譯成硬體能執行的電路：電路合成、模擬、驗證與電子設計自動化。', art: 'control', disclosure: 'public' },
  { id: 'session-quantum-biology', session: 'quantum-biology', name: '量子與生命', description: '大自然裡的量子效應，以及如何用參數化量子電路與資料編碼研究蛋白質與大腦。', art: 'quantum-life', disclosure: 'public' },
  { id: 'session-industry-and-study', session: 'industry-and-study', name: '量子產業與升學', description: '量子產業的現況與未來，以及想走進這個領域可以怎麼升學與準備。', art: 'cryptography', disclosure: 'public' },
  { id: 'session-quantum-radar', session: 'quantum-radar', name: '量子雷達', description: '利用量子糾纏與量子照明（訊號光與閒置光）偵測目標，並比較量子雷達與傳統雷達的差異。', art: 'sensing', disclosure: 'public' },
  { id: 'nfc-collector', name: '會場尋寶者', description: '會場藏著 13 枚碎片，集齊其中任意 11 枚，就能把這一頁圖鑑補上。', howToGet: '蒐集 13 枚不同碎片中的任意 11 枚（11/13）。會場貼著 13 張 QR Code，各對應一枚碎片，用「掃描簽到」或手機相機掃描，每枚第一次得 5 QXP；重複掃同一張只計一次。', progressLabel: '碎片蒐集中', art: 'nfc-collector', disclosure: 'public' },
];
const badges: BadgeEntry[] = [
  { id: 'first-steps', name: '初次啟程', description: '完成第一項探索，為這趟量子冒險留下印記。', howToGet: '完成一項已確認的任務。', art: 'spark', disclosure: 'public' },
  { id: 'quantum-quiz', name: '量子問答', description: '在旅途中留下思考軌跡。', howToGet: '送出任一場講座的問答遊戲答案，答對或答錯都算。', art: 'question', disclosure: 'public' },
  { id: 'three-realms', name: '三區踏查', description: '走進三個探索區域，從不同角度認識量子。', howToGet: '在三個探索區域各完成一項任務。', art: 'islands', disclosure: 'public' },
  { id: 'from-simple-to-deep', name: '由簡入深', description: '循序完成不同難度任務，累積完整的探索經驗。', howToGet: '在三種難度各完成一項任務。', art: 'steps', disclosure: 'public' },
  { id: 'task-collector', name: '任務收藏家', description: '把沿途線索串起來，留下多項任務完成紀錄。', howToGet: '完成五項不同的已確認任務。', art: 'task-collector', disclosure: 'public' },
  { id: 'quiz-trail', name: '答題旅人', description: '用每次回答記下自己的探索軌跡。', howToGet: '送出 3 場不同講座的問答遊戲答案。', art: 'quiz-trail', disclosure: 'public' },
  { id: 'curious-explorer', name: '好奇觀察家', description: '持續參與探索，留意量子世界裡的小線索。', art: 'curious-explorer', disclosure: 'description-only' },
  { id: 'steady-steps', name: '知行並進', description: '讓實際探索和思考彼此相伴，逐步累積旅程成果。', howToGet: '在同一場講座送出問答遊戲答案，並儲存個人心得。', art: 'steady-steps', disclosure: 'public' },
  { id: 'nfc-full-set', name: '碎片全收集', description: '找齊全部 13 枚會場碎片，另外解鎖這項全收集成就。', howToGet: '集齊 13/13 枚不同碎片即可另外取得這項成就，不會多算一枚徽章。會場的 13 張 QR Code 各對應一枚碎片；重複掃同一張只計一次。', art: 'nfc-completion', disclosure: 'public', kind: 'achievement', progressLabel: '碎片蒐集中' },
  { id: 'knowledge-book', name: '知識拾頁者', description: '以多次問答收藏沿途遇見的知識。', howToGet: '送出 5 場不同講座的問答遊戲答案。', art: 'knowledge-book', disclosure: 'public' },
  { id: 'cat-trail', name: '貓咪的祕密線索', description: '有些線索會在旅程中悄悄留下，等你回頭發現。', art: 'cat-trail', disclosure: 'description-only' },
];
const illustrationClasses: Record<string, string> = {
  atom: 'field-art-atom', circuit: 'field-art-circuit', chip: 'field-art-chip', shield: 'field-art-shield',
  algorithm: 'field-art-algorithm', network: 'field-art-network', spark: 'field-art-spark', question: 'field-art-question',
  islands: 'field-art-islands', steps: 'field-art-steps', unknown: 'field-art-unknown',
  entanglement: 'field-art-v2 field-art-entanglement', superposition: 'field-art-v2 field-art-superposition',
  measurement: 'field-art-v2 field-art-measurement', simulation: 'field-art-v2 field-art-simulation',
  sensing: 'field-art-v2 field-art-sensing', annealing: 'field-art-v2 field-art-annealing',
  cryptography: 'field-art-v2 field-art-cryptography', communication: 'field-art-v2 field-art-communication',
  superconducting: 'field-art-v2 field-art-superconducting', ions: 'field-art-v2 field-art-ions',
  control: 'field-art-v2 field-art-control', 'quantum-life': 'field-art-v2 field-art-quantum-life',
  'task-collector': 'field-art-v2 field-art-task-collector', 'quiz-trail': 'field-art-v2 field-art-quiz-trail',
  'curious-explorer': 'field-art-v2 field-art-curious-explorer', 'steady-steps': 'field-art-v2 field-art-steady-steps',
  'nfc-collector': 'field-art-nfc field-art-nfc-collector', 'nfc-completion': 'field-art-nfc field-art-nfc-completion',
  'knowledge-book': 'field-art-v2 field-art-knowledge-book', 'cat-trail': 'field-art-v2 field-art-cat-trail',
};
const panels: Record<string, string> = {
  '議程': '',
  '任務': '',
  '說明': `<div class="panel-intro"><p class="eyebrow">HOW TO EXPLORE / 03</p><h3>歡迎來到量子冒險。</h3><p>QRACON 把量子知識與大會活動串成一場自由探索。照著下面四步，就能開始累積 QXP。</p></div><div class="guide-actions"><button type="button" data-tour-start>開始互動導覽</button><a href="${import.meta.env.BASE_URL}tutorial/">完整圖文教學</a></div><div class="guide-steps">${essentials.map((step) => `<section><span>${step.n}</span><div><h4>${step.title}</h4><p>${step.body}</p></div></section>`).join('')}</div><div class="rule-note"><strong>探索等級與抽獎券</strong><p>等級依累積 QXP 計算；每 50 QXP 換一張抽獎券，達到等級再額外加送。計分至 12/13 17:00。</p><div class="guide-ranks"><span>0 QXP ${levelStamp('Q')} +1 張</span><span>200 QXP ${levelStamp('S')} +3 張</span><span>600 QXP ${levelStamp('SS')} +5 張</span><span>1200 QXP ${levelStamp('SSS')} +7 張</span></div></div></div>`,
  '公告': '',
};
// The login instructions and the profile share one dialog; the title only changes how it is labelled.
function isProfileDialog() {
  return title.textContent === '個人檔案' || title.textContent === '登入';
}

function show(titleText: string, source: HTMLElement) {
  stopTaskView();
  agendaReturnId = null;
  mapIslandReturn = null;
  opener = source;
  activeMenuItem?.classList.remove('is-active');
  activeMenuItem?.setAttribute('aria-pressed', 'false');
  activeMenuItem = source instanceof HTMLButtonElement && source.hasAttribute('data-panel') ? source : null;
  activeMenuItem?.classList.add('is-active');
  activeMenuItem?.setAttribute('aria-pressed', 'true');
  title.textContent = titleText;
  content.scrollTo(0, 0);
  content.innerHTML = panels[titleText] ?? '';
  if (titleText === '議程') renderAgenda();
  if (titleText === '量子圖鑑') renderEncyclopedia();
  if (titleText === '個人檔案' || titleText === '登入') renderProfilePanel();
  if (titleText === '公告') renderNoticePanel();
  if (titleText === '任務') void renderActivityPanel();
  dialog.showModal();
  content.scrollTo(0, 0);
  document.body.classList.add('dialog-open');
  content.querySelector<HTMLElement>('[data-initial-focus], [data-agenda-back]')?.focus();
}
function realmSessionsBlock(name: string, safeSub: string) {
  const ids = (realmAgendaData as Record<string, string[]>)[name] ?? [];
  const list = realmSessionsHtml(ids, agenda, (entry) => ['演講', '主題演講'].includes(entry.type)
    ? `<section class="realm-session-stamps"><p>${activityRecord?.checkins.includes(entry.id) ? '已簽到，可以參與：' : '簽到後可以參與：'}</p>${talkStampsHtml(entry.id, Boolean(activityRecord?.checkins.includes(entry.id)))}</section>`
    : '');
  if (!list) return '';
  return `<section class="realm-sessions" aria-labelledby="realm-talks-title"><div class="realm-sessions-head"><h4 id="realm-talks-title">${safeSub}議程</h4><span>${ids.filter((id) => agenda.some((entry) => entry.id === id)).length} 場</span></div>${list}</section>`;
}
function renderRealm(name: string, number: string, sub: string) {
  const safeNumber = esc(number.padStart(2, '0'));
  const safeSub = esc(sub);
  const realmIndex = ['01', '02', '03'].includes(safeNumber) ? Number(safeNumber) : 0;
  const realm = mapIslands.find((island) => island.id === `realm-${realmIndex}`);
  const imageUrl = realm ? `${import.meta.env.BASE_URL}${realm.image2d}` : '';
  return `<div class="realm-panel" data-realm-effect="${realmIndex}"><div class="realm-hero${realmIndex ? ` realm-hero-${realmIndex}` : ''}">${imageUrl ? `<img class="realm-hero-image" src="${esc(imageUrl)}" alt="" />` : ''}<span class="realm-hero-tag"><small>REALM ${safeNumber}</small><strong>${safeSub}</strong></span></div>${participationBlock('蒐集紀錄', 'unknown', 'realm')}${realmSessionsBlock(name, safeSub)}<section class="realm-sessions" aria-labelledby="realm-sessions-title"><div class="realm-sessions-head"><h4 id="realm-sessions-title">${safeSub}專屬蒐集效果</h4><span>COLLECT</span></div><p class="realm-empty"><span>此島會對應獨立蒐集效果；判準與效果內容待主辦單位確認。</span></p></section><button class="realm-agenda-link" type="button" data-open-agenda><span>瀏覽大會完整議程</span><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12h14M13 6l6 6-6 6" /></svg></button></div>`;
}
const esc = (value: string) => value.replace(/[&<>"']/g, (c) => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]!));
// Registration-only sessions (lab tours, workshop) are shown only to people who signed up. The signed-in
// person's sign-ups are cached (event ids and groups) and refreshed after login; a change reloads the page.
const SIGNUP_CACHE_KEY = 'qracon.signups';
const registeredSet = (() => {
  try { return new Set<string>(JSON.parse(localStorage.getItem(SIGNUP_CACHE_KEY) ?? '[]')); } catch { return new Set<string>(); }
})();
const isRegisteredFor = (idOrGroup: string) => registeredSet.has(idOrGroup);
const agenda = agendaData.entries.filter((entry) => {
  const meta = entry as { audience?: string; group?: string };
  return meta.audience !== 'registered' || isRegisteredFor(entry.id);
});
const participationCopy = {
  participated: { label: '已參與', icon: '✓' },
  'not-participated': { label: '尚未參與', icon: '—' },
  unknown: { label: '', icon: '' },
} as const;
// Participation: a status pill, plus three stamps on talk islands (問答／共編筆記／個人心得, from
// docs/12-checkin-quiz-notes.md) that fill in from /api/me/activity; after check-in each stamp opens that feature.
type ParticipationKind = 'talk' | 'realm' | 'other';
const talkStamps = [
  { label: '問答', action: 'quiz', record: 'quizzes' as const, icon: '<path d="M9.2 9a3 3 0 1 1 4.3 2.7c-.9.4-1.5 1.2-1.5 2.1v.4M12 17.6v.1" />' },
  { label: '共編筆記', action: 'notes', record: 'notes' as const, icon: '<path d="M5 19.5h4l9.6-9.6a2 2 0 0 0-4-4L5 15.5v4ZM13.2 7.3l3.5 3.5" />' },
  { label: '個人心得', action: 'reflection', record: 'reflections' as const, icon: '<path d="M6 4.5h9l3 3v12H6v-15ZM9 11h6M9 14.5h6M9 7.5h3" />' },
];
// The three stamps (問答／共編筆記／個人心得) of one talk; they open after the person has checked in to it.
// 問答 opens by itself when the session ends (or when staff press 閉幕 earlier) and closes at 17:00; the endpoint reports status "open" then. The other two open at check-in.
const quizOpenStations = new Set<string>();
const stampEnabled = (action: string, stationId: string, checkedIn: boolean) => checkedIn && (action !== 'quiz' || quizOpenStations.has(stationId) || Boolean(activityRecord?.quizzes.includes(stationId)));
function talkStampsHtml(stationId: string, checkedIn: boolean) {
  return `<ul class="participation-stamps">${talkStamps.map((stamp) => {
    const done = Boolean(activityRecord?.[stamp.record].includes(stationId));
    return `<li data-done="${done}"><button type="button" class="participation-open" data-participation-open="${stamp.action}" data-station="${esc(stationId)}"${stampEnabled(stamp.action, stationId, checkedIn) ? '' : ' disabled'}><span class="participation-stamp"><svg viewBox="0 0 24 24" aria-hidden="true">${stamp.icon}</svg></span><span>${stamp.label}</span><span class="sr-only">${done ? '已完成' : '未完成'}</span></button></li>`;
  }).join('')}</ul>`;
}
function participationBlock(heading: string, state: MapIsland['participation'], kind: ParticipationKind = 'other', stationId = '') {
  const status = participationCopy[state];
  // Without a known record there is nothing to show except the talk stamps.
  if (!status.label && kind !== 'talk') return '';
  const stamps = kind === 'talk'
    ? `<ul class="participation-stamps">${talkStamps.map((stamp) => {
      const done = Boolean(stationId && activityRecord?.[stamp.record].includes(stationId));
      const enabled = Boolean(stationId) && stampEnabled(stamp.action, stationId, state === 'participated');
      return `<li data-done="${done}"><button type="button" class="participation-open" data-participation-open="${stamp.action}" data-station="${esc(stationId)}"${enabled ? '' : ' disabled'}><span class="participation-stamp"><svg viewBox="0 0 24 24" aria-hidden="true">${stamp.icon}</svg></span><span>${stamp.label}</span><span class="sr-only">${done ? '已完成' : '未完成'}</span></button></li>`;
    }).join('')}</ul>`
    : '';
  const hint = kind === 'talk' ? `<p class="participation-hint">${state === 'participated' ? '已簽到！共編筆記和個人心得現在就能用；問答會在議程結束後自動開放，17:00 截止。' : '簽到後，共編筆記和個人心得就會開放；問答在議程結束後自動開放，17:00 截止。'}</p>` : '';
  return `<section class="participation-card" data-participation="${state}"><header><h4>${esc(heading)}</h4>${status.label ? `<span class="participation-state"><i aria-hidden="true"></i>${kind === 'talk' ? (state === 'participated' ? '已簽到' : '尚未簽到') : status.label}</span>` : ''}</header>${hint}${stamps}</section>`;
}
// Related agenda entries for activity islands that have both a rules demo and a play session.
const islandRelated: Record<string, string[]> = {
  'game-tic-tac-toe': ['rules-quantum-tic-tac-toe'],
  'game-logic-gates': ['rules-quantum-gates'],
};
function renderMapIslandDetail(island: MapIsland) {
  const imageUrl = `${import.meta.env.BASE_URL}${island.image2d}`;
  const allEntries = [...agendaData.entries, ...testAgendaEntries] as AgendaEntry[];
  const agendaEntry = island.agendaId ? allEntries.find((entry) => entry.id === island.agendaId) : undefined;
  const art = `<img class="map-island-detail-art" src="${esc(imageUrl)}" alt="" />`;
  if (island.kind === 'lab') return `<article class="map-island-detail">${art}<p class="eyebrow">LAB / QRACON 2026</p><h3>${esc(island.title)}</h3>${labPanelHtml()}</article>`;
  // 量子邏輯閘 is its own game page (qgate service); progress and QXP follow the orienteering account.
  const playLink = island.id === 'game-logic-gates' ? `<a class="auth-submit online-game-link" href="${import.meta.env.BASE_URL}games/logic-gates/">進入遊戲 →</a>` : '';
  const participation = playLink + participationBlock('參與紀錄', island.participation, island.kind === 'talk' ? 'talk' : 'other', island.agendaId ?? '') + cardTasksHtml(island.agendaId ?? island.id);
  if (agendaEntry) {
    const related = (islandRelated[island.id] ?? []).map((id) => allEntries.find((entry) => entry.id === id)).filter((entry): entry is AgendaEntry => !!entry);
    return `<article class="map-island-detail has-agenda">${art}${agendaDetailHtml(agendaEntry, agenda, { participationHtml: participation, related })}</article>`;
  }
  const description = island.kind === 'game'
      ? '這是一座獨立遊戲島，參與紀錄會與其他遊戲分開顯示。'
      : island.kind === 'workshop'
        ? '工作坊場次與參與紀錄來源待主辦單位確認。'
        : '活動參與紀錄待主辦單位確認。';
  return `<article class="map-island-detail">${art}<p class="eyebrow">${esc(island.kind.toUpperCase())} / QRACON 2026</p><h3>${esc(island.title)}</h3>${participation}<p class="map-island-detail-note">${esc(description)}</p></article>`;
}
// A short visible name under each island, so players can tell what it is without opening it.
const ISLAND_CAPTION: Record<string, string> = {
  lab: '實驗室參訪', workshop: 'NVIDIA 工作坊', 'game-cat': '量子貓遊樂場', 'game-tic-tac-toe': '量子圈圈叉叉', 'game-logic-gates': '量子邏輯閘',
  // Talks whose titles run past nine characters: the same short names the post-event PDFs print (talkShort in
  // server/internal/checkins/participation_pdf.go), so the map never shows a cut-off "Amazon Br…".
  'talk-04': '超導量子電腦', 'talk-05': '高效能量子運算', 'talk-09': '雲端量子電腦', 'talk-10': '量子軟體編譯', 'talk-12': '量子產業與升學',
};
function islandCaption(island: MapIsland, agendaTitle?: string) {
  if (ISLAND_CAPTION[island.id]) return ISLAND_CAPTION[island.id];
  const base = (agendaTitle ?? island.title).split(/[：:｜|—]/)[0].trim();
  return [...base].length > 9 ? `${[...base].slice(0, 9).join('')}…` : base;
}
function mapIslandButton(island: MapIsland) {
  const state = participationCopy[island.participation];
  const number = island.ordinal ? `<span class="map-island-number" aria-hidden="true">${esc(island.ordinal)}</span>` : '';
  const agendaEntry = island.agendaId ? [...agendaData.entries, ...testAgendaEntries].find((entry) => entry.id === island.agendaId) : undefined;
  const title = island.kind === 'talk' && agendaEntry ? agendaEntry.title : island.title;
  const time = island.kind === 'talk' && agendaEntry ? `${agendaEntry.from}${agendaEntry.to ? `–${agendaEntry.to}` : ''}` : '';
  const ariaLabel = `${title}${time ? `，${time}` : ''}${state.label ? `，${state.label}` : ''}。開啟島嶼資訊`;
  const image2d = `${import.meta.env.BASE_URL}${island.image2d}`;
  const image3d = `${import.meta.env.BASE_URL}${island.image3d}`;
  return `<button class="map-island" type="button" data-map-island-id="${esc(island.id)}" data-kind="${island.kind}" data-u="${island.u}" data-v="${island.v}" data-size="${island.size}" data-participation="${island.participation}" data-image2d="${esc(image2d)}" data-image3d="${esc(image3d)}"${island.ordinal ? ` data-ordinal="${esc(island.ordinal)}"` : ''}${island.agendaId ? ` data-agenda-id="${esc(island.agendaId)}"` : ''} aria-label="${esc(ariaLabel)}"><img class="map-island-art" src="${esc(image2d)}" alt="" draggable="false" /><span class="map-island-status" aria-hidden="true">${state.icon}</span>${number}<span class="map-island-caption" aria-hidden="true">${esc(islandCaption(island, agendaEntry?.title))}</span></button>`;
}
// The lab island is shown to everyone it concerns (own session / booking / staff status view); syncLabIsland() decides.
const visibleMapIslands = mapIslands.filter((island) => !island.registrationGroup || island.id === 'lab' || isRegisteredFor(island.registrationGroup));
let agendaReturnId: string | null = null;
let mapIslandReturn: MapIsland | null = null;
// The agenda entry whose detail is open in the 議程 panel, so the feature pages (問答／共編／心得) opened from
// it can return to the same card.
let currentAgendaDetail: string | null = null;
let featureReturnAgenda: string | null = null;
function renderAgenda() {
  currentAgendaDetail = null;
  content.innerHTML = agendaListHtml(agenda, agendaData.spaces);
}
function renderAgendaDetail(id: string, mapIsland?: MapIsland) {
  const entry = agenda.find((item) => item.id === id);
  if (!entry) return;
  const backLabel = title.textContent === '議程' ? '返回議程' : title.textContent === '任務' ? '返回任務' : '返回島嶼';
  content.scrollTo(0, 0);
  dialog.scrollTo(0, 0);
  // A talk opened from the agenda list gets the same 簽到／問答／共編筆記／個人心得 block as its island.
  const island = mapIsland ?? mapIslands.find((item) => item.agendaId === id);
  const isTalk = island?.kind === 'talk';
  currentAgendaDetail = mapIsland ? null : id;
  content.innerHTML = agendaDetailHtml(entry, agenda, { backLabel, participationHtml: (island ? participationBlock('參與紀錄', island.participation, isTalk ? 'talk' : 'other', isTalk ? id : '') : '') + cardTasksHtml(id) });
  close.focus();
}
bindAgendaControls(content, () => agenda);

let taskOverviewCache: TaskOverview | null = null;
let activeTaskId: string | null = null;
let taskRefreshTimer: number | undefined;
let taskRequestVersion = 0;
let taskFocusReturnId: string | null = null;
let taskRefreshFocusReturn = false;

function stopTaskView() {
  if (taskRefreshTimer !== undefined) window.clearTimeout(taskRefreshTimer);
  taskRefreshTimer = undefined;
  taskRequestVersion += 1;
  activeTaskId = null;
  taskRefreshFocusReturn = false;
}

function readSessionToken() {
  if (sessionStorageUnavailable) return readSavedSession();
  try {
    const token = sessionStorage.getItem(SESSION_TOKEN_KEY)?.trim() ?? '';
    if (token) return token;
    // A staff device keeps its 5-day session across tabs (each NFC tap opens a new tab).
    const staff = localStorage.getItem('qracon.staff.session')?.trim() ?? '';
    const restored = staff || readSavedSession();
    if (restored) sessionStorage.setItem(SESSION_TOKEN_KEY, restored);
    return restored;
  } catch {
    // sessionStorage can be blocked while localStorage still works: keep the saved sign-in usable.
    sessionStorageUnavailable = true;
    return readSavedSession();
  }
}

// Encyclopedia unlocks come from submitted quizzes (docs/12 §4.3): a quiz unlocks its session page and every
// knowledge category its keywords cover. The NFC page stays locked until fragment collection exists.
let quizAttempted: Set<string> | null = null;
async function loadQuizAttempts(token: string) {
  try {
    const response = await apiRequest('/api/me/quiz-attempts', token);
    quizAttempted = response.ok ? new Set(await response.json() as string[]) : null;
  } catch {
    quizAttempted = null;
  }
}
// Poster collection (2026-12-01): a topic unlocks when its poster tag is tapped; a PART when all its topics are.
let posterScans: Set<string> = new Set();
// After the event closes (admin switch 會後成果回顧) every full poster is shown, scanned or not.
let postEventOpen = false;
async function loadPosterScans(token: string) {
  try {
    const response = await apiRequest('/api/me/posters', token);
    if (response.ok) posterScans = new Set(await response.json() as string[]);
  } catch { /* keep previous */ }
  try {
    const status = await fetch(new URL('/api/post-event/status', API_BASE_URL), { cache: 'no-store', credentials: 'omit' });
    if (status.ok) postEventOpen = Boolean((await status.json()).enabled);
  } catch { /* keep previous */ }
}
// The full exhibition poster of a topic: shown once its poster was scanned (everyone after the event).
function posterPreviewHtml(entryId: string) {
  if (!/^(0[1-9]|1[0-5])$/.test(entryId) || !(posterScans.has(entryId) || postEventOpen)) return '';
  const src = `${import.meta.env.BASE_URL}posters/${entryId}.webp`;
  return `<section class="guide-poster"><h4>完整海報</h4><a href="${src}" target="_blank" rel="noopener"><img src="${src}" alt="第 ${entryId} 張海報完整內容" loading="lazy" /></a><p>點圖片可以放大查看。</p></section>`;
}
function guideTopics(partId: string) {
  return quantumGuideEntries.filter((entry) => entry.parent === partId).map((entry) => entry.id as string);
}
function guideUnlocked(entryId: string) {
  const entry = quantumGuideEntries.find(({ id }) => id === entryId);
  if (!entry) return false;
  if (entry.parent) return posterScans.has(entryId);
  return guideTopics(entryId).every((id) => posterScans.has(id));
}
let pendingGuideEntry: string | null = null;
function demoCategoryState(entryId: string): 'unlocked' | 'locked' {
  const done = quizAttempted ?? new Set<string>();
  const concept = concepts.find((entry) => entry.id === entryId);
  if (!concept) return 'locked';
  if (concept.session) return done.has(concept.session) ? 'unlocked' : 'locked';
  if (!conceptTone(entryId)) return 'locked';
  const keywordMap = sessionKeywordCategories();
  return [...done].some((session) => keywordMap[session]?.has(concept.name)) ? 'unlocked' : 'locked';
}
function sessionKeywordCategories() {
  const map: Record<string, Set<string>> = {};
  for (const [session, list] of Object.entries(sessionKeywordData.sessions as Record<string, { category: string }[]>)) {
    map[session] = new Set(list.map((item) => item.category));
  }
  return map;
}

function demoCategoryStatus(state: 'unlocked' | 'locked' | null) {
  if (state === 'unlocked') return '<span class="catalog-status is-earned demo-unlock-status">✓ 已解鎖</span>';
  return '';
}

function clearSessionToken() {
  try {
    sessionStorage.removeItem(SESSION_TOKEN_KEY);
    try { localStorage.removeItem('qracon.staff.session'); localStorage.removeItem(ATTENDEE_SESSION_KEY); } catch { /* ignore */ }
    setCheckins(null);
    sessionStorageUnavailable = false;
    return true;
  } catch {
    sessionStorageUnavailable = true;
    return false;
  }
}

type SessionRole = 'attendee' | 'worker' | 'admin' | 'unknown';
let sessionRole: { token: string; role: SessionRole; demoAttendee: boolean; crew?: boolean; super?: boolean; agenda?: boolean; targets?: string[] } | null = null;
let sessionRoleInFlight: { token: string; promise: Promise<SessionRole | null> } | null = null;
const WORKER_SESSION_TOKEN_KEY = 'qracon.worker.session';

function currentRole(): SessionRole | null {
  const token = readSessionToken();
  return token && sessionRole?.token === token ? sessionRole.role : null;
}

function currentStaffRole(): 'worker' | 'admin' | null {
  const role = currentRole();
  if (role === 'worker' || role === 'admin') return role;
  // Crew members play as attendees but also get the staff functions.
  return role === 'attendee' && sessionRole?.crew ? 'worker' : null;
}
function isSuperAdmin() { return currentRole() !== null && sessionRole?.super === true; }

// Guests see the public menu plus 登入; signed-in users get every feature instead of 登入.
function syncMenuAuth(signedIn: boolean) {
  document.querySelectorAll<HTMLButtonElement>('[data-requires-login]').forEach((entry) => { entry.hidden = !signedIn; });
  document.querySelectorAll<HTMLButtonElement>('[data-auth-entry="login"]').forEach((entry) => { entry.hidden = signedIn; });
}

function syncStaffEntries() {
  const role = currentStaffRole();
  // A limited host (one game only) sees just 登錄參與 and 登出.
  const limited = Boolean(sessionRole?.targets?.length);
  document.querySelectorAll<HTMLButtonElement>('[data-staff-entry]').forEach((entry) => {
    if (limited) { entry.hidden = !['worker', 'logout'].includes(entry.dataset.staffEntry ?? ''); return; }
    if (entry.hasAttribute('data-super-only')) { entry.hidden = !isSuperAdmin(); return; }
    entry.hidden = !(role === 'admin' || (role === 'worker' && entry.dataset.staffEntry !== 'admin' && !entry.hasAttribute('data-admin-only')));
  });
}

// Ask the server which role the current session has. Roles are reloaded from the database on every call,
// so navigation never relies on client-side claims; unknown or failed lookups fall back to the attendee view.
function refreshSessionRole(token: string): Promise<SessionRole | null> {
  if (sessionRole?.token === token) return Promise.resolve(sessionRole.role);
  if (sessionRoleInFlight?.token === token) return sessionRoleInFlight.promise;
  const promise = (async (): Promise<SessionRole | null> => {
    const endpoint = apiEndpoint('/api/auth/session');
    let role: SessionRole = 'unknown';
    let demoAttendee = false;
    let crew = false;
    let superAdmin = false;
    let agenda = false;
    let targets: string[] = [];
    if (endpoint) {
      try {
        const response = await fetch(endpoint, {
          method: 'GET', cache: 'no-store', credentials: 'omit', redirect: 'error',
          headers: { Accept: 'application/json', Authorization: `Bearer ${token}` },
        });
        if (response.status === 401) {
          if (readSessionToken() === token && clearSessionToken()) syncProfileEntry();
          return null;
        }
        if (response.ok) {
          let payload: unknown;
          try { payload = await response.json(); } catch { payload = null; }
          const session = payload && typeof payload === 'object' ? payload as { role?: unknown; demoAttendee?: unknown; crew?: unknown; super?: unknown; agenda?: unknown; targets?: unknown } : null;
          const value = session?.role;
          demoAttendee = session?.demoAttendee === true;
          crew = session?.crew === true;
          superAdmin = session?.super === true;
          agenda = session?.agenda === true;
          targets = Array.isArray(session?.targets) ? (session!.targets as unknown[]).filter((t): t is string => typeof t === 'string') : [];
          if (value === 'attendee' || value === 'worker' || value === 'admin') role = value;
        }
      } catch {
        role = 'unknown';
      }
    }
    if (readSessionToken() !== token) return null;
    sessionRole = { token, role, demoAttendee, crew, super: superAdmin, agenda, targets };
    try {
      if (role === 'worker' || role === 'admin' || crew) localStorage.setItem('qracon.staff.session', token);
      else if (role === 'attendee') localStorage.removeItem('qracon.staff.session');
    } catch { /* new-tab card taps fall back to the badge page */ }
    syncProfileEntry();
    return role;
  })();
  sessionRoleInFlight = { token, promise };
  void promise.finally(() => {
    if (sessionRoleInFlight?.promise === promise) sessionRoleInFlight = null;
  });
  return promise;
}

async function startSession(token: string) {
  const role = await refreshSessionRole(token);
  void refreshCompactProfile(token);
  if (role === 'attendee' || role === 'worker' || role === 'admin') void refreshCheckins(token);
  if (dialog.open && isProfileDialog() && readSessionToken() === token) renderProfilePanel();
}

// Staff-only dock button: revoke the session on the server, clear it on this phone, and return to the signed-out map.
async function staffLogout() {
  if (logoutInProgress) return;
  const token = readSessionToken();
  if (!confirm('要登出這支手機的工作人員帳號嗎？登出後需要再感應吊牌登入。')) return;
  logoutInProgress = true;
  if (token) await revokeSession(token);
  try { sessionStorage.removeItem(WORKER_SESSION_TOKEN_KEY); } catch { /* ignore */ }
  clearSessionToken();
  logoutInProgress = false;
  window.location.reload();
}

function openStaffEntry(entry: HTMLButtonElement) {
  if (entry.dataset.staffEntry === 'logout') { void staffLogout(); return; }
  const href = entry.dataset.staffHref;
  const token = readSessionToken();
  if (!href || !currentStaffRole() || !token) return;
  // The scanner page keeps its own per-tab session key; hand the verified session over so staff need not sign in twice.
  if (entry.dataset.staffEntry !== 'admin') {
    try { sessionStorage.setItem(WORKER_SESSION_TOKEN_KEY, token); } catch { /* The scanner page will show the NFC sign-in instructions. */ }
  }
  window.location.assign(href);
}

function syncProfileEntry() {
  const token = readSessionToken();
  syncMenuAuth(Boolean(token));
  profileEntry.disabled = !token;
  profileEntry.classList.toggle('is-guest', !token);
  if (!token) {
    profileCache = null;
    sessionRole = null;
    syncStaffEntries();
    profileEntry.innerHTML = '<span class="profile-entry-avatar is-guest" aria-hidden="true"><svg viewBox="0 0 24 24"><circle cx="12" cy="9" r="4" /><path d="M4.5 20.5c1.2-3.6 4-5.5 7.5-5.5s6.3 1.9 7.5 5.5" /></svg></span><span class="profile-card-main"><span class="profile-card-name"><strong>尚未登入</strong><span class="profile-card-level is-empty">—</span></span><span class="profile-card-progress"><progress max="3" value="0"></progress><small>從右下角探索選單登入，開始累積進度</small></span></span><span class="profile-card-stats"><span><b>—</b><small>QXP</small></span><span><b>—</b><small>抽獎券</small></span></span>';
    profileEntry.setAttribute('aria-label', '目前未登入，可從探索選單登入');
    if (dialog.open && title.textContent === '個人檔案') title.textContent = '登入';
    return;
  }
  if (isProfileDialog() && title.textContent === '登入') title.textContent = '個人檔案';
  syncStaffEntries();
  const profile = profileCache?.token === token ? profileCache.profile : null;
  const avatarId = profile && isAvatarId(profile.avatarId) ? profile.avatarId : 'quantum-scout';
  if (!profile) {
    profileEntry.innerHTML = `<img class="profile-entry-avatar ${avatarThemeClasses[avatarId]}" src="${avatarImageUrl(avatarId)}" alt=""><span class="profile-card-main"><strong>個人檔案</strong><span>正在讀取探索進度…</span></span><span class="profile-card-open" aria-hidden="true">›</span>`;
  } else {
    const format = new Intl.NumberFormat('zh-TW');
    profileEntry.innerHTML = `<img class="profile-entry-avatar ${avatarThemeClasses[avatarId]}" src="${avatarImageUrl(avatarId)}" alt=""><span class="profile-card-main"><span class="profile-card-name"><strong>${esc(profile.displayName)}</strong>${roleTag()}${levelStamp(profile.level)}</span><span class="profile-card-progress"><progress max="50" value="${profile.qxpTowardNextTicket}" aria-label="下一張抽獎券的 QXP 進度"></progress><small>下一張券 ${format.format(profile.qxpTowardNextTicket)}／50 QXP</small></span></span><span class="profile-card-stats"><span><b>${format.format(profile.qxp)}</b><small>QXP</small></span><span><b>${format.format(profile.lotteryTicketCount)}</b><small>抽獎券</small></span></span>`;
  }
  profileEntry.setAttribute('aria-label', profile
    ? `開啟個人檔案，探索等級 ${profile.level}，${profile.qxp} QXP`
    : '開啟個人檔案與登出');
}

type ParticipantProfile = {
  displayName: string;
  school: string | null;
  avatarId: string;
  level: 'Q' | 'S' | 'SS' | 'SSS';
  qualifyingActivityCount: number;
  nextLevel: 'S' | 'SS' | 'SSS' | null;
  activitiesToNextLevel: number;
  qxp: number;
  lotteryTicketCount: number;
  qxpTowardNextTicket: number;
  qxpToNextTicket: number;
};

let profileRequestSequence = 0;
let profileCache: { token: string; profile: ParticipantProfile; fetchedAt: number } | null = null;
let profileLoadInFlight: { token: string; promise: Promise<ProfileLoadResult> } | null = null;
let avatarCatalogCache: AvatarOption[] | null = null;
let avatarCatalogLoadInFlight: { token: string; promise: Promise<AvatarCatalogResult> } | null = null;
let avatarUpdateInProgress = false;

type ProfileLoadResult = { profile: ParticipantProfile } | { error: string; expired?: boolean; cleared?: boolean };
type AvatarOption = { id: AvatarId; name: string };
type AvatarCatalogResult = { avatars: AvatarOption[] } | { error: string; expired?: boolean; cleared?: boolean };

function isAvatarCatalog(value: unknown): value is { avatars: AvatarOption[] } {
  if (!value || typeof value !== 'object' || !Array.isArray((value as { avatars?: unknown }).avatars)) return false;
  const avatars = (value as { avatars: unknown[] }).avatars;
  if (avatars.length !== AVATAR_IDS.length) return false;
  const ids = new Set<string>();
  return avatars.every((entry) => {
    if (!entry || typeof entry !== 'object') return false;
    const avatar = entry as { id?: unknown; name?: unknown };
    if (!isAvatarId(avatar.id) || typeof avatar.name !== 'string' || avatar.name.trim().length === 0 || avatar.name.length > 60 || ids.has(avatar.id)) return false;
    ids.add(avatar.id);
    return true;
  });
}

async function loadParticipantProfile(token: string): Promise<ProfileLoadResult> {
  if (profileCache?.token === token && Date.now() - profileCache.fetchedAt < 15_000) return { profile: profileCache.profile };
  if (profileLoadInFlight?.token === token) return profileLoadInFlight.promise;

  const promise = (async (): Promise<ProfileLoadResult> => {
    const endpoint = apiEndpoint('/api/me');
    if (!endpoint) return { error: '個人檔案服務尚未設定安全的 API 網址。' };
    try {
      const response = await fetch(endpoint, {
        method: 'GET', cache: 'no-store', credentials: 'omit', redirect: 'error',
        headers: { Accept: 'application/json', Authorization: `Bearer ${token}` },
      });
      if (response.status === 401) {
        const cleared = readSessionToken() === token ? clearSessionToken() : false;
        if (cleared) syncProfileEntry();
        return { error: cleared ? '登入工作階段已逾期，請重新登入。' : '登入工作階段已逾期。', expired: true, cleared };
      }
      if (response.status === 403) return { error: '此帳號目前沒有參加者個人檔案權限。' };
      if (response.status === 503) return { error: '個人檔案資料尚未就緒；活動截止後需先建立結算快照。' };
      if (!response.ok) return { error: '目前無法載入個人檔案，請稍後再試。' };
      let payload: unknown;
      try { payload = await response.json(); } catch { payload = null; }
      if (!isParticipantProfile(payload)) return { error: '個人檔案服務回應格式不正確，請稍後再試。' };
      if (readSessionToken() === token) {
        profileCache = { token, profile: payload, fetchedAt: Date.now() };
        syncProfileEntry();
      }
      return { profile: payload };
    } catch {
      return { error: '目前無法連線至個人檔案服務，請檢查網路後重試。' };
    }
  })();
  profileLoadInFlight = { token, promise };
  void promise.then(() => {
    if (profileLoadInFlight?.promise === promise) profileLoadInFlight = null;
  });
  return promise;
}

async function refreshCompactProfile(token: string) {
  const result = await loadParticipantProfile(token);
  if (readSessionToken() !== token) return;
  if ('profile' in result) {
    syncProfileEntry();
    announceLevelUp(result.profile.displayName, result.profile.level, result.profile.lotteryTicketCount);
  }
}
// A higher level than the one last seen on this phone pops up once (the first look only records the level).
const LEVEL_RANK = ['Q', 'S', 'SS', 'SSS'];
function announceLevelUp(name: string, level: string, tickets: number) {
  try {
    const key = `qracon.level.seen:${name}`;
    const seen = localStorage.getItem(key);
    localStorage.setItem(key, level);
    if (seen && LEVEL_RANK.indexOf(level) > LEVEL_RANK.indexOf(seen)) {
      showAchievement({ title: `升級了！現在是 ${level} 級`, body: `你的探索等級從 ${seen} 升到 ${level}，抽獎券共 ${tickets} 張。繼續探索，把更多小島點亮吧。`, badge: level });
    }
  } catch { /* storage unavailable: skip the popup */ }
}

function renderProfilePanel(errorMessage = '', statusMessage = '', pending = false) {
  const requestSequence = ++profileRequestSequence;
  const token = readSessionToken();
  const role = currentRole();
  if (token && !role && !errorMessage && !pending) {
    content.innerHTML = `<div class="profile-panel panel-intro"><p class="eyebrow">YOUR PROFILE / 個人檔案</p><h3>正在確認登入身分…</h3>${statusMessage ? `<p class="auth-status" role="status">${esc(statusMessage)}</p>` : ''}</div>`;
    void startSession(token);
    return;
  }
  if (token) {
    content.innerHTML = `<div class="profile-panel panel-intro"><p class="eyebrow">YOUR PROFILE / 個人檔案</p><h3>${errorMessage ? '無法載入探索紀錄' : '正在讀取你的探索紀錄…'}</h3><p class="auth-status" role="status">資料只會顯示目前登入者本人；活動截止後依最近一次結算快照呈現。</p>${errorMessage ? `<p class="auth-error" role="alert">${esc(errorMessage)}</p><button class="task-retry" type="button" data-profile-retry>重新載入個人檔案</button>` : ''}${statusMessage ? `<p class="auth-status" role="status">${esc(statusMessage)}</p>` : ''}</div>`;
    if (!pending && !errorMessage) void requestParticipantProfile(token, requestSequence);
    return;
  }
  content.innerHTML = `<div class="profile-panel panel-intro"><p class="eyebrow">LOGIN / 登入</p><p>用手機背面碰一下 NFC 吊牌，即可登入。沒有吊牌時，改用手機相機掃描你的 QR 卡。</p>${statusMessage ? `<p class="auth-status" role="status">${esc(statusMessage)}</p>` : ''}</div>`;
}

function isParticipantProfile(value: unknown): value is ParticipantProfile {
  if (!value || typeof value !== 'object') return false;
  const profile = value as Partial<ParticipantProfile>;
  const validCount = (entry: unknown): entry is number => typeof entry === 'number' && Number.isSafeInteger(entry) && entry >= 0;
  return typeof profile.displayName === 'string' && profile.displayName.length > 0 && profile.displayName.length <= 200
    && (profile.school === null || (typeof profile.school === 'string' && profile.school.length <= 200))
    && typeof profile.avatarId === 'string' && profile.avatarId.length > 0 && profile.avatarId.length <= 128
    && ['Q', 'S', 'SS', 'SSS'].includes(String(profile.level))
    && (profile.nextLevel === null || ['S', 'SS', 'SSS'].includes(String(profile.nextLevel)))
    && validCount(profile.qualifyingActivityCount)
    && validCount(profile.activitiesToNextLevel)
    && validCount(profile.qxp)
    && validCount(profile.lotteryTicketCount)
    && validCount(profile.qxpTowardNextTicket)
    && profile.qxpTowardNextTicket < 50
    && validCount(profile.qxpToNextTicket)
    && profile.qxpToNextTicket >= 1
    && profile.qxpToNextTicket <= 50;
}

function renderParticipantProfile(profile: ParticipantProfile, token: string, requestSequence: number, statusMessage = '') {
  if (!dialog.open || !isProfileDialog() || readSessionToken() !== token || profileRequestSequence !== requestSequence) return;
  const displayName = esc(profile.displayName);
  const school = profile.school ? esc(profile.school) : '';
  const number = (value: number) => new Intl.NumberFormat('zh-TW').format(value);
  const currentAvatarId = isAvatarId(profile.avatarId) ? profile.avatarId : null;
  const displayAvatarId = currentAvatarId ?? 'quantum-scout';
  content.innerHTML = `<div class="profile-panel panel-intro"><p class="eyebrow">YOUR PROFILE / 個人檔案</p><div class="profile-identity"><img class="profile-avatar ${avatarThemeClasses[displayAvatarId]}" src="${avatarImageUrl(displayAvatarId)}" alt=""><div><h3>${displayName}${roleTag()}</h3><p>${school}</p></div></div><section class="profile-stat identity-section"><div class="profile-stat-heading"><strong>我的身分 QR Code</strong></div><div class="identity-qr" data-identity-qr><p class="avatar-loading" role="status">正在產生…</p></div></section><section class="profile-stat avatar-section"><div class="profile-stat-heading"><strong>冒險頭像</strong><span>選擇一款 QRACON 貓咪</span></div><div class="avatar-picker" id="avatar-picker" aria-live="polite"><p class="avatar-loading" role="status">正在載入頭像目錄…</p></div></section><section class="profile-stat"><div class="profile-stat-heading exploration-level-heading"><strong>探索等級</strong>${levelStamp(profile.level)}</div><p>累積 <strong>${number(profile.qxp)} QXP</strong></p><p id="profile-xp-progress-label">下一張抽獎券 ${number(profile.qxpTowardNextTicket)}／50 QXP</p><progress max="50" value="${profile.qxpTowardNextTicket}" aria-labelledby="profile-xp-progress-label"></progress></section><div class="profile-ticket"><span>目前抽獎券</span><strong>${number(profile.lotteryTicketCount)} 張</strong></div><section class="profile-stat"><div class="profile-stat-heading"><strong>學習心得</strong><span>匯出本人心得</span></div><div class="export-actions"><button class="task-retry" type="button" data-export="pdf">下載 PDF</button><button class="task-retry" type="button" data-export="md">下載 MD</button></div><p class="auth-status" role="status" data-export-status></p></section>${statusMessage ? `<p class="auth-status" role="status">${esc(statusMessage)}</p>` : ''}</div>`;
  void refreshIdentityQr(token);
  void renderAvatarPicker(token, requestSequence, currentAvatarId);
  void mountNotificationBox(content);
}



// Rotating personal identity QR in the profile; refreshes until the profile panel goes away.
let identityTimer = 0;
async function refreshIdentityQr(token: string) {
  window.clearTimeout(identityTimer);
  const box = content.querySelector<HTMLElement>('[data-identity-qr]');
  if (!box || readSessionToken() !== token) return;
  let wait = 5000;
  try {
    const response = await apiRequest('/api/me/identity-code', token);
    if (!response.ok) throw new Error('identity');
    const { text, refreshMs } = await response.json();
    if (content.querySelector('[data-identity-qr]') !== box) return;
    box.innerHTML = qrSvg(text, '我的身分 QR Code');
    wait = Math.max(500, refreshMs + 100);
  } catch {
    box.innerHTML = '<p class="auth-error" role="alert">暫時無法產生身分 QR Code，稍後自動重試。</p>';
  }
  identityTimer = window.setTimeout(() => void refreshIdentityQr(token), wait);
}

async function requestParticipantProfile(token: string, requestSequence: number) {
  const result = await loadParticipantProfile(token);
  if (profileRequestSequence !== requestSequence || !dialog.open || !isProfileDialog()) return;
  if ('expired' in result && result.expired && result.cleared) {
    renderProfilePanel(result.error);
    return;
  }
  if (readSessionToken() !== token) return;
  if ('profile' in result) renderParticipantProfile(result.profile, token, requestSequence);
  else renderProfilePanel(result.error, '', result.expired ? !result.cleared : true);
}

async function loadAvatarCatalog(token: string): Promise<AvatarCatalogResult> {
  if (avatarCatalogCache) return { avatars: avatarCatalogCache };
  if (avatarCatalogLoadInFlight?.token === token) return avatarCatalogLoadInFlight.promise;
  const promise = (async (): Promise<AvatarCatalogResult> => {
    const endpoint = apiEndpoint('/api/me/avatars');
    if (!endpoint) return { error: '頭像目錄尚未設定安全的 API 網址。' };
    try {
      const response = await fetch(endpoint, {
        method: 'GET', cache: 'no-store', credentials: 'omit', redirect: 'error',
        headers: { Accept: 'application/json', Authorization: `Bearer ${token}` },
      });
      if (response.status === 401) {
        const cleared = readSessionToken() === token ? clearSessionToken() : false;
        if (cleared) syncProfileEntry();
        return { error: '登入工作階段已逾期，請重新登入。', expired: true, cleared };
      }
      if (response.status === 403) return { error: '此帳號目前沒有頭像選擇權限。' };
      if (!response.ok) return { error: '目前無法載入頭像目錄，請稍後再試。' };
      let payload: unknown;
      try { payload = await response.json(); } catch { payload = null; }
      if (!isAvatarCatalog(payload)) return { error: '頭像目錄回應格式不正確。' };
      avatarCatalogCache = payload.avatars;
      return { avatars: payload.avatars };
    } catch {
      return { error: '目前無法連線至頭像目錄，請檢查網路後重試。' };
    }
  })();
  avatarCatalogLoadInFlight = { token, promise };
  void promise.then(() => { if (avatarCatalogLoadInFlight?.promise === promise) avatarCatalogLoadInFlight = null; });
  return promise;
}

async function renderAvatarPicker(token: string, requestSequence: number, currentAvatarId: AvatarId | null) {
  const picker = content.querySelector<HTMLElement>('#avatar-picker');
  if (!picker) return;
  const result = await loadAvatarCatalog(token);
  if (profileRequestSequence !== requestSequence || !dialog.open || !isProfileDialog()) return;
  if (!('avatars' in result)) {
    if (result.expired && result.cleared) {
      renderProfilePanel(result.error);
      return;
    }
    if (readSessionToken() !== token) return;
    picker.innerHTML = `<p class="auth-error" role="alert">${esc(result.error)}</p><button class="task-retry" type="button" data-avatar-refresh>重新載入頭像目錄</button>`;
    return;
  }
  if (readSessionToken() !== token) return;
  const selectionNotice = currentAvatarId
    ? ''
    : '<p class="avatar-legacy-note" role="status">目前頭像已不在系統目錄，請選擇一款可用頭像。</p>';
  const options = result.avatars.map((avatar) => {
    const selected = currentAvatarId === avatar.id;
    const theme = avatarThemeClasses[avatar.id];
    return `<button class="avatar-option ${theme}${selected ? ' is-selected' : ''}" type="button" data-avatar-id="${avatar.id}" aria-pressed="${selected}" aria-label="${selected ? '目前使用：' : '選擇：'}${esc(avatar.name)}"${avatarUpdateInProgress ? ' disabled' : ''}><img src="${avatarImageUrl(avatar.id)}" alt=""><span>${esc(avatar.name)}</span>${selected ? '<small>目前使用</small>' : ''}</button>`;
  }).join('');
  picker.innerHTML = `${selectionNotice}<div class="avatar-grid">${options}</div>`;
}

async function updateParticipantAvatar(avatarId: AvatarId) {
  if (avatarUpdateInProgress) return;
  const token = readSessionToken();
  const cached = profileCache?.token === token ? profileCache : null;
  if (!token || !cached || cached.profile.avatarId === avatarId) return;
  const endpoint = apiEndpoint('/api/me/avatar');
  if (!endpoint) {
    renderParticipantProfile(cached.profile, token, profileRequestSequence, '頭像服務尚未設定安全的 API 網址。');
    return;
  }
  avatarUpdateInProgress = true;
  const picker = content.querySelector<HTMLElement>('#avatar-picker');
  picker?.setAttribute('aria-busy', 'true');
  picker?.querySelectorAll<HTMLButtonElement>('[data-avatar-id]').forEach((button) => { button.disabled = true; });
  try {
    const response = await fetch(endpoint, {
      method: 'PATCH', cache: 'no-store', credentials: 'omit', redirect: 'error',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
      body: JSON.stringify({ avatarId }),
    });
    if (readSessionToken() !== token || !dialog.open || !isProfileDialog()) return;
    if (response.status === 401) {
      const cleared = clearSessionToken();
      syncProfileEntry();
      renderProfilePanel(cleared ? '登入工作階段已逾期，請重新登入。' : '無法清除此分頁的登入資料，請關閉分頁後重新登入。', '', !cleared);
      return;
    }
    let statusMessage = '';
    if (response.status === 400) statusMessage = '這款頭像不在目前目錄內，請重新載入後選擇。';
    else if (response.status === 403) statusMessage = '此帳號目前沒有變更頭像的權限。';
    else if (response.status === 503) statusMessage = '頭像服務暫時無法使用，請稍後再試。';
    else if (!response.ok) statusMessage = '目前無法更新頭像，請稍後再試。';
    else {
      let payload: unknown;
      try { payload = await response.json(); } catch { payload = null; }
      if (!payload || typeof payload !== 'object' || (payload as { avatarId?: unknown }).avatarId !== avatarId) {
        statusMessage = '頭像服務回應格式不正確，請重新載入個人檔案。';
      } else {
        const updated = { ...cached.profile, avatarId };
        profileCache = { token, profile: updated, fetchedAt: Date.now() };
        syncProfileEntry();
        statusMessage = '頭像已更新。';
      }
    }
    renderParticipantProfile(profileCache?.token === token ? profileCache.profile : cached.profile, token, profileRequestSequence, statusMessage);
  } catch {
    if (readSessionToken() === token && dialog.open && isProfileDialog()) {
      renderParticipantProfile(cached.profile, token, profileRequestSequence, '目前無法連線至頭像服務，請稍後再試。');
    }
  } finally {
    avatarUpdateInProgress = false;
    const updatedProfile = profileCache?.token === token ? profileCache.profile : cached.profile;
    if (readSessionToken() === token && dialog.open && isProfileDialog()) {
      void renderAvatarPicker(token, profileRequestSequence, isAvatarId(updatedProfile.avatarId) ? updatedProfile.avatarId : null);
    }
  }
}

function renderNoticePanel() {
  const token = readSessionToken();
  if (token) {
    content.innerHTML = `<div class="panel-intro"><p class="eyebrow">NOTICE / 05</p><h3>大會公告</h3><p class="auth-status" role="status">讀取公告中…</p></div>`;
    void (async () => {
      let items: { title: string; bodyMarkdown: string; publishedAt: string; isPinned: boolean }[] = [];
      try { const r = await apiRequest('/api/announcements', token); if (r.ok) items = await r.json(); } catch { /* keep empty */ }
      if (!dialog.open || title.textContent !== '公告') return;
      const when = new Intl.DateTimeFormat('zh-TW', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: 'Asia/Taipei' });
      const list = items.map((a) => `<article class="notice-item${a.isPinned ? ' is-pinned' : ''}"><p class="notice-meta">${a.isPinned ? '置頂・' : ''}${esc(when.format(new Date(a.publishedAt)))}</p><h4>${esc(a.title)}</h4><p>${esc(a.bodyMarkdown).replace(/\n/g, '<br>')}</p></article>`).join('');
      content.innerHTML = `<div class="panel-intro"><p class="eyebrow">NOTICE / 05</p><h3>大會公告</h3>${list || '<p>目前沒有公告，有最新消息時會顯示在這裡。</p>'}</div>`;
    })();
    return;
  }
  content.innerHTML = `<div class="panel-intro"><p class="eyebrow">NOTICE / 05</p><h3>大會公告</h3><p>完成參加者驗證並登入後，即可瀏覽參加者公告。</p><button class="action-link" type="button" data-open-profile>前往登入 <span aria-hidden="true">↗</span></button></div>`;
}

let logoutInProgress = false;
let sessionStorageUnavailable = false;

type RevokeResult = 'revoked' | 'inactive' | 'failed';

async function revokeSession(token: string): Promise<RevokeResult> {
  const endpoint = apiEndpoint('/api/auth/logout');
  if (!endpoint) return 'failed';
  try {
    const response = await fetch(endpoint, {
      method: 'POST',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Authorization: `Bearer ${token}`, Accept: 'application/json' },
    });
    if (response.status === 204) return 'revoked';
    if (response.status === 401) return 'inactive';
    return 'failed';
  } catch {
    return 'failed';
  }
}

async function logout() {
  if (logoutInProgress) return;
  const token = readSessionToken();
  if (!token) {
    renderProfilePanel();
    syncProfileEntry();
    return;
  }

  logoutInProgress = true;
  renderProfilePanel('', '正在撤銷登入 session…', true);
  const revokeResult = await revokeSession(token);
  const cleared = clearSessionToken();
  syncProfileEntry();
  logoutInProgress = false;
  if (dialog.open && isProfileDialog()) {
    const revokeMessage = revokeResult === 'revoked'
      ? '伺服器已撤銷目前 session'
      : revokeResult === 'inactive'
        ? '伺服器回報目前 session 已失效'
        : '伺服器未確認撤銷 session';
    const statusMessage = !cleared
      ? `${revokeMessage}；瀏覽器無法清除此分頁的登入資料，請關閉此分頁。`
      : revokeResult === 'revoked'
        ? '已登出，伺服器已撤銷目前 session。'
        : revokeResult === 'inactive'
          ? '已從此分頁登出；伺服器回報原 session 已失效。'
          : '已從此分頁登出，但伺服器未確認撤銷；原 session 仍受 12 小時期限限制。';
    renderProfilePanel(cleared ? '' : '無法清除此分頁的登入資料，請關閉分頁後重新登入。', statusMessage);
    const nextFocus = content.querySelector<HTMLInputElement>('[data-initial-focus]')
      ?? content.querySelector<HTMLButtonElement>('[data-logout]');
    nextFocus?.focus();
  }
}

function taskAvailabilityLabel(status: TaskAvailability) {
  return status === 'available' ? '開放中' : status === 'upcoming' ? '尚未開放' : '已關閉';
}

function taskProgressLabel(progress: TaskProgress) {
  return progress === 'completed' ? '已完成' : progress === 'in_progress' ? '進行中' : '尚未開始';
}

function isTaskOverview(value: unknown): value is TaskOverview {
  if (!value || typeof value !== 'object') return false;
  const overview = value as Partial<TaskOverview>;
  if (typeof overview.serverTime !== 'string' || !Number.isFinite(Date.parse(overview.serverTime)) || !Array.isArray(overview.tasks)) return false;
  if (overview.nextTransitionAt !== null && (typeof overview.nextTransitionAt !== 'string' || !Number.isFinite(Date.parse(overview.nextTransitionAt)))) return false;
  return overview.tasks.every((task) => {
    if (!task || typeof task !== 'object') return false;
    const item = task as Partial<ServerTask>;
    return typeof item.id === 'string'
      && typeof item.iconKey === 'string'
      && typeof item.title === 'string'
      && typeof item.qxpReward === 'number'
      && Number.isFinite(item.qxpReward)
      && typeof item.listPosition === 'number'
      && Number.isInteger(item.listPosition)
      && typeof item.description === 'string'
      && typeof item.completionMethod === 'string'
      && typeof item.locationLabel === 'string'
      && typeof item.locationDetail === 'string'
      && (item.mapNodeId === null || typeof item.mapNodeId === 'string')
      && typeof item.difficulty === 'number'
      && Number.isInteger(item.difficulty)
      && item.difficulty >= 1
      && item.difficulty <= 3
      && typeof item.methodIsSpoiler === 'boolean'
      && ['upcoming', 'available', 'closed'].includes(item.openStatus ?? '')
      && ['not_started', 'in_progress', 'completed'].includes(item.progress ?? '');
  });
}

function renderTaskPanel() {
  stopTaskView();
  taskOverviewCache = null;
  taskFocusReturnId = null;
  taskRefreshFocusReturn = false;
  const token = readSessionToken();
  if (!token) {
    content.innerHTML = `<div class="panel-intro task-guest"><p class="eyebrow">YOUR QUEST / 02</p><h3>每一步，都是新的發現。</h3><p>登入後即可查看現場任務、開放時間與個人進度；公開議程仍可在登入前瀏覽。</p><button class="action-link" type="button" data-open-profile>前往登入 <span aria-hidden="true">↗</span></button><button class="task-agenda-link" type="button" data-open-agenda>瀏覽公開議程</button></div>`;
    return;
  }
  content.innerHTML = `<p class="task-message" role="status" aria-live="polite">正在載入任務清單…</p>`;
  void requestTaskOverview();
}

function scheduleTaskRefresh(overview: TaskOverview) {
  if (taskRefreshTimer !== undefined) window.clearTimeout(taskRefreshTimer);
  taskRefreshTimer = undefined;
  if (!overview.nextTransitionAt) return;
  const serverTime = Date.parse(overview.serverTime);
  const nextTransition = Date.parse(overview.nextTransitionAt);
  if (!Number.isFinite(serverTime) || !Number.isFinite(nextTransition) || nextTransition <= serverTime) return;
  const delay = Math.min(nextTransition - serverTime + 500, 2_147_000_000);
  taskRefreshTimer = window.setTimeout(() => {
    if (dialog.open && title.textContent === '任務') void requestTaskOverview();
  }, delay);
}

function renderTaskOverview(overview: TaskOverview, focusTaskId: string | null = null) {
  const activeElement = document.activeElement;
  const previousFocusWasInside = activeElement instanceof Element && content.contains(activeElement);
  const previousTaskId = previousFocusWasInside
    ? activeElement.closest<HTMLButtonElement>('[data-task-id]')?.dataset.taskId ?? null
    : null;
  const previousFocusWasRefresh = previousFocusWasInside && activeElement instanceof HTMLButtonElement && activeElement.hasAttribute('data-task-refresh');
  const focusTargetId = focusTaskId ?? taskFocusReturnId ?? previousTaskId;
  taskOverviewCache = overview;
  const cards = overview.tasks.map((task) => {
    const completedClass = task.progress === 'completed' ? ' is-completed' : '';
    const difficultyLabel = ['簡單', '普通', '困難'][task.difficulty - 1];
    return `<button class="task-card${completedClass}" type="button" data-task-id="${esc(task.id)}"><span class="task-card-icon" aria-hidden="true">✳</span><span class="task-card-main"><span class="task-card-heading"><strong>${esc(task.title)}</strong><span class="task-reward">${esc(String(task.qxpReward))} QXP</span></span><span class="task-card-meta"><span class="task-card-place">${esc(task.locationLabel || '地點待確認')}</span><span class="task-difficulty">${difficultyLabel}</span></span><span class="task-card-status"><span class="task-availability is-${esc(task.openStatus)}">${taskAvailabilityLabel(task.openStatus)}</span><span class="task-progress is-${esc(task.progress)}">${taskProgressLabel(task.progress)}</span></span></span><span class="task-card-arrow" aria-hidden="true">›</span></button>`;
  }).join('');
  content.innerHTML = `<div class="panel-intro"><p class="eyebrow">YOUR QUEST / 02</p><h3>選一項任務，開始探索。</h3><p>開放狀態與個人完成進度分開顯示；任務內容由伺服器提供。</p></div><div class="task-list-toolbar"><span>${overview.tasks.length} 項任務</span><button class="task-refresh" type="button" data-task-refresh>重新整理</button></div><div class="task-list">${cards}</div>`;
  const focusTarget = focusTargetId
    ? content.querySelector<HTMLButtonElement>(`[data-task-id="${CSS.escape(focusTargetId)}"]`)
    : null;
  if (focusTarget) focusTarget.focus();
  else if (taskRefreshFocusReturn || previousFocusWasRefresh || (focusTargetId && !focusTarget)) content.querySelector<HTMLButtonElement>('[data-task-refresh]')?.focus();
  taskFocusReturnId = null;
  taskRefreshFocusReturn = false;
}

function renderTaskDetail(task: ServerTask) {
  taskRefreshFocusReturn = false;
  const openLabel = taskAvailabilityLabel(task.openStatus);
  const progressLabel = taskProgressLabel(task.progress);
  const completionMethod = task.completionMethod || '完成方法待確認。';
  const method = task.methodIsSpoiler
    ? `<div class="task-method is-concealed" data-task-method aria-hidden="true">${esc(completionMethod)}</div><button class="task-method-toggle" type="button" data-task-method-toggle aria-expanded="false">顯示完成方法</button>`
    : `<div class="task-method">${esc(completionMethod)}</div>`;
  const hasMapTarget = task.mapNodeId
    ? Boolean(document.querySelector(`[data-map-node="${CSS.escape(task.mapNodeId)}"]`))
    : false;
  const mapAction = hasMapTarget && task.mapNodeId
    ? `<button class="task-map-action" type="button" data-task-map-node="${esc(task.mapNodeId)}">在地圖標示位置</button>`
    : '';
  content.innerHTML = `<button class="task-back" type="button" data-task-back>← 返回任務清單</button><article class="task-detail"><p class="eyebrow">FIELD QUEST / 任務詳情</p><div class="task-detail-heading"><h3>${esc(task.title)}</h3><span class="task-reward">${esc(String(task.qxpReward))} QXP</span></div><div class="task-card-status"><span class="task-availability is-${esc(task.openStatus)}">${openLabel}</span><span class="task-progress is-${esc(task.progress)}">${progressLabel}</span></div><section><h4>任務說明</h4><p>${esc(task.description || '任務說明待確認。')}</p></section><section><h4>完成方法</h4>${method}</section><section><h4>地點</h4><p>${esc(task.locationLabel || '地點待確認')}</p>${task.locationDetail ? `<p class="task-location-detail">${esc(task.locationDetail)}</p>` : ''}${mapAction}</section></article>`;
  content.querySelector<HTMLButtonElement>('[data-task-back]')?.focus();
}

function showTaskLoadError(message: string, retryable = true, offerLogin = false) {
  content.innerHTML = `<div class="task-error" role="alert"><p>${esc(message)}</p>${offerLogin ? '<button class="task-retry" type="button" data-open-profile>重新登入</button>' : ''}${retryable ? '<button class="task-retry" type="button" data-task-refresh>重新載入</button>' : ''}<button class="task-agenda-link" type="button" data-open-agenda>瀏覽公開議程</button></div>`;
}

async function requestTaskOverview() {
  const token = readSessionToken();
  if (!token) {
    renderTaskPanel();
    return;
  }
  const requestVersion = ++taskRequestVersion;
  if (taskRefreshTimer !== undefined) window.clearTimeout(taskRefreshTimer);
  taskRefreshTimer = undefined;
  const endpoint = apiEndpoint('/api/tasks/overview');
  if (!endpoint) {
    showTaskLoadError('任務服務尚未設定安全的 API 網址，目前無法載入任務。', false);
    return;
  }
  try {
    const response = await fetch(endpoint, {
      method: 'GET',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Authorization: `Bearer ${token}`, Accept: 'application/json' },
    });
    if (requestVersion !== taskRequestVersion) return;
    if (response.status === 401) {
      if (readSessionToken() !== token) {
        void requestTaskOverview();
        return;
      }
      const cleared = clearSessionToken();
      syncProfileEntry();
      showTaskLoadError(
        cleared ? '登入已失效，請重新登入。' : '登入已失效，但瀏覽器無法清除本機登入資料；請關閉此分頁後重新登入。',
        cleared,
        cleared,
      );
      return;
    }
    if (response.status === 403) {
      showTaskLoadError('目前帳號沒有查看任務的權限。', false);
      return;
    }
    if (response.status === 503) {
      showTaskLoadError('任務清單或開放時程尚未備妥，請稍後再試。');
      return;
    }
    if (!response.ok) {
      showTaskLoadError('目前無法載入任務，請稍後重試。');
      return;
    }
    const payload: unknown = await response.json();
    if (requestVersion !== taskRequestVersion) return;
    if (!isTaskOverview(payload) || payload.tasks.length === 0) {
      showTaskLoadError('任務資料尚未備妥，請稍後再試。');
      return;
    }
    taskOverviewCache = payload;
    if (dialog.open && title.textContent === '任務') {
      if (activeTaskId === null) {
        renderTaskOverview(payload, taskFocusReturnId);
      } else {
        const activeTask = payload.tasks.find((task) => task.id === activeTaskId);
        const availability = content.querySelector<HTMLElement>('.task-detail .task-availability');
        const progress = content.querySelector<HTMLElement>('.task-detail .task-progress');
        if (activeTask && availability && progress) {
          availability.className = `task-availability is-${activeTask.openStatus}`;
          availability.textContent = taskAvailabilityLabel(activeTask.openStatus);
          progress.className = `task-progress is-${activeTask.progress}`;
          progress.textContent = taskProgressLabel(activeTask.progress);
        } else if (activeTask) {
          renderTaskDetail(activeTask);
        } else {
          activeTaskId = null;
          taskFocusReturnId = null;
          renderTaskOverview(payload);
        }
      }
    }
    scheduleTaskRefresh(payload);
  } catch {
    if (requestVersion !== taskRequestVersion) return;
    showTaskLoadError('目前無法連線至任務服務，請稍後重試。');
  }
}

function renderEncyclopedia() {
  let acquisitionRecords: Record<string, AcquisitionRecord> = {};
  content.innerHTML = `<div class="tabs" role="tablist" aria-label="量子圖鑑分類"><button type="button" role="tab" id="tab-guide" aria-controls="encyclopedia-content" aria-selected="true">量子入門</button><button type="button" role="tab" id="tab-concepts" aria-controls="encyclopedia-content" aria-selected="false" tabindex="-1">量子概念</button><button type="button" role="tab" id="tab-badges" aria-controls="encyclopedia-content" aria-selected="false" tabindex="-1">徽章與成就</button></div><div id="encyclopedia-content" role="tabpanel" aria-labelledby="tab-guide"></div>`;
  const tabs = [...content.querySelectorAll<HTMLButtonElement>('[role="tab"]')];
  const panel = content.querySelector<HTMLElement>('[role="tabpanel"]')!;
  const catalogs = ['guide', 'concepts', 'badges'] as const;
  let activeCatalog: typeof catalogs[number] = 'guide';
  let lastSelectedEntry: string | null = null;

  function artFor(entry: CatalogEntry, hidden: boolean) {
    const artName = hidden ? 'unknown' : entry.art;
    const className = illustrationClasses[artName] ?? illustrationClasses.unknown;
    return `<span class="field-illustration ${className}" aria-hidden="true"></span>`;
  }

  function badgeStatus(record: AcquisitionRecord | undefined) {
    return record
      ? '<span class="catalog-status is-earned">✓ 已取得</span>'
      : '<span class="catalog-status">未取得</span>';
  }

  function cardHtml(id: string, name: string, art: string, description = '', status = '', classes = 'is-reference', tone = '') {
    return `<button type="button" class="catalog-card ${classes}"${tone} data-entry-id="${esc(id)}" aria-controls="catalog-detail"><span class="catalog-art">${art}</span><span class="catalog-card-copy"><strong>${esc(name)}</strong>${description ? `<span class="catalog-card-summary">${esc(description)}</span>` : ''}${status}<span class="catalog-open-hint">點開查看</span></span></button>`;
  }

  function renderGallery(kind: typeof activeCatalog) {
    const isBadge = kind === 'badges';
    const cards = kind === 'guide'
      ? quantumGuideEntries.map(({ id, title, summary }) => {
        const open = guideUnlocked(id);
        return cardHtml(id, title, quantumGuideArt(id), summary, demoCategoryStatus(open ? 'unlocked' : 'locked'), `is-reference is-demo-${open ? 'unlocked' : 'locked'}`);
      })
      : (isBadge ? badges : concepts).map((entry) => {
        const record = isBadge ? acquisitionRecords[entry.id] : undefined;
        const concealArt = entry.disclosure === 'name-only' && !record;
        const demoState = isBadge ? null : demoCategoryState(entry.id);
        const classes = [
          isBadge ? record ? 'is-acquired' : 'is-unverified' : 'is-reference',
          demoState ? `is-demo-${demoState}` : '',
          'kind' in entry && entry.kind === 'achievement' ? 'is-achievement' : '',
          concealArt ? 'is-name-only' : '',
        ].filter(Boolean).join(' ');
        const status = isBadge ? badgeStatus(record) : demoCategoryStatus(demoState);
        return cardHtml(entry.id, entry.name, artFor(entry, concealArt), 'description' in entry ? entry.description : '', status, classes, toneAttr(isBadge ? undefined : conceptTone(entry.id)));
      });
    panel.innerHTML = `<div class="catalog-grid">${cards.join('')}</div>`;
  }

  function renderDetail(name: string, label: string, art: string, body: string, status = '', artClasses = '', tone = '') {
    panel.innerHTML = `<div class="catalog-detail" id="catalog-detail" tabindex="-1"><button type="button" class="catalog-back" data-gallery-back>← 返回圖鑑</button><article><div class="catalog-detail-art${artClasses}"${tone}>${art}</div><div class="catalog-detail-copy"><p class="eyebrow">${esc(label)}</p><h3 id="catalog-detail-title">${esc(name)}</h3>${status}${body}</div></article><button type="button" class="catalog-back catalog-back-bottom" data-gallery-back>← 返回圖鑑</button></div>`;
    panel.querySelector<HTMLElement>('#catalog-detail')?.focus({ preventScroll: true });
  }

  function redactedBlock(label: string) {
    return `<section class="catalog-detail-block is-redacted"><h4>${esc(label)}</h4><div class="redacted-lines" aria-hidden="true"><span></span><span></span><span></span></div><span class="sr-only">此資訊尚未公開</span></section>`;
  }

  function showEntry(entry: CatalogEntry, isBadge: boolean) {
    lastSelectedEntry = entry.id;
    const introduction = 'description' in entry
      ? `<section class="catalog-detail-block"><h4>介紹</h4><p>${esc(entry.description)}</p></section>`
      : redactedBlock('介紹');
    let acquisition = '';
    let record = '';
    const acquisitionRecord = isBadge ? acquisitionRecords[entry.id] : undefined;
    const concept = isBadge ? undefined : entry as ConceptEntry;
    if (concept?.session) {
      const session = agendaData.entries.find((item) => item.id === concept.session);
      if (session) acquisition += `<section class="catalog-detail-block"><h4>對應議程</h4><p>${esc(session.title)}<br>${esc(session.from)}${session.to ? `–${esc(session.to)}` : ''}・${esc(session.place)}${session.speaker ? `・${esc(session.speaker)}` : ''}</p></section>`;
    }
    if (concept?.howToGet) acquisition += `<section class="catalog-detail-block"><h4>如何獲取</h4><p>${esc(concept.howToGet)}</p></section>`;
    if (isBadge) {
      const badge = entry as BadgeEntry;
      acquisition = badge.disclosure === 'public'
        ? `<section class="catalog-detail-block"><h4>如何獲取</h4><p>${esc(badge.howToGet)}</p></section>`
        : redactedBlock('如何獲取');
      if (acquisitionRecord) {
        const acquiredAt = new Date(acquisitionRecord.at);
        const validIsoTimestamp = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]\d{2}:\d{2})$/.test(acquisitionRecord.at)
          && !Number.isNaN(acquiredAt.getTime());
        const timestamp = validIsoTimestamp
          ? new Intl.DateTimeFormat('zh-TW', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Taipei' }).format(acquiredAt)
          : '時間資料待確認';
        const datetime = validIsoTimestamp ? ` datetime="${esc(acquiredAt.toISOString())}"` : '';
        record = `<section class="catalog-detail-block acquisition-record"><h4>取得紀錄</h4><dl><div><dt>取得方式</dt><dd>${esc(acquisitionRecord.method)}</dd></div><div><dt>取得時間</dt><dd><time${datetime}>${esc(timestamp)}</time></dd></div></dl></section>`;
      }
    }
    const hiddenOnly = entry.disclosure === 'name-only';
    const concealArt = hiddenOnly && !acquisitionRecord;
    const body = hiddenOnly
      ? `<div class="name-only-redaction" aria-label="介紹與如何獲取方式尚未公開"><span></span><span></span><span></span></div><span class="sr-only">介紹與如何獲取方式尚未公開</span>`
      : `${introduction}${acquisition}`;
    const demoState = isBadge ? null : demoCategoryState(entry.id);
    const detailArtState = isBadge
      ? acquisitionRecord ? ' is-acquired' : ' is-unverified'
      : demoState ? ` is-demo-${demoState}` : '';
    const badge = isBadge ? entry as BadgeEntry : undefined;
    const badgeKind = badge?.kind;
    const detailStatus = isBadge
      ? badgeStatus(acquisitionRecord)
      : demoCategoryStatus(demoState);
    const label = isBadge ? badgeKind === 'achievement' ? '成就' : '探索徽章' : concept?.session ? '議程' : entry.id === 'nfc-collector' ? '會場碎片' : '知識類別';
    const fragmentStatus = entry.id === 'nfc-collector' || entry.id === 'nfc-full-set'
      ? '<section class="catalog-detail-block" data-fragment-status><h4>目前狀態</h4><p>碎片蒐集進行中：找到會場的 QR Code，用輪盤的「掃描簽到」或手機相機掃描就會收集。</p></section>'
      : '';
    renderDetail(entry.name, label, artFor(entry, concealArt), body + fragmentStatus + record, detailStatus, detailArtState + (concealArt ? ' is-name-only' : ''), toneAttr(isBadge ? undefined : conceptTone(entry.id)));
    if (fragmentStatus) void fillFragmentProgress();
  }

  if (catalogClickHandler) panel.removeEventListener('click', catalogClickHandler);
  catalogClickHandler = (event) => {
    const target = event.target instanceof Element ? event.target.closest<HTMLButtonElement>('[data-entry-id], [data-gallery-back]') : null;
    if (!target) return;
    if (target.hasAttribute('data-gallery-back')) {
      renderGallery(activeCatalog);
      panel.querySelector<HTMLButtonElement>(`[data-entry-id="${CSS.escape(lastSelectedEntry ?? '')}"]`)?.focus();
      return;
    }
    const entryId = target.dataset.entryId;
    if (!entryId) return;
    if (activeCatalog === 'guide') {
      const entry = quantumGuideEntries.find(({ id }) => id === entryId);
      if (entry) {
        lastSelectedEntry = entry.id;
        const open = guideUnlocked(entry.id);
        const topics = entry.parent ? [] : guideTopics(entry.id);
        const lockedBody = entry.parent
          ? '<p>找到會場的這張海報，用手機掃描海報上的 QR Code 即可解鎖。</p>'
          : `<p>收集本篇章全部 ${topics.length} 張海報即可解鎖（已收集 ${topics.filter((id) => posterScans.has(id)).length}／${topics.length}）。</p>`;
        renderDetail(entry.title, entry.parent ? '海報主題' : '篇章', quantumGuideArt(entry.id, false), (open ? quantumGuideBody(entry) : lockedBody) + posterPreviewHtml(entry.id), demoCategoryStatus(open ? 'unlocked' : 'locked'));
      }
      return;
    }
    const isBadge = activeCatalog === 'badges';
    const entry = (isBadge ? badges : concepts).find((item) => item.id === entryId);
    if (entry) showEntry(entry, isBadge);
  };
  panel.addEventListener('click', catalogClickHandler);

  function select(index: number, focus = false) {
    tabs.forEach((tab, i) => { tab.setAttribute('aria-selected', String(i === index)); tab.tabIndex = i === index ? 0 : -1; });
    panel.setAttribute('aria-labelledby', tabs[index].id);
    activeCatalog = catalogs[index];
    lastSelectedEntry = null;
    renderGallery(activeCatalog);
    content.scrollTop = 0;
    if (focus) tabs[index].focus({ preventScroll: true });
  }
  tabs.forEach((tab, i) => {
    tab.addEventListener('click', () => select(i));
    tab.addEventListener('keydown', (event) => { if (event.key === 'ArrowRight' || event.key === 'ArrowLeft') { event.preventDefault(); select((i + (event.key === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length, true); } else if (event.key === 'Home' || event.key === 'End') { event.preventDefault(); select(event.key === 'Home' ? 0 : tabs.length - 1, true); } });
  });
  select(0);
  const token = readSessionToken();
  if (token) {
    void apiRequest('/api/me/catalog', token).then(async (response) => {
      if (!response.ok) return;
      const records: Record<string, AcquisitionRecord> = await response.json();
      if (!dialog.open || !panel.isConnected || readSessionToken() !== token) return;
      acquisitionRecords = records;
      if (activeCatalog !== 'badges') return;
      const selected = badges.find((badge) => badge.id === lastSelectedEntry);
      if (selected) {
        if (records[selected.id]) showEntry(selected, true);
      } else {
        const focusedId = (document.activeElement as HTMLElement | null)?.dataset.entryId;
        renderGallery('badges');
        if (focusedId) panel.querySelector<HTMLButtonElement>(`[data-entry-id="${CSS.escape(focusedId)}"]`)?.focus({ preventScroll: true });
      }
    }).catch(() => { /* Keep the public catalog available when the API is unavailable. */ });
  }
  const openPending = () => {
    if (!pendingGuideEntry || activeCatalog !== 'guide') return;
    const id = pendingGuideEntry;
    pendingGuideEntry = null;
    panel.querySelector<HTMLButtonElement>(`[data-entry-id="${CSS.escape(id)}"]`)?.click();
  };
  if (token) {
    void loadPosterScans(token).then(() => {
      if (!dialog.open || !panel.isConnected || activeCatalog !== 'guide') return;
      if (!panel.querySelector('#catalog-detail')) renderGallery('guide');
      openPending();
    });
  } else openPending();
  if (token) {
    void loadQuizAttempts(token).then(() => {
      if (!dialog.open || !panel.isConnected || activeCatalog !== 'concepts') return;
      const entry = panel.querySelector('#catalog-detail')
        ? concepts.find((concept) => concept.id === lastSelectedEntry)
        : undefined;
      if (entry) showEntry(entry, false);
      else renderGallery(activeCatalog);
    });
  }
}
function finishMenuClose() {
  if (menuCloseTimer !== undefined) window.clearTimeout(menuCloseTimer);
  menuCloseTimer = undefined;
  items.removeEventListener('transitionend', onMenuCloseTransitionEnd);
  items.hidden = true;
  items.classList.remove('is-closing');
  items.style.removeProperty('--dock-items-height');
  menuBackdrop.hidden = true;
}

function onMenuCloseTransitionEnd(event: TransitionEvent) {
  if (event.target === items && event.propertyName === 'max-height') finishMenuClose();
}

function setMenuOpen(open: boolean) {
  menu.setAttribute('aria-expanded', String(open));
  menu.classList.toggle('is-open', open);

  if (open) {
    if (menuCloseTimer !== undefined) window.clearTimeout(menuCloseTimer);
    menuCloseTimer = undefined;
    items.removeEventListener('transitionend', onMenuCloseTransitionEnd);
    items.classList.remove('is-closing');
    items.hidden = false;
    items.inert = false;
    items.style.setProperty('--dock-items-height', `${items.scrollHeight}px`);
    menuBackdrop.hidden = false;
    return;
  }

  items.inert = true;
  if (items.hidden) {
    menuBackdrop.hidden = true;
    return;
  }
  if (items.classList.contains('is-closing')) return;

  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    finishMenuClose();
    return;
  }

  items.style.setProperty('--dock-items-height', `${items.scrollHeight}px`);
  items.getBoundingClientRect();
  items.classList.add('is-closing');
  items.addEventListener('transitionend', onMenuCloseTransitionEnd);
  menuCloseTimer = window.setTimeout(finishMenuClose, 240);
}

function collapseMenu() { setMenuOpen(false); }

menu.addEventListener('click', () => {
  setMenuOpen(menu.getAttribute('aria-expanded') !== 'true');
});
menuBackdrop.addEventListener('click', collapseMenu);
const realmContext: Record<string, [string, string, string]> = {};
// Opens a big island. Its session list carries the 問答／共編／心得 stamps, so the person's record is refreshed first.
async function openRealmPanel(regionName: string, number: string, sub: string, source: HTMLElement) {
  realmContext[regionName] = [regionName, number, sub];
  await refreshActivity();
  panels[regionName] = renderRealm(regionName, number, sub);
  show(regionName, source);
}
function openRealm(realm: MapIsland, source: HTMLElement) {
  const number = realm.ordinal ?? '01';
  const [regionName, sub] = realm.title.split('｜');
  void openRealmPanel(regionName, number, sub ?? '', source);
}
document.querySelectorAll<HTMLButtonElement>('[data-region]').forEach((button) => button.addEventListener('click', () => {
  void openRealmPanel(button.dataset.region!, button.dataset.number ?? '', button.dataset.sub ?? '', button);
}));
const mapStage = document.querySelector<HTMLElement>('.map-stage')!;
const mapImage = mapStage.querySelector<HTMLImageElement>('.map-image')!;
const mapIslandHost = mapStage.querySelector<HTMLElement>('.map-islands')!;
mapIslandHost.innerHTML = visibleMapIslands.map(mapIslandButton).join('');
const mapIslandButtons = [...mapIslandHost.querySelectorAll<HTMLButtonElement>('.map-island')];
function setCheckins(checked: Set<string> | null) {
  for (const island of visibleMapIslands) {
    if (island.kind !== 'talk' || !island.agendaId) continue;
    island.participation = checked ? (checked.has(island.agendaId) ? 'participated' : 'not-participated') : 'unknown';
    const button = mapIslandButtons.find((entry) => entry.dataset.mapIslandId === island.id);
    if (!button) continue;
    const state = participationCopy[island.participation];
    button.dataset.participation = island.participation;
    button.setAttribute('aria-label', state.label ? `${island.title}，${state.label}` : island.title);
    const status = button.querySelector('.map-island-status');
    if (status) status.textContent = state.icon;
  }
}

let latestCheckinRequest = 0;
async function refreshCheckins(token: string) {
  const endpoint = apiEndpoint('/api/me/checkins');
  if (!endpoint) return;
  const sequence = ++latestCheckinRequest;
  try {
    const response = await fetch(endpoint, {
      cache: 'no-store', credentials: 'omit', redirect: 'error',
      headers: { Authorization: `Bearer ${token}`, Accept: 'application/json' },
    });
    if (!response.ok) return;
    const items: { stationId: string }[] = await response.json();
    if (Array.isArray(items) && readSessionToken() === token && sequence === latestCheckinRequest) {
      setCheckins(new Set(items.map((item) => item.stationId)));
    }
  } catch { /* Retain the most recent verified state. */ }
}

function refreshVisibleCheckins() {
  const token = readSessionToken();
  if (token && currentRole() !== null && currentRole() !== 'unknown') void refreshCheckins(token);
}

window.addEventListener('pageshow', (event) => {
  if (event.persisted) refreshVisibleCheckins();
});
document.addEventListener('visibilitychange', () => {
  if (!document.hidden) refreshVisibleCheckins();
});
const mapRotationStatus = document.querySelector<HTMLElement>('#map-rotation-status')!;
// Keep island artwork and its hit area aligned to the contained sea illustration in the 2D fallback.
function placeIslandsFlat() {
  if (mapStage.classList.contains('is-map-rotatable') || !mapImage.naturalWidth) return;
  const width = mapStage.clientWidth;
  const height = mapStage.clientHeight;
  const scale = Math.min(width / mapImage.naturalWidth, height / mapImage.naturalHeight);
  const drawnWidth = mapImage.naturalWidth * scale;
  const drawnHeight = mapImage.naturalHeight * scale;
  for (const island of mapIslandButtons) {
    const u = Number.parseFloat(island.dataset.u ?? '0.5');
    const v = Number.parseFloat(island.dataset.v ?? '0.5');
    const size = Number.parseFloat(island.dataset.size ?? '0.14');
    const art = island.querySelector<HTMLImageElement>('.map-island-art');
    const islandWidth = Math.max(48, drawnWidth * size);
    const artRatio = art?.naturalWidth ? art.naturalHeight / art.naturalWidth : 0.72;
    const islandHeight = Math.max(48, islandWidth * artRatio);
    island.style.left = `${(width - drawnWidth) / 2 + u * drawnWidth}px`;
    island.style.top = `${(height - drawnHeight) / 2 + v * drawnHeight}px`;
    island.style.width = `${islandWidth}px`;
    island.style.height = `${islandHeight}px`;
  }
}
if (mapImage.complete) placeIslandsFlat(); else mapImage.addEventListener('load', placeIslandsFlat, { once: true });
mapIslandButtons.forEach((button) => {
  const art = button.querySelector<HTMLImageElement>('.map-island-art');
  if (art?.complete) placeIslandsFlat();
  else art?.addEventListener('load', placeIslandsFlat, { once: true });
});
window.addEventListener('resize', placeIslandsFlat, { passive: true });

// --- Lab island: shows the person's own tour, a booking list, or (for staff) each tour's sign-up status ---
type LabEvent = { id: string; kind: string; title: string; startsAt?: string; endsAt?: string; place: string; capacity: number; taken: number; note: string; open: boolean };
const labTime = new Intl.DateTimeFormat('zh-TW', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: 'Asia/Taipei' });
const LAB_ERR: Record<string, string> = { event_full: '這梯次額滿了，換一梯吧。', already_in_group: '你已經報名其他梯次。', signup_closed: '這梯次已截止報名。', forbidden: '這個帳號不能報名。' };
let labData: { events: LabEvent[]; mine: string[] } | null = null;
let labBusy = false;
let labConfirm: string | null = null; // tour waiting for the in-panel "確認報名" step
let labMessage = '';
const labRange = (e: LabEvent) => `${e.startsAt ? labTime.format(new Date(e.startsAt)) : '待公布'}${e.endsAt ? `–${labTime.format(new Date(e.endsAt))}` : ''}`;
const labSeats = (e: LabEvent) => Math.max(0, e.capacity - e.taken);
// Lab tours have no opening time (the game link only goes out on the day); each tour closes 15 minutes before it starts
// (the server decides `open`, refreshed every minute).
const labAvailable = (e: LabEvent) => labSeats(e) > 0 && e.open;
// The super admin books like an attendee; other staff only watch the numbers.
const labCanBook = () => isSuperAdmin() || (currentRole() === 'attendee' && !currentStaffRole());
function labView(): 'none' | 'mine' | 'book' | 'status' {
  if (!labData || currentRole() === null) return 'none';
  if (labData.mine.length) return 'mine';
  if (labCanBook() && labData.events.some(labAvailable)) return 'book';
  return currentStaffRole() ? 'status' : 'none';
}
function labPanelHtml() {
  const view = labView();
  const events = labData?.events ?? [];
  const msg = labMessage ? `<p class="lab-panel-msg" role="status">${esc(labMessage)}</p>` : '';
  if (view === 'mine') {
    const rows = events.filter((e) => labData!.mine.includes(e.id)).map((e) => `<div class="lab-slot"><strong>${esc(labRange(e))}</strong><span>${esc(e.place || '地點待公布')}</span></div>`).join('');
    return `<section class="lab-panel"><h4>你的實驗室場次</h4>${rows}<p class="map-island-detail-note">每人限一場。全程不可攝影，參訪前需簽署保密同意書。</p>${msg}</section>`;
  }
  if (view === 'book' && labConfirm) {
    const picked = events.find((e) => e.id === labConfirm);
    if (picked) {
      const day = picked.startsAt ? new Intl.DateTimeFormat('zh-TW', { month: 'numeric', day: 'numeric', weekday: 'short', timeZone: 'Asia/Taipei' }).format(new Date(picked.startsAt)) : '';
      const fact = (k: string, v: string) => `<div><dt>${k}</dt><dd>${esc(v)}</dd></div>`;
      return `<section class="lab-panel lab-confirm" aria-labelledby="lab-confirm-title"><p class="eyebrow">CONFIRM / 確認報名</p><h4 id="lab-confirm-title">確認這一梯？</h4><div class="lab-ticket"><strong class="lab-ticket-time">${esc(labRange(picked))}</strong><dl>${day ? fact('日期', day) : ''}${fact('地點', picked.place || 'QC-Fab 和 QC-Test')}${fact('名額', `剩 ${labSeats(picked)} 位`)}</dl></div><ul class="lab-rules"><li>每人限報名一場</li><li>全程不可攝影</li><li>參訪前需簽署保密同意書</li></ul>${msg}<div class="lab-confirm-actions"><button type="button" class="auth-submit" data-lab-yes${labBusy ? ' disabled' : ''}>${labBusy ? '送出中…' : '確認報名'}</button><button type="button" class="lab-link" data-lab-no${labBusy ? ' disabled' : ''}>換一梯</button></div></section>`;
    }
  }
  if (view === 'book') {
    const rows = events.filter(labAvailable).map((e) => `<button type="button" class="lab-slot" data-lab-book="${esc(e.id)}"${labBusy ? ' disabled' : ''}><strong>${esc(labRange(e))}</strong><span>剩 ${labSeats(e)} 位</span></button>`).join('');
    return `<section class="lab-panel"><h4>實驗室報名</h4><p class="map-island-detail-note">每梯 20 分鐘、20 人，<strong>每人限一場</strong>。全程不可攝影，參訪前需簽署保密同意書。</p><div class="lab-slots">${rows}</div>${msg}</section>`;
  }
  if (view === 'status') {
    const rows = events.map((e) => `<div class="lab-slot"><strong>${esc(labRange(e))}</strong><span>已報名 ${e.taken} / ${e.capacity}${labSeats(e) === 0 ? '（額滿）' : !e.open ? '（已截止）' : ''}</span></div>`).join('');
    return `<section class="lab-panel"><h4>各梯次報名狀況</h4><div class="lab-slots">${rows}</div></section>`;
  }
  return '<p class="map-island-detail-note">目前沒有可報名的實驗室梯次。</p>';
}
function syncLabIsland() {
  const button = mapIslandHost.querySelector<HTMLButtonElement>('[data-map-island-id="lab"]');
  if (button) button.hidden = labView() === 'none';
}
function rerenderLab() {
  if (dialog.open && mapIslandReturn?.id === 'lab' && content.querySelector('.map-island-detail')) content.innerHTML = renderMapIslandDetail(mapIslandReturn);
}
async function refreshLab() {
  const token = readSessionToken();
  if (!token) { labData = null; syncLabIsland(); return; }
  for (let i = 0; i < 30 && currentRole() === null; i++) await new Promise((resolve) => setTimeout(resolve, 500));
  try {
    const [eventsRes, mineRes] = await Promise.all([apiRequest('/api/signup/events'), apiRequest('/api/me/signups', token)]);
    if (!eventsRes.ok || !mineRes.ok) return;
    const events = (await eventsRes.json() as LabEvent[]).filter((e) => e.kind === 'lab');
    const mine = (await mineRes.json() as { event: string; group: string }[]).filter((m) => m.group === 'quantum-lab-tour').map((m) => m.event);
    labData = { events, mine };
  } catch { return; }
  syncLabIsland();
  rerenderLab();
}
mapIslandHost.querySelector<HTMLButtonElement>('[data-map-island-id="lab"]')?.setAttribute('hidden', '');
content.addEventListener('click', async (event) => {
  const target = event.target instanceof Element ? event.target : null;
  const token = readSessionToken();
  if (!target || !token || labBusy) return;
  const pick = target.closest<HTMLButtonElement>('[data-lab-book]');
  if (pick) { labConfirm = pick.dataset.labBook ?? null; labMessage = ''; rerenderLab(); return; }
  if (target.closest('[data-lab-no]')) { labConfirm = null; rerenderLab(); return; }
  if (!target.closest('[data-lab-yes]') || !labConfirm) return;
  const eventId = labConfirm;
  labBusy = true; labMessage = '報名中…'; rerenderLab();
  const response = await apiRequest('/api/me/signups', token, { event: eventId }).catch(() => null);
  const body = await response?.json().catch(() => ({})) ?? {};
  labBusy = false; labConfirm = null;
  if (!response?.ok) {
    labMessage = LAB_ERR[body.error] ?? '報名失敗，請重試。';
    await refreshLab();
    rerenderLab();
    return;
  }
  labMessage = '✓ 報名成功！';
  try { localStorage.setItem(SIGNUP_CACHE_KEY, JSON.stringify([...registeredSet, eventId, 'quantum-lab-tour'])); } catch { /* ignore */ }
  await refreshLab();
  rerenderLab();
  window.setTimeout(() => location.reload(), 1500);
});
void refreshLab();
window.setInterval(() => { if (!document.hidden) void refreshLab(); }, 60_000);
let mapRotationPromise: Promise<import('./map-rotation').MapRotationController> | undefined;
mapIslandHost.addEventListener('click', (event) => {
  const button = event.target instanceof Element ? event.target.closest<HTMLButtonElement>('.map-island') : null;
  if (!button) return;
  const island = mapIslands.find((entry) => entry.id === button.dataset.mapIslandId);
  if (!island) return;
  if (island.kind === 'realm') {
    openRealm(island, button);
    return;
  }
  show(island.title, button);
  mapIslandReturn = island;
  content.innerHTML = renderMapIslandDetail(island);
  if (island.kind === 'lab') { labMessage = ''; labConfirm = null; void refreshLab(); }
  void refreshActivity().then(() => {
    if (dialog.open && mapIslandReturn === island && content.querySelector('.map-island-detail')) content.innerHTML = renderMapIslandDetail(island);
  });
});
async function ensureMapRotation() {
  mapRotationPromise ??= import('./map-rotation').then(({ createMapRotation }) => createMapRotation({
    stage: mapStage,
    image: mapImage,
    islandButtons: mapIslandButtons,
    status: mapRotationStatus,
  }));
  try {
    return await mapRotationPromise;
  } catch {
    mapRotationStatus.textContent = '立體地圖無法啟用；仍可直接選擇島嶼。';
    return undefined;
  }
}
// Load the 3D map automatically once the page is idle, unless the visitor asked to save data.
const saveData = (navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData === true;
const startMap = () => { void ensureMapRotation(); };
if (!saveData) {
  if (typeof window.requestIdleCallback === 'function') window.requestIdleCallback(startMap, { timeout: 1500 });
  else setTimeout(startMap, 300);
} else {
  mapStage.addEventListener('pointerdown', startMap, { once: true });
  mapStage.addEventListener('focus', startMap, { once: true });
}
document.querySelectorAll<HTMLButtonElement>('[data-panel]').forEach((button) => button.addEventListener('click', () => show(button.dataset.panel!, button)));
profileEntry.addEventListener('click', () => { if (readSessionToken()) show('個人檔案', profileEntry); });
document.querySelectorAll<HTMLButtonElement>('[data-auth-entry="login"]').forEach((entry) => entry.addEventListener('click', () => show('登入', entry)));
content.addEventListener('click', (event) => {
  const participationOpen = event.target instanceof Element ? event.target.closest<HTMLButtonElement>('[data-participation-open]') : null;
  if (participationOpen && !participationOpen.disabled) {
    featureReturnAgenda = title.textContent === '議程' ? currentAgendaDetail : null;
    void openParticipationFeature(participationOpen.dataset.participationOpen!, participationOpen.dataset.station!);
    return;
  }
  const exporter = event.target instanceof Element ? event.target.closest<HTMLButtonElement>('[data-export]') : null;
  if (exporter) {
    void exportReflections(exporter);
    return;
  }
  const action = event.target instanceof Element ? event.target.closest<HTMLButtonElement>('[data-open-profile], [data-logout]') : null;
  const avatarAction = event.target instanceof Element
    ? event.target.closest<HTMLButtonElement>('[data-avatar-id], [data-avatar-refresh], [data-profile-retry]')
    : null;
  const staffPanelEntry = event.target instanceof Element ? event.target.closest<HTMLButtonElement>('[data-staff-panel-entry]') : null;
  if (staffPanelEntry) {
    const dockEntry = document.querySelector<HTMLButtonElement>(`[data-staff-entry="${staffPanelEntry.dataset.staffPanelEntry === 'admin' ? 'admin' : 'worker'}"]`);
    if (dockEntry) openStaffEntry(dockEntry);
    return;
  }
  if (avatarAction?.hasAttribute('data-profile-retry')) {
    renderProfilePanel();
    return;
  }
  if (avatarAction?.hasAttribute('data-avatar-refresh')) {
    const token = readSessionToken();
    const profile = profileCache?.token === token ? profileCache.profile : null;
    if (token && profile) void renderAvatarPicker(token, profileRequestSequence, isAvatarId(profile.avatarId) ? profile.avatarId : null);
    return;
  }
  if (avatarAction?.dataset.avatarId && isAvatarId(avatarAction.dataset.avatarId)) {
    void updateParticipantAvatar(avatarAction.dataset.avatarId);
    return;
  }
  if (action?.hasAttribute('data-open-profile')) {
    show(readSessionToken() ? '個人檔案' : '登入', profileEntry);
    return;
  }
  if (action?.hasAttribute('data-logout')) {
    void logout();
    return;
  }
  const taskTarget = event.target instanceof Element
    ? event.target.closest<HTMLButtonElement>('[data-task-id], [data-task-back], [data-task-refresh], [data-task-method-toggle], [data-task-map-node]')
    : null;
  if (taskTarget) {
    if (taskTarget.hasAttribute('data-task-refresh')) {
      taskRefreshFocusReturn = true;
      content.innerHTML = '<p class="task-message" role="status" aria-live="polite" tabindex="-1">正在載入任務清單…</p>';
      content.querySelector<HTMLElement>('.task-message')?.focus();
      void requestTaskOverview();
      return;
    }
    if (taskTarget.dataset.taskId) {
      const task = taskOverviewCache?.tasks.find((entry) => entry.id === taskTarget.dataset.taskId);
      if (!task) return;
      taskFocusReturnId = task.id;
      activeTaskId = task.id;
      renderTaskDetail(task);
      return;
    }
    if (taskTarget.hasAttribute('data-task-back')) {
      const returnId = activeTaskId;
      activeTaskId = null;
      if (taskOverviewCache) renderTaskOverview(taskOverviewCache, returnId);
      else renderTaskPanel();
      void requestTaskOverview();
      return;
    }
    if (taskTarget.hasAttribute('data-task-method-toggle')) {
      const method = content.querySelector<HTMLElement>('[data-task-method]');
      if (method) {
        const reveal = method.classList.toggle('is-concealed');
        method.setAttribute('aria-hidden', String(reveal));
        taskTarget.setAttribute('aria-expanded', String(!reveal));
        taskTarget.textContent = reveal ? '顯示完成方法' : '隱藏完成方法';
      }
      return;
    }
    const mapNodeId = taskTarget.dataset.taskMapNode;
    if (mapNodeId) {
      const mapNode = document.querySelector<HTMLElement>(`[data-map-node="${CSS.escape(mapNodeId)}"]`);
      if (mapNode) {
        if (!mapNode.matches('button, a[href], input, select, textarea, [tabindex]')) mapNode.tabIndex = -1;
        opener = mapNode;
        dialog.close();
        mapNode.scrollIntoView({ behavior: 'smooth', block: 'center' });
        mapNode.focus({ preventScroll: true });
      }
      return;
    }
  }
  const taskCard = event.target instanceof Element ? event.target.closest<HTMLButtonElement>('[data-task-card], [data-open-tasks]') : null;
  if (taskCard?.hasAttribute('data-open-tasks')) {
    mapIslandReturn = null;
    title.textContent = '任務';
    void renderActivityPanel();
    close.focus();
    return;
  }
  if (taskCard) {
    // From the task list straight to the matching agenda card or island card.
    const id = taskCard.dataset.taskCard ?? '';
    const island = mapIslands.find((entry) => entry.id === id || entry.agendaId === id || GAME_OF[entry.agendaId ?? ''] === id || GAME_OF[entry.id] === id);
    const entry = agenda.find((item) => item.id === id) ?? (island?.agendaId ? agenda.find((item) => item.id === island.agendaId) : undefined);
    if (entry) {
      mapIslandReturn = null;
      renderAgendaDetail(entry.id, island);
    } else if (island) {
      mapIslandReturn = null;
      content.innerHTML = `<button class="agenda-back" type="button" data-agenda-back>← 返回任務</button>${renderMapIslandDetail(island)}`;
      content.scrollTo(0, 0);
    }
    return;
  }
  const target = event.target instanceof Element ? event.target.closest<HTMLButtonElement>('[data-agenda-id], [data-island-agenda], [data-agenda-back], [data-open-agenda]') : null;
  if (!target) return;
  if (target.hasAttribute('data-open-agenda')) {
    stopTaskView();
    agendaReturnId = null;
    title.textContent = '議程';
    renderAgenda();
    close.focus();
  }
  else if (target.hasAttribute('data-agenda-back')) {
    stopNotesSync();
    const label = title.textContent ?? '';
    if (label === '議程' && featureReturnAgenda) { const id = featureReturnAgenda; featureReturnAgenda = null; renderAgendaDetail(id); return; }
    featureReturnAgenda = null;
    if (label === '議程') renderAgenda();
    else if (label === '任務') { mapIslandReturn = null; void renderActivityPanel(); }
    else if (mapIslandReturn) content.innerHTML = renderMapIslandDetail(mapIslandReturn);
    else if (realmContext[label]) content.innerHTML = renderRealm(...realmContext[label]);
    else content.innerHTML = panels[label] ?? '';
    const returnButton = agendaReturnId
      ? [...content.querySelectorAll<HTMLButtonElement>('[data-agenda-id]')].find((button) => button.dataset.agendaId === agendaReturnId)
      : undefined;
    agendaReturnId = null;
    (returnButton ?? close).focus();
  }
  else if (target.dataset.agendaId || target.dataset.islandAgenda) {
    const agendaId = target.dataset.agendaId ?? target.dataset.islandAgenda!;
    agendaReturnId = target.dataset.agendaId ? agendaId : null;
    renderAgendaDetail(agendaId, target.dataset.islandAgenda ? mapIslandReturn ?? undefined : undefined);
  }
});
close.addEventListener('click', () => dialog.close());
document.addEventListener('click', (event) => {
  const target = event.target;
  if (!(target instanceof Node)) return;

  const openedFromThisClick = opener !== null && (target === opener || opener.contains(target));
  if (dialog.open && target === dialog && !openedFromThisClick) {
    const bounds = dialog.getBoundingClientRect();
    const clickedOutsideDialog = event.clientX < bounds.left || event.clientX > bounds.right || event.clientY < bounds.top || event.clientY > bounds.bottom;
    if (clickedOutsideDialog) dialog.close();
  }

  if (!dialog.open && !items.hidden && !dock.contains(target) && !dialog.contains(target)) collapseMenu();
});
dialog.addEventListener('close', () => {
  stopTaskView();
  stopNotesSync();
  document.body.classList.remove('dialog-open');
  // Returning from a panel opened from the explore dial keeps the dial open where it was.
  const fromMenu = Boolean(activeMenuItem) || Boolean(opener && items.contains(opener));
  activeMenuItem?.classList.remove('is-active');
  activeMenuItem?.setAttribute('aria-pressed', 'false');
  activeMenuItem = null;
  if (!fromMenu) collapseMenu();
  const returnFocus = opener;
  opener = null;
  if (returnFocus?.isConnected && !returnFocus.closest('[hidden]') && !(returnFocus instanceof HTMLButtonElement && returnFocus.disabled)) returnFocus.focus();
  else menu.focus();
});
document.addEventListener('keydown', (event) => { if (event.key === 'Escape' && !dialog.open && !items.hidden) { collapseMenu(); menu.focus(); } });
syncProfileEntry();
const initialToken = readSessionToken();
if (initialToken) void startSession(initialToken);
document.querySelectorAll<HTMLButtonElement>('[data-staff-entry]').forEach((entry) => entry.addEventListener('click', () => openStaffEntry(entry)));
export {};

async function exportReflections(button: HTMLButtonElement) {
  const token = readSessionToken();
  const statusEl = content.querySelector<HTMLElement>('[data-export-status]');
  if (!token || button.disabled) return;
  const pdf = button.dataset.export === 'pdf';
  const endpoint = apiEndpoint(pdf ? '/api/me/reflections/export.pdf' : '/api/me/reflections/export');
  if (!endpoint) return;
    button.disabled = true;
  if (statusEl) statusEl.textContent = '正在產生檔案…';
  try {
    const response = await fetch(endpoint, {
      cache: 'no-store', credentials: 'omit', redirect: 'error', headers: { Authorization: `Bearer ${token}` },
    });
    if (!response.ok) throw new Error('export');
    const url = URL.createObjectURL(await response.blob());
    const link = document.createElement('a');
    link.href = url;
    link.download = `qracon-2026-reflections.${pdf ? 'pdf' : 'md'}`;
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
    if (statusEl) statusEl.textContent = '已下載。';
  } catch {
    if (statusEl) statusEl.textContent = '暫時無法匯出，請稍後再試。';
  } finally {
    button.disabled = false;
  }
}

// Activity list: every main session and game with the actions that earn QXP. Actions the server confirms are
// ticked; a session whose one-time actions are all done moves to the bottom. Repeatable actions never tick.
type ActivityRecord = { checkins: string[]; quizzes: string[]; reflections: string[]; notes: string[]; participation?: string[] };
type ActivityItem = { label: string; points: string; done?: boolean; repeatable?: boolean };
const GAME_ACTIVITIES: { id: string; title: string; items: (ActivityItem & { action: string })[] }[] = [
  { id: 'game-tic-tac-toe', title: '量子圈圈叉叉', items: [{ action: 'first', label: '首次參與', points: '15 QXP' }, { action: 'win', label: '戰勝敵人', points: '15 QXP 起', repeatable: true }] },
  { id: 'game-logic-gates', title: '量子邏輯閘', items: [{ action: 'complete', label: '第一次過關', points: '5 QXP' }, { action: 'complete', label: '五道關卡（每關只算第一次）', points: '最多 50 QXP', repeatable: true }] },
  { id: 'game-playground', title: "Quantum Cat's Playground", items: [{ action: 'play', label: '首次參與', points: '20 QXP' }, { action: 'play', label: '再次挑戰', points: '10 QXP 起', repeatable: true }] },
  { id: 'nvidia-workshop', title: '量子電腦工作坊（NVIDIA）', items: [{ action: 'checkin', label: '現場報到（不計分）', points: '—' }] },
];
// Which task group belongs to an agenda entry or a map island, so cards and the task list can point at each other.
const GAME_OF: Record<string, string> = {
  'games-quantum-tic-tac-toe': 'game-tic-tac-toe', 'rules-quantum-tic-tac-toe': 'game-tic-tac-toe', 'game-tic-tac-toe': 'game-tic-tac-toe',
  'games-quantum-gates': 'game-logic-gates', 'rules-quantum-gates': 'game-logic-gates', 'game-logic-gates': 'game-logic-gates',
  'game-experience': 'game-playground', 'game-cat': 'game-playground',
  'nvidia-workshop': 'nvidia-workshop', workshop: 'nvidia-workshop',
};
type ActivityGroup = { key: string; title: string; items: ActivityItem[]; openId: string };
function activityGroupsFor(record: ActivityRecord | null): ActivityGroup[] {
  const has = (list: keyof ActivityRecord, id: string) => Boolean(record?.[list]?.includes(id));
  const sessions = [...agendaData.entries, ...testAgendaEntries]
    .filter((entry) => ['演講', '主題演講'].includes(entry.type))
    .map((entry) => ({ key: entry.id, title: entry.title, openId: entry.id, items: [
      { label: '掃描簽到', points: '5 QXP', done: has('checkins', entry.id) },
      { label: '共編筆記', points: '每分鐘 5 QXP', done: has('notes', entry.id) },
      { label: '問答遊戲', points: '最多 10 QXP', done: has('quizzes', entry.id) },
      { label: '學習心得', points: '最多 10 QXP', done: has('reflections', entry.id) },
    ] as ActivityItem[] }));
  const games = GAME_ACTIVITIES.map((game) => ({ key: game.id, title: game.title, openId: game.id, items: game.items.map((item) => ({ ...item, done: !item.repeatable && Boolean(record?.participation?.includes(`${game.id}:${item.action}`)) })) as ActivityItem[] }));
  return [...sessions, ...games];
}
const activityLine = (item: ActivityItem) => `<li class="${item.done ? 'is-done' : ''}"><span class="activity-mark" aria-hidden="true">${item.done ? '✓' : '・'}</span><span>${esc(item.label)}</span><span class="activity-points">${esc(item.points)}</span>${item.done ? '<span class="sr-only">（已完成）</span>' : ''}</li>`;
// The tasks and rewards that belong to one agenda card or island, shown inside that card.
function cardTasksHtml(cardId: string) {
  const key = GAME_OF[cardId] ?? cardId;
  const group = activityGroupsFor(activityRecord).find((entry) => entry.key === key);
  if (!group) return '';
  return `<section class="card-tasks"><h4>這裡可以完成的任務與獎勵</h4><ul class="activity-group">${group.items.map(activityLine).join('')}</ul><button type="button" class="card-tasks-link" data-open-tasks>查看全部任務 →</button></section>`;
}
async function renderActivityPanel() {
  const token = readSessionToken();
  let record: ActivityRecord | null = null;
  if (token) {
    try {
      const response = await apiRequest('/api/me/activity', token);
      if (response.ok) record = await response.json();
    } catch { /* show the list without ticks */ }
  }
  if (!dialog.open || title.textContent !== '任務') return;
  const groups = activityGroupsFor(record);
  const complete = (group: ActivityGroup) => {
    const once = group.items.filter((item) => !item.repeatable);
    return once.length > 0 && once.every((item) => item.done);
  };
  const groupHtml = (group: ActivityGroup) => `<section class="activity-group"><h4><button type="button" class="activity-open" data-task-card="${esc(group.openId)}">【 ${esc(group.title)} 】<span aria-hidden="true">　查看 →</span></button></h4><ul>${group.items.map(activityLine).join('')}</ul></section>`;
  const open = groups.filter((group) => !complete(group));
  const done = groups.filter(complete);
  content.innerHTML = `<div class="activity-list"><h3 class="activity-heading">可進行任務</h3>${open.map(groupHtml).join('') || '<p>全部完成了！</p>'}${done.length ? `<h3 class="activity-heading is-done">已完成任務</h3>${done.map(groupHtml).join('')}` : ''}${token ? '' : '<p class="activity-note">登入後會標示你已完成的項目。</p>'}</div>`;
}

// Venue fragments: show the player's own count (N/13) with a dot meter.
const fragmentMeter = (count: number) => `${'●'.repeat(count)}${'○'.repeat(Math.max(0, 13 - count))}`;
async function fillFragmentProgress() {
  const token = readSessionToken();
  if (!token) return;
  try {
    const response = await apiRequest('/api/me/nfc-fragments', token);
    if (!response.ok) return;
    const data = await response.json() as { collectedCount: number; fragments: { fragmentId: number }[] };
    const count = data.collectedCount ?? data.fragments.length;
    const slot = content.querySelector('[data-fragment-status] p');
    if (slot) slot.innerHTML = `已收集 <strong>${count} / 13</strong> 枚碎片${count >= 11 ? '，「會場尋寶者」已達成' : `，再 ${11 - count} 枚取得「會場尋寶者」`}<br><span class="fragment-meter" aria-hidden="true">${fragmentMeter(count)}</span>`;
  } catch { /* keep the generic text */ }
}

// Participation stamps → feature pages inside the dialog, each with a back button to the island.
let activityRecord: ActivityRecord | null = null;
async function refreshActivity() {
  const token = readSessionToken();
  if (!token) { activityRecord = null; return; }
  try {
    const response = await apiRequest('/api/me/activity', token);
    activityRecord = response.ok ? await response.json() : activityRecord;
    // Which of the checked-in sessions already have their quiz open (閉幕 pressed).
    await Promise.all((activityRecord?.checkins ?? []).map(async (id) => {
      try {
        const quiz = await apiRequest(`/api/stations/${encodeURIComponent(id)}/quiz`, token);
        const view = quiz.ok ? await quiz.json() : null;
        if (view?.status === 'open') quizOpenStations.add(id); else quizOpenStations.delete(id);
      } catch { /* leave the last known state */ }
    }));
  } catch { /* keep the last known record */ }
}
let stopNotes: (() => void) | null = null;
function stopNotesSync() { stopNotes?.(); stopNotes = null; }
const backButton = '<button class="agenda-back" type="button" data-agenda-back>← 返回</button>';
async function openParticipationFeature(action: string, stationId: string) {
  const token = readSessionToken();
  if (!token) return;
  stopNotesSync();
  const entry = [...agendaData.entries, ...testAgendaEntries].find((item) => item.id === stationId);
  const name = esc(entry?.title ?? '');
  content.scrollTo(0, 0);
  if (action === 'reflection') {
    content.innerHTML = backButton + reflectionFormHtml(name);
    void mountReflection(content.querySelector<HTMLFormElement>('[data-reflection]')!, token, stationId);
    return;
  }
  if (action === 'notes') {
    content.innerHTML = `${backButton}<section class="reflection"><p class="eyebrow">NOTES / 共編筆記</p><h3>${name}</h3><label class="sr-only" for="island-notes">共編筆記內容</label><textarea id="island-notes" rows="14" readonly></textarea><p class="reflection-message" role="status" data-notes-status>載入中…</p></section>`;
    const status = content.querySelector<HTMLElement>('[data-notes-status]')!;
    const notesField = content.querySelector<HTMLTextAreaElement>('#island-notes')!;
    void import('./notes-view').then(({ enhanceNotes }) => enhanceNotes(notesField));
    stopNotes = startNotes(stationId, token, notesField, (text) => { status.textContent = text; });
    return;
  }
  content.innerHTML = `${backButton}<section class="reflection"><p class="eyebrow">QUIZ / 問答遊戲</p><h3>${name}</h3><p class="reflection-message" role="status">載入中…</p></section>`;
  const message = content.querySelector<HTMLElement>('.reflection-message')!;
  try {
    const response = await apiRequest(`/api/stations/${encodeURIComponent(stationId)}/quiz`, token);
    if (!response.ok) throw new Error('quiz');
    const view = await response.json();
    if (!view.submittedAt) {
      message.textContent = view.status === 'unavailable' ? '這場議程沒有問答。'
        : view.status === 'open' ? '問答已經開放，請掃描會場螢幕上的 QR Code 作答。'
        : '問答尚未開放。議程結束時會自動開放，到 17:00 截止。';
      return;
    }
    message.textContent = `答對 ${view.correctCount}／${view.questions.length} 題。`;
    message.insertAdjacentHTML('afterend', `<ol class="quiz-review">${view.questions.map((q: { prompt: string; options: string[]; selectedIndex: number; correctIndex: number; correct: boolean; explanation?: string }) => `<li><p class="quiz-review-prompt">${esc(q.prompt)}</p><p class="${q.correct ? 'is-correct' : 'is-wrong'}">${q.correct ? '✓ 答對' : '✗ 答錯'}：${esc(q.options[q.selectedIndex] ?? '')}${q.correct ? '' : `（正解：${esc(q.options[q.correctIndex] ?? '')}）`}</p>${q.explanation ? `<p class="quiz-review-note">${esc(q.explanation)}</p>` : ''}</li>`).join('')}</ol>`);
  } catch {
    message.textContent = '暫時無法載入問答結果。';
  }
}

// After a check-in the check-in page sends the player here: ?notes=<station>[&checkin=new] opens that island's
// shared notes, the same page the island's 共編筆記 stamp opens.
void (async () => {
  const params = new URLSearchParams(location.search);
  const stationId = params.get('notes');
  const token = readSessionToken();
  if (!stationId || !token) return;
  const fresh = params.get('checkin') === 'new';
  history.replaceState(null, '', location.pathname);
  const island = mapIslands.find((entry) => entry.agendaId === stationId);
  const button = island ? document.querySelector<HTMLElement>(`[data-map-island-id="${CSS.escape(island.id)}"]`) : null;
  if (!island || !button) return;
  await refreshActivity();
  show(island.title, button);
  mapIslandReturn = island;
  void openParticipationFeature('notes', stationId);
  if (fresh) showAchievement({ title: '簽到成功', body: '已留下足跡，+5 QXP。下面是這場議程的共編筆記，可以和現場的人一起記。', badge: '+5' });
})();

// Poster tag taps land here: ?poster=<id>[&gain=n] opens that guide entry; a tag tapped before signing in is
// kept in localStorage and collected once the attendee signs in with their lanyard.
void (async () => {
  const params = new URLSearchParams(location.search);
  const token = readSessionToken();
  let poster = params.get('poster');
  let gain = params.get('gain');
  if (!poster && token) {
    try {
      const pending = JSON.parse(localStorage.getItem('qracon.poster.pending') ?? 'null');
      if (pending) localStorage.removeItem('qracon.poster.pending');
      if (pending && pending.exp > Date.now()) {
        const { collectPoster } = await import('./poster-tap');
        const result = await collectPoster(pending.serial, token).catch(() => null);
        if (result?.fragmentId) {
          const { posterResultUrl } = await import('./poster-tap');
          location.replace(posterResultUrl(result));
          return;
        }
        if (result) { poster = result.posterId ?? null; gain = result.first ? String(result.points) : null; }
      }
    } catch { /* ignore */ }
  }
  if (params.has('fragment')) {
    const count = Number(params.get('count')) || 0;
    const isNew = params.get('new') === '1';
    const points = params.get('gain') ?? '0';
    const awards = (params.get('awards') ?? '').split(',').filter(Boolean);
    history.replaceState(null, '', location.pathname);
    showAchievement(isNew
      ? { title: `找到第 ${count} 枚會場碎片`, body: `${fragmentMeter(count)}\n已收集 ${count}／13 枚${Number(points) > 0 ? `，+${points} QXP` : ''}\n${count < 11 ? `再找 ${11 - count} 枚就能取得「會場尋寶者」徽章。` : count < 13 ? `再找 ${13 - count} 枚解鎖「碎片全收集」。` : '全部集齊了！'}`, badge: `${count}/13` }
      : { title: '這枚碎片已經收集過了', body: `${fragmentMeter(count)}\n目前共收集 ${count}／13 枚碎片。`, badge: `${count}/13` });
    if (awards.includes('nfc-collector')) showAchievement({ title: '取得「會場尋寶者」徽章', body: '你已經集到 11 枚會場碎片。集齊 13 枚還有「碎片全收集」成就。', badge: '★' });
    if (awards.includes('nfc-full-set')) showAchievement({ title: '解鎖「碎片全收集」成就', body: '13 枚會場碎片全部到手，太厲害了！', badge: '13/13' });
    return;
  }
  if (params.has('poster') || params.has('gain') || params.has('poster-error') || params.has('poster-login')) history.replaceState(null, '', location.pathname);
  const opener = document.querySelector<HTMLElement>('[data-panel="量子圖鑑"]');
  if (params.has('poster-login') && !token) {
    const login = document.querySelector<HTMLElement>('[data-panel="登入"]') ?? opener;
    if (login) show('登入', login);
    content.querySelector('.panel-intro h3')?.insertAdjacentHTML('beforebegin', '<p class="auth-status" role="status">已記下這張 QR Code。登入後就會自動收集。</p>');
    return;
  }
  if (!poster || !opener) return;
  pendingGuideEntry = poster;
  show('量子圖鑑', opener);
  if (gain) {
    content.insertAdjacentHTML('afterbegin', `<p class="auth-status poster-gain" role="status">收集到新海報！+${esc(gain)} QXP</p>`);
    // Popup for the new poster, and for the chapter it completes (all of a chapter's posters collected).
    const entry = quantumGuideEntries.find(({ id }) => id === poster);
    void loadPosterScans(token).then(() => {
      showAchievement({ title: '收集到新海報！', body: `${entry?.title ?? '海報'}\n+${gain} QXP，已加入量子圖鑑。`, badge: '＋' + gain });
      const chapter = entry?.parent ? quantumGuideEntries.find(({ id }) => id === entry.parent) : null;
      if (chapter && guideTopics(chapter.id).every((id) => posterScans.has(id))) {
        showAchievement({ title: `解鎖篇章：${chapter.title}`, body: '這個篇章的海報全部收集完成，篇章介紹已解鎖。', badge: '★' });
      }
    });
  }
})();

// Lottery: an attendee's phone shows a full-screen "you won" once per draw, and keeps checking every 15 s.
void (() => {
  const SEEN_KEY = 'qracon.lottery.seen';
  const check = async () => {
    const token = readSessionToken();
    if (!token || currentRole() !== 'attendee' || document.hidden) return;
    try {
      const response = await apiRequest('/api/me/lottery', token);
      if (!response.ok) return;
      const wins = await response.json() as { drawId: number; prizeId: number; prize: string; hasImage: boolean; claimed: boolean }[];
      let seen: number[] = [];
      try { seen = JSON.parse(localStorage.getItem(SEEN_KEY) ?? '[]'); } catch { /* ignore */ }
      const fresh = wins.find((w) => !w.claimed && !seen.includes(w.drawId));
      if (!fresh || document.querySelector('.lottery-win')) return;
      try { localStorage.setItem(SEEN_KEY, JSON.stringify([...seen, fresh.drawId])); } catch { /* ignore */ }
      const overlay = document.createElement('div');
      overlay.className = 'lottery-win';
      overlay.setAttribute('role', 'alertdialog');
      overlay.setAttribute('aria-label', '抽獎中獎通知');
      const origin = (import.meta.env.PUBLIC_API_BASE_URL ?? '').trim();
      const api = origin === 'same-origin' || !origin ? location.origin : new URL(origin).origin;
      overlay.innerHTML = `<div class="lottery-win-card"><p class="eyebrow">QRACON 2026 / LUCKY DRAW</p><h2>恭喜你抽中了！</h2>${fresh.hasImage ? `<img src="${api}/api/lottery/prizes/${fresh.prizeId}/image" alt="" />` : ''}<p class="lottery-win-prize"></p><p>請帶著你的吊牌到台前，由工作人員感應確認後領獎。</p><button type="button">我知道了</button></div>`;
      overlay.querySelector('.lottery-win-prize')!.textContent = fresh.prize;
      overlay.querySelector('button')!.addEventListener('click', () => overlay.remove());
      document.body.append(overlay);
      navigator.vibrate?.([200, 100, 200]);
    } catch { /* try again later */ }
  };
  window.setTimeout(() => void check(), 3000);
  window.setInterval(() => void check(), 15_000);
})();

// First sign-in: every attendee picks a nickname (one KKTIX order can carry several tickets under the
// buyer's name, so the nickname is what tells them apart in the game, lottery and results).
void (async () => {
  const token = readSessionToken();
  if (!token) return;
  // The role is resolved asynchronously after load; wait for it (up to ~15 s).
  for (let i = 0; i < 30 && currentRole() === null; i++) await new Promise((resolve) => setTimeout(resolve, 500));
  if (currentRole() !== 'attendee' || currentStaffRole() === 'worker') return;
  let current = '';
  try {
    const r = await apiRequest('/api/me/nickname', token);
    if (!r.ok) return;
    current = ((await r.json()) as { nickname: string }).nickname;
  } catch { return; }
  if (current) return;
  const overlay = document.createElement('div');
  overlay.className = 'nickname-gate';
  overlay.setAttribute('role', 'dialog');
  overlay.setAttribute('aria-modal', 'true');
  overlay.setAttribute('aria-labelledby', 'nickname-gate-title');
  overlay.innerHTML = `<form class="nickname-gate-card"><p class="eyebrow">WELCOME / 歡迎來到 QRACON 2026</p><h2 id="nickname-gate-title">先取一個暱稱吧</h2><p>暱稱會顯示在你的個人檔案、抽獎與成果畫面上。</p><input name="nickname" maxlength="20" required autocomplete="nickname" placeholder="例如：量子小貓" /><p class="nickname-gate-error" role="alert"></p><button type="submit">開始冒險</button></form>`;
  const form = overlay.querySelector('form')!;
  const input = form.querySelector('input')!;
  const error = form.querySelector<HTMLElement>('.nickname-gate-error')!;
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    const nickname = input.value.trim();
    if (!nickname) return;
    error.textContent = '';
    try {
      const r = await apiRequest('/api/me/nickname', token, { nickname });
      if (!r.ok) { const { error: code } = await r.json().catch(() => ({ error: '' })); error.textContent = code === 'nickname_taken' ? '這個暱稱已經有人使用，換一個吧。' : '暱稱需 1–20 字，且不能包含 @ < >。'; return; }
      overlay.remove();
      location.reload();
    } catch { error.textContent = '連線中斷，請再試一次。'; }
  });
  document.body.append(overlay);
  input.focus();
})();

function roleTag() {
  const role = currentRole();
  // The super admin gets no tag (2026-12-02); other staff keep theirs.
  const label = sessionRole?.super ? '' : role === 'admin' ? '管理員' : role === 'worker' || sessionRole?.crew ? '工作人員' : '';
  return label ? `<span class="staff-role-chip">${label}</span>` : '';
}

// Sign-ups: keep the cached bookings in sync (reload when they change). Booking itself happens on the lab island.
void (async () => {
  const token = readSessionToken();
  if (!token) {
    if (registeredSet.size) { try { localStorage.removeItem(SIGNUP_CACHE_KEY); } catch { /* ignore */ } location.reload(); }
    return;
  }
  type Mine = { event: string; group: string };
  let mine: Mine[] = [];
  try {
    const r = await apiRequest('/api/me/signups', token);
    if (!r.ok) return;
    mine = await r.json() as Mine[];
  } catch { return; }
  const next = [...new Set(mine.flatMap((m) => [m.event, m.group]))].sort();
  if (next.join(',') !== [...registeredSet].sort().join(',')) {
    try { localStorage.setItem(SIGNUP_CACHE_KEY, JSON.stringify(next)); } catch { return; }
    location.reload();
    return;
  }
})();

initNotifications();
autoStartTour(() => currentRole() === 'attendee' && Boolean(readSessionToken()));
document.addEventListener('click', (event) => {
  if (!(event.target instanceof Element) || !event.target.closest('[data-tour-start]')) return;
  if (dialog.open) dialog.close();
  window.setTimeout(startTour, 250);
});

// New announcements pop up on the phone (checked on load and every 30 s); each is shown once per device.
void (() => {
  const SEEN_KEY = 'qracon.notices.seen';
  const readSeen = (): string[] => { try { return JSON.parse(localStorage.getItem(SEEN_KEY) ?? '[]'); } catch { return []; } };
  const check = async () => {
    const token = readSessionToken();
    if (!token || document.hidden || document.querySelector('.notice-popup, .nickname-gate, .lottery-win')) return;
    let items: { id: string; title: string; bodyMarkdown: string; isPinned: boolean }[] = [];
    try { const r = await apiRequest('/api/announcements', token); if (!r.ok) return; items = await r.json(); } catch { return; }
    const seen = readSeen();
    const fresh = items.filter((a) => !seen.includes(a.id));
    if (!fresh.length) return;
    const overlay = document.createElement('div');
    overlay.className = 'notice-popup';
    overlay.setAttribute('role', 'alertdialog');
    overlay.setAttribute('aria-labelledby', 'notice-popup-title');
    overlay.innerHTML = `<div class="notice-popup-card"><p class="eyebrow">NOTICE / 大會公告${fresh.length > 1 ? `（${fresh.length} 則新公告）` : ''}</p><div class="notice-popup-list"></div><button type="button">我知道了</button></div>`;
    const list = overlay.querySelector('.notice-popup-list')!;
    fresh.forEach((a, i) => {
      const art = document.createElement('article');
      art.innerHTML = `<h2${i === 0 ? ' id="notice-popup-title"' : ''}></h2><p></p>`;
      art.querySelector('h2')!.textContent = a.title;
      art.querySelector('p')!.innerHTML = esc(a.bodyMarkdown).replace(/\n/g, '<br>');
      list.append(art);
    });
    overlay.querySelector('button')!.addEventListener('click', () => {
      try { localStorage.setItem(SEEN_KEY, JSON.stringify([...new Set([...readSeen(), ...fresh.map((a) => a.id)])].slice(-200))); } catch { /* ignore */ }
      overlay.remove();
    });
    document.body.append(overlay);
    navigator.vibrate?.(120);
  };
  window.setTimeout(() => void check(), 4000);
  window.setInterval(() => void check(), 30_000);
})();
