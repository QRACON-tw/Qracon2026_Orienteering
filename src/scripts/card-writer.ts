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
const crewPanel = $('[data-crew]');
const person = $<HTMLSelectElement>('[data-crew-person]');
const token = readToken('qracon.worker.session') || readToken();
const hasNfc = 'NDEFReader' in window;
let mode: 'attendee' | 'crew' = 'attendee';
let written = 0;
function show(state: 'idle' | 'waiting' | 'done' | 'error', text: string, serial = '') {
  stage.className = `cw-stage${state === 'idle' ? '' : ` is-${state}`}`;
  status.textContent = text;
  serialView.textContent = serial;
}

if (!token) { show('error', '請先在地圖頁以總管理員身分登入。'); button.disabled = true; }
else if (!hasNfc) { show('error', '這支手機不支援網頁寫卡（iPhone 無法寫卡），請改用 Android 的 Chrome。'); button.disabled = true; }

const tabs = document.querySelectorAll<HTMLButtonElement>('[data-mode]');
const crewCards = new Map<string, { serial: string; label: string }>();
let crewReady = false;
let writing = false;

async function loadCrew() {
  const session = await request('/api/auth/session', token);
  if (!session.ok || !(await session.json()).super) throw new Error('super_admin_only');
  const response = await request('/api/admin/accounts', token);
  if (!response.ok) throw new Error('accounts');
  const accounts: { userId: string; role: string; name: string; nickname: string; card: string; active: boolean; super: boolean }[] = await response.json();
  person.replaceChildren(new Option('選擇工作人員', ''));
  for (const account of accounts) {
    if (!account.active || account.super || account.name === '曾慶語' || account.role === 'admin'
        || !/^[0-9A-HJKMNP-TV-Z]{10}$/.test(account.card) || crewCards.has(account.userId)) continue;
    const label = account.nickname ? `${account.name}（${account.nickname}）` : account.name;
    crewCards.set(account.userId, { serial: account.card, label });
    person.add(new Option(label, account.userId));
  }
  crewReady = true;
  person.disabled = crewCards.size === 0;
  if (!crewCards.size) person.options[0].text = '目前沒有可寫卡的工作人員';
}

tabs.forEach((tab) => tab.addEventListener('click', async () => {
  if (writing) return;
  mode = tab.dataset.mode as typeof mode;
  tabs.forEach((t) => t.setAttribute('aria-selected', String(t === tab)));
  crewPanel.hidden = mode !== 'crew';
  loopWrap.hidden = mode === 'crew';
  if (!token || !hasNfc) return;
  if (mode === 'crew' && !crewReady) {
    button.disabled = true;
    show('waiting', '載入工作人員中…');
    try {
      await loadCrew();
    } catch (error) {
      if (mode === 'crew') show('error', error instanceof Error && error.message === 'super_admin_only'
        ? '只有總管理員可以寫卡。' : '無法載入工作人員，請重新選擇工作人員卡。');
      return;
    }
  }
  button.disabled = mode === 'crew' && !crewCards.size;
  show('idle', mode === 'crew' ? '選擇工作人員後，再開始寫卡。' : '準備好空白卡，按下開始寫卡。');
}));

const ERRORS: Record<string, string> = { super_admin_only: '只有總管理員可以寫卡。' };

async function issue(): Promise<{ serial: string; label: string } | null> {
  if (mode === 'attendee') {
    const r = await request('/api/worker/cards/new', token, {});
    if (!r.ok) { const { error } = await r.json().catch(() => ({ error: '' })); show('error', ERRORS[error] ?? '無法產生卡號，請重試。'); return null; }
    return { serial: (await r.json()).serial, label: '會眾卡' };
  }
  const selected = crewCards.get(person.value);
  if (!selected) show('error', '請先選擇工作人員。');
  return selected ?? null;
}

async function writeOne() {
  if (writing) return;
  writing = true;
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
      show('error', mode === 'crew' ? `寫入失敗。${issued.label} 可用同一組卡號重試。` : '寫入失敗，這組卡號沒有使用，換一張空白卡再試。', issued.serial);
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
    if (mode === 'attendee' && loop.checked) window.setTimeout(() => { if (mode === 'attendee' && loop.checked) void writeOne(); }, 1200);
  } catch {
    show('error', '連線中斷，請重試。');
  } finally {
    writing = false;
    button.disabled = false;
  }
}
button.addEventListener('click', () => void writeOne());
