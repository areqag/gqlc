# gqlc and sqlc in one PostgreSQL transaction

A user row written through [sqlc](https://sqlc.dev) and a `Person` vertex
written through gqlc's `apache-age-pgx-v5` target, in one transaction,
opened each of the two ways:

- **sqlc's way:** `pool.Begin`, then both packages' `WithTx(tx)`.
- **gqlc's way:** `graphdb.New(pool, "social").Begin(ctx)`. The returned
  `*graphdb.Tx` is a `pgx.Tx`, so sqlc's `WithTx` takes it.

`appdb` holds the two query sets as one value for each way (`Shared`,
`Owned`). Call order inside the transaction does not matter. The two
generators must write to separate packages, here `sqldb/` and `graphdb/`.

| Path | What |
|---|---|
| `schema.sql`, `queries.sql`, `sqlc.yaml` | sqlc's inputs; output in `sqldb/` |
| `schema.gql`, `queries/`, `gqlc.yaml` | gqlc's inputs; output in `graphdb/` |
| `appdb/` | the union structs |
| `main.go` | pool with `AfterConnect = graphdb.SessionInit`, migration and `EnsureGraph` at startup, one committed and one rolled-back transaction |

## Run it

Against the AGE image the repository's live tests pin:

```sh
docker run -d --rm --name age -e POSTGRES_PASSWORD=pw -p 5432:5432 \
  apache/age@sha256:4241e2d8bb86a6b2ea44e9ad06c73856e12b209de295124603a599dd7feb70eb
DATABASE_URL='postgres://postgres:pw@localhost:5432/postgres?sslmode=disable' go run .
docker stop age
```

A role other than the superuser needs the grants in the top-level
README, plus `CREATE` on the schema the migration writes to.

## Regenerate

From the repository root:

```sh
(cd test/data/codegen/examples/age-with-sqlc && go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.29.0 generate)
go run ./cmd/gqlc generate -f test/data/codegen/examples/age-with-sqlc/gqlc.yaml
```

The committed `graphdb/` must equal what the current emitter produces:
`TestExampleGraphPackageIsCurrent` in `internal/cli/pipeline` fails
otherwise. No gate regenerates `sqldb/`.
