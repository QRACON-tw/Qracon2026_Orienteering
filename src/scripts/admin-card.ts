// Staff card link opened on a computer/tablet: /admin/?card=<serial>. First time the holder sets an initial
// password; afterwards the card link + password signs in to the admin console.
import { request } from './checkin-api';

const params = new URLSearchParams(location.search);
const card = params.get('card') ?? '';
const form = document.querySelector<HTMLFormElement>('[data-card-login]');
if (card && form) {
  const normal = document.querySelector<HTMLElement>('[data-admin-login]');
  if (normal) normal.hidden = true;
  form.hidden = false;
  const $ = (s: string) => form.querySelector<HTMLElement>(s)!;
  const status = $('[data-card-status]');
  const field = (n: string) => form.elements.namedItem(n) as HTMLInputElement;
  let setup = false;
  const ERR: Record<string, string> = { not_staff_card: '這不是工作人員的登入連結，或帳號已停用。', invalid_credentials: '密碼錯誤。', weak_password: '密碼需 8–64 個字元。', password_already_set: '密碼已經設定過了，請重新整理後輸入密碼。', rate_limited: '嘗試次數太多，請稍後再試。' };
  void (async () => {
    const r = await request('/api/auth/staff-card', '', { card, probe: true }).catch(() => null);
    const body = await r?.json().catch(() => ({})) ?? {};
    if (!r?.ok) { status.textContent = ERR[body.error] ?? '無法確認登入連結，請重新整理。'; ($('[data-card-submit]') as HTMLButtonElement).disabled = true; return; }
    setup = body.needsSetup;
    $('[data-card-title]').textContent = `${body.nickname}，歡迎`;
    $('[data-card-hint]').textContent = setup ? '第一次在電腦或平板登入，請設定你的後台密碼。之後用同一個連結登入時輸入這組密碼。' : '請輸入你的後台密碼。忘記密碼請找總管理員重設。';
    $('[data-card-pw]').hidden = setup;
    $('[data-card-new]').hidden = !setup;
    $('[data-card-new2]').hidden = !setup;
    $('[data-card-submit]').textContent = setup ? '設定密碼並登入' : '登入後台';
    (setup ? field('newPassword') : field('password')).focus();
  })();
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    const payload: Record<string, string> = { card };
    if (setup) {
      if (field('newPassword').value !== field('newPassword2').value) { status.textContent = '兩次輸入的密碼不一樣。'; return; }
      payload.newPassword = field('newPassword').value;
    } else payload.password = field('password').value;
    status.textContent = '登入中…';
    const r = await request('/api/auth/staff-card', '', payload).catch(() => null);
    const body = await r?.json().catch(() => ({})) ?? {};
    if (!r?.ok) { status.textContent = ERR[body.error] ?? '登入失敗，請重試。'; return; }
    try {
      sessionStorage.setItem('qracon.session', body.token);
      localStorage.setItem('qracon.staff.session', body.token);
    } catch { /* admin page will ask again */ }
    location.replace(location.pathname);
  });
}

// 修改密碼 (signed-in staff/admin): current password + new password.
const pwDialog = document.querySelector<HTMLDialogElement>('[data-pw-dialog]');
const pwForm = document.querySelector<HTMLFormElement>('[data-pw-form]');
if (pwDialog && pwForm) {
  const pwStatus = pwForm.querySelector<HTMLElement>('[data-pw-status]')!;
  const f = (n: string) => pwForm.elements.namedItem(n) as HTMLInputElement;
  document.querySelector('[data-change-password]')?.addEventListener('click', () => { pwForm.reset(); pwStatus.textContent = ''; pwDialog.showModal(); });
  pwForm.querySelector('[data-pw-cancel]')!.addEventListener('click', () => pwDialog.close());
  pwForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (f('newPassword').value !== f('newPassword2').value) { pwStatus.textContent = '兩次輸入的新密碼不一樣。'; return; }
    let token = '';
    try { token = sessionStorage.getItem('qracon.session') || localStorage.getItem('qracon.staff.session') || ''; } catch { /* ignore */ }
    pwStatus.textContent = '更新中…';
    const r = await request('/api/me/password', token, { currentPassword: f('currentPassword').value, newPassword: f('newPassword').value }).catch(() => null);
    const body = await r?.json().catch(() => ({})) ?? {};
    if (!r?.ok) { pwStatus.textContent = body.error === 'invalid_credentials' ? '目前密碼錯誤。' : body.error === 'weak_password' ? '新密碼需 8–64 個字元。' : '更新失敗，請重試。'; return; }
    pwStatus.textContent = '';
    pwDialog.close();
    alert('密碼已更新，下次登入請使用新密碼。');
  });
}
