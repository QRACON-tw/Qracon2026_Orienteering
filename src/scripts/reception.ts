// Reception (報到綁卡): scan the attendee's KKTIX ticket QR, show ticket type / name / email, then bind a
// blank QR card (…/b/?c=<serial>). The card QR is scanned with the same camera; no NFC is involved.
import { base, readToken, request } from './checkin-api';

type GroupTicket = { replacement?: string; nickname?: string; userId: string; ticketType: string; card?: string };
type View = { replacement?: string; userId: string; name: string; email: string; ticketType: string; card?: string; boundAt?: string; group?: GroupTicket[] };
const PENDING_KEY = 'qracon.reception.pending';
const ERRORS: Record<string, string> = {
  code_expired: '個人 QR Code 已過期，請重新掃描。',
  replacement_proof_required: '補卡驗證已過期，請重新掃描票券或個人 QR Code。',
  ticket_unavailable: '找不到這張票或帳號，請確認名單已匯入。',
  card_unknown: '這張卡不是本活動產生的卡片。',
  card_taken: '這張卡已綁定給其他人。',
  card_revoked: '這張卡已停用，請換一張。',
  invalid_card: '讀不到卡號，請再掃描一次。',
  write_failed: '寫卡失敗，請再試一次。',
};

const $ = <T extends HTMLElement>(selector: string) => document.querySelector<T>(selector)!;
const status = $('[data-status]');
const stepTicket = $('[data-step="ticket"]');
const stepBind = $('[data-step="bind"]');
const video = $<HTMLVideoElement>('[data-video]');
const ticketHint = $('[data-ticket-hint]');
const restart = $<HTMLButtonElement>('[data-restart]');
const bindHint = $('[data-bind-hint]');
const result = $('[data-result]');
const groupList = $<HTMLOListElement>('[data-group]');
const prompt = $('[data-prompt]');
// iPhone opens each card tap in a new tab, so the pending bind (and the staff token it needs) is kept in
// localStorage for 2 minutes, then cleared on bind, 「下一位」 or expiry.
const PENDING_TTL_MS = 2 * 60_000;
// queue: the tickets still waiting for a card (one KKTIX order can hold several), bound in order.
type Pending = { replacement?: string; userId: string; token: string; exp: number; queue?: string[]; total?: number; name?: string };
function readPending(): Pending | null {
  try {
    const value = JSON.parse(localStorage.getItem(PENDING_KEY) ?? 'null') as Pending | null;
    if (value && value.exp > Date.now() && value.userId && value.token) return value;
    localStorage.removeItem(PENDING_KEY);
  } catch { /* ignore */ }
  return null;
}
function clearPending() { try { localStorage.removeItem(PENDING_KEY); sessionStorage.removeItem(PENDING_KEY); } catch { /* ignore */ } }
const token = readToken('qracon.worker.session') || readToken() || readPending()?.token || '';
let current: View | null = null;
let queue: string[] = [];
let total = 1;
let replacing = false;
let replacement = '';
let binding = false;
let scanGeneration = 0;
const mode = $<HTMLButtonElement>('[data-replace]');
const next = $<HTMLButtonElement>('[data-next]');
const heading = $('[data-reception-title]');
const manual = $('[data-manual]');
// Printed blank QR cards (a card URL …/b/?c=<serial> as a QR).
const cardVideo = $<HTMLVideoElement>('[data-card-video]');
const scanCardButton = $<HTMLButtonElement>('[data-scan-card]');
const CARD_QR = /(?:^|\/b\/|[?&]c=)([0-9A-HJKMNP-TV-Z]{10})\/?$/;
let stopCardCamera: (() => void) | null = null;
let cardCameraOn = false;
let cardScanGeneration = 0;

function setMode(value: boolean) {
  replacing = value;
  mode.textContent = value ? '返回報到綁卡' : '切換補發卡片';
  heading.textContent = value ? '補發卡片' : '報到綁卡';
  manual.hidden = value;
}
if (token) void request('/api/auth/session', token)
  .then(async (response) => { if (response.ok) mode.hidden = !(await response.json()).replaceCard; })
  .catch(() => undefined);
let stopCamera: (() => void) | null = null;

if (!token) status.textContent = '請先在地圖頁以工作人員帳號登入。';

function render(view: View) {
  current = view;
  $('[data-name]').textContent = view.name;
  $('[data-ticket-type]').textContent = view.ticketType || '—';
  $('[data-email]').textContent = view.email || '—';
  $('[data-card]').textContent = view.card ? `${view.card}（已綁定）` : '尚未綁定';
  const group = view.group ?? [];
  groupList.hidden = group.length < 2;
  groupList.replaceChildren(...group.map((g, i) => {
    const li = document.createElement('li');
    li.textContent = `#${String(i + 1).padStart(2, '0')} ${g.ticketType}　${g.card ? `✓ ${g.card}` : '尚未綁卡'}`;
    if (replacing && !replacement && group.length > 1 && g.replacement) {
      const choose = document.createElement('button');
      choose.type = 'button';
      choose.className = 'participate-next';
      choose.textContent = `#${String(i + 1).padStart(2, '0')} ${g.nickname || '尚未設定暱稱'}`;
      choose.addEventListener('click', () => {
        replacement = g.replacement!;
        queue = [g.userId];
        render({ ...view, name: g.nickname || choose.textContent || '', card: g.card, group: [] });
        waitForCard();
      });
      li.replaceChildren(choose);
    }
    if (g.card) li.className = 'is-bound';
    return li;
  }));
  stepTicket.hidden = true;
  stepBind.hidden = false;
}

function startQueue(view: View) {
  const group = view.group && view.group.length > 1 ? view.group : [{ userId: view.userId, ticketType: view.ticketType, card: view.card }];
  total = group.length;
  queue = group.filter((g) => !g.card).map((g) => g.userId);

}

function promptText() {
  const done = total - queue.length;
  return total > 1 ? `請掃描空白 QR 卡 ${Math.min(done + 1, total)}/${total}` : '請掃描空白 QR 卡';
}

function savePending() {
  try { localStorage.setItem(PENDING_KEY, JSON.stringify({ userId: queue[0], token, exp: Date.now() + PENDING_TTL_MS, queue, total, replacement, name: current?.name ?? '' })); } catch { /* iPhone flow needs this */ }
}

function waitForCard() {
  if (!current || !queue.length) return;
  savePending();
  prompt.textContent = promptText();
  bindHint.textContent = replacing ? '請掃描新的空白 QR 卡。綁定成功後，原卡會停用。' : '請把空白 QR 卡上的 QR Code 對準鏡頭。';
  void scanCardQr();
}

async function scanCardQr() {
  stopCardCamera?.();
  cardCameraOn = true;
  const generation = ++cardScanGeneration;
  bindHint.textContent = '請把卡片上的 QR Code 對準鏡頭。';
  if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) { bindHint.textContent = '此連線無法使用相機（需 HTTPS），請改輸入卡號。'; cardCameraOn = false; return; }
  let stream: MediaStream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: { ideal: 'environment' } }, audio: false });
  } catch {
    bindHint.textContent = '無法開啟相機，請確認已允許相機權限，或改輸入卡號。';
    cardCameraOn = false;
    return;
  }
  if (generation !== cardScanGeneration) { stream.getTracks().forEach((track) => track.stop()); return; }
  let active = true;
  stopCardCamera = () => { active = false; stream.getTracks().forEach((track) => track.stop()); cardVideo.srcObject = null; cardVideo.hidden = true; };
  cardVideo.srcObject = stream;
  cardVideo.hidden = false;
  await cardVideo.play().catch(() => undefined);
  const decode = await qrDecoder();
  while (active) {
    try {
      for (const raw of await decode(cardVideo)) {
        if (!active) return;
        const text = raw.trim();
        if (!CARD_QR.test(text)) { bindHint.textContent = '這不是活動的卡片 QR Code，請掃描卡片上的 QR Code。'; continue; }
        stopCardCamera();
        await bind(text);
        return;
      }
    } catch { /* skip a bad frame */ }
    await new Promise((resolve) => setTimeout(resolve, 200));
  }
}

function stopCardScan() {
  cardCameraOn = false;
  cardScanGeneration++;
  stopCardCamera?.();
  stopCardCamera = null;
}

async function bind(card: string) {
  const userId = queue[0];
  if (!userId || binding) return;
  binding = true;
  next.disabled = true;
  result.textContent = '綁定中…';
  try {
    const response = await request('/api/worker/reception/bind', token, { userId, card, replacement });
    if (!response.ok) {
      const { error } = await response.json().catch(() => ({ error: '' }));
      result.textContent = ERRORS[error] ?? '綁定失敗，請重試。';
      if (cardCameraOn) void scanCardQr();
      return;
    }
    const view = await response.json() as View;
    queue.shift();
    const finished = total - queue.length;
    // Keep the lookup-level info (name/email) and refresh the order list.
    render({ ...view, name: view.name || current?.name || '' });
    if (queue.length) {
      result.textContent = `第 ${finished} 張綁定完成。`;
      waitForCard();
      return;
    }
    clearPending();
    stopCardScan();
    prompt.textContent = '';
    result.textContent = total > 1 ? `${total} 張卡片都綁定完成，參加者掃描自己的 QR 卡就能登入。` : '綁定完成，參加者掃描這張 QR 卡就能登入。';
    bindHint.textContent = '';
  } catch {
    result.textContent = '連線中斷，請重試。';
  } finally {
    binding = false;
    next.disabled = false;
  }
}

async function scanTicket() {
  stopCamera?.();
  const generation = ++scanGeneration;
  restart.hidden = true;
  ticketHint.textContent = replacing ? '掃描參加者的個人 QR Code 或 KKTIX 票券 QR Code。' : '請掃描參加者的 KKTIX 票券 QR Code。';
  if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) { ticketHint.textContent = '此連線無法使用相機（需 HTTPS）。'; return; }
  let stream: MediaStream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: { ideal: 'environment' } }, audio: false });
  } catch {
    ticketHint.textContent = '無法開啟相機，請確認已允許相機權限。';
    restart.hidden = false;
    return;
  }
  if (generation !== scanGeneration) {
    stream.getTracks().forEach((track) => track.stop());
    return;
  }
  let active = true;
  stopCamera = () => { active = false; stream.getTracks().forEach((track) => track.stop()); video.srcObject = null; video.hidden = true; };
  video.srcObject = stream;
  video.hidden = false;
  await video.play().catch(() => undefined);
  const decode = await qrDecoder();
  while (active) {
    try {
      for (const text of await decode(video)) {
        if (!active) return;
        if (!/^[0-9a-g]{32}$/.test(text.trim()) && !(replacing && text.trim().startsWith('QRACON-ID:'))) { ticketHint.textContent = '請掃描此功能支援的 QR Code。'; continue; }
        stopCamera();
        await lookup(text.trim());
        return;
      }
    } catch { /* skip a bad frame */ }
    await new Promise((resolve) => setTimeout(resolve, 200));
  }
}

async function lookup(scan: string) {
  const generation = ++scanGeneration;
  ticketHint.textContent = '讀取中…';
  try {
    const response = await request('/api/worker/reception/lookup', token, { scan, replace: replacing });
    if (generation !== scanGeneration) return;
    if (response.status === 401 || response.status === 403) { status.textContent = '請先以工作人員帳號登入。'; return; }
    if (!response.ok) {
      const { error } = await response.json().catch(() => ({ error: '' }));
      ticketHint.textContent = ERRORS[error] ?? '暫時無法讀取，請重試。';
      restart.hidden = false;
      return;
    }
    result.textContent = '';
    const view = await response.json() as View;
    if (generation !== scanGeneration) return;
    render(view);
    if (replacing) {
      if ((view.group?.length ?? 0) > 1) {
        prompt.textContent = '請先確認要補卡的暱稱。';
        return;
      }
      replacement = view.replacement ?? '';
      queue = replacement ? [view.userId] : [];
      total = 1;
    } else {
      startQueue(view);
      if (!queue.length) result.textContent = '此訂單的票券已完成綁卡。';
    }
    waitForCard();
  } catch {
    ticketHint.textContent = '連線中斷，請重試。';
    restart.hidden = false;
  }
}

async function qrDecoder(): Promise<(frame: HTMLVideoElement) => Promise<string[]>> {
  const Native = (window as unknown as { BarcodeDetector?: new (o: { formats: string[] }) => { detect(v: HTMLVideoElement): Promise<{ rawValue: string }[]> } }).BarcodeDetector;
  if (Native) {
    try {
      const detector = new Native({ formats: ['qr_code'] });
      return async (frame) => (await detector.detect(frame)).map((hit) => hit.rawValue);
    } catch { /* fall back to jsQR */ }
  }
  const { default: jsQR } = await import('jsqr');
  const canvas = document.createElement('canvas');
  const context = canvas.getContext('2d', { willReadFrequently: true })!;
  return async (frame) => {
    if (!frame.videoWidth) return [];
    const scale = Math.min(1, 720 / Math.max(frame.videoWidth, frame.videoHeight));
    canvas.width = Math.round(frame.videoWidth * scale);
    canvas.height = Math.round(frame.videoHeight * scale);
    context.drawImage(frame, 0, 0, canvas.width, canvas.height);
    const image = context.getImageData(0, 0, canvas.width, canvas.height);
    const hit = jsQR(image.data, image.width, image.height, { inversionAttempts: 'dontInvert' });
    return hit ? [hit.data] : [];
  };
}

$<HTMLFormElement>('[data-manual]').addEventListener('submit', (event) => {
  event.preventDefault();
  const input = (event.currentTarget as HTMLFormElement).elements.namedItem('account') as HTMLInputElement;
  const account = input.value.trim().toUpperCase();
  if (!account) return;
  stopCamera?.();
  input.value = '';
  void lookup(account);
});
mode.addEventListener('click', () => {
  stopCardScan();
  clearPending();
  setMode(!replacing);
  void scanTicket();
});
restart.addEventListener('click', () => void scanTicket());
scanCardButton.addEventListener('click', () => void scanCardQr());
$<HTMLFormElement>('[data-card-manual]').addEventListener('submit', (event) => {
  event.preventDefault();
  const input = (event.currentTarget as HTMLFormElement).elements.namedItem('serial') as HTMLInputElement;
  const serial = input.value.toUpperCase().replace(/[\s-]/g, '').replace(/O/g, '0').replace(/[IL]/g, '1'); // Crockford: easily confused letters
  if (!/^[0-9A-HJKMNP-TV-Z]{10}$/.test(serial)) { bindHint.textContent = '卡號是 10 碼英數字（不含 I、L、O、U），請對照卡片上的號碼。'; return; }
  input.value = '';
  stopCardScan();
  void bind(serial);
});
next.addEventListener('click', () => {
  stopCardScan();
  current = null;
  queue = [];
  total = 1;
  replacement = '';
  bindHint.textContent = '';
  prompt.textContent = '';
  clearPending();
  result.textContent = '';
  stepBind.hidden = true;
  stepTicket.hidden = false;
  void scanTicket();
});

// iPhone flow: badge-tap.ts returns here with ?card=<card URL> while a bind is pending.
const params = new URLSearchParams(location.search);
const returnedCard = params.get('card');
const pending = readPending();
if (returnedCard && pending) {
  history.replaceState(null, '', location.pathname);
  queue = pending.queue?.length ? pending.queue : [pending.userId];
  total = pending.total ?? queue.length;
  replacement = pending.replacement ?? '';
  setMode(Boolean(replacement));
  current = { userId: queue[0], name: pending.name ?? '', email: '', ticketType: '' };
  stepTicket.hidden = true;
  stepBind.hidden = false;
  void bind(returnedCard);
} else {
  if (token) void scanTicket();
}
