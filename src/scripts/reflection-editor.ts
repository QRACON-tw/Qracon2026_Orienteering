import { request } from './checkin-api';

// Personal reflection editor, opened from a checked-in talk on the map (separate from the check-in QR flow).
export const reflectionFormHtml = (title: string) => `<form class="reflection" data-reflection>
  <p class="eyebrow">REFLECTION / 學習心得</p>
  <h3>${title}</h3>
  <p class="reflection-hint">100／300／500／800／1000 字（不含空白）可得 2／4／6／8／10 QXP，計分截止前可隨時修改。</p>
  <label class="sr-only" for="reflection-body">心得內容</label>
  <textarea id="reflection-body" name="body" rows="10" maxlength="5000" data-reflection-body></textarea>
  <p class="reflection-meta"><span data-reflection-count>0 字</span><span data-reflection-tier></span></p>
  <p class="reflection-message" role="status" data-reflection-message>載入中…</p>
  <button class="auth-submit" type="submit" data-reflection-save>儲存心得</button>
</form>`;

const tiers: [number, number][] = [[1000, 10], [800, 8], [500, 6], [300, 4], [100, 2]];
const errors: Record<string, string> = {
  reflection_too_short: '至少需要 100 字（不含空白）。',
  reflection_too_long: '內容超過 5000 字上限。',
  reflection_closed: '計分已截止，無法再修改。',
  checkin_required: '需先完成此議程簽到。',
  participant_unavailable: '此帳號無法撰寫心得。',
};

export async function mountReflection(form: HTMLFormElement, token: string, stationId: string) {
  const bodyField = form.querySelector<HTMLTextAreaElement>('[data-reflection-body]')!;
  const countEl = form.querySelector<HTMLElement>('[data-reflection-count]')!;
  const tierEl = form.querySelector<HTMLElement>('[data-reflection-tier]')!;
  const messageEl = form.querySelector<HTMLElement>('[data-reflection-message]')!;
  const saveButton = form.querySelector<HTMLButtonElement>('[data-reflection-save]')!;
  const path = `/api/stations/${encodeURIComponent(stationId)}/reflection`;

  function updateCount() {
    const chars = [...bodyField.value].filter((c) => !/\s/u.test(c)).length;
    const points = tiers.find(([min]) => chars >= min)?.[1] ?? 0;
    const next = [...tiers].reverse().find(([min]) => chars < min);
    countEl.textContent = `${chars} 字`;
    tierEl.textContent = points
      ? `目前 ${points} QXP${next ? `，再 ${next[0] - chars} 字可得 ${next[1]} QXP` : '（最高級）'}`
      : `再 ${100 - chars} 字可得 2 QXP`;
  }

  saveButton.disabled = true;
  try {
    const response = await request(path, token);
    if (!response.ok) throw new Error('load');
    const view = await response.json();
    bodyField.value = view.body ?? '';
    bodyField.readOnly = saveButton.disabled = !view.editable;
    saveButton.hidden = !view.editable;
    messageEl.textContent = view.editable ? '' : view.checkedIn ? '計分已截止，心得僅供檢視。' : '需先完成此議程簽到才能撰寫心得。';
    updateCount();
  } catch {
    messageEl.textContent = '暫時無法載入心得，請稍後再試。';
    return;
  }
  bodyField.addEventListener('input', updateCount);
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (saveButton.disabled) return;
    saveButton.disabled = true;
    messageEl.textContent = '儲存中…';
    try {
      const saved = await request(path, token, { body: bodyField.value }, 'PUT');
      if (saved.ok) {
        const v = await saved.json();
        messageEl.textContent = `已儲存，${v.charCount} 字，獲得 ${v.points} QXP。`;
      } else if (saved.status === 401) {
        messageEl.textContent = '登入已逾時，請重新登入。';
      } else {
        const { error } = await saved.json().catch(() => ({ error: '' }));
        messageEl.textContent = errors[error] ?? '暫時無法儲存，請稍後再試。';
      }
    } catch {
      messageEl.textContent = '暫時無法儲存，請稍後再試。';
    } finally {
      saveButton.disabled = false;
    }
  });
}
