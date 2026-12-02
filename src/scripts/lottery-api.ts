import { readToken, request } from './checkin-api';

export type Draw = { id: number; name: string; card: string; status: 'won' | 'forfeit'; weight: number; totalWeight: number; drawnAt: string };
export type Prize = { id: number; name: string; position: number; hasImage: boolean; draws: Draw[] };
export type Entrant = { name: string; account: string; card: string; avatar: string; qxp: number; level: string; tickets: number; wins: number; weight: number };

const configured = (import.meta.env.PUBLIC_API_BASE_URL ?? '').trim();
export const apiOrigin = () => (configured === 'same-origin' || !configured ? location.origin : new URL(configured).origin);
export const prizeImageUrl = (id: number) => `${apiOrigin()}/api/lottery/prizes/${id}/image?v=${Date.now()}`;

export async function loadPrizes(): Promise<Prize[]> {
  const r = await request('/api/admin/lottery/prizes', readToken());
  if (!r.ok) throw new Error(String(r.status));
  return r.json();
}
export async function loadEntrants(): Promise<Entrant[]> {
  const r = await request('/api/admin/lottery/entrants', readToken());
  if (!r.ok) throw new Error(String(r.status));
  return r.json();
}
