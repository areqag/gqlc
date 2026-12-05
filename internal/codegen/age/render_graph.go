package age

import (
	"github.com/chibidi-io/gqlc/internal/codegen"
)

// canaryStmt is the operator-resolution probe SessionInit runs before a
// connection is handed out.
const canaryStmt = "SELECT '1'::ag_catalog.agtype + '1'::ag_catalog.agtype = '2'::ag_catalog.agtype"

// renderGraph emits graph.go: the pgxpool.Config.AfterConnect hook and
// the two graph lifecycle helpers. These are methods on *Queries but not
// query methods, so they stay off the Querier interfaces — those list
// the batch's queries and nothing else.
func renderGraph(pkg string) []byte {
	return []byte(codegen.Header() + `package ` + pkg + `

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"` + pgxModule + `"
	"` + pgxModule + `/pgconn"
)

// SessionInit prepares a freshly opened connection for AGE. Assign it to
// pgxpool.Config.AfterConnect: a connection that fails here is discarded
// instead of entering the pool, so a misconfigured session surfaces at
// pool acquisition and not at the first WHERE clause.
//
// ag_catalog goes LAST on the connection's search_path. The schemas
// already there keep their order, so unqualified DDL run over the same
// pool — a migration's CREATE TABLE — still lands in the first of them,
// and an application object named like one of AGE's (ag_label,
// label_kind) wins the lookup. The price is the reverse tie: an operator
// or function over agtype or graphid created in a schema ahead of
// ag_catalog, such as public.@>(agtype, agtype), takes precedence over
// AGE's own in every generated query. Creating one needs CREATE on that
// schema. Measured 2026-12-02 against AGE 1.7.0 on PostgreSQL 18.1.
//
// The path is session state, so a later SET search_path, RESET ALL or
// DISCARD ALL on this connection takes ag_catalog off it again, and the
// generated queries fail from then on, cached statements included.
//
// Sharp edge: this runs once, at connection open, and what it sets is
// session state on whichever backend runs these statements. That state
// holds for as long as the connection keeps that backend. A direct
// connection keeps one for its whole lifetime, so it needs nothing
// further. An intermediary that multiplexes many client connections
// over a shared set of backends — pgbouncer in transaction or statement
// mode — routes later queries to a backend SessionInit never ran on;
// behind one, configure session mode, so each connection owns a backend
// for as long as it holds it.
func SessionInit(ctx context.Context, conn *pgx.Conn) error {
	// concat_ws drops the NULL, so a role whose search_path is empty
	// yields "ag_catalog" rather than a leading empty element —
	// PostgreSQL rejects the latter as invalid list syntax.
	if _, err := conn.Exec(ctx, "SELECT set_config('search_path', concat_ws(', ', nullif(current_setting('search_path'), ''), 'ag_catalog'), false)"); err != nil {
		return fmt.Errorf("gqlc: put ag_catalog on the search_path: %w", err)
	}
	// AGE expands a query into bare operators, so schema-qualifying every
	// call site is necessary but not sufficient — operator resolution
	// still runs through the search_path. The probe is arithmetic
	// because agtype has no implicit cast to a numeric type: with
	// ag_catalog off the path, + has no candidate at all and resolution
	// fails whatever the literals are.
	//
	// Evaluating the probe is also what loads AGE: + is a C function in
	// the extension's library, so PostgreSQL loads that library and runs
	// its _PG_init here, ahead of any user query.
	var ok bool
	err := conn.QueryRow(ctx, "` + canaryStmt + `").Scan(&ok)
	if err != nil {
		return fmt.Errorf("gqlc: AGE operator canary: %w", err)
	}
	if !ok {
		return errors.New("gqlc: AGE operator canary returned false")
	}
	return nil
}

// sessionHint returns err with a pointer to SessionInit added when err is
// one AGE raises on a connection SessionInit never ran on, whose own text
// names neither the hook nor the search_path. errors.As still reaches the
// *pgconn.PgError underneath.
//
// PostgreSQL spells a type schema-qualified only when the type is off the
// search_path, so "ag_catalog.agtype" or "ag_catalog.graphid" as a whole
// word in a message places ag_catalog off it; on a connection that ran
// SessionInit the same undefined-operator error says plain "agtype", and
// ag_catalog.agtype_in is a function name, not the type. graphid_ops is
// looked up through the path too. The cypher() error is what a session's
// first query meets when the server does not preload AGE and no canary
// loaded it.
//
// The match is on message text, which PostgreSQL translates per
// lc_messages. Type and operator-class names stay untranslated inside a
// translated message, but the quotes around graphid_ops do not, so it is
// matched bare. The boolean-cast and cypher() texts are AGE's own, and AGE
// ships no translations.
//
// The boolean cast is the one arm that can be wrong. It is the first
// error a WHERE comparison meets on such a connection, and a WHERE over a
// non-boolean value raises the same text on a connection that did run
// SessionInit, which is why the hint is a question. Each message was
// measured 2026-12-03 against AGE 1.7.0 on PostgreSQL 18.1 with exactly
// one SQLSTATE, so the code is not read.
func sessionHint(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	msg := pgErr.Message
	words := strings.FieldsFunc(msg, func(r rune) bool {
		return !(r == '_' || r == '.' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9')
	})
	if slices.Contains(words, "ag_catalog.agtype") ||
		slices.Contains(words, "ag_catalog.graphid") ||
		strings.Contains(msg, "graphid_ops") ||
		strings.HasPrefix(msg, "cannot cast agtype ") && strings.HasSuffix(msg, " to type boolean") ||
		strings.HasPrefix(msg, "unhandled cypher(cstring) function call") {
		return fmt.Errorf("%w (gqlc: has this connection run ` + pkg + `.SessionInit? AGE fails this way on one that has not; set it as pgxpool.Config.AfterConnect)", err)
	}
	return err
}

// EnsureGraph creates the bound graph unless it already exists, so a
// repeated call is a no-op. The catalogue check and the create are not
// atomic: two sessions racing on the same new name can both pass the
// guard, and the loser gets AGE's duplicate-graph error.
//
// This is the first call that puts the bound name in front of AGE, so a
// name AGE will not have arrives here as its own "graph name is
// invalid". The wrap names the value and where it was bound, because
// AGE's message says neither.
//
// Call this once, before the pool serves traffic — not per request, and
// not while other sessions are querying. AGE's create_graph and
// drop_graph are not safe to run alongside other AGE activity in the
// same database, and a graph of one's own is not isolation: the
// sessions still meet in the ag_graph and ag_label catalogues, where a
// backend can resolve a label to the wrong relation. Measured
// 2026-08-29 against the image this repo pins (AGE 1.7.0 on PostgreSQL
// 18.1), 6 of 21 runs of its live battery failed, in two shapes: an
// edge table's end_id read off a two-column vertex table ("invalid
// attribute number 3"), and a "relation does not exist" naming a label
// that belongs to a DIFFERENT graph, qualified with this one's name.
// Dropping create_graph from the concurrent window gave 0 of 10. gqlc
// cannot hold a lock across your processes, so the interlock is yours
// to arrange.
//
// That advice stays scoped to these two calls. Label-creating DML on
// its own — the first CREATE of a label is DDL inside DML — was the
// obvious candidate to widen it to, and it did not carry the hazard in
// 0 of 12 trials measured 2026-09-15 on the same image. Each trial ran
// 8 sessions creating first-labels in a graph of their own alongside 2
// reading bystanders, all 10 released from a barrier so their windows
// overlapped (14400 labels; create_graph privilege-refused in every
// session; the database's graph count flat across every window).
//
// Read that as 0 of 12 and not as "safe", on two counts. What the
// trials count is destruction of a bystander's AGE catalogue caches —
// the precondition a concurrent create_graph reaches, not the
// resolution failures above, which neither arm reproduced. And the
// zeros are only worth the apparatus: a concurrent create_graph
// destroyed those caches in 3 of 3 control trials on it. A search of
// apache/age's issue tracker in 2026-08 turned up no report matching
// those two signatures, which is a search and not a statement about
// what AGE does or does not fix.
func (q *Queries) EnsureGraph(ctx context.Context) error {
	graph, err := q.boundGraph()
	if err != nil {
		return err
	}
	const stmt = "SELECT ag_catalog.create_graph($1::name) WHERE NOT EXISTS (SELECT 1 FROM ag_catalog.ag_graph WHERE name = $1::name)"
	if _, err := q.db.Exec(ctx, stmt, graph); err != nil {
		return fmt.Errorf("gqlc: ensure graph %q (the name bound at New): %w", graph, sessionHint(err))
	}
	return nil
}

// DropGraph removes the bound graph and every label in it. An absent
// graph is not an error, so teardown is repeatable.
//
// EnsureGraph's concurrency warning covers this call too: quiesce the
// database's other AGE sessions before tearing a graph down. What was
// measured names both calls together, and removing create_graph alone
// was enough to clear the failures — so drop_graph's own contribution
// was never isolated. That makes it unproven, not proven safe.
func (q *Queries) DropGraph(ctx context.Context) error {
	graph, err := q.boundGraph()
	if err != nil {
		return err
	}
	const stmt = "SELECT ag_catalog.drop_graph($1::name, true) WHERE EXISTS (SELECT 1 FROM ag_catalog.ag_graph WHERE name = $1::name)"
	if _, err := q.db.Exec(ctx, stmt, graph); err != nil {
		return fmt.Errorf("gqlc: drop graph %q: %w", graph, err)
	}
	return nil
}
`)
}
