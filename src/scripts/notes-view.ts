// Markdown preview + syntax sheet around the shared-notes textarea. The text itself stays plain Markdown in the
// textarea (synced by notes-sync.ts); this only adds 編輯／預覽／語法 tabs. Output is sanitised: the notes are shared
// with everyone in the room, so raw HTML and scripts are stripped.
import { marked } from 'marked';
import DOMPurify from 'dompurify';

marked.setOptions({ gfm: true, breaks: true });
// Task-list boxes are drawn as glyphs because <input> is stripped from the output.
marked.use({ renderer: { checkbox({ checked }: { checked: boolean }) { return checked ? '☑ ' : '☐ '; } } });

export function renderMarkdown(source: string) {
  const html = marked.parse(source, { async: false }) as string;
  const clean = DOMPurify.sanitize(html, { USE_PROFILES: { html: true }, FORBID_TAGS: ['style', 'form', 'input', 'iframe'], ADD_ATTR: ['target'] });
  const box = document.createElement('div');
  box.innerHTML = clean;
  box.querySelectorAll('a').forEach((a) => { a.target = '_blank'; a.rel = 'noopener noreferrer nofollow'; });
  box.querySelectorAll('img').forEach((img) => { img.loading = 'lazy'; img.referrerPolicy = 'no-referrer'; });
  return box.innerHTML;
}

// Every row of the sheet is rendered by the same renderer, so the sheet cannot promise more than the preview does.
const SHEET: [string, string][] = [
  ['標題', '# 大標題\n## 中標題\n### 小標題（可到 ######）'],
  ['粗體、斜體', '**粗體**　*斜體*　***粗斜體***'],
  ['刪除線', '~~寫錯的字~~'],
  ['行內程式碼', '用 `H` 閘讓疊加態出現'],
  ['程式碼區塊', '```\nqc.h(0)\nqc.cx(0, 1)\n```'],
  ['引用', '> 這是一段引用\n> 可以接續多行'],
  ['項目清單', '- 第一項\n- 第二項\n  - 縮排兩格是子項'],
  ['編號清單', '1. 第一步\n2. 第二步\n3. 第三步'],
  ['待辦清單', '- [x] 已完成\n- [ ] 還沒做'],
  ['連結', '[QRACON 官網](https://qracon.entangletech.tw/2026/)'],
  ['自動連結', '直接貼網址：https://example.com'],
  ['圖片', '![圖片說明](https://example.com/a.png)'],
  ['表格', '| 閘 | 作用 |\n| --- | :---: |\n| X | 翻轉 |\n| H | 疊加 |'],
  ['分隔線', '---'],
  ['換行', '直接按 Enter 就會換行\n不用空兩格'],
  ['跳脫符號', '\\*不要變斜體\\*'],
];

function sheetHtml() {
  const esc = (t: string) => t.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!);
  return `<table class="md-sheet"><thead><tr><th>想要的效果</th><th>這樣寫</th><th>結果</th></tr></thead><tbody>${SHEET.map(([name, src]) => `<tr><th scope="row">${name}</th><td><pre>${esc(src)}</pre></td><td>${renderMarkdown(src)}</td></tr>`).join('')}</tbody></table>
<p class="md-sheet-note">不支援：數學公式、腳註、流程圖，以及直接寫 HTML 標籤（會被濾掉）。圖片與連結只接受網址。</p>`;
}

/** Wraps an existing textarea with 編輯／預覽／語法 tabs. */
export function enhanceNotes(field: HTMLTextAreaElement) {
  if (field.dataset.mdReady) return;
  field.dataset.mdReady = '1';
  const wrap = document.createElement('div');
  wrap.className = 'md-notes';
  wrap.innerHTML = `<div class="md-tabs" role="tablist" aria-label="共編筆記檢視方式">
    <button type="button" role="tab" data-md-tab="edit" aria-selected="true">編輯</button>
    <button type="button" role="tab" data-md-tab="preview" aria-selected="false">預覽</button>
    <button type="button" role="tab" data-md-tab="sheet" aria-selected="false">語法對照</button></div>
    <div class="md-preview markdown-body" data-md-pane="preview" hidden></div>
    <div class="md-sheet-wrap" data-md-pane="sheet" hidden></div>`;
  field.before(wrap);
  wrap.querySelector('.md-tabs')!.after(field);
  const preview = wrap.querySelector<HTMLElement>('[data-md-pane="preview"]')!;
  const sheet = wrap.querySelector<HTMLElement>('[data-md-pane="sheet"]')!;
  const tabs = [...wrap.querySelectorAll<HTMLButtonElement>('[data-md-tab]')];
  let mode = 'edit';
  let touched = false;
  let last = '';
  const paint = () => {
    if (mode !== 'preview' || field.value === last) return;
    last = field.value;
    preview.innerHTML = field.value.trim() ? renderMarkdown(field.value) : '<p class="md-empty">目前還沒有內容。</p>';
  };
  const set = (next: string) => {
    mode = next;
    tabs.forEach((tab) => tab.setAttribute('aria-selected', String(tab.dataset.mdTab === next)));
    field.hidden = next !== 'edit';
    preview.hidden = next !== 'preview';
    sheet.hidden = next !== 'sheet';
    if (next === 'sheet' && !sheet.innerHTML) sheet.innerHTML = sheetHtml();
    last = '';
    paint();
  };
  tabs.forEach((tab) => tab.addEventListener('click', () => { touched = true; set(tab.dataset.mdTab!); }));
  // Remote edits arrive by script (no input event), so the open preview re-reads the text now and then.
  window.setInterval(() => { if (!document.hidden) paint(); }, 1000);
  // A read-only viewer lands on the preview; an editor stays on the editing tab.
  window.setTimeout(() => { if (!touched && field.readOnly && field.isConnected) set('preview'); }, 2500);
}
