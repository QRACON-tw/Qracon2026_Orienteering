const configured = (import.meta.env.PUBLIC_API_BASE_URL ?? '').trim();
export const base = import.meta.env.BASE_URL.replace(/\/?$/, '/');

// Staff phones keep their session in localStorage too: tapping a card opens a new tab (no sessionStorage),
// and that tab must still know it is a staff phone instead of signing in as the card's owner.
export const STAFF_SESSION_KEY = 'qracon.staff.session';
// Attendee sign-in is also kept in localStorage: sessionStorage dies with the tab, and phones often discard the
// tab (switching to the camera or LINE, an in-app browser reopening, Add-to-Home-Screen) which looked like being
// signed out right after signing in. The server session lasts 12 hours, so the saved copy is dropped after that.
export const ATTENDEE_SESSION_KEY = 'qracon.attendee.session';
const ATTENDEE_SESSION_MS = 12 * 60 * 60 * 1000;
export function saveSession(token: string) {
  try { sessionStorage.setItem('qracon.session', token); } catch { /* fall back to the saved copy */ }
  try { localStorage.setItem(ATTENDEE_SESSION_KEY, JSON.stringify({ token, at: Date.now() })); } catch { /* private mode */ }
}
export function readSavedSession() {
  try {
    const saved = JSON.parse(localStorage.getItem(ATTENDEE_SESSION_KEY) ?? 'null') as { token?: string; at?: number } | null;
    if (saved?.token && typeof saved.at === 'number' && Date.now() - saved.at < ATTENDEE_SESSION_MS) return saved.token;
    if (saved) localStorage.removeItem(ATTENDEE_SESSION_KEY);
  } catch { /* ignore */ }
  return '';
}
export function clearSession() {
  try { sessionStorage.removeItem('qracon.session'); } catch { /* ignore */ }
  try { localStorage.removeItem(ATTENDEE_SESSION_KEY); } catch { /* ignore */ }
}
export function readToken(key = 'qracon.session') {
  try {
    const value = sessionStorage.getItem(key)?.trim() ?? '';
    if (value || key !== 'qracon.session') return value;
    const staff = localStorage.getItem(STAFF_SESSION_KEY)?.trim() ?? '';
    const restored = staff || readSavedSession();
    if (restored) sessionStorage.setItem(key, restored);
    return restored;
  } catch { return readSavedSession(); }
}
export function isStaffDevice() {
  try { return Boolean(localStorage.getItem(STAFF_SESSION_KEY)); } catch { return false; }
}

export async function request(path: string, token = '', body?: object, method?: string) {
  const origin = new URL(configured === 'same-origin' ? location.origin : configured);
  const loopback = ['localhost', '127.0.0.1', '[::1]'].includes(origin.hostname);
  if (origin.protocol !== 'https:' && !(origin.protocol === 'http:' && loopback)) throw new Error('API origin');
  const headers = new Headers({ Accept: 'application/json' });
  if (token) headers.set('Authorization', `Bearer ${token}`);
  if (body) headers.set('Content-Type', 'application/json');
  return fetch(new URL(path, origin.origin), {
    method: method ?? (body ? 'POST' : 'GET'), headers, credentials: 'omit', redirect: 'error',
    cache: 'no-store', body: body ? JSON.stringify(body) : undefined,
  });
}
