// Admin 參與紀錄與抽獎: prize setup (name + photo) and every attendee's QXP / level / tickets / weight.
import { readToken, request } from './checkin-api';
import { apiOrigin, loadEntrants, loadPrizes, prizeImageUrl, type Entrant, type Prize } from './lottery-api';

const panel = document.querySelector<HTMLElement>('[data-lottery-panel]');
if (panel) {
  const list = panel.querySelector<HTMLElement>('[data-prize-list]')!;
  const rows = panel.querySelector<HTMLElement>('[data-entrants-rows]')!;
  const search = panel.querySelector<HTMLInputElement>('[data-entrants-search]')!;
  const status = panel.querySelector<HTMLElement>('[data-lottery-status]')!;
  let entrants: Entrant[] = [];

  function prizeCard(p: Prize, index: number) {
    const card = document.createElement('article');
    card.className = 'prize-card';
    const winners = p.draws.filter((d) => d.status === 'won');
    card.innerHTML = `<p class="prize-rank"></p><div class="prize-photo"></div>
      <label>獎品名稱<input type="text" maxlength="80" data-name /></label>
      <label class="file-drop prize-upload"><input type="file" accept="image/png,image/jpeg,image/webp" data-photo /><strong>上傳照片</strong><span>PNG／JPG／WebP，5MB 以內</span></label>
      <div class="admin-actions"><button class="admin-action" type="button" data-save>儲存</button><button class="admin-secondary" type="button" data-delete>刪除</button></div>
      <ol class="prize-draws"></ol>`;
    card.querySelector('.prize-rank')!.textContent = `PRIZE ${String(index + 1).padStart(2, '0')}`;
    const photo = card.querySelector<HTMLElement>('.prize-photo')!;
    if (p.hasImage) { const img = new Image(); img.src = prizeImageUrl(p.id); img.alt = p.name; photo.append(img); } else photo.textContent = '尚未上傳照片';
    const name = card.querySelector<HTMLInputElement>('[data-name]')!;
    name.value = p.name;
    const draws = card.querySelector<HTMLElement>('.prize-draws')!;
    for (const d of p.draws) {
      const li = document.createElement('li');
      li.textContent = `${d.drawnAt} ${d.name}${d.card ? `（${d.card}）` : ''}・權重 ${d.weight}／${d.totalWeight}${d.status === 'forfeit' ? '・不在場重抽' : '・中獎'}`;
      if (d.status === 'forfeit') li.classList.add('is-forfeit');
      draws.append(li);
    }
    if (!p.draws.length) draws.insertAdjacentHTML('beforeend', '<li class="is-forfeit">尚未抽出</li>');
    else if (winners.length) card.classList.add('is-drawn');
    card.querySelector('[data-save]')!.addEventListener('click', async () => {
      const r = await request('/api/admin/lottery/prizes', readToken(), { id: p.id, name: name.value, position: index }).catch(() => null);
      status.textContent = r?.ok ? `已儲存「${name.value.trim()}」。` : '儲存失敗：名稱不可空白。';
    });
    card.querySelector('[data-delete]')!.addEventListener('click', async () => {
      if (!confirm(`刪除獎品「${p.name}」？抽獎紀錄也會一起刪除。`)) return;
      await request(`/api/admin/lottery/prizes/${p.id}`, readToken(), undefined, 'DELETE').catch(() => null);
      void refresh();
    });
    card.querySelector<HTMLInputElement>('[data-photo]')!.addEventListener('change', async (event) => {
      const file = (event.target as HTMLInputElement).files?.[0];
      if (!file) return;
      status.textContent = '上傳中…';
      const r = await fetch(`${apiOrigin()}/api/admin/lottery/prizes/${p.id}/image`, { method: 'PUT', body: file, credentials: 'omit', headers: { Authorization: `Bearer ${readToken()}`, 'Content-Type': 'application/octet-stream' } }).catch(() => null);
      status.textContent = r?.ok ? '照片已更新。' : '上傳失敗：請用 5MB 以內的 PNG、JPG 或 WebP。';
      void refresh();
    });
    return card;
  }

  function renderEntrants() {
    const q = search.value.trim().toLowerCase();
    const shown = q ? entrants.filter((e) => [e.name, e.account, e.card].some((v) => v.toLowerCase().includes(q))) : entrants;
    rows.replaceChildren(...shown.map((e) => {
      const tr = document.createElement('tr');
      for (const v of [e.name, e.card || '-', String(e.qxp), e.level, String(e.tickets), String(e.wins), e.weight.toFixed(2)]) {
        const td = document.createElement('td');
        td.textContent = v;
        tr.append(td);
      }
      return tr;
    }));
  }

  async function refresh() {
    try {
      const [prizes, people] = await Promise.all([loadPrizes(), loadEntrants()]);
      list.replaceChildren(...prizes.map(prizeCard));
      if (!prizes.length) list.innerHTML = '<p class="prize-empty">還沒有獎品，按「新增獎品」建立。</p>';
      entrants = people;
      renderEntrants();
      const tickets = people.reduce((sum, e) => sum + e.tickets, 0);
      status.textContent ||= `${people.length} 人參與・共 ${tickets} 張抽獎券`;
    } catch {
      status.textContent = '無法讀取抽獎資料。';
    }
  }
  panel.querySelector('[data-prize-add]')!.addEventListener('click', async () => {
    const count = list.querySelectorAll('.prize-card').length;
    const r = await request('/api/admin/lottery/prizes', readToken(), { name: `大獎 ${count + 1}`, position: count }).catch(() => null);
    status.textContent = r?.ok ? '已新增獎品，請填名稱並上傳照片。' : '新增失敗。';
    void refresh();
  });
  search.addEventListener('input', renderEntrants);
  new MutationObserver(() => { if (!panel.hidden && !panel.classList.contains('is-off')) { status.textContent = ''; void refresh(); } })
    .observe(panel, { attributes: true, attributeFilter: ['hidden', 'class'] });
  const sync = () => { panel.hidden = !document.body.classList.contains('admin-signed-in'); };
  new MutationObserver(sync).observe(document.body, { attributes: true, attributeFilter: ['class'] });
  sync();
}
