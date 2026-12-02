# 冒險地圖 3D 地標素材需求

- 文件版本：`map-landmark-assets-v1`
- 狀態：待產製（素材尚未生成；目前地圖使用程式產生的低多邊形墨線地標頂替）
- 產製方式：使用者指定由 Codex `$imagegen` 生成。2026-11-29 本工作階段曾以 OpenCode 圖像工具嘗試生成三張，皆因 OpenCode Models 點數不足失敗，沒有任何產物。
- 範圍說明：本文件記錄既有半 3D 地標需求；2026-11-30 的 21 座 2D 島嶼改版草稿另見 `docs/13-map-island-overhaul.md`，兩者素材用途不同。
- 使用位置：`src/scripts/map-rotation.ts` 的半 3D 地圖（Three.js），每座島各一個直立地標，以永遠面向鏡頭的 sprite 顯示。

## 背景

依 D-28／D-30，地圖頁以 2D 手繪群島底圖搭配少量 3D 地標與可旋轉視角。底圖平放成地面並以約 58°（桌機）／70°（手機）俯角觀看；玩家左右旋轉時，直立地標與地面之間會產生視差，形成半 3D 效果。地標只是視覺元素，不代表任務、計分或議程資料。

## 共同風格規格

- 參考圖：`public/maps/desktop.png`、`public/maps/mobile.png`，生成時務必附上作為風格參考。
- 黑色墨水鋼筆版畫風：細緻交叉排線與點描，純黑白單色，不上色、不用灰色水彩暈染。
- 視角：與底圖相同的略為俯視三分之四角度。
- 構圖：單一物件置中、完整入鏡，直式構圖，物件約佔畫面高度 75–80%，四周保留空白。底部有一小塊岩石底座，底座最低點靠近畫面下緣（程式以底部中央約 4% 高度處作為站立點）。
- 背景：**透明 PNG**。若生成工具無法輸出透明背景，改用完全平整的純白 `#FFFFFF` 背景，由後製去背；不得有紙張紋理、地面陰影、水面、其他物件或文字。
- 尺寸：長邊至少 1024 px；最終檔案經壓縮後單張建議 ≤ 300 KB（RGBA PNG 或 WebP）。

## 三座地標

| 檔案 | 區域 | 主題 | 內容描述 |
| --- | --- | --- | --- |
| `public/landmarks/realm-1.png` | 01 認識量子｜基礎知識 | 知識的燈塔 | 由風化石塊堆疊的細高信標塔（小燈塔），塔頂是一顆光滑球體，外圍環繞一圈細的傾斜軌道環，像原子模型。 |
| `public/landmarks/realm-2.png` | 02 解構量子｜原理與運作 | 雙狹縫碑 | 古老直立石碑牆，中間切出兩道細長垂直狹縫（雙狹縫），頂部有橫梁；狹縫一側有幾道同心波紋弧線以細墨線浮在空中。 |
| `public/landmarks/realm-3.png` | 03 連結量子｜應用與未來 | 糾纏天線塔 | 木材與鐵件組成的細高格子天線塔，頂端平台上兩顆小球以一條細線迴圈相連（糾纏對），象徵未來的通訊與連結。 |

### 參考提示詞（可直接給 `$imagegen`）

共同結尾（附在每段後面）：

> Drawn in the exact same style as the reference map: black ink pen-and-ink engraving, fine cross-hatching and stippling, monochrome black on white, no color, no gray wash. Viewed from a slightly elevated three-quarter angle matching the reference map. The object is centered, fully visible, vertical composition, occupying about 80% of the image height, with generous empty margin, standing on a small rocky base near the bottom edge. Transparent background (or perfectly plain flat pure white #FFFFFF if transparency is unavailable), no paper texture, no ground shadow, no water, no other objects, no text.

1. realm-1：`A single standalone landmark object for a hand-drawn fantasy island map: a tall slender stone beacon tower (like a small lighthouse made of stacked weathered stones) standing on a small rocky base, topped with a polished sphere encircled by one thin tilted orbit ring like an atom model.`
2. realm-2：`A single standalone landmark object for a hand-drawn fantasy island map: an ancient upright stone monolith wall with two narrow vertical slits cut through it (a double-slit monument) and a stone lintel on top, standing on a small rocky base, with a few concentric engraved wave arcs emerging from the slits on one side drawn as thin ink lines floating in the air.`
3. realm-3：`A single standalone landmark object for a hand-drawn fantasy island map: a tall slender lattice antenna tower made of wood and iron struts standing on a small rocky base, with two small spheres on a platform at its top linked to each other by a thin looping thread (an entangled pair), suggesting future communication and connection.`

## 交付與接入步驟

1. 產物存入 `public/landmarks/`，檔名如上表；若為白底，先去背成透明 PNG（邊緣保留墨線，不留白邊光暈）。
2. 編輯 `src/scripts/map-rotation.ts` 的 `LANDMARK_SPRITES`，把對應的 `null` 改成 `'landmarks/realm-N.png'`（相對網站 base 路徑）。未填或載入失敗時會自動退回程式產生的地標。
3. 如有需要，調整同檔 `LANDMARK_LAYOUT` 的 `height`（世界單位，底圖高度為 2）與 `u`／`v` 站立點（底圖影像座標 0–1），避免地標被島嶼按鈕遮住。
4. 執行 `npm run check`、`npm run build`，以手機（390×844）實際檢視正前方及旋轉 30° 的畫面，確認地標站在島上、無白邊、不被區域按鈕遮住。依 D-66 參加者頁面只以手機為主，地圖固定使用 `mobile.png`，`LANDMARK_LAYOUT.mobile` 才是實際使用的座標。

## 驗收

- 三張素材風格與底圖一致（墨線、排線、黑白），無文字、無多餘物件、背景乾淨透明。
- 地標底部站在對應島嶼的陸地上，旋轉時保持直立並面向鏡頭。
- 地圖頁首次載入的額外傳輸量（三張合計）建議 ≤ 900 KB。
- 素材不影響任務、計分、議程或圖鑑資料。
