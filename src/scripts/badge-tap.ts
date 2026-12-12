// Tapping an NFC lanyard opens /b/<token>. Decided 2026-11-30:
// - nobody signed in, or an attendee signed in → sign in as the card's owner and go to the map;
// - staff signed in → keep the staff session and show a notice (2026-12-07: registering only inside 登錄參與).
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
        const { role, crew } = await session.json();
        // Decided 2026-12-07 (option B): a staff phone never registers participation from a system NFC tap and
        // never silently signs in as the card owner. Registering only happens inside 登錄參與 (Web NFC in-page).
        if (role === 'worker' || role === 'admin' || crew === true) {
          sessionStorage.setItem('qracon.worker.session', staffToken);
          showStaffDeviceNotice();
          return true;
        }
      }
    }
    // A staff phone whose session expired must never silently become the card owner.
    if (isStaffDevice()) {
      try { localStorage.removeItem(STAFF_SESSION_KEY); sessionStorage.removeItem('qracon.session'); } catch { /* ignore */ }
      // Expired after 5 days: the holder's own staff card goes back to the password page.
      const own = await request('/api/auth/staff-card', '', { card: badge, probe: true }).catch(() => null);
      if (own?.ok) { location.replace(`${base}admin/?card=${badge}`); return true; }
      location.replace(`${base}?staff-expired=1`);
      return true;
    }
    const response = await request('/api/auth/badge-login', '', { token: badge });
    if (response.status === 401) { showUnboundCard(); return true; }
    // Crew/admin card (2026-12-09): the first sign-in on each device needs the password; the session then lasts 5 days.
    if (response.status === 409) { location.replace(`${base}admin/?card=${badge}`); return true; }
    if (!response.ok) return false;
    const { token } = await response.json();
    sessionStorage.setItem('qracon.session', token);
    location.replace(base);
    return true;
  } catch {
    return false;
  }
}

// A staff phone tapped someone's card outside 登錄參與: keep the staff session and point to the right place.
function showStaffDeviceNotice() {
  document.title = '工作人員手機｜QRACON 2026';
  const main = document.querySelector('main') ?? document.body;
  main.innerHTML = `<section class="unbound-card"><p class="eyebrow">QRACON 2026</p><h1>這支手機已登入工作人員</h1><p>掃描卡片不會切換帳號，也不會登錄參與。要幫參加者登錄，請先進入「登錄參與」選擇項目，再於頁面內掃描 QR Code。</p><a class="auth-submit" href="${base}worker/participate/">前往登錄參與</a><p><a href="${base}">回到量子冒險地圖</a></p></section>`;
}

// A card that is not (or no longer) bound to anyone: tell the holder where to go instead of the old recap page.
function showUnboundCard() {
  document.title = 'QR 卡尚未啟用｜QRACON 2026';
  const main = document.querySelector('main') ?? document.body;
  main.innerHTML = `<section class="unbound-card"><p class="eyebrow">QRACON 2026</p><h1>這張 QR 卡還沒有啟用</h1><p>QR 卡要在報到處綁定後才能使用。請帶著 QR 卡和 KKTIX 票券 QR Code 到報到處，由工作人員幫你綁定。</p><a class="auth-submit" href="${base}">前往量子冒險地圖</a></section>`;
}
