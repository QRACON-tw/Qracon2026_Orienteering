// Knowledge-category tones (v1 user spec): a muted wash per category, keyed by the existing category names / concept ids.
import '../styles/category-tone.css';

export type CategoryTone = 'basics' | 'models' | 'hardware' | 'noise' | 'algorithms' | 'industry';

const byName: Record<string, CategoryTone> = {
  '量子基礎與資訊': 'basics',
  '運算模型與電路': 'models',
  '硬體、控制與系統': 'hardware',
  '雜訊、糾錯與效能': 'noise',
  '演算法與軟體': 'algorithms',
  '產業應用與生態': 'industry',
};

const byConceptId: Record<string, CategoryTone> = {
  'quantum-basics': 'basics',
  'models-circuits': 'models',
  'hardware-control': 'hardware',
  'noise-correction': 'noise',
  'algorithms-software': 'algorithms',
  'industry-ecosystem': 'industry',
};

export const categoryTone = (name: string | undefined): CategoryTone | undefined => (name ? byName[name] : undefined);
export const conceptTone = (id: string): CategoryTone | undefined => byConceptId[id];
export const toneAttr = (tone: CategoryTone | undefined): string => (tone ? ` data-tone="${tone}"` : '');
