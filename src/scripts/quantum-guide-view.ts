import { quantumGuide, quantumGuideEntries } from '../data/quantum-guide';
import '../styles/quantum-guide.css';

export function quantumGuideArt(id: string, lazy = true) {
  return `<img class="field-illustration quantum-guide-image" src="${import.meta.env.BASE_URL}catalog/quantum-guide/${id}.webp" alt="" width="640" height="426"${lazy ? ' loading="lazy"' : ''}>`;
}

export function quantumGuideBody(entry: typeof quantumGuideEntries[number]) {
  const part = quantumGuide.find(({ id }) => id === (entry.parent ?? entry.id))!;
  const relatedEntries = entry.parent
    ? [{ id: part.id, title: part.title }]
    : part.topics.map(([id, title]) => ({ id, title }));

  return `<section class="catalog-detail-block"><h4>介紹</h4><p>${entry.summary}</p></section>
    ${entry.detail ? `<section class="catalog-detail-block"><h4>延伸說明</h4><p>${entry.detail}</p></section>` : ''}
    <section class="catalog-detail-block"><h4>${entry.parent ? '所屬篇章' : '收錄主題'}</h4><ul class="catalog-related-entries">${relatedEntries.map(({ id, title }) => `<li><button type="button" class="catalog-back" data-entry-id="${id}" aria-controls="catalog-detail">${title}</button></li>`).join('')}</ul></section>`;
}
