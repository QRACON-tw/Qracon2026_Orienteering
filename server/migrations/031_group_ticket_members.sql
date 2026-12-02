-- Preserve each existing attendee and create the missing individual group members.
WITH members AS (
    SELECT u.id AS original_id, k.kktix_id || '-member-' || lpad(n::text, 2, '0') AS member_id,
           u.display_name, k.ticket_type, k.email, k.order_no
    FROM kktix_tickets k JOIN users u ON u.id = k.user_id
    CROSS JOIN LATERAL generate_series(2, CASE
        WHEN k.ticket_type ~ '3\s*人|三人' THEN 3
        WHEN k.ticket_type ~ '2\s*人|兩人|雙人' THEN 2
        ELSE 1 END) AS n
    WHERE u.status = 'active' AND u.role = 'attendee'
      AND k.user_id LIKE 'kktix-%' AND k.kktix_id !~ '-member-[0-9]+$'
), added AS (
    INSERT INTO users(id, ticket_number, password_hash, display_name, avatar_id, role, status)
    SELECT 'kktix-' || member_id, 'KKTIX-' || member_id, '!', display_name, 'quantum-scout', 'attendee', 'active'
    FROM members ON CONFLICT (id) DO NOTHING RETURNING id
)
INSERT INTO kktix_tickets(user_id, kktix_id, qr_serial, ticket_type, email, order_no)
SELECT 'kktix-' || member_id, member_id, 'group-member:' || member_id, ticket_type, email, order_no
FROM members ON CONFLICT (user_id) DO NOTHING;
