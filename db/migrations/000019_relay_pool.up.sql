ALTER TABLE relays
  ADD COLUMN IF NOT EXISTS region TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS priority INTEGER NOT NULL DEFAULT 100,
  ADD CONSTRAINT relays_priority_range CHECK (priority BETWEEN 0 AND 10000);

WITH numbered AS (
  SELECT id, row_number() OVER (PARTITION BY user_id ORDER BY created_at, id) AS slot
  FROM relays
)
UPDATE relays r
SET virtual_ip = ('100.254.253.' || numbered.slot::text)::inet
FROM numbered
WHERE numbered.id = r.id
  AND numbered.slot <= 254;

CREATE UNIQUE INDEX IF NOT EXISTS relays_user_virtual_ip_key
ON relays(user_id, virtual_ip);

ALTER TABLE peer_paths
  ADD COLUMN IF NOT EXISTS current_relay_id TEXT REFERENCES relays(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS desired_relay_id TEXT REFERENCES relays(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS relay_excluded_id TEXT REFERENCES relays(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS relay_retry_after TIMESTAMPTZ;

ALTER TABLE device_path_applied
  ADD COLUMN IF NOT EXISTS effective_relay_id TEXT NOT NULL DEFAULT '';

UPDATE peer_paths p
SET current_relay_id = COALESCE((SELECT r.id FROM relays r WHERE r.user_id=p.user_id AND r.status='active' ORDER BY r.priority,r.created_at,r.id LIMIT 1), current_relay_id),
    desired_relay_id = COALESCE((SELECT r.id FROM relays r WHERE r.user_id=p.user_id AND r.status='active' ORDER BY r.priority,r.created_at,r.id LIMIT 1), desired_relay_id)
WHERE p.current_path = 'relay' OR p.desired_path = 'relay';
