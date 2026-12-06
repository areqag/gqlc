package parser

import (
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area PRED's tests, and its registration with the ISO production gate
// (gate_test.go). Area PRED owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "PRED", bead: "gqlc-ie2fj.6.9", files: []string{"pred.go"}, absentRatchet: 0})
}

// variablePrimary stands in for area VEXP's <binding variable reference>
// primary: a word that is not reserved gives the node of a bare variable,
// which is what area PRED's element-variable operands are held to. The node is
// built with no field set but its position, so its dump stays the same when
// area AGGL adds fields.
var variablePrimary = primaryRule{
	production: "binding variable reference",
	at:         func(p *parser) bool { return p.tok().kind == tokWord && !isReserved(p.tok().text) },
	parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
		id, err := p.parseRegularIdentifier()
		if err != nil {
			return nil, 0, err
		}
		return &ast.BindingVariableReference{Pos: id.Pos}, 0, nil
	},
}

// integerPrimary stands in for an <unsigned literal>: a primary that is not a
// variable.
var integerPrimary = primaryRule{
	production: "unsigned literal",
	at:         func(p *parser) bool { return p.tok().kind == tokInteger },
	parse: func(p *parser) (ast.ValueExpression, bindingPower, error) {
		t := p.next()
		return &testPrimary{ast.UnaryExpression{Pos: t.pos, Operator: t.text}}, 0, nil
	},
}

// withPRED runs the test with area PRED's rules and stand-ins for the other
// expression areas': variables, integers, parentheses and BNUM's truth test.
func withPRED(t *testing.T) {
	t.Helper()
	primaries := append([]primaryRule{variablePrimary, integerPrimary, parenPrimary}, predPrimaryRules...)
	postfixes := append(append([]postfixRule{}, predPostfixRules...), isTrue)
	withRules(t, primaries, postfixes)
}

// TestPREDEngine holds area PRED's rules in the expression engine: where each
// predicate binds, which operands it admits, and the tree it builds.
func TestPREDEngine(t *testing.T) {
	withPRED(t)
	testProduction(t, parseExpression, []productionCase{
		{name: "null predicate", src: "a IS NULL", want: `
			NullPredicate @1:1
			  Operand: BindingVariableReference @1:1
			  Part2: NullPredicatePart2 @1:3
		`},
		{name: "predicates under NOT and AND, keywords in any case", src: "NOT a is not null AND b IS DIRECTED", want: `
			BinaryExpression @1:1
			  Operator: "AND"
			  Left: UnaryExpression @1:1
			    Operator: "NOT"
			    Operand: NullPredicate @1:5
			      Operand: BindingVariableReference @1:5
			      Part2: NullPredicatePart2 @1:7
			        Not: true
			  Right: DirectedPredicate @1:23
			    Operand: BindingVariableReference @1:23
			    Part2: DirectedPredicatePart2 @1:25
		`},
		{name: "a predicate is a truth test's operand", src: "a IS NOT DIRECTED IS TRUE", want: `
			UnaryExpression @1:19
			  Operator: "IS TRUE"
			  Operand: DirectedPredicate @1:1
			    Operand: BindingVariableReference @1:1
			    Part2: DirectedPredicatePart2 @1:3
			      Not: true
		`},
		{name: "null predicate of a literal", src: "1 IS NOT NULL", want: `
			NullPredicate @1:1
			  Operand: testPrimary @1:1
			    UnaryExpression: UnaryExpression @1:1
			      Operator: "1"
			  Part2: NullPredicatePart2 @1:3
			    Not: true
		`},
		// A node's Pos is its first token, the left parenthesis around its
		// operand (bd gqlc-ie2fj.6.9.1).
		{name: "null predicate of a parenthesised sum", src: "(a + 1) IS NULL", want: `
			NullPredicate @1:1
			  Operand: BinaryExpression @1:2
			    Operator: "+"
			    Left: BindingVariableReference @1:2
			    Right: testPrimary @1:6
			      UnaryExpression: UnaryExpression @1:6
			        Operator: "1"
			  Part2: NullPredicatePart2 @1:9
		`},
		{name: "normalized predicate of a concatenation", src: "a || b IS NOT NORMALIZED", want: `
			NormalizedPredicate @1:1
			  Operand: BinaryExpression @1:1
			    Operator: "||"
			    Left: BindingVariableReference @1:1
			    Right: BindingVariableReference @1:6
			  Part2: NormalizedPredicatePart2 @1:8
			    Not: true
		`},
		// Twice parenthesized: the outermost left parenthesis.
		{name: "null predicate of a twice-parenthesised variable", src: "((a)) IS NULL", want: `
			NullPredicate @1:1
			  Operand: BindingVariableReference @1:3
			  Part2: NullPredicatePart2 @1:7
		`},
		{name: "normalized predicate of a parenthesised sum", src: "(a + b) IS NORMALIZED", want: `
			NormalizedPredicate @1:1
			  Operand: BinaryExpression @1:2
			    Operator: "+"
			    Left: BindingVariableReference @1:2
			    Right: BindingVariableReference @1:6
			  Part2: NormalizedPredicatePart2 @1:9
		`},
		{name: "comparison", src: "a <= b || c", want: `
			BinaryExpression @1:1
			  Operator: "<="
			  Left: BindingVariableReference @1:1
			  Right: BinaryExpression @1:6
			    Operator: "||"
			    Left: BindingVariableReference @1:6
			    Right: BindingVariableReference @1:11
		`},
		{name: "value type predicate", src: "a IS TYPED INT", want: `
			ValueTypePredicate @1:1
			  Operand: BindingVariableReference @1:1
			  Part2: ValueTypePredicatePart2 @1:3
			    Typed: Typed @1:6
			      Keyword: true
			    Type: SignedBinaryExactNumericType @1:12
			      Name: "INT"
		`},
		{name: "value type predicate with a double colon", src: "a IS NOT :: INT", want: `
			ValueTypePredicate @1:1
			  Operand: BindingVariableReference @1:1
			  Part2: ValueTypePredicatePart2 @1:3
			    Not: true
			    Typed: Typed @1:10
			    Type: SignedBinaryExactNumericType @1:13
			      Name: "INT"
		`},
		{name: "normalized predicate with a normal form", src: "a IS NFKC NORMALIZED", want: `
			NormalizedPredicate @1:1
			  Operand: BindingVariableReference @1:1
			  Part2: NormalizedPredicatePart2 @1:3
			    NormalForm: NormalForm @1:6
			      Form: "NFKC"
		`},
		{name: "labeled predicate with a colon", src: "a : L", want: `
			LabeledPredicate @1:1
			  Operand: BindingVariableReference @1:1
			  Part2: LabeledPredicatePart2 @1:3
			    IsLabeledOrColon: IsLabeledOrColon @1:3
			      Colon: true
			    Label: Identifier @1:5
			      Name: "L"
			      Form: regular
		`},
		{name: "labeled predicate", src: "a IS NOT LABELED L | M", want: `
			LabeledPredicate @1:1
			  Operand: BindingVariableReference @1:1
			  Part2: LabeledPredicatePart2 @1:3
			    IsLabeledOrColon: IsLabeledOrColon @1:3
			      Not: true
			    Label: LabelDisjunction @1:18
			      Left: Identifier @1:18
			        Name: "L"
			        Form: regular
			      Right: Identifier @1:22
			        Name: "M"
			        Form: regular
		`},
		{name: "source predicate", src: "a IS SOURCE OF e", want: `
			SourceDestinationPredicate @1:1
			  Node: BindingVariableReference @1:1
			  Source: SourcePredicatePart2 @1:3
			    Edge: ElementVariableReference @1:16
			      Reference: BindingVariableReference @1:16
			        Variable: Identifier @1:16
			          Name: "e"
			          Form: regular
		`},
		{name: "destination predicate", src: "a IS NOT DESTINATION OF e", want: `
			SourceDestinationPredicate @1:1
			  Node: BindingVariableReference @1:1
			  Destination: DestinationPredicatePart2 @1:3
			    Not: true
			    Edge: ElementVariableReference @1:25
			      Reference: BindingVariableReference @1:25
			        Variable: Identifier @1:25
			          Name: "e"
			          Form: regular
		`},
		{name: "same predicate under AND", src: "a IS NULL AND SAME(b, c)", want: `
			BinaryExpression @1:1
			  Operator: "AND"
			  Left: NullPredicate @1:1
			    Operand: BindingVariableReference @1:1
			    Part2: NullPredicatePart2 @1:3
			  Right: SamePredicate @1:15
			    References: [2]
			      [0] ElementVariableReference @1:20
			        Reference: BindingVariableReference @1:20
			          Variable: Identifier @1:20
			            Name: "b"
			            Form: regular
			      [1] ElementVariableReference @1:23
			        Reference: BindingVariableReference @1:23
			          Variable: Identifier @1:23
			            Name: "c"
			            Form: regular
		`},
		// The operand of a null or value type predicate is a <value expression
		// primary>; of a normalized predicate, a string value expression.
		{name: "null predicate of a sum", src: "a + b IS NULL", err: `1:7: syntax error: found "IS", expected end of input`},
		{name: "null predicate of a comparison", src: "a = b IS NULL", err: `1:7: syntax error: found "IS", expected end of input`},
		{name: "null predicate of a concatenation", src: "a || b IS NULL", err: `1:8: syntax error: found "IS", expected end of input`},
		{name: "value type predicate of a sum", src: "a + b IS TYPED INT", err: `1:7: syntax error: found "IS", expected end of input`},
		{name: "normalized predicate of a sum", src: "a + b IS NORMALIZED", err: `1:7: syntax error: found "IS", expected end of input`},
		{name: "normalized predicate of a comparison", src: "a = b IS NORMALIZED", err: `1:7: syntax error: found "IS", expected end of input`},
		// A predicate is no operand of a predicate, of a comparison, or of an
		// arithmetic operator.
		{name: "null predicate of a predicate", src: "a IS DIRECTED IS NULL", err: `1:15: syntax error: found "IS", expected end of input`},
		{name: "a predicate is no comparison operand", src: "a IS NULL = b", err: `1:11: syntax error: found "="`},
		{name: "a predicate is no comparison operand on the right", src: "a = b IS NULL", err: `1:7: syntax error: found "IS", expected end of input`},
		{name: "a predicate is no sum operand", src: "a IS NULL + 1", err: `1:11: syntax error: found "+"`},
		{name: "a keyword predicate is no sum operand", src: "1 + SAME(a, b)", err: `1:5: syntax error: found "SAME", expected <value expression primary>`},
		{name: "a keyword predicate is no comparison operand", src: "a = PROPERTY_EXISTS(a, b)", err: `1:5: syntax error: found "PROPERTY_EXISTS", expected <value expression primary>`},
		// An element variable reference is a variable.
		{name: "directed predicate of a literal", src: "1 IS DIRECTED", err: `1:3: syntax error: found "IS"`},
		{name: "labeled predicate of a literal", src: "1 : L", err: `1:3: syntax error: found ":"`},
		{name: "labeled predicate of a literal with IS", src: "1 IS LABELED L", err: `1:3: syntax error: found "IS"`},
		{name: "source predicate of a literal", src: "1 IS SOURCE OF e", err: `1:3: syntax error: found "IS"`},
		{name: "destination predicate of a literal", src: "1 IS NOT DESTINATION OF e", err: `1:3: syntax error: found "IS"`},
		{name: "directed predicate of a sum", src: "a + b IS DIRECTED", err: `1:7: syntax error: found "IS", expected end of input`},
		// A parenthesised variable is a <parenthesized value expression>, not an
		// element variable reference (bd gqlc-ie2fj.6.9.1).
		{name: "directed predicate of a parenthesised variable", src: "(a) IS DIRECTED", err: `1:5: syntax error: found "IS"`},
		{name: "labeled predicate of a parenthesised variable", src: "(a):L", err: `1:4: syntax error: found ":"`},
		{name: "labeled predicate of a parenthesised variable with IS", src: "(a) IS LABELED L", err: `1:5: syntax error: found "IS"`},
		{name: "source predicate of a parenthesised variable", src: "(a) IS SOURCE OF e", err: `1:5: syntax error: found "IS"`},
		{name: "destination predicate of a twice-parenthesised variable", src: "((a)) IS DESTINATION OF e", err: `1:7: syntax error: found "IS"`},
		{
			name: "a keyword predicate's brackets count towards MaxDepth", src: "(SAME(a, b))", opts: []Option{MaxDepth(1)},
			err: `1:6: syntax error: brackets nested too deep: found "("`,
		},
		{
			name: "an exists predicate's brackets count towards MaxDepth", src: "(EXISTS ((a)))", opts: []Option{MaxDepth(1)},
			err: `1:9: syntax error: brackets nested too deep: found "("`,
		},
		// IS opens a second part only before one of its words.
		{name: "IS NOT and nothing", src: "a IS NOT", err: `1:3: syntax error: found "IS", expected end of input`},
		{name: "IS before no second part", src: "a IS b", err: `1:3: syntax error: found "IS", expected end of input`},
		{name: "SOURCE without OF", src: "a IS SOURCE e", err: `1:13: syntax error: found "e", expected OF`},
		{name: "a normal form without NORMALIZED", src: "a IS NOT NORMALIZED NORMALIZED", err: `1:21: syntax error: found "NORMALIZED", expected end of input`},
	})
}

// TestPredicate pins <predicate>: the engine at the predicate level, which
// must give a predicate.
func TestPredicate(t *testing.T) {
	withPRED(t)
	testProduction(t, (*parser).parsePredicate, []productionCase{
		{name: "comparison", src: "a <> 1", want: `
			BinaryExpression @1:1
			  Operator: "<>"
			  Left: BindingVariableReference @1:1
			  Right: testPrimary @1:6
			    UnaryExpression: UnaryExpression @1:6
			      Operator: "1"
		`},
		{name: "null predicate", src: "a IS NULL", want: `
			NullPredicate @1:1
			  Operand: BindingVariableReference @1:1
			  Part2: NullPredicatePart2 @1:3
		`},
		{name: "exists predicate", src: "EXISTS {(a)}", want: `
			ExistsPredicate @1:1
			  GraphPattern: GraphPattern @1:9
			    Paths: PathPatternList @1:9
			      Patterns: [1]
			        [0] PathPattern @1:9
			          Expression: PathTerm @1:9
			            Factors: [1]
			              [0] PathFactor @1:9
			                Primary: NodePattern @1:9
			                  Filler: ElementPatternFiller @1:10
			                    Variable: ElementVariableDeclaration @1:10
			                      Variable: Identifier @1:10
			                        Name: "a"
			                        Form: regular
		`},
		{name: "all_different predicate", src: "ALL_DIFFERENT(a, b)", want: `
			AllDifferentPredicate @1:1
			  References: [2]
			    [0] ElementVariableReference @1:15
			      Reference: BindingVariableReference @1:15
			        Variable: Identifier @1:15
			          Name: "a"
			          Form: regular
			    [1] ElementVariableReference @1:18
			      Reference: BindingVariableReference @1:18
			        Variable: Identifier @1:18
			          Name: "b"
			          Form: regular
		`},
		{name: "property_exists predicate", src: "PROPERTY_EXISTS(a, b)", want: `
			PropertyExistsPredicate @1:1
			  Reference: ElementVariableReference @1:17
			    Reference: BindingVariableReference @1:17
			      Variable: Identifier @1:17
			        Name: "a"
			        Form: regular
			  Property: Identifier @1:20
			    Name: "b"
			    Form: regular
		`},
		{name: "a primary is no predicate", src: "a", err: `1:2: syntax error: found end of input`},
		{name: "a sum is no predicate", src: "a + 1", err: `1:6: syntax error: found end of input`},
		{name: "a conjunction is no predicate", src: "a = 1 AND b", err: `1:7: syntax error: found "AND", expected end of input`},
		{name: "NOT is no predicate", src: "NOT a = 1", err: `1:1: syntax error: found "NOT", expected <value expression primary>`},
		{name: "a truth test is no predicate", src: "a IS NULL IS TRUE", err: `1:11: syntax error: found "IS", expected end of input`},
	})
}

// TestSearchCondition pins <search condition>: a <boolean value expression>,
// area BNUM's, which is the engine at its loosest. A predicate is one.
func TestSearchCondition(t *testing.T) {
	testProduction(t, (*parser).parseSearchCondition, []productionCase{
		{name: "a predicate", src: "SAME(a, b)", want: `
			SamePredicate @1:1
			  References: [2]
			    [0] ElementVariableReference @1:6
			      Reference: BindingVariableReference @1:6
			        Variable: Identifier @1:6
			          Name: "a"
			          Form: regular
			    [1] ElementVariableReference @1:9
			      Reference: BindingVariableReference @1:9
			        Variable: Identifier @1:9
			          Name: "b"
			          Form: regular
		`},
	})
}

// TestComparisonPredicate pins <comparison predicate>, its second part, <comp
// op> and <comparison predicand>.
func TestComparisonPredicate(t *testing.T) {
	withPRED(t)
	testProduction(t, (*parser).parseComparisonPredicate, []productionCase{
		{name: "comparison of sums", src: "a + 1 >= b", want: `
			BinaryExpression @1:1
			  Operator: ">="
			  Left: BinaryExpression @1:1
			    Operator: "+"
			    Left: BindingVariableReference @1:1
			    Right: testPrimary @1:5
			      UnaryExpression: UnaryExpression @1:5
			        Operator: "1"
			  Right: BindingVariableReference @1:10
		`},
		{name: "parenthesised boolean operand", src: "(a = b) = c", want: `
			BinaryExpression @1:1
			  Operator: "="
			  Left: BinaryExpression @1:2
			    Operator: "="
			    Left: BindingVariableReference @1:2
			    Right: BindingVariableReference @1:6
			  Right: BindingVariableReference @1:11
		`},
		{name: "no comp op", src: "a IS NULL", err: `1:3: syntax error: found "IS", expected <comp op>`},
		{name: "no associativity", src: "a = b = c", err: `1:7: syntax error: found "=", expected end of input`},
		{name: "a predicand is no predicate", src: "EXISTS {(a)} = b", err: `1:1: syntax error: found "EXISTS", expected <value expression primary>`},
	})
	testProduction(t, (*parser).parseComparisonPredicatePart2, []productionCase{
		{name: "not equals", src: "<> a", want: `
			ComparisonPredicatePart2 @1:1
			  Op: CompOp @1:1
			    Operator: "<>"
			  Right: BindingVariableReference @1:4
		`},
		{name: "NOT is no predicand", src: "= NOT a", err: `1:3: syntax error: found "NOT", expected <value expression primary>`},
		{name: "no predicand", src: "<", err: `1:2: syntax error: found end of input, expected <value expression primary>`},
	})
	for _, op := range compOps {
		testProduction(t, (*parser).parseCompOp, []productionCase{
			{name: op, src: op, want: "CompOp @1:1\n  Operator: \"" + op + "\"\n"},
		})
	}
	testProduction(t, (*parser).parseCompOp, []productionCase{
		{name: "not a comp op", src: "||", err: `1:1: syntax error: found "||", expected <comp op>`},
	})
	testProduction(t, (*parser).parseComparisonPredicand, []productionCase{
		{name: "concatenation", src: "a || b", want: `
			BinaryExpression @1:1
			  Operator: "||"
			  Left: BindingVariableReference @1:1
			  Right: BindingVariableReference @1:6
		`},
		{name: "stops at a comparison", src: "a = b", err: `1:3: syntax error: found "=", expected end of input`},
	})
}

// TestExistsPredicate pins <exists predicate>, and gqlc's decision between
// its alternatives that open with a left brace (existsBracesQuery).
func TestExistsPredicate(t *testing.T) {
	testProduction(t, (*parser).parseExistsPredicate, []productionCase{
		{name: "graph pattern in braces", src: "EXISTS {(a)}", want: `
			ExistsPredicate @1:1
			  GraphPattern: GraphPattern @1:9
			    Paths: PathPatternList @1:9
			      Patterns: [1]
			        [0] PathPattern @1:9
			          Expression: PathTerm @1:9
			            Factors: [1]
			              [0] PathFactor @1:9
			                Primary: NodePattern @1:9
			                  Filler: ElementPatternFiller @1:10
			                    Variable: ElementVariableDeclaration @1:10
			                      Variable: Identifier @1:10
			                        Name: "a"
			                        Form: regular
		`},
		{name: "graph pattern in parentheses", src: "EXISTS ((a)-[e]->(b))", want: `
			ExistsPredicate @1:1
			  Parenthesized: true
			  GraphPattern: GraphPattern @1:9
			    Paths: PathPatternList @1:9
			      Patterns: [1]
			        [0] PathPattern @1:9
			          Expression: PathTerm @1:9
			            Factors: [3]
			              [0] PathFactor @1:9
			                Primary: NodePattern @1:9
			                  Filler: ElementPatternFiller @1:10
			                    Variable: ElementVariableDeclaration @1:10
			                      Variable: Identifier @1:10
			                        Name: "a"
			                        Form: regular
			              [1] PathFactor @1:12
			                Primary: FullEdgePattern @1:12
			                  Direction: pointing right
			                  Filler: ElementPatternFiller @1:14
			                    Variable: ElementVariableDeclaration @1:14
			                      Variable: Identifier @1:14
			                        Name: "e"
			                        Form: regular
			              [2] PathFactor @1:18
			                Primary: NodePattern @1:18
			                  Filler: ElementPatternFiller @1:19
			                    Variable: ElementVariableDeclaration @1:19
			                      Variable: Identifier @1:19
			                        Name: "b"
			                        Form: regular
		`},
		{name: "graph pattern with a path variable", src: "EXISTS { p = (a) }", want: `
			ExistsPredicate @1:1
			  GraphPattern: GraphPattern @1:10
			    Paths: PathPatternList @1:10
			      Patterns: [1]
			        [0] PathPattern @1:10
			          Variable: PathVariableDeclaration @1:10
			            Variable: Identifier @1:10
			              Name: "p"
			              Form: regular
			          Expression: PathTerm @1:14
			            Factors: [1]
			              [0] PathFactor @1:14
			                Primary: NodePattern @1:14
			                  Filler: ElementPatternFiller @1:15
			                    Variable: ElementVariableDeclaration @1:15
			                      Variable: Identifier @1:15
			                        Name: "a"
			                        Form: regular
		`},
		{name: "graph pattern with a search prefix", src: "EXISTS { ANY SHORTEST (a)-[e]->(b) }", want: `
			ExistsPredicate @1:1
			  GraphPattern: GraphPattern @1:10
			    Paths: PathPatternList @1:10
			      Patterns: [1]
			        [0] PathPattern @1:10
			          Prefix: AnyShortestPathSearch @1:10
			          Expression: PathTerm @1:23
			            Factors: [3]
			              [0] PathFactor @1:23
			                Primary: NodePattern @1:23
			                  Filler: ElementPatternFiller @1:24
			                    Variable: ElementVariableDeclaration @1:24
			                      Variable: Identifier @1:24
			                        Name: "a"
			                        Form: regular
			              [1] PathFactor @1:26
			                Primary: FullEdgePattern @1:26
			                  Direction: pointing right
			                  Filler: ElementPatternFiller @1:28
			                    Variable: ElementVariableDeclaration @1:28
			                      Variable: Identifier @1:28
			                        Name: "e"
			                        Form: regular
			              [2] PathFactor @1:32
			                Primary: NodePattern @1:32
			                  Filler: ElementPatternFiller @1:33
			                    Variable: ElementVariableDeclaration @1:33
			                      Variable: Identifier @1:33
			                        Name: "b"
			                        Form: regular
		`},
		{name: "graph pattern with a match mode", src: "EXISTS { DIFFERENT EDGES (a) }", want: `
			ExistsPredicate @1:1
			  GraphPattern: GraphPattern @1:10
			    MatchMode: DifferentEdgesMatchMode @1:10
			      Edges: EdgeBindingsOrEdges @1:20
			        EdgesSynonym: "EDGES"
			    Paths: PathPatternList @1:26
			      Patterns: [1]
			        [0] PathPattern @1:26
			          Expression: PathTerm @1:26
			            Factors: [1]
			              [0] PathFactor @1:26
			                Primary: NodePattern @1:26
			                  Filler: ElementPatternFiller @1:27
			                    Variable: ElementVariableDeclaration @1:27
			                      Variable: Identifier @1:27
			                        Name: "a"
			                        Form: regular
		`},
		{name: "match statement block in braces", src: "EXISTS { MATCH (a) MATCH (b) }", want: `
			ExistsPredicate @1:1
			  MatchStatementBlock: MatchStatementBlock @1:10
			    Statements: [2]
			      [0] SimpleMatchStatement @1:10
			        Pattern: GraphPatternBindingTable @1:16
			          Pattern: GraphPattern @1:16
			            Paths: PathPatternList @1:16
			              Patterns: [1]
			                [0] PathPattern @1:16
			                  Expression: PathTerm @1:16
			                    Factors: [1]
			                      [0] PathFactor @1:16
			                        Primary: NodePattern @1:16
			                          Filler: ElementPatternFiller @1:17
			                            Variable: ElementVariableDeclaration @1:17
			                              Variable: Identifier @1:17
			                                Name: "a"
			                                Form: regular
			      [1] SimpleMatchStatement @1:20
			        Pattern: GraphPatternBindingTable @1:26
			          Pattern: GraphPattern @1:26
			            Paths: PathPatternList @1:26
			              Patterns: [1]
			                [0] PathPattern @1:26
			                  Expression: PathTerm @1:26
			                    Factors: [1]
			                      [0] PathFactor @1:26
			                        Primary: NodePattern @1:26
			                          Filler: ElementPatternFiller @1:27
			                            Variable: ElementVariableDeclaration @1:27
			                              Variable: Identifier @1:27
			                                Name: "b"
			                                Form: regular
		`},
		{name: "match statement block in parentheses", src: "EXISTS (OPTIONAL MATCH (a))", want: `
			ExistsPredicate @1:1
			  Parenthesized: true
			  MatchStatementBlock: MatchStatementBlock @1:9
			    Statements: [1]
			      [0] OptionalMatchStatement @1:9
			        Operand: SimpleMatchStatement @1:18
			          Pattern: GraphPatternBindingTable @1:24
			            Pattern: GraphPattern @1:24
			              Paths: PathPatternList @1:24
			                Patterns: [1]
			                  [0] PathPattern @1:24
			                    Expression: PathTerm @1:24
			                      Factors: [1]
			                        [0] PathFactor @1:24
			                          Primary: NodePattern @1:24
			                            Filler: ElementPatternFiller @1:25
			                              Variable: ElementVariableDeclaration @1:25
			                                Variable: Identifier @1:25
			                                  Name: "a"
			                                  Form: regular
		`},
		{name: "a query statement nested deeper keeps a match statement block", src: "EXISTS { MATCH (a) WHERE EXISTS { MATCH (b) RETURN b } }", want: `
			ExistsPredicate @1:1
			  MatchStatementBlock: MatchStatementBlock @1:10
			    Statements: [1]
			      [0] SimpleMatchStatement @1:10
			        Pattern: GraphPatternBindingTable @1:16
			          Pattern: GraphPattern @1:16
			            Paths: PathPatternList @1:16
			              Patterns: [1]
			                [0] PathPattern @1:16
			                  Expression: PathTerm @1:16
			                    Factors: [1]
			                      [0] PathFactor @1:16
			                        Primary: NodePattern @1:16
			                          Filler: ElementPatternFiller @1:17
			                            Variable: ElementVariableDeclaration @1:17
			                              Variable: Identifier @1:17
			                                Name: "a"
			                                Form: regular
			            Where: GraphPatternWhereClause @1:20
			              Condition: ExistsPredicate @1:26
			                NestedQuerySpecification: NestedQuerySpecification @1:33
			                  Query: QuerySpecification @1:35
			                    Body: ProcedureBody @1:35
			                      Statements: StatementBlock @1:35
			                        First: CompositeQueryStatement @1:35
			                          Expression: CompositeQueryExpression @1:35
			                            Primary: AmbientLinearQueryAndPrimitiveResult @1:35
			                              Statement: SimpleLinearQueryStatement @1:35
			                                Statements: [1]
			                                  [0] SimpleMatchStatement @1:35
			                                    Pattern: GraphPatternBindingTable @1:41
			                                      Pattern: GraphPattern @1:41
			                                        Paths: PathPatternList @1:41
			                                          Patterns: [1]
			                                            [0] PathPattern @1:41
			                                              Expression: PathTerm @1:41
			                                                Factors: [1]
			                                                  [0] PathFactor @1:41
			                                                    Primary: NodePattern @1:41
			                                                      Filler: ElementPatternFiller @1:42
			                                                        Variable: ElementVariableDeclaration @1:42
			                                                          Variable: Identifier @1:42
			                                                            Name: "b"
			                                                            Form: regular
			                              Result: ReturnResultStatement @1:45
			                                Return: ReturnStatement @1:45
			                                  Body: ReturnStatementBody @1:52
			                                    Items: ReturnItemList @1:52
			                                      Items: [1]
			                                        [0] ReturnItem @1:52
			                                          Value: BindingVariableReference @1:52
			                                            Variable: Identifier @1:52
			                                              Name: "b"
			                                              Form: regular
		`},
		{name: "a LET value expression keeps a match statement block", src: "EXISTS { MATCH (a) WHERE LET x = 1 IN x END = 1 }", want: `
			ExistsPredicate @1:1
			  MatchStatementBlock: MatchStatementBlock @1:10
			    Statements: [1]
			      [0] SimpleMatchStatement @1:10
			        Pattern: GraphPatternBindingTable @1:16
			          Pattern: GraphPattern @1:16
			            Paths: PathPatternList @1:16
			              Patterns: [1]
			                [0] PathPattern @1:16
			                  Expression: PathTerm @1:16
			                    Factors: [1]
			                      [0] PathFactor @1:16
			                        Primary: NodePattern @1:16
			                          Filler: ElementPatternFiller @1:17
			                            Variable: ElementVariableDeclaration @1:17
			                              Variable: Identifier @1:17
			                                Name: "a"
			                                Form: regular
			            Where: GraphPatternWhereClause @1:20
			              Condition: BinaryExpression @1:26
			                Operator: "="
			                Left: LetValueExpression @1:26
			                  Definitions: LetVariableDefinitionList @1:30
			                    Definitions: [1]
			                      [0] LetValueAssignment @1:30
			                        Variable: Identifier @1:30
			                          Name: "x"
			                          Form: regular
			                        Value: ExactNumericLiteral @1:34
			                          NumberParts: NumberParts
			                            Text: "1"
			                            Base: 10
			                            Mantissa: "1"
			                  Expression: BindingVariableReference @1:39
			                    Variable: Identifier @1:39
			                      Name: "x"
			                      Form: regular
			                Right: ExactNumericLiteral @1:47
			                  NumberParts: NumberParts
			                    Text: "1"
			                    Base: 10
			                    Mantissa: "1"
		`},
		{name: "a match statement then RETURN is a query", src: "EXISTS { MATCH (a) RETURN a }", want: `
			ExistsPredicate @1:1
			  NestedQuerySpecification: NestedQuerySpecification @1:8
			    Query: QuerySpecification @1:10
			      Body: ProcedureBody @1:10
			        Statements: StatementBlock @1:10
			          First: CompositeQueryStatement @1:10
			            Expression: CompositeQueryExpression @1:10
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:10
			                Statement: SimpleLinearQueryStatement @1:10
			                  Statements: [1]
			                    [0] SimpleMatchStatement @1:10
			                      Pattern: GraphPatternBindingTable @1:16
			                        Pattern: GraphPattern @1:16
			                          Paths: PathPatternList @1:16
			                            Patterns: [1]
			                              [0] PathPattern @1:16
			                                Expression: PathTerm @1:16
			                                  Factors: [1]
			                                    [0] PathFactor @1:16
			                                      Primary: NodePattern @1:16
			                                        Filler: ElementPatternFiller @1:17
			                                          Variable: ElementVariableDeclaration @1:17
			                                            Variable: Identifier @1:17
			                                              Name: "a"
			                                              Form: regular
			                Result: ReturnResultStatement @1:20
			                  Return: ReturnStatement @1:20
			                    Body: ReturnStatementBody @1:27
			                      Items: ReturnItemList @1:27
			                        Items: [1]
			                          [0] ReturnItem @1:27
			                            Value: BindingVariableReference @1:27
			                              Variable: Identifier @1:27
			                                Name: "a"
			                                Form: regular
		`},
		{name: "a match statement then a data-modifying statement is a query", src: "EXISTS { MATCH (a) SET a.x = 1 }", want: `
			ExistsPredicate @1:1
			  NestedQuerySpecification: NestedQuerySpecification @1:8
			    Query: QuerySpecification @1:10
			      Body: ProcedureBody @1:10
			        Statements: StatementBlock @1:10
			          First: AmbientLinearDataModifyingStatementBody @1:10
			            Statements: SimpleLinearDataAccessingStatement @1:10
			              Statements: [2]
			                [0] SimpleMatchStatement @1:10
			                  Pattern: GraphPatternBindingTable @1:16
			                    Pattern: GraphPattern @1:16
			                      Paths: PathPatternList @1:16
			                        Patterns: [1]
			                          [0] PathPattern @1:16
			                            Expression: PathTerm @1:16
			                              Factors: [1]
			                                [0] PathFactor @1:16
			                                  Primary: NodePattern @1:16
			                                    Filler: ElementPatternFiller @1:17
			                                      Variable: ElementVariableDeclaration @1:17
			                                        Variable: Identifier @1:17
			                                          Name: "a"
			                                          Form: regular
			                [1] SetStatement @1:20
			                  Items: SetItemList @1:24
			                    Items: [1]
			                      [0] SetPropertyItem @1:24
			                        Variable: BindingVariableReference @1:24
			                          Variable: Identifier @1:24
			                            Name: "a"
			                            Form: regular
			                        Property: Identifier @1:26
			                          Name: "x"
			                          Form: regular
			                        Value: ExactNumericLiteral @1:30
			                          NumberParts: NumberParts
			                            Text: "1"
			                            Base: 10
			                            Mantissa: "1"
		`},
		{name: "a composite query is a query", src: "EXISTS { MATCH (a) FINISH UNION MATCH (b) FINISH }", want: `
			ExistsPredicate @1:1
			  NestedQuerySpecification: NestedQuerySpecification @1:8
			    Query: QuerySpecification @1:10
			      Body: ProcedureBody @1:10
			        Statements: StatementBlock @1:10
			          First: CompositeQueryStatement @1:10
			            Expression: CompositeQueryExpression @1:10
			              Left: CompositeQueryExpression @1:10
			                Primary: AmbientLinearQueryAndPrimitiveResult @1:10
			                  Statement: SimpleLinearQueryStatement @1:10
			                    Statements: [1]
			                      [0] SimpleMatchStatement @1:10
			                        Pattern: GraphPatternBindingTable @1:16
			                          Pattern: GraphPattern @1:16
			                            Paths: PathPatternList @1:16
			                              Patterns: [1]
			                                [0] PathPattern @1:16
			                                  Expression: PathTerm @1:16
			                                    Factors: [1]
			                                      [0] PathFactor @1:16
			                                        Primary: NodePattern @1:16
			                                          Filler: ElementPatternFiller @1:17
			                                            Variable: ElementVariableDeclaration @1:17
			                                              Variable: Identifier @1:17
			                                                Name: "a"
			                                                Form: regular
			                  Result: FinishStatement @1:20
			              Conjunction: SetOperator @1:27
			                Operator: "UNION"
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:33
			                Statement: SimpleLinearQueryStatement @1:33
			                  Statements: [1]
			                    [0] SimpleMatchStatement @1:33
			                      Pattern: GraphPatternBindingTable @1:39
			                        Pattern: GraphPattern @1:39
			                          Paths: PathPatternList @1:39
			                            Patterns: [1]
			                              [0] PathPattern @1:39
			                                Expression: PathTerm @1:39
			                                  Factors: [1]
			                                    [0] PathFactor @1:39
			                                      Primary: NodePattern @1:39
			                                        Filler: ElementPatternFiller @1:40
			                                          Variable: ElementVariableDeclaration @1:40
			                                            Variable: Identifier @1:40
			                                              Name: "b"
			                                              Form: regular
			                Result: FinishStatement @1:43
		`},
		{name: "USE opens a query", src: "EXISTS { USE g MATCH (a) RETURN a }", want: `
			ExistsPredicate @1:1
			  NestedQuerySpecification: NestedQuerySpecification @1:8
			    Query: QuerySpecification @1:10
			      Body: ProcedureBody @1:10
			        Statements: StatementBlock @1:10
			          First: CompositeQueryStatement @1:10
			            Expression: CompositeQueryExpression @1:10
			              Primary: FocusedLinearQueryStatementParts @1:10
			                Last: FocusedLinearQueryAndPrimitiveResultStatementPart @1:10
			                  UseGraph: UseGraphClause @1:10
			                    Graph: Identifier @1:14
			                      Name: "g"
			                      Form: regular
			                  Statement: SimpleLinearQueryStatement @1:16
			                    Statements: [1]
			                      [0] SimpleMatchStatement @1:16
			                        Pattern: GraphPatternBindingTable @1:22
			                          Pattern: GraphPattern @1:22
			                            Paths: PathPatternList @1:22
			                              Patterns: [1]
			                                [0] PathPattern @1:22
			                                  Expression: PathTerm @1:22
			                                    Factors: [1]
			                                      [0] PathFactor @1:22
			                                        Primary: NodePattern @1:22
			                                          Filler: ElementPatternFiller @1:23
			                                            Variable: ElementVariableDeclaration @1:23
			                                              Variable: Identifier @1:23
			                                                Name: "a"
			                                                Form: regular
			                  Result: ReturnResultStatement @1:26
			                    Return: ReturnStatement @1:26
			                      Body: ReturnStatementBody @1:33
			                        Items: ReturnItemList @1:33
			                          Items: [1]
			                            [0] ReturnItem @1:33
			                              Value: BindingVariableReference @1:33
			                                Variable: Identifier @1:33
			                                  Name: "a"
			                                  Form: regular
		`},
		{name: "RETURN opens a query", src: "EXISTS { RETURN 1 }", want: `
			ExistsPredicate @1:1
			  NestedQuerySpecification: NestedQuerySpecification @1:8
			    Query: QuerySpecification @1:10
			      Body: ProcedureBody @1:10
			        Statements: StatementBlock @1:10
			          First: CompositeQueryStatement @1:10
			            Expression: CompositeQueryExpression @1:10
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:10
			                Result: ReturnResultStatement @1:10
			                  Return: ReturnStatement @1:10
			                    Body: ReturnStatementBody @1:17
			                      Items: ReturnItemList @1:17
			                        Items: [1]
			                          [0] ReturnItem @1:17
			                            Value: ExactNumericLiteral @1:17
			                              NumberParts: NumberParts
			                                Text: "1"
			                                Base: 10
			                                Mantissa: "1"
		`},
		{name: "a nested brace opens a query", src: "EXISTS { { MATCH (a) RETURN a } }", want: `
			ExistsPredicate @1:1
			  NestedQuerySpecification: NestedQuerySpecification @1:8
			    Query: QuerySpecification @1:10
			      Body: ProcedureBody @1:10
			        Statements: StatementBlock @1:10
			          First: CompositeQueryStatement @1:10
			            Expression: CompositeQueryExpression @1:10
			              Primary: NestedQuerySpecification @1:10
			                Query: QuerySpecification @1:12
			                  Body: ProcedureBody @1:12
			                    Statements: StatementBlock @1:12
			                      First: CompositeQueryStatement @1:12
			                        Expression: CompositeQueryExpression @1:12
			                          Primary: AmbientLinearQueryAndPrimitiveResult @1:12
			                            Statement: SimpleLinearQueryStatement @1:12
			                              Statements: [1]
			                                [0] SimpleMatchStatement @1:12
			                                  Pattern: GraphPatternBindingTable @1:18
			                                    Pattern: GraphPattern @1:18
			                                      Paths: PathPatternList @1:18
			                                        Patterns: [1]
			                                          [0] PathPattern @1:18
			                                            Expression: PathTerm @1:18
			                                              Factors: [1]
			                                                [0] PathFactor @1:18
			                                                  Primary: NodePattern @1:18
			                                                    Filler: ElementPatternFiller @1:19
			                                                      Variable: ElementVariableDeclaration @1:19
			                                                        Variable: Identifier @1:19
			                                                          Name: "a"
			                                                          Form: regular
			                            Result: ReturnResultStatement @1:22
			                              Return: ReturnStatement @1:22
			                                Body: ReturnStatementBody @1:29
			                                  Items: ReturnItemList @1:29
			                                    Items: [1]
			                                      [0] ReturnItem @1:29
			                                        Value: BindingVariableReference @1:29
			                                          Variable: Identifier @1:29
			                                            Name: "a"
			                                            Form: regular
		`},
		// A binding variable definition opens a procedure body at a word that
		// is not reserved (bd gqlc-ie2fj.6.9 review finding 1).
		{name: "GRAPH opens a query", src: "EXISTS { GRAPH g = CURRENT_GRAPH MATCH (n) RETURN n }", want: `
			ExistsPredicate @1:1
			  NestedQuerySpecification: NestedQuerySpecification @1:8
			    Query: QuerySpecification @1:10
			      Body: ProcedureBody @1:10
			        Bindings: BindingVariableDefinitionBlock @1:10
			          Definitions: [1]
			            [0] GraphVariableDefinition @1:10
			              Variable: Identifier @1:16
			                Name: "g"
			                Form: regular
			              Initializer: OptTypedGraphInitializer @1:18
			                Initializer: GraphInitializer @1:18
			                  Expression: CurrentGraph @1:20
			        Statements: StatementBlock @1:34
			          First: CompositeQueryStatement @1:34
			            Expression: CompositeQueryExpression @1:34
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:34
			                Statement: SimpleLinearQueryStatement @1:34
			                  Statements: [1]
			                    [0] SimpleMatchStatement @1:34
			                      Pattern: GraphPatternBindingTable @1:40
			                        Pattern: GraphPattern @1:40
			                          Paths: PathPatternList @1:40
			                            Patterns: [1]
			                              [0] PathPattern @1:40
			                                Expression: PathTerm @1:40
			                                  Factors: [1]
			                                    [0] PathFactor @1:40
			                                      Primary: NodePattern @1:40
			                                        Filler: ElementPatternFiller @1:41
			                                          Variable: ElementVariableDeclaration @1:41
			                                            Variable: Identifier @1:41
			                                              Name: "n"
			                                              Form: regular
			                Result: ReturnResultStatement @1:44
			                  Return: ReturnStatement @1:44
			                    Body: ReturnStatementBody @1:51
			                      Items: ReturnItemList @1:51
			                        Items: [1]
			                          [0] ReturnItem @1:51
			                            Value: BindingVariableReference @1:51
			                              Variable: Identifier @1:51
			                                Name: "n"
			                                Form: regular
		`},
		{name: "TABLE opens a query", src: "EXISTS { TABLE t = { MATCH (n) RETURN n } MATCH (n) RETURN n }", want: `
			ExistsPredicate @1:1
			  NestedQuerySpecification: NestedQuerySpecification @1:8
			    Query: QuerySpecification @1:10
			      Body: ProcedureBody @1:10
			        Bindings: BindingVariableDefinitionBlock @1:10
			          Definitions: [1]
			            [0] BindingTableVariableDefinition @1:10
			              Variable: Identifier @1:16
			                Name: "t"
			                Form: regular
			              Initializer: OptTypedBindingTableInitializer @1:18
			                Initializer: BindingTableInitializer @1:18
			                  Expression: NestedQuerySpecification @1:20
			                    Query: QuerySpecification @1:22
			                      Body: ProcedureBody @1:22
			                        Statements: StatementBlock @1:22
			                          First: CompositeQueryStatement @1:22
			                            Expression: CompositeQueryExpression @1:22
			                              Primary: AmbientLinearQueryAndPrimitiveResult @1:22
			                                Statement: SimpleLinearQueryStatement @1:22
			                                  Statements: [1]
			                                    [0] SimpleMatchStatement @1:22
			                                      Pattern: GraphPatternBindingTable @1:28
			                                        Pattern: GraphPattern @1:28
			                                          Paths: PathPatternList @1:28
			                                            Patterns: [1]
			                                              [0] PathPattern @1:28
			                                                Expression: PathTerm @1:28
			                                                  Factors: [1]
			                                                    [0] PathFactor @1:28
			                                                      Primary: NodePattern @1:28
			                                                        Filler: ElementPatternFiller @1:29
			                                                          Variable: ElementVariableDeclaration @1:29
			                                                            Variable: Identifier @1:29
			                                                              Name: "n"
			                                                              Form: regular
			                                Result: ReturnResultStatement @1:32
			                                  Return: ReturnStatement @1:32
			                                    Body: ReturnStatementBody @1:39
			                                      Items: ReturnItemList @1:39
			                                        Items: [1]
			                                          [0] ReturnItem @1:39
			                                            Value: BindingVariableReference @1:39
			                                              Variable: Identifier @1:39
			                                                Name: "n"
			                                                Form: regular
			        Statements: StatementBlock @1:43
			          First: CompositeQueryStatement @1:43
			            Expression: CompositeQueryExpression @1:43
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:43
			                Statement: SimpleLinearQueryStatement @1:43
			                  Statements: [1]
			                    [0] SimpleMatchStatement @1:43
			                      Pattern: GraphPatternBindingTable @1:49
			                        Pattern: GraphPattern @1:49
			                          Paths: PathPatternList @1:49
			                            Patterns: [1]
			                              [0] PathPattern @1:49
			                                Expression: PathTerm @1:49
			                                  Factors: [1]
			                                    [0] PathFactor @1:49
			                                      Primary: NodePattern @1:49
			                                        Filler: ElementPatternFiller @1:50
			                                          Variable: ElementVariableDeclaration @1:50
			                                            Variable: Identifier @1:50
			                                              Name: "n"
			                                              Form: regular
			                Result: ReturnResultStatement @1:53
			                  Return: ReturnStatement @1:53
			                    Body: ReturnStatementBody @1:60
			                      Items: ReturnItemList @1:60
			                        Items: [1]
			                          [0] ReturnItem @1:60
			                            Value: BindingVariableReference @1:60
			                              Variable: Identifier @1:60
			                                Name: "n"
			                                Form: regular
		`},
		{name: "BINDING TABLE opens a query", src: "EXISTS { BINDING TABLE t = { MATCH (n) RETURN n } MATCH (n) RETURN n }", want: `
			ExistsPredicate @1:1
			  NestedQuerySpecification: NestedQuerySpecification @1:8
			    Query: QuerySpecification @1:10
			      Body: ProcedureBody @1:10
			        Bindings: BindingVariableDefinitionBlock @1:10
			          Definitions: [1]
			            [0] BindingTableVariableDefinition @1:10
			              Binding: true
			              Variable: Identifier @1:24
			                Name: "t"
			                Form: regular
			              Initializer: OptTypedBindingTableInitializer @1:26
			                Initializer: BindingTableInitializer @1:26
			                  Expression: NestedQuerySpecification @1:28
			                    Query: QuerySpecification @1:30
			                      Body: ProcedureBody @1:30
			                        Statements: StatementBlock @1:30
			                          First: CompositeQueryStatement @1:30
			                            Expression: CompositeQueryExpression @1:30
			                              Primary: AmbientLinearQueryAndPrimitiveResult @1:30
			                                Statement: SimpleLinearQueryStatement @1:30
			                                  Statements: [1]
			                                    [0] SimpleMatchStatement @1:30
			                                      Pattern: GraphPatternBindingTable @1:36
			                                        Pattern: GraphPattern @1:36
			                                          Paths: PathPatternList @1:36
			                                            Patterns: [1]
			                                              [0] PathPattern @1:36
			                                                Expression: PathTerm @1:36
			                                                  Factors: [1]
			                                                    [0] PathFactor @1:36
			                                                      Primary: NodePattern @1:36
			                                                        Filler: ElementPatternFiller @1:37
			                                                          Variable: ElementVariableDeclaration @1:37
			                                                            Variable: Identifier @1:37
			                                                              Name: "n"
			                                                              Form: regular
			                                Result: ReturnResultStatement @1:40
			                                  Return: ReturnStatement @1:40
			                                    Body: ReturnStatementBody @1:47
			                                      Items: ReturnItemList @1:47
			                                        Items: [1]
			                                          [0] ReturnItem @1:47
			                                            Value: BindingVariableReference @1:47
			                                              Variable: Identifier @1:47
			                                                Name: "n"
			                                                Form: regular
			        Statements: StatementBlock @1:51
			          First: CompositeQueryStatement @1:51
			            Expression: CompositeQueryExpression @1:51
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:51
			                Statement: SimpleLinearQueryStatement @1:51
			                  Statements: [1]
			                    [0] SimpleMatchStatement @1:51
			                      Pattern: GraphPatternBindingTable @1:57
			                        Pattern: GraphPattern @1:57
			                          Paths: PathPatternList @1:57
			                            Patterns: [1]
			                              [0] PathPattern @1:57
			                                Expression: PathTerm @1:57
			                                  Factors: [1]
			                                    [0] PathFactor @1:57
			                                      Primary: NodePattern @1:57
			                                        Filler: ElementPatternFiller @1:58
			                                          Variable: ElementVariableDeclaration @1:58
			                                            Variable: Identifier @1:58
			                                              Name: "n"
			                                              Form: regular
			                Result: ReturnResultStatement @1:61
			                  Return: ReturnStatement @1:61
			                    Body: ReturnStatementBody @1:68
			                      Items: ReturnItemList @1:68
			                        Items: [1]
			                          [0] ReturnItem @1:68
			                            Value: BindingVariableReference @1:68
			                              Variable: Identifier @1:68
			                                Name: "n"
			                                Form: regular
		`},
		{name: "PROPERTY GRAPH opens a query", src: "EXISTS { PROPERTY GRAPH g = CURRENT_GRAPH MATCH (n) RETURN n }", want: `
			ExistsPredicate @1:1
			  NestedQuerySpecification: NestedQuerySpecification @1:8
			    Query: QuerySpecification @1:10
			      Body: ProcedureBody @1:10
			        Bindings: BindingVariableDefinitionBlock @1:10
			          Definitions: [1]
			            [0] GraphVariableDefinition @1:10
			              Property: true
			              Variable: Identifier @1:25
			                Name: "g"
			                Form: regular
			              Initializer: OptTypedGraphInitializer @1:27
			                Initializer: GraphInitializer @1:27
			                  Expression: CurrentGraph @1:29
			        Statements: StatementBlock @1:43
			          First: CompositeQueryStatement @1:43
			            Expression: CompositeQueryExpression @1:43
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:43
			                Statement: SimpleLinearQueryStatement @1:43
			                  Statements: [1]
			                    [0] SimpleMatchStatement @1:43
			                      Pattern: GraphPatternBindingTable @1:49
			                        Pattern: GraphPattern @1:49
			                          Paths: PathPatternList @1:49
			                            Patterns: [1]
			                              [0] PathPattern @1:49
			                                Expression: PathTerm @1:49
			                                  Factors: [1]
			                                    [0] PathFactor @1:49
			                                      Primary: NodePattern @1:49
			                                        Filler: ElementPatternFiller @1:50
			                                          Variable: ElementVariableDeclaration @1:50
			                                            Variable: Identifier @1:50
			                                              Name: "n"
			                                              Form: regular
			                Result: ReturnResultStatement @1:53
			                  Return: ReturnStatement @1:53
			                    Body: ReturnStatementBody @1:60
			                      Items: ReturnItemList @1:60
			                        Items: [1]
			                          [0] ReturnItem @1:60
			                            Value: BindingVariableReference @1:60
			                              Variable: Identifier @1:60
			                                Name: "n"
			                                Form: regular
		`},
		{name: "VALUE opens a query", src: "EXISTS { VALUE v = 1 MATCH (n) RETURN n }", want: `
			ExistsPredicate @1:1
			  NestedQuerySpecification: NestedQuerySpecification @1:8
			    Query: QuerySpecification @1:10
			      Body: ProcedureBody @1:10
			        Bindings: BindingVariableDefinitionBlock @1:10
			          Definitions: [1]
			            [0] ValueVariableDefinition @1:10
			              Variable: Identifier @1:16
			                Name: "v"
			                Form: regular
			              Initializer: OptTypedValueInitializer @1:18
			                Initializer: ValueInitializer @1:18
			                  Expression: ExactNumericLiteral @1:20
			                    NumberParts: NumberParts
			                      Text: "1"
			                      Base: 10
			                      Mantissa: "1"
			        Statements: StatementBlock @1:22
			          First: CompositeQueryStatement @1:22
			            Expression: CompositeQueryExpression @1:22
			              Primary: AmbientLinearQueryAndPrimitiveResult @1:22
			                Statement: SimpleLinearQueryStatement @1:22
			                  Statements: [1]
			                    [0] SimpleMatchStatement @1:22
			                      Pattern: GraphPatternBindingTable @1:28
			                        Pattern: GraphPattern @1:28
			                          Paths: PathPatternList @1:28
			                            Patterns: [1]
			                              [0] PathPattern @1:28
			                                Expression: PathTerm @1:28
			                                  Factors: [1]
			                                    [0] PathFactor @1:28
			                                      Primary: NodePattern @1:28
			                                        Filler: ElementPatternFiller @1:29
			                                          Variable: ElementVariableDeclaration @1:29
			                                            Variable: Identifier @1:29
			                                              Name: "n"
			                                              Form: regular
			                Result: ReturnResultStatement @1:32
			                  Return: ReturnStatement @1:32
			                    Body: ReturnStatementBody @1:39
			                      Items: ReturnItemList @1:39
			                        Items: [1]
			                          [0] ReturnItem @1:39
			                            Value: BindingVariableReference @1:39
			                              Variable: Identifier @1:39
			                                Name: "n"
			                                Form: regular
		`},
		{name: "GRAPH before = is a path variable", src: "EXISTS { GRAPH = (n) }", want: `
			ExistsPredicate @1:1
			  GraphPattern: GraphPattern @1:10
			    Paths: PathPatternList @1:10
			      Patterns: [1]
			        [0] PathPattern @1:10
			          Variable: PathVariableDeclaration @1:10
			            Variable: Identifier @1:10
			              Name: "GRAPH"
			              Form: regular
			          Expression: PathTerm @1:18
			            Factors: [1]
			              [0] PathFactor @1:18
			                Primary: NodePattern @1:18
			                  Filler: ElementPatternFiller @1:19
			                    Variable: ElementVariableDeclaration @1:19
			                      Variable: Identifier @1:19
			                        Name: "n"
			                        Form: regular
		`},
		{name: "a path mode opens a graph pattern", src: "EXISTS { TRAIL (a)-[e]->(b) }", want: `
			ExistsPredicate @1:1
			  GraphPattern: GraphPattern @1:10
			    Paths: PathPatternList @1:10
			      Patterns: [1]
			        [0] PathPattern @1:10
			          Prefix: PathModePrefix @1:10
			            Mode: PathMode @1:10
			              Mode: TRAIL
			          Expression: PathTerm @1:16
			            Factors: [3]
			              [0] PathFactor @1:16
			                Primary: NodePattern @1:16
			                  Filler: ElementPatternFiller @1:17
			                    Variable: ElementVariableDeclaration @1:17
			                      Variable: Identifier @1:17
			                        Name: "a"
			                        Form: regular
			              [1] PathFactor @1:19
			                Primary: FullEdgePattern @1:19
			                  Direction: pointing right
			                  Filler: ElementPatternFiller @1:21
			                    Variable: ElementVariableDeclaration @1:21
			                      Variable: Identifier @1:21
			                        Name: "e"
			                        Form: regular
			              [2] PathFactor @1:25
			                Primary: NodePattern @1:25
			                  Filler: ElementPatternFiller @1:26
			                    Variable: ElementVariableDeclaration @1:26
			                      Variable: Identifier @1:26
			                        Name: "b"
			                        Form: regular
		`},
		{name: "neither brace nor parenthesis", src: "EXISTS a", err: `1:8: syntax error: found "a", expected "{" or "("`},
		{name: "nothing", src: "EXISTS", err: `1:7: syntax error: found end of input, expected "{" or "("`},
	})
}

// TestExistsBracesQuery pins gqlc's decision at the left brace after EXISTS
// directly, apart from what the areas behind each alternative parse: true for
// a nested query specification, false for a graph pattern or a match
// statement block.
func TestExistsBracesQuery(t *testing.T) {
	for src, want := range map[string]bool{
		"{ (a) }":                              false,
		"{ -[e]-> }":                           false,
		"{ p = (a) }":                          false,
		"{ GRAPH = (a) }":                      false,
		"{ TABLE = (a) }":                      false,
		`{ "g" = (a) }`:                        false,
		"{ REPEATABLE ELEMENTS (a) }":          false,
		"{ DIFFERENT EDGES (a) }":              false,
		"{ WALK (a) }":                         false,
		"{ TRAIL PATH (a) }":                   false,
		"{ SIMPLE (a) }":                       false,
		"{ ACYCLIC (a) }":                      false,
		"{ ALL (a) }":                          false,
		"{ ANY SHORTEST (a) }":                 false,
		"{ SHORTEST 2 (a) }":                   false,
		"{ MATCH (a) }":                        false,
		"{ OPTIONAL MATCH (a) }":               false,
		"{ MATCH (a) RETURN a }":               true,
		"{ { MATCH (a) RETURN a } }":           true,
		"{ RETURN 1 }":                         true,
		"{ USE g MATCH (a) RETURN a }":         true,
		"{ AT /s MATCH (a) RETURN a }":         true,
		"{ VALUE v = 1 RETURN v }":             true,
		"{ GRAPH g = CURRENT_GRAPH RETURN 1 }": true,
		"{ TABLE t = { RETURN 1 } RETURN 1 }":  true,
		"{ PROPERTY GRAPH g = g RETURN 1 }":    true,
		"{ BINDING TABLE t = t RETURN 1 }":     true,
		// A word is looked up case-insensitively (bd gqlc-ie2fj.6.9.2).
		"{ trail (a) }":          false,
		"{ any shortest (a) }":   false,
		"{ Repeatable (a) }":     false,
		"{ match (a) return a }": true,
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		mustEqual(t, want, p.existsBracesQuery(), "%q", src)
		mustTrue(t, p.atSymbol("{"), "%q: consumed", src)
	}
}

// TestQueryStatementInBraces pins the look-ahead behind existsBracesQuery:
// it counts every bracket, and consumes nothing.
func TestQueryStatementInBraces(t *testing.T) {
	for src, want := range map[string]bool{
		"{ MATCH (a) RETURN a }":            true,
		"{ MATCH (a)-[e]->(b) }":            false,
		"{ MATCH (a)-[e]->(b) RETURN a }":   true,
		"{ MATCH (a)~[e]~(b) RETURN a }":    true,
		"{ MATCH (a)-[e WHERE e.x]->(b) }":  false,
		"{ MATCH (a)-/ L /->(b) RETURN a }": true,
		"{ MATCH (a WHERE (RETURN)) }":      false,
		"{ MATCH (a) } RETURN a":            false,
		"{ MATCH (a)":                       false,
		"{ MATCH 'a":                        false,
		// A query word nested a level deeper is not at the brace's depth.
		"{ MATCH (a) WHERE EXISTS { MATCH (b) RETURN b } }": false,
		"{ MATCH (a) WHERE EXISTS { MATCH (b) } RETURN a }": true,
	} {
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		mustEqual(t, want, p.queryStatementInBraces(), "%q", src)
		mustTrue(t, p.atSymbol("{"), "%q: consumed", src)
	}
}

// TestQueryInBracesIsTheScansAnswer checks the answers queryStatementInBraces
// records for nested brackets against a scan from each bracket itself: asking
// at the outer brace first must not change what an inner one is told.
func TestQueryInBracesIsTheScansAnswer(t *testing.T) {
	for _, src := range []string{
		"{ MATCH (a) WHERE EXISTS { MATCH (b) RETURN b } }",
		"{ MATCH (a) WHERE EXISTS { MATCH (b) } RETURN a }",
		"{ MATCH (a)-[e WHERE EXISTS { RETURN 1 }]->(b) WHERE EXISTS { MATCH (c) } }",
		"{ MATCH (a) WHERE EXISTS { MATCH (b) WHERE EXISTS { MATCH (c) RETURN c",
		"{ MATCH (a) WHERE EXISTS { MATCH (b) RETURN b }) RETURN a }",
	} {
		toks := lex(src)
		for i, tok := range toks {
			if !isSymbol(tok, "{") {
				continue
			}
			fresh, err := newParser([]byte(src), nil)
			mustNoError(t, err)
			cached, err := newParser([]byte(src), nil)
			mustNoError(t, err)
			cached.queryStatementInBraces()
			for range i {
				fresh.consume()
				cached.consume()
			}
			want := fresh.queryStatementInBraces()
			mustEqual(t, want, cached.queryStatementInBraces(), "%q: the brace at %s", src, tok.pos)
		}
	}
}

// TestExistsLookaheadIsLinear holds existsBracesQuery's look-ahead to a
// bounded number of looks per token over nested EXISTS { MATCH ... } (ADR 0052,
// Testing 6; bd gqlc-ie2fj.6.9.2). Each level's brace asks whether a query
// statement stands at its depth; answering by scanning to the closing brace
// every time reads the enclosing levels' text again at each level, so the
// looks grow with the square of the nesting. Measured 2026-12-06 before the fix,
// from 8 to 64 levels the peeks grew 16.6-fold (1430 to 23774).
func TestExistsLookaheadIsLinear(t *testing.T) {
	peeks := func(depth int) int {
		src := "MATCH (a) WHERE " + strings.Repeat("EXISTS { MATCH (a) WHERE ", depth) + "TRUE" +
			strings.Repeat(" }", depth) + " RETURN a"
		p, err := newParser([]byte(src), nil)
		mustNoError(t, err)
		_, err = p.parseGQLProgram()
		mustNoError(t, p.finish(err), "depth %d", depth)
		return p.peeks
	}
	small, large := peeks(8), peeks(64)
	mustTrue(t, large <= 8*small*3/2, "peeks grew from %d to %d over an 8-fold nesting, past 12-fold", small, large)
}

// TestPredicateParts pins each predicate's second part, as area VEXP reads it
// for a <when operand>, and the productions inside them.
func TestPredicateParts(t *testing.T) {
	testProduction(t, (*parser).parseNullPredicatePart2, []productionCase{
		{name: "IS NULL", src: "IS NULL", want: "NullPredicatePart2 @1:1\n"},
		{name: "IS NOT NULL in any case", src: "is Not null", want: "NullPredicatePart2 @1:1\n  Not: true\n"},
		{name: "no IS", src: "NULL", err: `1:1: syntax error: found "NULL", expected IS`},
		{name: "a truth value", src: "IS NOT TRUE", err: `1:8: syntax error: found "TRUE", expected NULL`},
		{name: "IS alone", src: "IS", err: `1:3: syntax error: found end of input, expected NULL`},
	})
	testProduction(t, (*parser).parseDirectedPredicatePart2, []productionCase{
		{name: "IS DIRECTED", src: "IS DIRECTED", want: "DirectedPredicatePart2 @1:1\n"},
		{name: "IS NOT DIRECTED", src: "IS NOT DIRECTED", want: "DirectedPredicatePart2 @1:1\n  Not: true\n"},
		{name: "NOT NOT", src: "IS NOT NOT DIRECTED", err: `1:8: syntax error: found "NOT", expected DIRECTED`},
	})
	testProduction(t, (*parser).parseNormalizedPredicatePart2, []productionCase{
		{name: "IS NORMALIZED", src: "IS NORMALIZED", want: "NormalizedPredicatePart2 @1:1\n"},
		{name: "IS NOT NORMALIZED", src: "IS NOT NORMALIZED", want: "NormalizedPredicatePart2 @1:1\n  Not: true\n"},
		{name: "a normal form", src: "IS NFD NORMALIZED", want: `
			NormalizedPredicatePart2 @1:1
			  NormalForm: NormalForm @1:4
			    Form: "NFD"
		`},
		{name: "neither", src: "IS NULL", err: `1:4: syntax error: found "NULL", expected <normal form> or NORMALIZED`},
	})
	testProduction(t, (*parser).parseValueTypePredicatePart2, []productionCase{
		{name: "TYPED", src: "IS TYPED STRING", want: `
			ValueTypePredicatePart2 @1:1
			  Typed: Typed @1:4
			    Keyword: true
			  Type: CharacterStringType @1:10
			    Name: "STRING"
		`},
		{name: "double colon", src: "IS NOT ::INT", want: `
			ValueTypePredicatePart2 @1:1
			  Not: true
			  Typed: Typed @1:8
			  Type: SignedBinaryExactNumericType @1:10
			    Name: "INT"
		`},
		{name: "no typed", src: "IS INT", err: `1:4: syntax error: found "INT", expected "::" or TYPED`},
	})
	testProduction(t, (*parser).parseIsLabeledOrColon, []productionCase{
		{name: "colon", src: ":", want: "IsLabeledOrColon @1:1\n  Colon: true\n"},
		{name: "IS LABELED", src: "IS LABELED", want: "IsLabeledOrColon @1:1\n"},
		{name: "IS NOT LABELED", src: "IS NOT LABELED", want: "IsLabeledOrColon @1:1\n  Not: true\n"},
		{name: "no IS", src: "LABELED", err: `1:1: syntax error: found "LABELED", expected IS or ":"`},
		{name: "a double colon", src: "::", err: `1:1: syntax error: found "::", expected IS or ":"`},
		{name: "IS NULL", src: "IS NULL", err: `1:4: syntax error: found "NULL", expected LABELED`},
	})
	testProduction(t, (*parser).parseLabeledPredicatePart2, []productionCase{
		{name: "colon", src: ":L", want: `
			LabeledPredicatePart2 @1:1
			  IsLabeledOrColon: IsLabeledOrColon @1:1
			    Colon: true
			  Label: Identifier @1:2
			    Name: "L"
			    Form: regular
		`},
		{name: "IS LABELED", src: "IS LABELED L&M", want: `
			LabeledPredicatePart2 @1:1
			  IsLabeledOrColon: IsLabeledOrColon @1:1
			  Label: LabelConjunction @1:12
			    Left: Identifier @1:12
			      Name: "L"
			      Form: regular
			    Right: Identifier @1:14
			      Name: "M"
			      Form: regular
		`},
		{name: "neither", src: "IS L", err: `1:4: syntax error: found "L", expected LABELED`},
	})
	testProduction(t, (*parser).parseSourcePredicatePart2, []productionCase{
		{name: "IS SOURCE OF", src: "IS SOURCE OF e", want: `
			SourcePredicatePart2 @1:1
			  Edge: ElementVariableReference @1:14
			    Reference: BindingVariableReference @1:14
			      Variable: Identifier @1:14
			        Name: "e"
			        Form: regular
		`},
		{name: "IS NOT SOURCE OF", src: "IS NOT SOURCE OF e", want: `
			SourcePredicatePart2 @1:1
			  Not: true
			  Edge: ElementVariableReference @1:18
			    Reference: BindingVariableReference @1:18
			      Variable: Identifier @1:18
			        Name: "e"
			        Form: regular
		`},
		{name: "destination", src: "IS DESTINATION OF e", err: `1:4: syntax error: found "DESTINATION", expected SOURCE`},
		{name: "no OF", src: "IS SOURCE e", err: `1:11: syntax error: found "e", expected OF`},
	})
	testProduction(t, (*parser).parseDestinationPredicatePart2, []productionCase{
		{name: "IS DESTINATION OF", src: "IS DESTINATION OF e", want: `
			DestinationPredicatePart2 @1:1
			  Edge: ElementVariableReference @1:19
			    Reference: BindingVariableReference @1:19
			      Variable: Identifier @1:19
			        Name: "e"
			        Form: regular
		`},
		{name: "IS NOT DESTINATION OF", src: "IS NOT DESTINATION OF e", want: `
			DestinationPredicatePart2 @1:1
			  Not: true
			  Edge: ElementVariableReference @1:23
			    Reference: BindingVariableReference @1:23
			      Variable: Identifier @1:23
			        Name: "e"
			        Form: regular
		`},
		{name: "source", src: "IS SOURCE OF e", err: `1:4: syntax error: found "SOURCE", expected DESTINATION`},
	})
	for name, parse := range map[string]func(*parser) (*ast.ElementVariableReference, error){
		"node reference": (*parser).parseNodeReference,
		"edge reference": (*parser).parseEdgeReference,
	} {
		t.Run(name, func(t *testing.T) {
			testProduction(t, parse, []productionCase{
				{name: "a variable", src: "a", want: `
					ElementVariableReference @1:1
					  Reference: BindingVariableReference @1:1
					    Variable: Identifier @1:1
					      Name: "a"
					      Form: regular
				`},
			})
		})
	}
}

// TestOperandPredicates pins the parse function of each predicate that
// follows an operand: the engine at the predicate level, held to give that
// predicate.
func TestOperandPredicates(t *testing.T) {
	withPRED(t)
	testProduction(t, (*parser).parseNullPredicate, []productionCase{
		{name: "null predicate", src: "a IS NULL", want: "NullPredicate @1:1\n  Operand: BindingVariableReference @1:1\n  Part2: NullPredicatePart2 @1:3\n"},
		{name: "another predicate", src: "a IS DIRECTED", err: `1:14: syntax error: found end of input, expected <null predicate part 2>`},
		{name: "no predicate", src: "a", err: `1:2: syntax error: found end of input`},
	})
	testProduction(t, (*parser).parseDirectedPredicate, []productionCase{
		{name: "directed predicate", src: "a IS NOT DIRECTED", want: `
			DirectedPredicate @1:1
			  Operand: BindingVariableReference @1:1
			  Part2: DirectedPredicatePart2 @1:3
			    Not: true
		`},
		{name: "of a literal", src: "1 IS DIRECTED", err: `1:3: syntax error: found "IS"`},
		{name: "another predicate", src: "a IS NULL", err: `1:10: syntax error: found end of input, expected <directed predicate part 2>`},
	})
	testProduction(t, (*parser).parseNormalizedPredicate, []productionCase{
		{name: "normalized predicate", src: "a IS NORMALIZED", want: "NormalizedPredicate @1:1\n  Operand: BindingVariableReference @1:1\n  Part2: NormalizedPredicatePart2 @1:3\n"},
		{name: "a comparison", src: "a = b", err: `1:6: syntax error: found end of input, expected <normalized predicate part 2>`},
	})
	testProduction(t, (*parser).parseValueTypePredicate, []productionCase{
		{name: "value type predicate", src: "a IS TYPED INT", want: `
			ValueTypePredicate @1:1
			  Operand: BindingVariableReference @1:1
			  Part2: ValueTypePredicatePart2 @1:3
			    Typed: Typed @1:6
			      Keyword: true
			    Type: SignedBinaryExactNumericType @1:12
			      Name: "INT"
		`},
		{name: "another predicate", src: "a IS NULL", err: `1:10: syntax error: found end of input, expected <value type predicate part 2>`},
	})
	testProduction(t, (*parser).parseLabeledPredicate, []productionCase{
		{name: "labeled predicate", src: "a:L", want: `
			LabeledPredicate @1:1
			  Operand: BindingVariableReference @1:1
			  Part2: LabeledPredicatePart2 @1:2
			    IsLabeledOrColon: IsLabeledOrColon @1:2
			      Colon: true
			    Label: Identifier @1:3
			      Name: "L"
			      Form: regular
		`},
		{name: "another predicate", src: "a IS NULL", err: `1:10: syntax error: found end of input, expected <labeled predicate part 2>`},
	})
	testProduction(t, (*parser).parseSourceDestinationPredicate, []productionCase{
		{name: "source predicate", src: "a IS SOURCE OF e", want: `
			SourceDestinationPredicate @1:1
			  Node: BindingVariableReference @1:1
			  Source: SourcePredicatePart2 @1:3
			    Edge: ElementVariableReference @1:16
			      Reference: BindingVariableReference @1:16
			        Variable: Identifier @1:16
			          Name: "e"
			          Form: regular
		`},
		{name: "destination predicate", src: "a IS DESTINATION OF e", want: `
			SourceDestinationPredicate @1:1
			  Node: BindingVariableReference @1:1
			  Destination: DestinationPredicatePart2 @1:3
			    Edge: ElementVariableReference @1:21
			      Reference: BindingVariableReference @1:21
			        Variable: Identifier @1:21
			          Name: "e"
			          Form: regular
		`},
		{name: "another predicate", src: "a IS NULL", err: `1:10: syntax error: found end of input, expected <source predicate part 2>`},
	})
}

// TestReferenceListPredicates pins <all_different predicate>, <same
// predicate> and <property_exists predicate>.
func TestReferenceListPredicates(t *testing.T) {
	testProduction(t, (*parser).parseAllDifferentPredicate, []productionCase{
		{name: "three references", src: "ALL_DIFFERENT(a, b, c)", want: `
			AllDifferentPredicate @1:1
			  References: [3]
			    [0] ElementVariableReference @1:15
			      Reference: BindingVariableReference @1:15
			        Variable: Identifier @1:15
			          Name: "a"
			          Form: regular
			    [1] ElementVariableReference @1:18
			      Reference: BindingVariableReference @1:18
			        Variable: Identifier @1:18
			          Name: "b"
			          Form: regular
			    [2] ElementVariableReference @1:21
			      Reference: BindingVariableReference @1:21
			        Variable: Identifier @1:21
			          Name: "c"
			          Form: regular
		`},
		{name: "no parenthesis", src: "ALL_DIFFERENT a", err: `1:15: syntax error: found "a", expected "("`},
		{name: "one reference", src: "ALL_DIFFERENT(a)", err: `1:16: syntax error: found ")", expected ","`},
	})
	testProduction(t, (*parser).parseSamePredicate, []productionCase{
		{name: "two references", src: "same(a,b)", want: `
			SamePredicate @1:1
			  References: [2]
			    [0] ElementVariableReference @1:6
			      Reference: BindingVariableReference @1:6
			        Variable: Identifier @1:6
			          Name: "a"
			          Form: regular
			    [1] ElementVariableReference @1:8
			      Reference: BindingVariableReference @1:8
			        Variable: Identifier @1:8
			          Name: "b"
			          Form: regular
		`},
		{name: "unclosed", src: "SAME(a, b", err: `1:10: syntax error: found end of input, expected "," or ")"`},
		{name: "no references", src: "SAME()", err: `1:6: syntax error: found ")", expected <binding variable>`},
	})
	testProduction(t, (*parser).parsePropertyExistsPredicate, []productionCase{
		{name: "reference and property", src: "PROPERTY_EXISTS(a, name)", want: `
			PropertyExistsPredicate @1:1
			  Reference: ElementVariableReference @1:17
			    Reference: BindingVariableReference @1:17
			      Variable: Identifier @1:17
			        Name: "a"
			        Form: regular
			  Property: Identifier @1:20
			    Name: "name"
			    Form: regular
		`},
		{name: "no parenthesis", src: "PROPERTY_EXISTS a", err: `1:17: syntax error: found "a", expected "("`},
		{name: "no property", src: "PROPERTY_EXISTS(a)", err: `1:18: syntax error: found ")", expected ","`},
	})
}
