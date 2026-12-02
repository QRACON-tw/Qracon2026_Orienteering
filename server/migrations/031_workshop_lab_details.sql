-- Official workshop / lab tour details (2026-12-02).
UPDATE signup_events SET title='量子電腦工作坊（NVIDIA）', starts_at='2026-12-13T15:15:00+08:00', ends_at='2026-12-13T16:15:00+08:00',
    place='學人會館 多功能會議室 (2)', capacity=50,
    note=E'今年 QRACON 邀請到 NVIDIA 講者蒞臨年會，說明量子處理器如何與 AI 超級運算設施整合，邁向容錯並落地應用；接著在 Google Colab 上使用 GPU 實作 CUDA-Q 量子機器學習案例。\n\n參與者需具備：\n・基礎量子計算知識\n・Google 帳號（登入 Colab 雲端開發環境）\n・筆電（滑鼠與充電器等配件請自行準備）'
WHERE id='nvidia-workshop';
UPDATE signup_events SET place='QC-Fab 和 QC-Test', capacity=20,
    note='與中央研究院合作，實地參訪國內首座量子晶片製程研發平台（QC-Fab）與量子計算測試平台（QC-Test），近距離見證超導量子元件的製造及整合運作。全程不拍照，參訪前需簽署保密同意書。'
WHERE grp='quantum-lab-tour';
