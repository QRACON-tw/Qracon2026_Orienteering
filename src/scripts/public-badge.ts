// M16 公開 NFC 徽章頁：GitHub Pages 直接開啟 /b/<token> 會回 404.html，由此讀取原始路徑並呈現徽章。
// 只以 textContent 輸出 API 值；不顯示 token、user ID 或快照版本。

import { levelStamp } from './level-stamp';
import { ATTENDEE_SESSION_KEY, readSavedSession } from './checkin-api';

const SESSION_TOKEN_KEY = 'qracon.session';
const CONFIGURED_API_BASE = (import.meta.env.PUBLIC_API_BASE_URL ?? '').trim().replace(/\/+$/, '');
// 'same-origin' lets a reverse-proxied preview reach the API through the page's own origin;
// the https-or-loopback check below still applies to the resolved origin.
const API_BASE_URL = CONFIGURED_API_BASE === 'same-origin' ? window.location.origin : CONFIGURED_API_BASE;
const RAW_BASE = import.meta.env.BASE_URL || '/';
const BASE_PATH = RAW_BASE.endsWith('/') ? RAW_BASE : `${RAW_BASE}/`;
const LOOPBACK_HOSTS = new Set(['localhost', '127.0.0.1', '[::1]']);
const TOKEN_PATTERN = /^[0-9A-HJKMNP-TV-Z]{10}$/;
const LEVELS = new Set(['Q', 'S', 'SS', 'SSS']);
const REQUEST_TIMEOUT_MS = 12_000;
/** 請求期間 session 改變時，最多重新確認的次數，避免持續切換時無限重查。 */
const MAX_SESSION_RECHECKS = 2;
const AVATAR_IDS = new Set(['quantum-scout', 'starlight-guide', 'orbit-explorer', 'compass-keeper', 'island-guardian', 'nebula-observer']);

type BadgeSummary = { level: string; qxp: number; qualifyingActivityCount: number; isOwner: boolean };
type OwnerResult = {
  displayName: string;
  avatarId: string | null;
  level: string;
  qxp: number;
  qualifyingActivityCount: number;
  lotteryTicketCount: number;
  cutoffAt: Date;
  snapshotCreatedAt: Date;
};
type ApiResponse = { status: number; body: unknown } | { status: 0; body: null };

function byId<T extends HTMLElement>(id: string): T {
  const element = document.getElementById(id);
  if (!element) throw new Error(`missing #${id}`);
  return element as T;
}

const ui = {
  title: byId<HTMLHeadingElement>('badge-title'),
  eyebrow: byId<HTMLParagraphElement>('badge-eyebrow'),
  status: byId<HTMLParagraphElement>('badge-status'),
  summary: byId<HTMLElement>('badge-summary'),
  level: byId<HTMLParagraphElement>('badge-level'),
  qxp: byId<HTMLElement>('badge-qxp'),
  ownerHint: byId<HTMLElement>('badge-owner-hint'),
  ownerHintText: byId<HTMLParagraphElement>('badge-owner-hint-text'),
  ownerHintLink: byId<HTMLAnchorElement>('badge-owner-hint-link'),
  recap: byId<HTMLElement>('badge-recap'),
  recapTitle: byId<HTMLHeadingElement>('badge-recap-title'),
  recapStatus: byId<HTMLParagraphElement>('badge-recap-status'),
  recapContent: byId<HTMLDivElement>('badge-recap-content'),
  recapAvatar: byId<HTMLImageElement>('badge-recap-avatar'),
  recapName: byId<HTMLElement>('badge-recap-name'),
  recapLevel: byId<HTMLElement>('badge-recap-level'),
  recapQxp: byId<HTMLElement>('badge-recap-qxp'),
  recapTickets: byId<HTMLElement>('badge-recap-tickets'),
  recapCutoff: byId<HTMLTimeElement>('badge-recap-cutoff'),
  recapCreated: byId<HTMLTimeElement>('badge-recap-created'),
  recapRetry: byId<HTMLButtonElement>('badge-recap-retry'),
  recapLogin: byId<HTMLAnchorElement>('badge-recap-login'),
  message: byId<HTMLElement>('badge-message'),
  messageTitle: byId<HTMLHeadingElement>('badge-message-title'),
  messageText: byId<HTMLParagraphElement>('badge-message-text'),
  retry: byId<HTMLButtonElement>('badge-retry'),
  login: byId<HTMLAnchorElement>('badge-login'),
};

for (const link of [ui.ownerHintLink, ui.recapLogin, ui.login]) link.href = BASE_PATH;

const numberFormat = new Intl.NumberFormat('zh-TW');
const dateFormat = new Intl.DateTimeFormat('zh-TW', {
  timeZone: 'Asia/Taipei',
  year: 'numeric',
  month: 'long',
  day: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
});

// ---------- 路徑與 API URL ----------

type RouteMatch = { kind: 'badge'; token: string } | { kind: 'invalid-badge' } | { kind: 'not-found' };

function parseRoute(pathname: string): RouteMatch {
  if (!pathname.startsWith(BASE_PATH)) return { kind: 'not-found' };
  const rest = pathname.slice(BASE_PATH.length);
  if (rest !== 'b' && !rest.startsWith('b/')) return { kind: 'not-found' };
  const match = /^b\/([^/]+)\/?$/.exec(rest);
  if (!match) return { kind: 'invalid-badge' };
  // 必須原樣符合 10 碼大寫 Crockford Base32；小寫或其他字元不轉換、不查詢 API。
  const token = match[1];
  return TOKEN_PATTERN.test(token) ? { kind: 'badge', token } : { kind: 'invalid-badge' };
}

function apiOrigin(): string | null {
  if (!API_BASE_URL) return null;
  try {
    const url = new URL(API_BASE_URL);
    const loopback = LOOPBACK_HOSTS.has(url.hostname);
    if (url.protocol !== 'https:' && !(url.protocol === 'http:' && loopback)) return null;
    if (url.username || url.password) return null;
    return url.origin;
  } catch {
    return null;
  }
}

// ---------- session ----------

function readSession(): string {
  try {
    return sessionStorage.getItem(SESSION_TOKEN_KEY)?.trim() || readSavedSession();
  } catch {
    return readSavedSession();
  }
}

/** 只在 storage 仍保存本次請求所用憑證時清除，避免覆蓋其他分頁剛寫入的新登入。 */
function clearSessionIfUnchanged(token: string): void {
  try {
    const current = sessionStorage.getItem(SESSION_TOKEN_KEY)?.trim() ?? '';
    if (current && current === token) { sessionStorage.removeItem(SESSION_TOKEN_KEY); localStorage.removeItem(ATTENDEE_SESSION_KEY); }
  } catch {
    // storage 不可用時無需處理
  }
}

// ---------- fetch ----------

const activeRequests = new Set<AbortController>();

/** 頁面離開時中止所有進行中的請求；其回應亦會因序號失效而被丟棄。 */
function abortActiveRequests(): void {
  for (const controller of activeRequests) controller.abort();
  activeRequests.clear();
}

async function getJson(origin: string, path: string, bearer: string | null): Promise<ApiResponse> {
  const controller = new AbortController();
  activeRequests.add(controller);
  const timer = window.setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
  const headers: Record<string, string> = { Accept: 'application/json' };
  if (bearer) headers.Authorization = `Bearer ${bearer}`;
  try {
    const response = await fetch(new URL(path, origin), {
      method: 'GET',
      headers,
      credentials: 'omit',
      redirect: 'error',
      cache: 'no-store',
      referrerPolicy: 'no-referrer',
      signal: controller.signal,
    });
    let body: unknown = null;
    const type = response.headers.get('Content-Type') ?? '';
    if (/^application\/json\b/i.test(type)) {
      try { body = await response.json(); } catch { body = null; }
    }
    return { status: response.status, body };
  } catch {
    return { status: 0, body: null };
  } finally {
    window.clearTimeout(timer);
    activeRequests.delete(controller);
  }
}

function errorCode(body: unknown): string {
  if (body && typeof body === 'object' && typeof (body as { error?: unknown }).error === 'string') {
    return (body as { error: string }).error;
  }
  return '';
}

// ---------- 驗證 ----------

/** 契約只保證非負安全整數，不另設任意上限。 */
function isCount(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0;
}

function parseBadge(body: unknown): BadgeSummary | null {
  if (!body || typeof body !== 'object' || Array.isArray(body)) return null;
  const value = body as Record<string, unknown>;
  if (typeof value.level !== 'string' || !LEVELS.has(value.level)) return null;
  if (!isCount(value.qxp) || !isCount(value.qualifyingActivityCount)) return null;
  if (typeof value.isOwner !== 'boolean') return null;
  return { level: value.level, qxp: value.qxp, qualifyingActivityCount: value.qualifyingActivityCount, isOwner: value.isOwner };
}

function parseDate(value: unknown): Date | null {
  if (typeof value !== 'string' || value.length > 64) return null;
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? null : date;
}

function cleanDisplayName(value: unknown): string | null {
  if (typeof value !== 'string') return null;
  // 移除控制字元與雙向覆寫字元，避免顯示被惡意排版。
  const cleaned = value.replace(/[\u0000-\u001f\u007f-\u009f‎‏‪-‮⁦-⁩]/g, '').trim();
  if (!cleaned || [...cleaned].length > 64) return null;
  return cleaned;
}

function parseOwnerResult(body: unknown): OwnerResult | null {
  if (!body || typeof body !== 'object' || Array.isArray(body)) return null;
  const value = body as Record<string, unknown>;
  const displayName = cleanDisplayName(value.displayName);
  const cutoffAt = parseDate(value.cutoffAt);
  const snapshotCreatedAt = parseDate(value.snapshotCreatedAt);
  if (!displayName || !cutoffAt || !snapshotCreatedAt) return null;
  if (typeof value.level !== 'string' || !LEVELS.has(value.level)) return null;
  if (!isCount(value.qxp) || !isCount(value.qualifyingActivityCount) || !isCount(value.lotteryTicketCount)) return null;
  const avatarId = typeof value.avatarId === 'string' && AVATAR_IDS.has(value.avatarId) ? value.avatarId : null;
  return {
    displayName,
    avatarId,
    level: value.level,
    qxp: value.qxp,
    qualifyingActivityCount: value.qualifyingActivityCount,
    lotteryTicketCount: value.lotteryTicketCount,
    cutoffAt,
    snapshotCreatedAt,
  };
}

// ---------- 畫面 ----------

function setTitle(text: string): void {
  ui.title.textContent = text;
  const mark = document.createElement('span');
  mark.setAttribute('aria-hidden', 'true');
  mark.textContent = '。';
  ui.title.append(mark);
}

/**
 * 隱藏並清空本人回顧的所有敏感欄位、清除 ownerSession，並讓進行中的回顧請求失效。
 * 用於 pagehide（避免 bfcache 保留私人資料）、重新確認徽章及 session 不一致時。
 */
function clearRecap(): void {
  recapSequence++;
  ownerSession = '';
  ui.recap.hidden = true;
  ui.recap.setAttribute('aria-busy', 'false');
  ui.recapContent.hidden = true;
  for (const element of [ui.recapName, ui.recapLevel, ui.recapQxp, ui.recapTickets, ui.recapCutoff, ui.recapCreated]) {
    element.textContent = '';
  }
  ui.recapCutoff.dateTime = '';
  ui.recapCreated.dateTime = '';
  ui.recapAvatar.className = 'recap-avatar';
  ui.recapStatus.textContent = '';
  ui.recapStatus.hidden = true;
  ui.recapRetry.hidden = true;
  ui.recapLogin.hidden = true;
}

function resetView(): void {
  clearRecap();
  ui.summary.hidden = true;
  ui.ownerHint.hidden = true;
  ui.message.hidden = true;
  ui.retry.hidden = true;
  ui.login.hidden = true;
}

function showMessage(options: { pageTitle: string; heading: string; text: string; status: string; retry?: boolean; login?: boolean }): void {
  resetView();
  document.title = `${options.pageTitle}｜QRACON 2026`;
  setTitle(options.pageTitle);
  ui.status.textContent = options.status;
  ui.messageTitle.textContent = options.heading;
  ui.messageText.textContent = options.text;
  ui.retry.hidden = !options.retry;
  ui.login.hidden = !options.login;
  ui.message.hidden = false;
}

function showNotFoundPage(): void {
  ui.eyebrow.textContent = 'QRACON / 404';
  showMessage({
    pageTitle: '找不到這個頁面',
    heading: '這裡沒有可探索的內容',
    text: '網址可能有誤，或頁面已移動。可以從量子冒險地圖重新出發。',
    status: '找不到頁面。',
  });
}

function showUnavailable(): void {
  showMessage({
    pageTitle: '這枚徽章尚未啟用',
    heading: '這枚徽章尚未啟用',
    text: '徽章可能尚未交付，或活動成果尚未結算完成。如果這是你的徽章，請稍後再試；也可以先回首頁登入，登入後按瀏覽器的「上一頁」回到這裡重新確認。',
    status: '這枚徽章尚未啟用。',
    login: true,
  });
}

function showClosed(): void {
  showMessage({
    pageTitle: '活動回顧目前未開放',
    heading: '活動回顧目前未開放',
    text: '會後成果開放後，即可透過這枚徽章查看冒險摘要。',
    status: '活動回顧目前未開放。',
  });
}

function showServiceError(text: string): void {
  showMessage({
    pageTitle: '暫時無法讀取徽章',
    heading: '暫時無法讀取徽章',
    text,
    status: '暫時無法讀取徽章。',
    retry: true,
  });
}

function showSummary(badge: BadgeSummary, sentSession: boolean): void {
  resetView();
  document.title = '冒險徽章｜QRACON 2026';
  setTitle('量子冒險徽章');
  ui.level.innerHTML = levelStamp(badge.level);
  ui.qxp.textContent = numberFormat.format(badge.qxp);
  ui.summary.hidden = false;
  ui.status.textContent = `已載入徽章摘要：${badge.qxp} QXP。`;

  if (!badge.isOwner) {
    ui.ownerHintText.textContent = sentSession
      ? '完整回顧只提供徽章持有人查看；目前登入的帳號無法開啟這枚徽章的回顧。'
      : '如果這是你的徽章，請回首頁登入；登入後按瀏覽器的「上一頁」回到這裡，即會自動顯示你的完整回顧。';
    ui.ownerHintLink.hidden = sentSession;
    ui.ownerHint.hidden = false;
  }
}

function setRecapState(options: { status: string; busy?: boolean; retry?: boolean; login?: boolean }): void {
  ui.recap.hidden = false;
  ui.recap.setAttribute('aria-busy', options.busy ? 'true' : 'false');
  ui.recapStatus.textContent = options.status;
  ui.recapStatus.hidden = options.status === '';
  ui.recapRetry.hidden = !options.retry;
  ui.recapLogin.hidden = !options.login;
}

function renderRecap(result: OwnerResult): void {
  ui.recapName.textContent = result.displayName;
  const avatarId = result.avatarId ?? 'quantum-scout';
  ui.recapAvatar.className = `recap-avatar avatar-theme-${avatarId}`;
  ui.recapAvatar.src = `${import.meta.env.BASE_URL}avatars/${avatarId}.webp`;
  ui.recapLevel.innerHTML = levelStamp(result.level);
  ui.recapQxp.textContent = numberFormat.format(result.qxp);
  ui.recapTickets.textContent = `${numberFormat.format(result.lotteryTicketCount)} 張`;
  ui.recapCutoff.dateTime = result.cutoffAt.toISOString();
  ui.recapCutoff.textContent = dateFormat.format(result.cutoffAt);
  ui.recapCreated.dateTime = result.snapshotCreatedAt.toISOString();
  ui.recapCreated.textContent = dateFormat.format(result.snapshotCreatedAt);
  ui.recapContent.hidden = false;
  setRecapState({ status: '' });
}

// ---------- 流程 ----------

let badgeSequence = 0;
let recapSequence = 0;
let ownerSession = '';

/** 目前 sessionStorage 的憑證是否仍與此次請求所用相同。 */
function sessionUnchanged(session: string): boolean {
  return readSession() === session;
}

async function loadOwnerRecap(origin: string, token: string, session: string): Promise<void> {
  // 只有徽章 API 剛以同一 session 確認 isOwner===true，且 session 仍未變更時才發出本人請求。
  if (!session || ownerSession !== session || !sessionUnchanged(session)) {
    void loadBadge(token);
    return;
  }
  const sequence = ++recapSequence;
  ui.recapContent.hidden = true;
  setRecapState({ status: '正在載入你的冒險回顧…', busy: true });
  const response = await getJson(origin, '/api/me/results', session);
  if (sequence !== recapSequence) return;
  // 回應期間登出或切換帳號：丟棄私人回應，回到徽章 API 依目前 session 重新判定。
  if (!sessionUnchanged(session)) {
    void loadBadge(token);
    return;
  }

  if (response.status === 200) {
    const result = parseOwnerResult(response.body);
    if (result) {
      renderRecap(result);
      return;
    }
    setRecapState({ status: '回顧資料格式異常，暫時無法顯示。', retry: true });
    return;
  }
  const code = errorCode(response.body);
  if (response.status === 401) {
    clearSessionIfUnchanged(session);
    ownerSession = '';
    setRecapState({ status: '登入狀態已失效。請回首頁重新登入，登入後按瀏覽器的「上一頁」回到這裡。', login: true });
  } else if (response.status === 403 && code === 'post_event_results_closed') {
    setRecapState({ status: '活動回顧目前未開放。' });
  } else if (response.status === 409) {
    setRecapState({ status: '成果仍在結算中，請稍後再試。', retry: true });
  } else if (response.status === 404) {
    setRecapState({ status: '目前找不到你的回顧資料。' });
  } else {
    setRecapState({ status: '暫時無法載入回顧，請稍後再試。', retry: true });
  }
}

async function loadBadge(token: string, recheck = 0): Promise<void> {
  const sequence = ++badgeSequence;
  // 重新確認前先撤下任何本人回顧，直到徽章 API 依目前 session 再次確認持有人。
  clearRecap();
  ui.ownerHint.hidden = true;
  const origin = apiOrigin();
  if (!origin) {
    showMessage({
      pageTitle: '暫時無法讀取徽章',
      heading: '徽章服務尚未設定',
      text: '徽章服務尚未設定安全的 API 網址，目前無法讀取徽章。',
      status: '徽章服務尚未設定。',
    });
    return;
  }

  ui.retry.disabled = true;
  ui.status.textContent = '正在確認這枚徽章的狀態…';
  const path = `/api/badges/${encodeURIComponent(token)}`;
  let session = readSession();
  let response = await getJson(origin, path, session || null);
  if (sequence !== badgeSequence) return;

  // 無效或過期憑證：只清除仍是本次送出的 session，匿名重試一次。
  if (response.status === 401 && session) {
    clearSessionIfUnchanged(session);
    session = '';
    response = await getJson(origin, path, null);
    if (sequence !== badgeSequence) return;
  }

  // 處理回應前核對 session：請求期間登出、登入或切換帳號時，丟棄此回應並依目前 session 重新確認。
  if (!sessionUnchanged(session)) {
    if (recheck < MAX_SESSION_RECHECKS) {
      void loadBadge(token, recheck + 1);
      return;
    }
    ui.retry.disabled = false;
    showServiceError('登入狀態在讀取期間變更，請重新整理後再試。');
    return;
  }
  ui.retry.disabled = false;

  if (response.status === 200) {
    const badge = parseBadge(response.body);
    if (!badge) {
      showServiceError('徽章資料格式異常，請稍後再試。');
      return;
    }
    showSummary(badge, Boolean(session));
    if (badge.isOwner === true && session) {
      ownerSession = session;
      void loadOwnerRecap(origin, token, session);
    } else {
      ownerSession = '';
    }
    return;
  }

  const code = errorCode(response.body);
  // 只有 API 明確回 404 badge_unavailable 才視為尚未啟用；代理或錯誤網址的 404 屬服務錯誤。
  if (response.status === 404 && code === 'badge_unavailable') showUnavailable();
  else if (response.status === 403 && code === 'post_event_feature_closed') showClosed();
  else if (response.status === 0) showServiceError('網路連線不穩或服務沒有回應，請確認連線後重新整理。');
  else showServiceError('徽章服務暫時無法使用，請稍後再試。');
}

// 離開頁面（含進入 bfcache）時立即撤下私人資料，並讓所有舊非同步回應失效。
window.addEventListener('pagehide', () => {
  badgeSequence++;
  abortActiveRequests();
  clearRecap();
  ui.ownerHint.hidden = true;
});

const route = parseRoute(window.location.pathname);
if (route.kind === 'not-found') {
  showNotFoundPage();
} else if (route.kind === 'invalid-badge') {
  showUnavailable();
} else {
  const { token } = route;
  ui.retry.addEventListener('click', () => { void loadBadge(token); });
  ui.recapRetry.addEventListener('click', () => {
    const origin = apiOrigin();
    // 僅在徽章 API 已確認持有人且憑證未變更時重試本人回顧。
    if (origin && ownerSession && sessionUnchanged(ownerSession)) void loadOwnerRecap(origin, token, ownerSession);
    else void loadBadge(token);
  });
  // 從 bfcache 恢復（例如登入後按上一頁）：重新查詢徽章 API，依目前 session 再判定 isOwner。
  window.addEventListener('pageshow', (event) => {
    if (event.persisted) void loadBadge(token);
  });
  void loadBadge(token);
}
