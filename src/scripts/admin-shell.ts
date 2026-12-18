// Desktop admin shell: left navigation + one section at a time. Phones get a trimmed view (display console only).
import { artQrSvg } from './qr-art';
import { base, readToken, request } from './checkin-api';
import { quantumGuide } from '../data/quantum-guide';
const posterNames = new Map<string, string>(quantumGuide.flatMap((part) => part.topics.map(([id, title]) => [id, title] as [string, string])));

const feature = document.querySelector<HTMLElement>('[data-feature-panel]');
const nav = document.querySelector<HTMLElement>('[data-admin-nav]');
const consolePanel = document.querySelector<HTMLElement>('[data-console-panel]');
const agendaView = new URLSearchParams(location.search).get('view') === 'agenda';
const agendaTabs = ['console', 'quiz', 'notes', 'lottery'];
const TAB_KEY = 'qracon.admin.tab';

if (feature && nav && consolePanel) {
  const tabs = [...nav.querySelectorAll<HTMLButtonElement>('[data-admin-tab]')];
  const sections = [...document.querySelectorAll<HTMLElement>('[data-admin-section]')];
  let active = 'overview';
  try { active = localStorage.getItem(TAB_KEY) || 'overview'; } catch { /* ignore */ }

  if (agendaView) {
    document.body.classList.add('admin-agenda-view');
    for (const tab of tabs) tab.hidden = !agendaTabs.includes(tab.dataset.adminTab ?? '');
  }

  const select = (key: string) => {
    if (agendaView && !agendaTabs.includes(key)) key = 'console';
    active = key;
    try { if (!agendaView) localStorage.setItem(TAB_KEY, key); } catch { /* ignore */ }
    for (const tab of tabs) tab.setAttribute('aria-current', String(tab.dataset.adminTab === key));
    for (const section of sections) section.classList.toggle('is-off', section.dataset.adminSection !== key);
    if (key === 'console') void loadConsole();
    if (key === 'participants' || key === 'kktix') void loadParticipants();
    if (key === 'overview') void loadOverview();
    if (key === 'cards') void loadCards();
    if (key === 'activity') void loadActivity();
    if (key === 'signups') void loadSignups();
    if (key === 'accounts') void loadAccounts();
    if (key === 'notices') void loadNotices();
  };
  tabs.forEach((tab) => tab.addEventListener('click', () => select(tab.dataset.adminTab!)));
  const logout = document.querySelector<HTMLElement>('[data-logout]');
  if (logout) nav.append(logout);

  const rows = consolePanel.querySelector<HTMLElement>('[data-console-rows]')!;
  const status = consolePanel.querySelector<HTMLElement>('[data-console-status]')!;
  const clock = new Intl.DateTimeFormat('zh-TW', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: 'Asia/Taipei' });
  type Station = { stationId: string; name: string; startsAt: string; endsAt: string; displayState: string; checkinCount: number; quizCount: number };
  const STATE: Record<string, string> = { start: '開幕：簽到＋共編', end: '閉幕：簽到＋問答' };

  async function loadConsole() {
    if (!rows.children.length) status.textContent = '讀取中…';
    try {
      const response = await request('/api/worker/stations', readToken());
      if (!response.ok) throw new Error('stations');
      const stations: Station[] = await response.json();
      rows.replaceChildren(...stations.map((s) => {
        const tr = document.createElement('tr');
        tr.innerHTML = `<td></td><td></td><td><span class="console-state"></span></td><td></td><td></td><td class="console-ops"></td>`;
        const cells = tr.children;
        cells[0].textContent = `${clock.format(new Date(s.startsAt))}–${clock.format(new Date(s.endsAt))}`;
        cells[1].textContent = s.name;
        const badge = cells[2].firstElementChild as HTMLElement;
        badge.textContent = STATE[s.displayState] ?? '尚未開始';
        badge.dataset.state = s.displayState;
        cells[3].textContent = String(s.checkinCount);
        cells[4].textContent = String(s.quizCount);
        const ops = cells[5] as HTMLElement;
        for (const [state, label] of [['start', '開幕'], ['end', '閉幕']] as const) {
          const link = document.createElement('a');
          link.className = s.displayState === state ? 'admin-action' : 'admin-secondary';
          link.href = `${base}display/${encodeURIComponent(s.stationId)}/?phase=${state}`;
          link.target = '_blank';
          link.textContent = label;
          link.addEventListener('click', () => setTimeout(() => void loadConsole(), 1500));
          ops.append(link);
        }
        return tr;
      }));
      status.textContent = `共 ${stations.length} 場・${clock.format(new Date())} 自動更新`;
    } catch {
      status.textContent = '無法讀取議程狀態。';
    }
  }
  // 總覽
  const oPanel = document.querySelector<HTMLElement>('[data-overview-panel]')!;
  async function loadOverview() {
    const out = oPanel.querySelector<HTMLElement>('[data-overview-status]')!;
    out.textContent = '讀取中…';
    try {
      const response = await request('/api/admin/overview', readToken());
      if (!response.ok) throw new Error('overview');
      const { attendees, interacted } = await response.json() as { attendees: number; interacted: number };
      oPanel.querySelector('[data-overview-attendees]')!.textContent = String(attendees);
      oPanel.querySelector('[data-overview-interacted]')!.textContent = String(interacted);
      oPanel.querySelector('[data-overview-rate]')!.textContent = attendees ? `人・${Math.round((interacted / attendees) * 100)}%` : '人';
      const teamResponse = await request('/api/admin/teams', readToken());
      const teams = teamResponse.ok ? await teamResponse.json() as { team: string; members: number; total: number; average: number; top: string; topQxp: number }[] : [];
      const teamRows = oPanel.querySelector<HTMLElement>('[data-team-rows]')!;
      teamRows.replaceChildren(...(teams.length ? teams.map((t, i) => {
        const tr = document.createElement('tr');
        for (const v of [String(i + 1).padStart(2, '0'), t.team, `${t.members} 人`, String(t.average), String(t.total), `${t.top}（${t.topQxp}）`]) { const td = document.createElement('td'); td.textContent = v; tr.append(td); }
        return tr;
      }) : [Object.assign(document.createElement('tr'), { innerHTML: '<td colspan="6">還沒有工作人員卡。</td>' })]));
      out.textContent = `${clock.format(new Date())} 更新。`;
    } catch {
      out.textContent = '無法讀取總覽。';
    }
  }
  oPanel.querySelector('[data-overview-refresh]')!.addEventListener('click', () => void loadOverview());

  // 吊牌卡號
  const cPanel = document.querySelector<HTMLElement>('[data-cards-panel]')!;
  const cRows = cPanel.querySelector<HTMLElement>('[data-cards-rows]')!;
  const cStatus = cPanel.querySelector<HTMLElement>('[data-cards-status]')!;
  const cSearch = cPanel.querySelector<HTMLInputElement>('[data-cards-search]')!;
  type Card = { serial: string; status: string; name: string; account: string; boundAt?: string };
  let cards: Card[] = [];
  const stamp = new Intl.DateTimeFormat('zh-TW', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: 'Asia/Taipei' });
  async function manage(serial: string, body: object, done: string) {
    const r = await request(`/api/admin/cards/${encodeURIComponent(serial)}`, readToken(), body).catch(() => null);
    const error = r && !r.ok ? (await r.json().catch(() => ({}))).error : '';
    cStatus.textContent = r?.ok ? done : error === 'ticket_unavailable' ? '找不到這個參加者帳號。' : '操作失敗，請重試。';
    void loadCards();
  }
  function renderCards() {
    const q = cSearch.value.trim().toLowerCase();
    const shown = q ? cards.filter((c) => [c.serial, c.name, c.account].some((v) => v.toLowerCase().includes(q))) : cards;
    cRows.replaceChildren(...shown.map((c) => {
      const tr = document.createElement('tr');
      const state = c.status === 'revoked' ? '已失效' : c.account ? '使用中' : '未綁定';
      for (const value of [c.serial, state, c.name || '-', c.account || '-', c.boundAt ? stamp.format(new Date(c.boundAt)) : '-']) {
        const td = document.createElement('td');
        td.textContent = value;
        tr.append(td);
      }
      const ops = document.createElement('td');
      ops.className = 'console-ops';
      const button = (label: string, primary: boolean, run: () => void) => {
        const b = document.createElement('button');
        b.type = 'button';
        b.className = primary ? 'admin-action' : 'admin-secondary';
        b.textContent = label;
        b.addEventListener('click', run);
        ops.append(b);
      };
      button('重新分配', false, () => {
        const account = prompt(`把卡號 ${c.serial} 分配給哪個帳號？（對方原本的卡會失效）`);
        if (account?.trim()) void manage(c.serial, { action: 'assign', account }, `已將 ${c.serial} 分配給 ${account.trim().toUpperCase()}。`);
      });
      if (c.account) button('釋出', false, () => { if (confirm(`解除 ${c.serial} 與 ${c.name} 的綁定？`)) void manage(c.serial, { action: 'release' }, `${c.serial} 已釋出。`); });
      if (c.status !== 'revoked') button('失效', true, () => { if (confirm(`讓卡號 ${c.serial} 失效？之後感應不能登入。`)) void manage(c.serial, { action: 'revoke' }, `${c.serial} 已失效。`); });
      tr.append(ops);
      if (c.status === 'revoked') tr.classList.add('is-muted');
      return tr;
    }));
    const live = cards.filter((c) => c.status !== 'revoked');
    cStatus.textContent ||= `共 ${cards.length} 張・使用中 ${live.filter((c) => c.account).length}・未綁定 ${live.filter((c) => !c.account).length}・失效 ${cards.length - live.length}`;
  }
  const cardProof = cPanel.querySelector<HTMLElement>('[data-card-proof]')!;
  async function loadCardProof() {
    try {
      const r = await request('/api/admin/card-stats', readToken());
      if (!r.ok) throw new Error('stats');
      const c = await r.json() as { ntagUnbound: number; written: number; verified: number; unverified: number; qrUnbound: number };
      cardProof.textContent = `NTAG 尚未綁定 ${c.ntagUnbound} 張：已驗證寫入 ${c.verified}、尚未驗證 ${c.unverified}。QR 卡尚未綁定 ${c.qrUnbound} 張。驗證請到手機「吊牌寫卡」→「驗卡」，逐張感應。`;
    } catch { cardProof.textContent = ''; }
  }
  async function loadCards() {
    void loadCardProof();
    try {
      const response = await request('/api/admin/cards', readToken());
      if (!response.ok) throw new Error('cards');
      cards = await response.json();
      renderCards();
    } catch {
      cStatus.textContent = '無法讀取卡號。';
    }
  }
  cSearch.addEventListener('input', () => { cStatus.textContent = ''; renderCards(); });

  // 帳號 QR 卡: a batch of fresh card serials printed as QR codes (the same card URL an NFC tag carries).
  const qrCount = cPanel.querySelector<HTMLInputElement>('[data-qr-count]')!;
  const qrStatus = cPanel.querySelector<HTMLElement>('[data-qr-status]')!;
  const qrGenerate = cPanel.querySelector<HTMLButtonElement>('[data-qr-generate]')!;
  const qrReprint = cPanel.querySelector<HTMLButtonElement>('[data-qr-reprint]')!;
  const QR_BATCH_KEY = 'qracon.qrcards.batch';
  let qrBatch: string[] = [];
  try { qrBatch = JSON.parse(localStorage.getItem(QR_BATCH_KEY) ?? '[]'); } catch { qrBatch = []; }
  qrReprint.hidden = !qrBatch.length;
  const cardUrl = (serial: string) => new URL(`${base}b/?c=${encodeURIComponent(serial)}`, location.origin).href;
  const badgeTiles = (serials: string[]) => serials.map((serial) => qrTile('badge', {
    url: cardUrl(serial), label: `帳號 QR Code ${serial}`, serial: `${serial.slice(0, 5)}-${serial.slice(5)}`,
  }));
  const printQrCards = (serials: string[]) => printTiles(badgeTiles(serials), 'qr-sheet-badges');
  qrGenerate.addEventListener('click', async () => {
    const count = Number(qrCount.value);
    if (!Number.isInteger(count) || count < 1 || count > 200) { qrStatus.textContent = '張數請填 1 到 200。'; return; }
    if (!confirm(`產生 ${count} 張新的帳號 QR 卡並列印？`)) return;
    qrStatus.textContent = '產生中…';
    qrGenerate.disabled = true;
    try {
      const r = await request('/api/admin/cards', readToken(), { count });
      if (r.status === 403) { qrStatus.textContent = '只有總管理員可以產生卡片。'; return; }
      if (!r.ok) throw new Error('cards');
      const { serials } = await r.json() as { serials: string[] };
      qrBatch = serials;
      try { localStorage.setItem(QR_BATCH_KEY, JSON.stringify(serials)); } catch { /* ignore */ }
      qrReprint.hidden = false;
      qrStatus.textContent = `已產生 ${serials.length} 張，卡號 ${serials[0]} … ${serials[serials.length - 1]}。若沒有跳出列印視窗，請按「重印上一批」。`;
      void loadCards();
      printQrCards(serials);
    } catch {
      qrStatus.textContent = '產生失敗，請重試。';
    } finally {
      qrGenerate.disabled = false;
    }
  });
  qrReprint.addEventListener('click', () => { if (qrBatch.length) void printQrCards(qrBatch); });

  // 海報 QR: one designed QR per poster (15), using each poster's first active tag (missing ones are created).
  const posterStatus = cPanel.querySelector<HTMLElement>('[data-poster-status]')!;
  const posterButton = cPanel.querySelector<HTMLButtonElement>('[data-poster-print]')!;
  posterButton.addEventListener('click', async () => {
    posterButton.disabled = true;
    posterStatus.textContent = '讀取海報標籤…';
    try {
      const list = await request('/api/admin/poster-tags', readToken());
      if (list.status === 401 || list.status === 403) { posterStatus.textContent = '需要管理員帳號。'; return; }
      if (!list.ok) throw new Error('tags');
      const tags = await list.json() as { posterId: string; serial: string }[];
      const serialOf = new Map<string, string>();
      for (const tag of tags) if (!serialOf.has(tag.posterId)) serialOf.set(tag.posterId, tag.serial);
      let created = 0;
      for (let i = 1; i <= 15; i++) {
        const id = String(i).padStart(2, '0');
        if (serialOf.has(id)) continue;
        const r = await request(`/api/admin/poster-tags/${id}`, readToken(), {});
        if (!r.ok) throw new Error('create');
        serialOf.set(id, (await r.json() as { serial: string }).serial);
        created++;
      }
      const tiles = [...serialOf.keys()].sort().map((id) => qrTile('poster', {
        url: new URL(`${base}p/?t=${encodeURIComponent(serialOf.get(id)!)}`, location.origin).href,
        top: posterNames.get(id) ?? `POSTER ${id}`, bottom: '掃描蒐集 +10 QXP', label: `海報 ${id} QR Code`,
      }));
      posterStatus.textContent = `已準備 ${tiles.length} 張海報 QR${created ? `（新開 ${created} 張標籤）` : ''}。若沒有跳出列印視窗，請再按一次。`;
      await printTiles(tiles, 'qr-sheet-posters');
    } catch {
      posterStatus.textContent = '產生失敗，請重試。';
    } finally {
      posterButton.disabled = false;
    }
  });

  // 參加者總表
  const pPanel = document.querySelector<HTMLElement>('[data-participants-panel]')!;
  const pRows = pPanel.querySelector<HTMLElement>('[data-participants-rows]')!;
  const pStatus = pPanel.querySelector<HTMLElement>('[data-participants-status]')!;
  const pSearch = pPanel.querySelector<HTMLInputElement>('[data-participants-search]')!;
  type Participant = { userId: string; name: string; nickname: string; teams: string; kktixId: string; orderNo: string; account: string; ticketType: string; email: string; kktix: boolean; card: string; lunch: boolean; lunchTicket: boolean; games: number; talks: number; qxp: number; posters: number };
  let participants: Participant[] = [];
  const level = (qxp: number) => (qxp >= 1200 ? 'SSS' : qxp >= 600 ? 'SS' : qxp >= 200 ? 'S' : 'Q');
  function renderParticipants() {
    const q = pSearch.value.trim().toLowerCase();
    const labels = new Map(rosterRows().map(({ p, tag }) => [p.userId, tag]));
    const shown = q ? participants.filter((p) => [p.name, p.nickname, p.account, p.card].some((v) => v.toLowerCase().includes(q))) : participants;
    pRows.replaceChildren(...shown.map((p) => {
      const tr = document.createElement('tr');
      tr.tabIndex = 0;
      tr.title = '點一下編輯';
      tr.addEventListener('click', () => openEdit(p));
      tr.addEventListener('keydown', (e) => { if (e.key === 'Enter') openEdit(p); });
      for (const value of [`${p.name}${labels.get(p.userId) ?? ''}`, p.nickname || '-', p.teams ? `工作人員・${p.teams}` : p.ticketType || '-', p.card || '-', p.lunch ? '已領' : p.lunchTicket ? '未領' : '無餐券', `${p.games}／${p.talks}`, `${p.posters}／15`, String(p.qxp), level(p.qxp)]) {
        const td = document.createElement('td');
        td.textContent = value;
        tr.append(td);
      }
      return tr;
    }));
    pStatus.textContent = q ? `符合 ${shown.length}／${participants.length} 人。` : `共 ${participants.length} 人。`;
  }
  let participantsSeq = 0;
  // 便當統計: 葷／素 against the 184 meat boxes reserved; meat beyond that must be bought extra.
  const lunchStats = pPanel.querySelector<HTMLElement>('[data-lunch-stats]')!;
  async function loadLunchStats() {
    try {
      const r = await request('/api/admin/lunch-stats', readToken());
      if (!r.ok) throw new Error('lunch');
      const d = await r.json() as { reservedMeat: number; attendees: { lunch: number; meat: number; veg: number; unset: number }; staff: { lunch: number; meat: number; veg: number; unset: number }; meat: number; veg: number; unset: number; meatOver: number; meatLeft: number; received: number; receivedMeat: number; receivedVeg: number };
      const tile = (label: string, value: string, note = '') => `<div class="lunch-tile"><span>${label}</span><strong>${value}</strong>${note ? `<small>${note}</small>` : ''}</div>`;
      const budget = d.meatOver > 0 ? `超過預留 ${d.meatOver} 份` : `預留 ${d.reservedMeat}，剩 ${d.meatLeft}`;
      const staff = d.staff.lunch ? `含工作人員 ${d.staff.lunch}` : '';
      lunchStats.innerHTML = tile('葷食', String(d.meat), budget) + tile('素食', String(d.veg)) + tile('尚未選葷素', String(d.unset)) + tile('有餐券', String(d.attendees.lunch + d.staff.lunch), staff) + tile('已領取', String(d.received), `葷 ${d.receivedMeat}・素 ${d.receivedVeg}`)
        + `<p class="lunch-live-time">即時統計・${new Date().toLocaleTimeString('zh-TW', { hour12: false })} 更新</p>`;
    } catch { lunchStats.textContent = '無法讀取便當統計。'; }
  }
  window.setInterval(() => { if (!document.hidden && pPanel.offsetParent !== null) void loadLunchStats(); }, 15000);
  async function loadParticipants() {
    const seq = ++participantsSeq;
    void loadLunchStats();
    pStatus.textContent = '讀取中…';
    try {
      const response = await request('/api/admin/participants', readToken());
      if (!response.ok) throw new Error('participants');
      const fresh = await response.json();
      if (seq !== participantsSeq) return;
      participants = fresh;
      renderParticipants();
      renderRoster();
    } catch {
      pStatus.textContent = '無法讀取參加者。';
    }
  }
  const dlg = pPanel.querySelector<HTMLDialogElement>('[data-p-edit]')!;
  const form = dlg.querySelector<HTMLFormElement>('[data-p-form]')!;
  const field = (n: string) => form.elements.namedItem(n) as HTMLInputElement;
  const pEditStatus = dlg.querySelector<HTMLElement>('[data-p-status]')!;
  let editing: Participant | null = null;
  const lunchOf = (p: Participant) => (p.lunch ? 'received' : p.lunchTicket ? 'pending' : 'none');
  function openEdit(p: Participant) {
    editing = p;
    dlg.querySelector('[data-p-title]')!.textContent = p.name;
    dlg.querySelector('[data-p-account]')!.textContent = `帳號 ${p.account}${p.card ? `・卡號 ${p.card}` : ''}`;
    field('name').value = p.name;
    field('nickname').value = p.nickname;
    field('ticketType').value = p.ticketType;
    field('email').value = p.email;
    field('ticketType').disabled = field('email').disabled = !p.kktix;
    dlg.querySelector<HTMLElement>('[data-p-kktix-hint]')!.hidden = p.kktix;
    field('lunch').value = lunchOf(p);
    field('qxpDelta').value = '';
    field('reason').value = '';
    dlg.querySelector('[data-p-qxp]')!.textContent = `目前 ${p.qxp} QXP・${level(p.qxp)}`;
    pEditStatus.textContent = '';
    dlg.showModal();
  }
  document.body.append(dlg); // the dialog is shared by 參加者總表 and KKTIX 名單管理
  dlg.querySelector('[data-p-cancel]')!.addEventListener('click', () => dlg.close());
  dlg.querySelector('[data-p-remove]')!.addEventListener('click', async () => {
    if (!editing || !confirm(`確定移除「${editing.name}」？\n帳號會停用、吊牌失效，分數與紀錄保留。`)) return;
    const r = await request(`/api/admin/participant-edit/${encodeURIComponent(editing.userId)}`, readToken(), { remove: true }).catch(() => null);
    if (!r?.ok) { pEditStatus.textContent = '移除失敗，請重試。'; return; }
    const gone = editing.name;
    dlg.close();
    await loadParticipants();
    pStatus.textContent = rStatus.textContent = `已移除「${gone}」。`;
  });
  dlg.addEventListener('click', (e) => { if (e.target === dlg) dlg.close(); });
  const EDIT_ERRORS: Record<string, string> = { invalid_name: '姓名不可空白，最多 40 字。', invalid_nickname: '暱稱最多 20 字。', nickname_taken: '這個暱稱已經有人使用。', invalid_adjustment: 'QXP 調整需填原因，範圍 ±5000。', qxp_negative: '調整後 QXP 不能小於 0。' };
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (!editing) return;
    const p = editing;
    const body: Record<string, unknown> = {};
    if (field('name').value.trim() !== p.name) body.name = field('name').value;
    if (field('nickname').value.trim() !== p.nickname) body.nickname = field('nickname').value;
    if (p.kktix && field('ticketType').value.trim() !== p.ticketType) body.ticketType = field('ticketType').value;
    if (p.kktix && field('email').value.trim() !== p.email) body.email = field('email').value;
    if (field('lunch').value !== lunchOf(p)) body.lunch = field('lunch').value;
    const delta = Number(field('qxpDelta').value || 0);
    if (delta) { body.qxpDelta = Math.trunc(delta); body.reason = field('reason').value; }
    if (!Object.keys(body).length) { dlg.close(); return; }
    pEditStatus.textContent = '儲存中…';
    const r = await request(`/api/admin/participant-edit/${encodeURIComponent(p.userId)}`, readToken(), body).catch(() => null);
    if (!r?.ok) {
      const { error } = await r?.json().catch(() => ({})) ?? {};
      pEditStatus.textContent = EDIT_ERRORS[error] ?? '儲存失敗，請重試。';
      return;
    }
    dlg.close();
    await loadParticipants();
    pStatus.textContent = `已更新「${field('name').value.trim()}」。`;
  });
  // KKTIX 名單管理: same data and edit dialog as 參加者總表, plus manual add.
  const rPanel = document.querySelector<HTMLElement>('[data-kktix-panel]')!;
  const rRows = rPanel.querySelector<HTMLElement>('[data-roster-rows]')!;
  const rStatus = rPanel.querySelector<HTMLElement>('[data-roster-status]')!;
  const rSearch = rPanel.querySelector<HTMLInputElement>('[data-roster-search]')!;
  const rForm = rPanel.querySelector<HTMLFormElement>('[data-roster-form]')!;
  function rosterRows() {
    // Sorted by KKTIX id; tickets of the same order get #01, #02 … after the id.
    const byOrder = new Map<string, Participant[]>();
    for (const p of participants) if (p.orderNo) byOrder.set(p.orderNo, [...(byOrder.get(p.orderNo) ?? []), p]);
    const idNum = (p: Participant) => (p.kktixId && /^\d+$/.test(p.kktixId) ? Number(p.kktixId) : Number.MAX_SAFE_INTEGER);
    for (const list of byOrder.values()) list.sort((a, b) => a.kktixId.length - b.kktixId.length || a.kktixId.localeCompare(b.kktixId, 'en'));
    return [...participants].sort((a, b) => idNum(a) - idNum(b) || a.name.localeCompare(b.name, 'zh-Hant')).map((p) => {
      const siblings = p.orderNo ? byOrder.get(p.orderNo)! : [];
      const tag = siblings.length > 1 ? ` #${String(siblings.indexOf(p) + 1).padStart(2, '0')}` : '';
      return { p, tag, id: p.kktixId && /^\d+$/.test(p.kktixId) ? `${p.kktixId}${tag}` : p.account };
    });
  }
  // Designed QR tiles (frame art + custom QR + labels), shared by the walk-in dialog and the printed sheets.
  const CAT_LOGO = `${base}brand/schrodinger-cat-leaping.webp`;
  const FRAME_ART = `${base}brand/qr-frame.webp`;
  type TileKind = 'badge' | 'poster' | 'dialog';
  type TileInfo = { url: string; label: string; top?: string; bottom?: string; no?: string; serial?: string };
  const img = (cls: string, src: string) => { const el = document.createElement('img'); el.className = cls; el.src = src; el.alt = ''; return el; };
  const para = (cls: string, text: string) => { const el = document.createElement('p'); el.className = cls; el.textContent = text; return el; };
  function qrTile(kind: TileKind, o: TileInfo) {
    const tile = document.createElement('article');
    tile.className = `qr-tile qr-tile-${kind}`;
    const code = document.createElement('div');
    code.className = 'qr-tile-code';
    code.innerHTML = artQrSvg(o.url, { logo: CAT_LOGO, label: o.label });
    if (kind === 'badge') {
      // QR-only piece for the attendee's existing 2 × 3.5 in badge: 46 × 46 mm cell (42 mm art centred, 2 mm margin).
      const art = document.createElement('div');
      art.className = 'qr-badge-art';
      art.append(img('qr-tile-frame', FRAME_ART), code);
      tile.append(art, para('qr-badge-serial', o.serial ?? ''));
    } else {
      tile.append(img('qr-tile-frame', FRAME_ART), para('qr-tile-top', o.top ?? ''), code, para('qr-tile-bottom', o.bottom ?? ''));
    }
    return tile;
  }
  async function printTiles(tiles: HTMLElement[], sheetClass: string) {
    document.querySelector('.qr-sheet')?.remove();
    const sheet = document.createElement('section');
    sheet.className = `qr-sheet ${sheetClass}`;
    sheet.setAttribute('aria-hidden', 'true');
    sheet.append(...tiles);
    document.body.append(sheet);
    // Printing starts the moment print() is called, so the frame art and centre badge must be decoded first.
    await Promise.all([FRAME_ART, CAT_LOGO].map((src) => { const im = new Image(); im.src = src; return im.decode().catch(() => undefined); }));
    document.body.classList.add('is-printing-qr');
    const done = () => { document.body.classList.remove('is-printing-qr'); sheet.remove(); window.removeEventListener('afterprint', done); };
    window.addEventListener('afterprint', done);
    window.print();
  }
  // QR for hand-added attendees: the reception phone scans it (same flow as a KKTIX ticket), then taps the NTAG.
  let qrDialog: HTMLDialogElement | null = null;
  function showQr(info: { name: string; account: string; qr: string; ticketType?: string }) {
    if (!qrDialog) {
      qrDialog = document.createElement('dialog');
      qrDialog.className = 'p-edit qr-dialog';
      qrDialog.setAttribute('aria-labelledby', 'qr-dialog-title');
      qrDialog.addEventListener('click', (e) => { if (e.target === qrDialog) qrDialog!.close(); });
      document.body.append(qrDialog);
    }
    const box = document.createElement('div');
    box.className = 'qr-dialog-body';
    const head = document.createElement('div');
    head.innerHTML = '<p class="eyebrow">報到綁卡 QR Code</p><h3 id="qr-dialog-title"></h3>';
    head.querySelector('h3')!.textContent = info.name;
    const art = qrTile('dialog', { url: info.qr, top: info.account, bottom: info.ticketType || '現場加入', label: `${info.name} 的報到 QR Code` });
    const hint = document.createElement('p');
    hint.className = 'qr-dialog-hint';
    hint.textContent = '用手機「報到綁卡」掃描這個 QR Code，確認姓名後再感應吊牌，或掃描空白 QR 卡。';
    const close = document.createElement('button');
    close.type = 'button';
    close.className = 'admin-action';
    close.textContent = '完成';
    close.addEventListener('click', () => qrDialog!.close());
    box.append(head, art, hint, close);
    qrDialog.replaceChildren(box);
    qrDialog.showModal();
  }
  async function openQr(p: Participant) {
    rStatus.textContent = '產生 QR Code…';
    const r = await request(`/api/admin/attendees/${encodeURIComponent(p.userId)}/qr`, readToken()).catch(() => null);
    if (!r?.ok) { rStatus.textContent = '無法取得 QR Code，請重試。'; return; }
    const d = await r.json() as { name: string; account: string; qr: string };
    rStatus.textContent = '';
    showQr({ name: d.name, account: d.account, qr: d.qr, ticketType: p.ticketType });
  }
  function renderRoster() {
    const q = rSearch.value.trim().toLowerCase();
    const all = rosterRows();
    const shown = q ? all.filter(({ p, id }) => [id, p.name, p.ticketType, p.email].some((v) => v.toLowerCase().includes(q))) : all;
    rRows.replaceChildren(...shown.map(({ p, id }) => {
      const tr = document.createElement('tr');
      for (const value of [id, p.name, p.ticketType || '-', p.email || '-']) {
        const td = document.createElement('td');
        td.textContent = value;
        tr.append(td);
      }
      const td = document.createElement('td');
      const edit = document.createElement('button');
      edit.type = 'button';
      edit.className = 'admin-secondary';
      edit.textContent = '編輯';
      edit.addEventListener('click', () => openEdit(p));
      td.append(edit);
      if (p.account.startsWith('MANUAL-')) {
        const qrButton = document.createElement('button');
        qrButton.type = 'button';
        qrButton.className = 'admin-secondary';
        qrButton.textContent = 'QR';
        qrButton.setAttribute('aria-label', `顯示 ${p.name} 的報到 QR Code`);
        qrButton.addEventListener('click', () => void openQr(p));
        td.append(' ', qrButton);
      }
      tr.append(td);
      return tr;
    }));
    rStatus.textContent = q ? `符合 ${shown.length}／${all.length} 人。` : `名單共 ${all.length} 人。`;
  }
  rSearch.addEventListener('input', renderRoster);
  rPanel.querySelector('[data-roster-add]')!.addEventListener('click', () => { rForm.hidden = !rForm.hidden; if (!rForm.hidden) (rForm.elements.namedItem('name') as HTMLInputElement).focus(); });
  rForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    const data = Object.fromEntries(new FormData(rForm)) as Record<string, string>;
    rStatus.textContent = '新增中…';
    const r = await request('/api/admin/attendees', readToken(), data).catch(() => null);
    if (!r?.ok) { rStatus.textContent = '新增失敗：姓名不可空白（最多 40 字）。'; return; }
    const created = await r.json().catch(() => null) as { account?: string; qr?: string } | null;
    rForm.reset();
    rForm.hidden = true;
    await loadParticipants();
    rStatus.textContent = `已加入「${data.name}」，用手機「報到綁卡」掃描 QR Code，再感應吊牌或掃描空白 QR 卡綁定。`;
    if (created?.qr && created.account) showQr({ name: data.name, account: created.account, qr: created.qr, ticketType: data.ticketType || '現場加入' });
  });
  pSearch.addEventListener('input', renderParticipants);
  pPanel.querySelector('[data-participants-refresh]')!.addEventListener('click', () => void loadParticipants());
  // 活動紀錄
  const aPanel = document.querySelector<HTMLElement>('[data-activity-panel]')!;
  const aRows = aPanel.querySelector<HTMLElement>('[data-activity-rows]')!;
  const aStatus = aPanel.querySelector<HTMLElement>('[data-activity-status]')!;
  const aSearch = aPanel.querySelector<HTMLInputElement>('[data-activity-search]')!;
  const aKind = aPanel.querySelector<HTMLSelectElement>('[data-activity-kind]')!;
  type Activity = { kind: string; ref: string; userId: string; name: string; label: string; detail: string; points: number; at: string };
  const aStamp = new Intl.DateTimeFormat('zh-TW', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: 'Asia/Taipei' });
  let activitySeq = 0;
  async function loadActivity() {
    const seq = ++activitySeq; // typing fires several searches; only the newest may render
    aStatus.textContent = '讀取中…';
    try {
      const qs = new URLSearchParams({ q: aSearch.value.trim(), kind: aKind.value });
      const response = await request(`/api/admin/activity?${qs}`, readToken());
      if (!response.ok) throw new Error('activity');
      const list: Activity[] = await response.json();
      if (seq !== activitySeq) return;
      aRows.replaceChildren(...list.map((x) => {
        const tr = document.createElement('tr');
        for (const value of [aStamp.format(new Date(x.at)), x.name, x.label, x.detail, x.points ? (x.points > 0 ? `+${x.points}` : String(x.points)) : '-']) {
          const td = document.createElement('td');
          td.textContent = value;
          tr.append(td);
        }
        const td = document.createElement('td');
        const del = document.createElement('button');
        del.type = 'button';
        del.className = 'activity-delete';
        del.textContent = '刪除';
        del.addEventListener('click', async () => {
          if (!confirm(`刪除「${x.name}」的${x.label}紀錄：${x.detail}？${x.points ? `\n會一併移除這筆得到的 ${x.points} QXP。` : ''}`)) return;
          const r = await request('/api/admin/activity/delete', readToken(), { kind: x.kind, ref: x.ref, userId: x.userId }).catch(() => null);
          if (!r?.ok) { aStatus.textContent = '刪除失敗，請重新整理後再試。'; return; }
          tr.remove();
          aStatus.textContent = `已刪除「${x.name}」的${x.label}紀錄。`;
        });
        td.append(del);
        tr.append(td);
        return tr;
      }));
      aStatus.textContent = list.length >= 500 ? '顯示最新 500 筆，請用搜尋縮小範圍。' : `共 ${list.length} 筆。`;
    } catch {
      aStatus.textContent = '無法讀取活動紀錄。';
    }
  }
  let aTimer: number | undefined;
  aSearch.addEventListener('input', () => { window.clearTimeout(aTimer); aTimer = window.setTimeout(() => void loadActivity(), 300); });
  aKind.addEventListener('change', () => void loadActivity());
  aPanel.querySelector('[data-activity-refresh]')!.addEventListener('click', () => void loadActivity());
  // 工作坊與實驗室
  const sPanel = document.querySelector<HTMLElement>('[data-signups-panel]')!;
  const sBox = sPanel.querySelector<HTMLElement>('[data-signup-events]')!;
  const sStatus = sPanel.querySelector<HTMLElement>('[data-signups-status]')!;
  sPanel.querySelector<HTMLAnchorElement>('[data-signup-link]')!.href = `${base}signup/`;
  type SEvent = { id: string; kind: string; title: string; startsAt?: string; endsAt?: string; place: string; capacity: number; taken: number; waitlistCapacity: number; waitlisted: number; opensAt: string; closesAt?: string; note: string; open: boolean };
  type SPerson = { event: string; userId: string; name: string; nickname: string; account: string; email: string; source: string; status: string; at: string; checkedIn?: boolean };
  const hm = new Intl.DateTimeFormat('zh-TW', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: 'Asia/Taipei' });
  const toLocal = (iso?: string) => (iso ? new Date(new Date(iso).getTime() + 8 * 3600_000).toISOString().slice(0, 16) : '');
  const fromLocal = (v: string) => (v ? new Date(`${v}:00+08:00`).toISOString() : null);
  const SOURCE: Record<string, string> = { site: '報名網站', game: '遊戲內', admin: '後台' };
  const PSTATUS: Record<string, string> = { confirmed: '正取', waitlist: '候補', no_show: '沒來' };
  async function signupCall(path: string, body: object) {
    const r = await request(path, readToken(), body).catch(() => null);
    if (!r?.ok) { const { error } = await r?.json().catch(() => ({})) ?? {}; sStatus.textContent = error === 'participant_unavailable' ? '找不到這個帳號。' : error === 'already_in_group' ? '這個人已報名同類型的其他場次。' : '操作失敗，請重試。'; return false; }
    return true;
  }
  sPanel.querySelector<HTMLFormElement>('[data-notify-form]')!.addEventListener('submit', async (ev) => {
    ev.preventDefault();
    const form = ev.currentTarget as HTMLFormElement;
    const field = (n: string) => form.elements.namedItem(n) as HTMLInputElement;
    const audience = field('audience').value;
    if (audience === 'all' && !confirm('要發送給「全部參加者」嗎？每個人的手機都會收到。')) return;
    const r = await request('/api/admin/notify', readToken(), { audience, title: field('title').value, body: field('body').value }).catch(() => null);
    if (!r?.ok) { sStatus.textContent = '發送失敗，請檢查標題與內文長度。'; return; }
    const { recipients } = await r.json() as { recipients: number };
    sStatus.textContent = `已發送給 ${recipients} 人（站內通知；已開啟推播的手機會同時收到）。`;
    field('title').value = ''; field('body').value = '';
  });
  async function loadSignups() {
    sStatus.textContent = '讀取中…';
    try {
      const r = await request('/api/admin/signups', readToken());
      if (!r.ok) throw new Error('signups');
      const { events, people } = await r.json() as { events: SEvent[]; people: SPerson[] };
      sBox.replaceChildren(...events.map((e) => {
        const card = document.createElement('article');
        card.className = 'signup-event';
        const list = people.filter((p) => p.event === e.id);
        const when = e.startsAt ? `${hm.format(new Date(e.startsAt))}${e.endsAt ? `–${hm.format(new Date(e.endsAt)).slice(-5)}` : ''}` : '時間待定';
        card.innerHTML = `<header><div><p class="signup-kind"></p><h3></h3><p class="signup-when"></p></div><strong class="signup-count"></strong></header>
          <details class="signup-edit"><summary>編輯場次資訊</summary><form>
            <label>名稱<input name="title" required /></label><label>地點<input name="place" /></label>
            <label>開始<input name="startsAt" type="datetime-local" /></label><label>結束<input name="endsAt" type="datetime-local" /></label>
            <label>名額<input name="capacity" type="number" min="0" required /></label><label>候補名額<input name="waitlist" type="number" min="0" required /></label><label>開放報名<input name="opensAt" type="datetime-local" required /></label>
            <label>截止報名<input name="closesAt" type="datetime-local" /></label><label class="wide">說明<input name="note" /></label>
            <button class="admin-action" type="submit">儲存</button></form></details>
          <table class="console-table signup-table"><thead><tr><th>姓名</th><th>暱稱</th><th>Email</th><th>狀態</th><th>來源</th><th>時間</th><th></th></tr></thead><tbody></tbody></table>
          <form class="signup-add"><input name="account" placeholder="輸入帳號（KKTIX-… 或 MANUAL-…）手動加入" required /><button class="admin-secondary" type="submit">加入</button></form>`;
        card.querySelector('.signup-kind')!.textContent = e.kind === 'lab' ? '實驗室參訪' : '工作坊';
        card.querySelector('h3')!.textContent = e.title;
        card.querySelector('.signup-when')!.textContent = `${when}${e.place ? `・${e.place}` : ''}${e.open ? '・報名中' : '・未開放報名'}`;
        card.querySelector('.signup-count')!.textContent = `${e.taken}／${e.capacity}${e.waitlistCapacity ? `・候補 ${e.waitlisted}／${e.waitlistCapacity}` : ''}`;
        const form = card.querySelector<HTMLFormElement>('.signup-edit form')!;
        const f = (n: string) => form.elements.namedItem(n) as HTMLInputElement;
        f('title').value = e.title; f('place').value = e.place; f('startsAt').value = toLocal(e.startsAt); f('endsAt').value = toLocal(e.endsAt);
        f('capacity').value = String(e.capacity); f('waitlist').value = String(e.waitlistCapacity); f('opensAt').value = toLocal(e.opensAt); f('closesAt').value = toLocal(e.closesAt); f('note').value = e.note;
        form.addEventListener('submit', async (ev) => {
          ev.preventDefault();
          if (await signupCall(`/api/admin/signup-events/${encodeURIComponent(e.id)}`, { title: f('title').value, place: f('place').value, startsAt: fromLocal(f('startsAt').value), endsAt: fromLocal(f('endsAt').value), capacity: Number(f('capacity').value), waitlistCapacity: Number(f('waitlist').value), opensAt: fromLocal(f('opensAt').value), closesAt: fromLocal(f('closesAt').value), note: f('note').value })) { await loadSignups(); sStatus.textContent = `已更新「${f('title').value}」。`; }
        });
        const body = card.querySelector('tbody')!;
        // Waitlist people are listed in the order they will be promoted.
        const order = { confirmed: 0, waitlist: 1, no_show: 2 } as Record<string, number>;
        list.sort((a, b) => (order[a.status] ?? 3) - (order[b.status] ?? 3));
        body.replaceChildren(...(list.length ? list.map((p, i) => {
          const tr = document.createElement('tr');
          const rank = p.status === 'waitlist' ? ` 第 ${list.filter((q, j) => q.status === 'waitlist' && j <= i).length} 位` : '';
          for (const v of [p.name, p.nickname || '-', p.email || '-', `${PSTATUS[p.status] ?? p.status}${rank}${p.checkedIn ? '・已到' : ''}`, SOURCE[p.source] ?? p.source, hm.format(new Date(p.at))]) { const td = document.createElement('td'); td.textContent = v; tr.append(td); }
          const td = document.createElement('td');
          if (p.status === 'confirmed') {
            const absent = document.createElement('button');
            absent.type = 'button'; absent.className = 'activity-delete'; absent.textContent = '沒來';
            absent.addEventListener('click', async () => {
              const next = e.waitlisted > 0 ? `會釋出名額並通知候補第一位。` : '候補名單目前沒有人。';
              if (!confirm(`標記「${p.name}」沒來？${next}`)) return;
              const r = await request('/api/admin/signups/no-show', readToken(), { event: e.id, userId: p.userId }).catch(() => null);
              if (!r?.ok) { sStatus.textContent = '操作失敗，請重試。'; return; }
              const { promoted } = await r.json() as { promoted: number };
              await loadSignups();
              sStatus.textContent = promoted ? `已標記沒來，並通知候補遞補 ${promoted} 人。` : '已標記沒來。';
            });
            td.append(absent, ' ');
          }
          const del = document.createElement('button');
          del.type = 'button'; del.className = 'activity-delete'; del.textContent = '移除';
          del.addEventListener('click', async () => { if (confirm(`將「${p.name}」從「${e.title}」移除？`) && await signupCall('/api/admin/signups', { event: e.id, userId: p.userId, remove: true })) { await loadSignups(); sStatus.textContent = `已移除「${p.name}」。`; } });
          td.append(del); tr.append(td);
          return tr;
        }) : [Object.assign(document.createElement('tr'), { innerHTML: '<td colspan="7">尚無報名。</td>' })]));
        card.querySelector<HTMLFormElement>('.signup-add')!.addEventListener('submit', async (ev) => {
          ev.preventDefault();
          const input = (ev.currentTarget as HTMLFormElement).elements.namedItem('account') as HTMLInputElement;
          if (await signupCall('/api/admin/signups', { event: e.id, account: input.value })) { await loadSignups(); sStatus.textContent = '已加入。'; }
        });
        return card;
      }));
      const pick = sPanel.querySelector<HTMLSelectElement>('[data-notify-form] select')!;
      const prev = pick.value;
      pick.replaceChildren(new Option('全部參加者', 'all'), ...events.flatMap((e) => [new Option(`${e.title}・正取`, `event:${e.id}`), ...(e.waitlistCapacity ? [new Option(`${e.title}・候補`, `event:${e.id}:waitlist`)] : [])]));
      if ([...pick.options].some((o) => o.value === prev)) pick.value = prev;
      sStatus.textContent = '';
    } catch {
      sStatus.textContent = '無法讀取報名資料。';
    }
  }
  // 帳號與權限
  const TEAMS = ['召組', '議程組', '機動組', '設計組', '行銷組', '財務組', '攝影組'];
  const acPanel = document.querySelector<HTMLElement>('[data-accounts-panel]')!;
  const acRows = acPanel.querySelector<HTMLElement>('[data-account-rows]')!;
  const acStatus = acPanel.querySelector<HTMLElement>('[data-accounts-status]')!;
  const acCreate = acPanel.querySelector<HTMLFormElement>('[data-account-create]')!;
  const linkBox = acPanel.querySelector<HTMLElement>('[data-account-link]')!;
  const chips = (selected: string[], name: string) => TEAMS.map((t) => `<label class="team-chip"><input type="checkbox" name="${name}" value="${t}"${selected.includes(t) ? ' checked' : ''} /><span>${t}</span></label>`).join('');
  acPanel.querySelector('[data-team-chips]')!.innerHTML = chips([], 'team');
  type Account = { userId: string; name: string; nickname: string; account: string; role: string; super: boolean; teams: string[]; active: boolean; card: string; qxp: number; hasPassword: boolean };
  const AC_ERR: Record<string, string> = { super_admin_only: '只有總管理員可以建立帳號或產生連結。', invalid_nickname: '暱稱需 1–20 字，且不能包含 @ < >。', invalid_teams: '請至少選一個工作組。', nickname_taken: '這個暱稱已經有人使用。', cannot_disable_self: '不能停用自己的帳號。', super_admin_protected: '不能修改總管理員帳號。' };
  const loginUrl = (serial: string) => `${location.origin}${base}b/?c=${serial}`;
  function showLink(label: string, serial: string) {
    linkBox.hidden = false;
    linkBox.querySelector('[data-account-link-label]')!.textContent = label;
    linkBox.querySelector('[data-account-link-url]')!.textContent = loginUrl(serial);
  }
  linkBox.querySelector('[data-account-link-copy]')!.addEventListener('click', async () => {
    try { await navigator.clipboard.writeText(linkBox.querySelector('[data-account-link-url]')!.textContent ?? ''); acStatus.textContent = '已複製登入連結。'; } catch { acStatus.textContent = '無法自動複製，請手動選取連結。'; }
  });
  async function accountCall(path: string, body: object) {
    const r = await request(path, readToken(), body).catch(() => null);
    const json = await r?.json().catch(() => ({})) ?? {};
    if (!r?.ok) { acStatus.textContent = AC_ERR[json.error] ?? '操作失敗，請重試。'; return null; }
    return json;
  }
  acCreate.addEventListener('submit', async (ev) => {
    ev.preventDefault();
    const data = new FormData(acCreate);
    const nickname = String(data.get('nickname') ?? '').trim();
    const res = await accountCall('/api/admin/crew-cards', { nickname, teams: data.getAll('team').map(String) });
    if (!res) return;
    acCreate.reset();
    showLink(`「${nickname}」的登入連結（請私下傳給本人）：`, res.serial);
    await loadAccounts();
    acStatus.textContent = `已建立「${nickname}」。`;
  });
  const actRows = acPanel.querySelector<HTMLElement>('[data-action-rows]')!;
  const actStamp = new Intl.DateTimeFormat('zh-TW', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23', timeZone: 'Asia/Taipei' });
  async function loadActions() {
    const r = await request('/api/admin/staff-actions', readToken()).catch(() => null);
    if (!r?.ok) return;
    const list = await r.json() as { at: string; actor: string; method: string; path: string; status: number; detail: string }[];
    actRows.replaceChildren(...(list.length ? list.map((x) => {
      const tr = document.createElement('tr');
      for (const v of [actStamp.format(new Date(x.at)), x.actor, `${x.method} ${x.path}`, x.status < 400 ? '成功' : `失敗 ${x.status}`, x.detail]) { const td = document.createElement('td'); td.textContent = v; tr.append(td); }
      return tr;
    }) : [Object.assign(document.createElement('tr'), { innerHTML: '<td colspan="5">尚無操作紀錄。</td>' })]));
  }
  acPanel.querySelector('[data-actions-refresh]')!.addEventListener('click', () => void loadActions());
  async function loadAccounts() {
    acStatus.textContent = '讀取中…';
    try {
      const [r, session] = await Promise.all([
        request('/api/admin/accounts', readToken()),
        request('/api/auth/session', readToken()),
      ]);
      const canEditTeams = session.ok && (await session.json()).super === true;
      if (!r.ok) throw new Error('accounts');
      const list: Account[] = await r.json();
      acRows.replaceChildren(...list.map((a) => {
        const tr = document.createElement('tr');
        if (!a.active) tr.className = 'is-inactive';
        const role = a.super ? '總管理員' : a.role === 'admin' ? '管理員' : a.teams.length ? '工作人員' : '工作人員（共用）';
        const cell = (text: string) => { const td = document.createElement('td'); td.textContent = text; tr.append(td); return td; };
        const url = (id: string) => `/api/admin/accounts/${encodeURIComponent(id)}`;
        cell(a.nickname || a.name);
        cell(role);
        // 工作組: dropdown with checkboxes, saved on change.
        const teamTd = document.createElement('td');
        if (canEditTeams && a.teams.length && !a.super) {
          const dd = document.createElement('details');
          dd.className = 'team-dropdown';
          dd.innerHTML = `<summary></summary><div>${TEAMS.map((t) => `<label><input type="checkbox" value="${t}"${a.teams.includes(t) ? ' checked' : ''} /> ${t}</label>`).join('')}</div>`;
          dd.querySelector('summary')!.textContent = a.teams.join('、');
          dd.addEventListener('change', async () => {
            const teams = [...dd.querySelectorAll<HTMLInputElement>('input:checked')].map((x) => x.value);
            if (!teams.length) { acStatus.textContent = '至少要選一個工作組。'; return; }
            dd.querySelector('summary')!.textContent = teams.join('、');
            if (await accountCall(url(a.userId), { teams })) acStatus.textContent = `已更新「${a.nickname}」的工作組。`;
          });
          teamTd.append(dd);
        } else teamTd.textContent = a.teams.join('、') || '-';
        tr.append(teamTd);
        cell(a.card || '-');
        cell(a.hasPassword ? '已設定' : '未設定');
        cell(String(a.qxp));
        cell(a.active ? '啟用' : '停用');
        const ops = document.createElement('td');
        ops.className = 'account-ops';
        const btn = (label: string, cls: string, fn: () => void) => { const b = document.createElement('button'); b.type = 'button'; b.className = cls; b.textContent = label; b.addEventListener('click', fn); ops.append(b); };
        if (!a.super) {
          btn('改名稱', 'admin-secondary', async () => {
            const nickname = prompt('新的暱稱（1–20 字）', a.nickname || a.name)?.trim();
            if (nickname && nickname !== a.nickname && await accountCall(url(a.userId), { nickname })) { await loadAccounts(); acStatus.textContent = `已改名為「${nickname}」。`; }
          });
          if (a.teams.length) btn('產生新連結', 'admin-secondary', async () => {
            if (!confirm(`替「${a.nickname}」產生新的登入連結？他目前的吊牌或舊連結會失效。`)) return;
            const res = await accountCall(url(a.userId), { newLink: true });
            if (res) { showLink(`「${a.nickname}」的新登入連結（舊的吊牌／連結已失效）：`, res.serial); await loadAccounts(); }
          });
          if (a.hasPassword) btn('重設密碼', 'admin-secondary', async () => {
            if (!confirm(`重設「${a.nickname || a.name}」的後台密碼？他下次用電腦或平板開啟連結時需要重新設定。`)) return;
            if (await accountCall(url(a.userId), { resetPassword: true })) { await loadAccounts(); acStatus.textContent = '已重設密碼。'; }
          });
          btn(a.active ? '停用' : '啟用', a.active ? 'activity-delete' : 'admin-secondary', async () => {
            if (a.active && !confirm(`停用「${a.nickname || a.name}」？他將無法登入。`)) return;
            if (await accountCall(url(a.userId), { active: !a.active })) await loadAccounts();
          });
        }
        tr.append(ops);
        return tr;
      }));
      void loadActions();
      acStatus.textContent = `共 ${list.length} 個帳號。`;
    } catch {
      acStatus.textContent = '無法讀取帳號。';
    }
  }
  // 大會公告
  const nPanel = document.querySelector<HTMLElement>('[data-notices-panel]')!;
  const nList = nPanel.querySelector<HTMLElement>('[data-notice-list]')!;
  const nStatus = nPanel.querySelector<HTMLElement>('[data-notices-status]')!;
  const nForm = nPanel.querySelector<HTMLFormElement>('[data-notice-form]')!;
  type Notice = { id: string; title: string; bodyMarkdown: string; publishedAt?: string; isPublished: boolean; isPinned: boolean; publishedByDisplayName: string };
  const nWhen = new Intl.DateTimeFormat('zh-TW', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: 'Asia/Taipei' });
  async function patchNotice(id: string, body: object) {
    const r = await request(`/api/staff/announcements/${encodeURIComponent(id)}`, readToken(), body, 'PATCH').catch(() => null);
    if (!r?.ok) { nStatus.textContent = '更新失敗，請重試。'; return; }
    await loadNotices();
  }
  let noticeSeq = 0;
  async function loadNotices() {
    const seq = ++noticeSeq; // a slower, older response must not overwrite a newer one
    try {
      const r = await request('/api/staff/announcements', readToken());
      if (!r.ok) throw new Error('notices');
      const list = await r.json() as Notice[];
      if (seq !== noticeSeq) return;
      nList.replaceChildren(...(list.length ? list.map((n) => {
        const card = document.createElement('article');
        card.className = `notice-admin${n.isPublished ? '' : ' is-off'}`;
        card.innerHTML = '<header><div><p class="notice-admin-meta"></p><h3></h3></div><div class="notice-admin-ops"></div></header><p class="notice-admin-body"></p>';
        card.querySelector('.notice-admin-meta')!.textContent = `${n.isPublished ? '已發布' : '已下架'}${n.isPinned ? '・置頂' : ''}・${n.publishedByDisplayName}${n.publishedAt ? `・${nWhen.format(new Date(n.publishedAt))}` : ''}`;
        card.querySelector('h3')!.textContent = n.title;
        card.querySelector('.notice-admin-body')!.textContent = n.bodyMarkdown;
        const ops = card.querySelector('.notice-admin-ops')!;
        const btn = (label: string, cls: string, body: object, ask?: string) => { const b = document.createElement('button'); b.type = 'button'; b.className = cls; b.textContent = label; b.addEventListener('click', () => { if (!ask || confirm(ask)) void patchNotice(n.id, body); }); ops.append(b); };
        btn(n.isPinned ? '取消置頂' : '置頂', 'admin-secondary', { isPinned: !n.isPinned });
        btn(n.isPublished ? '下架' : '重新發布', n.isPublished ? 'activity-delete' : 'admin-secondary', { isPublished: !n.isPublished }, n.isPublished ? `下架「${n.title}」？參加者將看不到這則公告。` : undefined);
        return card;
      }) : [Object.assign(document.createElement('p'), { className: 'notice-admin-empty', textContent: '還沒有任何公告。' })]));
      nStatus.textContent = '';
    } catch { if (seq === noticeSeq) nStatus.textContent = '無法讀取公告。'; }
  }
  nForm.addEventListener('submit', async (ev) => {
    ev.preventDefault();
    const data = new FormData(nForm);
    const r = await request('/api/staff/announcements', readToken(), { title: String(data.get('title') ?? '').trim(), bodyMarkdown: String(data.get('body') ?? '').trim() }).catch(() => null);
    if (!r?.ok) { nStatus.textContent = '發布失敗：標題與內容都要填。'; return; }
    const created = await r.json() as Notice;
    if (data.get('pin')) await patchNotice(created.id, { isPinned: true });
    nForm.reset();
    await loadNotices();
    nStatus.textContent = `已發布「${created.title}」。`;
  });
  const wPanel = document.querySelector<HTMLElement>('[data-walkin-panel]')!;
  const syncParticipants = () => { const on = document.body.classList.contains('admin-signed-in'); wPanel.hidden = !on; nPanel.hidden = !on; pPanel.hidden = !on; aPanel.hidden = !on; sPanel.hidden = !on; acPanel.hidden = !on; oPanel.hidden = !on; cPanel.hidden = !on; };
  new MutationObserver(syncParticipants).observe(document.body, { attributes: true, attributeFilter: ['class'] });

  // Auto-sync while the console is on screen.
  setInterval(() => { if (active === 'console' && !consolePanel.hidden && !document.hidden) void loadConsole(); }, 10_000);

  const sync = () => {
    const signedIn = !feature.hidden;
    document.body.classList.toggle('admin-signed-in', signedIn);
    nav.hidden = !signedIn;
    consolePanel.hidden = !signedIn;
    // Below 1024px only the display console and 現場報名 (the on-site desk, used on tablets/phones) are offered.
    if (signedIn) select(agendaView || matchMedia('(min-width: 1024px)').matches ? active : active === 'walkin' ? 'walkin' : 'console');
  };
  new MutationObserver(sync).observe(feature, { attributes: true, attributeFilter: ['hidden'] });
  sync();
}
