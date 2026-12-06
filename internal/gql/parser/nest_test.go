package parser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area NEST's tests, and its registration with the ISO production gate
// (gate_test.go). Area NEST owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.
//
// A row that parses an element runs on into area NODE or EDGE and pins their
// tree under its own. Which of the two each element goes to is pinned by
// TestParenthesizedElement.

func init() {
	registerArea(gateArea{name: "NEST", bead: "gqlc-ie2fj.2.2", files: []string{"nest.go"}, absentRatchet: 0})
}

func TestParseNestedGraphTypeSpecification(t *testing.T) {
	testProduction(t, (*parser).parseNestedGraphTypeSpecification, []productionCase{
		{name: "no brace", src: "(a)", err: `1:1: syntax error: found "(", expected "{"`},
		{name: "empty", src: "{}", err: `1:2: syntax error: found "}", expected <element type specification>`},
		{name: "unclosed", src: "{", err: `1:2: syntax error: found end of input, expected <element type specification>`},
		{name: "not an element", src: "{\n  a }", err: `2:3: syntax error: found "a", expected <element type specification>`},
		{name: "nodes and an edge", src: "{(a :A), (b :B), (a)-[:E]->(b)}", want: `
			NestedGraphTypeSpecification @1:1
			  Body: ElementTypeList @1:2
			    Elements: [3]
			      [0] NodeTypePattern @1:2
			        Alias: Identifier @1:3
			          Name: "a"
			          Form: regular
			        Filler: NodeTypeLabelSet @1:5
			          LabelSet: LabelSetPhraseIsOrColon @1:5
			            IsOrColon: IsOrColon @1:5
			            Labels: LabelSetSpecification @1:6
			              Names: [1]
			                [0] Identifier @1:6
			                  Name: "A"
			                  Form: regular
			      [1] NodeTypePattern @1:10
			        Alias: Identifier @1:11
			          Name: "b"
			          Form: regular
			        Filler: NodeTypeLabelSet @1:13
			          LabelSet: LabelSetPhraseIsOrColon @1:13
			            IsOrColon: IsOrColon @1:13
			            Labels: LabelSetSpecification @1:14
			              Names: [1]
			                [0] Identifier @1:14
			                  Name: "B"
			                  Form: regular
			      [2] EdgeTypePattern @1:18
			        Endpoints: EdgeTypePatternPointingRight @1:18
			          Source: NodeTypeReferenceAlias @1:18
			            Alias: Identifier @1:19
			              Name: "a"
			              Form: regular
			          Arc: ArcTypePointingRight @1:21
			            Filler: EdgeTypeLabelSet @1:23
			              LabelSet: LabelSetPhraseIsOrColon @1:23
			                IsOrColon: IsOrColon @1:23
			                Labels: LabelSetSpecification @1:24
			                  Names: [1]
			                    [0] Identifier @1:24
			                      Name: "E"
			                      Form: regular
			          Destination: NodeTypeReferenceAlias @1:28
			            Alias: Identifier @1:29
			              Name: "b"
			              Form: regular
		`},
		{name: "no comma after the last", src: "{(a), }", err: `1:7: syntax error: found "}", expected <element type specification>`},
		{name: "elements need a comma", src: "{(a) (b)}", err: `1:6: syntax error: found "(", expected "}"`},
		{name: "the brace counts toward the depth", src: "{(a)}", opts: []Option{MaxDepth(1)}, err: `1:2: syntax error: brackets nested too deep: found "("`},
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

// TestParenthesizedElement pins which <element type specification>
// alternative an element that opens with ( turns out to be, and so whether it
// is area NODE's or area EDGE's: the node type pattern the parenthesis opens,
// unless an arc follows it, when it is an edge type pattern's first node type
// reference (parenthesizedElementType).
func TestParenthesizedElement(t *testing.T) {
	const node, edge = "*ast.NodeTypePattern", "*ast.EdgeTypePattern"
	for _, c := range []struct{ src, want string }{
		{"(a :Person)", node},
		{"()", node},
		{"(a :P {name STRING(10)}), (b)", node},
		{"(a) , (b)-[:E]->(c)", node},
		{"(a)-[:E]->(b)", edge},
		{"(a)<-[:E]-(b)", edge},
		{"(a)~[:E]~(b)", edge},
		{"()-[:E]->()", edge},
		{"(:P {v DECIMAL(10, 2)})-[:E]->(b)", edge},
		{"(:P {p STRING(3)}) -[:E {q INT}]-> (:Q)", edge},
		{"(LABEL)-[:E]->(b)", edge},
	} {
		p, err := newParser([]byte(c.src), nil)
		mustNoError(t, err)
		got, err := p.parseElementTypeSpecification()
		mustNoError(t, err, "%q", c.src)
		mustEqual(t, c.want, fmt.Sprintf("%T", got), "%q", c.src)
		mustTrue(t, p.atSymbol(",") || p.tok().kind == tokEOF, "%q: the element is read whole", c.src)
	}
	testProduction(t, (*parser).parseElementTypeSpecification, []productionCase{
		{name: "an edge reference by alias", src: "(a)-[:E]->(b)", want: `
			EdgeTypePattern @1:1
			  Endpoints: EdgeTypePatternPointingRight @1:1
			    Source: NodeTypeReferenceAlias @1:1
			      Alias: Identifier @1:2
			        Name: "a"
			        Form: regular
			    Arc: ArcTypePointingRight @1:4
			      Filler: EdgeTypeLabelSet @1:6
			        LabelSet: LabelSetPhraseIsOrColon @1:6
			          IsOrColon: IsOrColon @1:6
			          Labels: LabelSetSpecification @1:7
			            Names: [1]
			              [0] Identifier @1:7
			                Name: "E"
			                Form: regular
			    Destination: NodeTypeReferenceAlias @1:11
			      Alias: Identifier @1:12
			        Name: "b"
			        Form: regular`},
		{name: "a pointing-left edge's first reference is its destination", src: "()<-[:E]-(:A)", want: `
			EdgeTypePattern @1:1
			  Endpoints: EdgeTypePatternPointingLeft @1:1
			    Destination: NodeTypeReferenceFiller @1:1
			    Arc: ArcTypePointingLeft @1:3
			      Filler: EdgeTypeLabelSet @1:6
			        LabelSet: LabelSetPhraseIsOrColon @1:6
			          IsOrColon: IsOrColon @1:6
			          Labels: LabelSetSpecification @1:7
			            Names: [1]
			              [0] Identifier @1:7
			                Name: "E"
			                Form: regular
			    Source: NodeTypeReferenceFiller @1:10
			      Filler: NodeTypeLabelSet @1:11
			        LabelSet: LabelSetPhraseIsOrColon @1:11
			          IsOrColon: IsOrColon @1:11
			          Labels: LabelSetSpecification @1:12
			            Names: [1]
			              [0] Identifier @1:12
			                Name: "A"
			                Form: regular`},
		{
			name: "an edge's reference holds an alias or a filler, not both", src: "(a :L)-[:E]->(b)",
			err: `1:2: syntax error: found "a", expected <node type filler>`,
		},
		{
			name: "an unclosed parenthesis is a node type pattern's to report", src: "(a",
			err: `1:3: syntax error: found end of input, expected <node type filler> or ")"`,
		},
		{
			name: "a lexical error inside is reported where it is", src: "(a #",
			err: `1:4: syntax error: character cannot begin a token: found "#"`,
		},
		{name: "an arc after nothing", src: "-[", err: `1:1: syntax error: found "-[", expected <element type specification>`},
		{name: "a close brace", src: "}", err: `1:1: syntax error: found "}", expected <element type specification>`},
		{name: "end of input", src: "", err: `1:1: syntax error: found end of input, expected <element type specification>`},
	})
}

// TestElementReadsNoFurtherThanItsParse holds an element to reading no token
// past where its parse stops, whether it opens with ( or with an edge's
// synonym (bd gqlc-ie2fj.2.28): a graph type refused near its
// start is not lexed to its end first. Each input is the shape of bd
// gqlc-ie2fj.2.22's blow-up rows at about 256 KiB, which failed at a byte
// under 800 after lexing and buffering the whole input (150 ms, ~260 B
// allocated per input byte).
func TestElementReadsNoFurtherThanItsParse(t *testing.T) {
	const size = 256 << 10
	for _, c := range []struct{ name, head, unit, tail string }{
		{"union in ANY", "{ (:A {a :: ANY<", "INT | ", "INT>}) }"},
		{"bare union", "{ (:A {a :: ", "INT|", "INT}) }"},
		{"nested list", "{ (:A {a :: ", "LIST<", "INT}) }"},
		{"nested node reference", "{ (:A {a :: ", "(:B {b :: ", "INT}) }"},
		{"edge after a synonym", "{ EDGE e (:A {a :: ", "INT|", "INT})-[:E]->(b) }"},
		{"kinded edge named CONNECTING", "{ DIRECTED EDGE TYPE CONNECTING (:A {a :: ", "INT|", "INT})-[:E]->(b) }"},
	} {
		src := []byte(c.head + strings.Repeat(c.unit, (size-len(c.head)-len(c.tail))/len(c.unit)) + c.tail)
		p, err := newParser(src, nil)
		mustNoError(t, err)
		_, err = p.parseNestedGraphTypeSpecification()
		mustErrorIs(t, p.finish(err), ErrTooDeep, c.name)
		mustTrue(t, p.lx.off < 4<<10, "%s: the lexer read %d of %d bytes for a parse that stopped near the start", c.name, p.lx.off, len(src))
	}
}

// TestParenthesizedEdgeMatchesEdge holds an edge type pattern that opens with
// a parenthesis to the same tree whichever way it is reached: through area
// NEST's parenthesizedElementType, which reads the first parenthesis as a node
// type pattern, or through area EDGE's parseEdgeTypeSpecification, which reads
// it as a node type reference. Only the first reference is read differently;
// everything after the arc is EDGE's edgeTypePatternEndpointsAfter on both.
//
// That holds for input both accept. Input both refuse may be refused at
// another position as well as in other words, since a node type pattern and
// a node type reference read a bad parenthesis differently
// (parenthesizedElementType's decision); the refused rows pin each path's
// error, so a change that moves either is seen. They are a record of the
// shapes measured, not a census of where the two differ.
func TestParenthesizedEdgeMatchesEdge(t *testing.T) {
	for _, src := range []string{
		"()-[:E]->()",
		"(a)-[:E]->(b)",
		"(LABEL)-[:E]->(b)",
		"(a)<-[:E]-(b)",
		"(a)~[:E]~(b)",
		"(:A)-[:E {p INT}]->(:B)",
		"(IS A & B)<-[LABEL E]-(b)",
		"(LABELS A & B {p STRING(3)})~[=> :E]~(b)",
		"(=> :A {p :: (:B)-[:E]->(c)})-[:E]->(b)",
		"(IMPLIES)-[=>]->()",
		"({})-[{}]->({})",
	} {
		got := dumpOrError(t, src, (*parser).parseElementTypeSpecification)
		want := dumpOrError(t, src, (*parser).parseEdgeTypeSpecification)
		mustTrue(t, !strings.HasPrefix(want, "refused: "), "%q: EDGE refuses it: %s", src, want)
		mustEqual(t, want, got, "%q", src)
	}
	for _, c := range []struct{ src, edge, nest string }{
		// The same refusal.
		{"(a :L)-[:E]->(b)", `1:2: syntax error: found "a", expected <node type filler>`, `1:2: syntax error: found "a", expected <node type filler>`},
		{"(a)-[:E]->", `1:11: syntax error: found end of input, expected "("`, `1:11: syntax error: found end of input, expected "("`},
		{"(a)-[:E]-(b)", `1:8: syntax error: found "]-", expected "]->"`, `1:8: syntax error: found "]-", expected "]->"`},
		// Same position, other words.
		{"(`a`)-[:E]->(b)", "1:2: syntax error: found \"`a`\", expected <node type filler>", "1:2: syntax error: found \"`a`\", expected <local node type alias>, <node type filler> or \")\""},
		// Another position (review of PR #3270, round 2, finding 1).
		{"(a b)-[:E]->(b)", `1:2: syntax error: found "a", expected <node type filler>`, `1:4: syntax error: found "b", expected <node type filler> or ")"`},
		{"(LABEL LABEL x)-[:E]->(b)", `1:14: syntax error: found "x", expected ")"`, `1:2: syntax error: found "LABEL", expected <node type filler>`},
		{"(a", `1:2: syntax error: found "a", expected <node type filler>`, `1:3: syntax error: found end of input, expected <node type filler> or ")"`},
	} {
		mustEqual(t, "refused: "+c.edge, dumpOrError(t, c.src, (*parser).parseEdgeTypeSpecification), "EDGE %q", c.src)
		mustEqual(t, "refused: "+c.nest, dumpOrError(t, c.src, (*parser).parseElementTypeSpecification), "NEST %q", c.src)
	}
}

func dumpOrError[N ast.Node](t *testing.T, src string, parse func(*parser) (N, error)) string {
	t.Helper()
	p, err := newParser([]byte(src), nil)
	mustNoError(t, err)
	n, err := parse(p)
	if err = p.finish(err); err != nil {
		return "refused: " + err.Error()
	}
	mustEqual(t, tokEOF, p.tok().kind, "%q: read whole", src)
	return ast.Dump(n)
}
