import * as Y from 'yjs';
import { request } from './checkin-api';

type NoteView = { name: string; canEdit: boolean; reason?: string; updates: { seq: number; payload: string }[]; more: boolean; activeEditors: number };

const toB64 = (bytes: Uint8Array) => btoa(Array.from(bytes, (b) => String.fromCharCode(b)).join(''));
const fromB64 = (text: string) => Uint8Array.from(atob(text), (c) => c.charCodeAt(0));

/** Binds a textarea to a shared Yjs text synced through HTTP polling. */
export function startNotes(stationId: string, token: string, field: HTMLTextAreaElement, onStatus: (text: string) => void) {
  const doc = new Y.Doc();
  const text = doc.getText('body');
  const path = `/api/notes/${encodeURIComponent(stationId)}`;
  let after = 0;
  let pending: Uint8Array[] = [];
  let flushing = false;
  let stopped = false;
  let canEdit = false;
  let editors = 0;
  let lastError = '';

  const status = () => onStatus(lastError || (canEdit ? `同步中・最近 2 分鐘 ${editors} 人編輯` : '僅供檢視'));

  text.observe((event) => {
    if (event.transaction.origin !== 'remote') return;
    let start = field.selectionStart;
    let end = field.selectionEnd;
    let index = 0;
    for (const op of event.delta) {
      if (op.retain) index += op.retain;
      else if (op.insert) {
        const n = (op.insert as string).length;
        if (index <= start) start += n;
        if (index <= end) end += n;
        index += n;
      } else if (op.delete) {
        if (index < start) start -= Math.min(op.delete, start - index);
        if (index < end) end -= Math.min(op.delete, end - index);
      }
    }
    field.value = text.toString();
    if (document.activeElement === field) field.setSelectionRange(start, end);
  });

  field.addEventListener('input', () => {
    const before = text.toString();
    const after = field.value;
    let prefix = 0;
    while (prefix < before.length && prefix < after.length && before[prefix] === after[prefix]) prefix++;
    let suffix = 0;
    while (suffix < before.length - prefix && suffix < after.length - prefix
      && before[before.length - 1 - suffix] === after[after.length - 1 - suffix]) suffix++;
    doc.transact(() => {
      const removed = before.length - prefix - suffix;
      if (removed > 0) text.delete(prefix, removed);
      const inserted = after.slice(prefix, after.length - suffix);
      if (inserted) text.insert(prefix, inserted);
    }, 'local');
  });

  doc.on('update', (update: Uint8Array, origin: unknown) => {
    if (origin === 'local') pending.push(update);
  });

  async function flush() {
    if (flushing || pending.length === 0 || !canEdit) return;
    flushing = true;
    const batch = pending;
    pending = [];
    const merged = Y.mergeUpdates(batch);
    try {
      const response = await request(path, token, { payload: toB64(merged) });
      if (!response.ok) {
        const { error } = await response.json().catch(() => ({ error: '' }));
        lastError = error === 'note_full' ? '筆記已達容量上限。' : response.status === 401 ? '登入已逾時，請重新掃描登入。' : '暫時無法同步，稍後自動重試。';
        if (response.status >= 500 || response.status === 0) pending.unshift(merged);
      } else lastError = '';
    } catch {
      pending.unshift(merged);
      lastError = '連線中斷，稍後自動重試。';
    } finally {
      flushing = false;
      status();
    }
  }

  async function poll() {
    try {
      do {
        const response = await request(`${path}?after=${after}`, token);
        if (!response.ok) throw new Error('notes');
        const view: NoteView = await response.json();
        canEdit = view.canEdit;
        editors = view.activeEditors;
        field.readOnly = !canEdit;
        for (const u of view.updates) {
          Y.applyUpdate(doc, fromB64(u.payload), 'remote');
          after = u.seq;
        }
        if (!view.more) break;
      } while (!stopped);
      if (lastError.startsWith('連線')) lastError = '';
    } catch {
      lastError = '連線中斷，稍後自動重試。';
    }
    status();
  }

  async function loop() {
    while (!stopped) {
      if (document.visibilityState === 'visible') {
        await flush();
        await poll();
      }
      await new Promise((resolve) => setTimeout(resolve, 1500));
    }
  }

  void loop();
  return () => { stopped = true; };
}
