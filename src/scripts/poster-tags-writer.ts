// Admin phone page: write a poster's NFC tag. Each write issues a new tag serial (old tags keep working).
import { base, readToken, request } from './checkin-api';

const status = document.querySelector<HTMLElement>('[data-status]')!;
const token = readToken('qracon.worker.session') || readToken();
const hasNfc = 'NDEFReader' in window;
if (!token) status.textContent = '請先在地圖頁以管理員帳號登入。';
else if (!hasNfc) status.textContent = '這支手機的瀏覽器不支援網頁寫入 NFC，請改用 Android 的 Chrome。';

document.querySelectorAll<HTMLButtonElement>('[data-poster]').forEach((button) => button.addEventListener('click', async () => {
  if (!hasNfc || !token) return;
  const poster = button.dataset.poster!;
  document.querySelectorAll<HTMLButtonElement>('[data-poster]').forEach((b) => { b.disabled = true; });
  status.textContent = '產生標籤中…';
  try {
    const response = await request(`/api/admin/poster-tags/${poster}`, token, {});
    if (response.status === 401 || response.status === 403) { status.textContent = '需要管理員帳號。'; return; }
    if (!response.ok) throw new Error('tag');
    const { serial } = await response.json() as { serial: string };
    status.textContent = `請將空白標籤靠近手機背面，寫入海報 ${poster}…`;
    const Writer = (window as unknown as { NDEFReader: new () => { write(m: { records: { recordType: string; data: string }[] }, o?: { overwrite?: boolean }): Promise<void> } }).NDEFReader;
    await new Writer().write({ records: [{ recordType: 'url', data: `${location.origin}${base}p/?t=${serial}` }] }, { overwrite: true });
    status.textContent = `海報 ${poster} 的標籤寫入完成。`;
    button.classList.add('is-done');
    void syncWritten();
  } catch {
    status.textContent = '寫入失敗，請確認是空白或可覆寫的 NFC 標籤，再試一次。';
  } finally {
    document.querySelectorAll<HTMLButtonElement>('[data-poster]').forEach((b) => { b.disabled = false; });
  }
}));

// Posters that already have a tag in the database are marked green (shared across phones, refreshed every
// 5 s) so two people don't write the same poster at once.
async function syncWritten() {
  if (!token) return;
  try {
    const response = await request('/api/admin/poster-tags', token);
    if (!response.ok) return;
    const tags = await response.json() as { posterId: string; serial: string }[];
    const counts = new Map<string, number>();
    for (const tag of tags) counts.set(tag.posterId, (counts.get(tag.posterId) ?? 0) + 1);
    document.querySelectorAll<HTMLButtonElement>('[data-poster]').forEach((b) => {
      const n = counts.get(b.dataset.poster!) ?? 0;
      b.classList.toggle('is-written', n > 0);
      b.dataset.count = n > 1 ? `已寫 ${n} 張` : n === 1 ? '已寫入' : '';
    });
  } catch { /* try again next tick */ }
}
void syncWritten();
window.setInterval(() => void syncWritten(), 5000);
