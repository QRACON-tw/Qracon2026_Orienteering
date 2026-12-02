// Island colour shows progress: every island starts in grey ink and turns to full colour once its activity has
// been attended. A realm island regains colour gradually, by the share of its talks (agenda colour legend in
// src/data/realm-agenda.json) that have been attended. Colour comes from CSS (map-world.css) reading
// data-participation on each island and --realm-progress on realm islands; this file only computes the ratio.
//
// Preview: add ?preview-participation to the page URL to mark a fixed sample of talks as attended, so the
// effect can be reviewed before real attendance records exist. It only changes the picture, never any data.
import realmAgendaData from '../data/realm-agenda.json';

const realmAgenda = realmAgendaData as Record<string, string[]>;
const realmNameById: Record<string, string> = { 'realm-1': '認識量子', 'realm-2': '解構量子', 'realm-3': '連結量子' };
const host = document.querySelector<HTMLElement>('.map-islands');

function islands() {
  return host ? [...host.querySelectorAll<HTMLButtonElement>('.map-island')] : [];
}

function updateRealms() {
  const all = islands();
  for (const realm of all.filter((button) => button.dataset.kind === 'realm')) {
    const agendaIds = new Set(realmAgenda[realmNameById[realm.dataset.mapIslandId ?? ''] ?? ''] ?? []);
    const talks = all.filter((button) => button.dataset.kind === 'talk' && agendaIds.has(button.dataset.agendaId ?? ''));
    const attended = talks.filter((button) => button.dataset.participation === 'participated').length;
    const progress = talks.length ? attended / talks.length : 0;
    realm.style.setProperty('--realm-progress', progress.toFixed(3));
    realm.dataset.realmProgress = `${attended}/${talks.length}`;
  }
}

const preview = new URLSearchParams(location.search).has('preview-participation');
// A fixed sample: some talks in every realm, so each realm shows a different amount of colour.
const previewSample = new Set(['talk-01', 'talk-02', 'talk-03', 'talk-06', 'talk-07', 'talk-08', 'talk-11', 'talk-13', 'game-tic-tac-toe']);

function refresh() {
  // The island buttons are created by app.ts, which may run after this script; apply the preview once they exist.
  if (preview) {
    for (const button of islands()) {
      if (previewSample.has(button.dataset.mapIslandId ?? '') && button.dataset.participation !== 'participated') button.dataset.participation = 'participated';
    }
  }
  updateRealms();
}

if (host) {
  if (preview) document.documentElement.classList.add('is-participation-preview');
  refresh();
  new MutationObserver(refresh).observe(host, { subtree: true, childList: true, attributes: true, attributeFilter: ['data-participation'] });
}

export {};
