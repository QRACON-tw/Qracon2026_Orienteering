# QRACON Orienteering｜QRACON 2026 大地遊戲

QRACON 2026 年會（2026-12-13，中央研究院南部院區）的「量子冒險者」大地遊戲網站與後台。
參加者用 NFC 吊牌或票號登入，在群島地圖上查看議程與任務，靠議程簽到、提問、現場任務和小遊戲累積 QXP，最後換成等級和抽獎券。工作人員用同一套系統掃碼計分、報到、報名、發餐券和抽獎。

**狀態：活動已結束，系統留作紀錄與明年的範本。** 接手前請先讀 [交接手冊](docs/18-handover-2026.md)。

| 項目 | 內容 |
| --- | --- |
| 前端 | Astro 靜態網站：https://qracon.entangletech.tw/2026/orienteering/ |
| 後端 | Go API（`server/`）＋ PostgreSQL 18 ＋ Redis 8，自架主機上的 Docker Compose |
| 活動數字 | 報名 245 人、報到 189 人、議程簽到 1,117 筆（見 [活動收尾紀錄](docs/17-event-wrapup-20261213.md)） |

## 快速開始

```sh
npm ci
PUBLIC_API_BASE_URL=http://localhost:8080 npm run dev
cd server && go test ./...
```

後端環境變數、部署、還原方式和明年要改的地方，都寫在 [交接手冊](docs/18-handover-2026.md)。

## 文件

| 文件 | 說明 |
| --- | --- |
| [`docs/18-handover-2026.md`](docs/18-handover-2026.md) | **交接手冊**：系統組成、部署、資安現況、證明文件、明年沿用、已知問題 |
| [`docs/17-event-wrapup-20261213.md`](docs/17-event-wrapup-20261213.md) | 活動當天與之後的變更、數字、維運注意事項 |
| [`docs/15-scoring-rules-20261212.md`](docs/15-scoring-rules-20261212.md) | 最終計分規則 |
| [`docs/16-capacity-20261212.md`](docs/16-capacity-20261212.md) | 容量與負載估算 |
| [`docs/00-requirements.md`](docs/00-requirements.md) | 需求與體驗流程（開發初期） |
| [`docs/01-open-questions.md`](docs/01-open-questions.md) | 決策紀錄 |
| [`docs/03-architecture-and-data-model.md`](docs/03-architecture-and-data-model.md) | 架構、資料模型與 API 契約 |
| [`server/README.md`](server/README.md) | Go API 細節 |
| [`server/deploy/`](server/deploy/) | 部署範例：2026 年實際使用的 Docker Compose，以及 systemd＋Caddy |
| [`docs/history/PROJECT-MAP-2026.md`](docs/history/PROJECT-MAP-2026.md) | 開發期流水帳（只供查歷史，內容多已過時） |

`docs/` 其餘檔案是開發期的設計稿與規格，保留作參考。

## 不放在這個 repo 的東西

名單、密碼、設定檔（`.env`、`api.env`）、手寫簽名和匯出的 PDF 都不進 git。`.gitignore` 已排除常見的個資與設定檔案，新增檔案前請再確認一次。
