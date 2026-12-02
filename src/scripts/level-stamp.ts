import '../styles/level-stamp.css';

const levels = [
  { code: 'Q', color: 'ink' },
  { code: 'S', color: 'green' },
  { code: 'SS', color: 'blue' },
  { code: 'SSS', color: 'red' },
];

export function levelStamp(level: string): string {
  const stamp = levels.find(({ code }) => code === level);
  if (!stamp) return '';

  return `<span class="level-stamp level-stamp--${stamp.color}" role="img" aria-label="探索等級 ${stamp.code}">${stamp.code}</span>`;
}
