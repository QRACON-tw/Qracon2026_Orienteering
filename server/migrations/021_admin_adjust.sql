-- Admin corrections from 參加者總表: QXP changes are ledger entries (with reason and actor), never overwrites.
INSERT INTO scoring_rules (id, label, points, category)
VALUES ('admin_adjust', '後台調整', 0, 'physical')
ON CONFLICT (id) DO NOTHING;
