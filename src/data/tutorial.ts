// One source for the game tutorial: the illustrated page (/tutorial/), the in-game 說明 panel and the tour
// copy all read from here, so a rule change is made once.
export type Step = { n: string; title: string; body: string; img?: string[] };

// `img` names files in public/tutorial/ (real screenshots of the game).
export const essentials: Step[] = [
  { n: '01', title: '用名牌登入', body: '拿出名牌，用手機感應名牌（或掃名牌上的 QR Code），會自動打開大地遊戲並登入。第一次進來先取一個暱稱，之後別人看到的就是這個暱稱。', img: ['nickname'] },
  { n: '02', title: '跟著議程，點亮地圖', body: '今天的重點是議程。每參與一場（簽到、共編、問答、心得），地圖上對應的小島就會亮起來；小島分屬認識量子、解構量子、連結量子三個大島，亮得越多，大島的顏色就恢復越多。點島嶼可以看議程和你的參與紀錄；單指拖曳轉動地圖，兩指開合縮放。', img: ['map', 'island'] },
  { n: '03', title: '小島對議程、大島對議程軌', body: '地圖上的每一座小島，就是議程表上的一場議程或一項活動：一場演講是一座小島，點進去就是那場議程的時間、場地和講者。大島則是議程軌：三座大島對應三條議程軌，認識量子（基礎知識與遊戲規則）、解構量子（原理與運作）、連結量子（應用與未來）。每座大島收著屬於它的小島，在議程表看到的場次，都能在對應的大島找到。', img: ['map', 'island'] },
  { n: '04', title: '認識右下角的輪盤', body: '右下角的羅盤是「探索選單」。點一下，功能會沿著圓弧展開：議程、任務、說明、量子圖鑑、公告，還有「掃描簽到」。圓弧一次只放得下四個，用手指沿著圓弧撥動（或滑動滾輪）就能把輪盤轉到想要的功能。', img: ['dock', 'dock-turned'] },
  { n: '05', title: '走進會場，掃螢幕簽到', body: '進到會場後，打開輪盤，轉到「掃描簽到」並點下去，對準議程現場螢幕上的 QR Code，簽到成功得 5 QXP。QR 每 30 秒會更新，用截圖或轉傳是無效的；議程開始前 3 分鐘到結束後 3 分鐘內都可以簽到。', img: ['display', 'scan', 'checkin'] },
  { n: '06', title: '開啟通知', body: '點左上角的個人檔案，往下滑到最下方的「通知」，按「開啟推播通知」。這樣工作坊候補遞補、活動提醒和大會公告，就算遊戲關著也會出現在手機上。', img: ['notify'] },
];

export const advanced: Step[] = [
  { n: '07', title: '問答、心得與共筆', body: '開場時可以和現場的人一起共編筆記。議程結束時，閉幕畫面會開放問答，答對可得 QXP（每場有上限）。寫下學習心得會依字數分級給分，最高 10 QXP，心得可以在個人檔案匯出 PDF 或 MD。', img: ['quiz'] },
  { n: '08', title: '掃海報 QR', body: '會場的海報旁有 QR Code，用輪盤的「掃描簽到」或手機相機掃描，每一張第一次得 10 QXP，重複掃描不再計分。海報展在學人會館二樓走廊。' },
  { n: '09', title: '找會場碎片', body: '會場藏著 13 枚碎片，每一枚是一張貼在現場的 QR Code，用「掃描簽到」或手機相機掃描，每一枚第一次得 5 QXP。集到 11 枚取得「會場尋寶者」徽章，集齊 13 枚再解鎖「碎片全收集」成就。' },
  { n: '10', title: '遊戲、實驗室與工作坊', body: '多功能會議室 (1) 有量子圈圈叉叉與量子邏輯閘，多功能會議室 (3) 有遊戲體驗專區；量子實驗室參訪當天在遊戲內報名，每人限一場；NVIDIA 量子電腦工作坊 15:15 在多功能會議室 (2)，額滿後可候補。' },
  { n: '11', title: 'QXP、等級與抽獎券', body: '累積的 QXP 會讓你升級（Q、S、SS、SSS），每 50 QXP 換一張抽獎券，達到等級還會額外加送。計分到 12/13 17:00 截止。', img: ['profile'] },
];

export const notifyIos: string[] = [
  '用 Safari 打開大地遊戲（不是 LINE 或其他 App 內建的瀏覽器）。',
  '點畫面下方的「分享」按鈕，選「加入主畫面」，再按「新增」。',
  '回到手機主畫面，點剛剛新增的 QRACON 圖示打開遊戲，並登入。',
  '點左上角個人檔案，往下滑到「通知」，按「開啟推播通知」。',
  '跳出詢問時選「允許」。看到「✓ 已開啟」就完成了。',
];

export const notifyAndroid: string[] = [
  '用 Chrome 打開大地遊戲並登入（不要用 LINE 內建的瀏覽器）。',
  '點左上角個人檔案，往下滑到「通知」，按「開啟推播通知」。',
  '跳出詢問時選「允許」。看到「✓ 已開啟」就完成了。',
  '如果不小心按了「不允許」：Chrome 網址列左邊的圖示 → 權限 → 通知 → 允許，再重新整理。',
];

// Steps of the in-game tour: `target` is a CSS selector on the map page ('' = centred card). Agenda first, islands second:
// the sessions are the point of the day and the islands light up as people take part in them.
export const tourSteps: { target: string; title: string; body: string }[] = [
  { target: '.player-area', title: '這是你的個人檔案', body: '點這裡看你的 QXP、等級、抽獎券和學習心得，最下面還有「通知」開關。' },
  { target: '.map-stage', title: '議程是主角，小島跟著亮起來', body: '今天的重點是現場的議程與活動。到議程現場簽到、一起共編筆記、回答問答、寫下心得，地圖上對應的小島就會被點亮。' },
  { target: '.map-legend', title: '三個大島是三大主題', body: '認識量子、解構量子、連結量子是議程的三大主題，每座大島底下收著該主題的小島與議程。點大島可以看底下所有議程，直接進行問答、共編與心得；小島亮得越多，大島的顏色就恢復越多。' },
  { target: '.map-stage', title: '點小島，看議程與你的紀錄', body: '點任何一座小島，可以看這場議程的資訊和你的參與紀錄。單指拖曳轉動地圖，兩指開合縮放。' },
  { target: '.dock-toggle', title: '右下角的輪盤', body: '點一下展開，功能沿著圓弧排開，用手指沿弧線撥動就能轉到想要的：\n・掃描簽到：到議程現場後對準螢幕上的 QR 簽到，得 5 QXP\n・議程：全部議程、時間與地點\n・任務：每場議程與遊戲可以做的事和完成狀態\n・說明：玩法教學，可以重新看導覽\n・量子圖鑑：掃海報解鎖的量子知識\n・公告：大會的即時消息' },
  { target: '.map-stage', title: '會場藏了彩蛋，去找找看', body: '除了議程，會場裡還藏著 13 枚神祕碎片，每一枚都是一張 QR Code。找到後用輪盤的「掃描簽到」或手機相機掃描，每枚都有 QXP，集到 11 枚有專屬徽章，集齊 13 枚還有隱藏成就。位置不告訴你，慢慢逛、慢慢找。' },
  { target: '', title: '最後一步：開啟通知', body: '工作坊候補遞補、活動提醒和大會公告都靠通知。按下面的按鈕，會直接幫你開啟（手機跳出視窗時請選「允許」）。iPhone 要先把遊戲加到主畫面，按了會有圖文步驟。\n\n如果不知道大地遊戲要怎麼參與，隨時可以到輪盤的「說明」查看，也能在那裡重新開始這個導覽。' },
];
