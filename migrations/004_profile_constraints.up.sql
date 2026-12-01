ALTER TABLE "user"
    DROP CONSTRAINT IF EXISTS user_name_check,
    ADD CONSTRAINT user_name_check CHECK (length(btrim(name)) BETWEEN 1 AND 100),
    DROP CONSTRAINT IF EXISTS user_avatar_url_check,
    ADD CONSTRAINT user_avatar_url_check CHECK (length(avatar_url) <= 2048);
