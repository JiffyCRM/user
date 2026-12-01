ALTER TABLE "user"
    DROP CONSTRAINT IF EXISTS user_avatar_url_check,
    DROP CONSTRAINT IF EXISTS user_name_check;
