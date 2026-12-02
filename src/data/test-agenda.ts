// Preview-only agenda entry for the database station `test-island`. Empty unless PUBLIC_DEMO_MODE=1,
// so production builds never show it on the map, in island details or on the display console.
export const testAgendaEntries = import.meta.env.PUBLIC_DEMO_MODE === '1'
  ? [{
    id: 'test-island', from: '08:00', to: '17:00', title: '測試小島', type: '演講', speaker: 'QRACON 測試',
    place: '測試廳',
    abstract: '預覽用測試議程：簽到不設關閉時間，提供共編筆記、問答遊戲與學習心得，用於功能測試。',
    note: '', kind: 'session', hasDetails: true,
  }]
  : [];
