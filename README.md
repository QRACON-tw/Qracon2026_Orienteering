# QRACON Orienteering｜QRACON 2026 大地遊戲

QRACON 2026 量子冒險者大地遊戲網站。參加者登入後可查看任務與活動資訊、累積現場任務紀錄，並在活動結算後查看個人成果。正式題目內容會另行上傳；本期依 G3 降級決策不提供網站答題。

| 項目 | 狀態 |
| --- | --- |
| 活動 | 2026-12-13（日），中央研究院南部院區（臺南） |
| 前端 | Astro 靜態網站；登入、任務總覽、個人檔案、量子圖鑑原型與部分管理介面已在工作樹 |
| 後端 | Go API 已有登入與工作階段、計分、結算、公告、名單匯入及管理端點切片 |
| 活動可用狀態 | 尚未完成。正式 QR 憑證解析、權威名單／任務資料、資料庫與 Redis、正式環境及裝置驗收仍待確認 |

## 本期遊戲規則

- 保留登入、工作人員掃描 QR 計分、任務總覽、地圖及結算；本期不交付網站答題。
- 等級依已完成的現場實體任務與有效提問紀錄合計判定：S／SS／SSS 門檻為 3／5／7 次。
- 17:00 停止計分與發券；抽獎開始前可依佐證補登或更正已發生事件，抽獎開始時鎖定結算版本與名單。
- 正式題目可於後續上傳；正式 QR 格式、名單、任務與計分資料須以權威來源確認，不以假資料代替。

## 目前主要缺口

- 尚無正式參加者 QR resolver；工作人員掃碼路徑尚不能用於活動。
- M4 三島地圖、M7 工人操作介面與 B-9 管理更正介面尚未完成；管理端另有部分結算、匯出、會後開關與 NFC 徽章表單。
- NFC token 換發及卡片寫入／交付狀態 API 已有切片，但沒有 NFC 實體卡片寫入功能，也未做現場驗收。
- KKTIX 匯出樣本、QR 簽發／撤銷規格、權威任務與計分資料、議程分區核對及 NFC 碎片名冊仍待取得。
- 尚未連接正式 PostgreSQL／Redis，未做 iOS Safari／Android Chrome、300 人負載、彩排或正式部署驗收。
- 前端工作依中央 workflow 須先經 Astra 諮詢與覆核。2026-11-28 因 Astra 額度限制無法取得諮詢，受影響的前端工作暫停；不重試該呼叫。

## 文件入口

| 文件 | 說明 |
| --- | --- |
| [`PROJECT-MAP.md`](PROJECT-MAP.md) | 專案地圖、目前程式能力、已知缺口與工作樹切片 |
| [`docs/00-requirements.md`](docs/00-requirements.md) | 需求與體驗流程 |
| [`docs/01-open-questions.md`](docs/01-open-questions.md) | 待決事項與決策紀錄 |
| [`docs/02-development-plan.md`](docs/02-development-plan.md) | 範圍、里程碑、風險與驗收計畫 |
| [`docs/03-architecture-and-data-model.md`](docs/03-architecture-and-data-model.md) | 系統架構、資料模型與 API 契約 |
| [`docs/04-figma-board-review.md`](docs/04-figma-board-review.md) | Figma 設計板歷史檢視 |
| [`docs/05-layout-design.md`](docs/05-layout-design.md) | 版面設計討論稿 |
| [`server/README.md`](server/README.md) | Go API、資料庫、Redis 及本機操作說明 |

## 本機前端

```sh
npm install
npm run dev
```

`npm run check` 與 `npm run build` 是現有 Astro 指令。最近一次已知 `npm run check` 通過 7 個 Astro 檔；NFC token 換發表單加入後尚未重新建置或做瀏覽器驗收。依中央 workflow，前端額度條件解除並完成 Astra 諮詢前，不進行前端修改或驗收。

Go API 的環境需求、migration 限制及服務端點見 [`server/README.md`](server/README.md)。目前 migration 僅適用空白資料庫；沒有正式環境連線資訊，不可視為已部署。

## 工作與發布狀態

目前分支為 `main`。工作目錄包含多項本機修改與未追蹤檔案；請先檢視 `git status` 再操作。尚未 commit、push 或部署。本文件依現存規格、程式地圖與 2026-11-28 專案 checkpoint 重建；原本含本機修改的 README 快照未能找回。
