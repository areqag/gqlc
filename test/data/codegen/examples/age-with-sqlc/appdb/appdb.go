// Package appdb holds sqlc's and gqlc's generated queries as one value
// over one transaction, in the two ways that transaction can be opened.
package appdb

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/chibidi-io/gqlc/test/data/codegen/examples/age-with-sqlc/graphdb"
	"github.com/chibidi-io/gqlc/test/data/codegen/examples/age-with-sqlc/sqldb"
)

// Both generated packages name their handle Queries, and a struct cannot
// embed two fields of one name; the aliases give them distinct ones.
type (
	sqlQueries   = sqldb.Queries
	graphQueries = graphdb.Queries
)

// Shared is both query sets over a transaction the caller opened with
// pool.Begin. The caller commits or rolls back that transaction.
type Shared struct {
	*sqlQueries
	*graphQueries
}

// NewShared binds both handles to tx.
func NewShared(tx pgx.Tx, users *sqldb.Queries, graph *graphdb.Queries) Shared {
	return Shared{sqlQueries: users.WithTx(tx), graphQueries: graph.WithTx(tx)}
}

// Owned is both query sets over a transaction graphdb's Begin opened. A
// *graphdb.Tx is a pgx.Tx, so sqlc's WithTx takes it; Commit and
// Rollback are the *graphdb.Tx's. gqlc's query methods are promoted one
// level deeper here than sqlc's, so a query name both generators emit
// resolves to sqlc's without a compile error; in Shared the same clash
// does not compile.
type Owned struct {
	*graphdb.Tx
	*sqldb.Queries
}

// BeginOwned opens the transaction through graph and binds users to it.
func BeginOwned(ctx context.Context, users *sqldb.Queries, graph *graphdb.Queries) (Owned, error) {
	gtx, err := graph.Begin(ctx)
	if err != nil {
		return Owned{}, err
	}
	return Owned{Tx: gtx, Queries: users.WithTx(gtx)}, nil
}
