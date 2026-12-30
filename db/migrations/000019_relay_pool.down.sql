ALTER TABLE device_path_applied DROP COLUMN IF EXISTS effective_relay_id;
ALTER TABLE peer_paths DROP COLUMN IF EXISTS relay_retry_after, DROP COLUMN IF EXISTS relay_excluded_id,
  DROP COLUMN IF EXISTS desired_relay_id, DROP COLUMN IF EXISTS current_relay_id;
DROP INDEX IF EXISTS relays_user_virtual_ip_key;
ALTER TABLE relays DROP COLUMN IF EXISTS priority, DROP COLUMN IF EXISTS region;
