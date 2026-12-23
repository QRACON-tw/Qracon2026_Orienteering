// Public sign-up site: verify a conference registration with the KKTIX e-mail + order number, then book the
// workshop (first come first served). Lab tours are only described here; they are booked in the game on the day.
const origin = (() => { const c = (import.meta.env.PUBLIC_API_BASE_URL ?? '').trim(); return c === 'same-origin' || !c ? location.origin : new URL(c).origin; })();
const api = (path: string, body?: unknown) => fetch(new URL(path, origin), {
  method: body ? 'POST' : 'GET', credentials: 'omit', cache: 'no-store',
  headers: body ? { 'Content-Type': 'application/json', Accept: 'application/json' } : { Accept: 'application/json' },
  body: body ? JSON.stringify(body) : undefined,
});
type Event = { id: string; kind: string; title: string; startsAt?: string; endsAt?: string; place: string; capacity: number; taken: number; waitlistCapacity: number; waitlisted: number; note: string; open: boolean; closesAt?: string };
type Ticket = { index: number; label: string; signups: string[]; waitlist: string[] };
const $ = <T extends HTMLElement>(s: string) => document.querySelector<T>(s)!;
const time = new Intl.DateTimeFormat('zh-TW', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: 'Asia/Taipei' });
const day = new Intl.DateTimeFormat('zh-TW', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: 'Asia/Taipei' });
const ERRORS: Record<string, string> = {
  registration_not_found: '找不到報名資料。請確認填的是「報名 KKTIX 時使用的 Email」，以及訂單編號是否正確。',
  rate_limited: '嘗試次數太多，請 10 分鐘後再試。',
  event_full: '名額與候補都已額滿。', signup_closed: '目前不在報名時間內。', already_in_group: '這張票已經報名過了。', event_unavailable: '找不到這個活動。',
};
let workshop: Event | null = null;
let creds: { email: string; order: string } | null = null;

function renderWorkshop() {
  if (!workshop) return;
  $('[data-ws-title]').textContent = workshop.title;
  const when = workshop.startsAt ? `${day.format(new Date(workshop.startsAt))}${workshop.endsAt ? `–${time.format(new Date(workshop.endsAt))}` : ''}` : '待公布';
  const facts: [string, string][] = [['時間', when], ['地點', workshop.place || '待公布'], ['名額', `${workshop.capacity} 人（已報名 ${workshop.taken}，剩 ${Math.max(0, workshop.capacity - workshop.taken)}）`], ...(workshop.waitlistCapacity > 0 ? [['候補', `額滿後可候補 ${workshop.waitlistCapacity} 人（目前 ${workshop.waitlisted}）。有人未到或取消時，依序遞補並通知。`] as [string, string]] : []), ['報名截止', workshop.closesAt ? day.format(new Date(workshop.closesAt)) : '額滿為止']];
  $('[data-ws-facts]').replaceChildren(...facts.map(([k, v]) => { const d = document.createElement('div'); d.innerHTML = '<dt></dt><dd></dd>'; d.children[0].textContent = k; d.children[1].textContent = v; return d; }));
  $('[data-ws-note]').textContent = workshop.note;
  // Once sign-up has closed there is nothing to book: hide the KKTIX check and say so instead of showing a
  // button that only fails with signup_closed.
  if (!workshop.open) {
    const ended = workshop.endsAt ? Date.now() >= new Date(workshop.endsAt).getTime() : false;
    $('[data-open-verify]').hidden = true;
    $('[data-verify-box]').hidden = true;
    $('[data-ws-status]').textContent = ended ? '活動已結束，報名已關閉。感謝參與！' : '報名已截止。';
  }
}

function renderTickets(tickets: Ticket[]) {
  const box = $('[data-tickets]');
  box.replaceChildren(...tickets.map((t) => {
    const row = document.createElement('div');
    row.className = 'su-ticket';
    const signed = workshop ? t.signups.includes(workshop.id) : false;
    const waiting = workshop ? t.waitlist.includes(workshop.id) : false;
    const full = !!workshop && workshop.taken >= workshop.capacity;
    const canWait = !!workshop && workshop.waitlistCapacity > 0 && workshop.waitlisted < workshop.waitlistCapacity;
    row.innerHTML = '<div><b></b><p class="su-ticket-state"></p></div><button type="button"></button>';
    row.querySelector('b')!.textContent = tickets.length > 1 ? `${t.label}` : `你的票券：${t.label}`;
    const state = row.querySelector('.su-ticket-state')!;
    state.textContent = waiting ? '候補中：有名額會通知你。請用票號登入大地遊戲並開啟通知。' : signed ? '✓ 已報名工作坊' : full && canWait ? '名額已滿，可加入候補' : '尚未報名';
    if (signed) state.classList.add('is-in');
    const btn = row.querySelector('button')!;
    btn.textContent = waiting ? '取消候補' : signed ? '取消報名' : full && canWait ? '加入候補' : '報名工作坊';
    if (signed) btn.className = 'is-secondary';
    btn.disabled = !workshop?.open || (!signed && full && !canWait);
    btn.addEventListener('click', () => void book(t.index, signed));
    return row;
  }));
}

async function loadEvents() {
  try {
    const events = await (await api('/api/signup/events')).json() as Event[];
    workshop = events.find((e) => e.kind === 'workshop') ?? null;
    renderWorkshop();
    $('[data-lab-sessions]').replaceChildren(...events.filter((e) => e.kind === 'lab').map((e, i) => {
      const li = document.createElement('li');
      li.textContent = `${e.startsAt ? time.format(new Date(e.startsAt)) : ''}${e.endsAt ? `–${time.format(new Date(e.endsAt))}` : ''}`;
      const small = document.createElement('small');
      small.textContent = `場次 ${i + 1}・${e.capacity} 人`;
      li.append(small);
      return li;
    }));
  } catch { $('[data-ws-status]').textContent = '暫時無法讀取活動資訊，請稍後重新整理。'; }
}

async function book(ticket: number, cancel: boolean) {
  if (!creds || !workshop) return;
  if (cancel && !confirm('確定取消？名額會釋出給其他人。')) return;
  const out = $('[data-ws-status]');
  out.textContent = '處理中…';
  const r = await api('/api/signup/workshop', { ...creds, ticket, event: workshop.id, cancel }).catch(() => null);
  const body = await r?.json().catch(() => ({})) ?? {};
  if (!r?.ok) { out.textContent = ERRORS[body.error] ?? '報名失敗，請重試。'; await loadEvents(); return; }
  // The ticket row itself shows ✓ 已報名工作坊, so success needs no extra message.
  out.textContent = cancel ? '已取消。' : '';
  await loadEvents();
  renderTickets(body.tickets);
}

$<HTMLFormElement>('[data-verify]').addEventListener('submit', async (event) => {
  event.preventDefault();
  const data = new FormData(event.currentTarget as HTMLFormElement);
  const next = { email: String(data.get('email') ?? '').trim(), order: String(data.get('order') ?? '').trim() };
  const out = $('[data-verify-status]');
  out.textContent = '查詢中…';
  const r = await api('/api/signup/verify', next).catch(() => null);
  const body = await r?.json().catch(() => ({})) ?? {};
  if (!r?.ok) { out.textContent = ERRORS[body.error] ?? '查詢失敗，請重試。'; return; }
  creds = next;
  const tickets = body.tickets as Ticket[];
  out.textContent = tickets.length > 1 ? `✓ 找到這筆訂單的 ${tickets.length} 張票，請在下方分別報名。` : '✓ 已確認你的年會報名。';
  const shown = out.textContent;
  window.setTimeout(() => { if (out.textContent === shown) out.textContent = ''; }, 3000);
  renderTickets(tickets);
});
// The KKTIX check belongs to the workshop only: it opens when someone chooses to sign up.
$('[data-open-verify]').addEventListener('click', (event) => {
  (event.currentTarget as HTMLElement).hidden = true;
  $('[data-verify-box]').hidden = false;
  $<HTMLInputElement>('[data-verify] [name=email]').focus();
});
void loadEvents();
