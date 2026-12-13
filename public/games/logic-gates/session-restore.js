/* 量子邏輯閘頁面載入前，先把大地遊戲保存的會眾登入還原到 sessionStorage。
 * 從手機相機或外部連結（新分頁）打開卡片連結時 sessionStorage 是空的，遊戲就會誤判「未登入」。
 * 保存格式與 src/scripts/checkin-api.ts 一致：localStorage 'qracon.attendee.session' = {token, at}，12 小時內有效。
 * 這個檔案不屬於 QuantumGate 匯出內容，匯出時不會被覆蓋。 */
(function () {
  try {
    if ((sessionStorage.getItem('qracon.session') || '').trim()) return;
    var saved = JSON.parse(localStorage.getItem('qracon.attendee.session') || 'null');
    if (saved && saved.token && typeof saved.at === 'number' && Date.now() - saved.at < 12 * 60 * 60 * 1000) {
      sessionStorage.setItem('qracon.session', saved.token);
    }
  } catch (e) { /* storage 不可用時維持原行為 */ }
})();
