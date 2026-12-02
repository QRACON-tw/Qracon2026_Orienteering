import agendaData from './agenda.json';
import realmAgendaData from './realm-agenda.json';

const realmAgenda = realmAgendaData as Record<string, string[]>;

export type MapIslandKind = 'realm' | 'talk' | 'lab' | 'game' | 'workshop';
export type ParticipationState = 'participated' | 'not-participated' | 'unknown';

export type MapIsland = {
  id: string;
  kind: MapIslandKind;
  title: string;
  image2d: string;
  image3d: string;
  u: number;
  v: number;
  size: number;
  ordinal?: string;
  agendaId?: string;
  registrationGroup?: string;
  participation: ParticipationState;
};

const state: ParticipationState = 'unknown';
const islandAssets = (name: string) => ({
  image2d: `maps/islands/2d/${name}.webp`,
  image3d: `maps/islands/3d/${name}.webp`,
});

// ---------------------------------------------------------------------------------------------------------
// Layout: one large world, split into a 4 × 6 grid of 3 × 3 cells so islands spread evenly over the whole
// viewable area instead of clustering. Each realm owns a band of two rows (which band is decided by a fixed
// seed); the realm and the islands that belong with it (its talks per the agenda colour legend in
// src/data/realm-agenda.json, plus games → 認識量子 and the lab → 解構量子) each take one cell of that band,
// jittered inside the cell. The two unassigned islands fill spare cells. Results never change between loads.
// u/v are 0..1 across the world; size is a fraction of the world width.
export const MAP_WORLD = { width: 12, height: 18 } as const;
const GRID = { cols: 4, rows: 6 } as const;
const CELL = { width: MAP_WORLD.width / GRID.cols, height: MAP_WORLD.height / GRID.rows };
const SEED = 20261213;

function mulberry32(seed: number) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}
const random = mulberry32(SEED);
const shuffle = <T,>(list: T[]) => {
  const copy = [...list];
  for (let i = copy.length - 1; i > 0; i -= 1) {
    const j = Math.floor(random() * (i + 1));
    [copy[i], copy[j]] = [copy[j], copy[i]];
  }
  return copy;
};

// Island width in world units, as a fraction of the world width; jitter is how far (in cell fractions) an
// island may drift from its cell centre without touching its neighbours.
const sizeOf = { realm: 2.6 / 12, talk: 1.7 / 12, lab: 1.8 / 12, game: 1.8 / 12, workshop: 1.8 / 12 } as const;
const jitterOf = { realm: 0.06, talk: 0.16, lab: 0.15, game: 0.15, workshop: 0.15 } as const;

type Cell = { col: number; row: number };
function spotIn(cell: Cell, kind: MapIslandKind) {
  const jitter = jitterOf[kind];
  const x = (cell.col + 0.5 + (random() * 2 - 1) * jitter) * CELL.width - MAP_WORLD.width / 2;
  const z = (cell.row + 0.5 + (random() * 2 - 1) * jitter) * CELL.height - MAP_WORLD.height / 2;
  return { u: x / MAP_WORLD.width + 0.5, v: z / MAP_WORLD.height + 0.5, size: sizeOf[kind] };
}

const realmDefinitions = [
  { id: 'realm-1', title: '認識量子｜基礎知識', realm: '認識量子', ordinal: '01' },
  { id: 'realm-2', title: '解構量子｜原理與運作', realm: '解構量子', ordinal: '02' },
  { id: 'realm-3', title: '連結量子｜應用與未來', realm: '連結量子', ordinal: '03' },
] as const;

// Which two-row band each realm gets, chosen by the seed.
const bandOrder = shuffle([0, 1, 2]);
const bandCells = realmDefinitions.map((_, realmIndex) => {
  const firstRow = bandOrder[realmIndex] * 2;
  const cells: Cell[] = [];
  for (let row = firstRow; row < firstRow + 2; row += 1) for (let col = 0; col < GRID.cols; col += 1) cells.push({ col, row });
  // The realm sits in one of the band's two middle columns so its group surrounds it; the rest are shuffled.
  const middle = shuffle(cells.filter((cell) => cell.col === 1 || cell.col === 2));
  const realmCell = middle[0];
  return { realmCell, free: shuffle(cells.filter((cell) => cell !== realmCell)) };
});
const takeCell = (realmIndex: number) => {
  const cell = bandCells[realmIndex].free.shift();
  if (!cell) throw new Error(`Map layout ran out of cells in band ${realmIndex}`);
  return cell;
};

const realms: MapIsland[] = realmDefinitions.map((definition, index) => {
  const spot = spotIn(bandCells[index].realmCell, 'realm');
  return { id: definition.id, kind: 'realm', title: definition.title, ...islandAssets(definition.id), u: spot.u, v: spot.v, size: spot.size, ordinal: definition.ordinal, participation: state };
});

// Talks, numbered in agenda order, each in a cell of its realm's band.
const talkAgendaIds = [
  'keynote-dialogue',
  'quantum-annealing',
  'quantum-basics',
  'talk-ke-zhong-ting',
  'high-speed-computing',
  'error-correction',
  'quantum-games',
  'quantum-journey',
  'talk-huang-yi-de',
  'quantum-compilers',
  'quantum-biology',
  'industry-and-study',
  'quantum-radar',
];
const realmOfAgenda = (agendaId: string) => {
  const index = realmDefinitions.findIndex((definition) => (realmAgenda[definition.realm] ?? []).includes(agendaId));
  return index >= 0 ? index : 0;
};
const talks: MapIsland[] = talkAgendaIds.map((agendaId, index) => {
  const entry = agendaData.entries.find((candidate) => candidate.id === agendaId);
  if (!entry) throw new Error(`Missing map talk definition: ${agendaId}`);
  const spot = spotIn(takeCell(realmOfAgenda(agendaId)), 'talk');
  const ordinal = String(index + 1).padStart(2, '0');
  return { id: `talk-${ordinal}`, kind: 'talk', title: entry.title, agendaId, ...islandAssets(`talk-${ordinal}`), u: spot.u, v: spot.v, size: spot.size, ordinal, participation: state };
});

// Remaining activities: games in 認識量子's band, the lab in 解構量子's band, the rest in whichever band has
// the most spare cells.
const spareBand = () => bandCells.reduce((best, band, index) => (band.free.length > bandCells[best].free.length ? index : best), 0);
const labSpot = spotIn(takeCell(1), 'lab');
const tttSpot = spotIn(takeCell(0), 'game');
const gatesSpot = spotIn(takeCell(0), 'game');
const catSpot = spotIn(takeCell(spareBand()), 'game');
const workshopSpot = spotIn(takeCell(spareBand()), 'workshop');
const otherActivities: MapIsland[] = [
  { id: 'lab', kind: 'lab', title: '量子實驗室參訪', ...islandAssets('lab'), u: labSpot.u, v: labSpot.v, size: labSpot.size, registrationGroup: 'quantum-lab-tour', participation: state },
  { id: 'game-cat', kind: 'game', title: "Quantum Cat's Playground", ...islandAssets('game-cat'), u: catSpot.u, v: catSpot.v, size: catSpot.size, participation: state },
  { id: 'game-tic-tac-toe', kind: 'game', title: '量子圈圈叉叉', ...islandAssets('game-ttt'), u: tttSpot.u, v: tttSpot.v, size: tttSpot.size, agendaId: 'games-quantum-tic-tac-toe', participation: state },
  { id: 'game-logic-gates', kind: 'game', title: '量子邏輯閘', ...islandAssets('game-gates'), u: gatesSpot.u, v: gatesSpot.v, size: gatesSpot.size, agendaId: 'games-quantum-gates', participation: state },
  { id: 'workshop', kind: 'workshop', title: 'NVIDIA 量子電腦工作坊', registrationGroup: 'nvidia-workshop', ...islandAssets('workshop'), u: workshopSpot.u, v: workshopSpot.v, size: workshopSpot.size, participation: state },
];

// Preview-only test island for the database station `test-island` (check-in, quiz, reflection, notes).
// Built only when PUBLIC_DEMO_MODE=1, so production maps never include it.
const testIslands: MapIsland[] = [];
if (import.meta.env.PUBLIC_DEMO_MODE === '1') {
  const spot = spotIn(takeCell(spareBand()), 'talk');
  testIslands.push({ id: 'test-island', kind: 'talk', title: '測試小島', agendaId: 'test-island', ...islandAssets('talk-01'), u: spot.u, v: spot.v, size: spot.size, ordinal: '14', participation: state });
}

// Render order: three realms, the 13 talks, then lab and other activities.
export const mapIslands: readonly MapIsland[] = [...realms, ...talks, ...otherActivities, ...testIslands];
