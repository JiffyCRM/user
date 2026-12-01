ALTER TABLE "user"
    DROP COLUMN IF EXISTS deleted_at,
    DROP COLUMN IF EXISTS avatar_url;
