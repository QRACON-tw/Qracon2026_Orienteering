import { readToken, request } from './checkin-api';

const feature = document.querySelector<HTMLElement>('[data-feature-panel]');
const panel = document.querySelector<HTMLElement>('[data-notes-panel]');
if (feature && panel) {
  const state = panel.querySelector<HTMLElement>('[data-notes-state]')!;
  const status = panel.querySelector<HTMLElement>('[data-notes-status]')!;
  const buttons = [...panel.querySelectorAll<HTMLButtonElement>('[data-notes-set]')];
  const show = (value: boolean) => { state.textContent = value ? '公開閱讀' : '僅限登入者'; };

  async function load() {
    try {
      const response = await request('/api/admin/notes/public', readToken());
      if (!response.ok) throw new Error('load');
      show((await response.json()).public);
      status.textContent = '';
    } catch {
      status.textContent = '無法讀取共編公開狀態。';
    }
  }

  for (const button of buttons) {
    button.addEventListener('click', async () => {
      buttons.forEach((b) => { b.disabled = true; });
      try {
        const response = await request('/api/admin/notes/public', readToken(), { public: button.dataset.notesSet === 'true' }, 'PUT');
        if (!response.ok) throw new Error('save');
        show((await response.json()).public);
        status.textContent = '已更新。';
      } catch {
        status.textContent = '更新失敗，請重試。';
      } finally {
        buttons.forEach((b) => { b.disabled = false; });
      }
    });
  }

  // Follow the admin session: the notes switch is visible whenever the feature panel is.
  const sync = () => {
    const visible = !feature.hidden;
    if (visible && panel.hidden) void load();
    panel.hidden = !visible;
  };
  new MutationObserver(sync).observe(feature, { attributes: true, attributeFilter: ['hidden'] });
  sync();
}
