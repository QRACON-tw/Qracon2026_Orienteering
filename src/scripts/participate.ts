// Staff "登錄參與": pick a target (lunch, a game, or a talk for questions), read the attendee from their NFC
// lanyard (Android, Web NFC in-page) or rotating identity QR (iPhone / no Web NFC), then record the action.
import { readToken, request } from './checkin-api';

type Summary = { userId: string; displayName: string; ticketNumber: string; counts: Record<string, number>; lunchReceivedAt?: string; lunchTicket?: boolean; diet?: string; signup?: string };
type Action = { action: string; label: string; max: number; ladder: number[] };

const ACTIONS: Record<string, Action[]> = {
  lunch: [{ action: 'receive', label: '可領取', max: 1, ladder: [0] }],
  'nvidia-workshop': [{ action: 'checkin', label: '登記到場', max: 1, ladder: [0] }],
  'lunch-addon': [{ action: 'purchase', label: '登記加購餐券', max: 1, ladder: [0] }],
  'game-tic-tac-toe': [
    { action: 'first', label: '首次參與', max: 1, ladder: [15] },
    { action: 'win', label: '戰勝敵人', max: 5, ladder: [15, 5, 3] },
  ],
  'game-playground': [{ action: 'play', label: '參與遊戲', max: 5, ladder: [20, 10, 5] }],
};
const MANUAL_CHECKIN: Action = { action: 'checkin', label: '補簽到這一場', max: 1, ladder: [5] };
const QUESTION: Action = { action: 'question', label: '登錄提問', max: 0, ladder: [15, 10] };
const ERRORS: Record<string, string> = {
  participant_unavailable: '讀不到這位參加者，請重新感應或掃描。',
  limit_reached: '已達登錄上限。（補簽到：這位已經簽到過這一場了）',
  lunch_already_received: '已經領取過午餐。',
  no_lunch_ticket: '這位沒有餐券，不能領取午餐。',
  super_only: '只有總管理員可以登記餐券加購。',
  already_has_lunch: '這位已經有餐券了，不需要加購。',
  self_not_allowed: '不能幫自己登錄，請找其他工作人員。',
  not_signed_up: '這位沒有報名 NVIDIA 工作坊。',
  not_confirmed: '這位是候補或已標記沒來，不是正取，不能報到。',
  station_unavailable: '找不到這一場議程。',
  invalid_action: '這個項目不能登錄此動作。',
};

const $ = <T extends HTMLElement>(selector: string) => document.querySelector<T>(selector)!;
const status = $('[data-status]');
const steps = { target: $('[data-step="target"]'), read: $('[data-step="read"]'), person: $('[data-step="person"]') };
const video = $<HTMLVideoElement>('[data-video]');
const readerHint = $('[data-reader-hint]');
const startReader = $<HTMLButtonElement>('[data-start-reader]');
const switchReader = $<HTMLButtonElement>('[data-switch-reader]');
const actionsBox = $('[data-actions]');
const result = $('[data-result]');
const claimResult = $('[data-claim-result]');

const token = readToken('qracon.worker.session') || readToken();
const hasNfc = 'NDEFReader' in window;
let mode: 'nfc' | 'qr' = hasNfc ? 'nfc' : 'qr';
let target = '';
let person: Summary | null = null;
let stopReading: (() => void) | null = null;
// A card tapped with the phone's own NFC (badge-tap.ts) arrives as ?scan=<card URL>; it is used once the target
// is chosen, so staff only pick what to register.
let pendingScan = new URLSearchParams(location.search).get('scan') ?? '';
if (pendingScan) {
  history.replaceState(null, '', location.pathname);
  status.textContent = '已讀取吊牌，請選擇要登錄的項目。';
}

function show(step: keyof typeof steps) {
  for (const [name, el] of Object.entries(steps)) el.hidden = name !== step;
  window.scrollTo(0, 0);
}

if (!token) status.textContent = '請先在地圖頁以工作人員帳號登入。';

// A limited host (e.g. a professor running one game) sees only the targets assigned to the account.
void (async () => {
  if (!token) return;
  const session = await request('/api/auth/session', token).catch(() => null);
  const allowed = session?.ok ? ((await session.json()).targets as string[] | undefined) : undefined;
  if (!allowed?.length) return;
  document.querySelectorAll<HTMLButtonElement>('[data-target]').forEach((button) => { if (!allowed.includes(button.dataset.target ?? '')) button.hidden = true; });
  document.querySelectorAll<HTMLElement>('.participate-targets').forEach((group) => {
    const empty = [...group.querySelectorAll('button')].every((button) => button.hidden);
    if (!empty) return;
    group.hidden = true;
    const heading = group.previousElementSibling;
    if (heading?.tagName === 'H2') (heading as HTMLElement).hidden = true;
  });
})();

document.querySelectorAll<HTMLButtonElement>('[data-target]').forEach((button) => button.addEventListener('click', () => {
  target = button.dataset.target!;
  $('[data-target-label]').textContent = button.dataset.label!;
  if (pendingScan) {
    const scan = pendingScan;
    pendingScan = '';
    status.textContent = '';
    show('read');
    void lookup(scan);
    return;
  }
  show('read');
  void beginRead();
}));
$('[data-change-target]').addEventListener('click', () => { stop(); show('target'); });
$('[data-next]').addEventListener('click', () => { show('read'); void beginRead(); });
switchReader.addEventListener('click', () => { stop(); mode = mode === 'nfc' ? 'qr' : 'nfc'; void beginRead(); });
startReader.addEventListener('click', () => void beginRead(true));

function stop() {
  stopReading?.();
  stopReading = null;
  video.hidden = true;
}

async function beginRead(userGesture = false) {
  stop();
  result.textContent = '';
  if (target !== 'prize') claimResult.textContent = '';
  switchReader.hidden = !hasNfc;
  switchReader.textContent = mode === 'nfc' ? '改用 QR Code 掃描' : '改用 NFC 感應';
  if (mode === 'nfc') await readNfc(userGesture);
  else await readQr();
}

async function readNfc(userGesture: boolean) {
  // Chrome needs a user gesture for the first NDEFReader.scan(); selecting the target counts as one.
  startReader.hidden = true;
  readerHint.textContent = '請將參加者的吊牌靠近手機背面。';
  try {
    const Reader = (window as unknown as { NDEFReader: new () => { scan(o?: { signal?: AbortSignal }): Promise<void>; onreading: ((e: { message: { records: { recordType: string; data?: DataView }[] } }) => void) | null; onreadingerror: (() => void) | null } }).NDEFReader;
    const reader = new Reader();
    const abort = new AbortController();
    stopReading = () => abort.abort();
    await reader.scan({ signal: abort.signal });
    reader.onreadingerror = () => { readerHint.textContent = '讀取失敗，請再感應一次。'; };
    reader.onreading = (event) => {
      for (const record of event.message.records) {
        if ((record.recordType === 'url' || record.recordType === 'absolute-url' || record.recordType === 'text') && record.data) {
          const text = new TextDecoder().decode(record.data);
          stop();
          void lookup(text);
          return;
        }
      }
      readerHint.textContent = '這張卡片沒有 QRACON 資料。';
    };
  } catch {
    readerHint.textContent = userGesture ? '無法啟動 NFC，請確認已開啟 NFC 並允許權限。' : '點下方按鈕開始感應。';
    startReader.textContent = '開始感應';
    startReader.hidden = false;
  }
}

async function readQr() {
  startReader.hidden = true;
  readerHint.textContent = '請掃描參加者個人檔案中的身分 QR Code。';
  if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) {
    readerHint.textContent = '此連線無法使用相機（需 HTTPS）。';
    return;
  }
  let stream: MediaStream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: { ideal: 'environment' } }, audio: false });
  } catch {
    readerHint.textContent = '無法開啟相機，請確認已允許相機權限。';
    return;
  }
  let active = true;
  stopReading = () => { active = false; stream.getTracks().forEach((track) => track.stop()); video.srcObject = null; };
  video.srcObject = stream;
  video.hidden = false;
  await video.play().catch(() => undefined);
  const decode = await qrDecoder();
  while (active) {
    try {
      for (const text of await decode(video)) {
        if (text.startsWith('QRACON-ID:') || /(\/b\/|[?&]c=)[0-9A-Z]{10}\/?$/.test(text)) {
          stop();
          void lookup(text);
          return;
        }
        readerHint.textContent = '這不是 QRACON 身分 QR Code。';
      }
    } catch { /* skip a bad frame */ }
    await new Promise((resolve) => setTimeout(resolve, 200));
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

async function claimPrize(scan: string) {
  readerHint.textContent = '確認中…';
  try {
    const response = await request('/api/worker/lottery/claim', token, { scan });
    const body = await response.json().catch(() => ({}));
    claimResult.textContent = response.ok ? `✓ ${body.name} 領取「${body.prize}」，已驗證。`
      : body.error === 'not_winner' ? '✗ 這張吊牌的主人沒有待領的獎品。' : '讀不到這張吊牌，請再感應一次。';
  } catch {
    claimResult.textContent = '連線中斷，請重試。';
  }
  void beginRead();
}

async function lookup(scan: string) {
  if (target === 'prize') { void claimPrize(scan); return; }
  readerHint.textContent = '讀取中…';
  try {
    const response = await request('/api/worker/participation/lookup', token, { scan, target });
    if (response.status === 401 || response.status === 403) { status.textContent = '請先以工作人員帳號登入。'; return; }
    if (!response.ok) {
      const { error } = await response.json().catch(() => ({ error: '' }));
      readerHint.textContent = ERRORS[error] ?? '暫時無法讀取，請重試。';
      void beginRead();
      return;
    }
    person = await response.json();
    renderPerson();
    show('person');
    // Lab tours and the NVIDIA workshop check in on the scan itself: a confirmed seat that has not arrived yet is registered right away.
    if ((target.startsWith('lab:') || target === 'nvidia-workshop') && person!.signup === 'confirmed' && !(person!.counts.checkin > 0)) {
      actionsBox.querySelector<HTMLButtonElement>('button:not([disabled])')?.click();
    }
  } catch {
    readerHint.textContent = '連線中斷，請重試。';
    void beginRead();
  }
}

function renderPerson() {
  if (!person) return;
  $('[data-person-name]').textContent = person.displayName || '（未設定姓名）';
  $('[data-person-ticket]').textContent = person.ticketNumber;
  const list = ACTIONS[target] ?? (target.startsWith('lab:') ? ACTIONS['nvidia-workshop'] : [target.startsWith('checkin:') ? MANUAL_CHECKIN : QUESTION]);
  actionsBox.replaceChildren(...list.map((item) => {
    if (target === 'lunch-addon') {
      const bought = (person!.counts.purchase ?? 0) > 0;
      const has = person!.lunchTicket === true;
      const addon = document.createElement('button');
      addon.type = 'button';
      addon.disabled = bought || has;
      addon.textContent = bought ? '已加購餐券' : has ? '已有餐券，不需加購' : item.label;
      if (!bought && !has) addon.insertAdjacentHTML('beforeend', '<small>確認已收款後再按</small>');
      addon.addEventListener('click', () => void record(item, addon));
      return addon;
    }
    if ((target === 'nvidia-workshop' || target.startsWith('lab:'))) {
      const done = (person!.counts.checkin ?? 0) > 0;
      const seat = person!.signup;
      const blocked = !done && seat !== 'confirmed';
      const checkin = document.createElement('button');
      checkin.type = 'button';
      checkin.disabled = done || blocked;
      checkin.textContent = done ? '已到場' : seat === 'waitlist' ? '候補中，尚未遞補' : seat === 'no_show' ? '已標記沒來' : !seat ? '沒有報名這一梯' : item.label;
      if (!done && !blocked) checkin.insertAdjacentHTML('beforeend', '<small>掃描後自動登記・不計分</small>');
      checkin.addEventListener('click', () => void record(item, checkin));
      return checkin;
    }
    const count = target === 'lunch' ? (person!.lunchReceivedAt ? 1 : 0) : person!.counts[item.action] ?? 0;
    const noTicket = target === 'lunch' && person!.lunchTicket === false && !person!.lunchReceivedAt;
    const full = noTicket || (item.max > 0 && count >= item.max);
    const button = document.createElement('button');
    button.type = 'button';
    button.disabled = full;
    const next = item.ladder[Math.min(count, item.ladder.length - 1)];
    if (target === 'lunch') {
      const dietText = person!.diet === 'meat' ? '葷食' : person!.diet === 'veg' ? '素食' : '未選葷素';
      button.textContent = noTicket ? '無餐券' : full ? '已領取' : `可領取・${dietText}`;
      if (full && person!.lunchReceivedAt) button.insertAdjacentHTML('beforeend', `<small>${new Date(person!.lunchReceivedAt).toLocaleTimeString('zh-TW', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })} 已領取</small>`);
    } else {
      button.textContent = full ? (target.startsWith('checkin:') ? '這位已經簽到過這一場' : `${item.label}（已達上限）`) : item.label;
      const progress = item.max > 1 ? `第 ${count + 1}／${item.max} 次・` : item.max === 0 ? `第 ${count + 1} 次・` : '';
      if (!full) button.insertAdjacentHTML('beforeend', `<small>${progress}+${next} QXP</small>`);
    }
    button.addEventListener('click', () => void record(item, button));
    return button;
  }));
}

async function record(item: Action, button: HTMLButtonElement) {
  if (!person || button.disabled) return;
  button.disabled = true;
  try {
    const response = await request('/api/worker/participation', token, { userId: person.userId, target, action: item.action });
    if (!response.ok) {
      const { error } = await response.json().catch(() => ({ error: '' }));
      result.textContent = ERRORS[error] ?? '登錄失敗，請重試。';
      if (error !== 'lunch_already_received' && error !== 'limit_reached' && error !== 'already_has_lunch' && error !== 'not_confirmed' && error !== 'not_signed_up') button.disabled = false;
      return;
    }
    const body = await response.json();
    person = body.participant;
    renderPerson();
    result.textContent = target === 'lunch' ? '已發放午餐。' : target === 'lunch-addon' ? '已登記餐券加購，這位現在可以領午餐。' : (target === 'nvidia-workshop' || target.startsWith('lab:')) ? '已登記到場。' : `已登錄「${item.label}」${body.points ? `，+${body.points} QXP` : ''}。`;
  } catch {
    result.textContent = '連線中斷，請重試。';
    button.disabled = false;
  }
}

// The lunch add-on is for the super admin only: show its button when this session is the super admin.
void (async () => {
  if (!token) return;
  try {
    const response = await request('/api/auth/session', token);
    const session = response.ok ? await response.json() as { super?: boolean } : null;
    if (session?.super) document.querySelectorAll<HTMLElement>('[data-super-only]').forEach((el) => { el.hidden = false; });
  } catch { /* the button stays hidden */ }
})();
