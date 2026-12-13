// 後台「加購」: create an on-site ticket (optionally with a lunch voucher) and register a lunch-voucher add-on
// for an attendee already on the roster. Super admin only; the server enforces it.
import { artQrSvg } from './qr-art';
import { readToken, request } from './checkin-api';

const panel = document.querySelector<HTMLElement>('[data-addon-panel]');
if (panel) {
  panel.hidden = false; // shown or hidden by the tab (is-off)
  const $ = <T extends HTMLElement>(selector: string) => panel.querySelector<T>(selector)!;
  const form = $<HTMLFormElement>('[data-addon-form]');
  const made = $('[data-addon-made]');
  const result = $('[data-addon-result]');
  const qrBox = $('[data-addon-qr]');
  const account = $('[data-addon-account]');
  const search = $<HTMLInputElement>('[data-addon-search]');
  const rows = $('[data-addon-rows]');
  const status = $('[data-addon-status]');
  const TICKET = '現場加購票';
  const ERRORS: Record<string, string> = {
    invalid_name: '姓名或暱稱格式不對。',
    nickname_taken: '這個暱稱已經有人使用。',
    super_only: '只有總管理員可以登記餐券加購。',
    already_has_lunch: '這位已經有餐券了，不需要加購。',
    participant_unavailable: '找不到這位參加者。',
    limit_reached: '已經登記過加購了。',
  };
  type Person = { userId: string; name: string; nickname: string; account: string; ticketType: string; lunchTicket: boolean };
  let people: Person[] = [];

  // The lunch box choice (meat / veg) is recorded together with the voucher so the kitchen count stays right.
  const buy = async (userId: string, diet: string) => {
    const set = await request('/api/worker/reception/diet', readToken(), { userId, diet });
    if (!set.ok) return set;
    return request('/api/worker/participation', readToken(), { userId, target: 'lunch-addon', action: 'purchase' });
  };

  async function load() {
    try {
      const response = await request('/api/admin/participants', readToken());
      if (!response.ok) throw new Error('load');
      people = await response.json();
      render();
    } catch { status.textContent = '無法讀取參加者名單。'; }
  }

  function render() {
    const q = search.value.trim().toLowerCase();
    const shown = (q ? people.filter((p) => [p.name, p.nickname, p.account, p.ticketType].some((v) => (v ?? '').toLowerCase().includes(q))) : people).slice(0, 30);
    rows.replaceChildren(...shown.map((p) => {
      const tr = document.createElement('tr');
      const cells = [p.nickname && p.nickname !== p.name ? `${p.name}（${p.nickname}）` : p.name, p.ticketType || '—', p.lunchTicket ? '有' : '無'];
      cells.forEach((text) => { const td = document.createElement('td'); td.textContent = text; tr.append(td); });
      const dietCell = document.createElement('td');
      const pick = document.createElement('select');
      pick.setAttribute('aria-label', `${p.name} 的葷素`);
      pick.disabled = p.lunchTicket;
      for (const [value, label] of [['', '選擇葷素'], ['meat', '葷食'], ['veg', '素食']]) pick.append(new Option(label, value));
      dietCell.append(pick);
      tr.append(dietCell);
      const td = document.createElement('td');
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'admin-action';
      button.textContent = '登記加購餐券';
      button.disabled = p.lunchTicket;
      button.addEventListener('click', async () => {
        if (!pick.value) { status.textContent = `請先選擇 ${p.name} 的葷素，再登記加購。`; pick.focus(); return; }
        button.disabled = true;
        const response = await buy(p.userId, pick.value).catch(() => null);
        if (response?.ok) { p.lunchTicket = true; status.textContent = `已登記 ${p.name} 加購餐券。`; render(); return; }
        const { error } = (await response?.json().catch(() => ({ error: '' }))) ?? { error: '' };
        status.textContent = ERRORS[error] ?? '登記失敗，請再試一次。';
        button.disabled = false;
      });
      td.append(button);
      tr.append(td);
      return tr;
    }));
    if (!shown.length) status.textContent = q ? '沒有符合的參加者。' : '';
  }

  search.addEventListener('input', render);
  // Reload the roster whenever this tab is opened.
  document.querySelector('[data-admin-tab="addon"]')?.addEventListener('click', () => void load());
  if (!document.querySelector('[data-admin-tab="addon"]')) void load();

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    const data = Object.fromEntries(new FormData(form)) as Record<string, string>;
    const submit = form.querySelector<HTMLButtonElement>('button[type="submit"]')!;
    submit.disabled = true;
    try {
      const response = await request('/api/admin/attendees', readToken(), { name: data.name, nickname: data.nickname, ticketType: TICKET, email: data.email });
      if (!response.ok) {
        const { error } = await response.json().catch(() => ({ error: '' }));
        status.textContent = ERRORS[error] ?? '建立失敗，請再試一次。';
        return;
      }
      const created = await response.json() as { userId: string; account: string; qr: string };
      let note = '';
      if (data.diet === 'meat' || data.diet === 'veg') {
        const lunch = await buy(created.userId, data.diet).catch(() => null);
        note = lunch?.ok ? `，已登記加購餐券（${data.diet === 'veg' ? '素食' : '葷食'}）` : '，但餐券登記失敗，請在下方「餐券加購」補登';
      }
      result.textContent = `已建立 ${data.name} 的現場票${note}。請讓對方用這個 QR Code 報到。`;
      account.textContent = `${created.account}・${TICKET}`;
      qrBox.innerHTML = artQrSvg(created.qr, { label: `${data.name} 的報到 QR Code` });
      form.hidden = true;
      made.hidden = false;
      form.reset();
      void load();
    } catch { status.textContent = '連線失敗，請再試一次。'; } finally { submit.disabled = false; }
  });
  $('[data-addon-again]').addEventListener('click', () => { made.hidden = true; form.hidden = false; form.querySelector<HTMLInputElement>('input[name="name"]')!.focus(); });
}
