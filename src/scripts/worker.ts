const CONFIGURED_API_BASE = (import.meta.env.PUBLIC_API_BASE_URL ?? '').trim().replace(/\/+$/, '');
// 'same-origin' lets a reverse-proxied preview reach the API through the page's own origin;
// the https-or-loopback check below still applies to the resolved origin.
const API_BASE_URL = CONFIGURED_API_BASE === 'same-origin' ? window.location.origin : CONFIGURED_API_BASE;
const SESSION_TOKEN_KEY = 'qracon.worker.session';
type ApiPath = '/api/auth/logout' | '/api/tasks/overview' | '/api/worker/scan' | '/api/worker/question';
const DEMO_QUESTION_SLOT_ID = 'demo-slot-01';
type WorkerTask = { id: string; title: string; openStatus: string };
type BarcodeHit = { rawValue?: unknown };
type BarcodeDetectorLike = { detect(source: HTMLVideoElement): Promise<BarcodeHit[]> };
type BarcodeDetectorConstructor = new (options?: { formats?: string[] }) => BarcodeDetectorLike;

const host = window.location.hostname;
const localHosts = new Set(['localhost', '127.0.0.1', '[::1]']);
const endpoint = (path: ApiPath): URL | null => {
  try {
    const origin = new URL(API_BASE_URL);
    if (origin.protocol !== 'https:' && !(origin.protocol === 'http:' && localHosts.has(origin.hostname))) return null;
    return new URL(path, origin.origin);
  } catch {
    return null;
  }
};

const nfcPrompt = document.querySelector<HTMLElement>('[data-worker-nfc]')!;
const toolsPanel = document.querySelector<HTMLElement>('[data-worker-tools]')!;
const status = document.querySelector<HTMLElement>('[data-worker-status]')!;
const demoNote = document.querySelector<HTMLElement>('[data-demo-note]')!;
const scanForm = document.querySelector<HTMLFormElement>('[data-scan-form]')!;
const participantInput = scanForm.querySelector<HTMLInputElement>('input[name="participantCode"]')!;
const taskSelect = scanForm.querySelector<HTMLSelectElement>('select[name="taskId"]')!;
const submitButton = scanForm.querySelector<HTMLButtonElement>('[data-scan-submit]')!;
const scanResult = document.querySelector<HTMLElement>('[data-scan-result]')!;
const cameraStart = document.querySelector<HTMLButtonElement>('[data-camera-start]')!;
const cameraStopButton = document.querySelector<HTMLButtonElement>('[data-camera-stop]')!;
const cameraStatus = document.querySelector<HTMLElement>('[data-camera-status]')!;
const video = document.querySelector<HTMLVideoElement>('[data-camera-video]')!;
const questionPanel = document.querySelector<HTMLElement>('[data-question-panel]');
const questionButton = document.querySelector<HTMLButtonElement>('[data-question-submit]');
const questionResult = document.querySelector<HTMLElement>('[data-question-result]');
const taskRefreshButton = document.querySelector<HTMLButtonElement>('[data-task-refresh]');
let questionEnabled = false;
let questionInFlight = false;
let questionOperation = 0;
let scanInFlight = false;
let scanOperation = 0;
let sessionGeneration = 0;
let busy = false;
let pendingTaskRequests = 0;
let taskRequestGeneration = 0;
let cameraStream: MediaStream | null = null;
let barcodeDetector: BarcodeDetectorLike | null = null;
let cameraFrame = 0;
let detectionPending = false;
// Bumped by every camera stop/start so late getUserMedia/play/detect results cannot touch a newer camera or session.
let cameraOperation = 0;

function readToken() {
  try { return sessionStorage.getItem(SESSION_TOKEN_KEY)?.trim() ?? ''; } catch { return ''; }
}

// Session boundary: drop the previous user's shared QR text and scan/question results.
function resetSessionUi() {
  participantInput.value = '';
  scanResult.textContent = '';
  scanResult.hidden = true;
  if (questionResult) { questionResult.textContent = ''; questionResult.hidden = true; }
}

function clearToken() {
  try { sessionStorage.removeItem(SESSION_TOKEN_KEY); } catch { /* Continue with the NFC instructions. */ }
  // Any session change orphans an in-flight question so its late response cannot touch the new session.
  sessionGeneration += 1;
  resetSessionUi();
  questionOperation += 1;
  if (questionInFlight) {
    questionInFlight = false;
    if (questionButton) questionButton.textContent = '登錄提問';
  }
  // Likewise orphan an in-flight scan so a late response cannot clear a newer token, touch the UI, or unlock newer work.
  scanOperation += 1;
  scanInFlight = false;
}

function showStatus(message: string, kind: 'info' | 'success' | 'error' = 'info') {
  status.textContent = message;
  status.dataset.kind = kind;
}

function showScanResult(message: string, kind: 'success' | 'error' | 'info' = 'info') {
  scanResult.textContent = message;
  scanResult.dataset.kind = kind;
  scanResult.hidden = message.length === 0;
}

function setBusy(value: boolean) {
  busy = value;
  submitButton.disabled = value || pendingTaskRequests > 0 || !readToken() || !taskSelect.value || !participantInput.value.trim();
  taskSelect.disabled = value || taskSelect.options.length < 2;
  participantInput.disabled = value;
  scanForm.querySelector<HTMLSelectElement>('select[name="stage"]')!.disabled = value;
  document.querySelector<HTMLButtonElement>('[data-worker-logout]')!.disabled = value;
  updateQuestionControls();
}

function updateQuestionControls() {
  if (taskRefreshButton) taskRefreshButton.disabled = busy || questionInFlight || scanInFlight;
  if (!questionButton) return;
  questionButton.disabled = !questionEnabled || busy || pendingTaskRequests > 0 || !readToken() || !participantInput.value.trim();
}

function showQuestionResult(message: string, kind: 'success' | 'error' | 'info' = 'info') {
  if (!questionResult) return;
  questionResult.textContent = message;
  questionResult.dataset.kind = kind;
  questionResult.hidden = message.length === 0;
}

function questionErrorMessage(statusCode: number) {
  switch (statusCode) {
    case 400: return '提問登錄請求格式不正確，請重新整理頁面後再試。';
    case 403: return '此登入帳號沒有工作人員提問登錄權限。';
    case 404: return '示範時段目前不可用，請確認本機沙盒設定。';
    case 422: return '參加者 QR 文字無效，或帳號目前無法參與計分。';
    case 423: return '此時段或活動計分已關閉，無法登錄提問。';
    case 429: return '請求次數較多，請稍候再試。';
    case 503: return '提問計分暫時無法使用。';
    default: return '目前無法完成提問登錄，請稍後再試。';
  }
}

type QuestionResult = { status: 'awarded' | 'already_awarded' | 'already_recorded'; awardedPoints: number };

function parseQuestionResult(value: unknown): QuestionResult | null {
  if (!value || typeof value !== 'object') return null;
  const result = value as { status?: unknown; slotId?: unknown; awardedPoints?: unknown };
  const points = result.awardedPoints;
  if (result.slotId !== DEMO_QUESTION_SLOT_ID || typeof points !== 'number' || !Number.isSafeInteger(points) || points < 0) return null;
  if ((result.status === 'awarded' || result.status === 'already_awarded') && points > 0) return { status: result.status, awardedPoints: points };
  if (result.status === 'already_recorded' && points === 0) return { status: 'already_recorded', awardedPoints: 0 };
  return null;
}

async function submitQuestion() {
  if (!questionEnabled || busy || questionInFlight || pendingTaskRequests > 0) { updateQuestionControls(); return; }
  const participantCode = participantInput.value.trim();
  if (!participantCode) { updateQuestionControls(); return; }
  const token = readToken();
  const url = endpoint('/api/worker/question');
  if (!token || !url) { showQuestionResult('登入已失效或 API 尚未設定，請重新登入。', 'error'); return; }
  const operationId = ++questionOperation;
  const sessionId = sessionGeneration;
  const isCurrent = () => operationId === questionOperation && sessionId === sessionGeneration && readToken() === token;
  questionInFlight = true;
  setBusy(true);
  if (questionButton) questionButton.textContent = '登錄中…';
  showQuestionResult('正在登錄提問，請稍候…');
  try {
    const response = await fetch(url, {
      method: 'POST', cache: 'no-store', credentials: 'omit', redirect: 'error',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
      body: JSON.stringify({ participantCode, slotId: DEMO_QUESTION_SLOT_ID }),
    });
    if (!isCurrent()) return;
    if (!response.ok) {
      if (response.status === 401) {
        clearToken();
        setAuthenticated(false);
        showQuestionResult('');
        showStatus('登入已失效，請重新登入。', 'error');
        return;
      }
      showQuestionResult(questionErrorMessage(response.status), 'error');
      return;
    }
    // Body transport failures reject here and fall through to the network (unconfirmed) handler below.
    const bodyText = await response.text();
    if (!isCurrent()) return;
    let payload: unknown;
    try { payload = JSON.parse(bodyText); } catch { payload = null; }
    const result = parseQuestionResult(payload);
    if (!result) { showQuestionResult('提問計分服務回應格式不正確，請勿假定已入帳，並向後台確認。', 'error'); return; }
    if (result.status === 'awarded') showQuestionResult(`提問已登錄（合成示範時段）：${result.awardedPoints} QXP。`, 'success');
    else if (result.status === 'already_awarded') showQuestionResult(`此參加者在此合成時段的提問先前已入帳（${result.awardedPoints} QXP），這次未重複加分。`, 'info');
    else showQuestionResult('此參加者在此合成時段已有提問紀錄，這次未加分。', 'info');
  } catch {
    if (!isCurrent()) return;
    showQuestionResult('無法連線至提問計分服務，登錄結果尚未確認。恢復連線後可再次送出；伺服器會避免同一時段重複加分。', 'error');
  } finally {
    // Only the owning operation may release the lock; orphaned operations were already released by clearToken().
    if (operationId === questionOperation && questionInFlight) {
      questionInFlight = false;
      if (questionButton) questionButton.textContent = '登錄提問';
      setBusy(false);
      updateScanControls();
    }
  }
}

function setAuthenticated(authenticated: boolean) {
  nfcPrompt.hidden = authenticated;
  toolsPanel.hidden = !authenticated;
  if (authenticated) void loadTasks({ authInit: true });
  else {
    stopCamera();
    setBusy(false);
  }
}

function parseTasks(value: unknown): WorkerTask[] | null {
  if (!value || typeof value !== 'object' || !Array.isArray((value as { tasks?: unknown }).tasks)) return null;
  const tasks = (value as { tasks: unknown[] }).tasks;
  if (tasks.length === 0) return null;
  const parsed: WorkerTask[] = [];
  for (const item of tasks) {
    if (!item || typeof item !== 'object') return null;
    const task = item as { id?: unknown; title?: unknown; openStatus?: unknown };
    if (typeof task.id !== 'string' || task.id.length === 0 || task.id.length > 128
      || typeof task.title !== 'string' || task.title.length === 0 || task.title.length > 200
      || !['upcoming', 'available', 'closed'].includes(String(task.openStatus))) return null;
    parsed.push({ id: task.id, title: task.title, openStatus: String(task.openStatus) });
  }
  return parsed;
}

function taskStatusLabel(value: string) {
  return value === 'available' ? '開放中' : value === 'upcoming' ? '尚未開放' : '已關閉';
}

async function loadTasks(options: { authInit?: boolean } = {}) {
  // Scan/question writes always block reloads. The general busy guard applies to every caller except the
  // controlled authenticated-init call from setAuthenticated(true).
  if (questionInFlight || scanInFlight || (busy && !options.authInit)) { updateScanControls(); return; }
  const token = readToken();
  const url = endpoint('/api/tasks/overview');
  if (!token || !url) {
    showStatus(url ? '請先登入工作人員帳號。' : '尚未設定安全的本機 API 網址。', 'error');
    return;
  }
  const requestId = ++taskRequestGeneration;
  const isStale = () => requestId !== taskRequestGeneration || readToken() !== token;
  pendingTaskRequests += 1;
  updateScanControls();
  taskSelect.disabled = true;
  taskSelect.replaceChildren(new Option('正在載入任務…', ''));
  try {
    const response = await fetch(url, { method: 'GET', cache: 'no-store', credentials: 'omit', redirect: 'error', headers: { Accept: 'application/json', Authorization: `Bearer ${token}` } });
    if (isStale()) return;
    if (response.status === 401) {
      clearToken();
      setAuthenticated(false);
      showStatus('登入已失效，請重新登入。', 'error');
      return;
    }
    if (response.status === 403) {
      taskSelect.replaceChildren(new Option('目前帳號無權讀取任務', ''));
      showStatus('此帳號沒有讀取任務目錄的權限。', 'error');
      return;
    }
    if (response.status === 503) {
      taskSelect.replaceChildren(new Option('任務目錄尚未備妥', ''));
      showStatus('任務目錄尚未備妥，請稍後重新載入。', 'error');
      return;
    }
    if (!response.ok) throw new Error('任務目錄目前無法載入。');
    const body: unknown = await response.json();
    if (isStale()) return;
    const tasks = parseTasks(body);
    if (!tasks) throw new Error('伺服器回傳的任務目錄格式不正確。');
    taskSelect.replaceChildren(new Option('選擇任務…', ''));
    for (const task of tasks) {
      const option = new Option(`${task.title} · ${taskStatusLabel(task.openStatus)}`, task.id);
      option.disabled = task.openStatus !== 'available';
      taskSelect.add(option);
    }
    showStatus('任務目錄已載入；工作人員權限會在送出計分時由伺服器確認。');
    updateScanControls();
  } catch (error) {
    if (!isStale()) {
      taskSelect.replaceChildren(new Option('無法載入任務', ''));
      showStatus(error instanceof Error ? error.message : '目前無法連線至任務服務。', 'error');
    }
  } finally {
    pendingTaskRequests = Math.max(0, pendingTaskRequests - 1);
    if (requestId === taskRequestGeneration) taskSelect.disabled = busy || taskSelect.options.length < 2;
    updateScanControls();
  }
}

function updateScanControls() {
  submitButton.disabled = busy || scanInFlight || pendingTaskRequests > 0 || !readToken() || !taskSelect.value || !participantInput.value.trim();
  updateQuestionControls();
}

function scanErrorMessage(statusCode: number) {
  switch (statusCode) {
    case 401: return '登入已失效，請重新登入。';
    case 403: return '此登入帳號沒有工作人員計分權限。';
    case 404: return '此任務目前無法計分，請重新載入任務目錄。';
    case 409: return '此任務已達計分上限。';
    case 422: return '參加者 QR 文字無效，或帳號目前無法參與計分。';
    case 423: return '目前不在此任務的計分時段。';
    case 503: return '計分服務暫時無法使用。';
    default: return '目前無法完成計分，請稍後再試。';
  }
}

async function submitScan(form: HTMLFormElement) {
  if (busy || scanInFlight || questionInFlight || pendingTaskRequests > 0) { updateScanControls(); return; }
  if (!form.reportValidity()) return;
  const token = readToken();
  const url = endpoint('/api/worker/scan');
  if (!token || !url) { showScanResult('登入已失效或 API 尚未設定，請重新登入。', 'error'); return; }
  const formData = new FormData(form);
  const payload = {
    participantCode: String(formData.get('participantCode') ?? '').trim(),
    taskId: String(formData.get('taskId') ?? ''),
    stage: String(formData.get('stage') ?? ''),
  };
  const operationId = ++scanOperation;
  const sessionId = sessionGeneration;
  const isCurrent = () => operationId === scanOperation && sessionId === sessionGeneration && readToken() === token;
  scanInFlight = true;
  setBusy(true);
  showScanResult('正在送出，請稍候…');
  try {
    const response = await fetch(url, {
      method: 'POST', cache: 'no-store', credentials: 'omit', redirect: 'error',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
      body: JSON.stringify(payload),
    });
    if (!isCurrent()) return;
    if (!response.ok) {
      if (response.status === 401) { clearToken(); setAuthenticated(false); }
      showScanResult(scanErrorMessage(response.status), 'error');
      return;
    }
    let result: unknown;
    try { result = await response.json(); } catch { result = null; }
    if (!isCurrent()) return;
    if (!result || typeof result !== 'object') { showScanResult('計分服務回應格式不正確，請重新載入任務後確認。', 'error'); return; }
    const scan = result as { status?: unknown; taskId?: unknown; stage?: unknown; awardedPoints?: unknown };
    if (!['awarded', 'already_awarded'].includes(String(scan.status)) || typeof scan.taskId !== 'string'
      || !['first', 'complete'].includes(String(scan.stage)) || typeof scan.awardedPoints !== 'number'
      || !Number.isSafeInteger(scan.awardedPoints) || scan.awardedPoints < 0) {
      showScanResult('計分服務回應格式不正確，請重新載入任務後確認。', 'error');
      return;
    }
    if (scan.status === 'already_awarded') showScanResult('此階段先前已計分，這次沒有再次加分。', 'info');
    else showScanResult(`計分完成：${scan.awardedPoints} QXP。參加者可在地圖頁重新整理任務進度。`, 'success');
    participantInput.value = '';
    participantInput.focus();
  } catch {
    if (!isCurrent()) return;
    showScanResult('目前無法連線至計分服務；請確認服務狀態後再重試。', 'error');
  } finally {
    // Only the owning operation may release the lock; orphaned scans were already released by clearToken().
    if (operationId === scanOperation && scanInFlight) {
      scanInFlight = false;
      setBusy(false);
      updateScanControls();
    }
  }
}

async function logout() {
  if (busy) return;
  const token = readToken();
  const url = endpoint('/api/auth/logout');
  // If another path (e.g. task 401) ends this session while the request is pending, this logout must not touch the next session.
  const sessionId = sessionGeneration;
  const isCurrent = () => sessionId === sessionGeneration && readToken() === token;
  setBusy(true);
  try {
    if (token && url) await fetch(url, { method: 'POST', cache: 'no-store', credentials: 'omit', redirect: 'error', headers: { Accept: 'application/json', 'Content-Type': 'application/json', Authorization: `Bearer ${token}` }, body: '{}' });
  } catch {
    if (isCurrent()) showStatus('無法確認伺服器登出；此分頁仍會清除登入資料。', 'error');
  } finally {
    // Orphaned logouts skip all cleanup; the session-ending path already cleared the token and released busy.
    if (isCurrent()) {
      clearToken();
      setAuthenticated(false);
      showScanResult('');
      showQuestionResult('');
      showStatus('已登出此分頁。');
      setBusy(false);
    }
  }
}

function stopCamera(message = '') {
  cameraOperation += 1;
  cameraStart.disabled = false;
  if (cameraFrame) cancelAnimationFrame(cameraFrame);
  cameraFrame = 0;
  detectionPending = false;
  cameraStream?.getTracks().forEach((track) => track.stop());
  cameraStream = null;
  barcodeDetector = null;
  video.srcObject = null;
  video.hidden = true;
  cameraStopButton.hidden = true;
  cameraStart.hidden = false;
  cameraStatus.textContent = message;
}

async function detectFrame() {
  if (!barcodeDetector || !cameraStream || video.readyState < HTMLMediaElement.HAVE_CURRENT_DATA || detectionPending) {
    if (cameraStream) cameraFrame = requestAnimationFrame(() => { void detectFrame(); });
    return;
  }
  const operationId = cameraOperation;
  const sessionId = sessionGeneration;
  const isCurrent = () => operationId === cameraOperation && sessionId === sessionGeneration && !!readToken();
  detectionPending = true;
  try {
    const hits = await barcodeDetector.detect(video);
    // A camera stop, logout or session switch while detect() was pending discards this result.
    if (!isCurrent()) return;
    const value = hits.find((hit) => typeof hit.rawValue === 'string' && hit.rawValue.trim())?.rawValue;
    if (typeof value === 'string') {
      participantInput.value = value.trim();
      updateScanControls();
      stopCamera('已讀取 QR 文字，請確認任務與階段後送出。');
      participantInput.focus();
      return;
    }
  } catch {
    if (isCurrent()) stopCamera('QR 偵測中斷；可重新啟動相機或改用手動貼上。');
    return;
  } finally {
    // Orphaned detections must not release a newer camera's pending flag.
    if (operationId === cameraOperation) detectionPending = false;
  }
  if (isCurrent() && cameraStream) cameraFrame = requestAnimationFrame(() => { void detectFrame(); });
}

async function startCamera() {
  const detectorCtor = (window as unknown as { BarcodeDetector?: BarcodeDetectorConstructor }).BarcodeDetector;
  if (!detectorCtor) { cameraStatus.textContent = '此瀏覽器尚未支援內建 QR 偵測，請使用下方手動貼上欄位。'; return; }
  if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) { cameraStatus.textContent = '此頁面無法安全存取相機，請改用手動貼上 QR 文字。'; return; }
  // Function-level guard: only an authenticated, idle camera may start.
  if (!readToken() || toolsPanel.hidden || cameraStream || cameraStart.disabled) return;
  const operationId = ++cameraOperation;
  const sessionId = sessionGeneration;
  const token = readToken();
  const isCurrent = () => operationId === cameraOperation && sessionId === sessionGeneration && readToken() === token;
  cameraStart.disabled = true;
  cameraStatus.textContent = '正在啟動相機…';
  let stream: MediaStream | null = null;
  try {
    stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: { ideal: 'environment' } }, audio: false });
    if (!isCurrent()) { stream.getTracks().forEach((track) => track.stop()); return; }
    cameraStream = stream;
    barcodeDetector = new detectorCtor({ formats: ['qr_code'] });
    video.srcObject = stream;
    video.hidden = false;
    await video.play();
    if (!isCurrent()) {
      // stopCamera() already ran for this operation; make sure this stream's tracks are released too.
      stream.getTracks().forEach((track) => track.stop());
      return;
    }
    cameraStart.hidden = true;
    cameraStopButton.hidden = false;
    cameraStatus.textContent = '將參加者 QR 放入畫面中央。';
    cameraFrame = requestAnimationFrame(() => { void detectFrame(); });
  } catch {
    if (isCurrent()) stopCamera('無法啟動相機，請檢查瀏覽器權限，或手動貼上 QR 文字。');
    else stream?.getTracks().forEach((track) => track.stop());
  } finally {
    if (operationId === cameraOperation) cameraStart.disabled = false;
  }
}

const demoMode = import.meta.env.PUBLIC_DEMO_MODE === '1' && (
  (localHosts.has(host) && (() => {
    try { return localHosts.has(new URL(API_BASE_URL).hostname); } catch { return false; }
  })())
  || (import.meta.env.PUBLIC_DEMO_REMOTE === '1' && CONFIGURED_API_BASE === 'same-origin')
);
demoNote.hidden = !demoMode;
questionEnabled = demoMode && questionPanel !== null && questionButton !== null && questionResult !== null;
if (questionEnabled) {
  questionPanel!.hidden = false;
  questionButton!.addEventListener('click', () => { void submitQuestion(); });
} else {
  questionPanel?.remove();
}
updateQuestionControls();
if (!endpoint('/api/tasks/overview')) showStatus('API 網址尚未設定；本頁僅能在設定 loopback 沙盒 API 後使用。', 'error');

scanForm.addEventListener('submit', (event) => { event.preventDefault(); void submitScan(scanForm); });
scanForm.addEventListener('input', updateScanControls);
scanForm.addEventListener('change', updateScanControls);
document.querySelector<HTMLButtonElement>('[data-worker-logout]')!.addEventListener('click', () => { void logout(); });
taskRefreshButton?.addEventListener('click', () => { if (!busy && !questionInFlight && !scanInFlight) void loadTasks(); });
cameraStart.addEventListener('click', () => { void startCamera(); });
cameraStopButton.addEventListener('click', () => stopCamera('相機已停止。'));
document.addEventListener('visibilitychange', () => { if (document.hidden && cameraStream) stopCamera('離開此分頁時已停止相機。'); });
window.addEventListener('beforeunload', () => stopCamera());

if (readToken()) {
  setAuthenticated(true);
  showStatus('正在確認登入狀態並載入任務目錄…');
} else {
  setAuthenticated(false);
  setBusy(false);
}
