// Explore menu as a rotatable dial: when app.ts opens the menu (#dock-items loses `hidden`), the visible items sit
// on a small arc around the compass, from its left (nearest the thumb) up to straight above it. Only about four
// items fit the arc; dragging along it (or scrolling) turns the dial to bring the rest into view.
// Opening, closing, focus and item actions stay in app.ts; this file only positions and rotates the items.
const items = document.querySelector<HTMLElement>('#dock-items');

const RADIUS = 124;
const STEP = 36; // degrees between neighbouring items
const ARC = 90; // visible arc, 0° = left of the compass, 90° = above it

let offset = 0;
let buttons: HTMLButtonElement[] = [];

// With enough items the dial loops: positions wrap around a ring of length count × STEP, and the wrap point
// sits in the hidden part of the ring so items never jump across the visible arc.
const loops = () => buttons.length * STEP >= ARC + STEP * 2;
const maxOffset = () => Math.max(0, (buttons.length - 1) * STEP - ARC);
function angleFor(index: number) {
  const raw = index * STEP - offset;
  if (!loops()) return raw;
  const span = buttons.length * STEP;
  const low = -(span - ARC) / 2;
  return ((((raw - low) % span) + span) % span) + low;
}

function layout() {
  if (!items || items.hidden) return;
  const order = (button: HTMLButtonElement) => Number(button.dataset.dockOrder ?? 50);
  // Index 0 sits at the lower end of the arc: 說明, 公告, 掃描簽到, 圖鑑 (top) are shown first, the rest are reached by turning.
  buttons = [...items.querySelectorAll<HTMLButtonElement>(':scope > button')].filter((button) => !button.hidden).sort((a, b) => order(a) - order(b));
  if (!loops()) offset = Math.min(Math.max(offset, 0), maxOffset());
  const spread = buttons.length > 1 && maxOffset() === 0 ? ARC / (buttons.length - 1) : STEP;
  buttons.forEach((button, index) => {
    const degrees = buttons.length === 1 ? ARC / 2 : loops() ? angleFor(index) : index * spread - offset;
    const radians = (degrees * Math.PI) / 180;
    const outside = degrees < -4 ? -4 - degrees : degrees > ARC + 4 ? degrees - ARC - 4 : 0;
    const visible = outside < STEP * 0.6;
    button.style.setProperty('--dx', `${(-RADIUS * Math.cos(radians)).toFixed(1)}px`);
    button.style.setProperty('--dy', `${(-RADIUS * Math.sin(radians)).toFixed(1)}px`);
    button.style.setProperty('--o', String(visible ? Math.max(0, 1 - outside / (STEP * 0.6)) : 0));
    button.tabIndex = visible && outside === 0 ? 0 : -1;
    button.classList.toggle('is-offarc', outside > 0);
  });
}

function turn(byDegrees: number) {
  offset = loops() ? offset + byDegrees : Math.min(Math.max(offset + byDegrees, 0), maxOffset());
  layout();
}

if (items) {
  new MutationObserver(() => { offset = 0; layout(); }).observe(items, { attributes: true, attributeFilter: ['hidden'] });
  new MutationObserver(layout).observe(items, { attributes: true, attributeFilter: ['hidden'], subtree: true, childList: true });
  window.addEventListener('resize', layout, { passive: true });

  // Drag along the arc: the angle of the pointer around the compass centre drives the rotation.
  let drag: { angle: number; moved: boolean } | null = null;
  const angleOf = (event: PointerEvent) => {
    const rect = items.getBoundingClientRect();
    return (Math.atan2(rect.top + rect.height / 2 - event.clientY, rect.left + rect.width / 2 - event.clientX) * 180) / Math.PI;
  };
  items.addEventListener('pointerdown', (event) => { drag = { angle: angleOf(event), moved: false }; });
  items.addEventListener('pointermove', (event) => {
    if (!drag) return;
    const angle = angleOf(event);
    const delta = angle - drag.angle;
    if (!drag.moved && Math.abs(delta) < 6) return;
    if (!drag.moved) items.setPointerCapture(event.pointerId);
    drag.moved = true;
    drag.angle = angle;
    turn(-delta); // items follow the finger along the arc
  });
  const end = () => {
    if (drag?.moved) {
      offset = Math.round(offset / STEP) * STEP;
      layout();
      // Swallow the click that follows a drag so turning the dial never opens an item.
      // Only the click fired by this same release counts; if none comes, disarm quickly so the next tap works.
      const swallow = (event: Event) => { event.stopPropagation(); event.preventDefault(); };
      items.addEventListener('click', swallow, { capture: true, once: true });
      window.setTimeout(() => items.removeEventListener('click', swallow, { capture: true }), 80);
    }
    drag = null;
  };
  items.addEventListener('pointerup', end);
  items.addEventListener('pointercancel', () => { drag = null; });
  items.addEventListener('wheel', (event) => { event.preventDefault(); turn(Math.sign(event.deltaY) * STEP); }, { passive: false });
  // Keyboard focus moving onto an off-arc item turns the dial so it comes into view.
  items.addEventListener('focusin', (event) => {
    const index = buttons.indexOf(event.target as HTMLButtonElement);
    if (index < 0) return;
    const degrees = loops() ? angleFor(index) : index * STEP - offset;
    if (degrees < 0) turn(degrees);
    else if (degrees > ARC) turn(degrees - ARC);
  });
  layout();
}

export {};
