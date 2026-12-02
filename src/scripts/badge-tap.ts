// Tapping an NFC lanyard opens /b/<token>. Decided 2026-11-30:
// - nobody signed in, or an attendee signed in → sign in as the card's owner and go to the map;
// - staff signed in → keep the staff session and open 登錄參與 with this card already read.
// If the card cannot sign anyone in (not an attendee card), fall back to the public badge page.
import { STAFF_SESSION_KEY, base, isStaffDevice, readToken, request } from './checkin-api';

const TOKEN_PATTERN = /^[0-9A-HJKMNP-TV-Z]{10}$/;

export async function handleBadgeTap(): Promise<boolean> {
  const prefix = `${base}b/`;
  if (!location.pathname.startsWith(prefix)) return false;
  // Cards carry …/b/?c=<serial> (works under any static host); older cards …/b/<serial> still work.
  const badge = new URLSearchParams(location.search).get('c') ?? location.pathname.slice(prefix.length).replace(/\/$/, '');
  if (!TOKEN_PATTERN.test(badge)) return false;
  try {
    // After the event (admin switch 會後成果回顧), a tap opens the card holder's full record instead.
    const status = await request('/api/post-event/status', '').catch(() => null);
    if (status?.ok && (await status.json()).enabled) {
      const login = await request('/api/auth/badge-login', '', { token: badge });
      if (login.status === 401) { showUnboundCard(); return true; }
      if (login.ok) {
        const { token } = await login.json();
        try { localStorage.removeItem(STAFF_SESSION_KEY); } catch { /* ignore */ }
        sessionStorage.setItem('qracon.session', token);
        location.replace(`${base}recap/`);
        return true;
      }
    }
    // A staff card link opened on a computer or tablet goes to the admin page (password / first-time setup).
    if (Math.min(screen.width, screen.height) >= 600) {
      const probe = await request('/api/auth/staff-card', '', { card: badge, probe: true }).catch(() => null);
      if (probe?.ok) { location.replace(`${base}admin/?card=${badge}`); return true; }
    }
    // A reception bind waiting for a card (iPhone: the tap opens a new tab without the staff tab's session).
    try {
      const pending = JSON.parse(localStorage.getItem('qracon.reception.pending') ?? 'null');
      if (pending && pending.exp > Date.now()) {
        location.replace(`${base}worker/reception/?card=${encodeURIComponent(location.href)}`);
        return true;
      }
    } catch { /* fall through */ }
    const staffToken = readToken('qracon.worker.session') || readToken();
    if (staffToken) {
      const session = await request('/api/auth/session', staffToken);
      if (session.ok) {
        const { role } = await session.json();
        if (role === 'worker' || role === 'admin') {
          sessionStorage.setItem('qracon.worker.session', staffToken);
          location.replace(`${base}worker/participate/?scan=${encodeURIComponent(location.href)}`);
          return true;
        }
      }
    }
    // A staff phone whose session expired must never silently become the card owner.
    if (isStaffDevice()) {
      try { localStorage.removeItem(STAFF_SESSION_KEY); sessionStorage.removeItem('qracon.session'); } catch { /* ignore */ }
      location.replace(`${base}?staff-expired=1`);
      return true;
    }
    const response = await request('/api/auth/badge-login', '', { token: badge });
    if (response.status === 401) { showUnboundCard(); return true; }
    if (!response.ok) return false;
    const { token } = await response.json();
    sessionStorage.setItem('qracon.session', token);
    location.replace(base);
    return true;
  } catch {
    return false;
  }
}

// A card that is not (or no longer) bound to anyone: tell the holder where to go instead of the old recap page.
function showUnboundCard() {
  document.title = '吊牌尚未啟用｜QRACON 2026';
  const main = document.querySelector('main') ?? document.body;
  main.innerHTML = `<section class="unbound-card"><p class="eyebrow">QRACON 2026 / NFC</p><h1>這張吊牌還沒有啟用</h1><p>吊牌要在報到處綁定後才能使用。請帶著吊牌和 KKTIX 票券 QR Code 到報到處，由工作人員幫你綁定。</p><a class="auth-submit" href="${base}">前往量子冒險地圖</a></section>`;
}
