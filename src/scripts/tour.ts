// Interactive tour: dims the map page, spotlights one element at a time and explains it. Starts once by itself
// after a first login and can be replayed from the 說明 panel.
import { tourSteps } from '../data/tutorial';

const DONE_KEY = 'qracon.tour.done';
let running = false;

const isDone = () => { try { return localStorage.getItem(DONE_KEY) === '1'; } catch { return true; } };
const markDone = () => { try { localStorage.setItem(DONE_KEY, '1'); } catch { /* ignore */ } };

export function startTour() {
  if (running) return;
  running = true;
  let index = 0;
  const root = document.createElement('div');
  root.className = 'tour';
  root.setAttribute('role', 'dialog');
  root.setAttribute('aria-modal', 'true');
  root.setAttribute('aria-labelledby', 'tour-title');
  root.innerHTML = '<div class="tour-hole"></div><div class="tour-card"><p class="tour-count"></p><h2 id="tour-title"></h2><p class="tour-body"></p><div class="tour-actions"><button type="button" data-tour-skip class="tour-ghost">略過</button><span></span><button type="button" data-tour-prev class="tour-ghost">上一步</button><button type="button" data-tour-next></button></div></div>';
  const hole = root.querySelector<HTMLElement>('.tour-hole')!;
  const card = root.querySelector<HTMLElement>('.tour-card')!;
  const count = root.querySelector<HTMLElement>('.tour-count')!;
  const title = root.querySelector<HTMLElement>('#tour-title')!;
  const body = root.querySelector<HTMLElement>('.tour-body')!;
  const prev = root.querySelector<HTMLButtonElement>('[data-tour-prev]')!;
  const next = root.querySelector<HTMLButtonElement>('[data-tour-next]')!;

  function place() {
    const step = tourSteps[index];
    const target = step.target ? document.querySelector<HTMLElement>(step.target) : null;
    const rect = target?.getBoundingClientRect();
    const usable = rect && rect.width > 0 && rect.height > 0;
    // A target that fills most of the screen (the map) cannot be spotlit with the card beside it: the card sits at the bottom.
    const wide = Boolean(usable && rect.height > window.innerHeight * 0.55);
    root.classList.toggle('is-centered', !usable);
    root.classList.toggle('is-wide', wide);
    if (wide) {
      card.style.top = 'auto';
      card.style.bottom = '16px';
    } else if (usable) {
      const pad = 6;
      Object.assign(hole.style, { left: `${rect.left - pad}px`, top: `${rect.top - pad}px`, width: `${rect.width + pad * 2}px`, height: `${rect.height + pad * 2}px` });
      const below = window.innerHeight - rect.bottom > rect.top;
      card.style.top = below ? `${Math.min(rect.bottom + 16, window.innerHeight - 40)}px` : 'auto';
      card.style.bottom = below ? 'auto' : `${window.innerHeight - rect.top + 16}px`;
    } else {
      card.style.top = card.style.bottom = '';
    }
  }
  function show() {
    const step = tourSteps[index];
    if (step.target) document.querySelector<HTMLElement>(step.target)?.scrollIntoView({ block: 'nearest' });
    count.textContent = `教學 ${index + 1} / ${tourSteps.length}`;
    title.textContent = step.title;
    body.textContent = step.body;
    prev.hidden = index === 0;
    next.textContent = index === tourSteps.length - 1 ? '前往開啟通知' : '下一步';
    place();
    next.focus();
  }
  function close(openProfile = false) {
    markDone();
    running = false;
    window.removeEventListener('resize', place);
    document.removeEventListener('keydown', onKey);
    root.remove();
    if (openProfile) document.querySelector<HTMLElement>('[data-open-profile]')?.click();
  }
  const onKey = (event: KeyboardEvent) => { if (event.key === 'Escape') close(); };
  prev.addEventListener('click', () => { index = Math.max(0, index - 1); show(); });
  next.addEventListener('click', () => { if (index === tourSteps.length - 1) close(true); else { index += 1; show(); } });
  root.querySelector('[data-tour-skip]')!.addEventListener('click', () => close());
  window.addEventListener('resize', place);
  document.addEventListener('keydown', onKey);
  document.body.append(root);
  show();
}

// Starts by itself once per device, when nothing else is on screen and an attendee is signed in.
export function autoStartTour(ready: () => boolean) {
  if (isDone()) return;
  let tries = 0;
  const timer = window.setInterval(() => {
    if (++tries > 60 || isDone()) { window.clearInterval(timer); return; }
    if (document.hidden || running || !ready()) return;
    if (document.querySelector('.notice-popup, .nickname-gate, .lottery-win, .tour') || document.querySelector('dialog[open]')) return;
    window.clearInterval(timer);
    startTour();
  }, 5000);
}
