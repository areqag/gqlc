package parser

import "testing"

// Area NEST's tests, and its registration with the ISO production gate
// (gate_test.go). Area NEST owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.
//
// A row that parses an element runs on into area NODE or EDGE and names their
// stubs in pending (productionCase). Which of the two each element goes to is
// pinned on lookahead alone, by TestElementTypeAhead.

func init() {
	registerArea(gateArea{name: "NEST", bead: "gqlc-ie2fj.2.2", files: []string{"nest.go"}, absentRatchet: 0})
}

func TestParseNestedGraphTypeSpecification(t *testing.T) {
	testProduction(t, (*parser).parseNestedGraphTypeSpecification, []productionCase{
		{name: "no brace", src: "(a)", err: `1:1: syntax error: found "(", expected "{"`},
		{name: "empty", src: "{}", err: `1:2: syntax error: found "}", expected <element type specification>`},
		{name: "unclosed", src: "{", err: `1:2: syntax error: found end of input, expected <element type specification>`},
		{name: "not an element", src: "{\n  a }", err: `2:3: syntax error: found "a", expected <element type specification>`},
		{
			name: "nodes and an edge", src: "{(a :A), (b :B), (a)-[:E]->(b)}",
			pending: []string{
				"1:2: ISO production <node type specification> is not implemented",
				"1:18: ISO production <edge type specification> is not implemented",
			},
			want: `
				NestedGraphTypeSpecification @1:1
				  Body: ElementTypeList @1:2
				    Elements: [3]
			`,
		},
		{
			name: "no comma after the last", src: "{(a), }",
			pending: []string{"1:2: ISO production <node type specification> is not implemented"},
			err:     `1:7: syntax error: found "}", expected <element type specification>`,
		},
		{
			name: "elements need a comma", src: "{(a) (b)}",
			pending: []string{"1:2: ISO production <node type specification> is not implemented"},
			err:     `1:6: syntax error: found "(", expected "}"`,
		},
		{
			name: "the brace counts toward the depth", src: "{(a)}", opts: []Option{MaxDepth(1)},
			pending: []string{"1:2: ISO production <node type specification> is not implemented"},
			errAt:   "1:2",
		},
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
		mustNoError(t, err)
		got, err := p.elementTypeAhead()
		mustNoError(t, err, "%q", src)
		mustEqual(t, want, got, "%q", src)
		mustEqual(t, 1, p.pos().Column, "%q: elementTypeAhead consumes nothing", src)
	}
	for src, want := range map[string]string{
		"":   `1:1: syntax error: found end of input, expected <element type specification>`,
		"}":  `1:1: syntax error: found "}", expected <element type specification>`,
		"-[": `1:1: syntax error: found "-[", expected <element type specification>`,
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		_, err = p.elementTypeAhead()
		mustErrorText(t, err, want, "%q", src)
	}
}
