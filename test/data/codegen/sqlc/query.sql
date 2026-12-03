-- name: CreateUser :exec
INSERT INTO users (id, name) VALUES ($1, $2);

-- name: GetUserName :one
SELECT name FROM users WHERE id = $1;

-- name: CountUsers :one
SELECT count(*) FROM users;
