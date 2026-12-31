CREATE INDEX IF NOT EXISTS idx_users_active_created_id ON users (created_at DESC, id DESC) WHERE deleted_at IS NULL;
