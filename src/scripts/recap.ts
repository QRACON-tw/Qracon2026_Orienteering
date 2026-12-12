// 會後成果回顧: the card holder's conference record (nickname only) and the reflection learning report (PDF).
import { base, readToken, request } from './checkin-api';
import { quantumGuide } from '../data/quantum-guide';

type Recap = { nickname: string; avatar: string; qxp: number; level: string; tickets: number; crew: boolean; sessions: { name: string; quizCorrect?: number; reflection: boolean; notes: boolean }[]; games: string[]; posters: string[]; reflections: number; reflectionChars: number; wins: string[]; signups: string[] };
const $ = <T extends HTMLElement>(s: string) => document.querySelector<T>(s)!;
const status = $('[data-status]');
const token = readToken();
const AVATARS = new Set(['quantum-scout', 'starlight-guide', 'orbit-explorer', 'compass-keeper', 'island-guardian', 'nebula-observer']);
const posterTitle = new Map<string, string>();
for (const part of quantumGuide) for (const [id, title] of part.topics) posterTitle.set(id, title);
const li = (text: string, cls = '') => { const el = document.createElement('li'); el.textContent = text; if (cls) el.className = cls; return el; };

async function load() {
  if (!token) { status.textContent = '請掃描你的 QR 卡登入，開啟年會紀錄。'; return; }
  const r = await request('/api/me/recap', token).catch(() => null);
  if (!r?.ok) {
    const { error } = await r?.json().catch(() => ({})) ?? {};
    status.textContent = error === 'post_event_feature_closed' ? '年會成果回顧尚未開放。' : '暫時無法讀取年會紀錄，請稍後再試。';
    return;
  }
  const d = await r.json() as Recap;
  $<HTMLImageElement>('[data-avatar]').src = `${base}avatars/${AVATARS.has(d.avatar) ? d.avatar : 'quantum-scout'}.webp`;
  $('[data-nickname]').textContent = d.nickname;
  $('[data-level]').textContent = `探索等級 ${d.level}`;
  $('[data-crew]').hidden = !d.crew;
  $('[data-qxp]').textContent = d.qxp.toLocaleString('zh-TW');
  $('[data-tickets]').textContent = d.crew ? '—' : String(d.tickets);
  $('[data-session-count]').textContent = String(d.sessions.length);
  $('[data-poster-count]').textContent = `${d.posters.length}/15`;
  $('[data-sessions]').replaceChildren(...(d.sessions.length ? d.sessions.map((s) => {
    const item = li(s.name);
    const tags = [s.quizCorrect !== undefined && s.quizCorrect !== null ? `問答答對 ${s.quizCorrect} 題` : '', s.notes ? '共編筆記' : '', s.reflection ? '心得' : ''].filter(Boolean);
    if (tags.length) { const small = document.createElement('small'); small.textContent = tags.join('・'); item.append(small); }
    return item;
  }) : [li('沒有議程簽到紀錄', 'rc-empty')]));
  const games = [...d.games, ...d.signups, ...d.wins.map((w) => `抽中：${w}`)];
  $('[data-games]').replaceChildren(...(games.length ? games.map((g) => li(g)) : [li('沒有遊戲或活動紀錄', 'rc-empty')]));
  $('[data-posters]').replaceChildren(...(d.posters.length ? d.posters.map((p) => li(posterTitle.get(p) ?? `海報 ${p}`)) : [li('沒有收集海報', 'rc-empty')]));
  $('[data-reflection-summary]').textContent = d.reflections ? `你在 ${d.reflections} 場議程留下心得，共 ${d.reflectionChars.toLocaleString('zh-TW')} 字。下載後可以保存或分享你的學習報告。` : '你還沒有寫心得，學習報告會只有參與紀錄。';
  status.textContent = '';
  $('[data-recap]').hidden = false;
}

$<HTMLButtonElement>('[data-export]').addEventListener('click', async (event) => {
  const button = event.currentTarget as HTMLButtonElement;
  const out = $('[data-export-status]');
  button.disabled = true;
  out.textContent = '產生報告中…';
  try {
    const r = await request('/api/me/reflections/export.pdf', token);
    if (!r.ok) throw new Error('pdf');
    const url = URL.createObjectURL(await r.blob());
    const a = Object.assign(document.createElement('a'), { href: url, download: 'QRACON2026-學習報告.pdf' });
    document.body.append(a); a.click(); a.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 10_000);
    out.textContent = '已下載。';
  } catch {
    out.textContent = '無法產生報告，請稍後再試。';
  } finally {
    button.disabled = false;
  }
});
void load();
