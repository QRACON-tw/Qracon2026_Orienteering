// 吊牌寫卡 (super admin only). 會眾卡: a fresh unbound serial, bound at reception. 工作人員卡: the crew account
// (nickname + teams) is created with its card already bound, then the phone writes the card.
import { base, readToken, request } from './checkin-api';

const $ = <T extends HTMLElement>(s: string) => document.querySelector<T>(s)!;
const stage = $('[data-stage]');
const status = $('[data-status]');
const serialView = $('[data-serial]');
const button = $<HTMLButtonElement>('[data-write]');
const loop = $<HTMLInputElement>('[data-loop]');
const loopWrap = $('[data-loop-wrap]');
const list = $<HTMLOListElement>('[data-list]');
const count = $('[data-count]');
const crewForm = $<HTMLFormElement>('[data-crew]');
const token = readToken('qracon.worker.session') || readToken();
const hasNfc = 'NDEFReader' in window;
let mode: 'attendee' | 'crew' | 'self' = 'attendee';
let written = 0;
// A crew card whose account exists but whose NFC write failed: the next press retries the same serial.
let retryCrew: { serial: string; label: string } | null = null;

function show(state: 'idle' | 'waiting' | 'done' | 'error', text: string, serial = '') {
  stage.className = `cw-stage${state === 'idle' ? '' : ` is-${state}`}`;
  status.textContent = text;
  serialView.textContent = serial;
}

if (!token) { show('error', '請先在地圖頁以總管理員身分登入。'); button.disabled = true; }
else if (!hasNfc) { show('error', '這支手機不支援網頁寫卡（iPhone 無法寫卡），請改用 Android 的 Chrome。'); button.disabled = true; }

document.querySelectorAll<HTMLButtonElement>('[data-mode]').forEach((tab) => tab.addEventListener('click', () => {
  if (retryCrew && tab.dataset.mode !== 'crew') { show('error', `${retryCrew.label} 的卡還沒寫好，請先完成。`); return; }
  mode = tab.dataset.mode as typeof mode;
  document.querySelectorAll<HTMLButtonElement>('[data-mode]').forEach((t) => t.setAttribute('aria-selected', String(t === tab)));
  crewForm.hidden = mode !== 'crew';
  loopWrap.hidden = mode === 'crew';
  if (!button.disabled) show('idle', mode === 'crew' ? '填好暱稱與工作組，再開始寫卡。' : mode === 'self' ? '準備一張空白卡，寫入後就是你的新吊牌。' : '準備好空白卡，按下開始寫卡。');
}));

const ERRORS: Record<string, string> = {
  super_admin_only: '只有總管理員可以寫卡。',
  invalid_nickname: '暱稱需 1–20 字，且不能包含 @ < >。',
  invalid_teams: '請至少選一個工作組。',
  nickname_taken: '這個暱稱已經有人使用。',
};

async function issue(): Promise<{ serial: string; label: string } | null> {
  if (mode === 'self') {
    // Re-bake the signed-in super admin's own card: a new serial is bound to this account and the old card
    // (or login link) stops working.
    if (!confirm('替自己產生新的吊牌卡號？寫入成功後，你目前的吊牌會失效。')) return null;
    const me = await request('/api/auth/session', token).then((r) => r.json()).catch(() => ({}));
    if (!me.super) { show('error', ERRORS.super_admin_only); return null; }
    const r = await request('/api/admin/accounts/me', token, { newLink: true });
    if (!r.ok) { const { error } = await r.json().catch(() => ({ error: '' })); show('error', ERRORS[error] ?? '無法產生卡號，請重試。'); return null; }
    return { serial: (await r.json()).serial, label: '我的吊牌' };
  }
  if (mode === 'attendee') {
    const r = await request('/api/worker/cards/new', token, {});
    if (!r.ok) { const { error } = await r.json().catch(() => ({ error: '' })); show('error', ERRORS[error] ?? '無法產生卡號，請重試。'); return null; }
    return { serial: (await r.json()).serial, label: '會眾卡' };
  }
  if (retryCrew) return retryCrew;
  const data = new FormData(crewForm);
  const nickname = String(data.get('nickname') ?? '').trim();
  const teams = data.getAll('team').map(String);
  if (!nickname) { show('error', '請先填暱稱。'); return null; }
  if (!teams.length) { show('error', ERRORS.invalid_teams); return null; }
  const r = await request('/api/admin/crew-cards', token, { nickname, teams });
  if (!r.ok) { const { error } = await r.json().catch(() => ({ error: '' })); show('error', ERRORS[error] ?? '無法建立工作人員帳號，請重試。'); return null; }
  return { serial: (await r.json()).serial, label: `${nickname}・${teams.join('、')}` };
}

async function writeOne() {
  button.disabled = true;
  show('waiting', '產生卡號中…');
  try {
    const issued = await issue();
    if (!issued) return;
    show('waiting', '請把空白卡靠近手機背面', issued.serial);
    const Writer = (window as unknown as { NDEFReader: new () => { write(m: { records: { recordType: string; data: string }[] }, o?: { overwrite?: boolean }): Promise<void> } }).NDEFReader;
    try {
      await new Writer().write({ records: [{ recordType: 'url', data: `${location.origin}${base}b/?c=${issued.serial}` }] }, { overwrite: true });
    } catch {
      if (mode === 'crew') retryCrew = issued;
      show('error', mode === 'crew' ? `寫入失敗。${issued.label} 的帳號已建立，再按一次會重寫同一組卡號。` : '寫入失敗，這組卡號沒有使用，換一張空白卡再試。', issued.serial);
      return;
    }
    written += 1;
    count.textContent = String(written);
    const li = document.createElement('li');
    li.innerHTML = '<span></span><code></code>';
    li.children[0].textContent = issued.label;
    li.children[1].textContent = issued.serial;
    list.prepend(li);
    navigator.vibrate?.(120);
    show('done', `✓ ${issued.label} 寫入完成`, issued.serial);
    if (mode === 'crew') { crewForm.reset(); retryCrew = null; }
    if (mode === 'attendee' && loop.checked) window.setTimeout(() => void writeOne(), 1200);
  } catch {
    show('error', '連線中斷，請重試。');
  } finally {
    button.disabled = false;
  }
}
button.addEventListener('click', () => void writeOne());
