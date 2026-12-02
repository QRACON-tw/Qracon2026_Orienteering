# 本機試玩沙盒

這個環境只供本機操作流程展示。帳號、任務、QR 碼、地點與得分都是虛構資料，不代表 QRACON 正式名冊、正式任務或現場 QR 格式。沙盒使用專屬 PostgreSQL volume 與 Redis 容器；服務只綁定本機 loopback 位址。

本機 Astro 網站已可連接這組 API：參加者可登入、查看任務進度與複製合成 QR 文字；工作人員可從獨立分頁登入、載入任務，並貼上代碼送出第一階段及完成階段。支援 `BarcodeDetector` 的瀏覽器也可掃描 QR；手動貼上不依賴相機。這些操作只會寫入本機沙盒。

## 啟動資料服務

從 repository 根目錄執行：

```sh
docker compose -p qracon-orienteering-demo -f server/demo/compose.yaml up -d
```

這會建立專用容器，PostgreSQL 僅公開在 `127.0.0.1:15432`，Redis 僅公開在 `127.0.0.1:16379`。

## 建立虛構帳號與任務

在另一個終端機執行：

```sh
cd server
DATABASE_URL='postgres://qracon_demo:qracon_demo_local_only@127.0.0.1:15432/qracon_demo?sslmode=disable' \
  go run ./cmd/seed-demo --confirm-local-demo
```

種子程式只接受固定的 loopback 主機、port、資料庫名稱與 demo 帳密。重跑會保留既有進度；不會清除掃描紀錄。

## 啟動 API

再開一個終端機：

```sh
cd server
QRACON_DEMO_MODE=1 \
LISTEN_ADDR=127.0.0.1:18080 \
DATABASE_URL='postgres://qracon_demo:qracon_demo_local_only@127.0.0.1:15432/qracon_demo?sslmode=disable' \
REDIS_URL='redis://default:qracon_demo_local_only@127.0.0.1:16379/0' \
RATE_LIMIT_HMAC_KEY='qracon-demo-hmac-key-only-local-2026' \
CORS_ALLOWED_ORIGINS='http://localhost:4323' \
TRUSTED_PROXY_CIDRS='' \
go run ./cmd/qracon
```

API 啟動時會再次檢查資料庫、Redis、綁定位址、來源清單與 proxy 設定；任何一項不是固定的本機沙盒設定都會拒絕啟動。日誌會明確標示 `LOCAL DEMO MODE`。正式模式不會啟用這組 QR resolver。

## 試玩帳號

| 身分 | 登入票號 | 密碼 |
|---|---|---|
| `[試玩] 參加者` | `DEMO-ATTENDEE` | `00000000` |
| `[試玩] 工作人員` | `DEMO-WORKER` | `11111111` |

參加者 QR 測試碼：`QRACON-DEMO-PARTICIPANT-001`。三項任務 ID 為 `demo-task-01`、`demo-task-02`、`demo-task-03`。每項任務的第一階段為 10 點、完成階段為 20 點；這些數字只供沙盒操作展示。

## 用瀏覽器試玩

資料服務與 API 啟動後，在 repository 根目錄開新終端機啟動 Astro：

```sh
PUBLIC_API_BASE_URL='http://127.0.0.1:18080' PUBLIC_DEMO_MODE=1 \
  npm run dev -- --host 127.0.0.1 --port 4323
```

請用 `http://localhost:4323/Qracon_Orienteering/` 開啟首頁（API 的 CORS allowlist 僅接受 `http://localhost:4323`）。先登入 `[試玩] 參加者`，開啟右下角「個人檔案」與「任務」；個人檔案會顯示合成代碼，任務面板可重新載入進度。再開新分頁前往 `http://localhost:4323/Qracon_Orienteering/worker/`，以 `[試玩] 工作人員` 登入，選任務和階段，貼上合成代碼並送出。相同階段重送會顯示已計分，不會再加分；回參加者分頁重新載入任務可查看進度。

工作人員頁也提供相機按鈕；相機掃描需要瀏覽器支援 `BarcodeDetector`、安全來源與相機權限。若瀏覽器不支援、相機無法使用，或目前只有代碼文字，直接貼上即可完成整段試玩。首頁頁尾的「工作人員入口」也可前往該頁。

## 用 API 操作

以下命令請在同一個終端機依序執行。寫入 API 需帶上沙盒網頁來源；登入回應的 token 僅在本機終端機使用。

登入參加者並讀取任務：

```sh
curl -sS http://127.0.0.1:18080/api/auth/login \
  -H 'Origin: http://localhost:4323' -H 'Content-Type: application/json' \
  -d '{"ticketNumber":"DEMO-ATTENDEE","password":"00000000"}'
```

以工作人員身分登入：

```sh
curl -sS http://127.0.0.1:18080/api/auth/login \
  -H 'Origin: http://localhost:4323' -H 'Content-Type: application/json' \
  -d '{"ticketNumber":"DEMO-WORKER","password":"11111111"}'
```

將登入回應中的 token 放入下列 `WORKER_TOKEN`，即可登記參加者的第一階段與完成階段。把 task ID 換成上述任一項任務即可體驗不同任務：

```sh
WORKER_TOKEN='貼上工作人員登入回應中的 token'
curl -sS http://127.0.0.1:18080/api/worker/scan \
  -H 'Origin: http://localhost:4323' \
  -H "Authorization: Bearer ${WORKER_TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{"participantCode":"QRACON-DEMO-PARTICIPANT-001","taskId":"demo-task-01","stage":"first"}'
curl -sS http://127.0.0.1:18080/api/worker/scan \
  -H 'Origin: http://localhost:4323' \
  -H "Authorization: Bearer ${WORKER_TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{"participantCode":"QRACON-DEMO-PARTICIPANT-001","taskId":"demo-task-01","stage":"complete"}'
```

使用參加者登入回應中的 token 查詢更新後進度：

```sh
ATTENDEE_TOKEN='貼上參加者登入回應中的 token'
curl -sS http://127.0.0.1:18080/api/tasks/overview \
  -H "Authorization: Bearer ${ATTENDEE_TOKEN}"
```

重複送出同一階段會回傳 `already_awarded`，不會再次加分。登出或停止 API 後，session 不再可用。

工作人員也可用固定合成議程時段測試有效提問計分；每位參加者在此時段最多計一次 10 QXP：

```sh
curl -sS http://127.0.0.1:18080/api/worker/question \
  -H 'Origin: http://localhost:4323' \
  -H "Authorization: Bearer ${WORKER_TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{"participantCode":"QRACON-DEMO-PARTICIPANT-001","slotId":"demo-slot-01"}'
```

新紀錄回傳 `awarded`，同一參加者／時段的重送回傳 `already_awarded`；此合成時段不代表正式議程或正式計分資料。

## 關閉

以 `Ctrl+C` 停止 API，然後在任意目錄執行：

```sh
docker compose -p qracon-orienteering-demo -f server/demo/compose.yaml down
```

此命令會停止並移除本沙盒容器，保留專屬 volume 以便下次繼續試玩。不要把此沙盒設定套用到正式資料庫或正式服務。
