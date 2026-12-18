// 現場報名 (admin tab): the on-site desk, usable on a tablet. Staff pick what is sold (ticket, ticket + meat/veg meal,
// or only a meal coupon); for a ticket the attendee fills in their own details, then it hands off to 報到綁卡.
import { base, readToken, request } from './checkin-api';
import { qrDecoder } from './qr-decoder';

type Match = { userId: string; name: string; nickname?: string; ticketType: string; hasLunch: boolean };
const DIET: Record<string, string> = { meat: '葷食', veg: '素食', '': '不含餐' };
const ERRORS: Record<string, string> = {
  invalid_name: '請填寫姓名（40 字以內），暱稱最多 20 字。',
  invalid_email: 'Email 格式不正確，請再確認。',
  nickname_taken: '這個暱稱已經有人使用，請換一個或留空。',
  invalid_diet: '請先選擇葷食或素食。',
  participant_unavailable: '找不到這位會眾，請確認後再試。',
  already_has_lunch: '這位已經有餐券了，不需要加購。',
  forbidden: '這個帳號不能使用現場報名。',
};

const panel = document.querySelector<HTMLElement>('[data-walkin-panel]');
if (panel) init(panel);

function init(panel: HTMLElement) {
const $ = <T extends HTMLElement>(selector: string) => panel.querySelector<T>(selector)!;
const steps = ['choose', 'form', 'meal', 'done'] as const;
type Step = (typeof steps)[number];
const status = $('[data-wk-status]');
const form = $<HTMLFormElement>('[data-wk-form]');
const submit = $<HTMLButtonElement>('[data-wk-submit]');
const video = $<HTMLVideoElement>('[data-wk-video]');
const scanHint = $('[data-wk-scan-hint]');
const search = $<HTMLInputElement>('[data-wk-search]');
const matches = $<HTMLUListElement>('[data-wk-matches]');
const confirmBox = $('[data-wk-confirm]');
const currentToken = () => readToken('qracon.worker.session') || readToken();
let kind: 'ticket' | 'meal' = 'ticket';
let diet = '';
let candidate: { userId?: string; scan?: string; name: string } | null = null;
let stopCamera: (() => void) | null = null;
let busy = false;
let leaving = false; // the ticket was sold and the page is handing off to the bind step: keep the form locked

function show(step: Step) {
  stopScan();
  for (const name of steps) $<HTMLElement>(`[data-wk-step="${name}"]`).hidden = name !== step;
  status.textContent = '';
}

async function call(path: string, body: object) {
  const response = await request(path, currentToken(), body);
  if (response.status === 401 || response.status === 403) throw new Error('請先以工作人員帳號登入。');
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(ERRORS[data.error] ?? '暫時無法完成，請再試一次。');
  return data;
}

const label = () => (kind === 'ticket' ? `現場購票・${DIET[diet]}` : `加購餐券・${DIET[diet]}`);

panel.querySelectorAll<HTMLButtonElement>('[data-wk-pick]').forEach((button) => button.addEventListener('click', () => {
  kind = button.dataset.wkPick as 'ticket' | 'meal';
  diet = button.dataset.diet ?? '';
  if (kind === 'ticket') {
    $('[data-wk-picked]').textContent = label();
    form.reset();
    show('form');
    form.querySelector<HTMLInputElement>('[name=name]')!.focus();
  } else {
    $('[data-wk-picked-meal]').textContent = label();
    search.value = '';
    matches.replaceChildren();
    confirmBox.hidden = true;
    candidate = null;
    scanHint.textContent = '掃會眾的票券、吊牌或個人 QR Code。';
    show('meal');
  }
}));
panel.querySelectorAll<HTMLButtonElement>('[data-wk-back]').forEach((button) => button.addEventListener('click', () => show('choose')));
$('[data-wk-again]').addEventListener('click', () => show('choose'));

form.addEventListener('submit', async (event) => {
  event.preventDefault();
  if (busy) return;
  const data = new FormData(form);
  const name = String(data.get('name') ?? '').trim();
  const email = String(data.get('email') ?? '').trim();
  if (!name) { status.textContent = ERRORS.invalid_name; form.querySelector<HTMLInputElement>('[name=name]')!.focus(); return; }
  if (!form.querySelector<HTMLInputElement>('[name=email]')!.checkValidity() || !email) { status.textContent = ERRORS.invalid_email; form.querySelector<HTMLInputElement>('[name=email]')!.focus(); return; }
  busy = true;
  submit.disabled = true;
  status.textContent = '送出中…';
  try {
    const out = await call('/api/worker/walkin', { kind: 'ticket', name, email, nickname: String(data.get('nickname') ?? '').trim(), diet });
    // No QR is shown: the attendee takes a badge and the bind step scans the blank QR printed on it (or taps its NFC tag).
    status.textContent = '報名完成，請領取吊牌並掃描吊牌上的 QR Code。';
    leaving = true;
    location.assign(`${base}worker/reception/?account=${encodeURIComponent(out.account as string)}`);
  } catch (error) {
    status.textContent = error instanceof Error ? error.message : '暫時無法完成。';
  } finally {
    if (!leaving) { busy = false; submit.disabled = false; }
  }
});

function finish(title: string, text: string) {
  $('[data-wk-done-title]').textContent = title;
  $('[data-wk-done-text]').textContent = text;
  show('done');
}

// ---- meal coupon for an existing attendee ----
function ask(target: { userId?: string; scan?: string; name: string }) {
  candidate = target;
  $('[data-wk-confirm-text]').textContent = `要為「${target.name}」加購餐券（${DIET[diet]}）嗎？`;
  confirmBox.hidden = false;
  confirmBox.scrollIntoView({ block: 'center', behavior: 'smooth' });
}
$('[data-wk-confirm-cancel]').addEventListener('click', () => { confirmBox.hidden = true; candidate = null; });
$('[data-wk-confirm-ok]').addEventListener('click', async () => {
  if (!candidate || busy) return;
  busy = true;
  status.textContent = '送出中…';
  try {
    const out = await call('/api/worker/walkin', { kind: 'meal', diet, userId: candidate.userId, scan: candidate.scan });
    finish(`${out.name}，已加購餐券`, `餐券（${DIET[diet]}）已登記，可以到領餐處領午餐。`);
  } catch (error) {
    status.textContent = error instanceof Error ? error.message : '暫時無法完成。';
    confirmBox.hidden = true;
  } finally {
    busy = false;
  }
});

let searchTimer = 0;
let searchGeneration = 0;
search.addEventListener('input', () => {
  window.clearTimeout(searchTimer);
  searchTimer = window.setTimeout(async () => {
    const q = search.value.trim();
    const generation = ++searchGeneration;
    if ([...q].length < 2) { matches.replaceChildren(); return; }
    try {
      const out = await call('/api/worker/walkin/find', { q }) as { matches: Match[] };
      if (generation !== searchGeneration) return;
      matches.replaceChildren(...out.matches.map((m) => {
        const item = document.createElement('li');
        const button = document.createElement('button');
        button.type = 'button';
        button.disabled = m.hasLunch;
        const title = document.createElement('strong');
        title.textContent = m.nickname ? `${m.name}・${m.nickname}` : m.name;
        const detail = document.createElement('small');
        detail.textContent = m.hasLunch ? `${m.ticketType}（已有餐券）` : m.ticketType;
        button.append(title, detail);
        button.addEventListener('click', () => ask({ userId: m.userId, name: m.name }));
        item.append(button);
        return item;
      }));
      if (!out.matches.length) matches.innerHTML = '<li class="wk-empty">找不到符合的會眾。</li>';
    } catch (error) {
      status.textContent = error instanceof Error ? error.message : '暫時無法搜尋。';
    }
  }, 250);
});

function stopScan() { stopCamera?.(); stopCamera = null; }
$('[data-wk-scan]').addEventListener('click', async () => {
  stopScan();
  if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) { scanHint.textContent = '此連線無法使用相機（需 HTTPS），請改用姓名搜尋。'; return; }
  let stream: MediaStream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: { ideal: 'environment' } }, audio: false });
  } catch { scanHint.textContent = '無法開啟相機，請確認已允許權限，或改用姓名搜尋。'; return; }
  let active = true;
  stopCamera = () => { active = false; stream.getTracks().forEach((track) => track.stop()); video.srcObject = null; video.hidden = true; };
  video.srcObject = stream;
  video.hidden = false;
  scanHint.textContent = '把 QR Code 對準畫面。';
  await video.play().catch(() => undefined);
  const decode = await qrDecoder();
  while (active) {
    try {
      const hit = (await decode(video)).map((text) => text.trim()).find(Boolean);
      if (hit && active) {
        stopScan();
        try {
          const out = await call('/api/worker/walkin/find', { scan: hit }) as { matches: Match[] };
          const person = out.matches[0];
          if (!person) scanHint.textContent = '這張 QR Code 不屬於任何會眾，請再掃一次或改用姓名搜尋。';
          else if (person.hasLunch) scanHint.textContent = `${person.name} 已經有餐券了，不需要加購。`;
          else { scanHint.textContent = '已讀取，請確認對象。'; ask({ userId: person.userId, name: person.name }); }
        } catch (error) {
          scanHint.textContent = error instanceof Error ? error.message : '暫時無法讀取。';
        }
        return;
      }
    } catch { /* skip a bad frame */ }
    await new Promise((resolve) => setTimeout(resolve, 200));
  }
});
window.addEventListener('pagehide', stopScan);
// Leaving the tab turns the camera off; coming back from a finished sale starts at the menu again.
document.querySelectorAll<HTMLElement>('[data-admin-tab]').forEach((tab) => tab.addEventListener('click', () => {
  stopScan();
  if (tab.dataset.adminTab === 'walkin' && !$<HTMLElement>('[data-wk-step="done"]').hidden) show('choose');
}));
}
