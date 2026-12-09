-- 量子邏輯閘島改由 qgate 服務（QRACON-tw/Qracon2026_QuantumGate）計分：每關第一次過關依關卡分數、
-- 第一次過任一關另加 5，整島上限 55。點數寫在 score_events，這裡的 points 只是規則的預設值。
-- 舊規則 game_logic_gates 保留，既有分數不動。
INSERT INTO scoring_rules (id, label, points, category)
VALUES ('game_quantum_gate', '量子邏輯閘', 5, 'physical')
ON CONFLICT (id) DO NOTHING;
