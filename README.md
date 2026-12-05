# GQLC

gqlc is an analogue of the well-known sqlc library but for
graph query languages such as Cypher and GQL. It intends to
support gql schema files and queries in both gql and cypher.

## Installation

```sh
go install github.com/chibidi-io/gqlc/cmd/gqlc@latest
```

## Getting started

Run `gqlc init` in your project root and answer the prompts. It shows
the exact config file it will write and writes it — and nothing
else — only after you confirm. Set `ACCESSIBLE=1` for a
screen-reader-friendly numbered-prompt mode. With the defaults
accepted, `gqlc.yaml` reads:

```yaml
version: 1
graph:
  - schema: schema.gql
    schema_language: gql
    queries: queries
    query_language: opencypher
    gen:
      go:
        package: db
        out: internal/db
        driver: neo4j-go-v5
```

`graph` is a list, one entry per generated package, each with its own
schema, queries and output directory. `gqlc generate` runs every entry
in document order, and diagnostics name the entry they came from
(`graph[1]: ...`). Every output directory is checked before any of them
is modified, so a query error at any entry, or an unexpected file in any
output directory, ends the run with your tree exactly as it was. A
failure during the writing itself — a full disk, an output directory
that cannot be created — is reported against the entry that hit it and
can leave earlier entries already rewritten;
`docs/specs/config-multi-target.md` §7.3 states in full what the two
phases do and do not guarantee.

Put your schema at `schema.gql`:

```
CREATE PROPERTY GRAPH TYPE People AS {
    (:Person {
        id   :: INT64 NOT NULL,
        name :: STRING NOT NULL
    })
}
```

Add annotated queries under `queries/`, for example `people.cypher`:

```cypher
// name: AllPersons :many
MATCH (p:Person) RETURN p
```

Then run:

```sh
gqlc generate
```

This writes a typed Go package to `internal/db`: `db.go`, `models.go`,
`querier.go`, and one `<name>.cypher.go` per query file (here
`people.cypher.go`).

The output directory is owned exclusively by gqlc: every run replaces
its contents, and a run aborts — deleting nothing — if the directory
holds anything gqlc cannot prove it generated. Keep your own code out
of it (see
[ADR 0012](docs/adr/0012-output-directory-exclusively-owned.md)).

### Nullability in generated types

A nullable position is emitted as a pointer, and that includes the
element of a list: `scores :: LIST<INT64>` generates `[]*int64`, while
`scores :: LIST<INT64 NOT NULL>` generates `[]int64`.

If regenerating against an unchanged schema stopped your code compiling
with something like `cannot use v (variable of type *int64) as int64
value`, that is this rule, and it changed — see
[ADR 0041](docs/adr/0041-a-nullable-list-element-is-a-pointer.md) for
why, and for the two ways to fix a caller.

## Apache AGE (PostgreSQL)

Set `driver: apache-age-pgx-v5` to generate for Apache AGE over
pgx/v5. The package also gets a `graph.go`, and `New` takes the graph
name: `graphdb.New(pool, "social")`.

Every connection must go through the generated `SessionInit`, which
appends `ag_catalog` to the session's `search_path` and checks that
AGE's operators resolve:

```go
cfg, err := pgxpool.ParseConfig(dsn)
cfg.AfterConnect = graphdb.SessionInit
pool, err := pgxpool.NewWithConfig(ctx, cfg)
```

On a connection without it, writes can succeed and reads then fail with
AGE errors such as `cannot cast agtype integer to type boolean`. The
generated methods add `has this connection run graphdb.SessionInit?` to
the errors AGE raises there.

The role the pool logs in as needs:

```sql
GRANT USAGE ON SCHEMA ag_catalog TO app;
GRANT SELECT ON ag_catalog.ag_graph TO app;
GRANT CREATE ON DATABASE mydb TO app;  -- only if the app creates graphs
```

Create the graph once, at startup and outside any transaction, with
`EnsureGraph` — or in a migration with
`SELECT ag_catalog.create_graph('social');`.

### Using with sqlc

Generate sqlc and gqlc into separate packages: gqlc refuses an output
directory holding sqlc's files, and sqlc run after gqlc overwrites
gqlc's `db.go`, `models.go` and `querier.go`. Share one pool (with `SessionInit`) and
one transaction, opened either way; call order inside it does not
matter.

```go
// sqlc's way: you own the pgx.Tx.
tx, err := pool.Begin(ctx)
users, people := sqldb.New(pool).WithTx(tx), graphdb.New(pool, "social").WithTx(tx)
// ... tx.Commit(ctx)

// gqlc's way: the *graphdb.Tx is itself a pgx.Tx.
gtx, err := graphdb.New(pool, "social").Begin(ctx)
users := sqldb.New(pool).WithTx(gtx)
// ... gtx.Commit(ctx)
```

One not-found check serves both packages: `errors.Is(err, pgx.ErrNoRows)`
holds for gqlc's `ErrNoRows` as for sqlc's, and `errors.Is(err,
pgx.ErrTxClosed)` holds for the `ErrTxDone` a finished `*graphdb.Tx`'s
`Commit` returns. Both still match their own sentinels too.

[test/data/codegen/examples/age-with-sqlc](test/data/codegen/examples/age-with-sqlc) is the runnable
version, including one struct embedding both query sets so a single
value carries the whole transaction.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for dev environment setup and the
`just` recipes used for linting, testing, and formatting.
