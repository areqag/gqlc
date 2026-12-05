package fixtures_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/test/data/codegen/examples/age-with-sqlc/graphdb"
)

// sessionInitHint is the part of the emitted hint a caller reads first.
const sessionInitHint = "(gqlc: has this connection run graphdb.SessionInit?"

// failingDB answers every statement with err, before anything is sent.
type failingDB struct{ err error }

func (d failingDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, d.err
}

func (d failingDB) Query(context.Context, string, ...any) (pgx.Rows, error) { //nolint:ireturn // graphdb.DBTX declares this signature
	return nil, d.err
}

// TestAGEHintsAtSessionInitOnlyForTheSkippedSessionErrors runs the emitted
// sessionHint through the methods that call it, over server errors whose
// text was captured from apache/age 1.7.0 on PostgreSQL 18.1 on 2026-12-03.
// The hinted rows are what a session without SessionInit got; the unhinted
// ones are what a session with it got, for queries that are wrong on their
// own. TestAGEExplainsAConnectionThatSkippedSessionInit drives the hinted
// rows against the server itself.
//
// No container: the handle is built over a DBTX that fails every call, so
// what a row exercises is the emitted wrap and nothing else.
func TestAGEHintsAtSessionInitOnlyForTheSkippedSessionErrors(t *testing.T) {
	for _, tc := range []struct {
		name     string
		code     string
		message  string
		wantHint bool
	}{
		{"WHERE comparison over an integer", "22023", "cannot cast agtype integer to type boolean", true},
		{"WHERE comparison over a string", "22023", "cannot cast agtype string to type boolean", true},
		{"arithmetic", "42883", "operator does not exist: ag_catalog.agtype + ag_catalog.agtype", true},
		{"property-map MATCH", "42883", "operator does not exist: ag_catalog.agtype @> ag_catalog.agtype", true},
		{"UNWIND", "42883", "function age_unnest(ag_catalog.agtype) does not exist", true},
		{"edge MATCH", "42883", "operator does not exist: ag_catalog.graphid = ag_catalog.graphid", true},
		{"first CREATE of a label", "42704", `operator class "graphid_ops" does not exist for access method "btree"`, true},
		{"first cypher() without a preloaded AGE", "XX000", "unhandled cypher(cstring) function call", true},

		// PostgreSQL translates its own messages per lc_messages; AGE ships
		// no translations. Captured from the pinned image with
		// lc_messages=de_DE.utf8 and fr_FR.utf8.
		{"first CREATE of a label, German server", "42704", "Operatorklasse »graphid_ops« existiert nicht für Zugriffsmethode »btree«", true},
		{"first CREATE of a label, French server", "42704", "la classe d'opérateur « graphid_ops » n'existe pas pour la méthode d'accès « btree »", true},
		{"arithmetic, German server", "42883", "Operator existiert nicht: ag_catalog.agtype + ag_catalog.agtype", true},

		// The same failure family with ag_catalog on the path: PostgreSQL
		// spells the type bare, so the qualified spelling the hinted rows
		// match on is absent.
		{"undefined operator, ag_catalog on the path", "42883", "operator does not exist: agtype ~~~ agtype", false},
		{"undefined function in ag_catalog, on the path", "42883", "function ag_catalog.nosuch(agtype) does not exist", false},
		{"an AGE function name the type name prefixes, on the path", "42883", "function ag_catalog.agtype_in(integer) does not exist", false},
		{"undefined Cypher function", "42883", "function nosuchfn does not exist", false},
		{"bad agtype operand", "22023", "invalid right operand for agtype concatenation", false},
		{"absent graph", "3F000", `graph "gqlc_absent" does not exist`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pgErr := &pgconn.PgError{Severity: "ERROR", Code: tc.code, Message: tc.message}
			q := graphdb.New(failingDB{err: pgErr}, "gqlc_hint")

			calls := map[string]error{
				"exec":         q.CreatePerson(context.Background(), graphdb.CreatePersonParams{ID: 1, Name: "a"}),
				"one":          func() error { _, err := q.GetPersonName(context.Background(), 1); return err }(),
				"ensure graph": q.EnsureGraph(context.Background()),
			}
			for call, err := range calls {
				require.Error(t, err, call)
				var got *pgconn.PgError
				require.ErrorAs(t, err, &got, "%s: the server's error is still reachable with errors.As", call)
				require.Same(t, pgErr, got, call)
				if tc.wantHint {
					require.Contains(t, err.Error(), sessionInitHint, call)
				} else {
					require.NotContains(t, err.Error(), sessionInitHint, call)
				}
			}
		})
	}

	t.Run("the server's error wrapped by another layer", func(t *testing.T) {
		pgErr := &pgconn.PgError{Severity: "ERROR", Code: "22023", Message: "cannot cast agtype integer to type boolean"}
		q := graphdb.New(failingDB{err: fmt.Errorf("middleware: %w", pgErr)}, "gqlc_hint")
		err := q.CreatePerson(context.Background(), graphdb.CreatePersonParams{})
		require.Contains(t, err.Error(), sessionInitHint)
		var got *pgconn.PgError
		require.ErrorAs(t, err, &got)
		require.Same(t, pgErr, got)
	})

	t.Run("an error that is not the server's", func(t *testing.T) {
		q := graphdb.New(failingDB{err: errors.New("cannot cast agtype integer to type boolean")}, "gqlc_hint")
		require.NotContains(t, q.CreatePerson(context.Background(), graphdb.CreatePersonParams{}).Error(), sessionInitHint)
	})
}
