package fixtures_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	mixedage "github.com/chibidi-io/gqlc/test/data/codegen/valid/mixed_read_write_batch/golden/apache-age-pgx-v5"
	mixedv5 "github.com/chibidi-io/gqlc/test/data/codegen/valid/mixed_read_write_batch/golden/neo4j-go-v5"
)

// The generated packages' own claim that a *Tx satisfies the querier
// interfaces, checked by the compiler rather than by reflection. A *Tx
// carries no query method of its own; every one of them is promoted from
// the embedded core, so these two lines do not compile unless promotion
// works.
var (
	_ mixedage.Querier = (*mixedage.Tx)(nil)
	_ mixedv5.Querier  = (*mixedv5.Tx)(nil)
)

// TestTxMethodSet witnesses the promoted transaction surface over real
// generated packages, at the boundary a caller writes against.
//
// internal/codegen/txsurface_test.go asserts the STRUCTURE that should
// produce this surface — the embed, the receivers, the emitted pins — by
// walking the AST. That plus the Go spec's promotion rules implies the
// method sets, but implication is not a witness: this test asks the
// compiled packages what their method sets actually are.
//
// Each backend's *Tx method set is declared whole, so a name gained or
// lost on either side reddens. The absences are the load-bearing half.
// On neo4j, `MethodByName` reporting nothing for `Begin` on `*Tx` and
// `tx.Begin(ctx)` failing to compile are the same language fact, so that
// row is how "nesting is impossible" is held. On AGE the *Tx is also a
// pgx.Tx (owner decision 2026-12-02, bd gqlc-22cf5), so it carries
// pgx.Tx's method set, Begin — pgx's savepoint, returning a pgx.Tx and
// not a *Tx — among them. Note what is NOT claimed: Queries.Begin is
// still refused at RUNTIME on a handle WithTx bound to a caller's
// transaction, because that boundness is a dynamic-type fact no method
// set can express. The live battery's
// txBeginIsRefusedOnATransactionBoundHandle holds that half.
//
// It also holds codegen's Phase A refusals to pgx.Tx. Every pgx.Tx method
// is promoted into the AGE *Tx beside the query methods, so a query
// taking one of those names is ambiguous there and the emitted package
// fails to compile at its own pins. The names are read out of
// internal/codegen/prepare.go — this module does not depend on the root
// one — and each pgx.Tx method must be refused by exactly one of
// reservedIdentifiers and txDriverMethods, with txDriverMethods naming
// nothing else.
func TestTxMethodSet(t *testing.T) {
	pgxTxMethods := methodNames(reflect.TypeOf((*pgx.Tx)(nil)).Elem())
	require.NotEmpty(t, pgxTxMethods)

	reserved := codegenMapKeys(t, "reservedIdentifiers")
	driver := codegenMapKeys(t, "txDriverMethods")
	for _, name := range pgxTxMethods {
		require.NotEqual(t, slices.Contains(reserved, name), slices.Contains(driver, name),
			"pgx.Tx method %s must be refused as a query name by exactly one of reservedIdentifiers and txDriverMethods in internal/codegen/prepare.go; a query taking it otherwise generates an AGE package that does not compile", name)
	}
	for _, name := range driver {
		require.Contains(t, pgxTxMethods, name,
			"txDriverMethods refuses %s, which pgx.Tx does not declare", name)
	}

	queryMethods := []string{"GetPersonName", "RemovePerson"}
	tests := []struct {
		name string
		tx   reflect.Type
		root reflect.Type
		// methods is *Tx's whole method set.
		methods []string
		// absent are names that must not be in *Tx's method set. Each
		// is a door back to the root handle or to nesting.
		absent []string
	}{
		{
			name:    "neo4j-go-v5",
			tx:      reflect.TypeOf((*mixedv5.Tx)(nil)),
			root:    reflect.TypeOf((*mixedv5.Queries)(nil)),
			methods: append([]string{"Commit", "Rollback"}, queryMethods...),
			absent:  []string{"Begin", "Queries", "WithTx"},
		},
		{
			name:    "apache-age-pgx-v5",
			tx:      reflect.TypeOf((*mixedage.Tx)(nil)),
			root:    reflect.TypeOf((*mixedage.Queries)(nil)),
			methods: append(slices.Clone(pgxTxMethods), queryMethods...),
			// EnsureGraph and DropGraph are AGE-only and stay on the root
			// handle, so no graph-lifecycle call is reachable from a
			// transaction (docs/specs/codegen-tx-embedded-querier.md §6).
			absent: []string{"Queries", "WithTx", "EnsureGraph", "DropGraph"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, slices.Sorted(slices.Values(tc.methods)), methodNames(tc.tx),
				"*Tx's method set is not the declared one")
			for _, name := range tc.absent {
				_, found := tc.tx.MethodByName(name)
				require.False(t, found,
					"%s is in *Tx's method set; it must not be reachable from a transaction handle", name)
			}

			// The transaction's own lifecycle, and the promoted queries.
			// Without these rows the absences above would be satisfied by a
			// Tx that had no methods at all.
			for _, name := range []string{"Commit", "Rollback", "RemovePerson", "GetPersonName"} {
				_, found := tc.tx.MethodByName(name)
				require.True(t, found,
					"%s is not in *Tx's method set", name)
			}

			// Begin did not move: it is still the root handle's, which is
			// what makes it reachable at all.
			_, found := tc.root.MethodByName("Begin")
			require.True(t, found, "Begin is not in *Queries' method set")
		})
	}
}

// methodNames is typ's exported method set, sorted.
func methodNames(typ reflect.Type) []string {
	names := make([]string, 0, typ.NumMethod())
	for i := range typ.NumMethod() {
		names = append(names, typ.Method(i).Name)
	}
	slices.Sort(names)
	return names
}

// codegenPrepareFile is the root module's Phase A source, read as text
// because this module does not depend on the root one.
const codegenPrepareFile = "../../../internal/codegen/prepare.go"

// codegenMapKeys returns the string keys of the package-level map literal
// named varName in codegenPrepareFile, sorted.
func codegenMapKeys(t *testing.T, varName string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), codegenPrepareFile, nil, parser.SkipObjectResolution)
	require.NoError(t, err)
	var keys []string
	found := false
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok || len(vs.Names) != 1 || vs.Names[0].Name != varName || len(vs.Values) != 1 {
				continue
			}
			lit, ok := vs.Values[0].(*ast.CompositeLit)
			require.True(t, ok, "%s is not a composite literal", varName)
			found = true
			for _, elt := range lit.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				require.True(t, ok, "%s holds a non-keyed element", varName)
				bl, ok := kv.Key.(*ast.BasicLit)
				require.True(t, ok && bl.Kind == token.STRING, "%s has a key that is not a string literal", varName)
				key, err := strconv.Unquote(bl.Value)
				require.NoError(t, err)
				keys = append(keys, key)
			}
		}
	}
	require.True(t, found, "%s declares no var %s", codegenPrepareFile, varName)
	require.NotEmpty(t, keys, "%s is empty", varName)
	slices.Sort(keys)
	return keys
}
