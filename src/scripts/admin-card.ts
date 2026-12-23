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
  const submit = form.querySelector<HTMLButtonElement>('[data-card-submit]')!;
  submit.disabled = true;
  const ERR: Record<string, string> = { not_staff_card: '這不是工作人員的登入連結，或帳號已停用。', invalid_credentials: '密碼錯誤。', invalid_nickname: '暱稱需 1–20 字，且不能包含 @ < >。', nickname_taken: '這個暱稱已經有人使用。', weak_password: '密碼需 8–64 個字元。', password_already_set: '密碼已經設定過了，請重新整理後輸入密碼。', rate_limited: '嘗試次數太多，請稍後再試。', setup_closed: '活動已結束，這張卡無法再設定初次密碼。需要使用請聯絡管理員。' };
  void (async () => {
    const r = await request('/api/auth/staff-card', '', { card, probe: true }).catch(() => null);
    const body = await r?.json().catch(() => ({})) ?? {};
    if (!r?.ok) { status.textContent = ERR[body.error] ?? '無法確認登入連結，請重新整理。'; return; }
    if (body.setupClosed) { status.textContent = ERR.setup_closed; return; }
    setup = body.needsSetup;
    $('[data-card-title]').textContent = body.nickname && !setup ? `${body.nickname}，歡迎` : '工作人員登入';
    $('[data-card-hint]').textContent = setup ? '第一次登入，請設定暱稱與密碼（8–64 個字元）。每台裝置第一次登入時輸入，之後 5 天內免密碼。' : '請輸入你的密碼。登入後這台裝置 5 天內免密碼；忘記密碼請找總管理員重設。';
    $('[data-card-pw]').hidden = setup;
    $('[data-card-nickname]').hidden = !setup;
    field('nickname').required = setup;
    $('[data-card-new]').hidden = !setup;
    $('[data-card-new2]').hidden = !setup;
    submit.textContent = setup ? '設定並登入' : '登入';
    submit.disabled = false;
    (setup ? field('nickname') : field('password')).focus();
  })();
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (submit.disabled) return;
    const payload: Record<string, string> = { card };
    if (setup) {
      if (field('newPassword').value !== field('newPassword2').value) { status.textContent = '兩次輸入的密碼不一樣。'; return; }
      payload.nickname = field('nickname').value.trim();
      payload.newPassword = field('newPassword').value;
    } else payload.password = field('password').value;
    submit.disabled = true;
    status.textContent = '登入中…';
    const r = await request('/api/auth/staff-card', '', payload).catch(() => null);
    const body = await r?.json().catch(() => ({})) ?? {};
    if (!r?.ok) { submit.disabled = false; status.textContent = ERR[body.error] ?? '登入失敗，請重試。'; return; }
    try {
      sessionStorage.setItem('qracon.session', body.token);
      localStorage.setItem('qracon.staff.session', body.token);
    } catch { /* admin page will ask again */ }
    // Phones go back to the map (staff tools are reached from there); computers and tablets stay in the console.
    location.replace(Math.min(screen.width, screen.height) < 600 ? location.pathname.replace(/admin\/?$/, '') : location.pathname);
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
