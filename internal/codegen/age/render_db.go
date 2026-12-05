package age

import (
	"strings"

	"github.com/chibidi-io/gqlc/internal/codegen"
)

// renderDB emits db.go: the Queries handle, the pgx seam every generated
// method runs against, the one place the bound graph name is checked,
// and the statement composer every query method calls.
//
// withQueries gates the composer, and withOneSentinels the :one
// sentinels, on the batch reaching for them, so db.go carries no
// declaration nothing uses. The unexported composer is held to that by
// `unused` over the goldens (`just check-goldens-unused`, bd gqlc-ukzq);
// the sentinels are exported, so no linter can call them unused and the
// goldens' bytes are what hold them. The Tx block is
// not gated, and does not need to be — it is exported repository surface
// in every declaration, so nothing in it is unused from the compiler's
// point of view whatever the batch holds.
func renderDB(pkg string, withQueries, withOneSentinels bool) []byte {
	var b strings.Builder
	b.WriteString(codegen.Header())
	b.WriteString("package " + pkg + "\n\n")

	// errors is unconditional: the Tx block below is emitted whatever the
	// batch holds, and ErrTxDone needs it even when no :one query does.
	b.WriteString("import (\n\t\"context\"\n\t\"errors\"\n")
	b.WriteString("\t\"fmt\"\n")
	if withQueries {
		b.WriteString("\t\"strings\"\n")
	}
	b.WriteString("\n\t\"" + pgxModule + "\"\n\t\"" + pgxModule + "/pgconn\"\n)\n\n")

	b.WriteString(`// pgxSentinel is a sentinel of this package that unwraps to the pgx
// sentinel of the same meaning, so one errors.Is check serves errors from
// this package and from other pgx code, sqlc's included. It keeps its own
// message, and == against the exported variable still holds.
type pgxSentinel struct {
	error
	pgx error
}

func (e pgxSentinel) Unwrap() error { return e.pgx }

`)

	if withOneSentinels {
		b.WriteString(`// ErrNoRows is returned by a :one method when the query produced zero
// rows. Callers branch with errors.Is, which matches it against
// pgx.ErrNoRows too.
var ErrNoRows error = pgxSentinel{errors.New("gqlc: no rows in result set"), pgx.ErrNoRows}

// ErrMultipleResults is returned by a :one method when the query
// produced more than one row. Callers branch with errors.Is.
var ErrMultipleResults = errors.New("gqlc: multiple rows in :one result set")

`)
	}

	b.WriteString(`// DBTX is the pgx surface the generated methods run against.
// *pgxpool.Pool, *pgx.Conn and pgx.Tx all satisfy it, so the caller
// chooses the scope without this package naming a concrete type.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// queries is the core every generated query method hangs off. Queries
// and Tx both embed it, which is what lets one emission of each method
// serve both handles; it is unexported so a Tx cannot hand it out.
type queries struct {
	db    DBTX
	graph string
}

type Queries struct {
	queries
}

// New returns a Queries bound to db and to one AGE graph. The binding is
// the handle's identity: every method on it addresses that graph. Every
// connection db hands out must have been through SessionInit.
//
// The name is not judged here. AGE's verdict on it arrives from the
// server, at EnsureGraph.
func New(db DBTX, graph string) *Queries {
	return &Queries{queries: queries{db: db, graph: graph}}
}

// WithTx returns a Queries bound to tx, a transaction the caller opened
// and owns, and to the same graph as q. It is one way these queries join
// a transaction shared with other pgx code: begin one pgx.Tx on a pool
// whose connections went through SessionInit, and pass it both here and
// to the other package — sqlc's generated WithTx takes the same tx. The
// caller commits or rolls back tx; nothing on the returned handle does.
// The other way is Begin, whose *Tx is itself a pgx.Tx.
func (q *Queries) WithTx(tx pgx.Tx) *Queries {
	return &Queries{queries: queries{db: tx, graph: q.graph}}
}

// maxGraphNameBytes is the capacity of PostgreSQL's name type,
// NAMEDATALEN - 1. It is a compile-time property of the server's type,
// not of AGE.
const maxGraphNameBytes = 63

// boundGraph returns the name New bound, once it is short enough to
// reach the server whole. PostgreSQL's name type keeps the leading
// maxGraphNameBytes bytes and drops the rest without raising, so two
// handles whose names differ only past that point address one graph: the
// second EnsureGraph finds it already there and reports nothing, a read
// returns the first's rows, and either handle's DropGraph takes both.
// The limit counts bytes because that is what the type truncates on, so
// a name of 63 multi-byte characters is over it.
//
// Every statement carrying the name is built from this return value, so
// the length is established once and no call site holds a name that has
// not been through it.
func (q *queries) boundGraph() (string, error) {
	if len(q.graph) > maxGraphNameBytes {
		return "", fmt.Errorf("gqlc: graph name %q is %d bytes, over the %d that PostgreSQL's name type holds: the rest would be dropped silently and this handle could address another graph",
			q.graph, len(q.graph), maxGraphNameBytes)
	}
	return q.graph, nil
}
`)

	if withQueries {
		b.WriteString(`
// cypherStmt composes the statement one query method runs: the bound
// graph name, the query text between the delimiters tag opens and
// closes, and the record shape a set-returning cypher() call declares.
//
// The name travels inside the statement text because AGE resolves
// cypher()'s graph argument during parse analysis and accepts a constant
// there and nothing else. An E-string is the literal form whose escapes
// mean the same thing whatever standard_conforming_strings is set to,
// and escaping the backslash and the quote holds an arbitrary name to
// one literal at the SQL layer; AGE refuses both characters in a graph
// name at create_graph, so the two barriers stand independently. Query
// arguments never travel this way: they bind to $1.
func (q *queries) cypherStmt(tag, text, record string) (string, error) {
	graph, err := q.boundGraph()
	if err != nil {
		return "", err
	}
	escaped := strings.ReplaceAll(strings.ReplaceAll(graph, ` + backtick(`\`) + `, ` + backtick(`\\`) + `), ` + backtick(`'`) + `, ` + backtick(`\'`) + `)
	return "SELECT * FROM ag_catalog.cypher(E'" + escaped + "', " + tag + text + tag + ", $1) AS (" + record + ")", nil
}
`)
	}

	b.WriteString(`
// ErrTxDone is returned by Commit when the transaction has already
// been committed or rolled back. Rollback on a finished transaction
// returns nil instead, so a deferred tx.Rollback(ctx) is always safe.
// errors.Is matches it against pgx.ErrTxClosed too.
var ErrTxDone error = pgxSentinel{errors.New("gqlc: transaction has already been committed or rolled back"), pgx.ErrTxClosed}

// Tx is an open write transaction on the graph its Queries was bound to.
// Begin is the only constructor; the zero value is not usable. Finish it
// with exactly one Commit or Rollback — a Tx left unfinished holds a
// pooled connection until the pool's own policies reclaim it, which this
// package cannot do for you.
//
// The query methods are promoted from the embedded core and run inside
// this transaction, against the same graph, reading its own uncommitted
// writes.
//
// A *Tx is also a pgx.Tx: the transaction under it is embedded, so other
// pgx code joins it by taking the *Tx itself — sqlc's WithTx(tx) or
// New(tx). Commit and Rollback are this type's own, with the semantics
// documented on them. Ending the transaction through the embedded value
// directly bypasses them: a later Commit then returns pgx's closed-
// transaction error rather than ErrTxDone. Commit on a Tx finished
// through its own methods returns ErrTxDone, which errors.Is matches
// against pgx.ErrTxClosed, so pgx code testing for that sentinel sees it.
// The promoted Begin is pgx's savepoint and returns a pgx.Tx,
// not a *Tx.
type Tx struct {
	queries
	pgx.Tx
	done bool
}

var _ pgx.Tx = (*Tx)(nil)

// Begin opens a write transaction this package owns; to run these
// queries in a transaction the caller owns, use WithTx. Begin is refused
// on a handle already bound to a transaction, whether by WithTx or by a
// pgx.Tx handed straight to New, a *Tx included: the refusal is on the
// bound handle's dynamic type, not on how the handle was made. Nesting
// is refused rather than served by a savepoint, because neo4j cannot
// nest and a surface that nests on one backend is the portability
// failure the Tx object exists to remove.
func (q *Queries) Begin(ctx context.Context) (*Tx, error) {
	// pgx.Tx has a Begin of its own, for savepoints, so it satisfies both
	// the capability assertion below and the call under it: this check is
	// the only thing that refuses it. It sits above b.Begin so that the
	// refusal does not first open a savepoint it would have to abandon.
	// Its order against the assertion alone is not load-bearing -- swapped
	// the two, the refusal still fires.
	if _, ok := q.db.(pgx.Tx); ok {
		return nil, errors.New("gqlc: Begin on a transaction-bound Queries")
	}
	b, ok := q.db.(interface {
		Begin(ctx context.Context) (pgx.Tx, error)
	})
	if !ok {
		return nil, errors.New("gqlc: the DBTX bound by New cannot begin a transaction")
	}
	tx, err := b.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &Tx{queries: queries{db: tx, graph: q.graph}, Tx: tx}, nil
}

// Commit commits the transaction. It returns ErrTxDone, without reaching
// the driver, if the transaction has already been committed or rolled
// back.
func (tx *Tx) Commit(ctx context.Context) error {
	if tx.done {
		return ErrTxDone
	}
	tx.done = true
	return tx.Tx.Commit(ctx)
}

// Rollback rolls the transaction back. It returns nil, not ErrTxDone, on
// a transaction that is already finished, so a deferred Rollback beside a
// Commit is correct and needs no guard.
func (tx *Tx) Rollback(ctx context.Context) error {
	if tx.done {
		return nil
	}
	tx.done = true
	return tx.Tx.Rollback(ctx)
}
`)

	return []byte(b.String())
}

// backtick wraps a fragment in Go raw-string quotes. The emitted escape
// pairs are backslashes, and a raw string is the one Go literal form
// that carries them at face value.
func backtick(s string) string { return "`" + s + "`" }
