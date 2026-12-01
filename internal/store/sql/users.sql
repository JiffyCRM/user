-- name: user_upsert
INSERT INTO "user" (internal_id, name, avatar_url)
VALUES ($1, $2, $3)
ON CONFLICT (internal_id) DO UPDATE
SET name       = EXCLUDED.name,
    avatar_url = EXCLUDED.avatar_url,
    deleted_at = NULL,
    updated_at = now()
RETURNING internal_id, name, created_at, updated_at, avatar_url, deleted_at;

-- name: user_get
SELECT internal_id, name, created_at, updated_at, avatar_url, deleted_at
FROM "user"
WHERE internal_id = $1 AND deleted_at IS NULL;

-- name: user_delete
UPDATE "user"
SET deleted_at = now(), updated_at = now()
WHERE internal_id = $1 AND deleted_at IS NULL;
