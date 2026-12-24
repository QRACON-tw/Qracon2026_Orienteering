# QRACON 2026 大地遊戲＋後台：交接手冊

給下一屆接手的人。讀完這份，應該能知道系統有哪些部分、正式環境怎麼跑、怎麼部署和還原，以及明年要沿用時得改哪些地方。
最後整理：2026-12-23。不含任何密碼或個人資料；那些只放在受保護的環境，下面只寫名稱和位置。

## 1. 系統組成

| 部分 | 位置 | 說明 |
|---|---|---|
| 前端 | 本 repo `src/`、`public/`（Astro 靜態網站） | 參加者地圖、任務、議程、圖鑑、公告；工作人員頁 `/worker/`；後台 `/admin/`；報名 `/signup/`；抽獎、開幕、閉幕、議程看板等現場頁 |
| 後端 API | 本 repo `server/`（Go，`cmd/qracon`） | 登入、計分、簽到、報名、抽獎、公告、結算、會後匯出；啟動時自動套用 `server/migrations/` |
| 資料庫 | PostgreSQL 18 | 全部活動資料 |
| Session／限流 | Redis 8 | 登入 token、限流 |
| 前端網址 | https://qracon.entangletech.tw/2026/orienteering/ | GitHub Pages，由官網 repo（`QRACON-tw/2026`）的部署流程一起建置 |
| API 網址 | https://qracon.gonets.top | Cloudflare → 自架主機上的 gateway → API |
| 量子邏輯閘 | `QRACON-tw/Qracon2026_QuantumGate` | 獨立服務，2026 年和這裡共用資料庫與 gateway |
| 證明文件 | 私有 repo `QRACON-tw/Qracon2026_Verify` | 發號、印章、加密發布到查證網站；PDF 由本 repo 後端的匯出程式繪製（見第 5 節） |

各功能的規則與決策紀錄在 `docs/00`–`docs/17`；活動當天的數字、臨時修改和維運注意事項在 [`docs/17-event-wrapup-20261213.md`](17-event-wrapup-20261213.md)。開發期的流水帳移到了 [`docs/history/PROJECT-MAP-2026.md`](history/PROJECT-MAP-2026.md)，只供查歷史。

## 2. 本機開發

```sh
npm ci
PUBLIC_API_BASE_URL=http://localhost:8080 npm run dev     # 前端
cd server && go test ./... && go run ./cmd/qracon         # 後端，需要下表的環境變數
```

- 前端建置一定要帶 `PUBLIC_API_BASE_URL`，否則 `/games/logic-gates` 頁面會讓建置失敗。正式建置的完整參數見官網 repo 的 `.github/workflows/deploy-pages.yml`（`ASTRO_SITE`、`ASTRO_BASE_PATH=/2026/orienteering`、`PUBLIC_API_BASE_URL`）。
- 只想看畫面、不接真資料：`server/demo/` 有一套試玩環境（`QRACON_DEMO_MODE=1`、`PUBLIC_DEMO_MODE=1`），資料全是合成的。正式環境絕對不要開這兩個變數。
- Go 用 1.26.11 以上的版本建置。

### 後端環境變數

| 變數 | 必填 | 說明 |
|---|---|---|
| `DATABASE_URL` | 是 | PostgreSQL 連線字串 |
| `REDIS_URL` | 是 | Redis 連線字串 |
| `RATE_LIMIT_HMAC_KEY` | 是 | 至少 32 bytes 的隨機值，整個活動期間不要換 |
| `CORS_ALLOWED_ORIGINS` | 是 | 前端網站的 origin，逗號分隔，不含路徑 |
| `LISTEN_ADDR` | 否 | 預設 `127.0.0.1:8080` |
| `TRUSTED_PROXY_CIDRS` | 否 | 反向代理的位址範圍；沒設時忽略轉送標頭 |
| `STAFF_CARD_SETUP_CLOSED` | 否 | 設成 `1`：工作人員卡不能再設定初次密碼（第 4 節） |
| `QRACON_DEMO_MODE` | 否 | 只用於試玩環境 |

`QRACON_*` 開頭的其他變數只給第 5 節的匯出程式用，跟正式服務無關。

## 3. 正式環境與部署

2026 年的正式後端跑在自架主機的 Docker Compose 上，結構和 [`server/deploy/docker/compose.example.yaml`](../server/deploy/docker/compose.example.yaml) 相同：

- `postgres`、`redis`、`api`、`qgate`（量子邏輯閘，範例裡預設註解掉）、`web` 共用同一個網路命名空間，資料庫、Redis 和 API 都只聽 127.0.0.1。
- 對外只開 gateway 的 port，而且只綁在反向代理連得到的位址（2026 年是 Docker bridge `172.18.0.1`），不要綁 `0.0.0.0`。2026-12-23 以前曾綁在所有介面，任何人都能略過 Cloudflare 直接連進來，自帶 `X-Forwarded-For` 繞過登入限流。
- Redis 不存檔，重啟 `redis`（或因改 port 重建整組容器）會讓所有人被登出。活動期間不要動它。
- `web` 跑的是 [`gateway.mjs`](../server/deploy/docker/gateway.mjs)：設了 `PRODUCTION_SITE` 時只轉送 `/api`，其他路徑一律轉到 GitHub Pages。
- 真正的設定檔（`.env`、`api.env`、`qgate.env`）只放在主機上，權限 600，不進 git。
- 主機上的資料夾和資料庫名稱還留著開發期的 `preview`、`qracon_demo`，但跑的是正式模式（沒開 `QRACON_DEMO_MODE`），密碼也都是正式的。新環境請直接用範例裡的名稱。
- 也可以改用 systemd＋Caddy，範例在 [`server/deploy/README.md`](../server/deploy/README.md)。

### 部署後端

1. 從 `main` 的乾淨 checkout 建置，不要從有改動的工作樹建置：

   ```sh
   cd server && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o qracon ./cmd/qracon
   go version -m qracon | grep vcs    # 確認 vcs.revision 是要上的 commit、vcs.modified=false
   ```

2. 先把主機上的 `bin/qracon` 複製到 `rollback/`，再上傳新檔，執行 `docker compose up -d api`。
3. 確認：`docker compose logs api` 出現 `HTTP server listening`；`curl https://<API 網址>/api/signup/events` 回 200，而且帶 `content-security-policy` 等安全標頭。
4. 出問題就把 `rollback/` 裡的舊檔放回 `bin/qracon`，再重啟 `api`。

注意：2026 年開發期用過一個本機自動同步服務（`preview/sync.mjs`，systemd 使用者服務 `qracon-preview-sync`）。它會把本機工作樹的改動直接推上主機，並重新編譯、重啟 API，結果正式環境曾跑著沒進 git 的程式。這個服務已在 2026-12-20 停用，正式環境請只用上面的流程部署。

### 部署前端

前端和官網一起部署：推上本 repo 的 `main` 之後，官網 repo 的流程會在 15 分鐘內偵測到新 commit，重新建置並部署；也可以到官網 repo 的 Actions 手動執行。

## 4. 資安現況（2026-12-23）

已處理：
- API 回應都帶 `X-Content-Type-Options`、`X-Frame-Options`、`Content-Security-Policy`、`Strict-Transport-Security`、`Referrer-Policy`、`Permissions-Policy`。`/api/qgate/*` 由另一個服務處理，安全標頭由 repo 版的 gateway 補上；2026 年主機上跑的舊版 gateway 還沒有這段。
- 登入密碼用 Argon2id 雜湊，有帳號失敗延遲和 IP 限流；SQL 一律參數化；前端顯示伺服器資料前都會跳脫，Markdown 先經過 DOMPurify。
- 活動期間 gateway 的 `/staff_account` 頁公開列出全部工作人員的卡片登入連結。沒設過密碼的帳號，任何人都能用連結搶先設定（2026-12-23 時還有 18 個）。名單檔已在 2026-12-23 從主機移走（頁面回 503），並開啟 `STAFF_CARD_SETUP_CLOSED=1`。repo 版的 gateway 已經刪掉這個頁面。
- gateway 的 port 已在 2026-12-23 改成只綁 Docker bridge（見第 3 節）。
- 總召集人的手寫簽名不放公開 repo，匯出時從 `QRACON_PRIVATE_ASSETS` 指定的私有資料夾讀取。
- 正式環境現在跑的程式和 `main` 一致；本機自動同步已停用。

檢查工具結果：
- `govulncheck`：沒有可達的弱點。
- `gosec`（用 Go 1.26.11 執行）：24 項，逐項看過都是誤報或低風險，包括常數 SQL 片段、本機設定的檔案路徑、試玩模式故意寫死的帳密，以及 17 項沒處理錯誤回傳值。
- `npm audit`：3 個中度、2 個高度，全部出在建置工具 svgo（Astro 內部），不會送到瀏覽器，npm 給的修法是降版，所以不處理。

明年辦活動前要做：
- 新卡片發出前，把 `STAFF_CARD_SETUP_CLOSED` 拿掉；活動結束後再設回 `1`。
- 開關打開時，管理員在後台「重設密碼」的帳號也沒辦法再設定新密碼（重設只是清空密碼）。真的要讓某人重新登入，只能暫時拿掉開關、請他設定完，再設回 `1`。
- 如果還要做「工作人員快速登入頁」，不要做成公開頁面，至少要加存取保護，例如限定活動現場網路或另設密碼。
- GitHub Pages 不能設回應標頭，前端目前沒有 CSP。

## 5. 會後證明文件

四種文件（參與證明、冒險紀錄、學習心得、工作人員證明）的 PDF 由 `server/internal/checkins/` 的匯出程式繪製，用 `go test` 的方式執行。輸入、輸出都由環境變數指定，資料一律放在 repo 外面：

```sh
# 會眾：先從正式資料庫唯讀匯出 dump.json，再搭配 Verify 工具產生的編號與印章
QRACON_ATTENDEES_JSON=…/dump.json QRACON_ATTENDEES_OUT=…/render/att \
QRACON_SEALS_JSON=…/seals.json QRACON_PRIVATE_ASSETS=…/signatures \
  go test -count=1 -timeout 120m -run TestExportAttendeeSets ./internal/checkins

# 工作人員
QRACON_STAFF_ROSTER=…/staff-roster.txt QRACON_STAFF_BATCH_DIR=…/render/staff \
QRACON_SEALS_JSON=…/seals.json QRACON_PRIVATE_ASSETS=…/signatures \
  go test -count=1 -run TestExportStaffBatch ./internal/checkins
```

完整流程（發號 → 蓋章 → 產生 PDF → `qv check` 核對 → `qv publish` 加密發布到 `qracon.entangletech.tw/verify/`）寫在 Verify repo 的 README。2026 年的名單、印章和簽名原檔放在 Verify repo 的 `years/2026/private/`，那個資料夾不進 git，只在原負責人電腦上。交接用的封存放在 Verify repo 的 `years/2026/archive/`（有進 git）：588 份證明的 PNG、名冊、發號紀錄，以及兩組空白樣板（完全空白、只帶簽名）。補開時不需要簽名原檔，用「只帶簽名」那組樣板。兩組樣板由 `QRACON_BLANK_DIR=<資料夾> go test ./internal/checkins -run TestRenderBlankTemplates` 產生，加 `QRACON_BLANK_SIGNED=1 QRACON_PRIVATE_ASSETS=<簽名資料夾>` 得到簽名版。

## 6. 明年沿用

這套系統是為 2026 年寫的，很多值直接寫在程式裡。明年要沿用時，至少要處理：

- 年份、日期、議程：`src/data/agenda.json`、`realm-agenda.json`、`session-keywords.json`、`tutorial.ts`、`map-islands.ts`；前端約 100 處、後端約 30 處寫著 2026。
- 計分截止和報名場次寫在 migration 裡（`009`、`012`、`026`–`042`）。明年請開新的資料庫，再用新的 migration 或後台設定，不要沿用 2026 年的資料庫。
- 碎片數（13）、等級門檻（200／600／1200 QXP，`levelOf()`）、抽獎券（每 50 QXP 一張＋等級加送 1／3／5／7）：見 `docs/15-scoring-rules-20261212.md`，數字寫在 `server/internal/checkins/lottery.go` 等好幾個檔案，要一起改。
- 證明 PDF 的版面、署名、簽名和主辦單位標誌：`server/internal/checkins/*_pdf.go` 和 `assets/adv/`。
- 2026-12-24 決議：不做年度設定檔重構。這套系統是配合 2026 年主視覺與活動設計做的，明年若主視覺不同，多半是重新設計，不是改設定沿用；上面列的位置供需要沿用部分功能時參考。

## 7. 已知問題與 2026-12-24 的處置

- 手機地圖的羅盤（2026-12-24 已修正）：原本羅盤有一部分壓在地圖上，會蓋住轉到右下角的島。地圖頁的羅盤改成 54px，放進地圖下方圖例列右側的空白處（`src/styles/dock.css` 最後一段），展開的選單從羅盤上方一點展開，讓最下面那顆的標籤不會超出螢幕。
- `/worker/` 工作人員頁還是舊樣式、系統字體，和其他頁面不一致。2026-12-24 決議不改：只有工作人員在活動當天使用，功能完整。
- 測試：19 個 Go 套件有 6 個有測試（auth、checkins、httpapi、profile、scoring、settlement）。計分相關的測試：抽獎等級門檻、抽獎券公式、中獎降權（`checkins/lottery_rules_test.go`），個人頁等級與抽獎券（`profile/service_test.go`），掃描加分的輸入檢查（`scoring/service_test.go`），結算 CSV 公式注入防護（`settlement/csv_test.go`）。另有三個要接 PostgreSQL 的測試：掃描加分全流程（`scoring/postgres_test.go`：給分、重複掃描不重複給分、完成次數上限、非工作人員不能給分、任務未開放、截止後拒絕）、結算快照規則（`settlement/snapshot_rule_test.go`）、報名候補（`checkins/waitlist_test.go`）。開一個臨時資料庫就能全部一起跑：

  ```sh
  docker run -d --rm --name qracon-test -e POSTGRES_PASSWORD=test -p 127.0.0.1:55432:5432 postgres:18
  U='postgres://postgres:test@127.0.0.1:55432/postgres?sslmode=disable'
  SCORING_TEST_DATABASE_URL=$U SETTLEMENT_TEST_DATABASE_URL=$U WAITLIST_TEST_DATABASE_URL=$U go test ./...
  docker stop qracon-test
  ```

  這些測試會改動共用設定（例如計分截止時間），`internal/dbtest` 用資料庫鎖讓它們依序執行；不要對正式資料庫跑。前端沒有測試。
- 結算快照的規則（2026-12-24 已修正並部署）：快照（`settlement/postgres.go` 的 `createSnapshotTx`）原本用舊規則，等級依「完成活動次數」分級、抽獎券只算 ⌊QXP÷50⌋。已改成和抽獎（`checkins/lottery.go`）、個人頁（`profile/service.go`）相同的 12/02 規則，2026-12-24 部署到正式後端（7efe91c，舊執行檔在主機 `rollback/qracon.a6b2149-20261224`）。2026 年實際抽獎用的是 `checkins/lottery.go`，結果正確；正式資料庫裡在這之前建立的快照仍是舊規則算的，管理員重新建立一次快照就會用新規則。明年建議把三處的計算收成同一個函式。
- 年度設定沒有集中，2026-12-24 決議不重構（理由見第 6 節）。
- 開發期的 3D 地圖實驗頁（`src/pages/v2.astro`、`public/v2/`）沒有任何入口，已於 2026-12-24 移除；要找回用 `git show 60506dd:src/pages/v2.astro`。

## 8. 其他 repo 的狀態（2026-12-24）

- 官網（QRACON-tw/2026）：14 個已合併分支已刪除；`RWD-fixed`（手機排版修正）和 `agenda-update`（議程資料與 CSV 匯出）是年會前的舊分支，落後 main 約 100 個 commit，內容保留在標籤 `archive/RWD-fixed`、`archive/agenda-update`，分支已刪除。
- Astro 升級（2026-12-24）：官網、塔羅、大地遊戲三個前端都升到 Astro 7.5.3（官網與塔羅另升 pnpm 12.30.1，舊版 pnpm 本身有 critical 通報）。Astro 內部用到的 undici、source-map-js、domutils、css-what 以 overrides 指到修正版（官網與塔羅在 `pnpm-workspace.yaml`，大地遊戲在 `package.json`）；之後 Astro 自己帶上修正版時可以拿掉。三個 repo 的 `audit` 都是 0。升級前後逐頁截圖比對完全一致。
- 塔羅、量子閘、Verify 的現況寫在各自的 README。
