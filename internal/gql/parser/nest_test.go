package parser

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Area NEST's tests, and its registration with the ISO production gate
// (gate_test.go). Area NEST owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.
//
// A row here ends inside area NEST, so the rows hold whatever order areas NODE
// and EDGE land in: a row that parsed an element would end in one of theirs.
// Which of the two each element goes to is pinned on lookahead alone, by
// TestElementTypeAhead.

func init() {
	registerArea(gateArea{name: "NEST", bead: "gqlc-ie2fj.2.2", files: []string{"nest.go"}, absentRatchet: 0})
}

func TestParseNestedGraphTypeSpecification(t *testing.T) {
	testProduction(t, (*parser).parseNestedGraphTypeSpecification, []productionCase{
		{name: "no brace", src: "(a)", err: `1:1: syntax error: found "(", expected "{"`},
		{name: "empty", src: "{}", err: `1:2: syntax error: found "}", expected <element type specification>`},
		{name: "unclosed", src: "{", err: `1:2: syntax error: found end of input, expected <element type specification>`},
		{name: "not an element", src: "{\n  a }", err: `2:3: syntax error: found "a", expected <element type specification>`},
	})
	testProduction(t, (*parser).parseGraphTypeSpecificationBody, []productionCase{
		{name: "empty", src: "", err: `1:1: syntax error: found end of input, expected <element type specification>`},
	})
	testProduction(t, (*parser).parseElementTypeList, []productionCase{
		{name: "leading comma", src: ", (a)", err: `1:1: syntax error: found ",", expected <element type specification>`},
	})
	testProduction(t, (*parser).parseElementTypeSpecification, []productionCase{
		{name: "label alone", src: ":L", err: `1:1: syntax error: found ":", expected <element type specification>`},
	})
}

// TestElementTypeAhead pins which <element type specification> alternative
// each element opens, and so whether it goes to area NODE or area EDGE.
func TestElementTypeAhead(t *testing.T) {
	const node, edge = "node type specification", "edge type specification"
	for src, want := range map[string]string{
		"NODE Person":                          node,
		"vertex TYPE Person (a)":               node,
		"(a :Person)":                          node,
		"()":                                   node,
		"(a :P {name STRING(10)}), (b)":        node,
		"(a) , (b)-[:E]->(c)":                  node,
		"(a":                                   node,
		"(a #":                                 node,
		"EDGE KNOWS CONNECTING (a -> b)":       edge,
		"relationship KNOWS":                   edge,
		"DIRECTED EDGE KNOWS":                  edge,
		"UNDIRECTED EDGE KNOWS":                edge,
		"(a)-[:E]->(b)":                        edge,
		"(a)<-[:E]-(b)":                        edge,
		"(a)~[:E]~(b)":                         edge,
		"(:P {v DECIMAL(10, 2)})-[:E]->(b)":    edge,
		"( (a) )-[:E]->(b)":                    edge,
		"(a :P {p STRING(3)}) -[:E {q INT}]->": edge,
	} {
		p, err := newParser([]byte(src), nil)
		require.NoError(t, err)
		got, err := p.elementTypeAhead()
		require.NoError(t, err, "%q", src)
		require.Equal(t, want, got, "%q", src)
		require.Equal(t, 1, p.pos().Column, "%q: elementTypeAhead consumes nothing", src)
	}
	for src, want := range map[string]string{
		"":   `1:1: syntax error: found end of input, expected <element type specification>`,
		"}":  `1:1: syntax error: found "}", expected <element type specification>`,
		"-[": `1:1: syntax error: found "-[", expected <element type specification>`,
	} {
		p, err := newParser([]byte(src), nil)
		require.NoError(t, err)
		_, err = p.elementTypeAhead()
		require.EqualError(t, err, want, "%q", src)
	}
}
