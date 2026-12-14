// Stage lottery. Before a draw the card shows the ticket ranking; on 抽獎 every ticket gets a number
// (No.0001…), the tickets are shuffled and spun once on a vertical reel that stops on the winner's ticket.
// The server picks the winner (crypto random, tickets × win factor) the moment the button is pressed; the reel
// only reveals it. Space / Enter also draws.
import { base, readToken, request } from './checkin-api';
import { loadEntrants, loadPrizes, prizeImageUrl, type Entrant, type Prize } from './lottery-api';

const $ = <T extends HTMLElement>(s: string) => document.querySelector<T>(s)!;
const root = $('[data-lottery]');
const tabs = $('[data-tabs]');
let single = false;
const rank = $('[data-prize-rank]');
const prizeName = $('[data-prize-name]');
const photo = $('[data-prize-photo]');
const label = $('[data-stage-label]');
const meta = $('[data-stage-meta]');
const board = $('[data-board]');
const windowEl = $('[data-window]');
const strip = $<HTMLOListElement>('[data-strip]');
const result = $('[data-result]');
const actions = $('[data-actions]');
const drawButton = $<HTMLButtonElement>('[data-draw]');
const forfeitButton = $<HTMLButtonElement>('[data-forfeit]');
const nextButton = $<HTMLButtonElement>('[data-next]');
const status = $('[data-status]');

type Ticket = { no: number; name: string; account: string; avatar: string };
const AVATARS = new Set(['quantum-scout', 'starlight-guide', 'orbit-explorer', 'compass-keeper', 'island-guardian', 'nebula-observer']);
const avatarSrc = (id: string) => `${base}avatars/${AVATARS.has(id) ? id : 'quantum-scout'}.webp`;
let prizes: Prize[] = [];
let entrants: Entrant[] = [];
let tickets: Ticket[] = [];
let index = 0;
let lastDrawId = 0;
let rolling = false;

function buildTickets() {
  entrants.sort((a, b) => b.tickets - a.tickets || b.qxp - a.qxp);
  tickets = [];
  for (const e of entrants) for (let i = 0; i < e.tickets; i++) tickets.push({ no: tickets.length + 1, name: e.name, account: e.account, avatar: e.avatar });
}

function mode(state: 'board' | 'reel' | 'result') {
  board.hidden = state !== 'board';
  windowEl.hidden = state !== 'reel';
  result.hidden = state !== 'result';
  label.textContent = state === 'board' ? '抽獎券排行' : state === 'reel' ? '抽獎中' : '得獎者';
  actions.classList.toggle('is-result', state === 'result');
  drawButton.hidden = state === 'result';
  forfeitButton.hidden = nextButton.hidden = state !== 'result';
}

function renderBoard() {
  const rows = entrants.slice(0, 12).map((e, i) => {
    const row = document.createElement('div');
    row.className = 'lottery-board-row';
    row.innerHTML = '<b></b><img alt="" width="40" height="40" /><span></span><em></em>';
    row.children[0].textContent = String(i + 1).padStart(2, '0');
    (row.children[1] as HTMLImageElement).src = avatarSrc(e.avatar);
    row.children[2].textContent = e.name;
    row.children[3].textContent = `${e.tickets} 張`;
    return row;
  });
  board.replaceChildren(...rows);
  meta.textContent = `${entrants.length} 人・${tickets.length} 張`;
}

type WinnerCard = { drawId: number; prize: string; status: string; claimedAt?: string; name: string; avatar: string; ticketType: string; qxp: number; level: string; tickets: number; sessions: string[]; games: string[]; posters: number; quizzes: number };
let claimTimer: number | undefined;
const clock = new Intl.DateTimeFormat('zh-TW', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: 'Asia/Taipei' });
function chips(list: string[], empty: string) {
  return (list.length ? list : [empty]).map((text) => { const li = document.createElement('li'); li.textContent = text; if (!list.length) li.className = 'is-empty'; return li; });
}
function renderCard(c: WinnerCard) {
  $<HTMLImageElement>('[data-w-avatar]').src = avatarSrc(c.avatar);
  $('[data-w-name]').textContent = c.name;
  $('[data-w-level]').textContent = `探索等級 ${c.level}`;
  $('[data-w-type]').textContent = c.ticketType;
  $('[data-w-qxp]').textContent = c.qxp.toLocaleString('zh-TW');
  $('[data-w-tickets]').textContent = `${c.tickets} 張`;
  $('[data-w-posters]').textContent = `${c.posters}／15`;
  $('[data-w-quizzes]').textContent = `${c.quizzes} 場`;
  const rows = chips(c.sessions.slice(0, 8), '尚無簽到紀錄');
  $('[data-w-sessions]').replaceChildren(...rows);
  $('[data-w-games]').replaceChildren(...chips(c.games, '尚無遊戲紀錄'));
  const claim = $('[data-w-claim]');
  claim.classList.toggle('is-claimed', Boolean(c.claimedAt));
  claim.textContent = c.claimedAt ? `✓ 已驗證領獎・${clock.format(new Date(c.claimedAt))}` : '等待領獎：請到台前，由工作人員感應吊牌';
  label.textContent = c.claimedAt ? '領獎完成' : '得獎者';
}
async function showWinner(drawId: number) {
  window.clearInterval(claimTimer);
  label.textContent = '讀取得獎者…';
  const load = async () => {
    const r = await request(`/api/admin/lottery/draws/${drawId}`, readToken()).catch(() => null);
    if (!r?.ok || lastDrawId !== drawId) return;
    const card = await r.json() as WinnerCard;
    renderCard(card);
    mode('result');
    if (card.claimedAt) window.clearInterval(claimTimer);
  };
  await load();
  claimTimer = window.setInterval(() => void load(), 2000);
}

function winnerOf(p: Prize) { return [...p.draws].reverse().find((d) => d.status === 'won'); }

function show(i: number) {
  index = i;
  const p = prizes[i];
  tabs.querySelectorAll('button').forEach((b, k) => b.setAttribute('aria-current', String(k === i)));
  rank.textContent = p ? `PRIZE ${String(i + 1).padStart(2, '0')}` : 'PRIZE';
  prizeName.textContent = p?.name ?? '尚未設定獎品';
  photo.replaceChildren();
  if (p?.hasImage) { const img = new Image(); img.src = prizeImageUrl(p.id); img.alt = p.name; photo.append(img); }
  const win = p && winnerOf(p);
  lastDrawId = win?.id ?? 0;
  window.clearInterval(claimTimer);
  if (win) void showWinner(win.id);
  else { mode('board'); renderBoard(); }
  drawButton.disabled = !p || !tickets.length;
  nextButton.textContent = !single && i < prizes.length - 1 ? '下一項 →' : '完成 →';
}

async function init() {
  if (!readToken()) { status.textContent = '請先在後台以管理員帳號登入，再從後台開啟抽獎畫面。'; drawButton.disabled = true; return; }
  try {
    // Opening the stage page always starts a fresh round: earlier draws are archived on the server and cleared.
    const reset = await request('/api/admin/lottery/reset', readToken(), {});
    if (!reset.ok) throw new Error(String(reset.status));
    [prizes, entrants] = await Promise.all([loadPrizes(), loadEntrants()]);
  } catch {
    status.textContent = '無法讀取抽獎資料，請確認是用管理員帳號登入。';
    drawButton.disabled = true;
    return;
  }
  buildTickets();
  if (!prizes.length) status.textContent = '還沒有獎品，請先到後台「參與紀錄與抽獎」新增。';
  tabs.replaceChildren(...prizes.map((p, i) => {
    const b = document.createElement('button');
    b.type = 'button';
    b.textContent = `PRIZE ${String(i + 1).padStart(2, '0')}`;
    b.addEventListener('click', () => { if (!rolling) show(i); });
    return b;
  }));
  // Each prize is drawn on its own screen (?prize=<id>, opened from the admin prize card): no tabs, no 「下一項」.
  const only = Number(new URLSearchParams(location.search).get('prize'));
  const fixed = prizes.findIndex((p) => p.id === only);
  if (fixed >= 0) { single = true; tabs.hidden = true; show(fixed); return; }
  const open = prizes.findIndex((p) => !winnerOf(p));
  show(open >= 0 ? open : 0);
}

function shuffle<T>(list: T[]) {
  for (let i = list.length - 1; i > 0; i--) { const j = Math.floor(Math.random() * (i + 1)); [list[i], list[j]] = [list[j], list[i]]; }
  return list;
}

async function spin(winnerAccount: string): Promise<Ticket> {
  const mine = tickets.filter((t) => t.account === winnerAccount);
  const chosen = mine[Math.floor(Math.random() * mine.length)] ?? { no: 0, name: '', account: winnerAccount, avatar: '' };
  // One pass through a shuffled strip (capped for very large lists), the winning ticket placed in the last third.
  let strip_ = shuffle(tickets.filter((t) => t !== chosen)).slice(0, 499);
  while (strip_.length < 40 && tickets.length > 1) strip_ = strip_.concat(shuffle(tickets.filter((t) => t !== chosen)));
  const at = Math.max(0, Math.floor(strip_.length * (0.7 + Math.random() * 0.25)));
  strip_.splice(at, 0, chosen);
  strip.replaceChildren(...strip_.map((t) => {
    const li = document.createElement('li');
    li.innerHTML = '<img alt="" width="48" height="48" /><span></span>';
    (li.children[0] as HTMLImageElement).src = avatarSrc(t.avatar);
    li.children[1].textContent = t.name;
    return li;
  }));
  mode('reel');
  const row = Math.round(Math.min(96, Math.max(56, windowEl.clientHeight / 5)));
  windowEl.style.setProperty('--row', `${row}px`);
  const target = at * row - (windowEl.clientHeight / 2 - row / 2);
  strip.style.transition = 'none';
  strip.style.transform = `translateY(${windowEl.clientHeight / 2}px)`;
  void strip.offsetHeight;
  strip.style.transition = 'transform 6.5s cubic-bezier(.08,.62,.12,1)';
  strip.style.transform = `translateY(${-target}px)`;
  await new Promise((r) => setTimeout(r, 6700));
  return chosen;
}

function confetti() {
  root.classList.add('is-celebrate');
  setTimeout(() => root.classList.remove('is-celebrate'), 2000);
  for (let i = 0; i < 60; i++) {
    const piece = document.createElement('span');
    piece.className = 'lottery-confetti';
    piece.style.left = `${Math.random() * 100}vw`;
    piece.style.animationDuration = `${1.8 + Math.random() * 1.8}s`;
    piece.style.animationDelay = `${Math.random() * .6}s`;
    piece.style.background = i % 3 ? '#000' : '#fff';
    piece.style.outline = '1px solid #000';
    document.body.append(piece);
    setTimeout(() => piece.remove(), 4600);
  }
}

async function draw() {
  const p = prizes[index];
  if (!p || rolling || drawButton.disabled) return;
  rolling = true;
  drawButton.disabled = true;
  status.textContent = '';
  try {
    const r = await request(`/api/admin/lottery/prizes/${p.id}/draw`, readToken(), {});
    if (!r.ok) {
      const { error } = await r.json().catch(() => ({ error: '' }));
      status.textContent = error === 'no_entrants' ? '目前沒有可抽的參加者。' : '抽獎失敗，請重試。';
      drawButton.disabled = false;
      return;
    }
    const res = await r.json() as { drawId: number; winner: Entrant; totalWeight: number; entrants: number };
    await spin(res.winner.account);
    lastDrawId = res.drawId;
    await showWinner(res.drawId);
    confetti();
    [prizes, entrants] = await Promise.all([loadPrizes().catch(() => prizes), loadEntrants().catch(() => entrants)]);
    buildTickets();
  } catch {
    status.textContent = '連線中斷，請重試。';
    mode('board');
    drawButton.disabled = false;
  } finally {
    rolling = false;
  }
}

forfeitButton.addEventListener('click', async () => {
  if (!lastDrawId || rolling) return;
  if (!confirm('得獎者不在場？這筆會標記為放棄並重新抽獎。')) return;
  const r = await request(`/api/admin/lottery/draws/${lastDrawId}/forfeit`, readToken(), {}).catch(() => null);
  if (!r?.ok) { status.textContent = '標記失敗，請重試。'; return; }
  window.clearInterval(claimTimer);
  [prizes, entrants] = await Promise.all([loadPrizes().catch(() => prizes), loadEntrants().catch(() => entrants)]);
  buildTickets();
  mode('board');
  renderBoard();
  drawButton.disabled = false;
  void draw();
});
nextButton.addEventListener('click', () => { if (rolling) return; if (!single && index < prizes.length - 1) show(index + 1); else location.href = `${base}finale/`; });
drawButton.addEventListener('click', () => void draw());
document.addEventListener('keydown', (e) => {
  if ((e.key === ' ' || e.key === 'Enter') && !drawButton.hidden && !drawButton.disabled && document.activeElement?.tagName !== 'BUTTON') { e.preventDefault(); void draw(); }
});
void init();
