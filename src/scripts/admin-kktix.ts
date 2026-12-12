// Admin: import the KKTIX attendee export (decision 10). Card and poster-tag writing moved to phones.
import { readToken } from './checkin-api';

const feature = document.querySelector<HTMLElement>('[data-feature-panel]');
const panel = document.querySelector<HTMLElement>('[data-kktix-panel]');
if (feature && panel) {
  const status = panel.querySelector<HTMLElement>('[data-kktix-status]')!;
  const file = panel.querySelector<HTMLInputElement>('[data-kktix-file]')!;
  const fileName = panel.querySelector<HTMLElement>('[data-kktix-filename]')!;
  const apiOrigin = () => { const configured = (import.meta.env.PUBLIC_API_BASE_URL ?? '').trim(); return configured === 'same-origin' || !configured ? location.origin : new URL(configured).origin; };
  file.addEventListener('change', () => { fileName.textContent = file.files?.[0]?.name ?? '尚未選擇檔案（.xlsx）'; });

  panel.querySelector('[data-kktix-upload]')!.addEventListener('click', async () => {
    const chosen = file.files?.[0];
    if (!chosen) { status.textContent = '請先選擇 .xlsx 檔案。'; return; }
    if (!confirm('新名單會完全取代舊名單：不在這份檔案裡的 KKTIX 參加者會被移除（帳號停用、QR 卡失效）。確定匯入？')) return;
    status.textContent = '匯入中…';
    try {
      const response = await fetch(new URL('/api/admin/kktix/import', apiOrigin()), {
        method: 'POST', body: chosen, credentials: 'omit', redirect: 'error', cache: 'no-store',
        headers: { Authorization: `Bearer ${readToken()}`, 'Content-Type': 'application/octet-stream', Accept: 'application/json' },
      });
      const body = await response.json().catch(() => ({}));
      status.textContent = response.ok
        ? `已匯入 ${body.rows} 筆（新增 ${body.created}、更新 ${body.updated}${body.removed ? `、移除舊名單 ${body.removed} 人` : ''}）。${body.vouchers ? `餐卷 ${body.vouchers} 張已併入對應的人${body.unmatchedVouchers ? `，其中 ${body.unmatchedVouchers} 張找不到對應的人，請到總表手動設定午餐` : ''}。` : ''}`
        : body.error === 'invalid_kktix_file' ? '檔案格式不符，請上傳 KKTIX 匯出的 .xlsx。' : '匯入失敗，請重試。';
      file.value = '';
      fileName.textContent = '尚未選擇檔案（.xlsx）';
    } catch {
      status.textContent = '匯入失敗，請重試。';
    }
  });

  const sync = () => { panel.hidden = feature.hidden; };
  new MutationObserver(sync).observe(feature, { attributes: true, attributeFilter: ['hidden'] });
  sync();
}
