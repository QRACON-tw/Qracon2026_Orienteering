const configured = (import.meta.env.PUBLIC_API_BASE_URL ?? '').trim();
export const base = import.meta.env.BASE_URL.replace(/\/?$/, '/');

// Staff phones keep their session in localStorage too: tapping a card opens a new tab (no sessionStorage),
// and that tab must still know it is a staff phone instead of signing in as the card's owner.
export const STAFF_SESSION_KEY = 'qracon.staff.session';
export function readToken(key = 'qracon.session') {
  try {
    const value = sessionStorage.getItem(key)?.trim() ?? '';
    if (value || key !== 'qracon.session') return value;
    const staff = localStorage.getItem(STAFF_SESSION_KEY)?.trim() ?? '';
    if (staff) sessionStorage.setItem(key, staff);
    return staff;
  } catch { return ''; }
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
