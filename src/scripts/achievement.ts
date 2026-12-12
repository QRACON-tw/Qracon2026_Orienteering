// A popup that tells the player an achievement was just earned (new poster, a finished chapter, a level up).
// Several achievements at once queue behind each other; each waits for a tap so it is not missed.
type Achievement = { title: string; body: string; badge?: string };

const queue: Achievement[] = [];
let showing = false;

export function showAchievement(item: Achievement) {
  queue.push(item);
  if (!showing) next();
}

function next() {
  const item = queue.shift();
  if (!item) { showing = false; return; }
  // Do not stack on the nickname gate or the lottery screen; try again shortly.
  if (document.querySelector('.nickname-gate, .lottery-win, .tour')) {
    queue.unshift(item);
    showing = true;
    window.setTimeout(() => { showing = false; if (queue.length) next(); }, 1500);
    return;
  }
  showing = true;
  const overlay = document.createElement('div');
  overlay.className = 'notice-popup achievement-popup';
  overlay.setAttribute('role', 'alertdialog');
  overlay.setAttribute('aria-labelledby', 'achievement-title');
  overlay.innerHTML = '<div class="notice-popup-card achievement-card"><p class="eyebrow">ACHIEVEMENT / 成就</p><p class="achievement-badge" aria-hidden="true"></p><h2 id="achievement-title"></h2><p class="achievement-body"></p><button type="button">太棒了</button></div>';
  overlay.querySelector('.achievement-badge')!.textContent = item.badge ?? '★';
  overlay.querySelector('#achievement-title')!.textContent = item.title;
  overlay.querySelector('.achievement-body')!.textContent = item.body;
  const button = overlay.querySelector('button')!;
  button.addEventListener('click', () => { overlay.remove(); showing = false; next(); });
  // An open <dialog> sits in the browser's top layer above everything else, so the popup goes inside it.
  (document.querySelector('dialog[open]') ?? document.body).append(overlay);
  navigator.vibrate?.([120, 60, 120, 60, 200]);
  button.focus();
}
