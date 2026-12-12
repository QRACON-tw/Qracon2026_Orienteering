// Staff 加購 (super admin): create an on-site ticket and, optionally, a lunch voucher for it in one step.
// Scanning an existing attendee for a voucher add-on is handled by participate.ts on the same page.
import { artQrSvg } from './qr-art';
import { readToken, request } from './checkin-api';

const $ = <T extends HTMLElement>(selector: string) => document.querySelector<T>(selector)!;
const form = $<HTMLFormElement>('[data-addon-form]');
const made = $('[data-addon-made]');
const result = $('[data-addon-result]');
const qrBox = $('[data-addon-qr]');
const account = $('[data-addon-account]');
const token = readToken('qracon.worker.session') || readToken();

const ERRORS: Record<string, string> = {
  invalid_name: '姓名或暱稱格式不對。',
  nickname_taken: '這個暱稱已經有人使用。',
  forbidden: '只有總管理員可以建立現場票。',
};

form.addEventListener('submit', async (event) => {
  event.preventDefault();
  if (!token) return;
  const data = Object.fromEntries(new FormData(form)) as Record<string, string>;
  const wantLunch = data.lunch === 'on';
  const submit = form.querySelector<HTMLButtonElement>('button[type="submit"]')!;
  submit.disabled = true;
  try {
    const response = await request('/api/admin/attendees', token, { name: data.name, nickname: data.nickname, ticketType: data.ticketType, email: data.email });
    if (!response.ok) {
      const { error } = await response.json().catch(() => ({ error: '' }));
      alert(ERRORS[error] ?? '建立失敗，請再試一次。');
      return;
    }
    const created = await response.json() as { userId: string; account: string; qr: string };
    let lunchNote = '';
    if (wantLunch) {
      const lunch = await request('/api/worker/participation', token, { userId: created.userId, target: 'lunch-addon', action: 'purchase' }).catch(() => null);
      lunchNote = lunch?.ok ? '，已登記加購餐券' : '，但餐券登記失敗，請到「餐券加購」補登';
    }
    result.textContent = `已建立 ${data.name} 的現場票${lunchNote}。請讓對方用這個 QR Code 報到。`;
    account.textContent = `${created.account}・${data.ticketType || '現場加入'}`;
    qrBox.innerHTML = artQrSvg(created.qr, { label: `${data.name} 的報到 QR Code` });
    form.hidden = true;
    made.hidden = false;
    form.reset();
  } catch {
    alert('連線失敗，請再試一次。');
  } finally {
    submit.disabled = false;
  }
});

$('[data-addon-again]').addEventListener('click', () => {
  made.hidden = true;
  form.hidden = false;
  form.querySelector<HTMLInputElement>('input[name="name"]')!.focus();
});
