# 專案地圖

- 查證日期：2026-11-29（Asia/Taipei）
- 工作根目錄：`/home/kaiyasi/Coder/QRACON_2026/Orienteering/Qracon_Orienteering`
- 目的：QRACON 2026 量子冒險者活動網站；目前包含地圖與圖鑑素材、Astro 靜態前端原型及 Go API。任務總覽與個人檔案 UI 已接上本人 API；前後端已串接六款系統貓咪頭像目錄與更新端點。後端另有登入／登出、限 attendee 的本人檔案讀取、Redis session／限流、Origin/CORS 與角色保護，以及 PostgreSQL pool、啟動 migration 和健康檢查；Linux systemd／Caddy 部署範例已補。本機合成資料可透過參加者地圖與獨立工作人員頁完成瀏覽器計分試玩；權威使用者／任務資料、正式環境與活動驗收仍待完成。
- 入口：`README.md`；需求 `docs/00-requirements.md`；決策與待辦 `docs/01-open-questions.md`；排程 `docs/02-development-plan.md`；架構 `docs/03-architecture-and-data-model.md`；設計板歷史對照 `docs/04-figma-board-review.md`；版面設計討論稿 `docs/05-layout-design.md` 與 `docs/design/layout-board.svg`。
- M16：公開 NFC 摘要 `GET /api/badges/:token` 與 Astro `/b/<token>` 頁面已完成程式切片；登入持有人回顧須由徽章 API 確認同一持有人。完整契約、D-07 靜態 fallback、覆核與驗收限制見 `docs/09-public-badge-api.md` 及本地圖末尾的 M16 紀錄。
- 主要資料流：主站匯出 `agenda.json`，靜態前端與自架 API 共用；Go API 已有登入／登出、`GET /api/me`、`GET /api/me/avatars`、`PATCH /api/me/avatar`、`GET /api/me/nfc-fragments`、`GET /api/me/results`、公告瀏覽／工作人員管理 API、`GET /api/tasks/overview`、注入式 `POST /api/worker/scan` 與 `POST /api/worker/question`、結算快照、反向計分事件、管理員漏登補登、抽獎名單鎖定、管理員 CSV 匯出 `GET /api/admin/export.csv`，以及會後功能開關 `GET`／`POST /api/admin/post-event/feature`。提問計分依可信時段 resolver 與 DB `ask_question` 規則，每位參加者每時段最多 10 QXP 一次；正式議程 resolver 尚未提供，正式模式回 `503`，本機沙盒僅使用合成時段。補登分開保存 `occurred_at`（事件時間）與 `created_at`（登錄時間），並在交易內寫入新版快照；任務進度與補登完成上限只計有效、未撤銷的掃描，遭撤銷後可依佐證以 revision dedupe key 重補，原事件及稽核軌跡保留。NFC 本人收藏端點以 attendee 登入身分讀取資料庫確認的碎片與獎勵，並以唯讀 `REPEATABLE READ` 快照及 `private, no-store` 回應；實際卡片解析與碎片領取 API 仍待 Q-20 的正式格式及名冊。`GET /api/admin/export.csv` 僅供管理員下載姓名、等級、配件數量及穩定 NFC token；尚未有有效結算快照時等級／配件留白，抽獎鎖定後使用鎖定快照。前端登入表單呼叫 `/api/auth/login`、登出呼叫 `/api/auth/logout`，任務與個人檔案以 bearer token 取得本人資料。`GET /api/me` 只允許 attendee，截止前讀即時帳本、截止後讀最新結算快照，並設 `private, no-store`；migration `009_scoring_cutoff.sql` 會在設定缺少時預設 `scoring.cutoff_at` 為 2026-12-13 17:00 Asia/Taipei，保留既有值。`server/cmd/qracon` 透過 `DATABASE_URL`、`REDIS_URL` 及可信設定啟動、套用 migration 並提供 `/health/live`、`/health/ready`；預設只監聽 loopback。計分、公告與結算資料變更會寫入帳本或稽核資料；實際資料庫／Redis 環境、正式 QR 憑證解析、權威種子資料、公告 UI 與前端安全 Markdown 呈現仍待整合。
- 已定案的登入：票號作帳號，該筆訂單編號末八碼作密碼；保留前導零，只存 Argon2id 雜湊。
- 名單匯入：`server/cmd/import-attendees` 提供 CSV dry-run／`--apply` 匯入，保存票號、選用的顯示名稱／學校及 Argon2id 雜湊，並在同一交易配置穩定的 50-bit／10 碼 Crockford Base32 NFC token；008 migration 為既有 attendee 回填 token。所有指定欄位均須對應不同 CSV 欄，並先修剪欄名空白；實際 KKTIX 欄位 mapping 仍待權威樣本核對。
- 已定案的活動規則：每 150 QXP 一張抽獎券、不限張數；原定 QXP 等級規則由 2026-11-27 G3 降級決策覆蓋，本期不交付網站答題，改以已完成現場任務與有效提問紀錄合計 3／5／7 次判定 S／SS／SSS；17:00 停止計分與發券，抽獎開始前可依佐證補登或反向更正已發生事件，抽獎開始時鎖定結算版本和名單。補登 API 已實作，待實際資料庫驗收。
- 已定案的管理功能：管理後台可維護題目、選項、正解與解析；每場答題開放前發布版本，作答綁定版本。會後功能由管理員手動開關，不設固定日期或自動關閉。
- 會後成果讀取：`GET /api/me/results` 僅讓 attendee 讀取自己的結算摘要；必須管理員已開啟會後功能、資料庫時間已達截止，且本人有同截止時間的快照。回應含等級、有效活動數、QXP、抽獎券數與快照版本／時間，無他人資料；讀取期間共享鎖住開關列，使管理員關閉交易完成後的新讀取立即受阻。尚未做實際 DB／Redis 整合驗收，詳細探索足跡／未來建議尚未包含。
- 個人檔案（D-31 至 D-33、D-54）：桌面版登入後於網站右上角、手機版左上角顯示可點開的個人檔案頭像；收合時顯示頭像、目前等級及依 G3 有效活動數計算的升級進度；展開後顯示有效活動數、QXP、抽獎券數與各自進度。頭像從系統預設圖像中自選，以 QRACON 貓咪為主角，結合網站冒險主題與 QRACON 元素；風格全站一致，不開放自訂圖片上傳。B-5 已關閉。
- 登入與選單（D-34 至 D-58）；圖鑑揭露與取得紀錄（D-59）、數量（D-60）、前端卡片（D-61）、NFC 碎片門檻（D-64）：登入成功後進入冒險地圖總覽；登入前仍可瀏覽公開議程與地圖。右下角選單物件點開後由按鈕往上直向堆疊「議程、任務、說明、量子圖鑑、公告」五項，桌機與手機一致（D-58）；選取後以中央視窗呈現，背景加灰黑遮罩，點視窗外、X 或 Escape 關閉（D-47、D-51）。D-48 確認五項視窗內容方向；D-49 定案寬螢幕議程採時段 × 場地矩陣，窄螢幕依時段顯示場次卡片，點開呈現附註詳情及地圖位置。未完成任務依簡單至困難排列，已完成項目移至末段並灰黑顯示；任務列左側顯示圖示，列出標題、QXP 與位置，點選後在同一視窗查看詳情（D-52）；詳情含說明、完成方法、詳細位置／地圖定位、QXP 獎勵及本人進度，部分完成方法預設模糊，點「顯示方法」才揭露，離開詳情後重新模糊且不影響任務資格、開放狀態或計分（D-53）；說明介紹大地遊戲與 QRACON。D-50 定案量子概念／探索徽章兩分頁及首批四枚數位徽章：初次啟程、量子問答、三區踏查、由簡入深；D-60 設總量為 18 項概念與 12 枚徽章；D-61 前端原型已有 18／12 張卡片；D-64 定明 13 枚 NFC 碎片中集齊 11/13 解鎖同一枚徽章、13/13 另解鎖一項成就，新增概念文案與其餘六枚徽章內容仍待權威資料與伺服器事件欄位確認；只依伺服器確認的任務／答題紀錄解鎖，不影響 QXP／等級／抽獎券，與實體 NFC 徽章分開。公告採單純列表並沿用已定規則。包包功能移除，原個人資訊頁併入個人檔案（D-41）；桌面入口位於右上角，手機版頭像入口位於左上角（D-54）；D-51 定案寬窄螢幕視窗尺寸、固定標題列、內容區捲動、焦點管理，以及選單、視窗、分頁、場次、任務、方法揭露、徽章與地圖標記的一次性短動效，支援減少動態設定。
- 已定案的地圖方向（D-29、D-30、D-57）：手繪量子冒險風格的三島群島，以「認識量子｜基礎知識」「解構量子｜原理與運作」「連結量子｜應用與未來」三個大 realm 為主體。總覽顯示三區與進度，點島後顯示議程任務旗；點開任務後以附註式資訊卡呈現實際場地／位置。地圖與任務資訊卡不要求顯示關鍵字、類別或標籤關聯；參加者可旋轉視角，隱藏彩蛋可選。地圖不製作紙本版；紙本計分備援保留。1116 議程圖例宣告可計分場次 9／9／5（共 23 場），但來源檔案的底色與格數尚未完成逐筆對照，未匯入前端 realm 資料。
- 來源資料注意事項：QRACON Website 的公開議程與 1116 議程檔是不同範圍／結構；官網快照不可直接套用分區。Downloads 的兩份 1116 CSV 位元組相同（SHA-256 `303b1a9dd0f199a6f4f3ae93523d7ca183b0c783c590ea09b8a0a9e83206bd62`），但 CSV 本身沒有底色；同 ZIP 內的議程 HTML 保留底色，解析到 24 個有內容的有色排程儲存格（7／12／5），與圖例宣告的 23 項（9／9／5）不一致。HTML 含跨時段合併格且部分格子含多項活動；格數不等於活動數。須由議程組核對格子如何合併及計分資格，不得直接建任務或推測區域。CSV 另列官網未公開的暫定、保留與支援活動，沒有 `zone` 欄。講座關鍵字 PDF 列出 10 場、43 筆關聯；D-55 排除一個關鍵字後網站候選關聯為 42 筆。依 D-56，知識類別是關鍵字的分類欄位，同類別的不同關鍵字仍各自保留；D-57 明定關鍵字關聯只屬量子圖鑑／議程內容資料，不設地圖導向數量上限或顯示要求。
- 已定案的技術：Astro 靜態輸出 + 原生 TypeScript；Go `net/http`；PostgreSQL 18；Redis session／限流；Caddy HTTPS。地圖才延遲載入 Three.js，以 2D 背景呈現少量 3D 地標及視角效果，按需繪製、SVG／DOM 降級。
- Go API 的最低模組版本已調整為 Go 1.26.0；發行建置至少使用 Go 1.26.11。這是因 Go 1.25.13 的標準函式庫掃描仍有 9 項可達弱點；目前 Go 1.26.11 與更新後依賴的 govulncheck 未發現弱點。
- B-8 session：前端登入／登出表單已接既有 auth API；opaque bearer token 存 `sessionStorage`，以 `Authorization` header 傳送；Redis 保存 token 雜湊並設 12 小時 TTL；CORS allowlist 與寫入請求 `Origin` 檢查，不使用跨站 Cookie。iOS Safari／Android Chrome 與正式 API 環境驗收仍待進行。
- B-10 限流與容量目標：同帳號 10 分鐘內累積 5 次失敗後，下一次驗證前延遲 2 秒，後續連續失敗依序 4、8、16、30 秒；成功登入或失敗視窗清空後重設，不永久鎖帳號。Redis IP token bucket 容量 600、每秒補充 30。登入限流 API 已實作；驗收要求 300 人同 NAT 同時登入、300 個有效連線持續 15 分鐘、寫入 100 rps，仍待正式 DB／Redis 環境壓測。
- Q-12：不收集或保留具機密性個人資料；只保留登入與活動運作必要的票號、密碼雜湊及活動紀錄，不保存完整訂單編號或明文密碼。
- 尚待處理：地圖素材與靜態版面已具備；持續完成大地遊戲主體、任務總覽與權威資料整合、realm 與議程核對。前端登入流程及 `/admin/` 管理員登入已實作，後台已有結算快照建立／鎖定、M9 名冊 CSV 下載與 M19 會後開關介面；尚未在正式 DB 驗收。B-9 補登／反向更正操作介面、題庫管理介面仍待開發。通用 KKTIX CSV 匯入器與 M9 管理員 CSV API 已完成程式切片，但尚未用權威樣本核對匯入欄位或實際 DB 驗收 ACC-13；仍待正式 QR resolver、任務／計分種子及正式 DB／Redis 整合環境。另須取得 KKTIX 匯出樣本（B-3）、完成場地 Wi-Fi 實測（Q-13），並驗證手機瀏覽器 session、題庫版本、會後手動開關及 300 人負載。完整清單見 `docs/01-open-questions.md`。
- 建置／預覽指令：`npm install`、`npm run dev`、`npm run check`、`npm run build`；正式建置需設定 `PUBLIC_API_BASE_URL`。尚未部署；API 主機封裝範例見 `server/deploy/`。
- 最近進度：2026-11-28 完成後端登入切片（票號／末八碼、Argon2id、Redis session／限流、Origin/CORS、role middleware）；修正 Redis Ping 啟動 context 與 auth route 的 JSON 405；同步 README／架構狀態。公告後端 ACC-24、通用參加者 CSV 匯入工具及 M9 管理員 CSV 匯出 API 程式切片已實作；M9 以穩定 NFC token 為識別，匯出有效結算快照的姓名、等級與配件數量，抽獎鎖定後固定來源版本。未連 DB／Redis、未用 KKTIX 樣本匯入、未跑測試或負載驗收，未建立 commit。
- 2026-11-28 補上 Linux systemd 服務單元、Caddy HTTPS 反向代理範本、環境變數範例及 API／靜態站部署步驟。這是部署準備，不是已部署或已驗收；尚無正式主機／DB／Redis，正式參加者 QR resolver、權威使用者與任務資料及端對端／行動瀏覽器驗收仍未完成。
- 2026-11-26 版面設計進度：新增 `docs/05-layout-design.md`、靜態 SVG 設計板及 `docs/design/preview.html` 靜態展示頁；桌機地圖、手機地圖與五個功能視窗依序直向排列；另依 D-58 將地圖內五項選單由右下角按鈕往上直向堆疊，明確呈現選單不是橫列。此為供確認的視覺提案；D-58 僅記錄使用者指定的選單排列，不擴增功能範圍，也未做 MVP；依使用者指示不使用 Figma。Astra 已完成兩輪唯讀版面檢視，並已修正其提出的對比、排列與欄位問題；整體風格與構圖仍待使用者確認。本機預覽服務目前運行於 `http://localhost:4173/preview.html`。
- 2026-11-26 版面修正：使用者指出「議程、任務等功能視窗示意」仍橫向並排；因此 SVG 設計板與 localhost 預覽均改為單欄，由上而下排列議程、任務、量子圖鑑、說明、公告五個區塊，並加大設計板高度以保留完整內容。其後依使用者要求將五個內容視窗卡片最大寬度收至 900px，地圖總覽卡片保留原寬度；收到使用者示範圖後，進一步縮窄地圖上桌機／手機五項直向選單。選單視覺已同步 D-58：由上到下為公告、量子圖鑑、說明、任務、議程，按鈕往上讀為議程、任務、說明、量子圖鑑、公告。此為靜態視覺修正，未記成新的產品規格決策，也未啟動 MVP／產品實作。
- 2026-11-26 群島地圖概念：使用者同意以 `$imagegen` 開始規畫地圖並要求 Sol、Astra 監督。已產生寬版 v0.1／v0.2、直版 v0.1 至 v0.4；現行風格草圖候選為寬版 v0.2 與直版 v0.4。新增 `docs/design/map-concepts/README.md`、`preview.html` 與 `map-layout-preview.html`，後者為純靜態疊稿 v0.2，不含產品互動或真實進度。依覆核將手機選單縮至 96px、列高調至 40px、進度字調至 11px；700px 以下預設只顯示直版，並在平板寬度調整寬版卡片／選單以避免遮擋；SVG 順序同步 D-58。Sol 與 Astra 以唯讀方式最後覆核 420／768／1200px 截圖：三區資訊、摘要及選單完整且未相互遮擋，符合 D-29／D-30／D-57／D-58，768px 下島卡靠近底框但仍完整。整體視覺仍待使用者確認；不啟動 MVP 或產品實作。本機預覽仍在 `http://localhost:4173/`。
- 2026-11-26 手機地圖 v0.5 提案：依使用者意見保留三個大 realm，將島群重新分散至直幅上、中、下段，另以數座小島補足下半部留白；概念頁列出四項現有知識分類作為暫定候選，不把名稱寫入底圖，也不修改 D-57。`mobile-portrait-v0.5.png` 尺寸 887 × 1774，SHA-256 `dbb672a161d3c6ae47a2eeb296f90e2af2af81eeeb5080561356a9fd4c7797dc`。概念頁與靜態疊稿已改用 v0.5，手機概念頁優先顯示直版。Sol／Astra 唯讀審視確認三大島仍突出、垂直重心較均衡、右下選單留白保留；小島數與四個候選分類不同且不一對一對應。兩位指出縱向排列有自然掃讀感，但沒有路線／箭頭／編號。針對 320px 卡片與選單原本間距不足，已將 360px 以下中島卡上移至 top:30%，保留 96px／40px 選單；Firefox 截圖及 Astra CSS 推算確認不再相交，推算留距 14–20px，Sol 提醒陰影間距仍偏緊。未啟動 MVP 或產品實作。
- 最近更新：2026-11-28；已完成登入／session 與個人檔案讀取切片，規格決策同步至 D-64。D-30 收斂群島地圖；D-31／D-32 定案個人檔案摘要與展開詳情；D-54 定案桌面版入口在右上角、手機版頭像入口在左上角；D-33 定案 QRACON 貓咪系統頭像方向；D-34 定案登入成功後預設進入地圖總覽；D-35 曾定案左下角選單位置，後由 D-47 改為右下角並定案視窗互動；D-36、D-37 曾列出包包與個人資訊入口，後由 D-39 收斂為五項，D-41 明確移除包包功能並將個人資訊整合至個人檔案；D-38 定案公告登入限制；D-40 定案公告後台與工作人員發布權限；D-42 定案置頂、下架、發布排序與輕量動效；D-43 定案分類與完整 CommonMark／GFM Markdown；D-44 定案選填分類；D-45 定案公告底部原始發布者署名及編輯稽核；D-46 定案公告功能；D-47 定案右下角選單與中央視窗互動；D-48 確認五項視窗內容方向；D-49 定案寬螢幕議程矩陣及窄螢幕卡片；D-50 定案量子圖鑑兩分頁與四枚探索徽章；D-51 定案視窗尺寸、安全區捲動與具減少動態支援的互動動畫；D-52 定案任務列欄位與同視窗詳情；D-53 定案任務詳情欄位與部分完成方法的預設模糊、主動揭露及離開後重設規則；D-55 排除指定講座關鍵字；D-56 分開知識類別與關鍵字；D-57 確認地圖三個大 realm 與無關鍵字顯示／數量要求；D-58 確認五項地圖選單由右下角按鈕往上直向堆疊，桌機與手機一致。 D-59 定案圖鑑逐項揭露層級；已取得徽章顯示本人的伺服器確認取得方式與時間，保留清晰黑白手繪，不套灰階或淡化；未公開欄位不進公開回應。D-60 設定 18 項概念與 12 枚徽章總量；D-61 已補齊 18／12 張前端卡片，新增文案與徽章條件仍待權威資料確認。
- 中央 checkpoint：`/home/kaiyasi/.local/state/standers/projects/27b7e58644cc152bb160e8a9/PROJECT.md` 本次同步至 D-61；此 repo 的 `PROJECT-MAP.md` 與規格文件已同步至 D-61。
- 工具偏好更新：使用者於 2026-11-29 指示前端工作使用 Claude Opus 5.5 low／medium；此前 checkpoint 的「未訂閱 Claude」偏好已被最新指示取代。Anthropic 官方文件確認模型 ID `claude-opus-5-5` 支援 low／medium effort，本機 Claude CLI 2.1.332 提供 `--model`／`--effort`；本輪未實際呼叫 Claude。前端仍受中央 Astra 諮詢與覆核門檻約束。
- 部署憑證及環境資訊：查看受保護的專案記錄與 vault；本文件不存放憑證。

## 2026-11-26 前端基礎

使用者確認桌機 v0.3／手機 v0.6 地圖方向後要求繼續開發。新增 Astro 靜態前端：公開地圖、三區 9／9／5 總數、右下五項選單、原生 dialog、說明與量子圖鑑；當時尚未接入議程。尚未實作任務旗、地圖旋轉、登入、個人進度與 API；ACC-21／23／24 均尚未完成。`npm run check`、`npm run build`、`npm audit --audit-level=moderate` 曾通過；Firefox headless 曾檢視 1280×900 與 390×844 首畫面。原生 Codex Security 差異掃描回報無法辨識 Git worktree／HEAD，資安審查 pending。開發預覽 `npm run dev`（目前 127.0.0.1:4321）。

## 2026-11-26 前端議程接入

- 將 QRACON Website `main` 的 `src/data/agenda.ts` 匯出為前端快照 `src/data/agenda.json`；來源 commit `0168492496177b908ed43e433802fde4a4b21870`。快照有 37 筆資料（27 場次、9 項活動、1 項賦歸流程，含休息等項目）及 7 個常設空間。
- 議程視窗已接上此快照：寬螢幕顯示依時段及官網場地排列的矩陣，窄螢幕改為分時段卡片；可開啟場次詳情，另列常設空間。資料文字經 HTML escape；保留大會官網連結。
- 1116 圖例宣告 23 場計分議程、三區 9／9／5。兩份 CSV 副本雖完全相同，CSV 無底色；ZIP 內嵌 HTML 解析到 24 個有內容的有色排程儲存格（7／12／5），與圖例不一致。HTML 含跨時段合併格，部分格子包含多項活動；格數不能直接當活動數，尚待議程組確認分格合併及計分資格。官網資料結構不同且範圍也含休息、流程與活動。尚未逐場建立兩份資料的對照，故未將議程自動套到 realm，也未推測區域歸屬。
- 18 項概念與 12 枚徽章仍屬未連 API 的靜態前端內容；圖鑑介面支援 D-59 揭露及取得紀錄顯示，但尚無真實登入者紀錄；公告後端 API 已有，前端公告讀取／手機管理介面、安全 Markdown 呈現與 DB 驗收仍未完成。ACC-21／23／24 未驗收。
- 本次議程接入後，`npm run check`、`npm run build` 及 `git diff --check` 通過；開發預覽 `http://127.0.0.1:4321/` 回應 HTTP 200。這不代表行動裝置、正式瀏覽器相容性、無障礙或完整情境驗收；Codex Security 差異掃描仍 pending。

## 2026-11-26 圖鑑揭露、取得呈現與數量（D-59／D-60／D-61）

- 圖鑑與徽章使用插畫優先卡片及逐項揭露層級；未公開欄位不放進公開回應。
- 已取得項目顯示伺服器確認的取得方式與時間，時間依臺北時區呈現；已取得插畫保持清晰、純黑白手繪，不套灰階或淡化；未取得徽章可以淡化。
- 前端已有 `AcquisitionRecord` 顯示介面與取得／未取得樣式，資料入口預留給伺服器回應；登入與 API 尚未接通，目前不注入假取得紀錄，故一般預覽仍顯示未驗證狀態。
- D-61 已在 `src/scripts/app.ts` 補齊 18 項概念與 12 枚徽章卡片，新增 12 項概念、8 枚徽章線稿位於 `public/catalog/field-guide-atlas-v2.png`；首批四枚既定徽章條件保留，新增內容屬編輯提案，待議程與活動事件資料確認。30 張卡片沿用公開／僅公開介紹／僅公開名稱揭露規則，沒有注入假取得紀錄。登入與 API 尚未實作，因此不會有真實取得狀態。本機頁面、模組與圖集端點均 HTTP 200；未跑 build／tests，未推送或部署至 GitHub。

## 2026-11-28 個人檔案 `GET /api/me` 讀取切片

- Astro 個人檔案面板已呼叫 `GET /api/me`，呈現本人顯示名稱、學校、G3 等級／有效活動數、QXP、抽獎券數與進度；登入後的頁首摘要與展開面板共用個人資料請求。
- Firefox headless 已以 1280×1000 與 390×844 檢視個人檔案面板的靜態樣式；這是臨時範例資料的版面檢視，不代表登入或 API 端對端驗收。
- Go router 限制此路由為 attendee，身分取自登入 principal，不接受客戶端 user ID。回應採 `Cache-Control: private, no-store`；截止前查即時帳本，截止時間起查最新結算快照。
- `009_scoring_cutoff.sql` 會在 `config.scoring.cutoff_at` 缺少時預設活動日 17:00 截止時間；缺少設定、截止後沒有快照或無有效 attendee 時回 `503 profile_unavailable`。前端提供六款固定 QRACON 貓咪配色選項（共用本機貓咪圖檔），透過 `GET /api/me/avatars` 載入目錄並以 `PATCH /api/me/avatar` 更新；後端只接受目錄 ID，依 principal 寫入既有 `users.avatar_id`，不接受圖片上傳。
- 頭像目錄與更新尚未連接 PostgreSQL／Redis 驗證；本輪也未做登入瀏覽器端對端或行動裝置驗收。未新增或執行測試；Codex Security 掃描仍依中央 `SECURITY.md` 暫停。未 commit、push 或部署。
- 本輪 `npm run check`、`go build ./...`、`go vet ./...`、`gofmt -d` 與 `git diff --check` 均通過；`npm run build` 通過但有單一 chunk 超過 500 kB 的既有警告。未呼叫 Astra。

## 2026-11-28 管理員計分事件查詢 API

- 新增 `GET /api/admin/score-events` 全域清單，以及 `POST /api/admin/score-events/search` 精確票號搜尋。兩者支援 1–100 筆分頁（預設 50）與建立時間／事件 ID 游標；票號只由 POST JSON body 傳入，避免進入 URL／常見 access log 欄位。回傳事件 ID、參加者與任務標示、點數、事件時間、原因和撤銷關聯；路由位於既有 `/api/admin/` 身分／角色保護下，資料庫查詢再次確認操作者為有效 admin，回應使用 `private, no-store`。
- 新增 `010_score_event_listing.sql` 兩組清單索引。反向更正仍在原交易重新驗證截止、抽獎鎖定與事件狀態；清單只用於定位事件，不授予更正資格。
- 同步更新 `server/README.md` 與 `docs/03-architecture-and-data-model.md`。本切片未接實際 PostgreSQL／Redis，未做管理後台 UI／瀏覽器驗收；未新增或執行測試。未呼叫 Astra、未 commit／push／部署。

## 2026-11-28 參加者前端登入與 session 串接

- 在既有地圖視窗加入登入／個人檔案入口，票號與訂單末八碼送至 `POST /api/auth/login`；成功後只將 opaque bearer token 存於 `sessionStorage`，不放 URL、Cookie 或 `localStorage`。登出呼叫 `POST /api/auth/logout`；任務視窗呼叫 `GET /api/tasks/overview`，依 401、403、429、503 顯示相應狀態並提供重新登入入口。
- API base URL 僅接受 HTTPS 或 loopback HTTP；要求不跟隨 redirect、不帶 Cookie，token 僅放 `Authorization` header。session storage 無法操作時採 fail closed；過期回應只清除送出該請求的 token，避免舊請求移除新 session。晚到的登入結果不會關閉使用者已切換的視窗；登出更新後將焦點移至新欄位／按鈕。
- Firefox headless 1280×900 已實際檢視登入與訪客任務面板；臨時視覺檢查頁已移除。本次桌面截圖採停用 dialog 轉場來避免截在淡入期間。未連正式 auth API、PostgreSQL 或 Redis，也未完成登入端對端或 iOS／Android 驗收；公告 API 已完成程式切片，仍待 DB、前端與手機驗收。
- `npm run check`：0 errors／warnings／hints；`npm run build`：exit 0，有單一 >500 kB chunk 警告；`git diff --check` 通過；未新增或執行測試。Astra 一次精簡唯讀複核無阻擋，指出兩項非阻擋時序／焦點風險，已修正並由主責重跑檢查，未另開第二輪複核。Codex Security 依中央 `SECURITY.md` 暫停，仍 pending。
- 未建立 commit、未推送或部署。下一步：設定正式 API base URL 及權威使用者／任務資料，啟動 DB／Redis 後驗證登入、登出、任務 401 與失效流程；另驗證 iOS Safari／Android Chrome。

## 2026-11-28 會後功能手動開關 API（ACC-19）

- Go API 新增管理員限定 `GET`／`POST /api/admin/post-event/feature`；初始關閉，狀態更新、更新者與時間寫入持久資料表，並在同一交易寫入 `audit_log` 前後狀態。
- 資料庫與路由都驗證操作者為啟用中的 admin。重送相同狀態不改時間、不產生重複切換稽核；不設定自動到期。
- `go build ./...`、`go vet ./...`、格式與差異空白檢查已通過；migration、登入角色及 PostgreSQL 交易尚未在真實 DB 驗收。CSV 名冊下載與會後成果手動開關已補上管理頁；結算／補登等其他操作介面及會後功能 DB 驗收仍待接續。

## 2026-11-28 本人成果回顧 API（ACC-15）

- 新增 `GET /api/me/results`，只依登入 principal 查本人；後端要求有效 attendee、會後開關已開啟、DB 時間已達設定截止，並讀取與該截止時間相同的最新結算快照。
- 回傳本人顯示名稱／頭像、等級、有效活動數、QXP、抽獎券數與快照版本／時間；不回傳其他參加者資料。以 transaction shared lock 保護開關讀取，管理員關閉開關的更新必須等進行中的結果讀取結束。
- router、README 與架構 API 契約已更新。尚未執行資料庫整合、瀏覽器驗收、測試或部署；未呼叫 Astra。

## 2026-11-28 公告後端 API（ACC-24）

- 新增 `GET /api/announcements`，僅限 attendee／worker／admin 登入，公開清單依置頂及最近發布時間排序，並依資料庫時間即時隱藏已到期公告。新增工作人員管理清單、建立發布及 PATCH 編輯／置頂／上下架端點；角色由路由與交易內資料庫檢查雙重限制。
- 新增 `007_announcements.sql`，公告寫入、狀態更新與 `audit_log` 使用同一交易。背景工作啟動後立即執行並每分鐘分批下架到期公告，使用 null actor 記錄自動下架；原始發布者不隨編輯者變更，重新上架會更新發布時間。
- API 原樣儲存及回傳 Markdown，不輸出 HTML。前端 CommonMark/GFM 渲染、HTML／URL 清理、HTTPS 圖片限制與延遲載入仍須完成後才能安全呈現；目前沒有公告前端或工作人員公告管理 UI。工作人員掃碼頁只提供本機試玩流程，不構成正式活動驗收。
- 以 Go 1.26.11 執行 `go build ./...`、`go vet ./...`、`gosec ./...`（0 issues）、`govulncheck ./...`（無弱點）、`go mod tidy -diff`、公告檔案 `gofmt -d` 與 `git diff --check`；均通過。Go 1.25.13 的掃描仍發現 9 項可達標準函式庫弱點，故 `go.mod`／發行基準改為 Go 1.26。未連實際 PostgreSQL／Redis，未新增或執行測試，未部署。

## 2026-11-28 參加者 CSV 匯入工具與 Go 依賴修補

- 新增 `server/cmd/import-attendees`：指定 CSV 標題欄位讀取票號與訂單編號，票號重複／缺漏及末八碼格式先行驗證；欄名會修剪空白，票號、訂單編號、姓名及學校不得映射到相同欄位；預設 dry-run 不連資料庫、不輸出名單值。僅提供 `--apply` 時計算與登入相同參數的 Argon2id 雜湊，以單一 serializable transaction 匯入 `users`；完整訂單編號與明文密碼不寫入資料庫。
- `--name-column`、`--school-column` 為選用欄位；未指定姓名使用「冒險者」。匯入器限制 CSV 64 MiB、預設 1000 列且上限 5000 列；所有資料庫寫入失敗都回復整批。
- 2026-11-28 唯讀複核曾發現不同資料用途可能選到同一 CSV 欄位；現已統一修剪 CLI／標題空白並拒絕重複欄位 index。Luna 複核修正後未發現阻擋問題，錯誤訊息不輸出票號、姓名或訂單內容。
- `server/README.md` 已補上 dry-run／apply 操作與保護規則。實際 KKTIX 樣本、欄位 mapping、資料唯一性及末八碼仍未核對；目前沒有執行真實名單匯入。
- Go 最低版本與發行基準改為 Go 1.26／1.26.11，並更新 `x/crypto` v0.59.0、`x/sys` v0.50.0、`x/sync` v0.25.0、`x/text` v0.44.0。Go 1.26.11 下 `go build ./...`、`go vet ./...`、`gosec ./...`（0 issues）、`govulncheck ./...`（無弱點）、`go mod tidy -diff`、`gofmt -d` 及 `git diff --check` 通過。未新增或執行測試，未連 PostgreSQL／Redis，未部署。

## 2026-11-28 NFC 徽章 token 管理員撤銷 API

- 新增 `POST /api/admin/badges/revoke`：管理員以 JSON body 提交目前 token，後端在同一 PostgreSQL 交易內重驗管理員角色、替換 token、重置 `nfc_written`／`handed_at` 並寫入稽核紀錄；新舊 token 不記入稽核資料，回應 `private, no-store`。新 token 可由既有 `GET /api/admin/export.csv` 重新取得。
- 更新 API 契約與 server README。公開 `/b/:token` 頁面尚未實作，因此舊 URL 雖已不再對應資料列，尚不能宣稱頁面會顯示 404／登入提示；管理員 UI、NFC 重寫與實際 PostgreSQL／Redis 整合驗收仍待完成。
- 本切片未做獨立 Luna 唯讀覆核；未呼叫 Astra，未新增或執行測試，未部署或建立 commit。

## 2026-11-28 NFC 實體徽章寫入／交付狀態 API

- 新增管理員限定 `POST /api/admin/badges/status`，以 JSON body `{token, action}` 標記 NFC 已寫入（`written`）或已交付（`handed`）；尚未標記寫入時拒絕交付。重複操作回傳既有狀態，不重複寫入稽核紀錄。
- 狀態更新、管理員重驗及稽核紀錄在同一 PostgreSQL 交易內完成；回應不含 token，稽核只記錄 badge user ID 與前後狀態，請求拒絕 query string，使用 `private, no-store`。撤銷 token 時仍會重設兩個狀態欄位。
- 新增 `011_badge_handoff_requires_written.sql`，由 PostgreSQL 約束確保 `handed_at` 有值時 `nfc_written` 必須為 true，將交付前置條件落在資料層。
- Go 1.26.11 下 `go build ./...`、`go vet ./...`、`govulncheck ./...`（無弱點）、`gosec ./...`（41 檔、0 issue）、`gofmt -d` 與 `git diff --check` 通過。未新增或執行測試；未連 PostgreSQL／Redis，未做管理員 UI、NFC 實體卡片寫入或現場交付驗收。
- 已同步 server README 與架構 API 契約。Codex Security 掃描依中央暫停規則仍 pending；未呼叫 Astra，未 commit、push 或部署。

## 2026-11-28 NFC 徽章管理員操作介面

- `/admin/` 新增 NFC 徽章寫入／交付狀態表單，接受名冊 10 碼 Crockford Base32 token；只有管理 API 成功確認管理權限後才顯示。交付操作要求再次確認，成功後清除 token；工作階段逾期或權限不足時也會清除欄位。表單明確說明須先完成實體卡片寫入與驗證，工具只記錄狀態，不執行 NFC 寫卡。
- 請求使用 `POST /api/admin/badges/status` JSON body、bearer Authorization、`cache: no-store`、不含 query string；結果不顯示 token。已同步 `README.md`、`server/README.md` 與 `docs/02-development-plan.md`；公開 `/b/<token>` 頁面仍待完成。
- `npm run check` 通過（7 個 Astro 檔，0 error／warning／hint）；`npm run build` 通過（2 個靜態頁）。建置仍提示 Three.js chunk minify 後超過 500 kB；該 chunk gzip 後約 185 kB，且只在地圖旋轉功能延遲載入。`git diff --check` 通過。未新增或執行測試，未連 PostgreSQL／Redis，未做瀏覽器、實體 NFC 或現場流程驗收。
- 未呼叫 Astra；Codex Security 掃描依中央暫停規則仍 pending；未 commit、push 或部署。


## 2026-11-28 NFC 徽章管理表單續作狀態

- `/admin/` 工作樹已有 NFC token 換發、實體卡寫入／交付狀態表單。換發的新 token 由管理員實體寫入卡片並驗證後，再標記狀態；UI 不會寫卡，API 使用既有管理員授權端點。
- 已知前端缺口：載入時若瀏覽器有任意 session token，徽章操作區可能在管理 API 完成角色確認前短暫顯示。後端 API 仍檢查管理員角色；須將畫面維持隱藏直到授權回應成功。
- 本輪受中央 workflow 的 Astra 前端覆核閘門限制，未改前端、未重跑 `npm run build`、未做畫面／瀏覽器驗收，未呼叫 Astra（先前使用額度失敗，不重試）。前一輪 `npm run check` 曾通過 7 個 Astro 檔、0 errors／warnings／hints；該結果不涵蓋建置或權限顯示時序。

## 2026-11-29 本機瀏覽器試玩

- 依 `docs/07-local-browser-demo.md` 的 `QRACON-DEMO-UI 1.0.0` 完成參加者／工作人員試玩串接。參加者個人檔案在 loopback demo 設定下顯示合成參加者代碼；`/worker/` 以獨立 `sessionStorage` session 登入，從 API 載入任務，支援 `BarcodeDetector` 相機掃描與手動貼上，並呈現計分、重複計分及 API 權限／資料錯誤。未在前端硬編任務或分數。
- 首頁頁尾提供工作人員入口。試玩操作見 `server/demo/README.md`。網站本機預覽使用 `PUBLIC_API_BASE_URL=http://127.0.0.1:18080 PUBLIC_DEMO_MODE=1`、port 4323；請以 `http://localhost:4323/Qracon_Orienteering/` 開啟，工作人員頁為 `/Qracon_Orienteering/worker/`。沙盒 API／PostgreSQL／Redis 仍分別使用 18080／15432／16379 loopback。
- Astra 於本輪做一次精簡前端諮詢；其建議已納入，之後需對最終變更與可見頁面做一次唯讀覆核。瀏覽器/API 手動驗收結果、執行服務狀態與 Astra 覆核結論於本次 checkpoint 更新後補入。未跑測試套件或資安掃描，未 commit／push／部署，未變更 4321／4322／8080 預覽。
- 無新增或執行測試；未連 PostgreSQL／Redis，未做實體 NFC 卡片或現場流程驗收；未 commit、push 或部署。API 與文件切片已完成，正式資料與服務環境仍待取得。

## 2026-11-29 工作人員有效提問計分 API

- 新增 `POST /api/worker/question`，僅 worker／admin 可呼叫；使用既有 server-side 參加者憑證 resolver，以及新增的可信 `QuestionSlotResolver`。交易內重驗參加者與工作人員角色、每位參加者每時段上限、`ask_question` 10 QXP 規則及 `scoring.cutoff_at`，同交易寫入 `score_events` 與 `audit_log`，不接受提問文字、客戶端點數或時間。
- 正式啟動未提供權威議程 resolver 時安全回 `503`。本機 demo 僅接受合成 `demo-slot-01`，seeder 建立專用 10 QXP 規則；API 操作已加入 `server/demo/README.md`。前端提問操作尚未串接；使用者指定前端由 Claude Opus 5.5 low／medium 處理，但開工仍需符合中央 Astra 諮詢／覆核門檻。
- 規格 `docs/08-question-credit-api.md`，版本 `question-credit-api-v1`，SHA-256 `f907e52dc701e27ae7a55a0ffc04554e39bf855dc4e51e6998ce54219cef228b`。未新增 migration；不連正式 PostgreSQL／Redis，不執行測試套件，不部署。
- 修正未使用的 `context` import 並執行 gofmt 後，server 目錄 `go build ./...`、`go vet ./...` exit 0；指定 Go 檔案 `gofmt -l` 無輸出，`git diff --check` exit 0（只檢查 tracked diff）。`govulncheck ./...` 無已知弱點。預設 Go 1.27.4 下 `gosec` 首次有分析器內部錯誤，改用 Go 1.26.11 重跑完成：全後端 4 項既有提示（2 項 loopback demo 固定合成憑證 G101、2 項結構化 `slog` 記錄環境 `LISTEN_ADDR` 的 G706）；新提問計分及 HTTP API 套件為 0 項。人工覆核確認固定 loopback 限制與結構化記錄；機密字串啟發式掃描只找到 4 個固定 demo 憑證欄位，無私密金鑰／雲端金鑰格式候選。`gitleaks`／`trufflehog`／`semgrep` 未安裝，Codex Security 依中央政策暫停。未跑測試、未連 DB／Redis、未部署。
- Must 缺口盤點（2026-11-29 更新）：M16 的匿名摘要／持有人判定契約、Go API 與 Astro `/b/<token>` 頁面已完成程式切片；正式 participant QR、議程 slot、任務／規則 resolver 及 Q-20 NFC 解析仍需主辦方權威資料，KKTIX 匯入需正式樣本，正式 DB／Redis、行動瀏覽器與負載驗收需可用環境。M16 頁面和 API 的覆核與本機檢查詳見下節；沒有足夠權威來源的地圖足跡／未來建議仍不提供。

## 2026-11-29 M16 公開 NFC 徽章頁與本人回顧

- 完成 `public-badge-api-v1` 契約及既有 Go API 整合，前端由 Claude CLI 以 `--model claude-opus-5-5 --effort medium` 實作：`src/pages/404.astro`、`src/scripts/public-badge.ts`、`src/styles/badge.css`。實際呼叫參數可證明所選 model／effort；不推論 CLI 內部隱藏的推理設定。
- 靜態頁由 Astro `404.html` fallback 承接 `/b/<token>`；依 D-07，Pages 深層連結第一個 HTTP response 仍是 404。API v1 回應仍僅有 `level`、`qxp`、`qualifyingActivityCount`、`isOwner` 四欄。登入本人回顧只在 `isOwner === true` 且同一 session 仍有效時讀取 `/api/me/results`；其他帳號只見公開摘要。離頁清除私人欄位並中止請求，back-forward cache 恢復時重查；無效 Bearer 僅清除仍相符的 session 後匿名重試一次。未有權威 mapping 的足跡與推薦不顯示。
- 前端 Astra 最終唯讀覆核已完成。前次提出的 pagehide 私人資料清除／請求失效、session 切換競態、API 404 與 `badge_unavailable` 錯誤區分、非負安全整數驗證，以及窄螢幕長數字折行均已修正並獲第二次確認；未發現新的重大契約、隱私或競態問題。回上一頁的真實 bfcache、實際帳號切換、大字級與正式 Pages 深層連結未測。
- `npm run check` exit 0：11 個 Astro 檔，0 errors、warnings、hints。`npm run build` exit 0，產生 `dist/404.html`；靜態 390px 預覽已用 Firefox 截圖檢視，僅驗證未設定 `PUBLIC_API_BASE_URL` 的服務錯誤狀態，截圖暫存於 `/tmp/qracon-badge-mobile-390.png`。未驗證真實 API 的匿名摘要或持有人成功畫面。建置提示既有 Three.js chunk 742,283 bytes 超過 500 KB；徽章頁 JS 9,861 bytes、CSS 4,658 bytes。
- `docs/09-public-badge-api.md` source spec 為 `public-badge-api-v1`、SHA-256 `fc6d07aeae400217553a6762cf68c978bc744556a0e616f9ea3185ef88bb4f55`；實作整合後 final spec SHA-256 `d880aa440aa2debc1d7c0b6b32db5356acf3abd753106ec70f918f12336ee146`。前端檔案 SHA-256：`404.astro` `95dd95bd4c0bc08eefc8f86ab4e5da4c29aa408e4c9381a5c0f51b055c22a76d`、`public-badge.ts` `c0301e0cdd75f7365236990e765056aeae3e292357ae901c80ba9ef399081427`、`badge.css` `9789ce244ab20d776b5c5fbfdb64602289d077dff756dcd69b0b3880890d1a70`。API 後端先前 Go 靜態檢查 `go build ./...`、`go vet ./...`、`govulncheck ./...` 均成功；指定 Go 檔 gofmt 無差異。未新增或執行測試，未連正式 PostgreSQL／Redis，未做實際 API 整合或部署。未需新增素材，沿用既有 NFC 徽章圖，未呼叫 image_gen。
- 未 commit、push 或部署；保留 repo 既有 dirty tree。靜態 fallback 的首個 HTTP 404 屬 D-07 行為；正式 GitHub Pages、真實 API、資料庫、session 切換與實體卡片情境仍待驗收。

## 2026-11-29 半 3D 冒險地圖（Three.js）

- 由 Claude Opus 5.5（OpenCode 工作階段）依使用者指示實作；使用者明確授權本次略過 Astra 前端諮詢與覆核，故本切片**未經 Astra 覆核**。
- `src/scripts/map-rotation.ts` 改為半 3D：2D 底圖平放為地面，桌機俯角 58°、手機 70°；地圖群組繞垂直軸旋轉（±45°，按鈕每步 15°，可左右拖曳），四邊羽化並取樣底圖紙色作背景。三座島各一個直立地標；`LANDMARK_SPRITES` 有圖時以 sprite 顯示，目前全為 `null`，以程式產生的低多邊形墨線模型頂替。區域按鈕依地面投影跟隨。
- `src/scripts/app.ts` 於頁面閒置後自動載入立體地圖（`saveData` 時仍需點按鈕）；失敗時保留原 2D 圖。`global.css` 加 `touch-action:pan-y` 與拖曳游標；`index.astro` 更新初始提示文字。像素比上限改為 1.25（符合需求文件）。
- 地標素材需求見 `docs/11-map-landmark-assets.md`；OpenCode 圖像工具因點數不足三次失敗、無產物，待 Codex `$imagegen` 產製後填入 `LANDMARK_SPRITES`。
- 驗證：`npm run check` 0 errors／warnings／hints；`npm run build` 成功。以既有 4324 preview（base `/Qracon_Orienteering/`）用 headless Chromium 檢視桌機 1400×1000 與手機 390×844 正前方／右轉 30°，地標皆站在島上、手機版地標未被按鈕遮住；連點兩次旋轉為 30°、拖曳與回正正常；重新整理後無 4xx 請求。截圖暫存 `/tmp/opencode/map-*.png`。未做實機 iOS／Android、低階 GPU 或 WebGL 不可用情境測試；未跑測試套件、未 commit／push／部署。

## 2026-11-29 手機優先改版（D-66）

- 使用者決定參加者頁面與工作人員掃碼頁只以手機為主、不考慮電腦；管理後台維持電腦優先。選擇「保留現有結構、只優化手機」，電腦開啟時「提示改用手機」。使用者明確授權本次略過 Astra，未經 Astra 覆核。
- CSS：`global.css`、`game.css`、`worker.css` 中寬度大於 480px 的 `max-width` 媒體查詢（550／700／850／899px）改為無條件規則（保留 ≤460／420／370px 小螢幕規則）；`badge.css` 移除 `min-width:700px`／`60em` 桌機加強規則。所有 `Nvw` 改為 `min(Nvw, N×4.8px)`，手機不變、寬螢幕固定為 480px 時的尺寸。`body.mobile-app`（首頁、`/b/`、`/worker/`）限寬 480px 置中，選單與視窗對齊此欄。`admin.css` 以 `@media(min-width:701px)` 補回桌機頁首等規則，因 `global.css` 為共用。
- 地圖固定使用 `public/maps/mobile.png`（移除 `<picture>` 桌機來源）。
- 新增 `src/components/DesktopNotice.astro`（首頁與 `/b/`）：符合 `(min-width:768px) and (hover:hover) and (pointer:fine)` 時，每個 session 顯示一次手機提示，QR code 只編碼 origin＋pathname（不含 query／hash）。QR 由新檔 `src/scripts/qr-svg.ts` 產生（byte 模式、ECC M、版本 1–10，不新增套件）。
- 驗證：`npm run check` 0 errors；`npm run build` 成功。手機 390×844 的首頁、議程、圖鑑、工作人員頁、徽章頁與改版前截圖逐像素比對完全相同；電腦 1400×900 檢視置中手機欄、提示視窗、圖鑑視窗、工作人員頁、徽章頁；管理後台電腦版維持原桌機版面。QR 以暫存目錄的 jsQR 解碼 8 組字串（版本 1／4／6／8／10、含中文）全數正確，測試套件未加入專案。截圖暫存 `/tmp/opencode/rwd/`。未實機測試，未 commit／push／部署。

## 2026-11-29 登入後角色入口、選單按鈕與旋轉修正（D-67）

- 使用者指示 Claude 暫代 Codex 的後端工作。新增 `GET /api/auth/session`（`server/internal/auth/handler.go` 的 `NewSessionHandler`，於 `router.go` 以 `RequireRoles(attendee, worker, admin)` 包裝）：回傳 `{role}`；拒絕 query string（400）與非 GET（405）。`go build ./...`、`go vet ./...` 通過，`gofmt -l` 無輸出；未新增測試。
- 前端（`app.ts`）：登入後與重新整理時呼叫 session API；worker 顯示「掃碼計分」、admin 再顯示「後台管理」（`index.astro` 選單內兩個預設隱藏的按鈕）。工作人員帳號的個人檔案改為帳號類型與入口，不呼叫 `/api/me`。進入掃碼頁時把同一 token 寫入 `qracon.worker.session`；管理後台原本就共用 `qracon.session`。角色查詢失敗時退回參加者流程。首頁頁尾的工作人員／管理入口文字已移除。
- 探索選單按鈕改為黑底羅盤徽章樣式（內框線、白色羅盤、CSS 繪製的 +／×，展開時反白並旋轉羅盤）；選單寬度 148px。
- 旋轉修正：原本手機上下捲動頁面的開頭會被當成拖曳，地圖因此誤轉幾度（指示出現「左轉 5 度」這類數值）。現在需橫向移動 10px 以上且大於縱向才開始拖曳，放開後對齊 15°。
- 驗證：靜態預覽中，縱向手勢維持「正前方」，橫向拖曳約 70px 後顯示「左轉 15 度」。本機沙盒以新程式重啟 18080 API（原程序 18:26 啟動、為舊程式；設定同 `server/demo/README.md`，記錄於 `/tmp/opencode/qracon-api.log`）：curl 驗證 attendee／worker 角色、query 400、登出後 401；瀏覽器驗證參加者看不到入口、工作人員看到掃碼計分並免重登進入掃碼頁、重新整理後入口仍在。管理員以暫時把沙盒 DEMO-WORKER 角色改成 admin 驗證兩個入口與後台已登入狀態，測完已改回 worker。Postgres／Redis 容器原本就在運作，未停止。未經 Astra 覆核，未 commit／push／部署。

## 2026-11-29 選單配色、移除旋轉控制、地區視窗改版（D-68）

- 探索選單按鈕改為白底（黑色圓形羅盤），展開時整顆轉黑、羅盤反白，讓上方白色選項更突顯。
- 移除 `.map-rotation-controls`（左轉／右轉／回正與視角文字）及其 CSS；`#map-rotation-status` 改為 `sr-only` 狀態區。`.map-stage` 可聚焦，左右方向鍵每次 15°、Home 回正；`map-rotation.ts` 的按鈕狀態更新改為可選。省流量模式下，第一次點按或聚焦地圖才載入立體地圖。
- 地區視窗（`renderRealm`）改版：`--map-portrait` 裁出該島作 172px 橫幅，左下為 REALM 編號與副標，右下為黑底可計分場次；「本區議程」標題列下顯示場次卡片，未公布時只顯示一行旗標提示；底部改為白底外框、帶箭頭的「瀏覽大會完整議程」。舊 `.realm-summary`／`.realm-count`／`.realm-status`／`.realm-agenda` 樣式已移除。
- 驗證：`npm run check` 0 errors、build 成功；390×844 截圖檢視首頁（無控制列）、選單收合／展開、三個地區視窗（`/tmp/opencode/rwd/r4-*.png`）；鍵盤右鍵兩次為「右轉 30 度」，Home 回到「正前方」。未經 Astra，未 commit／push／部署。
- 2026-11-29 追加（使用者要求垂直移動感，選「拖曳時也能上下傾斜」）：橫向拖曳開始後，手指上下移動會暫時改變俯角（往上最多平 16°、往下最多俯 12°；整個地圖高度約對應 48°），放開後與 15° 對齊的旋轉一起在 360ms 內彈回預設俯角。單純上下滑仍是捲動頁面。實作在 `map-rotation.ts` 的 `pitch`／`applyView`；`fitCamera` 以預設俯角計算距離。驗證：從地圖空白處拖曳，往上時地圖壓扁、往下時接近俯視，放開後為「左轉 15 度」並回到預設俯角；純上下手勢維持「正前方」（`/tmp/opencode/rwd/r5-*.png`）。

## 2026-11-29 全螢幕地圖與手勢改版（D-69）

- 版面：`body.map-page`（首頁）高度固定 `100dvh`、不捲動；頁首與標題保留（標題區留白縮小），`.map-shell`／`.map-stage` 以 flex 佔滿其餘高度，移除 `.map-foot`。無 3D 時底圖 `object-fit:contain`，`app.ts` 的 `placeRegionsFlat()` 依 `data-u`／`data-v` 把區域標籤放回島上。
- 手勢（`map-rotation.ts` 改寫互動層）：場景分為 `panGroup`（平移）→`map`（旋轉）；手勢監聽在整個 `.map-stage`（`touch-action:none`），單指拖曳同時改旋轉與俯角且放開後保持，不再對齊 15°；兩指以中點射線投到地面平移，範圍限制在底圖半寬／半高內；滑鼠右鍵、中鍵或 Shift＋拖曳也是平移。拖曳超過 6px 才鎖定指標並抑制放開時的點擊，輕點標籤仍開啟視窗。區域標籤錨點改讀 `data-u`／`data-v`。螢幕閱讀器狀態會唸出旋轉與俯角。
- 驗證（390×844 headless）：頁面 scrollHeight＝視窗高度（844）；滑鼠單指拖曳後為「左轉 15 度，視角俯視 6 度」且放開後保持；合成兩指觸控拖曳後三個標籤位置一起平移；從標籤開始拖曳不會開窗、輕點會開「解構量子」；Home 回到「正前方」。截圖 `/tmp/opencode/rwd/r6-*.png`。真實觸控（含 iOS Safari 雙指）未實機測試。未經 Astra，未 commit／push／部署。

## 2026-11-29 三區議程分區、登入移到選單（D-70）

- `src/data/realm-agenda.json` 依使用者提供的 1116 議程表底色填入：認識量子 8 筆、解構量子 11 筆、連結量子 4 筆（以 `agenda.json` 既有 id 對應）。色塊與區域的對應已由使用者提供的議程底色圖例確認（黑＝年會流程、青綠＝認識量子、深綠＝解構量子、淡紫＝連結量子）。若把規則展示、場外遊戲各算兩項，實驗室參訪四梯算一項，再加上不在 `agenda.json` 的 2 樓咖啡廳攤位、NVIDIA 工作坊、上午合作夥伴專區，三區數量剛好是圖例的 9／9／5，但這只是推論，計分資格仍待議程組（Q-16）。議程表與 `agenda.json` 有差異：表上有合作夥伴專區、2 樓咖啡廳多項攤位、NVIDIA 工作坊，資料檔沒有；規則展示與遊戲體驗的場地也不同。資料檔尚未更新。
- 登入入口：頁首按鈕改為未登入狀態（虛線頭像、「未登入／從探索選單登入」，disabled），登入後才是個人檔案按鈕。探索選單新增「登入」（標題「登入」，與個人檔案共用視窗；`isProfileDialog()`）；任務、公告加 `data-requires-login`，未登入隱藏。登出後回到未登入狀態。
- 驗證（4323 dev＋沙盒 API，390×844）：未登入選單為量子圖鑑／說明／議程／登入，頁首為「未登入」且不可點；從選單登入參加者後視窗關閉，選單為公告／量子圖鑑／說明／任務／議程，頁首為個人檔案；三個地區視窗分別列出 8／11／4 張場次卡片；登出後頁首回到未登入。截圖 `/tmp/opencode/rwd/r7-*.png`。未經 Astra，未 commit／push／部署。
- 2026-11-29 追加：依使用者指示以議程表更新 `src/data/agenda.json`，但不加入暫定項目（合作夥伴專區、NVIDIA 工作坊）和內部空間（工人休息室、器材室）。修改：規則展示兩項都改為多功能會議室（3）、08:00–12:45；場外遊戲：量子圈圈叉叉改到多功能會議室（3）；遊戲體驗專區改為多功能會議室（1）、14:30–16:30。新增 `localOverrides` 欄位記錄依據與排除項。2 樓咖啡廳攤位與 2 樓走廊充電區／用餐區原本就在 `spaces`，未變動。議程視窗實測顯示新場地與時間。
- 2026-11-29 追加：依使用者指示移除 `agenda.json` 的 2 樓咖啡廳五個攤位（`spaces` 剩 2 樓走廊充電區、用餐區），待日後確認；理由寫在 `localOverrides.excluded`。
- 2026-11-29 本機試玩驗證（4323 dev＋18080 沙盒 API，390×844）：從選單以 DEMO-ATTENDEE 登入，個人檔案顯示合成代碼 `QRACON-DEMO-PARTICIPANT-001`；另開分頁以 DEMO-WORKER 登入 `/worker/`：量子漫步第一階段回報「先前已計分」，完成階段 +20，星圖連線第一階段 +10，示範提問 +10；回參加者分頁，任務變為量子漫步「已完成」、星圖連線「進行中」，QXP 10→50、有效活動 0/3→2/3。這次測試在沙盒資料庫留下計分紀錄，未清除。

## 2026-11-29 遠端即時預覽（nas.gonets.top:12019）

- 使用者要求推送到伺服器、之後變更自動同步，本地開發、伺服器即時預覽，不需逐次授權。環境細節（主機、路徑、服務、驗證）記在專案 `ENVIRONMENTS.md`；工具與操作在工作區 `preview/`（`compose.yaml`、`sync.mjs`、`README.md`，不在 repo 內）。
- repo 內為此新增的前端開關（預設行為不變）：`PUBLIC_API_BASE_URL=same-origin` 時，四個前端腳本以 `window.location.origin` 當 API 來源，原本的 https／loopback 檢查照舊；`PUBLIC_DEMO_REMOTE=1` 加上 same-origin 時，允許試玩介面（參加者代碼、示範提問）在非 loopback 網址顯示。`astro.config.mjs` 只在設定 `QRACON_API_PROXY` 時，啟用開發伺服器 `/api` 代理（Origin 改寫為 `QRACON_API_PROXY_ORIGIN`，預設 `http://localhost:4323`）與 `allowedHosts`。後端示範模式的 loopback 限制沒有放寬：伺服器上四個容器共用同一個網路命名空間來滿足它。
- 使用者決定先不加存取保護，日後以管理員帳號覆蓋預設帳號。驗證：check 0 errors、build 成功；伺服器代轉登入與角色 API 正常；SSH 通道瀏覽器登入並看到試玩代碼；同步新增／刪除皆生效。

## 2026-11-29 頁首、個人檔案卡、島嶼點擊（D-71）

- 首頁頁首只剩置中 Logo（`.masthead-centered`）；標題區換成 `.player-area` 的個人檔案卡（沿用 `[data-open-profile]` 與 `syncProfileEntry()`，模板改為卡片：參加者顯示頭像、名稱、等級、`<progress>` 升級進度、QXP、抽獎券）。`<h1>` 保留為 sr-only。
- 區域標籤改為小標籤；`data-island` 定義各島的橢圓點擊範圍（直式底圖座標）。`map-rotation.ts` 新增 `pick()`，把螢幕點換算成底圖座標；`app.ts` 在地圖上點擊時判斷落在哪座島，並觸發該標籤。點海面不會開啟。沒有 3D 時用 letterbox 換算。
- 區域視窗的數字改為本區列出的場次數（認識 8／解構 11／連結 4，「場議程」），移除 `data-count` 與「可計分」字樣。
- 驗證（4323 dev＋沙盒 API，390×844）：頁面不捲動；點三座島分別開啟認識（08）、解構（11）、連結（04），點海面不開啟；登入後卡片顯示「[試玩] 參加者 Q 有效活動 2/3 → S 50 QXP 0 抽獎券」，點擊開個人檔案。自動同步已推上伺服器，qracon.gonets.top 為新版。`preview/sync.mjs` 改為推送失敗後 30 秒自動完整重同步。

## 2026-11-29 實驗室參訪只給登記者、Logo、未登入卡、地圖圖例（D-72）

- `agenda.json` 的四個 `quantum-lab-tour-*` 加上 `audience: registered`、`group: quantum-lab-tour`。`app.ts` 以 `isRegisteredFor()`（目前一律 false，待登記資料與 API）過濾，`countSessions()` 讓同 group 的項目只算一項。目前三區場次為 8／7／4，議程視窗也不列實驗室參訪。
- `.brand-stacked`：QRACON 精確置中（實測中心 195＝視窗寬度一半），副標兩行用絕對定位掛在右側。
- 未登入卡與登入卡同一套格線，進度條和統計格以虛線、「—」佔位。
- 地圖：`.map-topline` 換成 `.map-legend`（三個 `.region` 按鈕，負責開啟視窗與鍵盤操作）；地圖上改為 `.map-pin` 編號圓點，`data-u`／`data-v`／`data-h` 錨在地標頂端，`pointer-events:none`。`map-rotation.ts` 的錨點支援高度 `h`。點島嶼仍由 `data-island` 判定。
- 驗證（4323 dev＋沙盒 API，390×844）：頁面不捲動；點三座島分別開啟「認識量子 08」「解構量子 07」「連結量子 04」；圖例 02 開啟解構量子；區域清單與議程都沒有實驗室參訪。自動同步推上伺服器。
- 2026-11-29 22:08 預覽修正：手機透過 Cloudflare 看到舊 CSS（Vite 開發伺服器的 `/src/*.css` 被快取 4 小時）。伺服器預覽改為靜態建置＋自動重建＋自動重新整理（工作區 `preview/server.mjs`），repo 未變動。公開網址 https://qracon.gonets.top/Qracon_Orienteering/ 已確認是新版。
- 2026-11-29 22:13 Logo 再調整：改成整塊（QRACON＋兩行副標）一起置中（`.brand-stacked` 改 inline-flex，副標加 `margin-right:-.14em` 抵銷字距尾端空白），副標第一行改為「2026 /」。在公開網址實測，文字實際範圍中心 196，視窗中心 195。

## 2026-11-29 量子圖鑑 20 頁＋卡片去標籤（D-73）

- `app.ts`：新增 `ConceptEntry`（`session`、`howToGet`、`progressLabel`）。`concepts` 為 6 類別＋13 個 `session-*`（對應 `agenda.json` 的 id）＋`nfc-collector`（從 `badges` 移過來）。`badges` 剩 11 項（含成就 `nfc-full-set`）。卡片不再輸出 `.catalog-status`／`.catalog-kind-label`；詳情頁依類型顯示「知識類別／議程／會場碎片」，議程頁多一個「對應議程」區塊（標題、時間、地點、講者）。
- 13 頁議程的插畫暫時沿用既有圖集，與議程主題只是大致相符，之後要用 `$imagegen` 重繪。議程頁和碎片頁的取得紀錄（例如參加場次後解鎖）尚無 API，目前只當作參考頁。
- 驗證（390×844）：量子概念 20 張、徽章與成就 11 張，標籤 0 個，所有卡片標題都是單行；「量子雷達」詳情顯示「16:00–16:30・關鍵中心演講廳・黃琮暐」。已自動同步到預覽站。

## 2026-11-29 據點簽到、問答遊戲、共編筆記規格（D-74）

- 使用者表示不知道 G3 降級。查證結果：降級是 11/27 先前的工作階段依開發計畫 §7 崩潰計畫自動套用，沒有使用者確認紀錄。使用者改定新方向（D-74）：不做現場提問；主要議程設為據點，掃 QR 簽到並搭配問答遊戲或共編筆記；參加問答解鎖圖鑑；簽到與問答計分。
- 規格 `docs/12-checkin-quiz-notes.md`：v0.1 SHA-256 `940d96bfa8666f3589f68025404a69f4cbe7d99a0bfdcb1873b1977e1b55350e`；v0.2（納入使用者決定）SHA-256 `6702642c6b9b9e05fc49aed4f8f570a480f03b449a423c3f74c957b386b609ca`。待決：N1 共編技術（建議自建 Yjs＋Go WebSocket，需新增套件）、N2 分數、N3 等級門檻、N4 筆記權限、D2 QR 形式、D3 簽到時段、D8 各場搭配、D10 答題徽章。尚未實作；`00`／`02`／`03` 文件中的 G3 描述待規格定版後一併修正。
- 2026-11-30：議程卡片（單行省略）與議程詳情（關鍵字＋類別清單）顯示講座關鍵字，資料在 `src/data/session-keywords.json`（10 場，依講座關鍵字 PDF，排除 D-55）。規格更新為 v0.3（D-75：每場同時提供共編筆記、個人心得、問答），SHA-256 `036ed91261f771c8028a2fa6df777ad9cbcac2d3b4299e80f52ab8967020bea1`。原 D-22 問答計分：5 題、2 次作答、首答對 2 QXP、重答對 1 QXP、每場上限 10，結束前 5 分鐘至結束後 30 分鐘開放。
- 2026-11-30：規格 v0.4（D-76）SHA-256 `081cb8a1d6bc8f2f1f627dc8658e56051e2b5e57754cd7586105ddd64128ce01`：展示頁＋動態 QR、簽到時段、問答半分、共編與心得計分、各項獨立計分、匯出形式、自架共編。待確認 N2 分數表、N3 等級附加條件、N9 共編字數上限、N10 功能切換、N11 簽到結束點、N12 保存天數、D10 答題徽章。
- 2026-11-30：規格 v0.5，共編筆記字數分數（每 10 字 3 QXP）與時間都不設上限（使用者：100 人搶 2 個獎品，抽獎券多寡影響不大），灌水由工作人員刪除或反向更正處理。
- 2026-11-30：規格 v0.6，共編時間改為每個編輯分鐘計分（當下每分鐘 5、之後每分鐘 3，不設上限；只開頁面不修改不算）。

## 2026-11-30 21 座島嶼地圖改版與前端第一版

- 使用者確認島數為 21：3 座 realm 主島（認識量子｜基礎知識、解構量子｜原理與運作、連結量子｜應用與未來）+17 座活動島（13 場演講、1 座共用實驗室島、Quantum Cat's Playground／量子圈圈叉叉／量子邏輯閘三座遊戲島）+1 座工作坊島。每位參加者最多參加一個實驗室場次；只有登記者看得到實驗室島，這不代表登記系統另有限制登記場次數量。每座島需區分參與與未參與狀態。
- 規格：`docs/13-map-island-overhaul.md`，版本 `map-island-overhaul-v1.5`，SHA-256 `4c09e8378fe971de4e3cef31c926e3c9210d1f1921625b97cd74f125721b14d0`。議程圖片只作活動分組參考，不作場地座標或 realm 歸屬依據。
- 三座主島、13 座依議程排序的演講島、共用實驗室島、三款獨立遊戲島及工作坊島已接入首頁地圖資料。地圖固定採錯落座標；2D 降級與 Three.js 3D 投影共用島位，島圖、狀態和互動按鈕疊在投影錨點上。
- 每座島已有一組素材：2D PNG 在 `public/maps/islands/2d/`，3D 風格透明 WebP 在 `public/maps/islands/3d/`，各 21 張；啟用 Three.js 後切換至 3D 素材，載入失敗或 WebGL 中斷時回復 2D。3D 素材是精靈圖插畫，不是 3D 網格模型；配對總覽 `docs/design/map-concepts/islands-3d-sheet-v1.0.png`。
- 21 座島的 2D PNG 與 3D WebP 共 42 張，均由 `.map-island-art` 共用主站黑墨對比、紙面灰階及硬陰影；參與後恢復低飽和原色，realm 依參與比例漸進著色。編號標籤調成黑白灰，詳情圖底板採主站紙色與粗框。原始島嶼素材與參與判定不變。
- 地圖背景採主網站灰紙與黑墨方向（`public/maps/sea-background.webp`，887 × 1774，92,936 bytes），有干涉弧線與紙紋，沒有新增島形、路線或目標標記；原 `sea.svg` 保留可回復。背景曾在 3D 模式被兩條 CSS 隱藏規則及不透明 WebGL canvas 遮住，已移除隱藏規則並改用透明 canvas，讓 Three.js 海面與 2D 底圖共用同一素材；3D 直式舞台以 `object-fit:cover` 填滿左右，2D 降級維持 `contain`。手機 430 × 932 預覽 `/tmp/qracon-map-background-v16.png` 與遠端預覽 `/tmp/qracon-map-background-remote-v17.png` 顯示紙紋／弧線延伸至黑框內緣，島嶼和編號仍清楚；Astra（gpt-6.2-astra／low）唯讀覆核同意無突兀接縫、風格貼合。`npm run build` 成功，僅既有 Three.js chunk >500 kB 提醒；`git diff --check` 通過，未執行測試。`qracon-preview-sync.service` active，journal 確認 `src/styles/map-world.css` 已同步；遠端瀏覽器 HTTP 200，已確認 `object-fit: cover` 並檢視畫面。只作預覽同步，非正式部署。桌機寬幅、其他旋轉角度、已參與島色差及低效能裝置表現仍未檢查。
- 無權威登記來源時，實驗室島 fail-closed 隱藏；設定仍保留 21 座，目前可見 20 座。無權威參與紀錄時，每座島顯示「紀錄待確認」。realm 詳情提供各自的蒐集效果區塊，但判準及效果內容仍待主辦方確認；沒有推定三區議程對應。
- 手機預覽 `430×932` 截圖 `/tmp/qracon-map-preview-final-v2.png`，三座 realm、13 場演講、三款遊戲、工作坊及狀態圖例皆可見，探索選單未遮住圖例。Astra（gpt-6.2-astra／low）完成此次唯讀前端覆核，未發現阻擋問題；尚未實際操作觸控／鍵盤旋轉或 WebGL 降級模式。
- `npm run build` 成功，只有大型 bundle 提醒；未執行測試、未部署、未 commit／push。原始概念素材表 `docs/design/map-concepts/islands-sheet-v0.1.png`（1536×1024 RGBA，SHA-256 `160f3b268300606e8a209452cd86a886aaaf4b8cafdb7a7042ff156647b679b3`）仍保留為設計來源。
- 2026-11-30：規格 v0.7：工作人員總控台開始／結束各議程（不切換功能，三項同時提供）；簽到到結束後 3 分鐘；共編筆記保存 14 天後由營運者決定。仍待 N3 等級、D10 答題徽章。
- 2026-11-30：**規格定版** `checkin-quiz-notes-v1.0`（D-77），final_spec_sha256 `4e48022fb5af5da673ffe40f1985e1d010a44ffaffbd876824135b03bd5afb45`。等級 Q 0／S 200／SS 600／SSS 1200；QXP 與時段依議程表時間；總控台只切換展示頁畫面；4 枚答題徽章依問答重新啟用。外部批評未進行（未授權呼叫外部批評者）。
- 2026-11-30：展示頁**版面預覽**（未接後端）：`src/pages/display/index.astro`、`src/scripts/display.ts`、`src/styles/display.css`。16:9 左右分欄：左為 Logo、時間地點、議程名稱、講者、簡介、關鍵字；右為狀態、三項功能、示範 QR（每 30 秒更換＋倒數條）、掃描提示；結束畫面顯示補簽期限（結束後 3 分鐘）、共編與心得到 17:00、問答到結束後 30 分鐘。底部「預覽版」工具列可切換議程與開始／結束畫面。網址 `/display/?s=<agenda id>&state=end`。之後接後端時，改成需要工作人員登入、代碼由 API 提供。
- 2026-11-30 02:13 展示頁改版（使用者：右邊只要 QR；左邊照官網議程資訊；裝飾用官網整體風格與那隻貓）：左側依官網 `SessionContent` 結構（類型＋狀態戳記、標題、日期／時間＋時長／場地、講者、摘要、4px 圓角關鍵字框），頂部使用官網字標；背景用官網 hero 的雙縫干涉圓環與條紋曲線；右側只有 QR，薛丁格的貓從右上方落在卡片上緣（不壓到 QR 格子）。素材從 `QRACON_2026/Website/main/src/assets/brand/` 轉成 webp，放在 `public/brand/`。`session-keywords.json` 補上官網的開場對談關鍵字（無類別）。提醒：官網 main 的 13:45／14:30 關鍵中心場次順序（量子之旅、從遊戲認識量子）和 1116 議程表、本專案 `agenda.json` 相反，待確認。
- 2026-11-30 02:31 `/display/` 改為工作人員總控台：依時段×議程廳（國際會議廳、關鍵中心演講廳）列出 13 場主要議程，每場有「開幕」「閉幕」按鈕，進入 `?s=<id>`（開幕）或 `?s=<id>&state=end`（閉幕）全螢幕畫面，按 Esc 回總控台；預覽工具列已移除。修正 `hidden` 被 `display:grid` 覆蓋的問題。注意：同時段有另一個 Codex 工作階段正在修改 `map-rotation.ts`、`app.ts`、`index.astro`、`global.css`（地圖改版，`npm run check` 目前在 `map-rotation.ts` 有 4 個型別錯誤，非本工作階段造成），本工作階段未碰觸這些檔案；自動同步也會把它做到一半的修改推上預覽站。
- 2026-11-30 02:35 總控台「開幕」按鈕改為「即將開始」，開始畫面的狀態戳記也由「進行中」改為「即將開始」。

## 2026-11-30 指南針選單（D-78）

- 新增 `src/scripts/dock.ts`（監看 `#dock-items` 的 `hidden`，把可見項目排在四分之一圓弧上；最小半徑 150px，間距 80px，以視窗寬度減 70、高度的 60% 為上限）與 `src/styles/dock.css`（68px 圓形指南針，展開時反黑、指針轉 225°；52px 圓形項目，`dock-fly-out` 依序飛出、`dock-fly-in` 收回，配合 app.ts 的 `is-closing` 與 240ms 關閉時限；背景加紙色光暈）。`index.astro` 只加 `dock.css`／`dock.ts` 引用，並把選單按鈕改為只有指南針（`aria-label="探索選單"`）。`app.ts` 未修改。
- 驗證（預覽站 390×844）：未登入時弧上依序為登入、議程、說明、量子圖鑑；參加者登入後為議程、任務、說明、量子圖鑑、公告；點議程會開啟視窗，選單收回。注意：首頁地圖已是另一個 Codex 工作階段做到一半的多島版本，`map-rotation.ts` 仍有 4 個型別錯誤，非本工作階段造成。

## 2026-11-30 大地圖 3D（D-79，地圖規格 v2.0）

- 由 Claude 接手地圖檔案：`src/data/map-islands.ts`（固定種子配置，演講島依區域圍繞大島）、`src/scripts/map-rotation.ts`（重寫為環繞相機、海面鋪排、霧化、透視看板、手勢與縮放），新增 `src/styles/map-world.css`；`index.astro` 只加樣式引用並更新地圖說明文字。`app.ts` 未修改（沿用 `createMapRotation` 介面與 2D 降級）。`npm run check` 0 errors（原 Codex 做到一半的 4 個型別錯誤隨重寫消失）。
- 驗證與限制見 `docs/13-map-island-overhaul.md` v2.0。Codex 工作階段先前也在改這些檔案，請協調由誰接續，避免互相覆蓋。
- 2026-11-30 03:45 地圖 v2.1：12×18 世界、4×6 網格三帶狀區均勻分布、島嶼放大、海面依原比例鋪排、霧化隨鏡頭距離調整、徽章 56px 以下隱藏。詳見 `docs/13-map-island-overhaul.md`。
- 2026-11-30 03:55 地圖 v2.2：灰黑→參與後上色、大島依所屬場次比例逐漸上色（`map-color.ts`、`map-world.css`），狀態徽章改以顏色表示，`?preview-participation` 可預覽。當時海面底圖改為灰階、3D 霧色仍為 `#cde1db`；04:02 地圖背景 v1.3 已統一舞台、清除色與霧色為 `#d4d4d4`。
- 2026-11-30 04:15 議程面板重做（`src/scripts/agenda-view.ts`、`src/styles/agenda.css`）：比照官網完整度——日期／地點／規模摘要、時段跳轉（含場外活動）、場地與類型篩選、收藏（localStorage `qracon2026:orienteering:saved`，只看收藏）、休息時段開關、時長、當日進行中／即將開始／已結束、關鍵字、備註；詳情含日期／時間／時長／場地／講者／摘要／關鍵字分類／同時段其他場次／收藏／官網連結。修正跑版：舊議程卡關鍵字 nowrap 撐破卡片（寬 496px 超出畫面）、說明頁步驟編號斷行、圖鑑分頁按鈕與卡片標題斷行（`src/styles/mobile-text.css`）。`app.ts` 只把 renderAgenda／renderAgendaDetail 改為呼叫新模組。前端依使用者授權略過 Astra 審查。
- 2026-11-30 14:45 議程資料與官網 Website/main（commit 0168492）逐欄比對：13 場主議程時間、講者、場地、摘要、備註完全一致（含關鍵中心 13:45 從遊戲認識量子、14:30 量子之旅，先前「順序相反」的待確認項作廢）。場外活動 4 筆 7 欄原本依 11/29 議程表圖片的本地覆寫，經使用者確認官網＝議程表，改回官網值（圈圈叉叉規則展示 08:00–12:15 多功能（1）、邏輯閘規則展示至 12:15、圈圈叉叉場外遊戲多功能（1）、遊戲體驗專區 14:15–14:30 多功能（2））。素材檢查：本機與預覽站沒有比 03:05（3D 島）與 04:02（灰色海面）更新的檔案；2D／3D 兩組 21 張一致，海面平均灰 211 與 3D 霧色 0xd4d4d4 已一致。
- 2026-11-30 14:46 地圖 v2.3：未參與島嶼變暗＋半透明（方案 1），已參與恢復原色；見 docs/13 v2.3。
- 2026-11-30 14:52 羅盤選單修正（dock.css）：global.css 舊版 dock 的 grid 三欄與 flex 靠左樣式蓋過，羅盤與選項圖示偏左，改為單欄置中（量測偏移 0,0）；羅盤改離地圖外框右、下各 15px（right/bottom 30px），不再壓到邊線。
- 2026-11-30 15:00 島嶼面板補完整：議程島與遊戲島直接顯示完整議程詳情（agenda-view 的 agendaDetailHtml，含類型、日期、時間時長、場地、講者、參與紀錄、摘要、關鍵字分類、備註、同時段場次、相關場次、收藏、官網），取代原本未套樣式、標籤與內容錯位的 dl；大島面板新增所屬議程卡片清單（realm-agenda.json）；場外活動不顯示空的講者／摘要與同時段清單；開啟面板時捲回頂端。
- 2026-11-30 15:07 島嶼／議程詳情重排：資訊清單改為左欄標籤、一列一項（時間＝12/13（日）＋時段＋時長標籤、場地、講者），不再讓時間單獨占半欄；參與紀錄改為 participation-card（狀態標籤：已參與實心青綠、尚未參與實線、紀錄待確認虛線），議程島列出簽到／問答／共編筆記／個人心得四項與 QXP（依 docs/12 v1.0，API 未接前顯示尚未開放），大島與其他島附簡短說明。
- 2026-11-30 15:16 參與紀錄改為印章式：標題＋狀態標籤，議程島下方三枚印章（問答、共編筆記、個人心得；完成後實心青綠並微傾斜），移除簽到項目、QXP 數值與所有說明文字（使用者：簽到不公開、少說明）。

## 2026-11-30 演講簽到

- 依 docs/12 v1.0（SHA-256 `4e48022fb5af5da673ffe40f1985e1d010a44ffaffbd876824135b03bd5afb45`，基底 `4881e6e`）完成 13 場演講簽到。工作人員總控可切換投影、查看人數，參加者掃描輪替簽章 QR Code 後登入，送出後每場每人寫入一筆足跡及 5 QXP，地圖依個人足跡上色。實驗室、工作坊、遊戲及其他議程互動留待後續。
- Astra 唯讀覆核提出錯誤訊息、登入後重試、投影資料一致性三項，皆已處理。資安檢查涵蓋角色與持有者權限、簽章與有效時間、資料庫交易及重複送出、結算截止，未輸出金鑰或存放真實活動資料。Go vet、govulncheck 與 npm 正式依賴稽核通過，未執行獨立 SAST／秘密掃描工具。
- 本機隔離資料庫與 Chromium 驗證投影、匿名掃碼登入、一次 5 QXP、重掃、工作人員唯讀檢視、自己的地圖足跡及截止。投影截圖由 jsQR 成功解碼。既有預覽自動同步，已登入預覽驗證 13 場與開放前不顯示 QR Code。未在預覽送出簽到或更改時段，未正式部署。

## 2026-11-30 心得頁與 PDF 背景交接

- 使用者要求用官網風格生成心得頁背景。Codex 已從官網 `HeroField.astro` 與色票取用黑墨、淺灰紙、雙波源干涉與讀值曲線作視覺參考，以 ImageGen 生成無字底圖。網頁資產 `public/brand/reflection-paper.webp`，Go PDF 內嵌來源 `server/internal/checkins/assets/reflection-paper.jpg`，皆為 1086 × 1536（近 A4）。
- 交付 Claude 接續心得介面與 PDF。封面可用完整背景，文字集中於上半部。長文頁維持正文清晰，可只保留底部干涉紋或降低底圖對比。標題、活動年份、參加者名稱、場次、講者、關鍵字及本人心得由版面程式加入，保留可選取的文字。Markdown 保持文字輸出。
- 已用 Claude CLI 從既有心得工作階段分支取得唯讀交接。對方回報 migration 013、心得讀寫／計分與 Markdown 已有程式，填寫介面與 PDF 預覽／匯出尚未接通；由 Claude 接續前後端整合。資產檔已解碼確認，完整 PDF 仍待整合驗收。

### 心得封面視覺修訂

- 使用者指定 QRACON 官方標誌與薛丁格貓當主視覺，干涉紋降為角落細節。原 WebP 與 JPEG 路徑沿用。封面圖片包含官方標誌與貓，封面文字版面請保留品牌圖樣，正文頁維持淺灰底與可選取文字。

## 2026-11-30 關鍵字分類色與圖鑑試玩

- 依使用者色表，六類使用低彩度綠、藍、黃、橘、粉、紫，延續黑墨灰紙。議程、詳情、投影與圖鑑共用色票，46 個議程關鍵字皆有分類。前端由 Claude CLI 修改，Codex 補齊開場關鍵字對照並修正重整時角色驗證與圖鑑載入的時序。
- 預覽版以 `DEMO-ATTENDEE` 成功登入的分頁工作階段顯示前三類已解鎖，另外三類未解鎖。展示標記不寫入資料庫。預覽 Chromium 行動尺寸已驗證訪客、試玩登入、三類實線對三類虛線、詳情與重新整理。已自動同步預覽站。

## 2026-12-01 冒險者頭像

- 內建 ImageGen 分別生成六款貓咪。共用提示以原 QRACON 貓作黑白手繪墨線的風格參考，臉與胸口的正方形取景，小尺寸可辨識，透明底、無文字與配件。六款依原頭像 ID 順序為燕尾服貓、波斯貓、暹羅貓、摺耳虎斑、三花貓、緬因貓。
- 256 × 256 透明 WebP 位於 `public/avatars/`，依既有 ID 載入，沿用原背景與選擇狀態。手機尺寸已於預覽站確認六款載入與顯示，Astro 型別檢查與建置通過。

### 2026-12-01 頭像修訂

- 六款以原始 QRACON 貓圖為 ImageGen 編輯參考，延續黑白手繪線條、尖耳、眼部花紋及捲尾。量子偵察貓配雙筒望遠鏡、星海領航貓配太空帽、軌道探索貓配飛行圍巾、羅盤守望貓配羅盤、群島守護貓配巡守帽、星雲觀測貓配小型天文望遠鏡。
- 沿用既有六個頭像 ID、256 × 256 透明 WebP 和介面背景色。已同步預覽，Chromium 行動尺寸驗證六張皆可載入、各自保有原背景主題，且回應檔案與本機逐位元組一致。

## 2026-12-01 量子入門與圖鑑版型

- 量子入門共 20 張卡片，包含四篇導讀和 16 個主題，補入「16｜量子錯誤更正」。每張有獨立的 ImageGen 插畫，WebP 位於 `public/catalog/quantum-guide/`。篇章可直接開啟收錄主題。
- 量子入門、量子概念、徽章與成就共用卡框、插畫區、摘要、詳情版型和響應式欄數。六類色票、已取得與未取得的狀態樣式沿用現有行為。
- 預覽 Chromium 於 390 與 1280 像素驗證分頁欄數、20 張圖載入解碼、篇章與主題往返、概念詳情及未取得成就詳情。Astro 型別檢查與建置通過。

### 圖鑑介面與量子入門排序修訂

- 三個分頁改用同一組卡片、詳情與返回操作。統一外框，概念分類淡色留在插畫區，徽章及成就用取得標籤表示狀態。碎片蒐集狀態移入相關卡片詳情。
- 量子入門依最新要求顯示 19 張。四張篇章卡先列，後接 15 張海報卡，皆只顯示標題。第 16 張量子錯誤更正插畫仍在素材目錄。
