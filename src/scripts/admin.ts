const SESSION_TOKEN_KEY = 'qracon.session';
const CONFIGURED_API_BASE = (import.meta.env.PUBLIC_API_BASE_URL ?? '').trim().replace(/\/+$/, '');
// 'same-origin' lets a reverse-proxied preview reach the API through the page's own origin;
// the https-or-loopback check below still applies to the resolved origin.
const API_BASE_URL = CONFIGURED_API_BASE === 'same-origin' ? window.location.origin : CONFIGURED_API_BASE;
type AdminApiPath = '/api/auth/login' | '/api/auth/logout' | '/api/admin/export.csv' | '/api/admin/post-event/feature' | '/api/admin/settlements/snapshots' | '/api/admin/settlements/lottery-lock' | '/api/admin/badges/status' | '/api/admin/badges/revoke';

type SettlementSnapshot = {
  id: string;
  version: number;
  status: 'ready' | 'locked';
  cutoffAt: string;
  scoreEventCount: number;
  attendeeCount: number;
  ticketCount: number;
  createdAt: string;
  lockedAt: string | null;
};

type BadgeStatus = { nfcWritten: boolean; handedAt: string | null };

function apiEndpoint(path: AdminApiPath): URL | null {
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

const status = document.querySelector<HTMLElement>('[data-admin-status]')!;
const loginForm = document.querySelector<HTMLFormElement>('[data-admin-login]')!;
const downloadButton = document.querySelector<HTMLButtonElement>('[data-download]')!;
const logoutButton = document.querySelector<HTMLButtonElement>('[data-logout]')!;
const featurePanel = document.querySelector<HTMLElement>('[data-feature-panel]')!;
const featureStateLabel = document.querySelector<HTMLElement>('[data-feature-state]')!;
const featureUpdatedLabel = document.querySelector<HTMLElement>('[data-feature-updated]')!;
const featureActorLabel = document.querySelector<HTMLElement>('[data-feature-actor]')!;
const featureStatus = document.querySelector<HTMLElement>('[data-feature-status]')!;
const featureRefreshButton = document.querySelector<HTMLButtonElement>('[data-feature-refresh]')!;
const featureEnableButton = document.querySelector<HTMLButtonElement>('[data-feature-enable]')!;
const featureDisableButton = document.querySelector<HTMLButtonElement>('[data-feature-disable]')!;
const settlementPanel = document.querySelector<HTMLElement>('[data-settlement-panel]')!;
const settlementRefreshButton = document.querySelector<HTMLButtonElement>('[data-settlement-refresh]')!;
const settlementCreateButton = document.querySelector<HTMLButtonElement>('[data-settlement-create]')!;
const settlementStatus = document.querySelector<HTMLElement>('[data-settlement-status]')!;
const snapshotList = document.querySelector<HTMLElement>('[data-snapshot-list]')!;
const badgePanel = document.querySelector<HTMLElement>('[data-badge-panel]')!;
const badgeForm = document.querySelector<HTMLFormElement>('[data-badge-status-form]')!;
const badgeTokenInput = badgeForm.querySelector<HTMLInputElement>('input[name="token"]')!;
const badgeActionSelect = badgeForm.querySelector<HTMLSelectElement>('select[name="action"]')!;
const badgeSubmitButton = badgeForm.querySelector<HTMLButtonElement>('[data-badge-submit]')!;
const badgeStatus = document.querySelector<HTMLElement>('[data-badge-status]')!;
const badgeRotateForm = document.querySelector<HTMLFormElement>('[data-badge-rotate-form]')!;
const badgeRotateInput = badgeRotateForm.querySelector<HTMLInputElement>('input[name="token"]')!;
const badgeRotateButton = badgeRotateForm.querySelector<HTMLButtonElement>('[data-badge-rotate]')!;
const badgeRotateStatus = document.querySelector<HTMLElement>('[data-badge-rotate-status]')!;
const badgeReplacementPanel = document.querySelector<HTMLElement>('[data-badge-replacement-panel]')!;
const badgeReplacement = document.querySelector<HTMLElement>('[data-badge-replacement]')!;
const badgeCopyButton = document.querySelector<HTMLButtonElement>('[data-badge-copy]')!;
const loginButton = loginForm.querySelector<HTMLButtonElement>('button[type="submit"]')!;
const hasApiEndpoint = apiEndpoint('/api/auth/login') !== null;
let actionInProgress = false;
let featureLoadInProgress = false;
let featureLoadGeneration = 0;
let settlementLoadInProgress = false;
let settlementLoadGeneration = 0;
let featureState: { enabled: boolean; updatedAt: string | null; updatedBy: string | null } | null = null;
let settlementSnapshots: SettlementSnapshot[] | null = null;

function readSessionToken(): string {
  try {
    const own = sessionStorage.getItem(SESSION_TOKEN_KEY)?.trim() ?? '';
    if (own) return own;
    // A display tab or a reopened admin tab picks up the staff session kept across tabs.
    const shared = localStorage.getItem('qracon.staff.session')?.trim() ?? '';
    if (shared) sessionStorage.setItem(SESSION_TOKEN_KEY, shared);
    return shared;
  } catch {
    return '';
  }
}

function saveSessionToken(token: string): boolean {
  try {
    sessionStorage.setItem(SESSION_TOKEN_KEY, token);
    try { localStorage.setItem('qracon.staff.session', token); } catch { /* display tabs will ask to sign in */ }
    return true;
  } catch {
    return false;
  }
}

function clearSessionToken() {
  try {
    sessionStorage.removeItem(SESSION_TOKEN_KEY);
    localStorage.removeItem('qracon.staff.session');
  } catch {
    // Continue in memory even when browser storage is unavailable.
  }
}

// Keep the staff session shared with tabs this page opens (lottery stage, display pages), including a
// session that was signed in before sharing existed.
try { const existing = sessionStorage.getItem(SESSION_TOKEN_KEY)?.trim(); if (existing) localStorage.setItem('qracon.staff.session', existing); } catch { /* ignore */ }

function updateControls() {
  const hasToken = readSessionToken().length > 0;
  downloadButton.disabled = actionInProgress || !hasApiEndpoint || !hasToken;
  logoutButton.hidden = !hasToken;
  logoutButton.disabled = actionInProgress;
  loginButton.disabled = actionInProgress || !hasApiEndpoint;
  featureRefreshButton.disabled = actionInProgress || featureLoadInProgress || !hasApiEndpoint || !hasToken;
  featureEnableButton.disabled = actionInProgress || !hasToken || featureState === null || featureState.enabled;
  featureDisableButton.disabled = actionInProgress || !hasToken || featureState === null || !featureState.enabled;
  settlementRefreshButton.disabled = actionInProgress || settlementLoadInProgress || !hasApiEndpoint || !hasToken;
  settlementCreateButton.disabled = actionInProgress || settlementLoadInProgress || !hasApiEndpoint || !hasToken
    || settlementSnapshots === null || settlementSnapshots.some((snapshot) => snapshot.status === 'locked');
  badgeSubmitButton.disabled = actionInProgress || !hasApiEndpoint || !hasToken || !badgeForm.checkValidity();
  badgeTokenInput.disabled = actionInProgress;
  badgeActionSelect.disabled = actionInProgress;
  badgeRotateButton.disabled = actionInProgress || !hasApiEndpoint || !hasToken || !badgeRotateForm.checkValidity();
  badgeRotateInput.disabled = actionInProgress;
  badgeCopyButton.disabled = actionInProgress || badgeReplacement.textContent.length === 0;
  snapshotList.querySelectorAll<HTMLButtonElement>('.admin-snapshot-lock').forEach((button) => {
    button.disabled = actionInProgress || settlementLoadInProgress || !hasApiEndpoint || !hasToken
      || settlementSnapshots?.some((snapshot) => snapshot.status === 'locked') === true;
  });
  loginForm.setAttribute('aria-busy', String(actionInProgress));
}

function showStatus(message: string, kind: 'info' | 'success' | 'error' = 'info') {
  status.textContent = message;
  status.dataset.kind = kind;
  status.hidden = message.length === 0;
}

function isLoginResponse(value: unknown): value is { token: string; expiresAt: string } {
  if (!value || typeof value !== 'object') return false;
  const response = value as { token?: unknown; expiresAt?: unknown };
  return typeof response.token === 'string'
    && response.token.length > 0
    && response.token.length <= 4096
    && !/[\s\u0000-\u001f\u007f]/u.test(response.token)
    && typeof response.expiresAt === 'string'
    && Number.isFinite(Date.parse(response.expiresAt))
    && Date.parse(response.expiresAt) > Date.now();
}

function parseFeatureState(value: unknown): { enabled: boolean; updatedAt: string | null; updatedBy: string | null } | null {
  if (!value || typeof value !== 'object') return null;
  const state = value as { enabled?: unknown; updatedAt?: unknown; updatedBy?: unknown };
  if (typeof state.enabled !== 'boolean') return null;
  if (state.updatedAt !== null && state.updatedAt !== undefined
    && (typeof state.updatedAt !== 'string' || !Number.isFinite(Date.parse(state.updatedAt)))) return null;
  if (state.updatedBy !== null && state.updatedBy !== undefined && typeof state.updatedBy !== 'string') return null;
  return {
    enabled: state.enabled,
    updatedAt: typeof state.updatedAt === 'string' ? state.updatedAt : null,
    updatedBy: typeof state.updatedBy === 'string' ? state.updatedBy : null,
  };
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

function parseBadgeStatus(value: unknown): BadgeStatus | null {
  if (!isRecord(value) || typeof value.nfcWritten !== 'boolean') return null;
  if (value.handedAt !== null && value.handedAt !== undefined
    && (typeof value.handedAt !== 'string' || !Number.isFinite(Date.parse(value.handedAt)))) return null;
  return { nfcWritten: value.nfcWritten, handedAt: typeof value.handedAt === 'string' ? value.handedAt : null };
}

function showBadgeStatus(message: string, kind: 'info' | 'success' | 'error' = 'info') {
  badgeStatus.textContent = message;
  badgeStatus.dataset.kind = kind;
  badgeStatus.hidden = message.length === 0;
}

function showBadgeRotationStatus(message: string, kind: 'info' | 'success' | 'error' = 'info') {
  badgeRotateStatus.textContent = message;
  badgeRotateStatus.dataset.kind = kind;
  badgeRotateStatus.hidden = message.length === 0;
}

function clearBadgeReplacement() {
  badgeReplacement.textContent = '';
  badgeReplacementPanel.hidden = true;
  showBadgeRotationStatus('');
}

function clearBadgeTools() {
  badgeForm.reset();
  badgeRotateForm.reset();
  showBadgeStatus('');
  clearBadgeReplacement();
}

function formatBadgeStatus(result: BadgeStatus, requestedAction: string): string {
  const handed = result.handedAt ? `已於 ${formatAdminDate(result.handedAt)} 交付。` : '尚未交付。';
  if (requestedAction === 'handed' && result.handedAt) {
    return `已記錄交付，伺服器時間為 ${formatAdminDate(result.handedAt)}。`;
  }
  return `NFC 已標記為寫入。${handed}`;
}

function isNonNegativeInteger(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0;
}

function parseSettlementSnapshot(value: unknown): SettlementSnapshot | null {
  if (!isRecord(value)) return null;
  const { id, version, status, cutoffAt, scoreEventCount, attendeeCount, ticketCount, createdAt, lockedAt } = value;
  if (typeof id !== 'string' || id.length === 0 || id.length > 128
    || !Number.isSafeInteger(version) || typeof version !== 'number' || version < 1
    || (status !== 'ready' && status !== 'locked')
    || typeof cutoffAt !== 'string' || !Number.isFinite(Date.parse(cutoffAt))
    || !isNonNegativeInteger(scoreEventCount) || !isNonNegativeInteger(attendeeCount) || !isNonNegativeInteger(ticketCount)
    || typeof createdAt !== 'string' || !Number.isFinite(Date.parse(createdAt))
    || (lockedAt !== undefined && lockedAt !== null && (typeof lockedAt !== 'string' || !Number.isFinite(Date.parse(lockedAt))))) return null;
  if (status === 'locked' && (typeof lockedAt !== 'string' || !Number.isFinite(Date.parse(lockedAt)))) return null;
  return {
    id,
    version,
    status,
    cutoffAt,
    scoreEventCount,
    attendeeCount,
    ticketCount,
    createdAt,
    lockedAt: typeof lockedAt === 'string' ? lockedAt : null,
  };
}

function parseSettlementSnapshots(value: unknown): SettlementSnapshot[] | null {
  if (!isRecord(value) || !Array.isArray(value.snapshots)) return null;
  const snapshots = value.snapshots.map(parseSettlementSnapshot);
  if (snapshots.some((snapshot) => snapshot === null)) return null;
  return snapshots as SettlementSnapshot[];
}

function showFeatureStatus(message: string, kind: 'info' | 'success' | 'error' = 'info') {
  featureStatus.textContent = message;
  featureStatus.dataset.kind = kind;
  featureStatus.hidden = message.length === 0;
}

function showSettlementStatus(message: string, kind: 'info' | 'success' | 'error' = 'info') {
  settlementStatus.textContent = message;
  settlementStatus.dataset.kind = kind;
  settlementStatus.hidden = message.length === 0;
}

function formatAdminDate(value: string): string {
  return new Intl.DateTimeFormat('zh-TW', {
    timeZone: 'Asia/Taipei', dateStyle: 'medium', timeStyle: 'short',
  }).format(new Date(value));
}

function appendSnapshotDetail(list: HTMLElement, label: string, value: string) {
  const item = document.createElement('div');
  item.className = 'admin-snapshot-detail';
  const term = document.createElement('dt');
  term.textContent = label;
  const description = document.createElement('dd');
  description.textContent = value;
  item.append(term, description);
  list.append(item);
}

function renderSettlementSnapshots(snapshots: SettlementSnapshot[]) {
  settlementSnapshots = snapshots;
  settlementPanel.hidden = false;
  badgePanel.hidden = false;
  snapshotList.replaceChildren();
  if (snapshots.length === 0) {
    const empty = document.createElement('p');
    empty.className = 'admin-snapshot-empty';
    empty.textContent = '目前沒有結算快照。截止後建立第一個版本。';
    snapshotList.append(empty);
  }

  const hasLockedSnapshot = snapshots.some((snapshot) => snapshot.status === 'locked');
  for (const snapshot of snapshots) {
    const card = document.createElement('article');
    card.className = 'admin-snapshot';
    card.dataset.status = snapshot.status;

    const heading = document.createElement('h3');
    heading.textContent = `第 ${snapshot.version} 版結算`;
    const state = document.createElement('span');
    state.className = 'admin-snapshot-state';
    state.textContent = snapshot.status === 'locked' ? '已鎖定' : '可供鎖定';
    heading.append(state);
    card.append(heading);

    const details = document.createElement('dl');
    details.className = 'admin-snapshot-details';
    appendSnapshotDetail(details, '建立時間', formatAdminDate(snapshot.createdAt));
    appendSnapshotDetail(details, '計分截止', formatAdminDate(snapshot.cutoffAt));
    appendSnapshotDetail(details, '有效計分事件', `${snapshot.scoreEventCount} 筆`);
    appendSnapshotDetail(details, '參加者', `${snapshot.attendeeCount} 人`);
    appendSnapshotDetail(details, '抽獎券', `${snapshot.ticketCount} 張`);
    if (snapshot.lockedAt) appendSnapshotDetail(details, '鎖定時間', formatAdminDate(snapshot.lockedAt));
    card.append(details);

    if (snapshot.status === 'ready' && !hasLockedSnapshot) {
      const lockButton = document.createElement('button');
      lockButton.type = 'button';
      lockButton.className = 'admin-secondary admin-snapshot-lock';
      lockButton.textContent = '鎖定此版本並固定抽獎名單';
      lockButton.disabled = actionInProgress;
      lockButton.addEventListener('click', () => { void lockSettlementSnapshot(snapshot); });
      card.append(lockButton);
    }
    snapshotList.append(card);
  }
  updateControls();
}

function displayFeatureState(state: { enabled: boolean; updatedAt: string | null; updatedBy: string | null }) {
  featureState = state;
  featurePanel.hidden = false;
  badgePanel.hidden = false;
  featureStateLabel.textContent = state.enabled ? '已開放' : '目前關閉';
  featureStateLabel.dataset.enabled = String(state.enabled);
  if (state.updatedAt) {
    featureUpdatedLabel.textContent = `最後變更：${new Intl.DateTimeFormat('zh-TW', {
      timeZone: 'Asia/Taipei', dateStyle: 'medium', timeStyle: 'short',
    }).format(new Date(state.updatedAt))}`;
  } else {
    featureUpdatedLabel.textContent = '尚未變更；初始狀態為關閉。';
  }
  featureActorLabel.textContent = state.updatedBy ? `最後操作者帳號 ID：${state.updatedBy}` : '';
  updateControls();
}

function expireSession(message: string) {
  clearSessionToken();
  featureState = null;
  settlementSnapshots = null;
  featureLoadGeneration += 1;
  settlementLoadGeneration += 1;
  featureLoadInProgress = false;
  settlementLoadInProgress = false;
  featurePanel.hidden = true;
  settlementPanel.hidden = true;
  badgePanel.hidden = true;
  clearBadgeTools();
  showStatus(message, 'error');
  updateControls();
}

async function loadFeatureState(token = readSessionToken()) {
  if (!token) return;
  const endpoint = apiEndpoint('/api/admin/post-event/feature');
  if (!endpoint) return;
  featurePanel.hidden = false;
  featureState = null;
  featureStateLabel.textContent = '載入中…';
  featureUpdatedLabel.textContent = '';
  featureActorLabel.textContent = '';
  showFeatureStatus('正在讀取會後功能狀態…');
  const requestGeneration = ++featureLoadGeneration;
  featureLoadInProgress = true;
  updateControls();

  try {
    const response = await fetch(endpoint, {
      method: 'GET',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Authorization: `Bearer ${token}`, Accept: 'application/json' },
    });
    if (readSessionToken() !== token) return;
    if (response.status === 401) {
      expireSession('登入工作階段已失效，請重新登入。');
      return;
    }
    if (response.status === 403) {
      featurePanel.hidden = true;
      badgePanel.hidden = true;
      clearBadgeTools();
      showFeatureStatus('此帳號沒有管理員權限。', 'error');
      return;
    }
    if (response.status === 503) {
      showFeatureStatus('會後功能服務暫時無法使用。', 'error');
      return;
    }
    if (!response.ok) {
      showFeatureStatus('目前無法讀取會後功能狀態。', 'error');
      return;
    }
    let payload: unknown;
    try { payload = await response.json(); } catch { payload = null; }
    const state = parseFeatureState(payload);
    if (!state) {
      showFeatureStatus('會後功能服務回應格式不正確。', 'error');
      return;
    }
    displayFeatureState(state);
    showFeatureStatus('狀態已更新。');
  } catch {
    if (readSessionToken() === token) showFeatureStatus('目前無法連線會後功能服務。', 'error');
  } finally {
    if (requestGeneration === featureLoadGeneration) featureLoadInProgress = false;
    updateControls();
  }
}

async function loadSettlementSnapshots(token = readSessionToken()): Promise<boolean> {
  if (!token) return false;
  const endpoint = apiEndpoint('/api/admin/settlements/snapshots');
  if (!endpoint) return false;
  settlementPanel.hidden = false;
  showSettlementStatus('正在讀取結算快照…');
  const requestGeneration = ++settlementLoadGeneration;
  settlementLoadInProgress = true;
  updateControls();

  const clearUnavailableSnapshots = () => {
    settlementSnapshots = null;
    snapshotList.replaceChildren();
    updateControls();
  };

  try {
    const response = await fetch(endpoint, {
      method: 'GET',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Authorization: `Bearer ${token}`, Accept: 'application/json' },
    });
    if (readSessionToken() !== token) return false;
    if (response.status === 401) {
      expireSession('登入工作階段已失效，請重新登入。');
      return false;
    }
    if (response.status === 403) {
      clearUnavailableSnapshots();
      settlementPanel.hidden = true;
      badgePanel.hidden = true;
      clearBadgeTools();
      showSettlementStatus('此帳號沒有管理員權限。', 'error');
      return false;
    }
    if (response.status === 503) {
      clearUnavailableSnapshots();
      showSettlementStatus('結算服務暫時無法使用。', 'error');
      return false;
    }
    if (!response.ok) {
      clearUnavailableSnapshots();
      showSettlementStatus('目前無法讀取結算快照。', 'error');
      return false;
    }
    let payload: unknown;
    try { payload = await response.json(); } catch { payload = null; }
    if (readSessionToken() !== token) return false;
    const snapshots = parseSettlementSnapshots(payload);
    if (!snapshots) {
      clearUnavailableSnapshots();
      showSettlementStatus('結算服務回應格式不正確。', 'error');
      return false;
    }
    renderSettlementSnapshots(snapshots);
    showSettlementStatus('快照狀態已更新。');
    return true;
  } catch {
    if (readSessionToken() === token) {
      clearUnavailableSnapshots();
      showSettlementStatus('目前無法連線結算服務。', 'error');
    }
    return false;
  } finally {
    if (requestGeneration === settlementLoadGeneration) settlementLoadInProgress = false;
    updateControls();
  }
}

function showSettlementMutationError(response: Response, operation: 'create' | 'lock') {
  if (response.status === 401) {
    expireSession('登入工作階段已失效，請重新登入。');
    return;
  }
  if (response.status === 403) {
    showSettlementStatus('此帳號沒有管理員權限。', 'error');
    return;
  }
  if (response.status === 409) {
    showSettlementStatus('結算來源已變動、截止時間尚未到或抽獎已鎖定。請重新讀取狀態再確認。', 'error');
    return;
  }
  if (response.status === 503) {
    showSettlementStatus(operation === 'create' ? '目前無法建立結算快照。' : '目前無法鎖定抽獎名單。', 'error');
    return;
  }
  showSettlementStatus(operation === 'create' ? '目前無法建立結算快照。' : '目前無法鎖定抽獎名單。', 'error');
}

async function createSettlementSnapshot() {
  if (actionInProgress || settlementLoadInProgress) return;
  const token = readSessionToken();
  const endpoint = apiEndpoint('/api/admin/settlements/snapshots');
  if (!token || !endpoint || settlementSnapshots === null
    || settlementSnapshots.some((snapshot) => snapshot.status === 'locked')) return;

  actionInProgress = true;
  updateControls();
  showSettlementStatus('正在依目前結算資料建立快照…');
  try {
    const response = await fetch(endpoint, {
      method: 'POST',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Authorization: `Bearer ${token}`, Accept: 'application/json' },
    });
    if (readSessionToken() !== token) return;
    if (!response.ok) {
      showSettlementMutationError(response, 'create');
      return;
    }
    let payload: unknown;
    try { payload = await response.json(); } catch { payload = null; }
    const snapshot = parseSettlementSnapshot(payload);
    if (!snapshot) {
      showSettlementStatus('建立請求已回應，但快照格式無法確認；請重新讀取狀態。', 'error');
      await loadSettlementSnapshots(token);
      return;
    }
    const loaded = await loadSettlementSnapshots(token);
    if (loaded) showSettlementStatus(`第 ${snapshot.version} 版結算快照已建立。`, 'success');
  } catch {
    if (readSessionToken() === token) showSettlementStatus('目前無法連線建立結算快照。請重新讀取狀態確認結果。', 'error');
  } finally {
    actionInProgress = false;
    updateControls();
  }
}

async function lockSettlementSnapshot(snapshot: SettlementSnapshot) {
  if (actionInProgress || settlementLoadInProgress || snapshot.status !== 'ready'
    || settlementSnapshots?.some((item) => item.status === 'locked')) return;
  const confirmed = window.confirm(
    `即將永久鎖定第 ${snapshot.version} 版結算，並固定 ${snapshot.ticketCount} 張抽獎券名單。鎖定後會拒絕計分更正與快照更新。請確認更正已完成，仍要鎖定嗎？`,
  );
  if (!confirmed) return;

  const token = readSessionToken();
  const endpoint = apiEndpoint('/api/admin/settlements/lottery-lock');
  if (!token || !endpoint) return;
  actionInProgress = true;
  updateControls();
  showSettlementStatus(`正在鎖定第 ${snapshot.version} 版抽獎名單…`);
  try {
    const response = await fetch(endpoint, {
      method: 'POST',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Authorization: `Bearer ${token}`, Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ snapshotId: snapshot.id }),
    });
    if (readSessionToken() !== token) return;
    if (!response.ok) {
      showSettlementMutationError(response, 'lock');
      return;
    }
    const loaded = await loadSettlementSnapshots(token);
    if (loaded) showSettlementStatus(`第 ${snapshot.version} 版已鎖定，抽獎名單已固定。`, 'success');
  } catch {
    if (readSessionToken() === token) showSettlementStatus('目前無法連線鎖定抽獎名單。請重新讀取狀態確認結果。', 'error');
  } finally {
    actionInProgress = false;
    updateControls();
  }
}

async function setFeatureEnabled(enabled: boolean) {
  if (actionInProgress || !featureState || featureState.enabled === enabled) return;
  const endpoint = apiEndpoint('/api/admin/post-event/feature');
  const token = readSessionToken();
  if (!endpoint || !token) return;
  actionInProgress = true;
  updateControls();
  showFeatureStatus(enabled ? '正在開放會後成果回顧…' : '正在關閉會後成果回顧…');
  try {
    const response = await fetch(endpoint, {
      method: 'POST',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Authorization: `Bearer ${token}`, Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ enabled }),
    });
    if (response.status === 401) {
      expireSession('登入工作階段已失效，請重新登入。');
      return;
    }
    if (response.status === 403) {
      featureState = null;
      featurePanel.hidden = true;
      badgePanel.hidden = true;
      clearBadgeTools();
      showFeatureStatus('此帳號沒有管理員權限。', 'error');
      return;
    }
    if (response.status === 503) {
      showFeatureStatus('會後功能服務暫時無法更新。', 'error');
      return;
    }
    if (!response.ok) {
      showFeatureStatus('目前無法更新會後功能狀態。', 'error');
      return;
    }
    let payload: unknown;
    try { payload = await response.json(); } catch { payload = null; }
    const state = parseFeatureState(payload);
    if (!state) {
      showFeatureStatus('會後功能服務回應格式不正確。', 'error');
      return;
    }
    displayFeatureState(state);
    showFeatureStatus(state.enabled ? '會後成果回顧已開放，操作已記錄。' : '會後成果回顧已關閉，操作已記錄。', 'success');
  } catch {
    showFeatureStatus('目前無法連線更新會後功能狀態。請重新讀取狀態確認結果。', 'error');
  } finally {
    actionInProgress = false;
    updateControls();
  }
}

async function revokeSession(token: string) {
  const endpoint = apiEndpoint('/api/auth/logout');
  if (!endpoint) return;
  try {
    await fetch(endpoint, {
      method: 'POST',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Authorization: `Bearer ${token}`, Accept: 'application/json' },
    });
  } catch {
    // Do not keep the credential in this browser when logout cannot be reached.
  }
}

async function submitLogin(event: SubmitEvent) {
  event.preventDefault();
  if (actionInProgress || !loginForm.reportValidity()) return;
  const endpoint = apiEndpoint('/api/auth/login');
  if (!endpoint) {
    showStatus('登入服務尚未設定安全的 API 網址。', 'error');
    return;
  }

  const formData = new FormData(loginForm);
  const ticketNumber = String(formData.get('ticketNumber') ?? '').trim();
  const password = String(formData.get('password') ?? '');
  actionInProgress = true;
  updateControls();
  loginButton.textContent = '登入中…';
  showStatus('正在驗證登入資料…');

  try {
    const response = await fetch(endpoint, {
      method: 'POST',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ ticketNumber, password }),
    });
    if (response.status === 401) {
      showStatus('票號或訂單末八碼有誤，請確認後再試一次。', 'error');
      return;
    }
    if (response.status === 400) {
      showStatus('登入資料格式不正確，請重新確認後再試。', 'error');
      return;
    }
    if (response.status === 429) {
      showStatus('登入嘗試次數較多，請稍候後再試。', 'error');
      return;
    }
    if (response.status === 503) {
      showStatus('登入服務暫時無法使用，請稍後再試。', 'error');
      return;
    }
    if (!response.ok) {
      showStatus('目前無法登入，請稍後再試。', 'error');
      return;
    }

    let payload: unknown;
    try {
      payload = await response.json();
    } catch {
      payload = null;
    }
    if (!isLoginResponse(payload)) {
      showStatus('登入服務回應格式不正確，請稍後再試。', 'error');
      return;
    }
    if (!saveSessionToken(payload.token)) {
      await revokeSession(payload.token);
      showStatus('此瀏覽器無法保存登入狀態，請允許目前分頁使用工作階段儲存空間後再試。', 'error');
      return;
    }
    loginForm.reset();
    showStatus('已登入。下載時會由伺服器確認管理員權限。', 'success');
    await Promise.all([loadFeatureState(payload.token), loadSettlementSnapshots(payload.token)]);
  } catch {
    showStatus('目前無法連線登入服務，請檢查網路後再試。', 'error');
  } finally {
    actionInProgress = false;
    loginButton.textContent = '登入';
    updateControls();
  }
}

async function submitBadgeStatus(event: SubmitEvent) {
  event.preventDefault();
  if (actionInProgress || !badgeForm.reportValidity()) return;
  const token = readSessionToken();
  const endpoint = apiEndpoint('/api/admin/badges/status');
  if (!token || !endpoint) {
    showBadgeStatus('請先登入管理員帳號，並確認管理 API 已設定。', 'error');
    updateControls();
    return;
  }

  const formData = new FormData(badgeForm);
  const badgeToken = String(formData.get('token') ?? '').trim().toUpperCase();
  const action = String(formData.get('action') ?? '');
  if (!/^[0-9A-HJKMNP-TV-Z]{10}$/u.test(badgeToken) || (action !== 'written' && action !== 'handed')) {
    showBadgeStatus('請輸入有效的 10 碼 Crockford Base32 token，並選擇要記錄的狀態。', 'error');
    return;
  }
  if (action === 'handed' && !window.confirm('請確認此徽章已實際交付給參加者。仍要記錄交付嗎？')) return;

  actionInProgress = true;
  badgeSubmitButton.textContent = '更新中…';
  updateControls();
  showBadgeStatus(action === 'written' ? '正在記錄 NFC 寫入狀態…' : '正在記錄徽章交付狀態…');
  try {
    const response = await fetch(endpoint, {
      method: 'POST',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Authorization: `Bearer ${token}`, Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ token: badgeToken, action }),
    });
    if (readSessionToken() !== token) return;
    if (response.status === 401) {
      expireSession('登入工作階段已失效，請重新登入。');
      return;
    }
    if (response.status === 403) {
      badgePanel.hidden = true;
      clearBadgeTools();
      showStatus('此帳號沒有管理員權限。請登出後改用管理員帳號登入。', 'error');
      return;
    }
    if (response.status === 404) {
      showBadgeStatus('找不到有效的徽章 token。若卡片已撤銷，請使用新 token 重新製卡。', 'error');
      return;
    }
    if (response.status === 409) {
      showBadgeStatus('此徽章尚未標記寫入 NFC；完成寫入後才能記錄交付。', 'error');
      return;
    }
    if (response.status === 503) {
      showBadgeStatus('NFC 徽章狀態服務暫時無法使用。', 'error');
      return;
    }
    if (!response.ok) {
      showBadgeStatus('目前無法更新徽章狀態，請重新讀取名冊確認 token 後再試。', 'error');
      return;
    }
    let payload: unknown;
    try { payload = await response.json(); } catch { payload = null; }
    const result = parseBadgeStatus(payload);
    if (!result || !result.nfcWritten || (action === 'handed' && !result.handedAt)) {
      showBadgeStatus('伺服器已回應，但狀態格式無法確認；請重新操作確認目前狀態。', 'error');
      return;
    }
    badgeTokenInput.value = '';
    if (action === 'written' && badgeReplacement.textContent === badgeToken) clearBadgeReplacement();
    showBadgeStatus(formatBadgeStatus(result, action), 'success');
  } catch {
    if (readSessionToken() === token) showBadgeStatus('目前無法連線更新徽章狀態。請重新操作確認結果；重複標記不會重複寫入稽核。', 'error');
  } finally {
    actionInProgress = false;
    badgeSubmitButton.textContent = '更新徽章狀態';
    updateControls();
  }
}

async function submitBadgeRotation(event: SubmitEvent) {
  event.preventDefault();
  if (actionInProgress || !badgeRotateForm.reportValidity()) return;
  const formData = new FormData(badgeRotateForm);
  const currentBadgeToken = String(formData.get('token') ?? '').trim().toUpperCase();
  if (!/^[0-9A-HJKMNP-TV-Z]{10}$/u.test(currentBadgeToken)) {
    showBadgeRotationStatus('請輸入有效的 10 碼 Crockford Base32 token。', 'error');
    return;
  }
  if (!window.confirm('撤銷後舊 token 會立即失效，並重設此徽章的寫入／交付狀態。請確認已準備好重新製卡。仍要撤銷並更換嗎？')) return;

  const token = readSessionToken();
  const endpoint = apiEndpoint('/api/admin/badges/revoke');
  if (!token || !endpoint) {
    showBadgeRotationStatus('請先登入管理員帳號，並確認管理 API 已設定。', 'error');
    updateControls();
    return;
  }

  clearBadgeReplacement();
  actionInProgress = true;
  updateControls();
  showBadgeRotationStatus('正在撤銷舊 token 並建立替代 token…');
  try {
    const response = await fetch(endpoint, {
      method: 'POST',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Authorization: `Bearer ${token}`, Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ token: currentBadgeToken }),
    });
    if (readSessionToken() !== token) return;
    if (response.status === 401) {
      expireSession('登入工作階段已失效，請重新登入。');
      return;
    }
    if (response.status === 403) {
      badgePanel.hidden = true;
      clearBadgeTools();
      showStatus('此帳號沒有管理員權限。請登出後改用管理員帳號登入。', 'error');
      return;
    }
    if (response.status === 404) {
      showBadgeRotationStatus('找不到有效的徽章 token；可能已撤銷，請先下載最新名冊確認。', 'error');
      return;
    }
    if (response.status === 400) {
      showBadgeRotationStatus('token 格式不正確，請核對名冊後再試。', 'error');
      return;
    }
    if (response.status === 503) {
      showBadgeRotationStatus('NFC token 服務暫時無法使用。', 'error');
      return;
    }
    if (!response.ok) {
      showBadgeRotationStatus('目前無法更換 NFC token。請下載最新名冊確認目前 token 狀態。', 'error');
      return;
    }

    let payload: unknown;
    try { payload = await response.json(); } catch { payload = null; }
    const replacementToken = isRecord(payload) && typeof payload.replacementToken === 'string'
      ? payload.replacementToken
      : '';
    if (!/^[0-9A-HJKMNP-TV-Z]{10}$/u.test(replacementToken) || replacementToken === currentBadgeToken) {
      showBadgeRotationStatus('伺服器已回應，但替代 token 格式無法確認。請重新下載名冊取得目前 token。', 'error');
      return;
    }
    badgeRotateInput.value = '';
    badgeReplacement.textContent = replacementToken;
    badgeReplacementPanel.hidden = false;
    showBadgeRotationStatus('舊 token 已撤銷。請先將新 token 寫入並驗證實體卡片，再標記已寫入。', 'success');
  } catch {
    if (readSessionToken() === token) {
      showBadgeRotationStatus('連線中斷，無法確認撤銷結果。請下載最新名冊確認 token 後再操作；不要直接重送舊 token。', 'error');
    }
  } finally {
    actionInProgress = false;
    updateControls();
  }
}

async function copyBadgeReplacement() {
  const token = badgeReplacement.textContent;
  if (!token || actionInProgress) return;
  try {
    await navigator.clipboard.writeText(token);
    showBadgeRotationStatus('新 token 已複製。請確認 NFC 卡片寫入及驗證結果。', 'success');
  } catch {
    showBadgeRotationStatus('無法自動複製；請手動選取上方新 token。', 'error');
  }
}

async function downloadRoster() {
  if (actionInProgress) return;
  const token = readSessionToken();
  if (!token) {
    showStatus('請先登入管理員帳號。', 'error');
    updateControls();
    return;
  }
  const endpoint = apiEndpoint('/api/admin/export.csv');
  if (!endpoint) {
    showStatus('管理服務尚未設定安全的 API 網址。', 'error');
    return;
  }

  actionInProgress = true;
  updateControls();
  downloadButton.textContent = '正在準備名冊…';
  showStatus('正在確認管理權限並準備名冊…');
  try {
    const response = await fetch(endpoint, {
      method: 'GET',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Authorization: `Bearer ${token}`, Accept: 'text/csv' },
    });
    if (response.status === 401) {
      expireSession('登入工作階段已失效，請重新登入。');
      return;
    }
    if (response.status === 403) {
      featureState = null;
      featurePanel.hidden = true;
      badgePanel.hidden = true;
      clearBadgeTools();
      showStatus('此帳號沒有管理員權限。請登出後改用管理員帳號登入。', 'error');
      return;
    }
    if (response.status === 404) {
      showStatus('管理員名冊服務尚未部署。', 'error');
      return;
    }
    if (response.status === 409) {
      showStatus('目前結算狀態無法匯出名冊，請聯絡活動管理人員。', 'error');
      return;
    }
    if (response.status === 503) {
      showStatus('名冊服務暫時無法使用，請稍後再試。', 'error');
      return;
    }
    if (!response.ok) {
      showStatus('目前無法下載名冊，請稍後再試。', 'error');
      return;
    }
    if (!response.headers.get('content-type')?.toLowerCase().includes('text/csv')) {
      showStatus('名冊服務回應格式不正確，請稍後再試。', 'error');
      return;
    }

    const file = await response.blob();
    const objectUrl = URL.createObjectURL(file);
    const anchor = document.createElement('a');
    anchor.href = objectUrl;
    anchor.download = 'qracon-attendees.csv';
    anchor.hidden = true;
    document.body.append(anchor);
    anchor.click();
    anchor.remove();
    window.setTimeout(() => URL.revokeObjectURL(objectUrl), 30_000);
    showStatus('名冊 CSV 已開始下載。請妥善保管檔案。', 'success');
  } catch {
    showStatus('目前無法連線名冊服務，請檢查網路後再試。', 'error');
  } finally {
    actionInProgress = false;
    downloadButton.textContent = '下載參加者名冊 CSV';
    updateControls();
  }
}

async function logout() {
  if (actionInProgress) return;
  const token = readSessionToken();
  if (!token) {
    updateControls();
    return;
  }

  actionInProgress = true;
  updateControls();
  showStatus('正在登出…');
  try {
    const endpoint = apiEndpoint('/api/auth/logout');
    if (!endpoint) {
      showStatus('登出服務尚未設定安全的 API 網址。', 'error');
      return;
    }
    const response = await fetch(endpoint, {
      method: 'POST',
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Authorization: `Bearer ${token}`, Accept: 'application/json' },
    });
    if (response.status !== 204 && response.status !== 401) {
      showStatus('目前無法向伺服器完成登出；請稍後再試。', 'error');
      return;
    }
    clearSessionToken();
    featureState = null;
    settlementSnapshots = null;
    featureLoadGeneration += 1;
    settlementLoadGeneration += 1;
    featureLoadInProgress = false;
    settlementLoadInProgress = false;
    featurePanel.hidden = true;
    settlementPanel.hidden = true;
    badgePanel.hidden = true;
    clearBadgeTools();
    snapshotList.replaceChildren();
    showStatus('已登出。', 'success');
  } catch {
    showStatus('目前無法連線登出服務；登入狀態仍保留，請稍後再試。', 'error');
  } finally {
    actionInProgress = false;
    updateControls();
  }
}

loginForm.addEventListener('submit', (event) => { void submitLogin(event); });
downloadButton.addEventListener('click', () => { void downloadRoster(); });
logoutButton.addEventListener('click', () => { void logout(); });
featureRefreshButton.addEventListener('click', () => { void loadFeatureState(); });
featureEnableButton.addEventListener('click', () => { void setFeatureEnabled(true); });
featureDisableButton.addEventListener('click', () => { void setFeatureEnabled(false); });
settlementRefreshButton.addEventListener('click', () => { void loadSettlementSnapshots(); });
settlementCreateButton.addEventListener('click', () => { void createSettlementSnapshot(); });
badgeForm.addEventListener('submit', (event) => { void submitBadgeStatus(event); });
badgeRotateForm.addEventListener('submit', (event) => { void submitBadgeRotation(event); });
badgeCopyButton.addEventListener('click', () => { void copyBadgeReplacement(); });
badgeTokenInput.addEventListener('input', () => {
  badgeTokenInput.value = badgeTokenInput.value.toUpperCase();
  updateControls();
});
badgeRotateInput.addEventListener('input', () => {
  badgeRotateInput.value = badgeRotateInput.value.toUpperCase();
  updateControls();
});
badgeActionSelect.addEventListener('change', updateControls);

if (!hasApiEndpoint) {
  showStatus('管理功能尚未連線。請聯絡活動工作人員確認服務設定。', 'error');
} else if (readSessionToken()) {
  badgePanel.hidden = false;
  showStatus('目前瀏覽器已有登入工作階段。下載時會由伺服器確認管理員權限。');
  void Promise.all([loadFeatureState(), loadSettlementSnapshots()]);
}
updateControls();
