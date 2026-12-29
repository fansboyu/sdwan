ALTER TABLE device_enrollments
 ADD COLUMN owner_label TEXT NOT NULL DEFAULT '',
 ADD COLUMN purpose TEXT NOT NULL DEFAULT 'client',
 ADD COLUMN device_id TEXT REFERENCES devices(id) ON DELETE SET NULL,
 ADD COLUMN registered_name TEXT NOT NULL DEFAULT '';
CREATE INDEX enrollment_device_idx ON device_enrollments(device_id);
