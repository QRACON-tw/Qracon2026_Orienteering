// Admin quiz editor: load a talk's questions, edit prompt / 2-4 options / correct answer / explanation, publish.
import { readToken, request } from './checkin-api';

type Question = { prompt: string; options: string[]; correctIndex: number; explanation: string };
const ERRORS: Record<string, string> = {
  invalid_question: '每題都要有題目，2～4 個不空白的選項，並選定正確答案。',
  station_unavailable: '找不到這場議程的簽到站。',
};
const feature = document.querySelector<HTMLElement>('[data-feature-panel]');
const panel = document.querySelector<HTMLElement>('[data-quiz-panel]');
if (feature && panel) {
  const station = panel.querySelector<HTMLSelectElement>('[data-quiz-station]')!;
  const list = panel.querySelector<HTMLOListElement>('[data-quiz-list]')!;
  const status = panel.querySelector<HTMLElement>('[data-quiz-status]')!;
  const path = () => `/api/admin/stations/${encodeURIComponent(station.value)}/quiz`;
  let seq = 0;

  function addQuestion(q: Question = { prompt: '', options: ['', ''], correctIndex: 0, explanation: '' }) {
    const li = document.createElement('li');
    const name = `quiz-correct-${seq++}`;
    li.innerHTML = `<label>題目<textarea data-prompt rows="2" maxlength="300"></textarea></label>
      <fieldset><legend>選項（點選正確答案）</legend><div data-options></div>
      <button class="admin-secondary" type="button" data-add-option>新增選項</button></fieldset>
      <label>解析<textarea data-explanation rows="2" maxlength="600"></textarea></label>
      <div class="admin-actions"><button class="admin-secondary" type="button" data-up>上移</button><button class="admin-secondary" type="button" data-remove>刪除此題</button></div>`;
    li.querySelector<HTMLTextAreaElement>('[data-prompt]')!.value = q.prompt;
    li.querySelector<HTMLTextAreaElement>('[data-explanation]')!.value = q.explanation;
    const box = li.querySelector<HTMLElement>('[data-options]')!;
    const addOption = (text: string, checked: boolean) => {
      if (box.children.length >= 4) return;
      const row = document.createElement('div');
      row.className = 'quiz-option';
      row.innerHTML = `<input type="radio" name="${name}" aria-label="正確答案" /><input type="text" maxlength="160" /><button class="admin-secondary" type="button" aria-label="移除選項">×</button>`;
      const [radio, input] = row.querySelectorAll('input');
      radio.checked = checked;
      input.value = text;
      row.querySelector('button')!.addEventListener('click', () => { if (box.children.length > 2) row.remove(); });
      box.append(row);
    };
    q.options.forEach((text, i) => addOption(text, i === q.correctIndex));
    li.querySelector('[data-add-option]')!.addEventListener('click', () => addOption('', false));
    li.querySelector('[data-remove]')!.addEventListener('click', () => li.remove());
    li.querySelector('[data-up]')!.addEventListener('click', () => { if (li.previousElementSibling) list.insertBefore(li, li.previousElementSibling); });
    list.append(li);
  }

  function collect(): Question[] {
    return [...list.children].map((li) => {
      const rows = [...li.querySelectorAll('.quiz-option')];
      return {
        prompt: li.querySelector<HTMLTextAreaElement>('[data-prompt]')!.value.trim(),
        options: rows.map((row) => row.querySelector<HTMLInputElement>('input[type=text]')!.value.trim()),
        correctIndex: rows.findIndex((row) => row.querySelector<HTMLInputElement>('input[type=radio]')!.checked),
        explanation: li.querySelector<HTMLTextAreaElement>('[data-explanation]')!.value.trim(),
      };
    });
  }

  async function load() {
    list.replaceChildren();
    status.textContent = '讀取中…';
    try {
      const response = await request(path(), readToken());
      if (!response.ok) throw new Error('load');
      const { questions } = await response.json() as { questions: Question[] };
      questions.forEach((q) => addQuestion(q));
      status.textContent = questions.length ? `共 ${questions.length} 題。` : '這場還沒有題目。';
    } catch {
      status.textContent = '無法讀取題目。';
    }
  }

  panel.querySelector('[data-quiz-add]')!.addEventListener('click', () => {
    if (list.children.length >= 20) { status.textContent = '最多 20 題。'; return; }
    addQuestion();
  });
  panel.querySelector('[data-quiz-save]')!.addEventListener('click', async () => {
    const questions = collect();
    if (questions.some((q) => q.correctIndex < 0)) { status.textContent = '每題都要選定正確答案。'; return; }
    status.textContent = '儲存中…';
    try {
      let response = await request(path(), readToken(), { questions }, 'PUT');
      if (response.status === 409) {
        const { error, attempts } = await response.json().catch(() => ({ error: '', attempts: 0 }));
        if (error !== 'quiz_has_attempts') { status.textContent = ERRORS[error] ?? '儲存失敗，請重試。'; return; }
        if (!confirm(`已有 ${attempts} 人作答。更正題目後會刪除他們這一場的作答紀錄與答題 QXP，讓他們重新作答。確定要更正嗎？`)) { status.textContent = '已取消，題目沒有變更。'; return; }
        response = await request(`${path()}?reset=1`, readToken(), { questions }, 'PUT');
      }
      if (!response.ok) {
        const { error } = await response.json().catch(() => ({ error: '' }));
        status.textContent = ERRORS[error] ?? '儲存失敗，請重試。';
        return;
      }
      const { reset } = await response.json().catch(() => ({ reset: 0 }));
      status.textContent = reset ? `已發布 ${questions.length} 題，並重置 ${reset} 人的作答紀錄。` : `已發布 ${questions.length} 題。`;
    } catch {
      status.textContent = '儲存失敗，請重試。';
    }
  });
  station.addEventListener('change', () => void load());

  let loaded = false;
  const sync = () => {
    panel.hidden = feature.hidden;
    if (!feature.hidden && !loaded) { loaded = true; void load(); }
  };
  new MutationObserver(sync).observe(feature, { attributes: true, attributeFilter: ['hidden'] });
  sync();
}
