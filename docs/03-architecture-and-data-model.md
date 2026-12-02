# 03 技術架構與資料模型

> 目的：讓任何一位工程師在沒有原作者的情況下，能從這份文件重建系統。
> 所有數值（分數、門檻、上限）都放在設定表，不寫死在程式碼。

---

## 1. 架構

```
┌─────────────────┐
│ 手機瀏覽器       │
└───────┬─────────┘
        ├── HTTPS ──▶ GitHub Pages：靜態前端
        │              https://twcat0503.github.io/Qracon_Orienteering/
        │              前端路徑須支援 repository 子路徑
        └── HTTPS ──▶ 使用者管理的 API 伺服器
                       ├── /api/* JSON API
                       ├── bearer session、角色、rate limit、Origin 檢查
                       ├── PostgreSQL 18 + Redis（session／限流）
                       └── 排程、備份、監控（由自架環境負責）
```

前端使用 Astro 靜態輸出與原生 TypeScript，不在 GitHub Pages 執行 SSR 或 API；API 使用 Go `net/http`，資料庫採 PostgreSQL 18，Redis 保存 session 與限流計數，Caddy 提供 HTTPS 反向代理。前端 API base URL 由部署設定注入。地圖頁才延遲載入 Three.js，依 D-30、D-57 呈現手繪量子冒險風格的三島群島，三個大 realm 為「認識量子｜基礎知識」「解構量子｜原理與運作」「連結量子｜應用與未來」；以靜態 2D 背景搭配少量 3D 地標。總覽先顯示三個 realm 及進度，點島後顯示議程任務旗，開啟議程後才顯示實際場地資訊。參加者可旋轉視角；只在初次顯示、操作或尺寸改變時繪製，旋轉停止後停止重繪，不維持常駐動畫迴圈。地圖與任務資訊卡不要求呈現關鍵字、知識類別或標籤關聯，隱藏彩蛋為可選項目，並提供 SVG／DOM 降級。地圖不製作紙本版；紙本計分備援仍依 Q-7 保留。介面以 i18n 管理繁體中文（`zh-Hant`）與英文（`en`）字串；議程介紹與題目等內容由內容組提供對應翻譯。

登入成功後預設呈現冒險地圖總覽（D-34）。地圖總覽畫面右下角設置選單物件，點擊後由按鈕往上直向展開「議程、任務、說明、量子圖鑑、公告」五項，桌面與手機版一致（D-58）；選取後以中央視窗顯示對應內容，背景覆蓋灰黑遮罩，點視窗外或 X 關閉（D-47）；包包功能與物品內容從專案需求中刪除；個人資訊頁不再獨立存在，登入者本人的個人資訊整合至個人檔案展開面板（D-41）。桌面版入口位於右上角，手機版可點擊的頭像入口位於左上角（D-54）。公告僅限完成會眾驗證並登入者瀏覽（D-38），由後台管理且所有工作人員均可發布、置頂及下架（D-40、D-42）。公開列表先顯示置頂公告，置頂與一般公告各依最近發布時間由新到舊排列；下架內容保留供工作人員管理且不公開，重新上架更新發布時間。公告不提供搜尋或篩選；分類為發布者自行輸入的選填標籤（D-44、D-46）。公告底部顯示原始發布者工作人員帳號的顯示名稱，編輯者另由稽核紀錄追溯（D-45）。內文支援 CommonMark／GFM、安全連結及 HTTPS 圖片；Markdown 原文儲存，前端渲染後清理不安全 HTML／網址，圖片延遲載入（D-43、D-46）。工作人員可設定自動下架時間或立即隱藏／下架，到期後停止公開並保留資料與稽核紀錄；公告瀏覽及後台管理均以手機可操作為需求，所有公告功能同一階段規劃，不另分優先級（D-46）。

五項視窗內容依 D-48 至 D-64：議程顯示當日完整議程，寬螢幕採時段 × 場地矩陣、窄螢幕依時段分組顯示場次卡片，點選後以附註式詳情呈現時間、區域／場地、講者、簡介、先備知識及地圖位置（D-49）；任務將未完成項目依簡單、普通、困難排列，所有已完成項目移到末段並灰黑顯示；說明介紹大地遊戲玩法與 QRACON；公告維持一般公告列表。量子圖鑑分「量子概念」與「徽章與成就」兩頁籤，規劃 18 項概念與 12 項獎勵（11 枚徽章、1 項成就；D-60）；D-61 已在前端原型放入 18／12 張插畫卡。D-64 定明 13 枚 NFC 碎片的 11/13 徽章及 13/13 成就門檻。新增概念文案與八枚徽章內容目前是編輯提案，尚未逐項核對官方議程／內容標籤與伺服器事件欄位，不能視為正式關聯或生產解鎖規則。探索徽章首批四枚：初次啟程（完成首項伺服器確認任務）、量子問答（提交一次任一場次答題，不看正誤）、三區踏查（三區各完成一項任務）、由簡入深（簡單／普通／困難各完成一項任務）。解鎖與 0–3 進度由 API 在頁籤開啟時依既有伺服器紀錄計算，前端只呈現結果；不另建徽章庫存或領取流程，不影響 QXP／等級／抽獎券，與實體 NFC 冒險徽章分開，首版不設隱藏徽章。依 D-59，各條目設定公開、僅公開介紹或僅公開名稱；未公開欄位不送入公開回應。取得後向本人顯示伺服器確認的取得方式與時間，插畫維持清晰純黑白手繪，不套灰階或淡化；未取得狀態可淡化。取得紀錄從有效任務／答題事件推導，不另建徽章庫存；多事件條件的取得時間為最後一項必要條件完成的伺服器時間，更正或撤銷來源事件後重新計算。徽章圖樣採 QRACON 貓咪、群島與量子符號的冒險印章風格，並保留文字資訊。

D-51 視窗以 900 CSS px 區分寬窄版：寬版置中且最大寬高為 `min(960px, calc(100vw - 48px))` 與 `min(86dvh, 820px)`；窄版寬 `calc(100vw - 24px)`，最大高為 `calc(100svh - env(safe-area-inset-top) - env(safe-area-inset-bottom) - 24px)`。開啟視窗時鎖定背景捲動，固定標題列，僅內容區捲動；切換分頁回到頂端，鍵盤焦點留在視窗內並於關閉後還原。選單、視窗、分頁、議程詳情、任務完成、徽章解鎖及地圖定位使用短促的一次性回饋動畫；以 CSS opacity／transform 與 SVG 描邊為主，減少動態設定時直接呈現結果，不以 Three.js 動畫 UI，也不執行常駐特效。

GitHub Pages 的 project site 網址會包含 repository 子路徑；初始網址為 `https://twcat0503.github.io/Qracon_Orienteering/`。GitHub Pages 僅負責靜態網站；登入、資料庫和其他 `/api/*` 功能都必須由 HTTPS API 伺服器提供。日後綁自訂網域時，需一併更新 Pages 網址設定、前端 base path 與 API allowlist。

**跨來源登入（B-8，D-25）**：登入成功後簽發高熵 opaque bearer token；前端只存於 `sessionStorage`，每次 API 請求透過 `Authorization` header 傳送，登出時由 API 撤銷。Redis 以 token 雜湊為鍵保存 session，TTL 12 小時。CORS 僅允許正式前端來源，所有寫入請求檢查 `Origin`；不使用跨站 Cookie。訂單編號末八碼只在登入表單傳送，不放進 URL。仍須在 iOS Safari 與 Android Chrome 驗證登入、重新整理、登出及逾期；前端另以 CSP、輸出轉義與依賴控管降低 XSS 風險。

---

## 2. 資料模型

### 2.1 ER 概觀

```
users ──┬── score_events ── scoring_rules
        ├── quiz_attempts ── quiz_versions ── quiz_questions
        ├── task_scans ── physical_tasks
        ├── badges
        └── lottery_tickets

agenda_slots ── slot_tags ── tags
users ── announcements（發布者）
levels / config / audit_log 為設定與稽核
```

交流板尚未進入本期架構或資料模型；只有本期主要功能完成並驗收後仍有時間，才另行評估設計。

NFC 徽章製作已依 D-13 確認；標籤需能讀寫，並於採購前驗證型號、容量及手機感應。

### 2.2 DDL（PostgreSQL 18）

以下 DDL 以 PostgreSQL 18 為準，識別碼使用 ULID 字串。登入帳號為票號，本站密碼為該筆訂單編號末八碼；末八碼以字串處理並保留前導零，資料庫只保存 Argon2id 雜湊。KKTIX 匯出資料仍須核對票號唯一性及末八碼擷取正確性（B-3）。系統不保存完整訂單編號或明文密碼。

```sql
-- ───────── 人 ─────────
CREATE TABLE users (
  id            TEXT PRIMARY KEY,                 -- ULID
  ticket_number TEXT NOT NULL UNIQUE,             -- 登入帳號；匯入前須核對唯一性
  password_hash TEXT NOT NULL,                    -- 訂單編號末八碼的 Argon2id 雜湊
  display_name  TEXT NOT NULL,
  avatar_id     TEXT NOT NULL,                    -- 固定系統頭像目錄中的穩定 ID；不存使用者上傳檔案
  school        TEXT,                             -- 選填
  status        TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','revoked')),
  role          TEXT NOT NULL DEFAULT 'attendee' CHECK (role IN ('attendee','worker','admin')),
  created_at    TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  last_seen_at  TIMESTAMPTZ
);
CREATE INDEX idx_users_role ON users(role);
CREATE INDEX idx_users_status ON users(status);

-- 票號作為帳號；末八碼以字串傳入密碼雜湊流程，保留前導零。
-- 匯入暫存區不得保存完整訂單編號；完成雜湊後即清除來源中的敏感欄位。

-- ───────── 議程 ─────────
CREATE TABLE agenda_slots (
  id            TEXT PRIMARY KEY,                 -- 與主站 sessions.ts 同一 id
  title         TEXT NOT NULL,
  type          TEXT NOT NULL,                    -- talk/workshop/keynote/roundtable/debate/...
  speaker       TEXT,
  room          TEXT,
  starts_at     TIMESTAMPTZ NOT NULL,
  ends_at       TIMESTAMPTZ NOT NULL,
  difficulty    INTEGER CHECK (difficulty IN (1,2,3)),
  prerequisites JSONB,
  summary       TEXT,
  zone          TEXT,                             -- basis / principle / application
  scoreable     BOOLEAN NOT NULL DEFAULT FALSE,
  published     BOOLEAN NOT NULL DEFAULT FALSE,
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_slots_time ON agenda_slots(starts_at);

-- ───────── 大會公告（D-40、D-42 至 D-46）─────────
CREATE TABLE announcements (
  id           TEXT PRIMARY KEY,
  category     TEXT, -- 發布者自行輸入的選填標籤；僅空格視為 NULL，不設分類主檔或篩選
  title        TEXT NOT NULL,
  body_markdown TEXT NOT NULL, -- 儲存原文；依 CommonMark + GFM 渲染並清理輸出
  published_by TEXT NOT NULL REFERENCES users(id), -- 原始發布者；worker/admin 由伺服器驗證
  published_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  unpublish_at TIMESTAMPTZ, -- 選填自動下架時間；NULL 表示不排程
  is_published BOOLEAN NOT NULL DEFAULT TRUE,
  is_pinned    BOOLEAN NOT NULL DEFAULT FALSE,
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
-- 公開列表先置頂，群組內依最近一次發布時間由新到舊；重上架時更新 published_at。
-- 公開查詢需排除已下架及已到自動下架時間的公告。
-- 排程到期後將 is_published 設為 FALSE 並寫入 system audit_log；工作人員亦可立即手動隱藏／下架。
-- unpublish_at 由後台以 Asia/Taipei 時間輸入，資料庫以 TIMESTAMPTZ 儲存。
-- 公告底部以 published_by 關聯 users.display_name 顯示原始發布者；編輯者由 audit_log 記錄。
CREATE INDEX idx_announcements_public_list
  ON announcements(is_pinned DESC, published_at DESC)
  WHERE is_published = TRUE;
CREATE INDEX idx_announcements_scheduled_unpublish
  ON announcements(unpublish_at)
  WHERE is_published = TRUE AND unpublish_at IS NOT NULL;

CREATE TABLE tags (
  id       TEXT PRIMARY KEY,
  label    TEXT NOT NULL,
  category TEXT NOT NULL,        -- basics/model/hardware/noise/algorithm/industry；為關鍵字分類欄位
  sort     INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE slot_tags (
  slot_id TEXT NOT NULL REFERENCES agenda_slots(id) ON DELETE CASCADE,
  tag_id  TEXT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
  PRIMARY KEY (slot_id, tag_id)
);

-- ───────── 設定（可後台調整，不需重新部署）─────────
CREATE TABLE config (
  key        TEXT PRIMARY KEY,
  value      JSONB NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
-- 例：lottery.qxp_per_ticket=150, quiz.open_before_end_minutes=5,
--     quiz.close_after_end_minutes=30, lottery.random_awards_enabled=true

CREATE TABLE scoring_rules (
  id           TEXT PRIMARY KEY,   -- quiz_correct, quiz_retry_correct, ask_question,
                                   -- workshop_attend, forum_opinion,
                                   -- ttt_first, ttt_win, gate_first, gate_complete
  label        TEXT NOT NULL,
  points       INTEGER NOT NULL,
  max_per_slot INTEGER,            -- NULL=不限
  max_per_user INTEGER,
  daily_cap    INTEGER,
  category     TEXT NOT NULL CHECK (category IN ('web','physical'))
);

CREATE TABLE levels (
  level    TEXT PRIMARY KEY,       -- Q / S / SS / SSS
  ord      INTEGER NOT NULL UNIQUE,
  min_qxp  INTEGER NOT NULL,
  gates    JSONB NOT NULL DEFAULT '[]'::jsonb,
  reward   JSONB
);

-- ───────── 帳本（只新增與標記，不刪除、不改分）─────────
CREATE TABLE score_events (
  id          TEXT PRIMARY KEY,
  user_id     TEXT NOT NULL REFERENCES users(id),
  rule_id     TEXT NOT NULL REFERENCES scoring_rules(id),
  points      INTEGER NOT NULL,            -- 正數入帳、負數反向補償；原事件不覆寫
  slot_id     TEXT REFERENCES agenda_slots(id),
  ref_type    TEXT,                        -- quiz/scan/manual/participation
  ref_id      TEXT,
  dedupe_key  TEXT NOT NULL UNIQUE,        -- 冪等鍵
  status      TEXT NOT NULL DEFAULT 'posted' CHECK (status IN ('posted','void')),
  reason      TEXT,
  actor_id    TEXT,                        -- 系統為 system:<job>，人工為 worker/admin id
  reverses_event_id TEXT UNIQUE REFERENCES score_events(id),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_score_user ON score_events(user_id, status);
CREATE INDEX idx_score_user_rule ON score_events(user_id, rule_id, slot_id);
-- migration 010：管理員全域／單一票號事件時間序瀏覽
CREATE INDEX idx_score_events_admin_created_id ON score_events(created_at DESC, id DESC);
CREATE INDEX idx_score_events_user_created_id ON score_events(user_id, created_at DESC, id DESC);

-- ───────── 答題 ─────────
CREATE TABLE quiz_versions (
  id          TEXT PRIMARY KEY,
  slot_id     TEXT NOT NULL REFERENCES agenda_slots(id),
  version_no  INTEGER NOT NULL,
  status      TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published','retired')),
  created_by  TEXT NOT NULL REFERENCES users(id),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  published_at TIMESTAMPTZ,
  UNIQUE (slot_id, version_no),
  UNIQUE (slot_id, id)
);

CREATE TABLE quiz_questions (
  id           TEXT PRIMARY KEY,
  version_id   TEXT NOT NULL REFERENCES quiz_versions(id),
  ord          INTEGER NOT NULL,
  body         TEXT NOT NULL,
  options      JSONB NOT NULL,     -- 字串陣列
  answer_index INTEGER NOT NULL,
  explanation  TEXT,
  UNIQUE (version_id, ord)
);

CREATE TABLE quiz_windows (
  slot_id  TEXT PRIMARY KEY REFERENCES agenda_slots(id),
  published_version_id TEXT NOT NULL,
  opens_at TIMESTAMPTZ NOT NULL,
  closes_at TIMESTAMPTZ NOT NULL,
  FOREIGN KEY (slot_id, published_version_id) REFERENCES quiz_versions(slot_id, id)
);

-- 對有答題任務的場次：opens_at = ends_at - 5 分鐘；closes_at = ends_at + 30 分鐘。
-- 按議程時區 Asia/Taipei 計算，資料庫統一以 UTC 儲存；後端是時窗判定的唯一依據。

CREATE TABLE quiz_attempts (
  id            TEXT PRIMARY KEY,
  user_id       TEXT NOT NULL REFERENCES users(id),
  slot_id       TEXT NOT NULL REFERENCES agenda_slots(id),
  quiz_version_id TEXT NOT NULL,
  attempt_no    INTEGER NOT NULL CHECK (attempt_no BETWEEN 1 AND 2),
  idempotency_key TEXT NOT NULL UNIQUE, -- 同次整份提交重送時回傳既有結果
  answers       JSONB NOT NULL,
  correct_mask  JSONB NOT NULL,
  points        INTEGER NOT NULL,
  explanation_viewed_at TIMESTAMPTZ,
  submitted_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (user_id, slot_id, attempt_no),
  FOREIGN KEY (slot_id, quiz_version_id) REFERENCES quiz_versions(slot_id, id)
);

-- 每題答對分別寫入 score_events；dedupe_key 為
-- quiz:{slotId}:{userId}:attempt:{attemptNo}:question:{questionId}，避免重送重複入帳，
-- 也保留第一次 6 分、第二次只計首次答錯題且每題 1 分的規則。

-- ───────── 實體任務 ─────────
CREATE TABLE physical_tasks (
  id                TEXT PRIMARY KEY,   -- ttt / gate
  name              TEXT NOT NULL,
  icon_key          TEXT NOT NULL DEFAULT 'task',
  description       TEXT NOT NULL,
  completion_method TEXT NOT NULL DEFAULT '',
  method_is_spoiler BOOLEAN NOT NULL DEFAULT FALSE,
  location_label    TEXT NOT NULL,
  location_detail   TEXT NOT NULL DEFAULT '',
  map_node_id       TEXT,
  list_position     INTEGER NOT NULL DEFAULT 0,
  opens_at          TIMESTAMPTZ,
  closes_at         TIMESTAMPTZ,
  difficulty        INTEGER NOT NULL CHECK (difficulty IN (1,2,3)),
  first_rule_id     TEXT NOT NULL REFERENCES scoring_rules(id),
  complete_rule_id  TEXT NOT NULL REFERENCES scoring_rules(id),
  max_per_user      INTEGER NOT NULL DEFAULT 1,
  is_outdoor_gate   BOOLEAN NOT NULL DEFAULT TRUE,
  active            BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE task_scans (
  id         TEXT PRIMARY KEY,
  user_id    TEXT NOT NULL REFERENCES users(id),
  task_id    TEXT NOT NULL REFERENCES physical_tasks(id),
  stage      TEXT NOT NULL CHECK (stage IN ('first','complete')),
  points     INTEGER NOT NULL,
  worker_id  TEXT NOT NULL REFERENCES users(id),
  dedupe_key TEXT NOT NULL UNIQUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- ───────── 獎勵 ─────────
CREATE TABLE badges (
  user_id     TEXT PRIMARY KEY REFERENCES users(id),
  token       TEXT NOT NULL UNIQUE,     -- 10 碼 Crockford Base32
  level_final TEXT,
  qxp_final   INTEGER,
  nfc_written BOOLEAN NOT NULL DEFAULT FALSE,
  handed_at   TIMESTAMPTZ,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CHECK (handed_at IS NULL OR nfc_written)
);

CREATE TABLE settlement_runs (
  id          TEXT PRIMARY KEY,
  cutoff_at   TIMESTAMPTZ NOT NULL,        -- 活動日 17:00 Asia/Taipei
  reason      TEXT NOT NULL,               -- scheduled / correction
  actor_id    TEXT,
  raffle_locked_at TIMESTAMPTZ,
  raffle_locked_by TEXT REFERENCES users(id),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE lottery_tickets (
  id           TEXT PRIMARY KEY,
  user_id      TEXT NOT NULL REFERENCES users(id),
  run_id       TEXT NOT NULL REFERENCES settlement_runs(id),
  ticket_no    INTEGER NOT NULL CHECK (ticket_no > 0),
  issued_at    TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  dedupe_key   TEXT NOT NULL UNIQUE,
  UNIQUE (run_id, user_id, ticket_no)
);

CREATE TABLE settlements (
  id           TEXT PRIMARY KEY,
  run_id       TEXT NOT NULL REFERENCES settlement_runs(id),
  user_id      TEXT NOT NULL REFERENCES users(id),
  level        TEXT NOT NULL,
  qxp          INTEGER NOT NULL,
  snapshot     JSONB NOT NULL,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (run_id, user_id)
);

CREATE TABLE raffle_draws (
  id          TEXT PRIMARY KEY,
  run_id      TEXT NOT NULL REFERENCES settlement_runs(id),
  started_by  TEXT NOT NULL REFERENCES users(id),
  started_at  TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
  roster      JSONB NOT NULL,               -- 抽獎開始時鎖定的票號／票券快照
  entrant_count INTEGER NOT NULL CHECK (entrant_count >= 0),
  UNIQUE (run_id)
);

-- 17:00 關閉大地遊戲計分及抽獎券發放，並產生一個 settlement_run。
-- 結算後若管理端更正，以反向帳本事件留痕並建立 reason='correction' 的新版 run；
-- 開獎前由管理端明確選定抽獎使用的 run_id（B-9）。

CREATE TABLE audit_log (
  id         TEXT PRIMARY KEY,
  actor_id   TEXT,
  action     TEXT NOT NULL,
  target     TEXT,
  before_state JSONB,
  after_state  JSONB,
  ip         TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
```

### 2.3 種子資料

```sql
INSERT INTO scoring_rules VALUES
 ('ttt_first','圈圈叉叉首次參與',15,NULL,1,NULL,'physical'),
 ('ttt_win','圈圈叉叉獲勝',15,NULL,1,NULL,'physical'),
 ('gate_first','邏輯閘首次收集',5,NULL,1,NULL,'physical'),
 ('gate_complete','邏輯閘完成運算',25,NULL,1,NULL,'physical'),
 ('quiz_correct','答題答對（每題）',2,NULL,NULL,NULL,'web'),
 ('quiz_retry_correct','答題重答答對（每題）',1,NULL,NULL,NULL,'web'),
 ('ask_question','講座提問／回答講者問題',10,1,NULL,NULL,'web'),
 ('workshop_attend','工作坊完整參與',30,1,NULL,NULL,'web'),
 ('forum_opinion','量子論壇發表個人看法',30,1,NULL,NULL,'web');

INSERT INTO levels VALUES
 ('Q', 0, 0,   '[]', '{}'),
 ('S', 1, 50,  '[{"mode":"all","of":[{"kind":"quiz_count","min":1}]}]',
              '{"accessory":["A"]}'),
 ('SS',2, 120, '[]',
              '{"accessory":["A","B"]}'),
 ('SSS',3,200, '[{"mode":"all","of":[{"kind":"outdoor_complete_count","min":1}]}]',
              '{"accessory":["A","B","C"]}');
```

**等級門檻（Q-14，D-22）**：本期採用 Q／S／SS／SSS 為 0／50／120／200 QXP；S 須完成至少一場答題，SS 無額外條件，SSS 須完成至少一項場外任務。這組門檻依移除心得與重點彙整後的任務分數及 1116 議程 CSV 可達性校準；議程凍結後再核對可達性。更改採用值須另有決議。

**G3 本期降級覆蓋（2026-11-27）**：不交付網站答題，等級改依已完成現場實體任務與有效 `ask_question` 提問事件合計判定，S／SS／SSS 為 3／5／7 次。提問事件須為正分、`posted` 且未被反向事件撤銷；實體任務須有完成階段及有效計分事件。這是本期交付規則，覆蓋上列原定 QXP 等級與額外條件；每 150 QXP 一張抽獎券規則不變。

**抽獎券（Q-8，D-20）**：每累積 150 QXP 發 1 張，不限張數；每位參加者券數為 `floor(該次結算 QXP / 150)`，不另加場次或網站停留券。17:00 停止計分與發券。管理員開始抽獎程序時，系統依選定的結算版本產生票券名單快照並鎖定；此後不得變更該次抽獎使用的版本（B-9）。

**gates 語意**：`gates` 是群組陣列，群組之間一律 AND；群組內 `mode` 決定 AND／OR。

---

## 3. 計分引擎

### 3.1 唯一入口

```ts
type AwardInput = {
  userId: string;
  ruleId: string;
  slotId?: string;
  refType?: string;
  refId?: string;
  dedupeKey: string;       // 必填，呼叫端負責構造
  actorId?: string;        // 人工操作時必填
  pointsOverride?: number; // 僅 quiz 逐題計分使用，且需白名單
};

async function award(db: Database, input: AwardInput): Promise<AwardResult>
```

規則：

1. **分數一律由 `scoring_rules` 讀取**；`pointsOverride` 只允許 `quiz_correct` / `quiz_retry_correct` 兩條規則使用，且上限為規則分值。
2. `INSERT ... ON CONFLICT(dedupe_key) DO NOTHING`，檢查 `RowsAffected == 0` 即視為已計分（回 200，訊息「已計分」）。
3. `max_per_slot` 與 `max_per_user` 限制各自範圍內的有效入帳事件數；`daily_cap` 限制該使用者／規則於 Asia/Taipei 當日的有效點數總和。計數與點數上限都必須在**同一交易**內檢查，反向事件會沖回原事件的點數及名額。
4. 每次寫入都伴隨 `audit_log`（`action='award'`）。
5. 更正／撤銷不覆寫原帳本列：新增一筆帶負分的反向事件，以 `reverses_event_id` 指向原事件，並以 `dedupe_key` 防止重複補償。有效總分為 `SUM(points) WHERE status='posted'`。每筆人工調整均須有原因、操作者與時間。

### 3.2 dedupe key 規範

| 任務 | key |
| --- | --- |
| 答題 | `quiz:{slotId}:{userId}:attempt:{attemptNo}:question:{questionId}`（每次作答逐題入帳） |
| 掃碼 | `scan:{taskId}:{stage}:{userId}` |
| 提問 | `ask:{slotId}:{userId}` |

### 3.3 答題計分（精確規格）

```
Q = 5，每題 2 分，滿分 10
第 1 次：correct[i] ? 2 : 0
第 2 次：只對「第 1 次答錯」的題目給分，correct[i] ? 1 : 0
最終分數 = 兩次相加（上限 10）
```

- 每次作答須帶目前已發布的 `quiz_version_id`；作答與計分都依該版本保存。發布新版不改寫舊作答或其正解依據。
- 第 2 次必須在看到解析後才開放（前端顯示解析，後端記錄 `explanation_viewed_at`）。
- 時窗：`opens_at = agenda_slots.ends_at - 5 分鐘`；`closes_at = agenda_slots.ends_at + 30 分鐘`。只替有答題任務的場次建立時窗；均依 Asia/Taipei 議程時間計算並以 UTC 儲存。
- 同一 `idempotency_key` 重送須回傳原作答結果；每題分數以獨立 `dedupe_key` 寫帳。第一次答錯的題目才可在第二次取得 1 分，不能藉由重送或第三次提交加分。
- 伺服器時間判定，前端倒數只是顯示。
- 未在時窗內 → 423 Locked。

### 3.4 等級推導

```ts
function gatesSatisfied(groups: GateGroup[], facts: Facts): boolean {
  // 群組之間 AND
  return groups.every(g =>
    g.mode === 'any'
      ? g.of.some(c => facts[c.kind] >= c.min)
      : g.of.every(c => facts[c.kind] >= c.min)
  );
}

function deriveLevel(qxp: number, facts: Facts, levels: LevelRow[]): string {
  const sorted = levels.sort((a, b) => b.ord - a.ord);
  for (const lv of sorted) {
    if (qxp < lv.min_qxp) continue;
    if (gatesSatisfied(JSON.parse(lv.gates), facts)) return lv.level;
  }
  return 'Q';
}

type Facts = {
  quiz_count: number;               // 已提交的 quiz_attempts（去重場次）
  qualifying_activity_count: number; // G3：完成的不同現場任務 + 有效 ask_question 事件
};
```

`deriveLevel` 上方展示的 QXP／答題／場外任務條件為原始產品基準。依 G3，本期等級使用 `qualifying_activity_count`，不讀取網站答題或 `is_outdoor_gate` 條件。

效能：500 人 × 每次請求算一次等級 = 一個 `SUM` 加活動計數查詢。`/api/me` 回傳個人檔案摘要及展開詳情所需資料：本人顯示名稱、學校、頭像 ID、等級、G3 活動數、下一級所需活動次數、QXP、抽獎券數及距下一張券進度。本期等級只依已完成的現場任務與有效 `ask_question` 事件合計判定；不顯示答題或場外任務作為升級條件。抽獎券數依有效 QXP 換算為 `floor(QXP / 150)`；17:00 後依結算快照停止更新。目前 API 使用 `Cache-Control: private, no-store`；通過資料庫查詢、隱私與容量驗收後，才評估是否加入 5 秒快取。前端顯示六款固定 QRACON 貓咪配色，透過 `GET /api/me/avatars` 載入目錄，並以 `PATCH /api/me/avatar` 更新本人既有 `avatar_id`；不提供圖片上傳。

**結算與抽獎（B-9，D-26）**：12/13 17:00 關閉計分與發券並建立初始 `settlement_run`。抽獎程序開始前，管理員可依佐證修正 17:00 前已發生的漏登／誤登；漏登依資料庫任務與計分規則補入帳本，誤登新增反向帳本事件，兩者均以新版結算快照留痕。管理員明確開始抽獎時，在同一交易中鎖定所選 `run_id`、票券名單與 `raffle_draws.roster`，並記錄操作人及時間。開始後不修改該次抽獎使用的版本或名單。

**目前後端切片狀態**：`server/cmd/qracon` 提供 Go HTTP 啟動程式、PostgreSQL `database/sql` pool、Redis 連線、啟動時執行內嵌 migration、資料庫與 Redis 健康檢查及有逾時的 graceful shutdown；預設只監聽 `127.0.0.1:8080`。啟動需設定 `DATABASE_URL`、`REDIS_URL`、`RATE_LIMIT_HMAC_KEY` 及 `CORS_ALLOWED_ORIGINS`。migration 目前只適用空白資料庫，尚未在實際資料庫執行。`server/internal/auth` 提供票號／訂單末八碼登入、Argon2id 密碼驗證、12 小時 Redis opaque session、登出撤銷、資料庫角色重查、IP token bucket、帳號漸進延遲、trusted-proxy-aware IP 解析及 Origin allowlist；`POST /api/auth/login` 和 `/api/auth/logout` 已掛入 router。任務總覽、工作人員掃碼及管理員結算路由已使用此 principal 做身分與角色限制。`server/internal/tasks` 提供登入者任務清單讀取，`GET /api/tasks/overview` 僅回傳該登入者進度、伺服器判定的開放狀態及最近轉換時間。`server/internal/profile` 提供 `GET /api/me` 本人檔案讀取，router 限 attendee，且回應不快取；截止前使用即時帳本，截止後使用最新結算快照。`server/internal/scoring` 提供 `POST /api/worker/scan`；參加者憑證格式仍由宿主注入的 opaque resolver 判定。`server/internal/settlement` 提供初始結算快照、具原因的反向計分事件、依佐證補登實體任務及抽獎名單鎖定；補登 API 為 `POST /api/admin/score-events/backfill`，僅接受 17:00 前且符合任務時窗的事件，依 DB 規則取點數，並在同一交易寫入帳本、掃描、稽核紀錄與新版快照。`POST /api/admin/score-events/{eventID}/reverse` 新增反向帳本事件；`GET`／`POST /api/admin/settlements/snapshots` 列出／建立快照，`POST /api/admin/settlements/lottery-lock` 鎖定選定版本並具體化票券名單。快照重用會比對來源指紋（參加者資格、帳本、任務、計分規則及等級門檻）；來源改變時建立新版本，抽獎鎖定會拒絕過期快照。`GET /api/me/avatars` 回傳固定系統貓咪目錄，`PATCH /api/me/avatar` 僅接受目錄內 ID 並更新登入者既有頭像欄位；兩者限 attendee 且使用 `private, no-store`。正式使用者匯入、參加者憑證 resolver、權威任務與計分種子、實際資料庫／Redis 整合及部署仍未完成；因此不可視為活動環境已完成。

---

## 4. API

| 方法 | 路徑 | 角色 | 說明 |
| --- | --- | --- | --- |
| POST | `/api/auth/login` | 公開 | `{ticketNumber, password}` → 票號與訂單編號末八碼驗證成功後回傳 opaque bearer token；不回傳密碼、雜湊或完整訂單編號 |
| POST | `/api/auth/logout` | 登入 | 撤銷 Redis session；前端清除 `sessionStorage` token |
| GET | `/api/auth/session` | 登入（attendee／worker／admin） | 回傳 `{role}`；角色每次由資料庫重新讀取，不接受 query string，`Cache-Control: private, no-store`。前端只用來決定是否顯示「掃碼計分」（worker、admin）與「後台管理」（admin）入口，實際權限仍由各 API 驗證 |
| GET | `/api/me` | attendee | 僅依已驗證 principal 讀取本人顯示名稱、學校、頭像 ID、G3 活動數與等級、QXP、抽獎券及進度；回應為 `private, no-store`。截止前讀即時帳本，截止後讀最新結算快照；缺少 `scoring.cutoff_at` 或截止後快照時回 `503 profile_unavailable` |
| GET | `/api/me/results` | attendee | 僅依已驗證 principal 讀取本人會後成果摘要；須由管理員開啟會後功能、資料庫時間已達截止且本人有同截止時間的結算快照。回傳等級、有效活動數、QXP、抽獎券數及快照版本／時間；不包含其他參加者資料，採 `private, no-store`（ACC-15） |
| GET | `/api/me/avatars` | attendee | 回傳固定六款 QRACON 貓咪頭像目錄；`private, no-store` |
| PATCH | `/api/me/avatar` | attendee | `{avatarId}` 僅接受目錄內 ID，依已驗證 principal 更新本人既有 `users.avatar_id`；不接受圖片檔或任意路徑，回應 `private, no-store` |
| GET | `/api/announcements` | attendee／worker／admin 登入 | 僅回傳已發布且尚未到自動下架時間的公告，依 `is_pinned DESC, published_at DESC` 排序；回傳選填 `category` 標籤、`bodyMarkdown` 原文及原始發布者 `publishedByDisplayName`，不提供公告搜尋或篩選；未登入請求拒絕（D-38、D-42 至 D-46） |
| GET | `/api/staff/announcements` | worker／admin | 後台管理清單，包含已發布、已排程及已下架公告、分類、原始發布者署名、置頂狀態與 `unpublishAt` |
| POST | `/api/staff/announcements` | worker／admin | 後台建立並發布公告；接受標題、Markdown 原文、選填分類及選填 `unpublishAt`。分類去除首尾空白，空字串視為未填；時間須為帶 `+08:00` 的 RFC3339 字串且晚於資料庫時間。伺服器驗證角色並指定原始發布者帳號。API 儲存並回傳 Markdown 原文，不產生 HTML；前端渲染時仍須清理不安全 HTML／網址，且圖片限 HTTPS（D-40、D-43 至 D-46） |
| PATCH | `/api/staff/announcements/:id` | worker／admin | 編輯標題／Markdown 原文／分類／`unpublishAt`、置頂狀態或發布狀態；不覆寫原始發布者。可立即隱藏／下架；下架不刪除資料，重新上架更新 `published_at`。自動下架到期後停止公開並以 null actor 寫入 `audit_log`；每次異動記錄操作者、時間及前後狀態（D-42 至 D-46） |
| GET | `/api/agenda` | 公開 | 議程清單（含 `scoreable`、標籤） |
| GET | `/api/agenda/:id` | 公開 | 議程詳情；登入者可取得自己的答題狀態，匿名回應不含個人狀態 |
| GET | `/api/map` | 登入 | 節點狀態（`locked/explored`）、標籤分群 |
| GET | `/api/catalog` | 公開；登入時附本人資料 | 量子概念與徽章條目及各自揭露層級；回應不含未公開欄位。登入者最多只會收到本人的取得狀態及 `{method, at}`；取得方式與時間由有效的伺服器任務／答題事件推導。匿名回應不含取得狀態，也不回傳他人紀錄（D-59） |
| GET | `/api/tasks/overview` | 登入 | 回傳任務清單與詳情所需資料（任務圖示 key、標題、QXP 獎勵、列表位置、說明、完成方法、詳細位置、地圖節點 ID、難度及 `methodIsSpoiler`），並分開回傳任務開放狀態（`upcoming/available/closed`）與本人進度（`not_started/in_progress/completed`）；包含 `serverTime`、最近狀態切換的 `nextTransitionAt`，不回傳他人進度。選取任務後由同一中央視窗顯示詳情，不需額外請求另一份詳情文件。標記為防劇透的方法仍回傳原文，由前端預設模糊並在使用者點選「顯示方法」後揭露；離開詳情時重設顯示狀態，這只控制呈現，不代表權限或計分條件（D-52、D-53） |
| GET | `/api/tags/categories` | 公開 | 內容標籤知識類別總表 |
| GET | `/api/tags/:id` | 公開 | 單一標籤介紹、知識類別與相關議程 |
| GET | `/api/quiz/:slotId` | 登入 | 目前已發布版本的題目（不含答案）、時窗、剩餘次數及 `quizVersionId` |
| POST | `/api/quiz/:slotId/attempt` | 登入 | `Idempotency-Key: <unique-key>` + `{quizVersionId, answers:number[]}` → 分數、正解、解析；同一 key 重送回傳既有作答結果，不重複入帳 |
| POST | `/api/worker/scan` | worker | 掃描參加者個人 QR Code 後送出 `{participantCode, taskId, stage}`；伺服器以可信 resolver 驗證工作人員及不透明參加者憑證，依任務時窗、17:00 截止及資料庫計分規則冪等入帳 |
| POST | `/api/worker/question` | worker／admin | `{participantCode, slotId}` → 由可信參加者與議程時段 resolver 查證，每位參加者每時段最多記錄一筆有效提問，依 DB `ask_question` 規則計分；不接受客戶端點數或提問文字 |
| GET／POST | `/api/admin/settlements/snapshots` | admin | 列出／建立 17:00 後結算快照；已接入目前 Go router |
| GET | `/api/admin/score-events` | admin | `{limit?, before?}` → 以建立時間與事件 ID 倒序分頁列出帳本事件，僅管理員可讀且不快取 |
| POST | `/api/admin/score-events/search` | admin | `{ticketNumber, limit?, before?}` → 以 JSON body 中的票號完全相符搜尋，避免票號進入 URL；僅管理員可讀且不快取 |
| POST | `/api/admin/score-events/{eventID}/reverse` | admin | 依原因新增反向帳本事件並更新快照 |
| POST | `/api/admin/score-events/backfill` | admin | `{participantId, taskId, stage, occurredAt, reason, evidenceRef}`；抽獎鎖定前依佐證補登符合任務時窗的 17:00 前實體任務，以 DB 規則計分並更新快照 |
| POST | `/api/admin/settlements/lottery-lock` | admin | `{snapshotId}` → 檢查來源指紋後鎖定快照並具體化抽獎票券名單 |
| POST | `/api/admin/quiz/:slotId/versions` | admin | 建立題庫草稿版本，維護題目、選項、正解與解析 |
| POST | `/api/admin/quiz/:slotId/versions/:versionId/publish` | admin | 發布場次題庫版本；答題開始後的修改須建立新版，不覆寫舊版本 |
| GET | `/api/admin/post-event/feature` | admin | 讀取會後功能目前狀態及最近一次切換者／時間 |
| POST | `/api/admin/post-event/feature` | admin | `{enabled}` 手動開放／關閉會後功能；狀態與稽核前後值、操作者及時間同交易提交，不設自動期限 |
| POST | `/api/admin/badges/revoke` | admin | `{token}` 原 token 換成新 token，回傳 `{replacementToken}`；同交易重置 NFC 製作／交付狀態並寫稽核紀錄，不記錄新舊 token，回應 `private, no-store` |
| POST | `/api/admin/badges/status` | admin | `{token, action}`；`action` 為 `written` 或 `handed`。標記寫入／交付狀態並回傳 `{nfcWritten, handedAt}`；交付前必須已標記寫入，重複操作冪等，稽核不包含 token，回應 `private, no-store` |
| GET | `/api/badges/:token` | 公開；可選 Bearer | 只讀抽獎鎖定快照的等級、QXP、有效行動總數及 `isOwner`；token 必須已寫入並交付，且會後功能已開啟，回應 `private, no-store` |
| GET | `/api/admin/export.csv` | admin | 匯出活動所需名單、等級、配件及 NFC token |
| GET | `/b/:token` | 公開 | NFC 徽章落地頁（見 §5） |

此表是 API 契約基準，包含尚未實作或接入的項目。Go router 已掛入登入／登出、本人任務與檔案／成果讀取、工作人員掃碼與提問計分、管理員結算、會後開關及 NFC 撤銷／寫入／交付狀態與公開徽章查詢切片；登入和受保護路由需要 PostgreSQL、Redis、可信設定及資料庫中的使用者。掃碼與提問計分仍需宿主注入參加者憑證 resolver；提問計分另需可信議程時段 resolver，正式環境未提供前會回 `503 scoring_unavailable`，本機沙盒只注入合成時段。管理員帳本清單預設 50 筆、上限 100 筆，以 `nextCursor` 作為 `before` 參數續頁；票號搜尋使用 POST body 的完全相符條件，避免票號進入 URL。管理更正前可藉此查到事件 ID，但反向 API 會另行驗證更正資格。公開徽章 JSON API 與 Astro `/b/:token` fallback 頁已完成程式切片；API 及 fallback 尚未在正式 PostgreSQL／Redis 或 GitHub Pages 驗收。錯誤回應格式為 `{ "error": "..." }`。已掛入切片目前使用 `400` 請求格式錯誤、`401` 未登入或登入失敗、`403` 角色不足、來源不允許或會後成果尚未開放、`404` 任務、徽章 token、快照或提問時段不存在、`409` 計分上限、結算衝突或成果尚未就緒、`422` 參加者憑證無效、`423` 計分時窗關閉、`429` 登入限流、`503` 必要設定或服務不可用、`500` 未預期伺服器錯誤及 `405` 不支援的方法；各端點僅使用其實際需要的狀態碼，尚未實作項目不保證已具備此錯誤契約。

`/api/tasks/overview` 的 `serverTime` 與 `nextTransitionAt` 由 API 產生；前端到達轉換時間後重新取資料，不能用裝置時鐘決定任務狀態。`physical_tasks.opens_at` 與 `closes_at` 是每項實體任務的伺服器權威開放區間，兩者都必須有值且 `closes_at > opens_at`；缺少時程的任務目錄整體不提供服務。`list_position` 是管理者設定的同難度排序位置。`icon_key` 對應前端受控圖示，單一 `qxpReward` 為完整完成該任務可取得的總 QXP（首次及完成規則分值相加），`location_label` 提供任務列表使用的場地名稱；詳情另顯示 `location_detail`，並可用 `map_node_id` 定位地圖節點。本人進度依本人 `task_scans` 計算：無紀錄為 `not_started`，只有 `first` 為 `in_progress`，有 `complete` 為 `completed`。`method_is_spoiler` 是完成方法的畫面呈現設定；使用者主動揭露後離開詳情即重設為模糊，不影響資料存取、任務開放或計分。心得筆記已移除，任務進度只表示答題與實體任務狀態，不提供投稿、待審或退回狀態。

---

## 5. NFC 徽章

### 6.1 規格

| 項目 | 值 |
| --- | --- |
| 晶片 | NTAG213（144 bytes 使用者記憶體）／NTAG215 備選 |
| 記錄 | 單一 NDEF URI record |
| URL | `https://<quest-domain>/b/<10 碼 Crockford Base32>` |
| 長度 | 約 50 bytes（含 `https://`、網域、路徑），餘裕充足 |
| token 熵 | 10 碼 × 5 bits = 50 bits；500 枚碰撞機率 ≈ 0 |
| 撤銷 | 管理員呼叫 `POST /api/admin/badges/revoke` 替換 `badges.token`；舊 token 對公開 API 回 `404 badge_unavailable`。Astro fallback 頁可顯示尚未啟用提示；靜態 Pages 深層連結第一個 HTTP 回應仍為 404 |

管理員撤銷請求以 JSON body 傳入 `{ "token": "<目前 token>" }`，不得放在 URL；成功回傳新 token 供重寫 NFC，並將 `nfc_written` 設為 `FALSE`、`handed_at` 清空。新舊 token 都不寫入稽核紀錄，回應設為 `private, no-store`。`POST /api/admin/badges/status` 以 `{ "token": "<目前 token>", "action": "written" }` 記錄已完成寫入，或以 `"action": "handed"` 記錄已交付；未標記寫入前不得標記交付。重複操作回傳既有狀態且不新增稽核紀錄；狀態改變與稽核紀錄同交易提交，稽核目標僅含 badge user ID，不含 token。`011_badge_handoff_requires_written.sql` 另以 PostgreSQL CHECK constraint 防止任何寫入路徑建立「未寫入但已交付」的狀態。公開 `GET /api/badges/:token` 允許匿名讀取；選擇附 Bearer 時只在有效登入者為該徽章持有人的 active attendee 時回傳 `isOwner: true`。此端點先共享鎖定並檢查會後開關，再要求 token 已寫入、已交付且能對應抽獎鎖定快照；只回傳快照等級、QXP、有效行動總數及 owner 布林值，不讀取 badge 結算快取，也不回傳身分資料。錯誤狀態包括開關關閉 `403 post_event_feature_closed`、不可用徽章 `404 badge_unavailable`、無效 Bearer `401 unauthorized`、服務不可用 `503 badge_service_unavailable`；成功與錯誤均為 `private, no-store`。Astro `404.html` fallback 依 `BASE_URL` 載入 `/b/:token` 頁；只有 `404 badge_unavailable` 顯示尚未啟用，其他錯誤分流為服務錯誤。持有人成功後才讀本人成果，且要求回應期間 session 未改變；離頁時中止請求並清除私人成果，從 back-forward cache 恢復時重新查徽章。`public-badge-api-v1` 欄位與後端語意不變。正式 DB／Redis、瀏覽器帳號切換／back-forward cache 及 Pages 部署尚未驗收。

### 6.2 落地頁行為

| 情境 | 顯示 |
| --- | --- |
| token 有效、未登入 | 顯示 API 提供的等級、QXP、有效行動總數與登入連結；不顯示直接識別資料或未提供的地圖足跡 |
| token 有效、已登入本人 | `isOwner: true` 且 session 未改變時讀 `/api/me/results` 顯示本人回顧；不顯示 user ID 或 `snapshotVersion` |
| token 有效、已登入其他帳號 | 只顯示公開摘要，不將目前帳號的本人回顧標成持有人回顧 |
| token 無效／未啟用 | API 回 `404 badge_unavailable` 時顯示「這枚徽章尚未啟用」及登入連結；其他 API 404 顯示服務錯誤 |
| 會後成果尚未開放 | API 回 `403 post_event_feature_closed` 時顯示成果尚未開放 |

理由：徽章 token 可被轉傳，因此免登入頁只提供不含直接識別資料的摘要；完整成果須登入查看。使用者已確認免登入頁不顯示個人識別資料（Q-10）。依 Q-12（D-21），系統不收集或保留具機密性的個人資料；只保留帳號與活動運作必要的票號、密碼雜湊及活動紀錄，不匯入後保存完整訂單編號或明文密碼。

### 6.3 寫入流程（12/09–12/10）

1. 匯出 `token,user_id` CSV。
2. 用 `nfcpy`／`libnfc` 批次寫入，每寫 50 枚抽驗 5 枚。
3. 驗測清單：iOS Safari、Android Chrome 各 5 支；螢幕鎖定狀態下感應。
4. 對照表（實體編號 ↔ token ↔ 姓名）另存，不入 DB 的公開欄位。

---

### 5.4 會場 NFC 碎片尋寶（D-64）

此玩法與上方 D-13 NFC 吊飾 token、公開成果頁及 `badges` 吊飾資料表完全分開。總數固定為 13 枚碎片，每張 NFC 卡各代表一枚；任選 11/13 枚可解鎖同一枚「會場尋寶者」徽章，集齊 13/13 枚再另外解鎖「碎片全收集」成就。碎片是蒐集單位，不各自算成獎勵，也不增加 QXP、等級或抽獎券。

資料層須為每位參加者、每枚碎片保留唯一取得紀錄（`user_id + fragment_id`），包含取得方式及伺服器確認時間；重複感應同一張卡採冪等處理。11/13 徽章與 13/13 成就各自保存門檻達成方式與時間，並與每枚碎片的取得紀錄分開。卡片憑證解析及 NFC 手機讀取／API 路徑待 Q-20 現場驗證後定稿；前端不得傳入或公開未驗證的碎片進度、卡片 UID 或 credential。未整合前圖鑑只顯示規則與「尚未開放」，不得出現假進度。

## 6. 壓測與容量

### 6.1 假設

- 活動預估 500 人；服務驗收目標為 300 人同時登入、300 個有效使用者連線連續 15 分鐘，並承受 100 rps 寫入。
- 裝置端以靜態頁面為主；地圖頁才載入 Three.js，供三島地圖的少量 3D 地標與可旋轉視角使用。只在初次顯示、旋轉操作或尺寸改變時繪製，操作結束後停止；限制畫布 pixel ratio 約 1.25、重用重複物件（`InstancedMesh`）、延遲載入及壓縮資產，離開地圖時釋放 GPU 資源。WebGL 不可用時以 SVG／DOM 保留核心地圖瀏覽與議程資訊。

### 6.2 k6 腳本場景

| 場景 | 腳本 | 通過標準 |
| --- | --- | --- |
| 登入風暴 | 300 人同一 NAT 同時登入，使用票號＋訂單末八碼；另覆蓋每帳號錯誤密碼情境 | p95 < 1 秒，0 個 5xx；合法使用者不得因共用 IP 被誤擋 |
| 持續連線 | 300 位已登入使用者持續 15 分鐘（agenda/map/me/任務總覽） | 讀取 p95 < 300 ms，0 個 5xx |
| 寫入 | 逐步加壓至 100 rps（作答、計分與掃碼） | p95 < 500 ms，0 個 5xx，無重複計分 |
| 掃碼 | 30 VU 工人連續掃碼 | 每筆 < 300 ms，dedupe 正確 |

### 6.3 壓測後檢查

- `SELECT user_id, SUM(points) FROM score_events GROUP BY user_id ORDER BY 2 DESC LIMIT 5` → 不得超過理論上限。
- `SELECT dedupe_key, COUNT(*) FROM score_events GROUP BY 1 HAVING COUNT(*)>1` → 必須為 0。

---

## 7. 安全與隱私

| 項目 | 做法 |
| --- | --- |
| Session | opaque bearer token 僅存於前端 `sessionStorage` 並經 `Authorization` header 傳送；Redis 保存 token 雜湊及 12 小時 TTL；登出可撤銷 |
| 跨來源請求 | CORS 僅允許正式 Pages 來源；所有寫入請求檢查 `Origin`；不使用跨站 Cookie，因此不以 Cookie 作 session，也不依賴 CSRF token |
| 登入憑證 | 票號作帳號、訂單末八碼作密碼；末八碼以字串處理並保留前導零，只保存 Argon2id 雜湊；完整訂單編號與明文密碼不得進資料庫、URL 或日誌 |
| 限流（B-10，D-27） | 帳號主要限流：10 分鐘內累積 5 次失敗後，後續驗證前依 2、4、8、16、30 秒延遲，最高 30 秒；成功登入或 10 分鐘失敗視窗清空後重設，不永久鎖帳號。來源 IP 使用 Redis token bucket，容量 600、每秒補充 30 次；單一錯誤不觸發 NAT 封鎖。以同一 NAT 300 人情境驗收 |
| 角色 | 每次請求從 DB 讀 `role`，不以用戶端提供的角色欄位授權 |
| 輸入 | 驗證欄位型別、長度與範圍；暱稱上限 20 字；HTML 輸出轉義 |
| 頭像 | `GET /api/me/avatars` 提供固定系統目錄；`PATCH /api/me/avatar` 僅接受目錄列出的 `avatarId` 並由登入 principal 決定更新對象，不提供圖片上傳或使用者自訂檔案路徑 |
| 輸出 | 不提供列舉使用者 API；`/api/me` 只回本人 |
| 個資 | 不收集或保留具機密性的個人資料；只保留登入與活動運作必要的票號、訂單末八碼密碼雜湊及活動紀錄，不保存完整訂單編號或明文密碼（Q-12） |
| 日誌 | 不記錄密碼、完整訂單編號或 bearer token；保留必要的操作稽核欄位。公開 NFC 頁不提供直接識別資料 |
| 保存 | 不另設具機密性個人資料的保存期限；系統不保留此類資料。票號、密碼雜湊及活動紀錄僅作帳號與活動運作所需，依資料最小化原則控管 |
| 備份 | 由自架環境設定每日資料庫備份與異地／離機副本；保留期暫以 14 天為目標，並安排實際還原演練 |

---

## 8. 營運手冊（事故分級）

| 級別 | 定義 | 處理 | 決策者 |
| --- | --- | --- | --- |
| P0 | 全站不可用／無法登入／分數全錯 | 立即回滾上一個版本；工人切紙本；廣播 | 技術負責人 |
| P1 | 單一功能失效（答題、掃碼） | 30 分鐘內修或關閉該功能並公告 | 技術負責人 |
| P2 | 效能下降、個別錯誤 | 記錄、排入當日修 | 值班工程 |
| P3 | 文案、樣式 | 活動後處理 | 設計 |

**回滾**：靜態前端回復上一個 GitHub Pages artifact／版本；API 依自架部署方式回復上一版。DB 遷移保持向前相容（優先只加欄位，不刪不改型別），並先確認可從備份還原。

**手動更正**：工作人員的有效提問使用 `/api/worker/question`，不接受任意原因或點數；漏登實體任務由管理員依佐證使用 `/api/admin/score-events/backfill` 補登，誤登使用反向事件 API 更正。兩類管理員更正均須留下原因與稽核紀錄，活動後抽核 100%。

---

## 9. 對外介面契約（給設計與內容組）

`agenda.json`（由主站匯出，冒險者網站唯一議程來源）：

```json
{
  "generatedAt": "2026-12-01T10:00:00+08:00",
  "slots": [
    {
      "id": "quantum-annealing",
      "title": "量子退火介紹及應用",
      "type": "talk",
      "speaker": "歐家和",
      "room": "國際會議廳",
      "startsAt": "2026-12-13T10:10:00+08:00",
      "endsAt": "2026-12-13T10:40:00+08:00",
      "difficulty": 2,
      "prerequisites": "基本量子位元概念",
      "summary": "…",
      "zone": "application",
      "scoreable": true,
      "tags": ["quantum-annealing", "optimization"]
    }
  ],
  "tags": [
    { "id": "quantum-annealing", "label": "量子退火", "category": "model" }
  ]
}
```

**匯入規則**：以 `id` upsert；`scoreable=false` 的場次不出現在地圖計分節點；已存在的標籤不可刪除（只可停用），避免歷史帳本失去參照。

**來源欄位正規化**：1116 議程 CSV 以矩陣儲存格底色表達三個 `zone`，沒有結構化區域欄位；匯入前需依議程組確認的分區寫入 `basis`／`principle`／`application`，不可只靠場地或時段推定。講座關鍵字 PDF 分開列出關鍵字及知識類別；依 D-56，`tags.category` 是關鍵字的分類欄位，同類別的不同關鍵字仍保留為不同 `tags` 記錄，關鍵字及其議程關聯屬於量子圖鑑／議程內容資料；不設地圖導向的每場關鍵字上限，也不要求在地圖上顯示。PDF 中「量子優勢不等於『現在就比較快』」依 D-55 排除，不得匯入網站標籤或量子圖鑑資料；來源 PDF 僅作追溯資料。
