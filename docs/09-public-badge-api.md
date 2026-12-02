# 公開 NFC 徽章摘要 API

- 規格版本：`public-badge-api-v1`
- 範圍：定義匿名摘要 JSON、持有人判定及 `/b/<token>` Astro 靜態頁整合。
- 來源規格：`public-badge-api-v1`，前端實作前 SHA-256 `fc6d07aeae400217553a6762cf68c978bc744556a0e616f9ea3185ef88bb4f55`。
- 前端整合：收到 `isOwner: true` 才可載入既有 `GET /api/me/results`；該端點仍獨立驗證登入身分。不同帳號掃描徽章時，不得把目前登入者的回顧標成該徽章持有人的回顧。

## API

`GET /api/badges/{token}`

- 路徑 token 為 10 碼大寫 Crockford Base32。
- 不需要登入。可選擇附上 `Authorization: Bearer <session>` 以確認目前登入者是否為徽章持有人。
- 不接受 query string 或 request body。
- 成功回應為 `200 application/json`：

```json
{
  "level": "SS",
  "qxp": 750,
  "qualifyingActivityCount": 7,
  "isOwner": false
}
```

| 欄位 | 定義 |
| --- | --- |
| `level` | 抽獎鎖定快照中的最終等級；值為 `Q`、`S`、`SS` 或 `SSS`。 |
| `qxp` | 同一快照中的非負整數 QXP。 |
| `qualifyingActivityCount` | 同一快照的有效計分行動總數，對應 `settlement_snapshot_users.qualifying_activity_count`。結算規則以不同的有效實體任務數及有效提問紀錄數計算；此 API 不拆分場次、概念或區域。零是有效數值，不代表快照不存在。 |
| `isOwner` | 僅當有效登入 principal 是 active attendee，且其 ID 與 token 對應徽章持有人相同時為 `true`。匿名、其他參加者、工作人員及管理員皆為 `false`。不回傳任一方 ID。 |

## 公開與結算條件

- `post_event_feature.enabled` 為全站會後開關。關閉時，在查詢 token 前一律回 `403 post_event_feature_closed`；不得藉此辨識 token 是否存在。讀取期間以共享列鎖保護開關，與既有本人成果 API 一致。
- 只有 `badges.nfc_written = true`、`handed_at IS NOT NULL`，且 token 可對應到 `lottery_draw_locks` 指向的 `status = 'locked'` 快照使用者列時，才回傳摘要。
- 查詢必須依抽獎鎖定快照讀取 `level`、`qxp` 及行動數，不讀取可被後續快照更新的 `badges.level_final`／`qxp_final` 快取。
- token 不存在、格式錯誤、已撤銷、未寫入、未交付或尚無可公開的鎖定快照時，統一回 `404 badge_unavailable`。前端對此狀態顯示「這枚徽章尚未啟用」及登入連結；待交付徽章或尚未鎖定結果也使用同一提示。
- 若附上無效或過期 Bearer token，回 `401 unauthorized`；前端可清除該憑證後以匿名方式重試。其他服務或資料庫不可用時回 `503`。

## 回應限制

- 成功回應只含上表四欄；不回姓名、信箱、頭像、user ID、token、票數、快照 ID／版本、操作時間或其他參加者資料。
- 成功與錯誤回應均使用 `Cache-Control: private, no-store`；另設 `Vary: Authorization`、`X-Content-Type-Options: nosniff` 及 `Referrer-Policy: no-referrer`。目前前端或瀏覽器不得跨登入、登出、切換帳號沿用快取結果。
- `403 post_event_feature_closed` 表示全站會後成果尚未開放，前端顯示「活動回顧目前未開放」。
- 錯誤狀態碼：`400 invalid_request`（query string／request body）、`401 unauthorized`（無效或過期 Bearer）、`403 post_event_feature_closed`、`404 badge_unavailable`、`405 method_not_allowed`、`503 badge_service_unavailable` 及 `500 internal_error`。
- 錯誤格式為 `{ "error": "..." }`；不包含資料庫錯誤或 token 狀態細節。

## 本版明確未涵蓋

- 行動摘要目前僅能顯示有效行動總數。場次、概念、realm 分類與地圖足跡縮圖須待權威議程、任務內容及 node-to-realm mapping 定義；前端應省略未提供區塊，不得將缺少資料呈現為零足跡。
- 登入持有人可另外讀取既有 `/api/me/results`。未來冒險建議的資料來源與產生規則尚未定義，本 API 不提供建議欄位。
- 不提供地圖足跡圖像、場次／概念／realm 分類或未來冒險建議，也不虛構其資料。

## Astro 頁面整合與錯誤呈現

- `src/pages/404.astro` 產生靜態 `dist/404.html`，依 `BASE_URL` 正確載入頁面資源，並只在 `/b/<token>` 路徑啟動徽章頁。依 D-07，GitHub Pages 對深層連結的第一個 HTTP 回應仍是 `404`；此檔作為靜態 fallback 顯示頁面，不代表主機提供了 `200` rewrite。
- 匿名訪客及登入中的非持有人只看公開摘要，不顯示登入者自己的回顧。只有徽章 API 回傳 `isOwner: true`，且請求前後仍是同一個有效 session，才載入 `GET /api/me/results`。
- 本人回顧可呈現該端點的 `displayName`、`avatarId`、`level`、`qxp`、`qualifyingActivityCount`、`ticketCount`、`cutoffAt` 與 `snapshotCreatedAt`。不得呈現 user ID 或 `snapshotVersion`；不可用本人 API 的結果覆蓋公開徽章摘要。
- 過期或無效 Bearer 回應 `401` 時，只清除仍與該請求相符的目前 session，並匿名重試一次。若 session 已切換，丟棄舊回應並重新檢查徽章，不得把舊帳號資料寫入畫面。
- 離開頁面時中止進行中的讀取並清除私人成果；從 browser back-forward cache 恢復時重新查徽章 API。前端使用 `no-store`，不得跨登入、登出或切換帳號沿用結果。
- 只有 API 明確回應 `404 badge_unavailable` 才顯示「這枚徽章尚未啟用」；其他 API `404` 顯示服務錯誤。全站功能關閉 `403 post_event_feature_closed`、連線／服務錯誤與無效本地路徑各自顯示對應訊息。

## 實作與覆核紀錄

- 前端由本次授權的 Claude CLI 呼叫實作，命令參數為 `--model claude-opus-5-5 --effort medium`；檔案為 `src/pages/404.astro`、`src/scripts/public-badge.ts`、`src/styles/badge.css`。中央 workflow 要求的 Astra 前端唯讀覆核已完成；提出的隱私清除、舊 session 回應防護、錯誤分流及窄螢幕數字顯示意見均已採納，第二次覆核未發現新的重大 API、隱私或競態問題。
- `npm run check` 與 `npm run build` 均成功；本機 390px 畫面已檢視，但畫面使用未設定 `PUBLIC_API_BASE_URL` 的服務錯誤狀態。尚未實測真實 API 的匿名／持有人回顧畫面、browser back-forward cache、實際帳號切換、大字級或正式 GitHub Pages。首個深層連結 HTTP 404 是 D-07 靜態部署限制，未在正式站驗證。
- 不改變 `public-badge-api-v1` 的 JSON 欄位或後端語意。實際建置輸出、畫面截圖位置、檔案雜湊與剩餘驗收項目記於 `PROJECT-MAP.md`。
