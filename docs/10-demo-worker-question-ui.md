# 工作人員示範提問登錄 UI 規格

- 規格版本：`demo-worker-question-ui-v1`
- 狀態：派工基準
- 目的：讓工作人員在本機合成資料試玩中，使用既有參加者 QR 欄位，呼叫可信的提問計分 API。
- 後端契約：`docs/08-question-credit-api.md`，`question-credit-api-v1`，SHA-256 `f907e52dc701e27ae7a55a0ffc04554e39bf855dc4e51e6998ce54219cef228b`。
- 前端設計流程：已諮詢 `gpt-6.2-astra`／low；其建議已採納：正式議程 slot 未核定前，只提供固定合成 slot 的本機示範操作，並清楚區分新入帳、已入帳與已有紀錄但不加分三種結果。

## 授權範圍與 ownership

- Claude Opus 5.5 low／medium 僅修改：
  - `src/pages/worker/index.astro`
  - `src/scripts/worker.ts`
  - `src/styles/worker.css`
- 不改 Go API、資料庫、migration、套件依賴或 lockfile，也不改其他檔案。
- 保留目前工作樹中的既有修改；不要還原或覆寫其他人的變更。
- 不執行測試套件，不連正式服務，不部署。

## 顯示與資料限制

- 提問登錄控制項只能在既有 `demoMode` 條件成立時顯示及啟用：`PUBLIC_DEMO_MODE=1`，且網站與 API hostname 都是 loopback。
- 不得在正式模式顯示提問登錄控制項，也不得提供可輸入／選擇 slot 的欄位。
- 示範操作固定使用 `demo-slot-01`。畫面需標明這是合成示範時段，不代表正式議程。
- 直接重用現有 `participantCode` QR／代碼欄位，不另收或儲存參加者資料。成功、錯誤及狀態訊息不得回顯參加者代碼或憑證。
- 不改既有掃碼送出流程、任務目錄、階段選擇、相機生命週期或其錯誤結果。提問操作不得清空共用參加者欄位。

## API 與互動

- `POST /api/worker/question`，JSON body 固定為 `{"participantCode":"<目前輸入值>","slotId":"demo-slot-01"}`。
- 使用目前 worker session bearer token；請求採 `cache: no-store`、`credentials: omit`、`redirect: error`，並送出 JSON／Accept headers。
- 送出鈕須在非示範模式、未登入、欄位空白或其他請求處理中停用。任務目錄載入期間也視為請求處理中；提問按鈕須停用，送出函式亦須自行阻擋。若可同時發出多次任務目錄請求，所有請求都完成前須保持停用。
- 送出期間顯示載入狀態，避免重複送出；提問結果使用獨立、可供螢幕閱讀器讀取的狀態區，不覆寫掃碼結果。
- 僅接受符合 API 契約的成功 JSON：`status` 為 `awarded`、`already_awarded` 或 `already_recorded`；`slotId` 必須是 `demo-slot-01`；`awardedPoints` 必須是非負安全整數。新入帳及已入帳的點數須大於零；`already_recorded` 點數須為零。格式不符時顯示安全的通用錯誤。
- 結果文案：
  - `awarded`：已登錄並依伺服器回傳點數顯示 QXP。
  - `already_awarded`：顯示此合成時段已入帳、此次未重複加分及伺服器回傳點數。
  - `already_recorded`：顯示已有紀錄、此次未加分；不暗示可再次領分。
- 錯誤處理不得回顯 response body、原始代碼或 token；至少區分：`401` 登入失效並清除 worker token、`403` 無工作人員權限、`404` 示範時段不可用、`422` 參加者代碼無效或目前不可用、`423` 時段／計分已關閉、`503` 提問計分暫不可用，以及網路／其他錯誤。
- 網路中斷時需說明結果尚未確認；可提醒重送會由伺服器冪等處理，不得自行宣稱已入帳或未入帳。

## 驗收方式

1. 實作只變更列明的三個前端檔案，且不新增依賴。
2. 依本規格及後端 API SHA 綁定實作；保留既有掃碼流程。
3. 在明確 loopback 示範模式下可使用固定 slot 操作；正式模式完全不顯示該操作。
4. 由 Codex 執行 Astro 靜態檢查與 production build（不跑測試套件），檢視實際畫面與差異。
5. 最終由 `gpt-6.2-astra`／low 唯讀覆核規格符合度、差異及畫面／驗收證據；未完成前端覆核前不標記完成。

## 協作記錄

- 規格諮詢：已使用本機 Codex CLI 實際呼叫 `gpt-6.2-astra`／low；已採納其 demo-only 與三種結果狀態建議。最終覆核待實作後執行。
- 規格外批評：未另行進行。
- Claude 派工：待依本文件 SHA-256 執行。
