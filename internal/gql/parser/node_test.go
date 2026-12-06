package parser

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area NODE's tests, and its registration with the ISO production gate
// (gate_test.go). Area NODE owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "NODE", bead: "gqlc-ie2fj.2.4", files: []string{"node.go"}, absentRatchet: 0})
}

// The golden rows below end inside area NODE, or in the foundation's names and
// <implies>, so they hold whatever order the other areas land in. Rows that
// reach area LABEL's <label set phrase> or <property types specification> are
// dispatch rows (testNodeDispatch), which pin where this area hands over.

func TestParseNodeSynonym(t *testing.T) {
	testProduction(t, (*parser).parseNodeSynonym, []productionCase{
		{name: "node", src: "NODE", want: `
			NodeSynonym @1:1
		`},
		{name: "vertex any case", src: " Vertex", want: `
			NodeSynonym @1:2
			  Vertex: true
		`},
		{name: "edge is not one", src: "EDGE", err: `1:1: syntax error: found "EDGE", expected NODE or VERTEX`},
		{name: "end of input", src: "", err: `1:1: syntax error: found end of input, expected NODE or VERTEX`},
	})
}

func TestParseNodeTypeSpecification(t *testing.T) {
	testProduction(t, (*parser).parseNodeTypeSpecification, []productionCase{
		{name: "empty pattern", src: "()", want: `
			NodeTypePattern @1:1
		`},
		{name: "pattern with alias", src: "(n)", want: `
			NodeTypePattern @1:1
			  Alias: Identifier @1:2
			    Name: "n"
			    Form: regular
		`},
		{name: "pattern with head", src: "NODE Person ()", want: `
			NodeTypePattern @1:1
			  Synonym: NodeSynonym @1:1
			  Name: Identifier @1:6
			    Name: "Person"
			    Form: regular
		`},
		{name: "pattern with TYPE", src: "VERTEX TYPE \"P\" (p IMPLIES)", want: `
			NodeTypePattern @1:1
			  Synonym: NodeSynonym @1:1
			    Vertex: true
			  Type: true
			  Name: Identifier @1:13
			    Name: "P"
			    Form: double-quoted
			  Alias: Identifier @1:18
			    Name: "p"
			    Form: regular
			  Filler: NodeTypeKeyedFiller @1:20
			    Key: NodeTypeKeyLabelSet @1:20
			      Implies: Implies @1:20
			        Keyword: true
		`},
		{name: "pattern named TYPE", src: "NODE TYPE ()", want: `
			NodeTypePattern @1:1
			  Synonym: NodeSynonym @1:1
			  Name: Identifier @1:6
			    Name: "TYPE"
			    Form: regular
		`},
		{name: "pattern TYPE named TYPE", src: "NODE TYPE TYPE ()", want: `
			NodeTypePattern @1:1
			  Synonym: NodeSynonym @1:1
			  Type: true
			  Name: Identifier @1:11
			    Name: "TYPE"
			    Form: regular
		`},
		{name: "phrase", src: "NODE Person", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Filler: NodeTypePhraseFiller @1:6
			    Name: Identifier @1:6
			      Name: "Person"
			      Form: regular
		`},
		{name: "phrase with TYPE and alias", src: "node type Person as p", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Type: true
			  Filler: NodeTypePhraseFiller @1:11
			    Name: Identifier @1:11
			      Name: "Person"
			      Form: regular
			  Alias: Identifier @1:21
			    Name: "p"
			    Form: regular
		`},
		{name: "phrase named TYPE", src: "VERTEX TYPE AS t", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			    Vertex: true
			  Filler: NodeTypePhraseFiller @1:8
			    Name: Identifier @1:8
			      Name: "TYPE"
			      Form: regular
			  Alias: Identifier @1:16
			    Name: "t"
			    Form: regular
		`},
		{name: "phrase named TYPE alone", src: "NODE TYPE", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Filler: NodeTypePhraseFiller @1:6
			    Name: Identifier @1:6
			      Name: "TYPE"
			      Form: regular
		`},
		{name: "phrase named NODE", src: "NODE NODE", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Filler: NodeTypePhraseFiller @1:6
			    Name: Identifier @1:6
			      Name: "NODE"
			      Form: regular
		`},
		{name: "phrase filler alone", src: "NODE =>", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Filler: NodeTypePhraseFiller @1:6
			    Filler: NodeTypeKeyedFiller @1:6
			      Key: NodeTypeKeyLabelSet @1:6
			        Implies: Implies @1:6
		`},
		{name: "phrase name filler alias", src: "NODE TYPE P => AS p", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Type: true
			  Filler: NodeTypePhraseFiller @1:11
			    Name: Identifier @1:11
			      Name: "P"
			      Form: regular
			    Filler: NodeTypeKeyedFiller @1:13
			      Key: NodeTypeKeyLabelSet @1:13
			        Implies: Implies @1:13
			  Alias: Identifier @1:19
			    Name: "p"
			    Form: regular
		`},
		{name: "phrase named LABEL", src: "NODE LABEL", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Filler: NodeTypePhraseFiller @1:6
			    Name: Identifier @1:6
			      Name: "LABEL"
			      Form: regular
		`},
		{name: "alias LABEL", src: "(LABEL)", want: `
			NodeTypePattern @1:1
			  Alias: Identifier @1:2
			    Name: "LABEL"
			    Form: regular
		`},
		{name: "alias LABELS then key", src: "(LABELS =>)", want: `
			NodeTypePattern @1:1
			  Alias: Identifier @1:2
			    Name: "LABELS"
			    Form: regular
			  Filler: NodeTypeKeyedFiller @1:9
			    Key: NodeTypeKeyLabelSet @1:9
			      Implies: Implies @1:9
		`},

		{name: "neither", src: "EDGE E", err: `1:1: syntax error: found "EDGE", expected "(", NODE or VERTEX`},
		{name: "end of input", src: "", err: `1:1: syntax error: found end of input, expected "(", NODE or VERTEX`},
		{name: "synonym alone", src: "NODE", err: `1:5: syntax error: found end of input, expected <node type phrase filler>`},
		{name: "synonym then paren is no pattern", src: "NODE ()", err: `1:6: syntax error: found "(", expected <node type phrase filler>`},
		{name: "reserved name", src: "NODE AS x", err: `1:6: syntax error: found "AS", expected <node type phrase filler>`},
		{name: "phrase alias missing", src: "NODE P AS", err: `1:10: syntax error: found end of input, expected <local node type alias>`},
		{name: "phrase alias delimited", src: "NODE P AS `p`", err: "1:11: syntax error: found \"`p`\", expected <local node type alias>"},
		{name: "phrase junk after name", src: "NODE P Q", err: `1:8: syntax error: found "Q", expected end of input`},
		{name: "pattern unclosed", src: "(", err: `1:2: syntax error: found end of input, expected <local node type alias>, <node type filler> or ")"`},
		{name: "pattern reserved alias", src: "(AS)", err: `1:2: syntax error: found "AS", expected <local node type alias>, <node type filler> or ")"`},
		{name: "pattern delimited alias", src: "(\"n\")", err: `1:2: syntax error: found "\"n\"", expected <local node type alias>, <node type filler> or ")"`},
		{name: "pattern two aliases", src: "(x y)", err: `1:4: syntax error: found "y", expected <node type filler> or ")"`},
		{name: "pattern unclosed after filler", src: "(x =>", err: `1:6: syntax error: found end of input, expected ")"`},
	})
}

func TestParseNodeTypeFiller(t *testing.T) {
	testProduction(t, (*parser).parseNodeTypeFiller, []productionCase{
		{name: "implies", src: "=>", want: `
			NodeTypeKeyedFiller @1:1
			  Key: NodeTypeKeyLabelSet @1:1
			    Implies: Implies @1:1
		`},
		{name: "IMPLIES", src: "implies", want: `
			NodeTypeKeyedFiller @1:1
			  Key: NodeTypeKeyLabelSet @1:1
			    Implies: Implies @1:1
			      Keyword: true
		`},
		{name: "name is no filler", src: "P", err: `1:1: syntax error: found "P", expected <node type filler>`},
		{name: "LABEL without name", src: "LABEL =>", err: `1:1: syntax error: found "LABEL", expected <node type filler>`},
		{name: "two implies", src: "=> =>", err: `1:4: syntax error: found "=>", expected end of input`},
	})
}

func TestParseNodeTypePhraseFiller(t *testing.T) {
	testProduction(t, (*parser).parseNodeTypePhraseFiller, []productionCase{
		{name: "delimited name", src: "`P`", want: `
			NodeTypePhraseFiller @1:1
			  Name: Identifier @1:1
			    Name: "P"
			    Form: accent-quoted
		`},
		{name: "nothing", src: ")", err: `1:1: syntax error: found ")", expected <node type phrase filler>`},
	})
}

func TestParseNodeTypePattern(t *testing.T) {
	testProduction(t, (*parser).parseNodeTypePattern, []productionCase{
		{name: "head name missing", src: "NODE (", err: `1:6: syntax error: found "(", expected <node type name>`},
		{name: "no paren", src: "x", err: `1:1: syntax error: found "x", expected "("`},
	})
}

func TestParseNodeTypePhrase(t *testing.T) {
	testProduction(t, (*parser).parseNodeTypePhrase, []productionCase{
		{name: "no synonym", src: "(", err: `1:1: syntax error: found "(", expected NODE or VERTEX`},
	})
}

func TestParseNodeTypeKeyLabelSet(t *testing.T) {
	testProduction(t, (*parser).parseNodeTypeKeyLabelSet, []productionCase{
		{name: "implies alone", src: "=>", want: `
			NodeTypeKeyLabelSet @1:1
			  Implies: Implies @1:1
		`},
		{name: "neither", src: "{", err: `1:1: syntax error: found "{", expected <label set phrase>, "=>" or IMPLIES`},
	})
}

func TestParseNodeTypeImpliedContent(t *testing.T) {
	testProduction(t, (*parser).parseNodeTypeImpliedContent, []productionCase{
		{name: "implies is not content", src: "=>", err: `1:1: syntax error: found "=>", expected <node type label set> or <node type property types>`},
	})
}

func TestParseLocalNodeTypeAlias(t *testing.T) {
	testProduction(t, (*parser).parseLocalNodeTypeAlias, []productionCase{
		{name: "regular", src: "VERTEX", want: `
			Identifier @1:1
			  Name: "VERTEX"
			  Form: regular
		`},
		{name: "delimited", src: `"n"`, err: `1:1: syntax error: found "\"n\"", expected <local node type alias>`},
	})
}

// nodeDispatchCase is a row whose source reaches area LABEL's <label set
// phrase> or <property types specification>. While that production is
// unimplemented, the parse must report it unimplemented exactly at, which pins
// the token this area handed over at and so which reading it chose. Once area
// LABEL (or a later area below it) lands, the parse either succeeds, and check
// pins the reading on the tree, or stops at a later unimplemented production.
type nodeDispatchCase[N ast.Node] struct {
	name    string
	src     string
	reaches string
	at      ast.Pos
	check   func(is *require.Assertions, n N)
}

func testNodeDispatch[N ast.Node](t *testing.T, parse func(*parser) (N, error), cases []nodeDispatchCase[N]) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, err := newParser([]byte(c.src), nil)
			require.NoError(t, err)
			n, err := parse(p)
			err = p.finish(err)
			if err == nil {
				require.True(t, p.atEOF(), "parse stopped short at %s", p.tok().describe())
				c.check(require.New(t), n)
				return
			}
			var u ErrUnimplemented
			require.ErrorAs(t, err, &u, "want an unimplemented production")
			if u.Production == c.reaches {
				require.Equal(t, c.at, u.Pos, "where <%s> was reached", c.reaches)
				return
			}
			require.Greater(t, u.Pos.Offset, c.at.Offset, "a later area's production must lie past the handover: %v", err)
		})
	}
}

// col is the position of column c of a one-line source.
func nodeCol(c int) ast.Pos { return ast.Pos{Offset: c - 1, Line: 1, Column: c} }

const (
	nodeReachesLabels = "label set phrase"
	nodeReachesProps  = "property types specification"
)

func nodePattern(is *require.Assertions, n ast.NodeTypeSpecification) *ast.NodeTypePattern {
	pat, ok := n.(*ast.NodeTypePattern)
	is.True(ok, "want a NodeTypePattern, got %T", n)
	return pat
}

func nodePhrase(is *require.Assertions, n ast.NodeTypeSpecification) *ast.NodeTypePhrase {
	ph, ok := n.(*ast.NodeTypePhrase)
	is.True(ok, "want a NodeTypePhrase, got %T", n)
	return ph
}

func nodeImplied(is *require.Assertions, f ast.NodeTypeFiller) *ast.NodeTypeImpliedContent {
	c, ok := f.(*ast.NodeTypeImpliedContent)
	is.True(ok, "want a NodeTypeImpliedContent, got %T", f)
	return c
}

func nodeKeyed(is *require.Assertions, f ast.NodeTypeFiller) *ast.NodeTypeKeyedFiller {
	k, ok := f.(*ast.NodeTypeKeyedFiller)
	is.True(ok, "want a NodeTypeKeyedFiller, got %T", f)
	return k
}

func TestNodeTypeSpecificationDispatch(t *testing.T) {
	testNodeDispatch(t, (*parser).parseNodeTypeSpecification, []nodeDispatchCase[ast.NodeTypeSpecification]{
		{name: "pattern labels", src: "(:A)", reaches: nodeReachesLabels, at: nodeCol(2), check: func(is *require.Assertions, n ast.NodeTypeSpecification) {
			pat := nodePattern(is, n)
			is.Nil(pat.Alias)
			c := nodeImplied(is, pat.Filler)
			is.NotNil(c.LabelSet)
			is.Nil(c.PropertyTypes)
		}},
		{name: "pattern LABEL is a phrase", src: "(LABEL x)", reaches: nodeReachesLabels, at: nodeCol(2), check: func(is *require.Assertions, n ast.NodeTypeSpecification) {
			pat := nodePattern(is, n)
			is.Nil(pat.Alias)
			is.NotNil(nodeImplied(is, pat.Filler).LabelSet)
		}},
		{name: "pattern alias LABEL then phrase", src: "(LABEL LABEL x)", reaches: nodeReachesLabels, at: nodeCol(8), check: func(is *require.Assertions, n ast.NodeTypeSpecification) {
			pat := nodePattern(is, n)
			is.Equal("LABEL", pat.Alias.Name)
			is.NotNil(nodeImplied(is, pat.Filler).LabelSet)
		}},
		{name: "pattern alias LABELS then colon", src: "(LABELS :A)", reaches: nodeReachesLabels, at: nodeCol(9), check: func(is *require.Assertions, n ast.NodeTypeSpecification) {
			is.Equal("LABELS", nodePattern(is, n).Alias.Name)
		}},
		{name: "pattern property types", src: "(n {})", reaches: nodeReachesProps, at: nodeCol(4), check: func(is *require.Assertions, n ast.NodeTypeSpecification) {
			pat := nodePattern(is, n)
			is.Equal("n", pat.Alias.Name)
			c := nodeImplied(is, pat.Filler)
			is.Nil(c.LabelSet)
			is.NotNil(c.PropertyTypes)
			is.Equal(nodeCol(4), c.Pos)
		}},
		{name: "pattern key and content", src: "(n IS A => {})", reaches: nodeReachesLabels, at: nodeCol(4), check: func(is *require.Assertions, n ast.NodeTypeSpecification) {
			k := nodeKeyed(is, nodePattern(is, n).Filler)
			is.Equal(nodeCol(4), k.Pos)
			is.NotNil(k.Key.LabelSet)
			is.Equal(nodeCol(9), k.Key.Implies.Pos)
			is.Nil(k.ImpliedContent.LabelSet)
			is.NotNil(k.ImpliedContent.PropertyTypes)
		}},
		{name: "pattern labels then properties", src: "(:A {})", reaches: nodeReachesLabels, at: nodeCol(2), check: func(is *require.Assertions, n ast.NodeTypeSpecification) {
			c := nodeImplied(is, nodePattern(is, n).Filler)
			is.NotNil(c.LabelSet)
			is.NotNil(c.PropertyTypes)
		}},
		{name: "phrase TYPE then filler", src: "NODE TYPE {}", reaches: nodeReachesProps, at: nodeCol(11), check: func(is *require.Assertions, n ast.NodeTypeSpecification) {
			ph := nodePhrase(is, n)
			is.True(ph.Type)
			is.Nil(ph.Filler.Name)
		}},
		{name: "phrase named LABEL", src: "NODE LABEL :A", reaches: nodeReachesLabels, at: nodeCol(12), check: func(is *require.Assertions, n ast.NodeTypeSpecification) {
			is.Equal("LABEL", nodePhrase(is, n).Filler.Name.Name)
		}},
		{name: "phrase LABEL is a phrase", src: "NODE LABEL x", reaches: nodeReachesLabels, at: nodeCol(6), check: func(is *require.Assertions, n ast.NodeTypeSpecification) {
			is.Nil(nodePhrase(is, n).Filler.Name)
		}},
		{name: "phrase named LABEL then phrase", src: "NODE LABEL LABEL x", reaches: nodeReachesLabels, at: nodeCol(12), check: func(is *require.Assertions, n ast.NodeTypeSpecification) {
			is.Equal("LABEL", nodePhrase(is, n).Filler.Name.Name)
		}},
		{name: "phrase TYPE then LABEL phrase", src: "NODE TYPE LABEL x", reaches: nodeReachesLabels, at: nodeCol(11), check: func(is *require.Assertions, n ast.NodeTypeSpecification) {
			ph := nodePhrase(is, n)
			is.True(ph.Type)
			is.Nil(ph.Filler.Name)
		}},
		{name: "phrase name labels alias", src: "VERTEX P :A AS p", reaches: nodeReachesLabels, at: nodeCol(10), check: func(is *require.Assertions, n ast.NodeTypeSpecification) {
			ph := nodePhrase(is, n)
			is.Equal("P", ph.Filler.Name.Name)
			is.Equal("p", ph.Alias.Name)
		}},
		{name: "pattern head then properties", src: "NODE P (p {})", reaches: nodeReachesProps, at: nodeCol(11), check: func(is *require.Assertions, n ast.NodeTypeSpecification) {
			pat := nodePattern(is, n)
			is.Equal("P", pat.Name.Name)
			is.Equal("p", pat.Alias.Name)
		}},
	})
}

func TestNodeTypeFillerDispatch(t *testing.T) {
	testNodeDispatch(t, (*parser).parseNodeTypeFiller, []nodeDispatchCase[ast.NodeTypeFiller]{
		{name: "key then labels", src: "=> :A", reaches: nodeReachesLabels, at: nodeCol(4), check: func(is *require.Assertions, n ast.NodeTypeFiller) {
			k := nodeKeyed(is, n)
			is.Nil(k.Key.LabelSet)
			is.NotNil(k.ImpliedContent.LabelSet)
		}},
		{name: "properties alone", src: "{}", reaches: nodeReachesProps, at: nodeCol(1), check: func(is *require.Assertions, n ast.NodeTypeFiller) {
			is.NotNil(nodeImplied(is, n).PropertyTypes)
		}},
	})
	testNodeDispatch(t, (*parser).parseNodeTypeKeyLabelSet, []nodeDispatchCase[*ast.NodeTypeKeyLabelSet]{
		{name: "labels then implies", src: "LABELS A =>", reaches: nodeReachesLabels, at: nodeCol(1), check: func(is *require.Assertions, n *ast.NodeTypeKeyLabelSet) {
			is.NotNil(n.LabelSet)
			is.Equal(nodeCol(10), n.Implies.Pos)
		}},
	})
	testNodeDispatch(t, (*parser).parseNodeTypeImpliedContent, []nodeDispatchCase[*ast.NodeTypeImpliedContent]{
		{name: "labels", src: ":A", reaches: nodeReachesLabels, at: nodeCol(1), check: func(is *require.Assertions, n *ast.NodeTypeImpliedContent) {
			is.NotNil(n.LabelSet)
			is.Nil(n.PropertyTypes)
		}},
	})
	testNodeDispatch(t, (*parser).parseNodeTypeLabelSet, []nodeDispatchCase[ast.LabelSetPhrase]{
		{name: "label set phrase", src: "IS A", reaches: nodeReachesLabels, at: nodeCol(1), check: func(is *require.Assertions, n ast.LabelSetPhrase) {
			is.NotNil(n)
		}},
	})
	testNodeDispatch(t, (*parser).parseNodeTypePropertyTypes, []nodeDispatchCase[*ast.PropertyTypesSpecification]{
		{name: "property types", src: "{}", reaches: nodeReachesProps, at: nodeCol(1), check: func(is *require.Assertions, n *ast.PropertyTypesSpecification) {
			is.NotNil(n)
		}},
	})
}
