// In-site notifications (a popup while the page is open) and Web Push (reaches the phone when it is closed).
// Waitlist promotions, the workshop reminder and staff messages arrive here. Push needs the person to allow
// notifications once; iPhones only support it after the site is added to the Home Screen.
import { base, readToken, request } from './checkin-api';

type Item = { id: number; kind: string; title: string; body: string; createdAt: string; read: boolean };

const esc = (value: string) => value.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]!));
const when = new Intl.DateTimeFormat('zh-TW', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: 'Asia/Taipei' });

async function load(markAllRead = false): Promise<{ unread: number; items: Item[] } | null> {
  const token = readToken();
  if (!token) return null;
  try {
    const response = await request('/api/me/notifications', token, markAllRead ? { all: true } : undefined);
    return response.ok ? await response.json() : null;
  } catch { return null; }
}

// --- popup while the page is open ---
let popupBusy = false;
async function poll() {
  if (popupBusy || document.hidden || document.querySelector('.notice-popup, .nickname-gate, .lottery-win')) return;
  const data = await load();
  const fresh = data?.items.filter((item) => !item.read).reverse() ?? [];
  if (!fresh.length) return;
  popupBusy = true;
  const overlay = document.createElement('div');
  overlay.className = 'notice-popup';
  overlay.setAttribute('role', 'alertdialog');
  overlay.setAttribute('aria-labelledby', 'notify-popup-title');
  overlay.innerHTML = `<div class="notice-popup-card"><p class="eyebrow">NOTIFICATION / 通知${fresh.length > 1 ? `（${fresh.length} 則）` : ''}</p><div class="notice-popup-list">${fresh.map((item, i) => `<article><h2${i === 0 ? ' id="notify-popup-title"' : ''}>${esc(item.title)}</h2><p>${esc(item.body).replace(/\n/g, '<br>')}</p></article>`).join('')}</div><button type="button">我知道了</button></div>`;
  overlay.querySelector('button')!.addEventListener('click', () => {
    overlay.remove();
    popupBusy = false;
    void load(true);
  });
  document.body.append(overlay);
  navigator.vibrate?.([150, 80, 150]);
}

// --- Web Push ---
const swUrl = `${base}sw.js`;
const standalone = () => window.matchMedia('(display-mode: standalone)').matches || (navigator as unknown as { standalone?: boolean }).standalone === true;
const isIos = () => /iPad|iPhone|iPod/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);

export type PushState = 'unsupported' | 'ios-install' | 'denied' | 'off' | 'on';
export async function pushState(): Promise<PushState> {
  if (isIos() && !standalone()) return 'ios-install';
  if (!('serviceWorker' in navigator) || !('PushManager' in window) || !('Notification' in window)) return 'unsupported';
  if (Notification.permission === 'denied') return 'denied';
  if (Notification.permission !== 'granted') return 'off';
  try {
    const registration = await navigator.serviceWorker.getRegistration(swUrl);
    return (await registration?.pushManager.getSubscription()) ? 'on' : 'off';
  } catch { return 'off'; }
}

function keyBytes(text: string) {
  const padded = (text + '='.repeat((4 - (text.length % 4)) % 4)).replace(/-/g, '+').replace(/_/g, '/');
  return Uint8Array.from(atob(padded), (c) => c.charCodeAt(0));
}

async function send(subscription: PushSubscription, remove = false) {
  const json = subscription.toJSON();
  const response = await request('/api/me/push', readToken(), { endpoint: subscription.endpoint, keys: json.keys ?? {}, remove });
  return response.ok;
}

export async function enablePush(): Promise<PushState> {
  const permission = await Notification.requestPermission();
  if (permission !== 'granted') return permission === 'denied' ? 'denied' : 'off';
  const keyResponse = await request('/api/push/key');
  const { key } = await keyResponse.json() as { key: string };
  const registration = await navigator.serviceWorker.register(swUrl, { scope: base });
  await navigator.serviceWorker.ready;
  const subscription = (await registration.pushManager.getSubscription())
    ?? await registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(key) });
  if (!(await send(subscription))) throw new Error('subscribe');
  return 'on';
}

export async function disablePush(): Promise<PushState> {
  const registration = await navigator.serviceWorker.getRegistration(swUrl);
  const subscription = await registration?.pushManager.getSubscription();
  if (subscription) { await send(subscription, true).catch(() => false); await subscription.unsubscribe(); }
  return 'off';
}

// A device already subscribed re-binds to whoever is signed in now (one phone, one account at a time).
async function resync() {
  if ((await pushState()) !== 'on' || !readToken()) return;
  const registration = await navigator.serviceWorker.getRegistration(swUrl);
  const subscription = await registration?.pushManager.getSubscription();
  if (subscription) await send(subscription).catch(() => false);
}

const STATE_COPY: Record<PushState, { text: string; button?: string }> = {
  unsupported: { text: '這個瀏覽器不支援手機推播，仍會在打開遊戲時看到站內通知。建議改用 Chrome（Android）或 Safari（iPhone）。' },
  'ios-install': { text: 'iPhone 的限制：網頁沒辦法自己加到主畫面，要手動做一次才能收通知。\n1. 用 Safari 打開，點下方的「分享」圖示（方框加向上箭頭）\n2. 往下滑，點「加入主畫面」，再點「加入」\n3. 回到主畫面，點新出現的 QRACON 圖示打開遊戲，再按一次「開啟通知」' },
  denied: { text: '通知被瀏覽器封鎖了。請到手機「設定」→ 該瀏覽器或網站 → 通知，改成「允許」，再回來重新整理。' },
  off: { text: '開啟後，候補遞補、工作坊開始前提醒與大會通知會直接出現在手機上，不用一直開著遊戲。', button: '開啟推播通知' },
  on: { text: '✓ 已開啟。這支手機會收到候補遞補、活動提醒與大會通知。', button: '關閉推播' },
};

export async function mountNotificationBox(root: ParentNode) {
  const panel = root.querySelector<HTMLElement>('.profile-panel');
  if (!panel || panel.querySelector('[data-notify-box]')) return;
  const box = document.createElement('section');
  box.className = 'notify-box';
  box.dataset.notifyBox = '';
  box.innerHTML = '<h4>通知</h4><p class="notify-state" role="status"></p><button type="button" class="notify-toggle" hidden></button><ul class="notify-list"></ul>';
  panel.append(box);
  const text = box.querySelector<HTMLElement>('.notify-state')!;
  const toggle = box.querySelector<HTMLButtonElement>('.notify-toggle')!;
  const list = box.querySelector<HTMLElement>('.notify-list')!;
  const render = (state: PushState, note = '') => {
    const copy = STATE_COPY[state];
    text.textContent = note || copy.text;
    toggle.hidden = !copy.button;
    toggle.textContent = copy.button ?? '';
    toggle.disabled = false;
    toggle.dataset.state = state;
  };
  render(await pushState());
  toggle.addEventListener('click', async () => {
    toggle.disabled = true;
    try {
      render(toggle.dataset.state === 'on' ? await disablePush() : await enablePush());
    } catch { render(await pushState(), '開啟失敗，請確認網路後再試一次。'); }
  });
  const data = await load();
  list.replaceChildren(...(data?.items.slice(0, 8) ?? []).map((item) => {
    const li = document.createElement('li');
    li.innerHTML = '<strong></strong><span></span><time></time>';
    li.children[0].textContent = item.title;
    li.children[1].textContent = item.body;
    li.children[2].textContent = when.format(new Date(item.createdAt));
    return li;
  }));
}

// First visit: walk the person straight into allowing notifications (the browser asks only after a tap, so this
// card carries the button). Shown once per device unless forced (the tour's last step forces it).
const OFFERED_KEY = 'qracon.notify.offered';
const TOUR_DONE_KEY = 'qracon.tour.done';
let offering = false;
// Called straight from the tour's last tap: the permission prompt must start inside that tap, so no awaiting first.
export function enableFromTap() {
  if (!readToken()) return;
  if ((isIos() && !standalone()) || !('Notification' in window) || Notification.permission !== 'default') { void offerPush(true); return; }
  void enablePush().then((state) => {
    if (state === 'on') void import('./achievement').then(({ showAchievement }) => showAchievement({ title: '通知已開啟', body: '這支手機之後會收到工作坊候補遞補、活動提醒和大會公告。', badge: '✓' }));
    else void offerPush(true);
  }).catch(() => void offerPush(true));
}
export async function offerPush(force = false) {
  if (offering || !readToken()) return;
  try { if (!force && localStorage.getItem(OFFERED_KEY) === '1') return; } catch { /* offer anyway */ }
  const state = await pushState();
  if (state === 'on' || state === 'unsupported' || (state === 'denied' && !force)) return;
  offering = true;
  try { localStorage.setItem(OFFERED_KEY, '1'); } catch { /* ignore */ }
  const overlay = document.createElement('div');
  overlay.className = 'notice-popup notify-offer';
  overlay.setAttribute('role', 'alertdialog');
  overlay.setAttribute('aria-labelledby', 'notify-offer-title');
  const copy = state === 'off'
    ? '工作坊候補遞補、活動開始前的提醒和大會公告，都會直接跳到手機上，不用一直開著遊戲。按下「開啟通知」後，請在跳出的視窗選「允許」。'
    : STATE_COPY[state].text;
  overlay.innerHTML = `<div class="notice-popup-card"><p class="eyebrow">NOTIFICATION / 通知</p><div class="notice-popup-list"><article><h2 id="notify-offer-title">開啟通知，才不會錯過重要消息</h2><p class="notify-offer-text"></p></article></div><div class="notify-offer-actions"><button type="button" class="notify-offer-later">稍後再說</button>${state === 'off' ? '<button type="button" class="notify-offer-go">開啟通知</button>' : ''}</div></div>`;
  const text = overlay.querySelector<HTMLElement>('.notify-offer-text')!;
  text.textContent = copy;
  const finish = () => { overlay.remove(); offering = false; };
  overlay.querySelector('.notify-offer-later')!.addEventListener('click', finish);
  overlay.querySelector<HTMLButtonElement>('.notify-offer-go')?.addEventListener('click', async (event) => {
    const button = event.currentTarget as HTMLButtonElement;
    button.disabled = true;
    try {
      const next = await enablePush();
      text.textContent = next === 'on' ? '✓ 已開啟。這支手機之後會收到候補遞補、活動提醒與大會通知。' : STATE_COPY[next].text;
    } catch { text.textContent = '開啟失敗，請稍後到「個人檔案」最下方的「通知」再試一次。'; }
    button.hidden = true;
    (overlay.querySelector('.notify-offer-later') as HTMLElement).textContent = '完成';
  });
  document.body.append(overlay);
}
function autoOffer() {
  const busy = () => document.hidden || document.querySelector('.tour, .notice-popup, .nickname-gate, .lottery-win') || document.querySelector('dialog[open]');
  let tries = 0;
  const timer = window.setInterval(() => {
    if (++tries > 90) { window.clearInterval(timer); return; }
    try { if (localStorage.getItem(OFFERED_KEY) === '1') { window.clearInterval(timer); return; } } catch { /* keep trying */ }
    if (!readToken() || busy()) return;
    let tourDone = true;
    try { tourDone = localStorage.getItem(TOUR_DONE_KEY) === '1'; } catch { /* treat as done */ }
    if (!tourDone) return;
    window.clearInterval(timer);
    void offerPush(false);
  }, 4000);
}

export function initNotifications() {
  autoOffer();
  window.setTimeout(() => void poll(), 3000);
  window.setInterval(() => void poll(), 20_000);
  window.setTimeout(() => void resync(), 5000);
}
