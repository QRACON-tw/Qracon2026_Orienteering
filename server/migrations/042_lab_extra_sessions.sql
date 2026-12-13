-- Extra lab-tour sessions (2026-12-13): two parallel copies of tours 1 and 2 open to everyone, and two private
-- sessions that only the 38-person student group (order STUDENT-GROUP-38) can see and join.
ALTER TABLE signup_events ADD COLUMN IF NOT EXISTS private_order text NOT NULL DEFAULT '';

INSERT INTO signup_events(id, kind, grp, title, starts_at, ends_at, place, capacity, opens_at, closes_at, note, position, waitlist_capacity, private_order)
SELECT v.id, 'lab', t.grp, v.title, t.starts_at + v.shift, t.ends_at + v.shift, t.place, v.capacity, t.opens_at, t.closes_at,
       v.note || t.note, v.position, 0, v.private_order
FROM (VALUES
  ('quantum-lab-tour-5', '量子實驗室參訪 5', 'quantum-lab-tour-1', interval '0', 20, '加開場，與第 1 梯同時段。' || E'\n\n', 5, ''),
  ('quantum-lab-tour-6', '量子實驗室參訪 6', 'quantum-lab-tour-2', interval '0', 20, '加開場，與第 2 梯同時段。' || E'\n\n', 6, ''),
  ('quantum-lab-tour-7', '量子實驗室參訪 7（學員包場）', 'quantum-lab-tour-3', interval '0', 19, '學員包場，不開放其他人報名。' || E'\n\n', 7, 'STUDENT-GROUP-38'),
  ('quantum-lab-tour-8', '量子實驗室參訪 8（學員包場）', 'quantum-lab-tour-4', interval '0', 19, '學員包場，不開放其他人報名。' || E'\n\n', 8, 'STUDENT-GROUP-38')
) AS v(id, title, src, shift, capacity, note, position, private_order)
JOIN signup_events t ON t.id = v.src
ON CONFLICT (id) DO NOTHING;
