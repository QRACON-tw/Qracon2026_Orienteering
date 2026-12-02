# 工作人員提問計分 API 規格

- 規格版本：`question-credit-api-v1`
- 目的：讓工作人員記錄符合規則的現場提問，使 G3 等級計算讀取的有效 `ask_question` 帳本事件可由後端建立。
- 來源決議：G3 降級規則、Q-17／B-4；提問每位參加者每個議程時段最多一次，計 10 QXP，不另計講者回答加分。
- 授權範圍：新增後端 HTTP handler、計分 service/repository、可信時段 resolver 注入點，以及只供 loopback 沙盒使用的合成時段與規則種子；更新後端文件與專案地圖。
- 限制：不改前端、不推測正式議程時段、不接受客戶端提供 user ID、rule ID、分數或發生時間、不保存提問文字、不改既有帳本事件、不執行測試套件、不連正式資料庫、不部署。

## API 契約

- `POST /api/worker/question`，僅 `worker`／`admin` session 可呼叫。
- JSON body：`{"participantCode":"<不透明參加者憑證>","slotId":"<正式議程時段 ID>"}`；拒絕未知欄位、額外 JSON 文件及過大 body。
- 參加者身分只由既有 server-side `ParticipantCodeResolver` 解析。未配置 resolver 時回 `503 scoring_unavailable`。
- 議程時段只由注入的 `QuestionSlotResolver` 查證；它必須回傳已核准的 canonical ID 及開放／結束時間。未配置時回 `503 scoring_unavailable`，未知時段回 `404 question_slot_unavailable`。不得以請求中的 slot ID 本身作為權威資料。
- 服務只接受 DB 中 `ask_question` 規則為 10 點、`web` 類別、每時段上限 1 次的設定；其他設定視為不可用。分數與入帳時間由伺服器／資料庫決定。
- 只在有效時段內且尚未到 `scoring.cutoff_at` 時受理。資料庫交易須驗證參加者為 active attendee、操作者為 active worker/admin；鎖定同一參加者以序列化同時請求，並取得與結算共用的 advisory lock。
- 每位參加者每個 canonical 時段最多建立一筆事件。使用穩定 dedupe key `ask:<slotId>:<userId>`；重送不重複加分。成功時於同一交易新增 `score_events` 與 `audit_log`，`rule_id=ask_question`、`slot_id=<canonical slot ID>`、`ref_type=agenda_question`、`ref_id=<canonical slot ID>`、`status=posted`，`actor_id` 為登入工作人員。不得將原始參加者憑證或提問文字寫入日誌或帳本。
- 回應為 `private, no-store` JSON；成功回傳 `{status, slotId, awardedPoints}`。新入帳為 `awarded`，有效既有事件為 `already_awarded`（回傳該筆點數），已撤銷或作廢的既有紀錄為 `already_recorded`（點數 0，避免重複發獎）。無效 JSON 回 `400 invalid_request`、無效參加者憑證回 `422 participant_code_invalid`、未知或非 active attendee 回 `422 participant_unavailable`、失效工作人員回 `403 worker_forbidden`、未知時段回 `404 question_slot_unavailable`、時段未開／已關回 `423 question_slot_closed`、活動截止回 `423 scoring_closed`、缺少可信 resolver／設定或不支援的規則回 `503 scoring_unavailable`。所有錯誤均為 `private, no-store` JSON，且不得洩漏憑證。

## 沙盒與正式環境

- 本機 demo 僅接受合成時段 `demo-slot-01`，使用合成的 `ask_question` 10 點規則；resolver 僅在既有 `QRACON_DEMO_MODE=1` 固定 loopback 條件成立時注入。
- 正式啟動不注入預設時段 resolver；在議程組核准並提供權威時段資料與 resolver 前，端點安全地回 `503`。此實作不代表正式議程已核對或可正式計分。

## 驗收方式

1. `gofmt` 與 `git diff --check` 成功。
2. `go build ./...` 成功；不執行測試套件。
3. 人工唯讀檢查確認權限、可信身分解析、請求限制、截止／時段／去重／cap、交易鎖、稽核及不記錄憑證等條件。
4. 記錄本次可用的依賴弱點、secrets、SAST 檢查工具及結果；Codex Security 依中央政策暫停。
5. 未連 PostgreSQL／Redis 與瀏覽器情境，因此 API 資料庫整合和前端操作明確標為未驗證。

## 未知事項

- Q-16 官方可計分議程與 canonical slot ID 尚待議程組核對；正式 resolver 維持未配置。
- 前端工作人員提問操作由使用者指定 Claude 處理，開始前仍受中央 workflow 的 Astra 諮詢／前端覆核門檻約束。

## 2026-11-29 實作與驗收紀錄

- 後端已連接 `server/internal/scoring/question_handler.go`、`question.go`、`question_postgres.go`、`server/internal/httpapi/router.go`、`server/cmd/qracon/main.go`、`server/internal/demomode/config.go` 與 `server/cmd/seed-demo/main.go`。`server/README.md`、`server/demo/README.md` 與 `PROJECT-MAP.md` 已列出端點行為、正式 resolver 限制及合成時段操作範例。
- 初次 `go build ./...` 發現 `question_handler.go` 有未使用的 `context` import；已移除並格式化提問計分 Go 檔案。修正後在 server 目錄執行 `go build ./...`，exit code 0；指定 Go 檔案 `gofmt -l` 無輸出；`git diff --check` exit code 0（此命令只檢查 tracked diff）。未新增或執行測試套件。
- `govulncheck ./...` exit code 0，無已知弱點；`go vet ./...` exit code 0。系統預設 Go 1.27.4 下的 `gosec` 初次因分析器內部錯誤中止，改用已安裝 Go 1.26.11 重跑後完成：全後端有 4 項提示，其中 2 項是 loopback demo 固定合成憑證（G101，低信心），2 項是以結構化 `slog` 記錄環境設定 `LISTEN_ADDR`（G706，低嚴重度）；人工覆核確認 demo 設定仍限固定 loopback，Go 結構化 handler 會編碼欄位值。提問計分與 HTTP API 套件單獨掃描為 0 項。機密字串人工啟發式檢查找到 4 個固定 demo 憑證欄位，沒有私密金鑰或雲端金鑰格式候選；這些是文件公開的假資料，並非正式憑證。`gitleaks`、`trufflehog`、`semgrep` 未安裝；Codex Security 依中央政策暫停，未恢復掃描。
- 未連 PostgreSQL／Redis，未做 HTTP／瀏覽器整合驗收；本機 demo 服務已確認停止。`QuestionSlotResolver` 正式資料來源尚未提供，正式模式仍預期安全回 `503 scoring_unavailable`。未部署、未 commit／push；前端提問操作未實作，未呼叫 Claude。
