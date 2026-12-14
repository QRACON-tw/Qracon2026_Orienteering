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
  // While an IME (注音／拼音) composition is open the textarea holds half-typed text: it must not be pushed to the
  // shared doc (other people would see it flicker) nor overwritten by remote edits (it would break the composition).
  let composing = false;
  let deferred: Uint8Array[] = [];
  let kick: (() => void) | null = null;

  const status = () => onStatus(lastError || (canEdit ? `同步中・最近 2 分鐘 ${editors} 人編輯` : '僅供檢視'));

  text.observe((event) => {
    if (event.transaction.origin !== 'remote') return;
    if (composing) return;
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

  function syncLocal() {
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
    kick?.();
  }
  field.addEventListener('input', (event) => { if (!composing && !(event as InputEvent).isComposing) syncLocal(); });
  field.addEventListener('compositionstart', () => { composing = true; });
  field.addEventListener('compositionend', () => {
    composing = false;
    syncLocal();
    // Remote edits that arrived mid-composition are merged now, after the local edit is in the doc.
    const waiting = deferred;
    deferred = [];
    for (const update of waiting) Y.applyUpdate(doc, update, 'remote');
    field.value = text.toString();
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
        // Only a permanent refusal drops the edit; anything transient (rate limit, timeout, server error) is retried.
        if (response.status !== 400 && response.status !== 403 && response.status !== 413) pending.unshift(merged);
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
          const bytes = fromB64(u.payload);
          if (composing) deferred.push(bytes); else Y.applyUpdate(doc, bytes, 'remote');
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
      // Wake early when the person types so their edit goes out within ~0.3 s instead of after the next poll.
      await new Promise<void>((resolve) => {
        let timer = setTimeout(finish, 1000);
        function finish() { clearTimeout(timer); kick = null; resolve(); }
        kick = () => { clearTimeout(timer); timer = setTimeout(finish, 300); };
      });
    }
  }

  void loop();
  return () => { stopped = true; };
}
