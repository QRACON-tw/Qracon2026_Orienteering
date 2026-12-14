-- Link announcement notifications to their announcement so an unpublished announcement disappears from the
-- in-site notification list too (it was already skipped for push).
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS announcement_id text REFERENCES announcements(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_notifications_announcement ON notifications (announcement_id) WHERE announcement_id IS NOT NULL;

UPDATE notifications n SET announcement_id = a.id
FROM announcements a
WHERE n.kind = 'announcement' AND n.announcement_id IS NULL AND a.pushed_at IS NOT NULL
  AND abs(extract(epoch FROM (n.created_at - a.pushed_at))) < 10
  AND n.title = CASE WHEN char_length('大會公告：' || a.title) > 40 THEN left('大會公告：' || a.title, 40) || '…' ELSE '大會公告：' || a.title END;
