CREATE TABLE business_egress (
 user_id text PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 hub_id text NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
 revision bigint NOT NULL,
 policies jsonb NOT NULL,
 report jsonb,
 reported_at timestamptz
);
