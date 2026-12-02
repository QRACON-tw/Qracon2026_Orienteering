# QRACON Orienteering Go API

## Go 建置版本

`go.mod` 的最低版本為 Go 1.26.0；發行建置請使用 Go 1.26.11 或更新的安全修補版。Go 1.25.13 的 `govulncheck` 仍指出 9 項可達的標準函式庫弱點，因此不作為正式建置工具鏈。Go 1.26.11 下的目前依賴與標準函式庫掃描未發現弱點。

## 本機啟動

Go 入口位於 `cmd/qracon`，使用 `DATABASE_URL` 連接 PostgreSQL，並要求 `REDIS_URL`、至少 32 bytes 的 `RATE_LIMIT_HMAC_KEY` 及逗號分隔的 `CORS_ALLOWED_ORIGINS`；`LISTEN_ADDR` 未設定時預設為 `127.0.0.1:8080`。`TRUSTED_PROXY_CIDRS` 可選填為逗號分隔的反向代理 CIDR，未設定時會忽略轉送來源標頭。啟動時先連線、執行 `migrations.Apply`、確認 Redis 可用並建立登入服務，完成後才啟動 HTTP server。migration 目前只適用空白資料庫；已存在其他 schema 的資料庫須先人工核對並制定 baseline，不可直接啟動套用。

`GET /health/live` 回傳 `204`；`GET /health/ready` 以一秒逾時檢查 PostgreSQL 與 Redis，回傳 `204` 或不含資料庫細節的 `503` JSON。HTTP server 設有 header、讀取、寫入與閒置逾時，接收 SIGINT／SIGTERM 後最多等待十秒完成關閉。

若要試跑登入、任務進度與工作人員掃描 API，請依 [`demo/README.md`](demo/README.md) 啟動隔離的本機沙盒。該環境只使用虛構帳號、任務與 QR 碼，服務綁定 loopback，不可用作正式活動資料或服務。

## 登入與 session

`POST /api/auth/login` 接受 `{ "ticketNumber": "…", "password": "末八碼" }`，密碼必須是八個位元組，保留前導零；失敗時統一回傳 `401 invalid_credentials`。成功後回傳 32-byte 隨機 opaque bearer token 與 12 小時後的到期時間。Redis 僅以 token 的 SHA-256 摘要保存 session，角色與帳號狀態則在每次受保護請求時從 PostgreSQL 重新讀取。`POST /api/auth/logout` 撤銷目前 session。前端應將 token 放在 `sessionStorage`，並透過 `Authorization: Bearer` 傳送；不使用 Cookie。

使用者資料需先存在 `users`，其中 `password_hash` 必須符合此格式：`$argon2id$v=19$m=65536,t=3,p=1$<base64-no-padding-salt>$<base64-no-padding-hash>`。Salt 為 16–32 bytes，摘要為 32 bytes。登入使用 Argon2id，並限制同時執行的雜湊工作數以界定記憶體用量。`cmd/import-attendees` 提供通用 CSV 帳號匯入器；實際 KKTIX 欄位 mapping 與正式使用者資料仍待權威匯出樣本核對，不可自行推測票號或訂單末八碼欄位。

## 參加者 CSV 匯入器

在 `server/` 執行 `go run ./cmd/import-attendees`，以 `--input`、`--ticket-column`、`--order-column` 指定受保護 CSV 檔案與實際欄位標題。`--name-column`、`--school-column` 可選；未指定姓名欄時使用「冒險者」。所有指定欄位都必須對應不同的 CSV 欄，欄名會先修剪前後空白；這可避免把訂單編號誤存為票號、姓名或學校。CSV 每列欄位數必須與標題列相同，並在讀取時再次套用 64 MiB 上限，避免檔案讀取期間變動而超出限制。先以預設模式執行：它只驗證標題、票號唯一性、必要欄位及訂單末八碼，不連線或寫入資料庫，並且只輸出筆數或不含名單內容的錯誤訊息。

`--apply` 才會連接 `DATABASE_URL` 並以單一 serializable transaction 寫入帳號與穩定 NFC token。token 為 50-bit、10 碼 Crockford Base32，匯入成功後不再變更；套用 `008_badges.sql` 時也會替先前匯入的 attendee 配發 token。資料庫需先套用 `server/migrations`；匯入器不會自行執行 migration。票號保存為文字，訂單末八碼以字串擷取並保留前導零，僅保存 Argon2id 雜湊，不保存完整訂單編號或明文密碼；重複票號、資料庫限制衝突或單筆錯誤會使整批回復。預設最多 1000 筆，可用 `--max-rows` 調整至 5000；CSV 檔案上限 64 MiB。

正式使用前仍須取得 KKTIX 匯出樣本，核對票號與訂單欄位及唯一性，再以實際欄名先做 dry-run。不要用正式名單驗證未確認的欄位 mapping；`--apply` 僅能在核對完成、資料庫與備份就緒後執行。

Redis 同時儲存登入限流狀態：每個來源 IP 使用容量 600、每秒補充 30 的 token bucket；每個票號追蹤最近十分鐘的登入嘗試，連續失敗達五次後，在後續驗證前依序延遲 2／4／8／16／30 秒，成功登入或視窗清空後重設。帳號索引使用 `RATE_LIMIT_HMAC_KEY` 做 HMAC，不把票號放進 Redis key。此設定值須在同一部署期間保持穩定且不得寫入日誌。

`CORS_ALLOWED_ORIGINS` 必須列出完整來源（scheme、host、port），不支援萬用字元；正式來源須使用 HTTPS，HTTP 僅接受 localhost／loopback。瀏覽器寫入請求都必須帶有 allowlist 內的 `Origin`。若 API 位於反向代理後方，只有 `RemoteAddr` 落在 `TRUSTED_PROXY_CIDRS` 的代理可提供 `X-Forwarded-For`；請只設定實際受控的代理網段。預設只綁本機介面；公開部署仍須配置 TLS 反向代理及正式環境來源。

Linux systemd 與 Caddy 部署範例及操作步驟見 [`deploy/README.md`](deploy/README.md)。這些範例只準備服務封裝，未代表已有正式主機、資料庫、DNS 或部署環境。

登入 principal 已接入本人任務總覽、個人檔案、NFC 收藏讀取、工作人員掃碼及管理員結算路由；掃碼仍需要由宿主注入正式參加者 QR resolver。權威使用者匯入資料、正式任務／計分種子與部署環境尚未完成，因此不能視為可供活動使用的完整登入流程。

## 個人檔案讀取切片

`GET /api/me` 僅允許 attendee 角色，使用登入 principal 的 user ID 讀取本人資料，不接受客戶端指定 user ID。回應包含顯示名稱、學校、頭像 ID、G3 活動數與等級、QXP、抽獎券數及進度；回應設為 `Cache-Control: private, no-store`。

截止前讀取即時計分帳本；截止時間起改讀最新結算快照。`009_scoring_cutoff.sql` 會在 `config` 尚無 `scoring.cutoff_at` 時，設定活動日 `2026-12-13 17:00 Asia/Taipei`；既有設定會保留。缺少截止設定、截止後沒有快照或找不到有效 attendee 時，API 回傳 `503 profile_unavailable`。目前尚未連接 PostgreSQL／Redis 做資料查詢驗證。

`GET /api/me/avatars` 僅允許 attendee，回傳固定系統貓咪頭像目錄。`PATCH /api/me/avatar` 僅允許 attendee，從已驗證 principal 取得本人 ID，僅接受目錄內的 `avatarId` 並更新既有 `users.avatar_id`；不接受圖片上傳或路徑。兩個端點都設為 `private, no-store`。目前尚未連 PostgreSQL／Redis 驗證此更新流程。

## 個人成果回顧（ACC-15）

`GET /api/me/results` 僅允許 attendee，身分只取自登入 principal，不接受客戶端 user ID。會後功能開關必須已開啟、資料庫時間已達 `scoring.cutoff_at`，且本人已有同一截止時間的結算快照，才回傳顯示名稱、頭像、等級、有效活動數、QXP、抽獎券數及快照版本／時間。讀取開關時會對 singleton row 取得共享鎖，管理員關閉開關的交易會等目前讀取完成；關閉提交後的新請求會被拒絕。回應設為 `private, no-store`，不包含其他參加者資料。尚未連接 PostgreSQL／Redis 做整合驗證；詳細探索足跡與未來建議不在此摘要端點中。

## 公開 NFC 徽章摘要與回顧頁（M16 程式切片）

`GET /api/badges/:token` 可匿名讀取 NFC 徽章摘要，也可附 Bearer 讓 API 比對目前登入者是否為該徽章持有人。回應只含抽獎鎖定快照的等級、QXP、有效行動總數及 `isOwner`；不讀取 `badges.level_final`／`qxp_final` 快取，不回傳任何身分識別資料。token 必須符合 10 碼 Crockford Base32、已寫入 NFC、已交付，且存在抽獎鎖定快照使用者列。會後開關關閉時，在查詢 token 前回 `403 post_event_feature_closed`；其餘不可用 token 狀態統一回 `404 badge_unavailable`。錯誤及成功回應均使用 `private, no-store`、`Vary: Authorization`、`nosniff` 與 `no-referrer`。

只有有效登入的 active attendee 與徽章持有人相同時 `isOwner` 才為 true；工作人員、管理員、匿名使用者及其他參加者均為 false。前端只有收到 true 才可另外載入 `GET /api/me/results`，後者仍依登入 principal 讀取本人資料。有效行動數為結算快照既有總數；場次分類、realm／地圖足跡及未來建議目前沒有權威來源，因此本 API 不提供這些欄位，前端不可將缺欄位呈現為零。API 契約與限制詳見 [`docs/09-public-badge-api.md`](../docs/09-public-badge-api.md)。`/b/:token` 的 Astro `404.html` fallback 與持有人回顧 UI 程式切片已完成；此靜態部署的深層連結第一個 HTTP 回應仍是 404（D-07）。目前尚未以正式 PostgreSQL／Redis、實際登入／登出／切換帳號或正式 Pages 部署完成整合驗收。

## 大會公告（ACC-24）

- `GET /api/announcements` 只允許已登入的 attendee、worker、admin；回傳已發布且未到下架時間的公告，先置頂、再依最近發布時間排序。回應為 `private, no-store`，並以 `nosniff` 標頭回傳 JSON。
- `GET /api/staff/announcements`、`POST /api/staff/announcements`、`PATCH /api/staff/announcements/:id` 只允許 worker/admin。建立即發布；更新可修改標題、Markdown 原文、分類、自動下架時間、發布狀態與置頂狀態。重新上架會更新發布時間，原始發布者保持不變。
- 建立／編輯的身分取自登入 principal，資料庫交易會再次鎖定並驗證操作者為 active worker/admin。內容異動、置頂、上下架與排程時間的前後狀態，以及操作者和時間，會寫入既有 `audit_log`。自動到期由啟動時及每分鐘執行的背景工作分批下架並以 null actor 稽核；公開清單即使背景工作尚未更新資料，也會依資料庫時間立即隱藏到期公告。
- 標題上限 200 字、分類上限 64 字、Markdown 原文上限 48 KiB。分類為選填，自動去除首尾空白；排程時間必須是含 `+08:00` 時差的 RFC3339 字串且晚於資料庫時間。API 保留並回傳原始 Markdown，不會渲染或清理 HTML；前端顯示前仍須用 CommonMark/GFM renderer 清理 HTML 與 URL，且只允許 HTTPS Markdown 圖片並延遲載入。未完成前端清理與瀏覽器驗收前，不可將公告 Markdown 直接當 HTML 呈現。
- `007_announcements.sql` 建立公告資料表與公開排序／自動下架索引。此切片尚未連實際 PostgreSQL／Redis、未完成公告前端或手機驗收，也未部署。

## NFC 碎片後端切片

此模組實作 D-64 的資料與領取交易：13 枚碎片各自記錄方式／伺服器時間；任意 11 枚解鎖 `nfc-collector` 徽章，13 枚再解鎖 `nfc-full-set` 成就。重複感應同一碎片不會重複計數；兩項獎勵的取得方式與伺服器時間另行保存。這些紀錄不寫入 QXP、等級、抽獎券或 D-13 NFC 吊飾資料。

`GET /api/me/nfc-fragments` 僅允許 attendee，使用登入 principal 的 user ID 讀取本人伺服器確認的碎片與獎勵，不接受客戶端指定 user ID；回應含 13 枚總數、已取得數、取得方式及伺服器時間，並設為 `Cache-Control: private, no-store`。PostgreSQL 以唯讀 `REPEATABLE READ` 交易讀取一致快照；使用者不是有效 attendee 時不會回傳收藏資料。`nfcfragments.Service.Collect` 的 credential 驗證／領取路徑仍只接受不透明 NFC credential，並須由注入的 `CredentialVerifier` 從私有卡片登錄資料解析 server-side `FragmentID`。模組不接受客戶端指定的碎片 ID 或取得方式，也不保存、記錄或回傳 credential。卡片格式、卡片到碎片的正式名冊及 NFC 讀取路徑尚待 Q-20 確認，因此尚未提供取得碎片的 HTTP endpoint；`NewService` 未接妥相依項目時會安全地回報未設定。

`migrations/000_task_overview_prerequisites.sql` 建立目前任務與 NFC 後端切片共用的最小使用者、計分規則、實體任務及掃描資料表；`001_nfc_fragments.sql` 建立 NFC 碎片資料；`002_physical_task_schedule.sql` 加上任務排序與開放時程；`003_scoring_ledger.sql` 建立計分帳本、稽核紀錄及設定表；`004_settlement_snapshots.sql` 建立結算版本與抽獎鎖定資料；`005_backfill_event_time.sql` 為帳本與掃描紀錄加入事件發生時間，保留舊資料的原時間；`006_post_event_feature.sql` 建立初始關閉的會後功能開關；`007_announcements.sql` 建立公告資料及排序／到期索引；`008_badges.sql` 建立 NFC token 與結算欄位，並替先前匯入的 attendee 回填穩定 token；`009_scoring_cutoff.sql` 僅在設定不存在時寫入活動日 17:00 截止時間，不覆寫既有值；`010_score_event_listing.sql` 為管理員帳本清單與時間序游標增加索引；`011_badge_handoff_requires_written.sql` 以資料庫約束確保只有已寫入 NFC 的徽章才能標記交付。尚未建立完整應用程式 schema 或實際任務／規則種子資料。

Go 套件 `migrations.Apply(ctx, db)` 會依檔名順序套用內嵌 SQL，使用 `qracon_schema_migrations` 記錄版本與 SHA-256，並以 PostgreSQL transaction advisory lock 序列化並行啟動；若已套用的 migration 內容改變，會停止並回報版本差異。此 runner 已由 `cmd/qracon` 於啟動時呼叫，支援在既有 migration 歷史上依序套用後續 migration。若目標資料庫由其他方式建立過資料表，須先人工核對 schema 並制定 baseline，不能直接啟動套用。

## 任務總覽讀取切片

`internal/tasks.PostgresRepository` 依 `physical_tasks`、`scoring_rules` 與登入者自己的有效 `task_scans` 產生任務總覽資料；只有仍為 `posted` 且未被已入帳反向事件撤銷的掃描會計入進度。開放狀態及最近轉換時間一律以服務傳入的伺服器時間判定。空白資料庫可由 `migrations.Apply(ctx, db)` 建立此切片的必要 schema；尚無規則或任務種子資料，任務若缺少有效時程，整份總覽會回報不可用，避免錯誤顯示為開放。

`internal/httpapi.NewRouter` 已將 repository、服務與 handler 接至 `GET /api/tasks/overview`；`cmd/qracon` 會以登入 session 提供可信本人身分，並允許已登入的 attendee、worker、admin 讀取自己的任務進度，不回傳他人進度。任務開放時間須由管理端資料提供；此切片不建立種子任務或推測時程。

## 工作人員 QR 計分核心

`internal/httpapi.NewRouter` 也已接上 `POST /api/worker/scan`。工作人員 ID 必須來自宿主提供的已驗證 principal；參加者 QR 內容則交由注入的 `ParticipantCodeResolver` 以私有伺服器資料解析，handler 不把票號、使用者 ID 或原始 QR 字串當成身分，也不記錄 QR 字串。資料庫另確認工作人員角色、參加者狀態、任務時窗與 `scoring_rules` 分值，再於同一交易寫入 `task_scans`、`score_events` 及 `audit_log`。重送同一 task／stage／participant 回傳原計分結果。

`POST /api/worker/question` 以相同的 worker／admin session 與參加者憑證 resolver 記錄有效提問。議程時段必須由可信 `QuestionSlotResolver` 提供 canonical ID 和開放時間；資料庫交易再確認 active attendee、工作人員角色、17:00 cutoff 與 `ask_question` 規則符合每時段一次／10 QXP，並以參加者列鎖、與結算共用的 advisory lock、冪等查詢及同交易 audit log 防止重複或未留痕入帳。端點不接收提問文字、點數或發生時間。正式啟動尚未注入權威議程 resolver，因此安全回 `503 scoring_unavailable`；只有固定 loopback demo 會啟用合成 `demo-slot-01`。

計分端點要求 `config` 中已有 `scoring.cutoff_at`，其 JSONB 值為時間字串；`009_scoring_cutoff.sql` 會在新設定上預設為 `"2026-12-13T17:00:00+08:00"`，缺少設定時計分端點仍拒絕寫入。`cmd/qracon` 已接入 bearer session、Origin/CORS 與登入限流；工作人員掃碼仍要求有效的 worker/admin session。正式部署仍須提供正式參加者 QR resolver 與權威使用者／任務／計分資料。QR 憑證格式與簽發／撤銷流程尚未定案，故此切片不附預設 resolver；無計分規則或任務種子時也不能完成現場操作。採用非空 `max_per_slot` 的實體規則目前會安全拒絕入帳，避免把任務 ID 猜作議程 slot ID。

## G3 降級版本結算切片

`internal/settlement` 已接至 `internal/httpapi.NewRouter`，提供：

- `GET /api/admin/settlements/snapshots`：列出結算版本。
- `POST /api/admin/settlements/snapshots`：17:00 後建立初始或更新快照。
- `GET /api/admin/score-events?limit=50&before=<eventId>`：依建立時間倒序列出帳本事件；每頁最多 100 筆，以 `nextCursor` 續頁。回應只供管理員使用並設為 `private, no-store`。
- `POST /api/admin/score-events/search`：以 JSON body `{ticketNumber, limit?, before?}` 完全相符搜尋票號；票號不放在 URL，回應只供管理員使用並設為 `private, no-store`。
- `POST /api/admin/score-events/{eventID}/reverse`：管理員填寫原因後新增負分反向事件。
- `POST /api/admin/score-events/backfill`：抽獎鎖定前，管理員依紙本佐證補登 17:00 前的實體任務；請求為 `{participantId, taskId, stage, occurredAt, reason, evidenceRef}`，分值與任務時窗由資料庫規則判定。補登需已有初始快照，並在同一交易寫入掃描、計分帳本、稽核資料及新版快照；`createdAt` 記錄補登時間，`occurredAt` 記錄紙本事件時間。
- `POST /api/admin/settlements/lottery-lock`：鎖定所選快照及對應抽獎票券名單。
- `GET /api/admin/export.csv`：匯出 `name,level,accessory_count,token`，只供管理員使用並回傳 `private, no-store`。NFC token 在帳號匯入時建立並保持穩定；沒有有效結算快照時，等級與配件數量留白以供活動前製卡，下載不會建立或修改快照。未鎖定時使用 cutoff 已到且來源指紋有效的最新快照；抽獎鎖定後固定匯出鎖定版本。配件數依 Q／S／SS／SSS 對應 0／1／2／3。
- `POST /api/admin/badges/revoke`：管理員以 JSON body `{token}` 指定目前 NFC token；成功回傳 `{replacementToken}`，在同一交易替換 token、將 `nfc_written` 重設為 `FALSE`、清空 `handed_at` 並寫入稽核紀錄。新舊 token 不寫入稽核資料，請求不得把 token 放在 URL，回應使用 `private, no-store`。舊 token 不再對應徽章，公開查詢 API 對不可用 token 統一回 `404 badge_unavailable`；若靜態主機將 `/b/:token` 導向 `404.html` fallback，頁面會顯示「這枚徽章尚未啟用」提示。依 D-07，深層連結第一個 HTTP 回應仍是 404；正式主機行為尚未驗收。
- `POST /api/admin/badges/status`：以 JSON body `{token, action}` 管理 NFC 製作／交付狀態；`action` 可為 `written` 或 `handed`。交付前必須已標記寫入；重複操作不重複稽核，回傳 `{nfcWritten, handedAt}`。狀態更新及稽核在同一交易提交，稽核不記錄 token，請求不得把 token 放在 URL，回應使用 `private, no-store`。

管理員可先用事件清單定位 event ID，再提交反向更正；清單資料只供管理端查詢，寫入端點仍會在交易中重新驗證事件是否可撤銷。游標依建立時間與事件 ID 穩定排序，無效或不屬於指定票號的游標會被拒絕。票號搜尋由 POST body 傳入，避免登入帳號出現在 access log 常見的 URL 欄位。任務進度與補登完成上限都排除已撤銷掃描。若管理員反向撤銷錯誤補登，之後可再依佐證新增修正版掃描；修正版使用獨立 revision dedupe key，原始掃描和反向事件仍保留。只要該階段仍有有效掃描，重送補登就會被拒絕。若修正版後續也遭撤銷，下一次補登會建立另一個 revision；目前 API 沒有穩定的請求識別碼，因此冪等保護是以「階段目前有無有效掃描」判斷，不記錄每次 HTTP 請求的永久身分。

快照把已完成的不同現場任務與正分、`posted`、未遭撤銷的 `ask_question` 事件合計，依 3／5／7 次判定 S／SS／SSS；抽獎券依有效 QXP 每 150 點一張。結算來源指紋納入參加者角色與狀態、帳本、任務、計分規則及門檻設定；來源變動時不重用舊快照，鎖定抽獎時也會拒絕來源已變動的版本。計分掃碼在取得參加者、工作人員、截止設定、任務及規則必要資料列鎖後讀取資料庫時間，避免等鎖跨過 17:00 卻用較早時間受理。

此為 API 程式切片，登入 principal 與角色限制已接入目前路由；`/admin/` 已提供登入後的 M8 結算快照讀取／建立／抽獎鎖定、M9 名冊 CSV 下載、M19 會後功能手動開關，以及 NFC token 換發和實體寫入／交付狀態管理表單。換發結果會短暫顯示一次，實體卡片仍須由作業人員寫入並驗證；表單只記錄狀態，不會寫入 NFC。前端目前可能在管理 API 完成角色確認前顯示徽章操作區，須先修正並完成 Astra 前端覆核、重新建置與畫面驗收；API 本身仍由後端限制管理員角色。B-9 補登／反向更正操作介面、題庫管理介面、權威使用者匯入、任務與規則種子及資料庫／Redis 整合環境仍待完成。migration 尚未在實際資料庫套用，也未完成端對端登入、計分、補登、快照鎖定、徽章寫入／交付或 ACC-13 CSV 匯出驗收；相關 Go API 程式路徑已具備，仍待實際資料庫驗收。

## 會後功能開關

- `GET /api/admin/post-event/feature`：管理員讀取目前狀態與最近一次切換者／時間。
- `POST /api/admin/post-event/feature`：管理員傳入 `{ "enabled": true }` 或 `{ "enabled": false }` 手動切換；沒有期限或自動關閉。狀態與 `audit_log` 的前後值、操作者及時間在同一 PostgreSQL 交易內提交。
- 初始狀態為關閉；重送目前狀態只回傳既有狀態，不新增切換稽核紀錄。路由與資料庫都驗證操作者為啟用中的管理員，回應使用 `private, no-store`。

會後功能開關已提供於靜態站 `/admin/` 管理入口；實際資料庫整合與 ACC-19 驗收仍待完成。migration 尚未在資料庫執行。
