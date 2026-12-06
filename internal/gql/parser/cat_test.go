package parser

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Area CAT's tests, and its registration with the ISO production gate
// (gate_test.go). Area CAT owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "CAT", bead: "gqlc-ie2fj.6.3", files: []string{"cat.go"}, absentRatchet: 15})
}

// TestCATStubs pins the stubs the foundation laid down: each reports its
// production as unimplemented, at the token it was called on. Area CAT deletes a
// row as it writes the production.
func TestCATStubs(t *testing.T) {
	testStubs(t, map[string]func(*parser) error{
		"binding table reference": func(p *parser) error { _, err := p.parseBindingTableReference(); return err },
		"graph reference":         func(p *parser) error { _, err := p.parseGraphReference(); return err },
		"procedure reference":     func(p *parser) error { _, err := p.parseProcedureReference(); return err },
	})
}

func TestParsePrimitiveCatalogModifyingStatement(t *testing.T) {
	testProduction(t, (*parser).parsePrimitiveCatalogModifyingStatement, []productionCase{
		{name: "create schema", src: "CREATE SCHEMA /s", err: `1:1: ISO production <create schema statement> is not implemented`},
		{name: "drop schema", src: "DROP SCHEMA /s", err: `1:1: ISO production <drop schema statement> is not implemented`},
		{name: "create graph", src: "CREATE GRAPH g ANY", err: `1:1: ISO production <create graph statement> is not implemented`},
		{name: "drop graph", src: "DROP GRAPH g", err: `1:1: ISO production <drop graph statement> is not implemented`},
		{name: "neither", src: "MATCH", err: `1:1: syntax error: found "MATCH", expected CREATE or DROP`},
	})
	testProduction(t, (*parser).parseLinearCatalogModifyingStatement, []productionCase{
		{name: "first fails", src: "CREATE SCHEMA /s", err: `1:1: ISO production <create schema statement> is not implemented`},
	})
	testProduction(t, (*parser).parseSimpleCatalogModifyingStatement, []productionCase{
		{name: "primitive", src: "DROP TABLE t", err: `1:6: syntax error: found "TABLE", expected SCHEMA, PROPERTY or GRAPH`},
	})
}

// TestPrimitiveAhead pins which statement each CREATE and DROP opens, and so
// which area's parse function it goes to.
func TestPrimitiveAhead(t *testing.T) {
	for _, c := range []struct{ src, want, err string }{
		{src: "CREATE SCHEMA /s", want: "create schema statement"},
		{src: "DROP SCHEMA /s", want: "drop schema statement"},
		{src: "CREATE GRAPH g ANY", want: "create graph statement"},
		{src: "CREATE PROPERTY GRAPH g ANY", want: "create graph statement"},
		{src: "CREATE OR REPLACE GRAPH g ANY", want: "create graph statement"},
		{src: "CREATE GRAPH IF NOT EXISTS TYPE ANY", want: "create graph statement"},
		{src: "CREATE GRAPH TYPE g {}", want: "create graph type statement"},
		{src: "create or replace property graph type g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE IF NOT EXISTS g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE `t` {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE /s/g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE ../g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE .g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE HOME_SCHEMA/g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE CURRENT_SCHEMA/g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE $$p/g {}", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE g AS COPY OF h", want: "create graph type statement"},
		{src: "CREATE GRAPH TYPE ANY", want: "create graph statement"},
		{src: "CREATE GRAPH TYPE :: ANY", want: "create graph statement"},
		{src: "CREATE GRAPH TYPE TYPED g", want: "create graph statement"},
		{src: "CREATE GRAPH TYPE {}", want: "create graph statement"},
		{src: "CREATE GRAPH TYPE LIKE g", want: "create graph statement"},
		{src: "DROP GRAPH TYPE t", want: "drop graph type statement"},
		{src: "DROP PROPERTY GRAPH TYPE IF EXISTS t", want: "drop graph type statement"},
		{src: "DROP GRAPH TYPE", want: "drop graph statement"},
		{src: "DROP GRAPH TYPE NEXT DROP GRAPH g", want: "drop graph statement"},
		{src: "DROP PROPERTY GRAPH g", want: "drop graph statement"},
		{src: "DROP OR REPLACE GRAPH g", err: `1:6: syntax error: found "OR", expected SCHEMA, PROPERTY or GRAPH`},
		{src: "CREATE TABLE t", err: `1:8: syntax error: found "TABLE", expected SCHEMA, PROPERTY, GRAPH or OR`},
		{src: "CREATE OR GRAPH", err: `1:8: syntax error: found "OR", expected SCHEMA, PROPERTY, GRAPH or OR`},
		{src: "CREATE", err: `1:7: syntax error: found end of input, expected SCHEMA, PROPERTY, GRAPH or OR`},
		{src: "CREATE PROPERTY #", err: `1:17: syntax error: character cannot begin a token: found "#"`},
		{src: "MATCH", err: `1:1: syntax error: found "MATCH", expected CREATE or DROP`},
	} {
		p, err := newParser([]byte(c.src), nil)
		require.NoError(t, err)
		got, err := p.primitiveAhead()
		if c.err != "" {
			require.EqualError(t, err, c.err, "%q", c.src)
			continue
		}
		require.NoError(t, err, "%q", c.src)
		require.Equal(t, c.want, got, "%q", c.src)
		require.Equal(t, 1, p.pos().Column, "%q: primitiveAhead consumes nothing", c.src)
	}
}
