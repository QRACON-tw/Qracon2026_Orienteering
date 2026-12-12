import { base, readToken, request } from './checkin-api';
import { startNotes } from './notes-sync';
import { enhanceNotes } from './notes-view';

const prefix = `${base}c/`;
const path = location.pathname;
const code = new URLSearchParams(location.search).get('k') ?? (path.startsWith(prefix) ? path.slice(prefix.length).replace(/\/$/, '') : '');
const panel = document.querySelector<HTMLElement>('[data-checkin-panel]');
if (panel && path.startsWith(prefix)) {
  panel.hidden = false;
  void run(panel);
}

async function run(panel: HTMLElement) {
  const status = panel.querySelector<HTMLElement>('[data-checkin-status]')!;
  const title = panel.querySelector<HTMLElement>('[data-checkin-title]')!;
  const info = panel.querySelector<HTMLElement>('[data-checkin-info]')!;
  const form = panel.querySelector<HTMLFormElement>('[data-checkin-login]')!;
  const retry = panel.querySelector<HTMLButtonElement>('[data-checkin-retry]')!;
  let receipt = '';
  let busy = false;
  const valid = /^[A-Za-z0-9_-]{1,100}\.[0-9a-z]+\.[A-Za-z0-9_-]{22}$/.test(code);
  if (!valid) {
    status.textContent = '簽到連結無效，請重新掃描現場 QR Code。';
    return;
  }

  async function complete(token: string) {
    const session = await request('/api/auth/session', token);
    if (session.status === 401) return false;
    if (!session.ok) throw new Error('session');
    const { role } = await session.json();
    // Staff check in exactly like attendees (2026-12-13); only the lottery leaves them out.
    const staff = false;
    const response = staff
      ? await request(`/api/stations/by-code/${code}`, token)
      : await request('/api/checkins', token, { code, receipt });
    if (response.status === 401) return false;
    if (response.status === 410 || response.status === 423) {
      status.textContent = response.status === 410
        ? '代碼已失效，請重新掃描現場 QR Code。'
        : '目前不在議程簽到時段。';
      return true;
    }
    if (response.status === 403 || response.status === 404) {
      status.textContent = response.status === 403 ? '此帳號無法登錄簽到。' : '找不到此議程。';
      return true;
    }
    if (!response.ok) throw new Error('checkin');
    const result = await response.json();
    title.textContent = result.name;
    const clock = new Intl.DateTimeFormat('zh-TW', { timeZone: 'Asia/Taipei', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
    info.textContent = `${clock.format(new Date(result.startsAt))}–${clock.format(new Date(result.endsAt))}｜${result.place}`;
    info.hidden = false;
    status.textContent = staff ? '工作人員檢視' : result.alreadyRecorded ? '已簽到過，足跡已保留。' : '已留下足跡，獲得 5 QXP。';
    if (!staff && result.stationId) {
      const notes = panel.querySelector<HTMLElement>('[data-notes]')!;
      const notesStatus = notes.querySelector<HTMLElement>('[data-notes-status]')!;
      // 開幕 (display state start) pairs check-in with notes; 閉幕 (end) pairs it with the quiz.
      const closing = result.displayState === 'end';
      notes.hidden = closing;
      if (!closing) {
        const field = notes.querySelector<HTMLTextAreaElement>('[data-notes-body]')!;
        enhanceNotes(field);
        startNotes(result.stationId, token, field, (text) => { notesStatus.textContent = text; });
      }
      if (closing) void openQuiz(token, result.stationId);
    }
    return true;
  }

  const quiz = panel.querySelector<HTMLFormElement>('[data-quiz]')!;
  const quizList = quiz.querySelector<HTMLOListElement>('[data-quiz-list]')!;
  const quizMessage = quiz.querySelector<HTMLElement>('[data-quiz-message]')!;
  const quizSubmit = quiz.querySelector<HTMLButtonElement>('[data-quiz-submit]')!;
  type QuizQuestion = { position: number; prompt: string; options: string[]; selectedIndex?: number; correct?: boolean;
    correctIndex?: number; explanation?: string; hasExplanation: boolean; explanationViewed: boolean };
  type QuizView = { status: string; submittedAt?: string; correctCount: number; points: number; closesAt: string; opensAt: string; questions: QuizQuestion[] };
  const quizErrors: Record<string, string> = {
    quiz_already_submitted: '已經作答過了。',
    quiz_closed: '問答已關閉。',
    quiz_upcoming: '問答尚未開放。',
    checkin_required: '需先完成此議程簽到。',
    participant_unavailable: '此帳號無法作答。',
  };
  const quizClock = new Intl.DateTimeFormat('zh-TW', { timeZone: 'Asia/Taipei', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });

  function renderQuiz(view: QuizView, token: string, stationId: string) {
    quizList.replaceChildren();
    const done = Boolean(view.submittedAt);
    quizSubmit.hidden = done || view.status !== 'open';
    if (view.status === 'unavailable') { quiz.hidden = true; return; }
    quiz.hidden = false;
    if (!done && view.status !== 'open') {
      quizMessage.textContent = view.status === 'upcoming'
        ? `問答將於 ${quizClock.format(new Date(view.opensAt))} 開放。`
        : '問答已關閉。';
      return;
    }
    quizMessage.textContent = done ? `答對 ${view.correctCount}／${view.questions.length} 題，目前 ${view.points} QXP。` : `作答至 ${quizClock.format(new Date(view.closesAt))} 截止。`;
    for (const q of view.questions) {
      const item = document.createElement('li');
      const fieldset = document.createElement('fieldset');
      const legend = document.createElement('legend');
      const number = document.createElement('span');
      number.className = 'quiz-number';
      number.textContent = `第 ${view.questions.indexOf(q) + 1} 題`;
      const prompt = document.createElement('span');
      prompt.className = 'quiz-prompt';
      prompt.textContent = q.prompt;
      legend.append(number, prompt);
      fieldset.append(legend);
      q.options.forEach((text, index) => {
        const label = document.createElement('label');
        label.className = 'quiz-option';
        const input = document.createElement('input');
        input.type = 'radio';
        input.name = `q${q.position}`;
        input.value = String(index);
        input.required = true;
        input.disabled = done;
        input.checked = q.selectedIndex === index;
        if (done && index === q.correctIndex) label.classList.add('is-answer');
        if (done && index === q.selectedIndex && !q.correct) label.classList.add('is-wrong');
        const optionText = document.createElement('span');
        optionText.textContent = text;
        label.append(input, optionText);
        fieldset.append(label);
      });
      item.append(fieldset);
      if (done) {
        const verdict = document.createElement('p');
        verdict.className = q.correct ? 'quiz-verdict is-correct' : 'quiz-verdict is-wrong';
        verdict.textContent = q.correct ? '答對 +2 QXP' : '答錯';
        item.append(verdict);
        if (q.explanation !== undefined) {
          const note = document.createElement('p');
          note.className = 'quiz-explanation';
          note.textContent = q.explanation || '（本題沒有解析）';
          item.append(note);
        } else if (!q.correct) {
          const button = document.createElement('button');
          button.type = 'button';
          button.className = 'badge-action is-secondary';
          button.textContent = '查看解析（+1 QXP）';
          button.addEventListener('click', async () => {
            button.disabled = true;
            try {
              const r = await request(`/api/stations/${encodeURIComponent(stationId)}/quiz/explanations/${q.position}`, token, {});
              if (!r.ok) throw new Error('explain');
              await loadQuiz(token, stationId);
            } catch {
              button.disabled = false;
              quizMessage.textContent = '暫時無法載入解析，請稍後再試。';
            }
          });
          item.append(button);
        }
      }
      quizList.append(item);
    }
  }

  async function loadQuiz(token: string, stationId: string) {
    const response = await request(`/api/stations/${encodeURIComponent(stationId)}/quiz`, token);
    if (!response.ok) return;
    renderQuiz(await response.json(), token, stationId);
  }

  async function openQuiz(token: string, stationId: string) {
    try {
      await loadQuiz(token, stationId);
    } catch {
      return;
    }
    quiz.addEventListener('submit', async (event) => {
      event.preventDefault();
      if (quizSubmit.disabled) return;
      const data = new FormData(quiz);
      const answers = [...quizList.querySelectorAll('fieldset')].map((_, i) => Number(data.get(`q${i + 1}`)));
      if (!confirm('送出後無法修改，確定送出？')) return;
      quizSubmit.disabled = true;
      quizMessage.textContent = '批改中…';
      try {
        const r = await request(`/api/stations/${encodeURIComponent(stationId)}/quiz`, token, { answers });
        if (r.ok) renderQuiz(await r.json(), token, stationId);
        else if (r.status === 401) quizMessage.textContent = '登入已逾時，請重新掃描登入。';
        else {
          const { error } = await r.json().catch(() => ({ error: '' }));
          quizMessage.textContent = quizErrors[error] ?? '暫時無法送出，請稍後再試。';
          if (error === 'quiz_already_submitted') await loadQuiz(token, stationId);
        }
      } catch {
        quizMessage.textContent = '暫時無法送出，請稍後再試。';
      } finally {
        quizSubmit.disabled = false;
      }
    });
  }

  async function initialize() {
    if (busy) return;
    busy = true;
    retry.hidden = true;
    form.hidden = true;
    status.textContent = '正在確認簽到資格…';
    try {
      const participant = readToken();
      const token = participant || readToken('qracon.worker.session');
      if (token && await complete(token)) return;
      const response = await request('/api/checkins/receipt', '', { code });
      if (response.status === 410) {
        status.textContent = '代碼已失效，請重新掃描現場 QR Code。';
        return;
      }
      if (!response.ok) throw new Error('receipt');
      receipt = (await response.json()).receipt;
      status.textContent = '請以參加者帳號登入。';
      form.hidden = false;
    } catch {
      status.textContent = '目前無法連線至簽到服務。';
      retry.hidden = false;
    } finally {
      busy = false;
    }
  }

  retry.addEventListener('click', () => void initialize());
  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (busy) return;
    const data = new FormData(form);
    const button = form.querySelector('button')!;
    busy = button.disabled = true;
    try {
      const response = await request('/api/auth/login', '', {
        ticketNumber: String(data.get('ticketNumber') ?? '').trim(),
        password: String(data.get('password') ?? ''),
      });
      if (response.status === 401 || response.status === 429) {
        status.textContent = response.status === 429 ? '登入嘗試次數較多，請稍候再試。' : '票號或訂單末八碼有誤。';
        return;
      }
      if (!response.ok) throw new Error('login');
      const { token } = await response.json();
      sessionStorage.setItem('qracon.session', token);
      form.hidden = true;
      if (!await complete(token)) throw new Error('session');
    } catch {
      status.textContent = '暫時無法完成簽到，請重試或重新掃描。';
      retry.hidden = false;
    } finally {
      (form.elements.namedItem('password') as HTMLInputElement).value = '';
      busy = button.disabled = false;
    }
  });
  await initialize();
}
