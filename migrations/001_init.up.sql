CREATE TABLE "user" (
    internal_id UUID PRIMARY KEY,
    name        TEXT NOT NULL CONSTRAINT user_name_check CHECK (length(btrim(name)) BETWEEN 1 AND 100),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
