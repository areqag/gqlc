-- Regenerate from this directory with:
--   go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.29.0 generate
CREATE TABLE users (
    id   bigint PRIMARY KEY,
    name text   NOT NULL
);
