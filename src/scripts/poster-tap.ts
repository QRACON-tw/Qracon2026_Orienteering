// Tapping a poster's NFC tag opens /p/<serial>. A signed-in attendee collects it right away; otherwise the tag
// waits (10 min, localStorage) until they sign in by tapping their lanyard. The map then opens the guide entry.
import { base, readToken, request } from './checkin-api';

export const POSTER_PENDING_KEY = 'qracon.poster.pending';
const SERIAL = /^[0-9A-HJKMNP-TV-Z]{10}$/;

export async function collectPoster(tag: string, token: string) {
  const response = await request('/api/posters/scan', token, { tag });
  if (!response.ok) return null;
  return response.json() as Promise<{ posterId?: string; fragmentId?: number; count?: number; awards?: string[]; first: boolean; points: number }>;
}

// A tag is either a poster (opens its guide entry) or a venue fragment (shows a popup on the map page).
export function posterResultUrl(result: { posterId?: string; fragmentId?: number; count?: number; awards?: string[]; first: boolean; points: number }) {
  if (result.fragmentId) {
    return `${base}?fragment=${result.fragmentId}&count=${result.count ?? 0}&new=${result.first ? 1 : 0}&gain=${result.points}&awards=${(result.awards ?? []).join(',')}`;
  }
  return `${base}?poster=${result.posterId}${result.first ? `&gain=${result.points}` : ''}`;
}

// Venue fragment QR codes are printed as card links (…/b/?c=SERIAL); ask the server whether a serial is one.
export async function isFragmentSerial(serial: string) {
  if (!SERIAL.test(serial)) return false;
  const response = await request(`/api/fragments/check?serial=${serial}`).catch(() => null);
  return Boolean(response?.ok && (await response.json()).fragment);
}

export async function handlePosterTap(): Promise<boolean> {
  const prefix = `${base}p/`;
  const cardPrefix = `${base}b/`;
  let serial = '';
  if (location.pathname.startsWith(prefix)) {
    serial = new URLSearchParams(location.search).get('t') ?? location.pathname.slice(prefix.length).replace(/\/$/, '');
  } else if (location.pathname.startsWith(cardPrefix)) {
    serial = new URLSearchParams(location.search).get('c') ?? location.pathname.slice(cardPrefix.length).replace(/\/$/, '');
    if (!(await isFragmentSerial(serial))) return false;
  } else {
    return false;
  }
  if (!SERIAL.test(serial)) return false;
  const token = readToken();
  let role = '';
  if (token) {
    const session = await request('/api/auth/session', token).catch(() => null);
    if (session?.ok) role = (await session.json()).role;
  }
  if (role === 'attendee' || role === 'worker' || role === 'admin') {
    const result = await collectPoster(serial, token).catch(() => null);
    location.replace(result ? posterResultUrl(result) : `${base}?poster-error=1`);
    return true;
  }
  if (!role) {
    try { localStorage.setItem(POSTER_PENDING_KEY, JSON.stringify({ serial, exp: Date.now() + 10 * 60_000 })); } catch { /* ignore */ }
    location.replace(`${base}?poster-login=1`);
    return true;
  }
  location.replace(base);
  return true;
}
