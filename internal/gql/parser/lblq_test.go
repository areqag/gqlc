package parser

import (
	"strconv"
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area LBLQ's tests, and its registration with the ISO production gate
// (gate_test.go). Area LBLQ owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "LBLQ", bead: "gqlc-ie2fj.6.8", files: []string{"lblq.go"}, absentRatchet: 0})
}

// Every row below ends inside area LBLQ or the foundation, so the rows hold
// whatever order the other areas land in, except the variable references,
// whose rows name area AGGL's stub in pending.

func TestParseLabelExpression(t *testing.T) {
	testProduction(t, (*parser).parseLabelExpression, []productionCase{
		{name: "label name", src: "A", want: `
			Identifier @1:1
			  Name: "A"
			  Form: regular
		`},
		{name: "delimited label name", src: "`a b`", want: `
			Identifier @1:1
			  Name: "a b"
			  Form: accent-quoted
		`},
		{name: "disjunction groups to the left", src: "A|B|C", want: `
			LabelDisjunction @1:1
			  Left: LabelDisjunction @1:1
			    Left: Identifier @1:1
			      Name: "A"
			      Form: regular
			    Right: Identifier @1:3
			      Name: "B"
			      Form: regular
			  Right: Identifier @1:5
			    Name: "C"
			    Form: regular
		`},
		{name: "conjunction groups to the left", src: "A & B & C", want: `
			LabelConjunction @1:1
			  Left: LabelConjunction @1:1
			    Left: Identifier @1:1
			      Name: "A"
			      Form: regular
			    Right: Identifier @1:5
			      Name: "B"
			      Form: regular
			  Right: Identifier @1:9
			    Name: "C"
			    Form: regular
		`},
		{name: "conjunction binds tighter on the left", src: "A&B|C", want: `
			LabelDisjunction @1:1
			  Left: LabelConjunction @1:1
			    Left: Identifier @1:1
			      Name: "A"
			      Form: regular
			    Right: Identifier @1:3
			      Name: "B"
			      Form: regular
			  Right: Identifier @1:5
			    Name: "C"
			    Form: regular
		`},
		{name: "conjunction binds tighter on the right", src: "A|B&C", want: `
			LabelDisjunction @1:1
			  Left: Identifier @1:1
			    Name: "A"
			    Form: regular
			  Right: LabelConjunction @1:3
			    Left: Identifier @1:3
			      Name: "B"
			      Form: regular
			    Right: Identifier @1:5
			      Name: "C"
			      Form: regular
		`},
		{name: "negation", src: "!A", want: `
			LabelNegation @1:1
			  Primary: Identifier @1:2
			    Name: "A"
			    Form: regular
		`},
		{name: "wildcard", src: "%", want: `
			WildcardLabel @1:1
		`},
		{name: "parentheses regroup", src: "(A|B)&!%", want: `
			LabelConjunction @1:1
			  Left: ParenthesizedLabelExpression @1:1
			    Expression: LabelDisjunction @1:2
			      Left: Identifier @1:2
			        Name: "A"
			        Form: regular
			      Right: Identifier @1:4
			        Name: "B"
			        Form: regular
			  Right: LabelNegation @1:7
			    Primary: WildcardLabel @1:8
		`},
		{name: "negated parentheses", src: "!(A)", want: `
			LabelNegation @1:1
			  Primary: ParenthesizedLabelExpression @1:2
			    Expression: Identifier @1:3
			      Name: "A"
			      Form: regular
		`},
		{name: "negation does not repeat", src: "!!A", err: `1:2: syntax error: found "!", expected <label name>, "%" or "("`},
		{name: "empty", src: "", err: `1:1: syntax error: found end of input, expected <label name>, "%", "(" or "!"`},
		{name: "disjunction without right", src: "A|", err: `1:3: syntax error: found end of input, expected <label name>, "%", "(" or "!"`},
		{name: "conjunction without right", src: "A&", err: `1:3: syntax error: found end of input, expected <label name>, "%", "(" or "!"`},
		{name: "disjunction without left", src: "|A", err: `1:1: syntax error: found "|", expected <label name>, "%", "(" or "!"`},
		{name: "juxtaposition is not an operator", src: "A B", err: `1:3: syntax error: found "B", expected end of input`},
		{name: "reserved word is no label name", src: "MATCH", err: `1:1: syntax error: found "MATCH", expected <label name>, "%", "(" or "!"`},
		{name: "unclosed parenthesis", src: "(A", err: `1:3: syntax error: found end of input, expected ")"`},
		{name: "parentheses count towards MaxDepth", src: "((A))", opts: []Option{MaxDepth(1)}, err: `1:2: syntax error: brackets nested too deep: found "("`},
	})
}

func TestParseLabelOperatorProductions(t *testing.T) {
	testProduction(t, (*parser).parseLabelDisjunction, []productionCase{
		{name: "disjunction", src: "A|%", want: `
			LabelDisjunction @1:1
			  Left: Identifier @1:1
			    Name: "A"
			    Form: regular
			  Right: WildcardLabel @1:3
		`},
		{name: "a term alone is no disjunction", src: "A&B", err: `1:4: syntax error: found end of input, expected "|"`},
	})
	testProduction(t, (*parser).parseLabelConjunction, []productionCase{
		{name: "conjunction", src: "A&!B", want: `
			LabelConjunction @1:1
			  Left: Identifier @1:1
			    Name: "A"
			    Form: regular
			  Right: LabelNegation @1:3
			    Primary: Identifier @1:4
			      Name: "B"
			      Form: regular
		`},
		{name: "a factor alone is no conjunction", src: "A|B", err: `1:2: syntax error: found "|", expected "&"`},
	})
	testProduction(t, (*parser).parseLabelTerm, []productionCase{
		{name: "term stops at a disjunction", src: "A|B", err: `1:2: syntax error: found "|", expected end of input`},
	})
	testProduction(t, (*parser).parseLabelFactor, []productionCase{
		{name: "factor stops at a conjunction", src: "A&B", err: `1:2: syntax error: found "&", expected end of input`},
	})
	testProduction(t, (*parser).parseLabelNegation, []productionCase{
		{name: "not a negation", src: "A", err: `1:1: syntax error: found "A", expected "!"`},
	})
	testProduction(t, (*parser).parseLabelPrimary, []productionCase{
		{name: "negation is no primary", src: "!A", err: `1:1: syntax error: found "!", expected <label name>, "%" or "("`},
	})
	testProduction(t, (*parser).parseWildcardLabel, []productionCase{
		{name: "not a wildcard", src: "*", err: `1:1: syntax error: found "*", expected "%"`},
	})
	testProduction(t, (*parser).parseParenthesizedLabelExpression, []productionCase{
		{name: "not parenthesized", src: "A", err: `1:1: syntax error: found "A", expected "("`},
		{name: "empty parentheses", src: "()", err: `1:2: syntax error: found ")", expected <label name>, "%", "(" or "!"`},
	})
}

// The two variable references are each a <binding variable reference>, which
// area AGGL owns: until AGGL lands the parse stops at its stub, and once it
// lands the reference wraps AGGL's node at the same position.
func TestParseVariableReferences(t *testing.T) {
	const stop = "1:3: ISO production <binding variable reference> is not implemented"
	testProduction(t, (*parser).parseElementVariableReference, []productionCase{
		{name: "element variable reference", src: "  n", pending: []string{stop}, want: `
			ElementVariableReference @1:3
			  Reference: BindingVariableReference @1:3
		`},
	})
	testProduction(t, (*parser).parsePathVariableReference, []productionCase{
		{name: "path variable reference", src: "  p", pending: []string{stop}, want: `
			PathVariableReference @1:3
			  Reference: BindingVariableReference @1:3
		`},
	})
}

func TestParseGraphPatternQuantifier(t *testing.T) {
	testProduction(t, (*parser).parseGraphPatternQuantifier, []productionCase{
		{name: "asterisk", src: "*", want: `
			QuantifierAsterisk @1:1
		`},
		{name: "plus sign", src: "+", want: `
			QuantifierPlusSign @1:1
		`},
		{name: "fixed", src: "{3}", want: `
			FixedQuantifier @1:1
			  Count: UnsignedInteger @1:2
			    Text: "3"
			    Base: 10
		`},
		{name: "fixed in another base", src: "{ 0x10 }", want: `
			FixedQuantifier @1:1
			  Count: UnsignedInteger @1:3
			    Text: "0x10"
			    Base: 16
		`},
		{name: "general", src: "{1,5}", want: `
			GeneralQuantifier @1:1
			  Lower: UnsignedInteger @1:2
			    Text: "1"
			    Base: 10
			  Upper: UnsignedInteger @1:4
			    Text: "5"
			    Base: 10
		`},
		{name: "general without lower bound", src: "{,5}", want: `
			GeneralQuantifier @1:1
			  Upper: UnsignedInteger @1:3
			    Text: "5"
			    Base: 10
		`},
		{name: "general without upper bound", src: "{2,}", want: `
			GeneralQuantifier @1:1
			  Lower: UnsignedInteger @1:2
			    Text: "2"
			    Base: 10
		`},
		// Whether {,} or {5,2} means anything is the Syntax Rules' question; the
		// BNF admits both, and this package applies no policy.
		{name: "general without either bound", src: "{,}", want: `
			GeneralQuantifier @1:1
		`},
		{name: "general with bounds reversed", src: "{5,2}", want: `
			GeneralQuantifier @1:1
			  Lower: UnsignedInteger @1:2
			    Text: "5"
			    Base: 10
			  Upper: UnsignedInteger @1:4
			    Text: "2"
			    Base: 10
		`},
		{name: "empty braces", src: "{}", err: `1:2: syntax error: found "}", expected <unsigned integer> or ","`},
		{name: "unclosed fixed", src: "{3", err: `1:3: syntax error: found end of input, expected "}" or ","`},
		{name: "two integers", src: "{3 4}", err: `1:4: syntax error: found "4", expected "}" or ","`},
		{name: "a name is no bound", src: "{a}", err: `1:2: syntax error: found "a", expected <unsigned integer> or ","`},
		{name: "a name is no upper bound", src: "{1,a}", err: `1:4: syntax error: found "a", expected "}"`},
		{name: "unclosed general", src: "{1,2", err: `1:5: syntax error: found end of input, expected "}"`},
		{name: "question mark is no quantifier", src: "?", err: `1:1: syntax error: found "?", expected "*", "+" or "{"`},
		{name: "empty", src: "", err: `1:1: syntax error: found end of input, expected "*", "+" or "{"`},
		{name: "lexical error ahead is the error", src: "{#}", err: `1:2: syntax error: character cannot begin a token: found "#"`},
	})
}

func TestParseQuantifierParts(t *testing.T) {
	testProduction(t, (*parser).parseFixedQuantifier, []productionCase{
		{name: "general is not fixed", src: "{1,2}", err: `1:3: syntax error: found ",", expected "}"`},
		{name: "not a brace", src: "*", err: `1:1: syntax error: found "*", expected "{"`},
	})
	testProduction(t, (*parser).parseGeneralQuantifier, []productionCase{
		{name: "fixed is not general", src: "{1}", err: `1:3: syntax error: found "}", expected ","`},
	})
	testProduction(t, (*parser).parseLowerBound, []productionCase{
		{name: "lower bound", src: "0b11", want: `
			UnsignedInteger @1:1
			  Text: "0b11"
			  Base: 2
		`},
		{name: "not an integer", src: "x", err: `1:1: syntax error: found "x", expected <lower bound>`},
	})
	testProduction(t, (*parser).parseUpperBound, []productionCase{
		{name: "upper bound", src: "7", want: `
			UnsignedInteger @1:1
			  Text: "7"
			  Base: 10
		`},
		{name: "not an integer", src: "x", err: `1:1: syntax error: found "x", expected <upper bound>`},
	})
}

func TestParseSimplifiedPathPatternExpression(t *testing.T) {
	testProduction(t, (*parser).parseSimplifiedPathPatternExpression, []productionCase{
		{name: "defaulting left", src: "<-/A/-", want: `
			SimplifiedDefaultingLeft @1:1
			  Contents: Identifier @1:4
			    Name: "A"
			    Form: regular
		`},
		{name: "defaulting left or right", src: "<-/A/->", want: `
			SimplifiedDefaultingLeftOrRight @1:1
			  Contents: Identifier @1:4
			    Name: "A"
			    Form: regular
		`},
		{name: "defaulting undirected", src: "~/A/~", want: `
			SimplifiedDefaultingUndirected @1:1
			  Contents: Identifier @1:3
			    Name: "A"
			    Form: regular
		`},
		{name: "defaulting undirected or right", src: "~/A/~>", want: `
			SimplifiedDefaultingUndirectedOrRight @1:1
			  Contents: Identifier @1:3
			    Name: "A"
			    Form: regular
		`},
		{name: "defaulting right", src: "-/A/->", want: `
			SimplifiedDefaultingRight @1:1
			  Contents: Identifier @1:3
			    Name: "A"
			    Form: regular
		`},
		{name: "defaulting any direction", src: "-/ A /-", want: `
			SimplifiedDefaultingAnyDirection @1:1
			  Contents: Identifier @1:4
			    Name: "A"
			    Form: regular
		`},
		{name: "defaulting left or undirected", src: "<~/A/~", want: `
			SimplifiedDefaultingLeftOrUndirected @1:1
			  Contents: Identifier @1:4
			    Name: "A"
			    Form: regular
		`},
		{name: "left or undirected has one closer", src: "<~/A/~>", err: `1:5: syntax error: found "/~>", expected "/~"`},
		{name: "closer of another opener", src: "-/A/~", err: `1:4: syntax error: found "/~", expected "/->" or "/-"`},
		{name: "left opener's closers", src: "<-/A/~", err: `1:5: syntax error: found "/~", expected "/-" or "/->"`},
		{name: "undirected opener's closers", src: "~/A/-", err: `1:4: syntax error: found "/-", expected "/~" or "/~>"`},
		{name: "no opener", src: "A", err: `1:1: syntax error: found "A", expected <simplified path pattern expression>`},
		{name: "a node pattern is no opener", src: "(A)", err: `1:1: syntax error: found "(", expected <simplified path pattern expression>`},
		{name: "empty contents", src: "-/ /-", err: `1:4: syntax error: found "/-", expected <label name>, "(", "!", "<", "~", "<~" or "-"`},
		{name: "unclosed", src: "-/A", err: `1:4: syntax error: found end of input, expected "/->" or "/-"`},
		{name: "quantifier braces count towards MaxDepth", src: "-/(A{3})/-", opts: []Option{MaxDepth(2)}, err: `1:5: syntax error: brackets nested too deep: found "{"`},
		{name: "lexical error first", src: "-/A #/-", err: `1:5: syntax error: character cannot begin a token: found "#"`},
	})
}

func TestParseSimplifiedDefaulting(t *testing.T) {
	type defaulting struct {
		src, node string
		parse     func(*parser) (ast.Node, error)
		other     string // the same contents under a closer this production refuses
		err       string
	}
	for name, d := range map[string]defaulting{
		"left": {
			src: "<-/A/-", node: "SimplifiedDefaultingLeft", parse: func(p *parser) (ast.Node, error) { return p.parseSimplifiedDefaultingLeft() },
			other: "<-/A/->", err: `1:5: syntax error: found "/->", expected "/-"`,
		},
		"undirected": {
			src: "~/A/~", node: "SimplifiedDefaultingUndirected", parse: func(p *parser) (ast.Node, error) { return p.parseSimplifiedDefaultingUndirected() },
			other: "~/A/~>", err: `1:4: syntax error: found "/~>", expected "/~"`,
		},
		"right": {
			src: "-/A/->", node: "SimplifiedDefaultingRight", parse: func(p *parser) (ast.Node, error) { return p.parseSimplifiedDefaultingRight() },
			other: "-/A/-", err: `1:4: syntax error: found "/-", expected "/->"`,
		},
		"left or undirected": {
			src: "<~/A/~", node: "SimplifiedDefaultingLeftOrUndirected", parse: func(p *parser) (ast.Node, error) { return p.parseSimplifiedDefaultingLeftOrUndirected() },
			other: "~/A/~", err: `1:1: syntax error: found "~/", expected "<~/"`,
		},
		"undirected or right": {
			src: "~/A/~>", node: "SimplifiedDefaultingUndirectedOrRight", parse: func(p *parser) (ast.Node, error) { return p.parseSimplifiedDefaultingUndirectedOrRight() },
			other: "~/A/~", err: `1:4: syntax error: found "/~", expected "/~>"`,
		},
		"left or right": {
			src: "<-/A/->", node: "SimplifiedDefaultingLeftOrRight", parse: func(p *parser) (ast.Node, error) { return p.parseSimplifiedDefaultingLeftOrRight() },
			other: "<-/A/-", err: `1:5: syntax error: found "/-", expected "/->"`,
		},
		"any direction": {
			src: "-/A/-", node: "SimplifiedDefaultingAnyDirection", parse: func(p *parser) (ast.Node, error) { return p.parseSimplifiedDefaultingAnyDirection() },
			other: "-/A/->", err: `1:4: syntax error: found "/->", expected "/-"`,
		},
	} {
		at := strings.Index(d.src, "A") + 1
		testProduction(t, d.parse, []productionCase{
			{name: name, src: d.src, want: d.node + " @1:1\n  Contents: Identifier @1:" + strconv.Itoa(at) + "\n    Name: \"A\"\n    Form: regular\n"},
			{name: name + " refuses another closer", src: d.other, err: d.err},
		})
	}
}

func TestParseSimplifiedContents(t *testing.T) {
	testProduction(t, (*parser).parseSimplifiedContents, []productionCase{
		{name: "path union", src: "A|B|C", want: `
			SimplifiedPathUnion @1:1
			  Terms: [3]
			    [0] Identifier @1:1
			      Name: "A"
			      Form: regular
			    [1] Identifier @1:3
			      Name: "B"
			      Form: regular
			    [2] Identifier @1:5
			      Name: "C"
			      Form: regular
		`},
		{name: "multiset alternation", src: "A|+|B", want: `
			SimplifiedMultisetAlternation @1:1
			  Terms: [2]
			    [0] Identifier @1:1
			      Name: "A"
			      Form: regular
			    [1] Identifier @1:5
			      Name: "B"
			      Form: regular
		`},
		{name: "union terms are concatenations", src: "A B|C", want: `
			SimplifiedPathUnion @1:1
			  Terms: [2]
			    [0] SimplifiedConcatenation @1:1
			      Left: Identifier @1:1
			        Name: "A"
			        Form: regular
			      Right: Identifier @1:3
			        Name: "B"
			        Form: regular
			    [1] Identifier @1:5
			      Name: "C"
			      Form: regular
		`},
		{name: "a later union term is a concatenation too", src: "A|B C", want: `
			SimplifiedPathUnion @1:1
			  Terms: [2]
			    [0] Identifier @1:1
			      Name: "A"
			      Form: regular
			    [1] SimplifiedConcatenation @1:3
			      Left: Identifier @1:3
			        Name: "B"
			        Form: regular
			      Right: Identifier @1:5
			        Name: "C"
			        Form: regular
		`},
		{name: "union does not mix with alternation", src: "A|B|+|C", err: `1:4: syntax error: found "|+|", expected end of input`},
		{name: "alternation does not mix with union", src: "A|+|B|C", err: `1:6: syntax error: found "|", expected end of input`},
		{name: "|| is not an empty union term", src: "A||B", err: `1:2: syntax error: found "||", expected end of input`},
		{name: "union without right", src: "A|", err: `1:3: syntax error: found end of input, expected <label name>, "(", "!", "<", "~", "<~" or "-"`},
	})
	testProduction(t, (*parser).parseSimplifiedPathUnion, []productionCase{
		{name: "union", src: "A|B", want: `
			SimplifiedPathUnion @1:1
			  Terms: [2]
			    [0] Identifier @1:1
			      Name: "A"
			      Form: regular
			    [1] Identifier @1:3
			      Name: "B"
			      Form: regular
		`},
		{name: "a term alone is no union", src: "A B", err: `1:4: syntax error: found end of input, expected "|"`},
		{name: "alternation is no union", src: "A|+|B", err: `1:2: syntax error: found "|+|", expected "|"`},
	})
	testProduction(t, (*parser).parseSimplifiedMultisetAlternation, []productionCase{
		{name: "alternation", src: "A |+| B |+| C", want: `
			SimplifiedMultisetAlternation @1:1
			  Terms: [3]
			    [0] Identifier @1:1
			      Name: "A"
			      Form: regular
			    [1] Identifier @1:7
			      Name: "B"
			      Form: regular
			    [2] Identifier @1:13
			      Name: "C"
			      Form: regular
		`},
		{name: "a later alternation term is a concatenation too", src: "A|+|B C", want: `
			SimplifiedMultisetAlternation @1:1
			  Terms: [2]
			    [0] Identifier @1:1
			      Name: "A"
			      Form: regular
			    [1] SimplifiedConcatenation @1:5
			      Left: Identifier @1:5
			        Name: "B"
			        Form: regular
			      Right: Identifier @1:7
			        Name: "C"
			        Form: regular
		`},
		{name: "union is no alternation", src: "A|B", err: `1:2: syntax error: found "|", expected "|+|"`},
	})
}

func TestParseSimplifiedTerm(t *testing.T) {
	testProduction(t, (*parser).parseSimplifiedTerm, []productionCase{
		{name: "concatenation groups to the left", src: "A B C", want: `
			SimplifiedConcatenation @1:1
			  Left: SimplifiedConcatenation @1:1
			    Left: Identifier @1:1
			      Name: "A"
			      Form: regular
			    Right: Identifier @1:3
			      Name: "B"
			      Form: regular
			  Right: Identifier @1:5
			    Name: "C"
			    Form: regular
		`},
		{name: "conjunction binds tighter on the left", src: "A&B C", want: `
			SimplifiedConcatenation @1:1
			  Left: SimplifiedConjunction @1:1
			    Left: Identifier @1:1
			      Name: "A"
			      Form: regular
			    Right: Identifier @1:3
			      Name: "B"
			      Form: regular
			  Right: Identifier @1:5
			    Name: "C"
			    Form: regular
		`},
		{name: "conjunction binds tighter on the right", src: "A B&C", want: `
			SimplifiedConcatenation @1:1
			  Left: Identifier @1:1
			    Name: "A"
			    Form: regular
			  Right: SimplifiedConjunction @1:3
			    Left: Identifier @1:3
			      Name: "B"
			      Form: regular
			    Right: Identifier @1:5
			      Name: "C"
			      Form: regular
		`},
		{name: "an override opens the next factor", src: "A -B", want: `
			SimplifiedConcatenation @1:1
			  Left: Identifier @1:1
			    Name: "A"
			    Form: regular
			  Right: SimplifiedOverrideAnyDirection @1:3
			    Secondary: Identifier @1:4
			      Name: "B"
			      Form: regular
		`},
		{name: "a right override closes its factor", src: "A>B", want: `
			SimplifiedConcatenation @1:1
			  Left: SimplifiedOverrideRight @1:1
			    Secondary: Identifier @1:1
			      Name: "A"
			      Form: regular
			  Right: Identifier @1:3
			    Name: "B"
			    Form: regular
		`},
		{name: "term stops at a union", src: "A|B", err: `1:2: syntax error: found "|", expected end of input`},
	})
	testProduction(t, (*parser).parseSimplifiedConcatenation, []productionCase{
		{name: "concatenation", src: "A !B", want: `
			SimplifiedConcatenation @1:1
			  Left: Identifier @1:1
			    Name: "A"
			    Form: regular
			  Right: SimplifiedNegation @1:3
			    Primary: Identifier @1:4
			      Name: "B"
			      Form: regular
		`},
		{name: "a factor alone is no concatenation", src: "A&B", err: `1:4: syntax error: found end of input, expected <label name>, "(", "!", "<", "~", "<~" or "-"`},
	})
	testProduction(t, (*parser).parseSimplifiedFactorLow, []productionCase{
		{name: "conjunction groups to the left", src: "A&B&C", want: `
			SimplifiedConjunction @1:1
			  Left: SimplifiedConjunction @1:1
			    Left: Identifier @1:1
			      Name: "A"
			      Form: regular
			    Right: Identifier @1:3
			      Name: "B"
			      Form: regular
			  Right: Identifier @1:5
			    Name: "C"
			    Form: regular
		`},
		{name: "factor low stops at a concatenation", src: "A B", err: `1:3: syntax error: found "B", expected end of input`},
		{name: "conjunction without right", src: "A&", err: `1:3: syntax error: found end of input, expected <label name>, "(", "!", "<", "~", "<~" or "-"`},
	})
	testProduction(t, (*parser).parseSimplifiedConjunction, []productionCase{
		{name: "conjunction", src: "A*&B?", want: `
			SimplifiedConjunction @1:1
			  Left: SimplifiedQuantified @1:1
			    Tertiary: Identifier @1:1
			      Name: "A"
			      Form: regular
			    Quantifier: QuantifierAsterisk @1:2
			  Right: SimplifiedQuestioned @1:4
			    Tertiary: Identifier @1:4
			      Name: "B"
			      Form: regular
		`},
		{name: "a factor alone is no conjunction", src: "A*", err: `1:3: syntax error: found end of input, expected "&"`},
	})
}

func TestParseSimplifiedFactorHigh(t *testing.T) {
	testProduction(t, (*parser).parseSimplifiedFactorHigh, []productionCase{
		{name: "tertiary", src: "<A", want: `
			SimplifiedOverrideLeft @1:1
			  Secondary: Identifier @1:2
			    Name: "A"
			    Form: regular
		`},
		{name: "quantified", src: "A{2,3}", want: `
			SimplifiedQuantified @1:1
			  Tertiary: Identifier @1:1
			    Name: "A"
			    Form: regular
			  Quantifier: GeneralQuantifier @1:2
			    Lower: UnsignedInteger @1:3
			      Text: "2"
			      Base: 10
			    Upper: UnsignedInteger @1:5
			      Text: "3"
			      Base: 10
		`},
		{name: "quantified override", src: "~A>+", want: `
			SimplifiedQuantified @1:1
			  Tertiary: SimplifiedOverrideUndirectedOrRight @1:1
			    Secondary: Identifier @1:2
			      Name: "A"
			      Form: regular
			  Quantifier: QuantifierPlusSign @1:4
		`},
		{name: "quantified parentheses", src: "(A|B)+", want: `
			SimplifiedQuantified @1:1
			  Tertiary: SimplifiedParenthesizedContents @1:1
			    Contents: SimplifiedPathUnion @1:2
			      Terms: [2]
			        [0] Identifier @1:2
			          Name: "A"
			          Form: regular
			        [1] Identifier @1:4
			          Name: "B"
			          Form: regular
			  Quantifier: QuantifierPlusSign @1:6
		`},
		{name: "questioned", src: "A?", want: `
			SimplifiedQuestioned @1:1
			  Tertiary: Identifier @1:1
			    Name: "A"
			    Form: regular
		`},
		{name: "quantified is not questioned", src: "A*?", err: `1:3: syntax error: found "?", expected end of input`},
		{name: "quantifiers do not repeat", src: "A{2}*", err: `1:5: syntax error: found "*", expected end of input`},
		{name: "questioned is not quantified", src: "A?*", err: `1:3: syntax error: found "*", expected end of input`},
		{name: "a broken quantifier is the error", src: "A{}", err: `1:3: syntax error: found "}", expected <unsigned integer> or ","`},
	})
	testProduction(t, (*parser).parseSimplifiedQuantified, []productionCase{
		{name: "quantified", src: "A{4}", want: `
			SimplifiedQuantified @1:1
			  Tertiary: Identifier @1:1
			    Name: "A"
			    Form: regular
			  Quantifier: FixedQuantifier @1:2
			    Count: UnsignedInteger @1:3
			      Text: "4"
			      Base: 10
		`},
		{name: "no quantifier", src: "A?", err: `1:2: syntax error: found "?", expected <graph pattern quantifier>`},
	})
	testProduction(t, (*parser).parseSimplifiedQuestioned, []productionCase{
		{name: "questioned", src: "!A?", want: `
			SimplifiedQuestioned @1:1
			  Tertiary: SimplifiedNegation @1:1
			    Primary: Identifier @1:2
			      Name: "A"
			      Form: regular
		`},
		{name: "no question mark", src: "A*", err: `1:2: syntax error: found "*", expected "?"`},
	})
}

func TestParseSimplifiedTertiary(t *testing.T) {
	override := func(node, src string, at int) productionCase {
		return productionCase{name: node, src: src, want: node + " @1:1\n  Secondary: Identifier @1:" + strconv.Itoa(at) + "\n    Name: \"A\"\n    Form: regular\n"}
	}
	testProduction(t, (*parser).parseSimplifiedTertiary, []productionCase{
		override("SimplifiedOverrideLeft", "<A", 2),
		override("SimplifiedOverrideUndirected", "~A", 2),
		override("SimplifiedOverrideRight", "A>", 1),
		override("SimplifiedOverrideLeftOrUndirected", "<~A", 3),
		override("SimplifiedOverrideUndirectedOrRight", "~A>", 2),
		override("SimplifiedOverrideLeftOrRight", "<A>", 2),
		override("SimplifiedOverrideAnyDirection", "-A", 2),
		{name: "secondary", src: "A", want: `
			Identifier @1:1
			  Name: "A"
			  Form: regular
		`},
		{name: "override of a negation", src: "-!A", want: `
			SimplifiedOverrideAnyDirection @1:1
			  Secondary: SimplifiedNegation @1:2
			    Primary: Identifier @1:3
			      Name: "A"
			      Form: regular
		`},
		{name: "left or undirected takes no >", src: "<~A>", err: `1:4: syntax error: found ">", expected end of input`},
		{name: "any direction takes no >", src: "-A>", err: `1:3: syntax error: found ">", expected end of input`},
		{name: "<~ is one token, not < then ~", src: "<~A", want: `
			SimplifiedOverrideLeftOrUndirected @1:1
			  Secondary: Identifier @1:3
			    Name: "A"
			    Form: regular
		`},
		{name: "override of an override", src: "-<A", err: `1:2: syntax error: found "<", expected <label name> or "("`},
		{name: "nothing to open", src: ")", err: `1:1: syntax error: found ")", expected <label name>, "(", "!", "<", "~", "<~" or "-"`},
		{name: "prefix without secondary", src: "~", err: `1:2: syntax error: found end of input, expected <label name> or "("`},
	})
	testProduction(t, (*parser).parseSimplifiedDirectionOverride, []productionCase{
		override("SimplifiedOverrideLeftOrRight", "<A>", 2),
		{name: "a secondary alone is no override", src: "A", err: `1:2: syntax error: found end of input, expected ">"`},
	})
	for _, c := range []struct {
		name  string
		parse func(*parser) (ast.Node, error)
		ok    productionCase
		wrong productionCase
	}{
		{
			name: "left", parse: func(p *parser) (ast.Node, error) { return p.parseSimplifiedOverrideLeft() },
			ok:    override("SimplifiedOverrideLeft", "<A", 2),
			wrong: productionCase{name: "left refuses >", src: "<A>", err: `1:3: syntax error: found ">", expected end of input`},
		},
		{
			name: "undirected", parse: func(p *parser) (ast.Node, error) { return p.parseSimplifiedOverrideUndirected() },
			ok:    override("SimplifiedOverrideUndirected", "~A", 2),
			wrong: productionCase{name: "undirected refuses <~", src: "<~A", err: `1:1: syntax error: found "<~", expected "~"`},
		},
		{
			name: "right", parse: func(p *parser) (ast.Node, error) { return p.parseSimplifiedOverrideRight() },
			ok:    override("SimplifiedOverrideRight", "A>", 1),
			wrong: productionCase{name: "right needs >", src: "A", err: `1:2: syntax error: found end of input, expected ">"`},
		},
		{
			name: "left or undirected", parse: func(p *parser) (ast.Node, error) { return p.parseSimplifiedOverrideLeftOrUndirected() },
			ok:    override("SimplifiedOverrideLeftOrUndirected", "<~A", 3),
			wrong: productionCase{name: "left or undirected refuses <", src: "<A", err: `1:1: syntax error: found "<", expected "<~"`},
		},
		{
			name: "undirected or right", parse: func(p *parser) (ast.Node, error) { return p.parseSimplifiedOverrideUndirectedOrRight() },
			ok:    override("SimplifiedOverrideUndirectedOrRight", "~A>", 2),
			wrong: productionCase{name: "undirected or right needs >", src: "~A", err: `1:3: syntax error: found end of input, expected ">"`},
		},
		{
			name: "left or right", parse: func(p *parser) (ast.Node, error) { return p.parseSimplifiedOverrideLeftOrRight() },
			ok:    override("SimplifiedOverrideLeftOrRight", "<A>", 2),
			wrong: productionCase{name: "left or right needs >", src: "<A", err: `1:3: syntax error: found end of input, expected ">"`},
		},
		{
			name: "any direction", parse: func(p *parser) (ast.Node, error) { return p.parseSimplifiedOverrideAnyDirection() },
			ok:    override("SimplifiedOverrideAnyDirection", "-A", 2),
			wrong: productionCase{name: "any direction refuses ~", src: "~A", err: `1:1: syntax error: found "~", expected "-"`},
		},
	} {
		t.Run(c.name, func(t *testing.T) { testProduction(t, c.parse, []productionCase{c.ok, c.wrong}) })
	}
}

func TestParseSimplifiedSecondary(t *testing.T) {
	testProduction(t, (*parser).parseSimplifiedSecondary, []productionCase{
		{name: "primary", src: "A", want: `
			Identifier @1:1
			  Name: "A"
			  Form: regular
		`},
		{name: "negation", src: "!(A B)", want: `
			SimplifiedNegation @1:1
			  Primary: SimplifiedParenthesizedContents @1:2
			    Contents: SimplifiedConcatenation @1:3
			      Left: Identifier @1:3
			        Name: "A"
			        Form: regular
			      Right: Identifier @1:5
			        Name: "B"
			        Form: regular
		`},
		{name: "negation does not repeat", src: "!!A", err: `1:2: syntax error: found "!", expected <label name> or "("`},
		{name: "negation of an override", src: "!-A", err: `1:2: syntax error: found "-", expected <label name> or "("`},
	})
	testProduction(t, (*parser).parseSimplifiedNegation, []productionCase{
		{name: "not a negation", src: "A", err: `1:1: syntax error: found "A", expected "!"`},
	})
	testProduction(t, (*parser).parseSimplifiedPrimary, []productionCase{
		{name: "parenthesized union", src: "(A|+|B)", want: `
			SimplifiedParenthesizedContents @1:1
			  Contents: SimplifiedMultisetAlternation @1:2
			    Terms: [2]
			      [0] Identifier @1:2
			        Name: "A"
			        Form: regular
			      [1] Identifier @1:6
			        Name: "B"
			        Form: regular
		`},
		{name: "wildcard is no simplified primary", src: "%", err: `1:1: syntax error: found "%", expected <label name> or "("`},
		{name: "unclosed", src: "(A", err: `1:3: syntax error: found end of input, expected ")"`},
		{name: "empty parentheses", src: "()", err: `1:2: syntax error: found ")", expected <label name>, "(", "!", "<", "~", "<~" or "-"`},
		{name: "parentheses count towards MaxDepth", src: "((A))", opts: []Option{MaxDepth(1)}, err: `1:2: syntax error: brackets nested too deep: found "("`},
	})
}

// TestAcceptStandaloneRefusesBrackets holds the symbols of a simplified
// direction override to acceptStandalone (parser.go): it consumes each of them,
// and never a bracket that MaxDepth should count.
func TestAcceptStandaloneRefusesBrackets(t *testing.T) {
	for _, sym := range []string{"(", "{", "[", ")", "-/"} {
		p, err := newParser([]byte(sym), nil)
		mustNoError(t, err)
		mustPanic(t, func() { p.acceptStandalone(sym) })
	}
	for _, sym := range []string{"<", ">", "~", "<~", "-"} {
		p, err := newParser([]byte(sym+" A"), nil)
		mustNoError(t, err)
		mustTrue(t, p.acceptStandalone(sym))
		mustFalse(t, p.acceptStandalone(sym))
	}
}
