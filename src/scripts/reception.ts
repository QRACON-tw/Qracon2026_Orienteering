// Reception (報到綁卡): scan the attendee's KKTIX ticket QR, show ticket type / name / email, then bind a
// pre-written NFC card (…/b/<serial>). Android binds in-page with Web NFC; on iPhone staff tap the card with the
// phone's own NFC, which opens /b/<serial>; badge-tap.ts sends it back here as ?card=… while a bind is pending.
import { readToken, request } from './checkin-api';

type GroupTicket = { userId: string; ticketType: string; card?: string };
type View = { userId: string; name: string; email: string; ticketType: string; card?: string; boundAt?: string; group?: GroupTicket[] };
const PENDING_KEY = 'qracon.reception.pending';
const ERRORS: Record<string, string> = {
  ticket_unavailable: '找不到這張票或帳號，請確認名單已匯入。',
  card_unknown: '這張卡不是本活動產生的卡片。',
  card_taken: '這張卡已綁定給其他人。',
  card_revoked: '這張卡已停用，請換一張。',
  invalid_card: '讀不到卡號，請再感應一次。',
  write_failed: '寫卡失敗，請確認是空白或可覆寫的 NFC 卡，再試一次。',
};

const $ = <T extends HTMLElement>(selector: string) => document.querySelector<T>(selector)!;
const status = $('[data-status]');
const stepTicket = $('[data-step="ticket"]');
const stepBind = $('[data-step="bind"]');
const video = $<HTMLVideoElement>('[data-video]');
const ticketHint = $('[data-ticket-hint]');
const restart = $<HTMLButtonElement>('[data-restart]');
const bindHint = $('[data-bind-hint]');
const startNfc = $<HTMLButtonElement>('[data-start-nfc]');
const result = $('[data-result]');
const groupList = $<HTMLOListElement>('[data-group]');
const prompt = $('[data-prompt]');
// iPhone opens each card tap in a new tab, so the pending bind (and the staff token it needs) is kept in
// localStorage for 2 minutes, then cleared on bind, 「下一位」 or expiry.
const PENDING_TTL_MS = 2 * 60_000;
// queue: the tickets still waiting for a card (one KKTIX order can hold several), bound in order.
type Pending = { userId: string; token: string; exp: number; queue?: string[]; total?: number; name?: string };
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
const hasNfc = 'NDEFReader' in window;
let current: View | null = null;
let queue: string[] = [];
let total = 1;
let stopCamera: (() => void) | null = null;
let stopNfc: (() => void) | null = null;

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
  if (!queue.length) queue = [view.userId]; // everyone already has a card: tapping a new one re-issues this ticket's card
}

function promptText() {
  const done = total - queue.length;
  return total > 1 ? `請感應卡片 ${Math.min(done + 1, total)}/${total}` : '請感應卡片';
}

function savePending() {
  try { localStorage.setItem(PENDING_KEY, JSON.stringify({ userId: queue[0], token, exp: Date.now() + PENDING_TTL_MS, queue, total, name: current?.name ?? '' })); } catch { /* iPhone flow needs this */ }
}

function waitForCard() {
  if (!current || !queue.length) return;
  savePending();
  prompt.textContent = promptText();
  if (hasNfc) {
    bindHint.textContent = current.card && total === 1 ? '感應新卡片即可補發，舊卡會失效。' : '請將卡片靠近手機背面。';
    void readNfc();
  } else {
    bindHint.textContent = '請用手機背面感應卡片，點開通知後會回到這一頁完成綁定。';
  }
}

async function readNfc() {
  stopNfc?.();
  startNfc.hidden = true;
  try {
    const Reader = (window as unknown as { NDEFReader: new () => { scan(o?: { signal?: AbortSignal }): Promise<void>; onreading: ((e: { message: { records: { recordType: string; data?: DataView }[] } }) => void) | null } }).NDEFReader;
    const reader = new Reader();
    const abort = new AbortController();
    stopNfc = () => abort.abort();
    await reader.scan({ signal: abort.signal });
    reader.onreading = (event) => {
      const record = event.message.records.find((item) => item.data && ['url', 'absolute-url', 'text'].includes(item.recordType));
      if (!record?.data) { bindHint.textContent = '這張卡片沒有卡號，請換一張。'; return; }
      abort.abort();
      void bind(new TextDecoder().decode(record.data));
    };
  } catch {
    bindHint.textContent = '點下方按鈕開始感應。';
    startNfc.hidden = false;
  }
}

async function bind(card: string) {
  const userId = queue[0];
  if (!userId) return;
  result.textContent = '綁定中…';
  try {
    const response = await request('/api/worker/reception/bind', token, { userId, card });
    if (!response.ok) {
      const { error } = await response.json().catch(() => ({ error: '' }));
      result.textContent = ERRORS[error] ?? '綁定失敗，請重試。';
      if (hasNfc) void readNfc();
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
    prompt.textContent = '';
    result.textContent = total > 1 ? `${total} 張卡片都綁定完成，參加者感應自己的卡就能登入。` : '綁定完成，參加者感應這張卡就能登入。';
    bindHint.textContent = '';
  } catch {
    result.textContent = '連線中斷，請重試。';
  }
}

async function scanTicket() {
  stopCamera?.();
  restart.hidden = true;
  ticketHint.textContent = '請掃描參加者的 KKTIX 票券 QR Code。';
  if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) { ticketHint.textContent = '此連線無法使用相機（需 HTTPS）。'; return; }
  let stream: MediaStream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: { ideal: 'environment' } }, audio: false });
  } catch {
    ticketHint.textContent = '無法開啟相機，請確認已允許相機權限。';
    restart.hidden = false;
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
        if (!/^[0-9a-g]{32}$/.test(text.trim())) { ticketHint.textContent = '這不是 KKTIX 票券 QR Code。'; continue; }
        stopCamera();
        await lookup(text.trim());
        return;
      }
    } catch { /* skip a bad frame */ }
    await new Promise((resolve) => setTimeout(resolve, 200));
  }
}

async function lookup(scan: string) {
  ticketHint.textContent = '讀取中…';
  try {
    const response = await request('/api/worker/reception/lookup', token, { scan });
    if (response.status === 401 || response.status === 403) { status.textContent = '請先以工作人員帳號登入。'; return; }
    if (!response.ok) {
      const { error } = await response.json().catch(() => ({ error: '' }));
      ticketHint.textContent = ERRORS[error] ?? '暫時無法讀取，請重試。';
      restart.hidden = false;
      return;
    }
    result.textContent = '';
    const view = await response.json() as View;
    render(view);
    startQueue(view);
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
restart.addEventListener('click', () => void scanTicket());
startNfc.addEventListener('click', () => void readNfc());
$('[data-next]').addEventListener('click', () => {
  stopNfc?.();
  current = null;
  queue = [];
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
  current = { userId: queue[0], name: pending.name ?? '', email: '', ticketType: '' };
  stepTicket.hidden = true;
  stepBind.hidden = false;
  void bind(returnedCard);
} else {
  void scanTicket();
}
