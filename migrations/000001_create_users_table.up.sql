CREATE TABLE users (
    "id"            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    "login"         TEXT NOT NULL UNIQUE,
    "password_hash" TEXT NOT NULL,
    CONSTRAINT users_login_not_blank CHECK (btrim(login) <> '')
);
