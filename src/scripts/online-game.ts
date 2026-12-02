// Online game shell (量子邏輯閘). Opens at the conference opening (server config games.online_open_at); the game
// mounted in [data-stage] reports progress through window.qraconGame.report().
import { readToken, request } from './checkin-api';

const GAME = 'game-logic-gates';
const status = document.querySelector<HTMLElement>('[data-status]')!;
const stage = document.querySelector<HTMLElement>('[data-stage]')!;
const progress = document.querySelector<HTMLElement>('[data-progress]')!;
const token = readToken();
const when = new Intl.DateTimeFormat('zh-TW', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: 'Asia/Taipei' });
const MAX = { first: 1, complete: 5 };

function showCounts(counts: Record<string, number>) {
  progress.hidden = false;
  progress.querySelector('[data-first]')!.textContent = counts.first ? '✓ 已收集' : '尚未';
  progress.querySelector('[data-complete]')!.textContent = `${counts.complete ?? 0}／${MAX.complete} 次`;
}

async function refresh() {
  if (!token) { status.textContent = '請先回到地圖，感應吊牌登入後再來玩。'; return; }
  try {
    const r = await request(`/api/games/${GAME}`, token);
    if (r.status === 401 || r.status === 403) { status.textContent = '請先回到地圖，感應吊牌登入後再來玩。'; return; }
    if (!r.ok) throw new Error('status');
    const s = await r.json() as { open: boolean; openAt: string; counts: Record<string, number> };
    showCounts(s.counts);
    if (!s.open) {
      status.textContent = `年會開幕後開放（${when.format(new Date(s.openAt))}）。`;
      window.setTimeout(() => void refresh(), 60_000);
      return;
    }
    status.textContent = '遊戲開放中：完成後會自動記錄 QXP。';
    stage.hidden = false;
  } catch {
    status.textContent = '暫時無法連線，稍後自動重試。';
    window.setTimeout(() => void refresh(), 15_000);
  }
}

const ERRORS: Record<string, string> = { game_not_open: '遊戲尚未開放。', limit_reached: '已達紀錄上限。', too_soon: '太快了，稍等一下再完成下一題。' };
(window as unknown as { qraconGame: unknown }).qraconGame = {
  async report(action: 'first' | 'complete') {
    try {
      const r = await request(`/api/games/${GAME}/report`, token, { action });
      const body = await r.json().catch(() => ({}));
      if (!r.ok) { status.textContent = ERRORS[body.error] ?? '紀錄失敗，請重試。'; return { error: body.error ?? 'failed' }; }
      status.textContent = body.points ? `已記錄，+${body.points} QXP！` : '已記錄。';
      void refresh();
      return body;
    } catch {
      status.textContent = '連線中斷，請重試。';
      return { error: 'network' };
    }
  },
};
void refresh();
