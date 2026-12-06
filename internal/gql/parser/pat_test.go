package parser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area PAT's tests, and its registration with the ISO production gate
// (gate_test.go). Area PAT owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "PAT", bead: "gqlc-ie2fj.6.7", files: []string{"pat.go"}, absentRatchet: 0})
}

// TestPATAcrossAreas pins where area PAT hands over to the productions of
// other areas: LABEL's <is or colon>, LBLQ's <label expression>, <graph pattern
// quantifier> and <simplified path pattern expression>, PRED's <search
// condition>, VEXP's <value expression> and <non-negative integer
// specification>, and EDGE's <edge synonym>. Each row pins the whole tree, or
// the exact error, the parse reaches through those areas.
func TestPATAcrossAreas(t *testing.T) {
	t.Run("GraphPattern", func(t *testing.T) {
		testProduction(t, (*parser).parseGraphPattern, []productionCase{
			{name: "graph pattern where clause", src: "(a) WHERE x", want: `
				GraphPattern @1:1
				  Paths: PathPatternList @1:1
				    Patterns: [1]
				      [0] PathPattern @1:1
				        Expression: PathTerm @1:1
				          Factors: [1]
				            [0] PathFactor @1:1
				              Primary: NodePattern @1:1
				                Filler: ElementPatternFiller @1:2
				                  Variable: ElementVariableDeclaration @1:2
				                    Variable: Identifier @1:2
				                      Name: "a"
				                      Form: regular
				  Where: GraphPatternWhereClause @1:5
				    Condition: BindingVariableReference @1:11
				      Variable: Identifier @1:11
				        Name: "x"
				        Form: regular
			`},
			{name: "different edge", src: "DIFFERENT EDGE (a)", want: `
				GraphPattern @1:1
				  MatchMode: DifferentEdgesMatchMode @1:1
				    Edges: EdgeBindingsOrEdges @1:11
				      Synonym: EdgeSynonym @1:11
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
			`},
			{name: "different relationship bindings", src: "DIFFERENT RELATIONSHIP BINDINGS (a)", want: `
				GraphPattern @1:1
				  MatchMode: DifferentEdgesMatchMode @1:1
				    Edges: EdgeBindingsOrEdges @1:11
				      Synonym: EdgeSynonym @1:11
				        Relationship: true
				      Bindings: true
				  Paths: PathPatternList @1:33
				    Patterns: [1]
				      [0] PathPattern @1:33
				        Expression: PathTerm @1:33
				          Factors: [1]
				            [0] PathFactor @1:33
				              Primary: NodePattern @1:33
				                Filler: ElementPatternFiller @1:34
				                  Variable: ElementVariableDeclaration @1:34
				                    Variable: Identifier @1:34
				                      Name: "a"
				                      Form: regular
			`},
			{name: "BINDINGS as the path variable after an edge synonym", src: "DIFFERENT EDGE BINDINGS = (a)", want: `
				GraphPattern @1:1
				  MatchMode: DifferentEdgesMatchMode @1:1
				    Edges: EdgeBindingsOrEdges @1:11
				      Synonym: EdgeSynonym @1:11
				  Paths: PathPatternList @1:16
				    Patterns: [1]
				      [0] PathPattern @1:16
				        Variable: PathVariableDeclaration @1:16
				          Variable: Identifier @1:16
				            Name: "BINDINGS"
				            Form: regular
				        Expression: PathTerm @1:27
				          Factors: [1]
				            [0] PathFactor @1:27
				              Primary: NodePattern @1:27
				                Filler: ElementPatternFiller @1:28
				                  Variable: ElementVariableDeclaration @1:28
				                    Variable: Identifier @1:28
				                      Name: "a"
				                      Form: regular
			`},
			{name: "keep any count", src: "(a) KEEP ANY 2 PATHS", want: `
				GraphPattern @1:1
				  Paths: PathPatternList @1:1
				    Patterns: [1]
				      [0] PathPattern @1:1
				        Expression: PathTerm @1:1
				          Factors: [1]
				            [0] PathFactor @1:1
				              Primary: NodePattern @1:1
				                Filler: ElementPatternFiller @1:2
				                  Variable: ElementVariableDeclaration @1:2
				                    Variable: Identifier @1:2
				                      Name: "a"
				                      Form: regular
				  Keep: KeepClause @1:5
				    Prefix: AnyPathSearch @1:10
				      NumberOfPaths: NumberOfPaths @1:14
				        Value: UnsignedInteger @1:14
				          Text: "2"
				          Base: 10
				      PathOrPaths: PathOrPaths @1:16
				        Paths: true
			`},
		})
	})
	t.Run("MatchMode", func(t *testing.T) {
		testProduction(t, (*parser).parseMatchMode, []productionCase{
			{name: "match mode", src: "DIFFERENT EDGE BINDINGS", want: `
				DifferentEdgesMatchMode @1:1
				  Edges: EdgeBindingsOrEdges @1:11
				    Synonym: EdgeSynonym @1:11
				    Bindings: true
			`},
		})
	})
	t.Run("DifferentEdgesMatchMode", func(t *testing.T) {
		testProduction(t, (*parser).parseDifferentEdgesMatchMode, []productionCase{
			{name: "different edges match mode", src: "DIFFERENT RELATIONSHIP", want: `
				DifferentEdgesMatchMode @1:1
				  Edges: EdgeBindingsOrEdges @1:11
				    Synonym: EdgeSynonym @1:11
				      Relationship: true
			`},
		})
	})
	t.Run("EdgeBindingsOrEdges", func(t *testing.T) {
		testProduction(t, (*parser).parseEdgeBindingsOrEdges, []productionCase{
			{name: "edge bindings", src: "EDGE BINDINGS", want: `
				EdgeBindingsOrEdges @1:1
				  Synonym: EdgeSynonym @1:1
				  Bindings: true
			`},
		})
	})
	t.Run("KeepClause", func(t *testing.T) {
		testProduction(t, (*parser).parseKeepClause, []productionCase{
			{name: "keep clause", src: "KEEP SHORTEST 2 GROUPS", want: `
				KeepClause @1:1
				  Prefix: CountedShortestGroupSearch @1:6
				    NumberOfGroups: NumberOfGroups @1:15
				      Value: UnsignedInteger @1:15
				        Text: "2"
				        Base: 10
				    Groups: true
			`},
		})
	})
	t.Run("PathPattern", func(t *testing.T) {
		testProduction(t, (*parser).parsePathPattern, []productionCase{
			{name: "any count", src: "ANY 3 PATHS (a)", want: `
				PathPattern @1:1
				  Prefix: AnyPathSearch @1:1
				    NumberOfPaths: NumberOfPaths @1:5
				      Value: UnsignedInteger @1:5
				        Text: "3"
				        Base: 10
				    PathOrPaths: PathOrPaths @1:7
				      Paths: true
				  Expression: PathTerm @1:13
				    Factors: [1]
				      [0] PathFactor @1:13
				        Primary: NodePattern @1:13
				          Filler: ElementPatternFiller @1:14
				            Variable: ElementVariableDeclaration @1:14
				              Variable: Identifier @1:14
				                Name: "a"
				                Form: regular
			`},
			{name: "counted shortest path", src: "p = SHORTEST 3 WALK (a)", want: `
				PathPattern @1:1
				  Variable: PathVariableDeclaration @1:1
				    Variable: Identifier @1:1
				      Name: "p"
				      Form: regular
				  Prefix: CountedShortestPathSearch @1:5
				    NumberOfPaths: NumberOfPaths @1:14
				      Value: UnsignedInteger @1:14
				        Text: "3"
				        Base: 10
				    Mode: PathMode @1:16
				      Mode: WALK
				  Expression: PathTerm @1:21
				    Factors: [1]
				      [0] PathFactor @1:21
				        Primary: NodePattern @1:21
				          Filler: ElementPatternFiller @1:22
				            Variable: ElementVariableDeclaration @1:22
				              Variable: Identifier @1:22
				                Name: "a"
				                Form: regular
			`},
			{name: "counted shortest group", src: "SHORTEST $k GROUPS (a)", want: `
				PathPattern @1:1
				  Prefix: CountedShortestGroupSearch @1:1
				    NumberOfGroups: NumberOfGroups @1:10
				      Value: DynamicParameterSpecification @1:10
				        Reference: GeneralParameterReference @1:10
				          Name: Identifier @1:11
				            Name: "k"
				            Form: extended
				    Groups: true
				  Expression: PathTerm @1:20
				    Factors: [1]
				      [0] PathFactor @1:20
				        Primary: NodePattern @1:20
				          Filler: ElementPatternFiller @1:21
				            Variable: ElementVariableDeclaration @1:21
				              Variable: Identifier @1:21
				                Name: "a"
				                Form: regular
			`},
		})
	})
	t.Run("AnyPathSearch", func(t *testing.T) {
		testProduction(t, (*parser).parseAnyPathSearch, []productionCase{
			{name: "any parameter count", src: "ANY $n ACYCLIC PATHS", want: `
				AnyPathSearch @1:1
				  NumberOfPaths: NumberOfPaths @1:5
				    Value: DynamicParameterSpecification @1:5
				      Reference: GeneralParameterReference @1:5
				        Name: Identifier @1:6
				          Name: "n"
				          Form: extended
				  Mode: PathMode @1:8
				    Mode: ACYCLIC
				  PathOrPaths: PathOrPaths @1:16
				    Paths: true
			`},
		})
	})
	t.Run("PathSearchPrefix", func(t *testing.T) {
		testProduction(t, (*parser).parsePathSearchPrefix, []productionCase{
			{name: "path search prefix", src: "ANY 1", want: `
				AnyPathSearch @1:1
				  NumberOfPaths: NumberOfPaths @1:5
				    Value: UnsignedInteger @1:5
				      Text: "1"
				      Base: 10
			`},
		})
	})
	t.Run("ShortestPathSearch", func(t *testing.T) {
		testProduction(t, (*parser).parseShortestPathSearch, []productionCase{
			{name: "shortest path search", src: "SHORTEST 5 TRAIL PATH", want: `
				CountedShortestPathSearch @1:1
				  NumberOfPaths: NumberOfPaths @1:10
				    Value: UnsignedInteger @1:10
				      Text: "5"
				      Base: 10
				  Mode: PathMode @1:12
				    Mode: TRAIL
				  PathOrPaths: PathOrPaths @1:18
			`},
		})
	})
	t.Run("CountedShortestPathSearch", func(t *testing.T) {
		testProduction(t, (*parser).parseCountedShortestPathSearch, []productionCase{
			{name: "counted shortest path search", src: "SHORTEST 1", want: `
				CountedShortestPathSearch @1:1
				  NumberOfPaths: NumberOfPaths @1:10
				    Value: UnsignedInteger @1:10
				      Text: "1"
				      Base: 10
			`},
		})
	})
	t.Run("CountedShortestGroupSearch", func(t *testing.T) {
		testProduction(t, (*parser).parseCountedShortestGroupSearch, []productionCase{
			{name: "counted shortest group search", src: "SHORTEST 2 SIMPLE GROUP", want: `
				CountedShortestGroupSearch @1:1
				  NumberOfGroups: NumberOfGroups @1:10
				    Value: UnsignedInteger @1:10
				      Text: "2"
				      Base: 10
				  Mode: PathMode @1:12
				    Mode: SIMPLE
			`},
		})
	})
	t.Run("NumberOfPaths", func(t *testing.T) {
		testProduction(t, (*parser).parseNumberOfPaths, []productionCase{
			{name: "number of paths", src: "3", want: `
				NumberOfPaths @1:1
				  Value: UnsignedInteger @1:1
				    Text: "3"
				    Base: 10
			`},
		})
	})
	t.Run("NumberOfGroups", func(t *testing.T) {
		testProduction(t, (*parser).parseNumberOfGroups, []productionCase{
			{name: "number of groups", src: "$k", want: `
				NumberOfGroups @1:1
				  Value: DynamicParameterSpecification @1:1
				    Reference: GeneralParameterReference @1:1
				      Name: Identifier @1:2
				        Name: "k"
				        Form: extended
			`},
		})
	})
	t.Run("PathPatternExpression", func(t *testing.T) {
		testProduction(t, (*parser).parsePathPatternExpression, []productionCase{
			{name: "simplified path", src: "(a)-/L/->(b)", want: `
				PathTerm @1:1
				  Factors: [3]
				    [0] PathFactor @1:1
				      Primary: NodePattern @1:1
				        Filler: ElementPatternFiller @1:2
				          Variable: ElementVariableDeclaration @1:2
				            Variable: Identifier @1:2
				              Name: "a"
				              Form: regular
				    [1] PathFactor @1:4
				      Primary: SimplifiedDefaultingRight @1:4
				        Contents: Identifier @1:6
				          Name: "L"
				          Form: regular
				    [2] PathFactor @1:10
				      Primary: NodePattern @1:10
				        Filler: ElementPatternFiller @1:11
				          Variable: ElementVariableDeclaration @1:11
				            Variable: Identifier @1:11
				              Name: "b"
				              Form: regular
			`},
			{name: "simplified path first", src: "<~/L/~(b)", want: `
				PathTerm @1:1
				  Factors: [2]
				    [0] PathFactor @1:1
				      Primary: SimplifiedDefaultingLeftOrUndirected @1:1
				        Contents: Identifier @1:4
				          Name: "L"
				          Form: regular
				    [1] PathFactor @1:7
				      Primary: NodePattern @1:7
				        Filler: ElementPatternFiller @1:8
				          Variable: ElementVariableDeclaration @1:8
				            Variable: Identifier @1:8
				              Name: "b"
				              Form: regular
			`},
			{name: "quantified edge", src: "(a)-[e]->{1,3}(b)", want: `
				PathTerm @1:1
				  Factors: [3]
				    [0] PathFactor @1:1
				      Primary: NodePattern @1:1
				        Filler: ElementPatternFiller @1:2
				          Variable: ElementVariableDeclaration @1:2
				            Variable: Identifier @1:2
				              Name: "a"
				              Form: regular
				    [1] PathFactor @1:4
				      Primary: FullEdgePattern @1:4
				        Direction: pointing right
				        Filler: ElementPatternFiller @1:6
				          Variable: ElementVariableDeclaration @1:6
				            Variable: Identifier @1:6
				              Name: "e"
				              Form: regular
				      Quantifier: GeneralQuantifier @1:10
				        Lower: UnsignedInteger @1:11
				          Text: "1"
				          Base: 10
				        Upper: UnsignedInteger @1:13
				          Text: "3"
				          Base: 10
				    [2] PathFactor @1:15
				      Primary: NodePattern @1:15
				        Filler: ElementPatternFiller @1:16
				          Variable: ElementVariableDeclaration @1:16
				            Variable: Identifier @1:16
				              Name: "b"
				              Form: regular
			`},
			{name: "edge label", src: "(a)-[e:KNOWS]->(b)", want: `
				PathTerm @1:1
				  Factors: [3]
				    [0] PathFactor @1:1
				      Primary: NodePattern @1:1
				        Filler: ElementPatternFiller @1:2
				          Variable: ElementVariableDeclaration @1:2
				            Variable: Identifier @1:2
				              Name: "a"
				              Form: regular
				    [1] PathFactor @1:4
				      Primary: FullEdgePattern @1:4
				        Direction: pointing right
				        Filler: ElementPatternFiller @1:6
				          Variable: ElementVariableDeclaration @1:6
				            Variable: Identifier @1:6
				              Name: "e"
				              Form: regular
				          Label: IsLabelExpression @1:7
				            IsOrColon: IsOrColon @1:7
				            Label: Identifier @1:8
				              Name: "KNOWS"
				              Form: regular
				    [2] PathFactor @1:16
				      Primary: NodePattern @1:16
				        Filler: ElementPatternFiller @1:17
				          Variable: ElementVariableDeclaration @1:17
				            Variable: Identifier @1:17
				              Name: "b"
				              Form: regular
			`},
		})
	})
	t.Run("PathPrimary", func(t *testing.T) {
		testProduction(t, (*parser).parsePathPrimary, []productionCase{
			{name: "simplified path primary", src: "~/L/~", want: `
				SimplifiedDefaultingUndirected @1:1
				  Contents: Identifier @1:3
				    Name: "L"
				    Form: regular
			`},
			{name: "WALK labelled is an element variable", src: "(WALK IS L)", want: `
				NodePattern @1:1
				  Filler: ElementPatternFiller @1:2
				    Variable: ElementVariableDeclaration @1:2
				      Variable: Identifier @1:2
				        Name: "WALK"
				        Form: regular
				    Label: IsLabelExpression @1:7
				      IsOrColon: IsOrColon @1:7
				        Keyword: true
				      Label: Identifier @1:10
				        Name: "L"
				        Form: regular
			`},
		})
	})
	t.Run("PathTerm", func(t *testing.T) {
		testProduction(t, (*parser).parsePathTerm, []productionCase{
			{name: "quantified parenthesized", src: "((a)-(b))+", want: `
				PathTerm @1:1
				  Factors: [1]
				    [0] PathFactor @1:1
				      Primary: ParenthesizedPathPatternExpression @1:1
				        Expression: PathTerm @1:2
				          Factors: [3]
				            [0] PathFactor @1:2
				              Primary: NodePattern @1:2
				                Filler: ElementPatternFiller @1:3
				                  Variable: ElementVariableDeclaration @1:3
				                    Variable: Identifier @1:3
				                      Name: "a"
				                      Form: regular
				            [1] PathFactor @1:5
				              Primary: AbbreviatedEdgePattern @1:5
				                Direction: any direction
				            [2] PathFactor @1:6
				              Primary: NodePattern @1:6
				                Filler: ElementPatternFiller @1:7
				                  Variable: ElementVariableDeclaration @1:7
				                    Variable: Identifier @1:7
				                      Name: "b"
				                      Form: regular
				      Quantifier: QuantifierPlusSign @1:10
			`},
		})
	})
	t.Run("PathFactor", func(t *testing.T) {
		testProduction(t, (*parser).parsePathFactor, []productionCase{
			{name: "quantified path factor", src: "(a)*", want: `
				PathFactor @1:1
				  Primary: NodePattern @1:1
				    Filler: ElementPatternFiller @1:2
				      Variable: ElementVariableDeclaration @1:2
				        Variable: Identifier @1:2
				          Name: "a"
				          Form: regular
				  Quantifier: QuantifierAsterisk @1:4
			`},
		})
	})
	t.Run("QuantifiedPathPrimary", func(t *testing.T) {
		testProduction(t, (*parser).parseQuantifiedPathPrimary, []productionCase{
			{name: "quantified path primary", src: "-{2}", want: `
				PathFactor @1:1
				  Primary: AbbreviatedEdgePattern @1:1
				    Direction: any direction
				  Quantifier: FixedQuantifier @1:2
				    Count: UnsignedInteger @1:3
				      Text: "2"
				      Base: 10
			`},
		})
	})
	t.Run("NodePattern", func(t *testing.T) {
		testProduction(t, (*parser).parseNodePattern, []productionCase{
			{name: "node label colon", src: "(a:Person)", want: `
				NodePattern @1:1
				  Filler: ElementPatternFiller @1:2
				    Variable: ElementVariableDeclaration @1:2
				      Variable: Identifier @1:2
				        Name: "a"
				        Form: regular
				    Label: IsLabelExpression @1:3
				      IsOrColon: IsOrColon @1:3
				      Label: Identifier @1:4
				        Name: "Person"
				        Form: regular
			`},
			{name: "node label IS", src: "(a IS Person)", want: `
				NodePattern @1:1
				  Filler: ElementPatternFiller @1:2
				    Variable: ElementVariableDeclaration @1:2
				      Variable: Identifier @1:2
				        Name: "a"
				        Form: regular
				    Label: IsLabelExpression @1:4
				      IsOrColon: IsOrColon @1:4
				        Keyword: true
				      Label: Identifier @1:7
				        Name: "Person"
				        Form: regular
			`},
			{name: "label without variable", src: "(:L WHERE x)", want: `
				NodePattern @1:1
				  Filler: ElementPatternFiller @1:2
				    Label: IsLabelExpression @1:2
				      IsOrColon: IsOrColon @1:2
				      Label: Identifier @1:3
				        Name: "L"
				        Form: regular
				    Predicate: ElementPatternWhereClause @1:5
				      Condition: BindingVariableReference @1:11
				        Variable: Identifier @1:11
				          Name: "x"
				          Form: regular
			`},
			{name: "node where", src: "(a WHERE x)", want: `
				NodePattern @1:1
				  Filler: ElementPatternFiller @1:2
				    Variable: ElementVariableDeclaration @1:2
				      Variable: Identifier @1:2
				        Name: "a"
				        Form: regular
				    Predicate: ElementPatternWhereClause @1:4
				      Condition: BindingVariableReference @1:10
				        Variable: Identifier @1:10
				          Name: "x"
				          Form: regular
			`},
			{name: "node properties", src: "(a {k: 1})", want: `
				NodePattern @1:1
				  Filler: ElementPatternFiller @1:2
				    Variable: ElementVariableDeclaration @1:2
				      Variable: Identifier @1:2
				        Name: "a"
				        Form: regular
				    Predicate: ElementPropertySpecification @1:4
				      Pairs: PropertyKeyValuePairList @1:5
				        Pairs: [1]
				          [0] PropertyKeyValuePair @1:5
				            Name: Identifier @1:5
				              Name: "k"
				              Form: regular
				            Value: ExactNumericLiteral @1:8
				              NumberParts: NumberParts
				                Text: "1"
				                Base: 10
				                Mantissa: "1"
			`},
		})
	})
	t.Run("EdgePattern", func(t *testing.T) {
		testProduction(t, (*parser).parseEdgePattern, []productionCase{
			{name: "edge where", src: "<-[e WHERE x]-", want: `
				FullEdgePattern @1:1
				  Direction: pointing left
				  Filler: ElementPatternFiller @1:4
				    Variable: ElementVariableDeclaration @1:4
				      Variable: Identifier @1:4
				        Name: "e"
				        Form: regular
				    Predicate: ElementPatternWhereClause @1:6
				      Condition: BindingVariableReference @1:12
				        Variable: Identifier @1:12
				          Name: "x"
				          Form: regular
			`},
		})
	})
	t.Run("FullEdgeUndirectedOrRight", func(t *testing.T) {
		testProduction(t, (*parser).parseFullEdgeUndirectedOrRight, []productionCase{
			{name: "edge properties", src: "~[{w: 1}]~>", want: `
				FullEdgePattern @1:1
				  Direction: undirected or right
				  Filler: ElementPatternFiller @1:3
				    Predicate: ElementPropertySpecification @1:3
				      Pairs: PropertyKeyValuePairList @1:4
				        Pairs: [1]
				          [0] PropertyKeyValuePair @1:4
				            Name: Identifier @1:4
				              Name: "w"
				              Form: regular
				            Value: ExactNumericLiteral @1:7
				              NumberParts: NumberParts
				                Text: "1"
				                Base: 10
				                Mantissa: "1"
			`},
		})
	})
	t.Run("ElementPatternFiller", func(t *testing.T) {
		testProduction(t, (*parser).parseElementPatternFiller, []productionCase{
			{name: "element pattern filler", src: "TEMP x IS L", want: `
				ElementPatternFiller @1:1
				  Variable: ElementVariableDeclaration @1:1
				    Temp: true
				    Variable: Identifier @1:6
				      Name: "x"
				      Form: regular
				  Label: IsLabelExpression @1:8
				    IsOrColon: IsOrColon @1:8
				      Keyword: true
				    Label: Identifier @1:11
				      Name: "L"
				      Form: regular
			`},
		})
	})
	t.Run("IsLabelExpression", func(t *testing.T) {
		testProduction(t, (*parser).parseIsLabelExpression, []productionCase{
			{name: "is label expression colon", src: ":L", want: `
				IsLabelExpression @1:1
				  IsOrColon: IsOrColon @1:1
				  Label: Identifier @1:2
				    Name: "L"
				    Form: regular
			`},
			{name: "is label expression IS", src: "IS L & M", want: `
				IsLabelExpression @1:1
				  IsOrColon: IsOrColon @1:1
				    Keyword: true
				  Label: LabelConjunction @1:4
				    Left: Identifier @1:4
				      Name: "L"
				      Form: regular
				    Right: Identifier @1:8
				      Name: "M"
				      Form: regular
			`},
		})
	})
	t.Run("ElementPatternPredicate", func(t *testing.T) {
		testProduction(t, (*parser).parseElementPatternPredicate, []productionCase{
			{name: "element pattern predicate", src: "WHERE x", want: `
				ElementPatternWhereClause @1:1
				  Condition: BindingVariableReference @1:7
				    Variable: Identifier @1:7
				      Name: "x"
				      Form: regular
			`},
		})
	})
	t.Run("ElementPatternWhereClause", func(t *testing.T) {
		testProduction(t, (*parser).parseElementPatternWhereClause, []productionCase{
			{name: "element pattern where clause", src: "WHERE x", want: `
				ElementPatternWhereClause @1:1
				  Condition: BindingVariableReference @1:7
				    Variable: Identifier @1:7
				      Name: "x"
				      Form: regular
			`},
		})
	})
	t.Run("ElementPropertySpecification", func(t *testing.T) {
		testProduction(t, (*parser).parseElementPropertySpecification, []productionCase{
			{name: "element property specification", src: "{name: 'x'}", want: `
				ElementPropertySpecification @1:1
				  Pairs: PropertyKeyValuePairList @1:2
				    Pairs: [1]
				      [0] PropertyKeyValuePair @1:2
				        Name: Identifier @1:2
				          Name: "name"
				          Form: regular
				        Value: CharacterStringLiteral @1:8
				          Value: "x"
				          Quote: single-quoted
			`},
		})
	})
	t.Run("PropertyKeyValuePairList", func(t *testing.T) {
		testProduction(t, (*parser).parsePropertyKeyValuePairList, []productionCase{
			{name: "property key value pair list", src: "k: 1", want: `
				PropertyKeyValuePairList @1:1
				  Pairs: [1]
				    [0] PropertyKeyValuePair @1:1
				      Name: Identifier @1:1
				        Name: "k"
				        Form: regular
				      Value: ExactNumericLiteral @1:4
				        NumberParts: NumberParts
				          Text: "1"
				          Base: 10
				          Mantissa: "1"
			`},
		})
	})
	t.Run("PropertyKeyValuePair", func(t *testing.T) {
		testProduction(t, (*parser).parsePropertyKeyValuePair, []productionCase{
			{name: "property key value pair", src: "\"k\": 1", want: `
				PropertyKeyValuePair @1:1
				  Name: Identifier @1:1
				    Name: "k"
				    Form: double-quoted
				  Value: ExactNumericLiteral @1:6
				    NumberParts: NumberParts
				      Text: "1"
				      Base: 10
				      Mantissa: "1"
			`},
		})
	})
	t.Run("ParenthesizedPathPatternExpression", func(t *testing.T) {
		testProduction(t, (*parser).parseParenthesizedPathPatternExpression, []productionCase{
			{name: "parenthesized where", src: "((a)-(b) WHERE x)", want: `
				ParenthesizedPathPatternExpression @1:1
				  Expression: PathTerm @1:2
				    Factors: [3]
				      [0] PathFactor @1:2
				        Primary: NodePattern @1:2
				          Filler: ElementPatternFiller @1:3
				            Variable: ElementVariableDeclaration @1:3
				              Variable: Identifier @1:3
				                Name: "a"
				                Form: regular
				      [1] PathFactor @1:5
				        Primary: AbbreviatedEdgePattern @1:5
				          Direction: any direction
				      [2] PathFactor @1:6
				        Primary: NodePattern @1:6
				          Filler: ElementPatternFiller @1:7
				            Variable: ElementVariableDeclaration @1:7
				              Variable: Identifier @1:7
				                Name: "b"
				                Form: regular
				  Where: ParenthesizedPathPatternWhereClause @1:10
				    Condition: BindingVariableReference @1:16
				      Variable: Identifier @1:16
				        Name: "x"
				        Form: regular
			`},
		})
	})
	t.Run("ParenthesizedPathPatternWhereClause", func(t *testing.T) {
		testProduction(t, (*parser).parseParenthesizedPathPatternWhereClause, []productionCase{
			{name: "parenthesized path pattern where clause", src: "WHERE x", want: `
				ParenthesizedPathPatternWhereClause @1:1
				  Condition: BindingVariableReference @1:7
				    Variable: Identifier @1:7
				      Name: "x"
				      Form: regular
			`},
		})
	})
	t.Run("GraphPatternWhereClause", func(t *testing.T) {
		testProduction(t, (*parser).parseGraphPatternWhereClause, []productionCase{
			{name: "graph pattern where clause alone", src: "WHERE x", want: `
				GraphPatternWhereClause @1:1
				  Condition: BindingVariableReference @1:7
				    Variable: Identifier @1:7
				      Name: "x"
				      Form: regular
			`},
		})
	})
}

// TestPATNestingIsBounded pins that a parenthesized path pattern expression,
// the area's one recursion, stops at MaxDepth.
func TestPATNestingIsBounded(t *testing.T) {
	testProduction(t, (*parser).parsePathPrimary, []productionCase{
		{name: "within the bound", src: "(((a)))", opts: []Option{MaxDepth(3)}, want: `
			ParenthesizedPathPatternExpression @1:1
			  Expression: PathTerm @1:2
			    Factors: [1]
			      [0] PathFactor @1:2
			        Primary: ParenthesizedPathPatternExpression @1:2
			          Expression: PathTerm @1:3
			            Factors: [1]
			              [0] PathFactor @1:3
			                Primary: NodePattern @1:3
			                  Filler: ElementPatternFiller @1:4
			                    Variable: ElementVariableDeclaration @1:4
			                      Variable: Identifier @1:4
			                        Name: "a"
			                        Form: regular`},
		{name: "past the bound", src: "((((a))))", opts: []Option{MaxDepth(3)}, err: "1:4: syntax error: brackets nested too deep: found \"(\""},
	})
}

func TestPATGraphPattern(t *testing.T) {
	testProduction(t, (*parser).parseGraphPattern, []productionCase{
		{name: "one node", src: "(a)", want: `
			GraphPattern @1:1
			  Paths: PathPatternList @1:1
			    Patterns: [1]
			      [0] PathPattern @1:1
			        Expression: PathTerm @1:1
			          Factors: [1]
			            [0] PathFactor @1:1
			              Primary: NodePattern @1:1
			                Filler: ElementPatternFiller @1:2
			                  Variable: ElementVariableDeclaration @1:2
			                    Variable: Identifier @1:2
			                      Name: "a"
			                      Form: regular`},
		{name: "repeatable element bindings", src: "REPEATABLE ELEMENT BINDINGS (a)", want: `
			GraphPattern @1:1
			  MatchMode: RepeatableElementsMatchMode @1:1
			    Elements: ElementBindingsOrElements @1:12
			      Bindings: true
			  Paths: PathPatternList @1:29
			    Patterns: [1]
			      [0] PathPattern @1:29
			        Expression: PathTerm @1:29
			          Factors: [1]
			            [0] PathFactor @1:29
			              Primary: NodePattern @1:29
			                Filler: ElementPatternFiller @1:30
			                  Variable: ElementVariableDeclaration @1:30
			                    Variable: Identifier @1:30
			                      Name: "a"
			                      Form: regular`},
		{name: "repeatable elements and a list", src: "repeatable elements (a), (b)", want: `
			GraphPattern @1:1
			  MatchMode: RepeatableElementsMatchMode @1:1
			    Elements: ElementBindingsOrElements @1:12
			      Elements: true
			  Paths: PathPatternList @1:21
			    Patterns: [2]
			      [0] PathPattern @1:21
			        Expression: PathTerm @1:21
			          Factors: [1]
			            [0] PathFactor @1:21
			              Primary: NodePattern @1:21
			                Filler: ElementPatternFiller @1:22
			                  Variable: ElementVariableDeclaration @1:22
			                    Variable: Identifier @1:22
			                      Name: "a"
			                      Form: regular
			      [1] PathPattern @1:26
			        Expression: PathTerm @1:26
			          Factors: [1]
			            [0] PathFactor @1:26
			              Primary: NodePattern @1:26
			                Filler: ElementPatternFiller @1:27
			                  Variable: ElementVariableDeclaration @1:27
			                    Variable: Identifier @1:27
			                      Name: "b"
			                      Form: regular`},
		{name: "BINDINGS as the path variable", src: "REPEATABLE ELEMENT BINDINGS = (a)", want: `
			GraphPattern @1:1
			  MatchMode: RepeatableElementsMatchMode @1:1
			    Elements: ElementBindingsOrElements @1:12
			  Paths: PathPatternList @1:20
			    Patterns: [1]
			      [0] PathPattern @1:20
			        Variable: PathVariableDeclaration @1:20
			          Variable: Identifier @1:20
			            Name: "BINDINGS"
			            Form: regular
			        Expression: PathTerm @1:31
			          Factors: [1]
			            [0] PathFactor @1:31
			              Primary: NodePattern @1:31
			                Filler: ElementPatternFiller @1:32
			                  Variable: ElementVariableDeclaration @1:32
			                    Variable: Identifier @1:32
			                      Name: "a"
			                      Form: regular`},
		{name: "different edges", src: "DIFFERENT EDGES (a)", want: `
			GraphPattern @1:1
			  MatchMode: DifferentEdgesMatchMode @1:1
			    Edges: EdgeBindingsOrEdges @1:11
			      EdgesSynonym: "EDGES"
			  Paths: PathPatternList @1:17
			    Patterns: [1]
			      [0] PathPattern @1:17
			        Expression: PathTerm @1:17
			          Factors: [1]
			            [0] PathFactor @1:17
			              Primary: NodePattern @1:17
			                Filler: ElementPatternFiller @1:18
			                  Variable: ElementVariableDeclaration @1:18
			                    Variable: Identifier @1:18
			                      Name: "a"
			                      Form: regular`},
		{name: "keep clause", src: "(a) KEEP ANY SHORTEST", want: `
			GraphPattern @1:1
			  Paths: PathPatternList @1:1
			    Patterns: [1]
			      [0] PathPattern @1:1
			        Expression: PathTerm @1:1
			          Factors: [1]
			            [0] PathFactor @1:1
			              Primary: NodePattern @1:1
			                Filler: ElementPatternFiller @1:2
			                  Variable: ElementVariableDeclaration @1:2
			                    Variable: Identifier @1:2
			                      Name: "a"
			                      Form: regular
			  Keep: KeepClause @1:5
			    Prefix: AnyShortestPathSearch @1:10`},
		{name: "DIFFERENT as a path variable", src: "DIFFERENT = (a)", want: `
			GraphPattern @1:1
			  Paths: PathPatternList @1:1
			    Patterns: [1]
			      [0] PathPattern @1:1
			        Variable: PathVariableDeclaration @1:1
			          Variable: Identifier @1:1
			            Name: "DIFFERENT"
			            Form: regular
			        Expression: PathTerm @1:13
			          Factors: [1]
			            [0] PathFactor @1:13
			              Primary: NodePattern @1:13
			                Filler: ElementPatternFiller @1:14
			                  Variable: ElementVariableDeclaration @1:14
			                    Variable: Identifier @1:14
			                      Name: "a"
			                      Form: regular`},
		{name: "REPEATABLE alone is not a match mode", src: "REPEATABLE (a)", err: "1:1: syntax error: found \"REPEATABLE\", expected <path primary>"},
		{name: "empty", src: "", err: "1:1: syntax error: found end of input, expected <path primary>"},
		{name: "trailing comma", src: "(a),", err: "1:5: syntax error: found end of input, expected <path primary>"},
	})
}

func TestPATMatchMode(t *testing.T) {
	testProduction(t, (*parser).parseMatchMode, []productionCase{
		{name: "repeatable", src: "REPEATABLE ELEMENT", want: `
			RepeatableElementsMatchMode @1:1
			  Elements: ElementBindingsOrElements @1:12`},
		{name: "different", src: "DIFFERENT RELATIONSHIPS", want: `
			DifferentEdgesMatchMode @1:1
			  Edges: EdgeBindingsOrEdges @1:11
			    EdgesSynonym: "RELATIONSHIPS"`},
		{name: "neither", src: "SAME", err: "1:1: syntax error: found \"SAME\", expected REPEATABLE or DIFFERENT"},
	})
}

func TestPATRepeatableElementsMatchMode(t *testing.T) {
	testProduction(t, (*parser).parseRepeatableElementsMatchMode, []productionCase{
		{name: "elements", src: "REPEATABLE ELEMENTS", want: `
			RepeatableElementsMatchMode @1:1
			  Elements: ElementBindingsOrElements @1:12
			    Elements: true`},
		{name: "missing elements", src: "REPEATABLE EDGES", err: "1:12: syntax error: found \"EDGES\", expected ELEMENT or ELEMENTS"},
	})
}

func TestPATDifferentEdgesMatchMode(t *testing.T) {
	testProduction(t, (*parser).parseDifferentEdgesMatchMode, []productionCase{
		{name: "edges", src: "DIFFERENT EDGES", want: `
			DifferentEdgesMatchMode @1:1
			  Edges: EdgeBindingsOrEdges @1:11
			    EdgesSynonym: "EDGES"`},
		{name: "missing edges", src: "DIFFERENT ELEMENTS", err: "1:11: syntax error: found \"ELEMENTS\", expected <edge synonym> or <edges synonym>"},
	})
}

func TestPATElementBindingsOrElements(t *testing.T) {
	testProduction(t, (*parser).parseElementBindingsOrElements, []productionCase{
		{name: "element", src: "ELEMENT", want: `
			ElementBindingsOrElements @1:1`},
		{name: "element bindings", src: "element bindings", want: `
			ElementBindingsOrElements @1:1
			  Bindings: true`},
		{name: "elements", src: "ELEMENTS", want: `
			ElementBindingsOrElements @1:1
			  Elements: true`},
		{name: "elements bindings", src: "ELEMENTS BINDINGS", err: "1:10: syntax error: found \"BINDINGS\", expected end of input"},
		{name: "neither", src: "EDGES", err: "1:1: syntax error: found \"EDGES\", expected ELEMENT or ELEMENTS"},
	})
}

func TestPATEdgeBindingsOrEdges(t *testing.T) {
	testProduction(t, (*parser).parseEdgeBindingsOrEdges, []productionCase{
		{name: "edges", src: "EDGES", want: `
			EdgeBindingsOrEdges @1:1
			  EdgesSynonym: "EDGES"`},
		{name: "relationships", src: "relationships", want: `
			EdgeBindingsOrEdges @1:1
			  EdgesSynonym: "RELATIONSHIPS"`},
		{name: "neither", src: "ELEMENT", err: "1:1: syntax error: found \"ELEMENT\", expected <edge synonym> or <edges synonym>"},
	})
}

func TestPATPathPatternList(t *testing.T) {
	testProduction(t, (*parser).parsePathPatternList, []productionCase{
		{name: "three", src: "(a), p = (b), (c)", want: `
			PathPatternList @1:1
			  Patterns: [3]
			    [0] PathPattern @1:1
			      Expression: PathTerm @1:1
			        Factors: [1]
			          [0] PathFactor @1:1
			            Primary: NodePattern @1:1
			              Filler: ElementPatternFiller @1:2
			                Variable: ElementVariableDeclaration @1:2
			                  Variable: Identifier @1:2
			                    Name: "a"
			                    Form: regular
			    [1] PathPattern @1:6
			      Variable: PathVariableDeclaration @1:6
			        Variable: Identifier @1:6
			          Name: "p"
			          Form: regular
			      Expression: PathTerm @1:10
			        Factors: [1]
			          [0] PathFactor @1:10
			            Primary: NodePattern @1:10
			              Filler: ElementPatternFiller @1:11
			                Variable: ElementVariableDeclaration @1:11
			                  Variable: Identifier @1:11
			                    Name: "b"
			                    Form: regular
			    [2] PathPattern @1:15
			      Expression: PathTerm @1:15
			        Factors: [1]
			          [0] PathFactor @1:15
			            Primary: NodePattern @1:15
			              Filler: ElementPatternFiller @1:16
			                Variable: ElementVariableDeclaration @1:16
			                  Variable: Identifier @1:16
			                    Name: "c"
			                    Form: regular`},
		{name: "missing pattern", src: "(a), , (b)", err: "1:6: syntax error: found \",\", expected <path primary>"},
		// Outside a select graph match a comma always goes on to a path
		// pattern (pathPatternAfterComma).
		{name: "graph after comma", src: "(a), h MATCH (m)", err: "1:6: syntax error: found \"h\", expected <path primary>"},
	})
}

func TestPATPathPattern(t *testing.T) {
	testProduction(t, (*parser).parsePathPattern, []productionCase{
		{name: "path variable", src: "p = (a)", want: `
			PathPattern @1:1
			  Variable: PathVariableDeclaration @1:1
			    Variable: Identifier @1:1
			      Name: "p"
			      Form: regular
			  Expression: PathTerm @1:5
			    Factors: [1]
			      [0] PathFactor @1:5
			        Primary: NodePattern @1:5
			          Filler: ElementPatternFiller @1:6
			            Variable: ElementVariableDeclaration @1:6
			              Variable: Identifier @1:6
			                Name: "a"
			                Form: regular`},
		{name: "variable and mode prefix", src: "p = WALK PATHS (a)-(b)", want: `
			PathPattern @1:1
			  Variable: PathVariableDeclaration @1:1
			    Variable: Identifier @1:1
			      Name: "p"
			      Form: regular
			  Prefix: PathModePrefix @1:5
			    Mode: PathMode @1:5
			      Mode: WALK
			    PathOrPaths: PathOrPaths @1:10
			      Paths: true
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
			        Primary: AbbreviatedEdgePattern @1:19
			          Direction: any direction
			      [2] PathFactor @1:20
			        Primary: NodePattern @1:20
			          Filler: ElementPatternFiller @1:21
			            Variable: ElementVariableDeclaration @1:21
			              Variable: Identifier @1:21
			                Name: "b"
			                Form: regular`},
		{name: "path mode as a path variable", src: "WALK = (a)", want: `
			PathPattern @1:1
			  Variable: PathVariableDeclaration @1:1
			    Variable: Identifier @1:1
			      Name: "WALK"
			      Form: regular
			  Expression: PathTerm @1:8
			    Factors: [1]
			      [0] PathFactor @1:8
			        Primary: NodePattern @1:8
			          Filler: ElementPatternFiller @1:9
			            Variable: ElementVariableDeclaration @1:9
			              Variable: Identifier @1:9
			                Name: "a"
			                Form: regular`},
		{name: "all path search", src: "ALL ACYCLIC PATH (a)", want: `
			PathPattern @1:1
			  Prefix: AllPathSearch @1:1
			    Mode: PathMode @1:5
			      Mode: ACYCLIC
			    PathOrPaths: PathOrPaths @1:13
			  Expression: PathTerm @1:18
			    Factors: [1]
			      [0] PathFactor @1:18
			        Primary: NodePattern @1:18
			          Filler: ElementPatternFiller @1:19
			            Variable: ElementVariableDeclaration @1:19
			              Variable: Identifier @1:19
			                Name: "a"
			                Form: regular`},
		{name: "any path search", src: "ANY TRAIL (a)", want: `
			PathPattern @1:1
			  Prefix: AnyPathSearch @1:1
			    Mode: PathMode @1:5
			      Mode: TRAIL
			  Expression: PathTerm @1:11
			    Factors: [1]
			      [0] PathFactor @1:11
			        Primary: NodePattern @1:11
			          Filler: ElementPatternFiller @1:12
			            Variable: ElementVariableDeclaration @1:12
			              Variable: Identifier @1:12
			                Name: "a"
			                Form: regular`},
		{name: "all shortest", src: "ALL SHORTEST SIMPLE PATHS (a)", want: `
			PathPattern @1:1
			  Prefix: AllShortestPathSearch @1:1
			    Mode: PathMode @1:14
			      Mode: SIMPLE
			    PathOrPaths: PathOrPaths @1:21
			      Paths: true
			  Expression: PathTerm @1:27
			    Factors: [1]
			      [0] PathFactor @1:27
			        Primary: NodePattern @1:27
			          Filler: ElementPatternFiller @1:28
			            Variable: ElementVariableDeclaration @1:28
			              Variable: Identifier @1:28
			                Name: "a"
			                Form: regular`},
		{name: "any shortest", src: "ANY SHORTEST (a)", want: `
			PathPattern @1:1
			  Prefix: AnyShortestPathSearch @1:1
			  Expression: PathTerm @1:14
			    Factors: [1]
			      [0] PathFactor @1:14
			        Primary: NodePattern @1:14
			          Filler: ElementPatternFiller @1:15
			            Variable: ElementVariableDeclaration @1:15
			              Variable: Identifier @1:15
			                Name: "a"
			                Form: regular`},
		{name: "shortest group", src: "SHORTEST GROUP (a)", want: `
			PathPattern @1:1
			  Prefix: CountedShortestGroupSearch @1:1
			  Expression: PathTerm @1:16
			    Factors: [1]
			      [0] PathFactor @1:16
			        Primary: NodePattern @1:16
			          Filler: ElementPatternFiller @1:17
			            Variable: ElementVariableDeclaration @1:17
			              Variable: Identifier @1:17
			                Name: "a"
			                Form: regular`},
		{name: "shortest mode groups", src: "SHORTEST WALK GROUPS (a)", want: `
			PathPattern @1:1
			  Prefix: CountedShortestGroupSearch @1:1
			    Mode: PathMode @1:10
			      Mode: WALK
			    Groups: true
			  Expression: PathTerm @1:22
			    Factors: [1]
			      [0] PathFactor @1:22
			        Primary: NodePattern @1:22
			          Filler: ElementPatternFiller @1:23
			            Variable: ElementVariableDeclaration @1:23
			              Variable: Identifier @1:23
			                Name: "a"
			                Form: regular`},
		{name: "shortest without count or group", src: "SHORTEST (a)", err: "1:10: syntax error: found \"(\", expected <number of groups>, <path mode>, PATH, PATHS, GROUP or GROUPS"},
		{name: "shortest path without group", src: "SHORTEST WALK PATH (a)", err: "1:20: syntax error: found \"(\", expected GROUP or GROUPS"},
		{name: "word that is neither", src: "p (a)", err: "1:1: syntax error: found \"p\", expected <path primary>"},
	})
}

func TestPATPathVariableDeclaration(t *testing.T) {
	testProduction(t, (*parser).parsePathVariableDeclaration, []productionCase{
		{name: "declaration", src: "p =", want: `
			PathVariableDeclaration @1:1
			  Variable: Identifier @1:1
			    Name: "p"
			    Form: regular`},
		{name: "missing equals", src: "p", err: "1:2: syntax error: found end of input, expected \"=\""},
		{name: "reserved word", src: "PATH =", err: "1:1: syntax error: found \"PATH\", expected <path variable>"},
	})
}

func TestPATKeepClause(t *testing.T) {
	testProduction(t, (*parser).parseKeepClause, []productionCase{
		{name: "path mode prefix", src: "KEEP SIMPLE PATHS", want: `
			KeepClause @1:1
			  Prefix: PathModePrefix @1:6
			    Mode: PathMode @1:6
			      Mode: SIMPLE
			    PathOrPaths: PathOrPaths @1:13
			      Paths: true`},
		{name: "path search prefix", src: "KEEP ALL SHORTEST", want: `
			KeepClause @1:1
			  Prefix: AllShortestPathSearch @1:6`},
		{name: "missing prefix", src: "KEEP (a)", err: "1:6: syntax error: found \"(\", expected <path mode prefix> or <path search prefix>"},
	})
}

func TestPATPathPatternPrefix(t *testing.T) {
	testProduction(t, (*parser).parsePathPatternPrefix, []productionCase{
		{name: "path mode", src: "TRAIL", want: `
			PathModePrefix @1:1
			  Mode: PathMode @1:1
			    Mode: TRAIL`},
		{name: "path mode and path", src: "acyclic path", want: `
			PathModePrefix @1:1
			  Mode: PathMode @1:1
			    Mode: ACYCLIC
			  PathOrPaths: PathOrPaths @1:9`},
		{name: "all", src: "ALL", want: `
			AllPathSearch @1:1`},
		{name: "all paths", src: "ALL PATHS", want: `
			AllPathSearch @1:1
			  PathOrPaths: PathOrPaths @1:5
			    Paths: true`},
		{name: "any walk paths", src: "ANY WALK PATHS", want: `
			AnyPathSearch @1:1
			  Mode: PathMode @1:5
			    Mode: WALK
			  PathOrPaths: PathOrPaths @1:10
			    Paths: true`},
		{name: "all shortest trail", src: "ALL SHORTEST TRAIL", want: `
			AllShortestPathSearch @1:1
			  Mode: PathMode @1:14
			    Mode: TRAIL`},
		{name: "shortest groups", src: "SHORTEST GROUPS", want: `
			CountedShortestGroupSearch @1:1
			  Groups: true`},
		{name: "not a prefix", src: "PATH", err: "1:1: syntax error: found \"PATH\", expected <path mode prefix> or <path search prefix>"},
	})
}

func TestPATPathModePrefix(t *testing.T) {
	testProduction(t, (*parser).parsePathModePrefix, []productionCase{
		{name: "mode", src: "TRAIL", want: `
			PathModePrefix @1:1
			  Mode: PathMode @1:1
			    Mode: TRAIL`},
		{name: "mode and paths", src: "ACYCLIC PATHS", want: `
			PathModePrefix @1:1
			  Mode: PathMode @1:1
			    Mode: ACYCLIC
			  PathOrPaths: PathOrPaths @1:9
			    Paths: true`},
		{name: "not a mode", src: "PATH", err: "1:1: syntax error: found \"PATH\", expected <path mode>"},
	})
}

func TestPATPathMode(t *testing.T) {
	testProduction(t, (*parser).parsePathMode, []productionCase{
		{name: "walk", src: "walk", want: `
			PathMode @1:1
			  Mode: WALK`},
		{name: "trail", src: "TRAIL", want: `
			PathMode @1:1
			  Mode: TRAIL`},
		{name: "simple", src: "Simple", want: `
			PathMode @1:1
			  Mode: SIMPLE`},
		{name: "acyclic", src: "ACYCLIC", want: `
			PathMode @1:1
			  Mode: ACYCLIC`},
		{name: "not a mode", src: "PATH", err: "1:1: syntax error: found \"PATH\", expected <path mode>"},
	})
}

func TestPATPathOrPaths(t *testing.T) {
	testProduction(t, (*parser).parsePathOrPaths, []productionCase{
		{name: "path", src: "PATH", want: `
			PathOrPaths @1:1`},
		{name: "paths", src: "paths", want: `
			PathOrPaths @1:1
			  Paths: true`},
		{name: "neither", src: "WALK", err: "1:1: syntax error: found \"WALK\", expected PATH or PATHS"},
	})
}

func TestPATPathSearchPrefix(t *testing.T) {
	testProduction(t, (*parser).parsePathSearchPrefix, []productionCase{
		{name: "all", src: "ALL", want: `
			AllPathSearch @1:1`},
		{name: "any", src: "ANY", want: `
			AnyPathSearch @1:1`},
		{name: "all shortest", src: "ALL SHORTEST", want: `
			AllShortestPathSearch @1:1`},
		{name: "any shortest", src: "ANY SHORTEST", want: `
			AnyShortestPathSearch @1:1`},
		{name: "shortest group", src: "SHORTEST GROUP", want: `
			CountedShortestGroupSearch @1:1`},
		{name: "path mode is not a search", src: "WALK", err: "1:1: syntax error: found \"WALK\", expected ALL, ANY or SHORTEST"},
	})
}

func TestPATAllPathSearch(t *testing.T) {
	testProduction(t, (*parser).parseAllPathSearch, []productionCase{
		{name: "all", src: "ALL", want: `
			AllPathSearch @1:1`},
		{name: "all walk paths", src: "ALL WALK PATHS", want: `
			AllPathSearch @1:1
			  Mode: PathMode @1:5
			    Mode: WALK
			  PathOrPaths: PathOrPaths @1:10
			    Paths: true`},
		{name: "not all", src: "ANY", err: "1:1: syntax error: found \"ANY\", expected ALL"},
	})
}

func TestPATAnyPathSearch(t *testing.T) {
	testProduction(t, (*parser).parseAnyPathSearch, []productionCase{
		{name: "any", src: "ANY", want: `
			AnyPathSearch @1:1`},
		{name: "any trail path", src: "ANY TRAIL PATH", want: `
			AnyPathSearch @1:1
			  Mode: PathMode @1:5
			    Mode: TRAIL
			  PathOrPaths: PathOrPaths @1:11`},
		{name: "not any", src: "ALL", err: "1:1: syntax error: found \"ALL\", expected ANY"},
	})
}

func TestPATShortestPathSearch(t *testing.T) {
	testProduction(t, (*parser).parseShortestPathSearch, []productionCase{
		{name: "all shortest", src: "ALL SHORTEST", want: `
			AllShortestPathSearch @1:1`},
		{name: "any shortest", src: "ANY SHORTEST WALK", want: `
			AnyShortestPathSearch @1:1
			  Mode: PathMode @1:14
			    Mode: WALK`},
		{name: "shortest groups", src: "SHORTEST PATHS GROUPS", want: `
			CountedShortestGroupSearch @1:1
			  PathOrPaths: PathOrPaths @1:10
			    Paths: true
			  Groups: true`},
		{name: "neither", src: "WALK", err: "1:1: syntax error: found \"WALK\", expected ALL, ANY or SHORTEST"},
	})
}

func TestPATAllShortestPathSearch(t *testing.T) {
	testProduction(t, (*parser).parseAllShortestPathSearch, []productionCase{
		{name: "all shortest trail paths", src: "ALL SHORTEST TRAIL PATHS", want: `
			AllShortestPathSearch @1:1
			  Mode: PathMode @1:14
			    Mode: TRAIL
			  PathOrPaths: PathOrPaths @1:20
			    Paths: true`},
		{name: "all without shortest", src: "ALL PATHS", err: "1:5: syntax error: found \"PATHS\", expected SHORTEST"},
	})
}

func TestPATAnyShortestPathSearch(t *testing.T) {
	testProduction(t, (*parser).parseAnyShortestPathSearch, []productionCase{
		{name: "any shortest simple", src: "ANY SHORTEST SIMPLE", want: `
			AnyShortestPathSearch @1:1
			  Mode: PathMode @1:14
			    Mode: SIMPLE`},
		{name: "any without shortest", src: "ANY PATH", err: "1:5: syntax error: found \"PATH\", expected SHORTEST"},
	})
}

func TestPATCountedShortestPathSearch(t *testing.T) {
	testProduction(t, (*parser).parseCountedShortestPathSearch, []productionCase{
		{name: "no count", src: "SHORTEST GROUP", err: "1:10: syntax error: found \"GROUP\", expected <number of paths>"},
	})
}

func TestPATCountedShortestGroupSearch(t *testing.T) {
	testProduction(t, (*parser).parseCountedShortestGroupSearch, []productionCase{
		{name: "group", src: "SHORTEST GROUP", want: `
			CountedShortestGroupSearch @1:1`},
		{name: "mode paths groups", src: "SHORTEST ACYCLIC PATHS GROUPS", want: `
			CountedShortestGroupSearch @1:1
			  Mode: PathMode @1:10
			    Mode: ACYCLIC
			  PathOrPaths: PathOrPaths @1:18
			    Paths: true
			  Groups: true`},
		{name: "missing group", src: "SHORTEST", err: "1:9: syntax error: found end of input, expected <number of groups>, <path mode>, PATH, PATHS, GROUP or GROUPS"},
		{name: "missing group after mode", src: "SHORTEST WALK", err: "1:14: syntax error: found end of input, expected PATH, PATHS, GROUP or GROUPS"},
	})
}

func TestPATPathPatternExpression(t *testing.T) {
	testProduction(t, (*parser).parsePathPatternExpression, []productionCase{
		{name: "term", src: "(a)", want: `
			PathTerm @1:1
			  Factors: [1]
			    [0] PathFactor @1:1
			      Primary: NodePattern @1:1
			        Filler: ElementPatternFiller @1:2
			          Variable: ElementVariableDeclaration @1:2
			            Variable: Identifier @1:2
			              Name: "a"
			              Form: regular`},
		{name: "union", src: "(a)|(b)|(c)", want: `
			PathPatternUnion @1:1
			  Terms: [3]
			    [0] PathTerm @1:1
			      Factors: [1]
			        [0] PathFactor @1:1
			          Primary: NodePattern @1:1
			            Filler: ElementPatternFiller @1:2
			              Variable: ElementVariableDeclaration @1:2
			                Variable: Identifier @1:2
			                  Name: "a"
			                  Form: regular
			    [1] PathTerm @1:5
			      Factors: [1]
			        [0] PathFactor @1:5
			          Primary: NodePattern @1:5
			            Filler: ElementPatternFiller @1:6
			              Variable: ElementVariableDeclaration @1:6
			                Variable: Identifier @1:6
			                  Name: "b"
			                  Form: regular
			    [2] PathTerm @1:9
			      Factors: [1]
			        [0] PathFactor @1:9
			          Primary: NodePattern @1:9
			            Filler: ElementPatternFiller @1:10
			              Variable: ElementVariableDeclaration @1:10
			                Variable: Identifier @1:10
			                  Name: "c"
			                  Form: regular`},
		{name: "multiset alternation", src: "(a)|+|(b)", want: `
			PathMultisetAlternation @1:1
			  Terms: [2]
			    [0] PathTerm @1:1
			      Factors: [1]
			        [0] PathFactor @1:1
			          Primary: NodePattern @1:1
			            Filler: ElementPatternFiller @1:2
			              Variable: ElementVariableDeclaration @1:2
			                Variable: Identifier @1:2
			                  Name: "a"
			                  Form: regular
			    [1] PathTerm @1:7
			      Factors: [1]
			        [0] PathFactor @1:7
			          Primary: NodePattern @1:7
			            Filler: ElementPatternFiller @1:8
			              Variable: ElementVariableDeclaration @1:8
			                Variable: Identifier @1:8
			                  Name: "b"
			                  Form: regular`},
		{name: "union then alternation", src: "(a)|(b)|+|(c)", err: "1:8: syntax error: found \"|+|\", expected \"|\""},
		{name: "alternation then union", src: "(a)|+|(b)|(c)", err: "1:10: syntax error: found \"|\", expected \"|+|\""},
		{name: "union missing a term", src: "(a)|", err: "1:5: syntax error: found end of input, expected <path primary>"},
		{name: "concatenation", src: "(a)-[e]->(b)<-(c)", want: `
			PathTerm @1:1
			  Factors: [5]
			    [0] PathFactor @1:1
			      Primary: NodePattern @1:1
			        Filler: ElementPatternFiller @1:2
			          Variable: ElementVariableDeclaration @1:2
			            Variable: Identifier @1:2
			              Name: "a"
			              Form: regular
			    [1] PathFactor @1:4
			      Primary: FullEdgePattern @1:4
			        Direction: pointing right
			        Filler: ElementPatternFiller @1:6
			          Variable: ElementVariableDeclaration @1:6
			            Variable: Identifier @1:6
			              Name: "e"
			              Form: regular
			    [2] PathFactor @1:10
			      Primary: NodePattern @1:10
			        Filler: ElementPatternFiller @1:11
			          Variable: ElementVariableDeclaration @1:11
			            Variable: Identifier @1:11
			              Name: "b"
			              Form: regular
			    [3] PathFactor @1:13
			      Primary: AbbreviatedEdgePattern @1:13
			        Direction: pointing left
			    [4] PathFactor @1:15
			      Primary: NodePattern @1:15
			        Filler: ElementPatternFiller @1:16
			          Variable: ElementVariableDeclaration @1:16
			            Variable: Identifier @1:16
			              Name: "c"
			              Form: regular`},
		{name: "questioned", src: "(a)?(b)", want: `
			PathTerm @1:1
			  Factors: [2]
			    [0] PathFactor @1:1
			      Primary: NodePattern @1:1
			        Filler: ElementPatternFiller @1:2
			          Variable: ElementVariableDeclaration @1:2
			            Variable: Identifier @1:2
			              Name: "a"
			              Form: regular
			      Questioned: true
			    [1] PathFactor @1:5
			      Primary: NodePattern @1:5
			        Filler: ElementPatternFiller @1:6
			          Variable: ElementVariableDeclaration @1:6
			            Variable: Identifier @1:6
			              Name: "b"
			              Form: regular`},
		{name: "questioned twice", src: "(a)??", err: "1:5: syntax error: found \"?\", expected end of input"},
	})
}

func TestPATPathMultisetAlternation(t *testing.T) {
	testProduction(t, (*parser).parsePathMultisetAlternation, []productionCase{
		{name: "two terms", src: "(a)|+|(b)-(c)", want: `
			PathMultisetAlternation @1:1
			  Terms: [2]
			    [0] PathTerm @1:1
			      Factors: [1]
			        [0] PathFactor @1:1
			          Primary: NodePattern @1:1
			            Filler: ElementPatternFiller @1:2
			              Variable: ElementVariableDeclaration @1:2
			                Variable: Identifier @1:2
			                  Name: "a"
			                  Form: regular
			    [1] PathTerm @1:7
			      Factors: [3]
			        [0] PathFactor @1:7
			          Primary: NodePattern @1:7
			            Filler: ElementPatternFiller @1:8
			              Variable: ElementVariableDeclaration @1:8
			                Variable: Identifier @1:8
			                  Name: "b"
			                  Form: regular
			        [1] PathFactor @1:10
			          Primary: AbbreviatedEdgePattern @1:10
			            Direction: any direction
			        [2] PathFactor @1:11
			          Primary: NodePattern @1:11
			            Filler: ElementPatternFiller @1:12
			              Variable: ElementVariableDeclaration @1:12
			                Variable: Identifier @1:12
			                  Name: "c"
			                  Form: regular`},
		{name: "one term", src: "(a)", err: "1:4: syntax error: found end of input, expected \"|+|\""},
	})
}

func TestPATPathPatternUnion(t *testing.T) {
	testProduction(t, (*parser).parsePathPatternUnion, []productionCase{
		{name: "two terms", src: "(a)-(b)|(c)", want: `
			PathPatternUnion @1:1
			  Terms: [2]
			    [0] PathTerm @1:1
			      Factors: [3]
			        [0] PathFactor @1:1
			          Primary: NodePattern @1:1
			            Filler: ElementPatternFiller @1:2
			              Variable: ElementVariableDeclaration @1:2
			                Variable: Identifier @1:2
			                  Name: "a"
			                  Form: regular
			        [1] PathFactor @1:4
			          Primary: AbbreviatedEdgePattern @1:4
			            Direction: any direction
			        [2] PathFactor @1:5
			          Primary: NodePattern @1:5
			            Filler: ElementPatternFiller @1:6
			              Variable: ElementVariableDeclaration @1:6
			                Variable: Identifier @1:6
			                  Name: "b"
			                  Form: regular
			    [1] PathTerm @1:9
			      Factors: [1]
			        [0] PathFactor @1:9
			          Primary: NodePattern @1:9
			            Filler: ElementPatternFiller @1:10
			              Variable: ElementVariableDeclaration @1:10
			                Variable: Identifier @1:10
			                  Name: "c"
			                  Form: regular`},
		{name: "one term", src: "(a)", err: "1:4: syntax error: found end of input, expected \"|\""},
	})
}

func TestPATPathTerm(t *testing.T) {
	testProduction(t, (*parser).parsePathTerm, []productionCase{
		{name: "one factor", src: "(a)", want: `
			PathTerm @1:1
			  Factors: [1]
			    [0] PathFactor @1:1
			      Primary: NodePattern @1:1
			        Filler: ElementPatternFiller @1:2
			          Variable: ElementVariableDeclaration @1:2
			            Variable: Identifier @1:2
			              Name: "a"
			              Form: regular`},
		{name: "three factors", src: "(a)-(b)", want: `
			PathTerm @1:1
			  Factors: [3]
			    [0] PathFactor @1:1
			      Primary: NodePattern @1:1
			        Filler: ElementPatternFiller @1:2
			          Variable: ElementVariableDeclaration @1:2
			            Variable: Identifier @1:2
			              Name: "a"
			              Form: regular
			    [1] PathFactor @1:4
			      Primary: AbbreviatedEdgePattern @1:4
			        Direction: any direction
			    [2] PathFactor @1:5
			      Primary: NodePattern @1:5
			        Filler: ElementPatternFiller @1:6
			          Variable: ElementVariableDeclaration @1:6
			            Variable: Identifier @1:6
			              Name: "b"
			              Form: regular`},
	})
}

func TestPATPathConcatenation(t *testing.T) {
	testProduction(t, (*parser).parsePathConcatenation, []productionCase{
		{name: "two factors", src: "(a)(b)", want: `
			PathTerm @1:1
			  Factors: [2]
			    [0] PathFactor @1:1
			      Primary: NodePattern @1:1
			        Filler: ElementPatternFiller @1:2
			          Variable: ElementVariableDeclaration @1:2
			            Variable: Identifier @1:2
			              Name: "a"
			              Form: regular
			    [1] PathFactor @1:4
			      Primary: NodePattern @1:4
			        Filler: ElementPatternFiller @1:5
			          Variable: ElementVariableDeclaration @1:5
			            Variable: Identifier @1:5
			              Name: "b"
			              Form: regular`},
		{name: "one factor", src: "(a)", err: "1:4: syntax error: found end of input, expected <path factor>"},
	})
}

func TestPATPathFactor(t *testing.T) {
	testProduction(t, (*parser).parsePathFactor, []productionCase{
		{name: "primary", src: "-", want: `
			PathFactor @1:1
			  Primary: AbbreviatedEdgePattern @1:1
			    Direction: any direction`},
		{name: "questioned", src: "(a)?", want: `
			PathFactor @1:1
			  Primary: NodePattern @1:1
			    Filler: ElementPatternFiller @1:2
			      Variable: ElementVariableDeclaration @1:2
			        Variable: Identifier @1:2
			          Name: "a"
			          Form: regular
			  Questioned: true`},
	})
}

func TestPATQuantifiedPathPrimary(t *testing.T) {
	testProduction(t, (*parser).parseQuantifiedPathPrimary, []productionCase{
		{name: "not quantified", src: "(a)", err: "1:4: syntax error: found end of input, expected <graph pattern quantifier>"},
		{name: "questioned is not quantified", src: "(a)?", err: "1:4: syntax error: found \"?\", expected <graph pattern quantifier>"},
	})
}

func TestPATQuestionedPathPrimary(t *testing.T) {
	testProduction(t, (*parser).parseQuestionedPathPrimary, []productionCase{
		{name: "questioned", src: "((a)-(b))?", want: `
			PathFactor @1:1
			  Primary: ParenthesizedPathPatternExpression @1:1
			    Expression: PathTerm @1:2
			      Factors: [3]
			        [0] PathFactor @1:2
			          Primary: NodePattern @1:2
			            Filler: ElementPatternFiller @1:3
			              Variable: ElementVariableDeclaration @1:3
			                Variable: Identifier @1:3
			                  Name: "a"
			                  Form: regular
			        [1] PathFactor @1:5
			          Primary: AbbreviatedEdgePattern @1:5
			            Direction: any direction
			        [2] PathFactor @1:6
			          Primary: NodePattern @1:6
			            Filler: ElementPatternFiller @1:7
			              Variable: ElementVariableDeclaration @1:7
			                Variable: Identifier @1:7
			                  Name: "b"
			                  Form: regular
			  Questioned: true`},
		{name: "not questioned", src: "(a)", err: "1:4: syntax error: found end of input, expected \"?\""},
	})
}

func TestPATPathPrimary(t *testing.T) {
	testProduction(t, (*parser).parsePathPrimary, []productionCase{
		{name: "node", src: "(a)", want: `
			NodePattern @1:1
			  Filler: ElementPatternFiller @1:2
			    Variable: ElementVariableDeclaration @1:2
			      Variable: Identifier @1:2
			        Name: "a"
			        Form: regular`},
		{name: "abbreviated edge", src: "-", want: `
			AbbreviatedEdgePattern @1:1
			  Direction: any direction`},
		{name: "parenthesized", src: "((a))", want: `
			ParenthesizedPathPatternExpression @1:1
			  Expression: PathTerm @1:2
			    Factors: [1]
			      [0] PathFactor @1:2
			        Primary: NodePattern @1:2
			          Filler: ElementPatternFiller @1:3
			            Variable: ElementVariableDeclaration @1:3
			              Variable: Identifier @1:3
			                Name: "a"
			                Form: regular`},
		{name: "parenthesized edge", src: "(-)", want: `
			ParenthesizedPathPatternExpression @1:1
			  Expression: PathTerm @1:2
			    Factors: [1]
			      [0] PathFactor @1:2
			        Primary: AbbreviatedEdgePattern @1:2
			          Direction: any direction`},
		{name: "WALK as an element variable", src: "(WALK)", want: `
			NodePattern @1:1
			  Filler: ElementPatternFiller @1:2
			    Variable: ElementVariableDeclaration @1:2
			      Variable: Identifier @1:2
			        Name: "WALK"
			        Form: regular`},
		{name: "WALK then a path primary", src: "(WALK (a))", want: `
			ParenthesizedPathPatternExpression @1:1
			  Mode: PathModePrefix @1:2
			    Mode: PathMode @1:2
			      Mode: WALK
			  Expression: PathTerm @1:7
			    Factors: [1]
			      [0] PathFactor @1:7
			        Primary: NodePattern @1:7
			          Filler: ElementPatternFiller @1:8
			            Variable: ElementVariableDeclaration @1:8
			              Variable: Identifier @1:8
			                Name: "a"
			                Form: regular`},
		{name: "WALK PATH", src: "(WALK PATH (a))", want: `
			ParenthesizedPathPatternExpression @1:1
			  Mode: PathModePrefix @1:2
			    Mode: PathMode @1:2
			      Mode: WALK
			    PathOrPaths: PathOrPaths @1:7
			  Expression: PathTerm @1:12
			    Factors: [1]
			      [0] PathFactor @1:12
			        Primary: NodePattern @1:12
			          Filler: ElementPatternFiller @1:13
			            Variable: ElementVariableDeclaration @1:13
			              Variable: Identifier @1:13
			                Name: "a"
			                Form: regular`},
		{name: "subpath variable", src: "(p = (a))", want: `
			ParenthesizedPathPatternExpression @1:1
			  Subpath: SubpathVariableDeclaration @1:2
			    Variable: Identifier @1:2
			      Name: "p"
			      Form: regular
			  Expression: PathTerm @1:6
			    Factors: [1]
			      [0] PathFactor @1:6
			        Primary: NodePattern @1:6
			          Filler: ElementPatternFiller @1:7
			            Variable: ElementVariableDeclaration @1:7
			              Variable: Identifier @1:7
			                Name: "a"
			                Form: regular`},
		{name: "TEMP as an element variable", src: "(TEMP)", want: `
			NodePattern @1:1
			  Filler: ElementPatternFiller @1:2
			    Variable: ElementVariableDeclaration @1:2
			      Variable: Identifier @1:2
			        Name: "TEMP"
			        Form: regular`},
		{name: "TEMP keyword", src: "(TEMP x)", want: `
			NodePattern @1:1
			  Filler: ElementPatternFiller @1:2
			    Variable: ElementVariableDeclaration @1:2
			      Temp: true
			      Variable: Identifier @1:7
			        Name: "x"
			        Form: regular`},
		{name: "not a path primary", src: ")", err: "1:1: syntax error: found \")\", expected <path primary>"},
	})
}

func TestPATElementPattern(t *testing.T) {
	testProduction(t, (*parser).parseElementPattern, []productionCase{
		{name: "node", src: "(a)", want: `
			NodePattern @1:1
			  Filler: ElementPatternFiller @1:2
			    Variable: ElementVariableDeclaration @1:2
			      Variable: Identifier @1:2
			        Name: "a"
			        Form: regular`},
		{name: "edge", src: "<->", want: `
			AbbreviatedEdgePattern @1:1
			  Direction: left or right`},
		{name: "parenthesized is not an element pattern", src: "((a))", err: "1:2: syntax error: found \"(\", expected \")\""},
	})
}

func TestPATNodePattern(t *testing.T) {
	testProduction(t, (*parser).parseNodePattern, []productionCase{
		{name: "empty", src: "()", want: `
			NodePattern @1:1
			  Filler: ElementPatternFiller @1:2`},
		{name: "variable", src: "(x)", want: `
			NodePattern @1:1
			  Filler: ElementPatternFiller @1:2
			    Variable: ElementVariableDeclaration @1:2
			      Variable: Identifier @1:2
			        Name: "x"
			        Form: regular`},
		{name: "two words", src: "(x y)", err: "1:4: syntax error: found \"y\", expected \")\""},
		{name: "unclosed", src: "(x", err: "1:3: syntax error: found end of input, expected \")\""},
		{name: "reserved word", src: "(MATCH)", err: "1:2: syntax error: found \"MATCH\", expected \")\""},
	})
}

func TestPATElementPatternFiller(t *testing.T) {
	testProduction(t, (*parser).parseElementPatternFiller, []productionCase{
		{name: "variable", src: "x", want: `
			ElementPatternFiller @1:1
			  Variable: ElementVariableDeclaration @1:1
			    Variable: Identifier @1:1
			      Name: "x"
			      Form: regular`},
		{name: "temp variable", src: "TEMP x", want: `
			ElementPatternFiller @1:1
			  Variable: ElementVariableDeclaration @1:1
			    Temp: true
			    Variable: Identifier @1:6
			      Name: "x"
			      Form: regular`},
	})
}

func TestPATElementVariableDeclaration(t *testing.T) {
	testProduction(t, (*parser).parseElementVariableDeclaration, []productionCase{
		{name: "variable", src: "x", want: `
			ElementVariableDeclaration @1:1
			  Variable: Identifier @1:1
			    Name: "x"
			    Form: regular`},
		{name: "temp", src: "TEMP x", want: `
			ElementVariableDeclaration @1:1
			  Temp: true
			  Variable: Identifier @1:6
			    Name: "x"
			    Form: regular`},
		{name: "TEMP as the variable", src: "temp", want: `
			ElementVariableDeclaration @1:1
			  Variable: Identifier @1:1
			    Name: "temp"
			    Form: regular`},
		{name: "delimited", src: "\"x\"", err: "1:1: syntax error: found \"\\\"x\\\"\", expected <element variable>"},
		{name: "reserved word", src: "MATCH", err: "1:1: syntax error: found \"MATCH\", expected <element variable>"},
	})
}

func TestPATElementPatternPredicate(t *testing.T) {
	testProduction(t, (*parser).parseElementPatternPredicate, []productionCase{
		{name: "neither", src: "x", err: "1:1: syntax error: found \"x\", expected WHERE or \"{\""},
	})
}

func TestPATElementPropertySpecification(t *testing.T) {
	testProduction(t, (*parser).parseElementPropertySpecification, []productionCase{
		{name: "empty", src: "{}", err: "1:2: syntax error: found \"}\", expected <property name>"},
		{name: "missing brace", src: "k: 1", err: "1:1: syntax error: found \"k\", expected \"{\""},
	})
}

func TestPATPropertyKeyValuePairList(t *testing.T) {
	testProduction(t, (*parser).parsePropertyKeyValuePairList, []productionCase{
		{name: "missing pair", src: ",", err: "1:1: syntax error: found \",\", expected <property name>"},
	})
}

func TestPATPropertyKeyValuePair(t *testing.T) {
	testProduction(t, (*parser).parsePropertyKeyValuePair, []productionCase{
		{name: "missing colon", src: "k = 1", err: "1:3: syntax error: found \"=\", expected \":\""},
		{name: "reserved name", src: "MATCH: 1", err: "1:1: syntax error: found \"MATCH\", expected <property name>"},
	})
}

func TestPATEdgePattern(t *testing.T) {
	testProduction(t, (*parser).parseEdgePattern, []productionCase{
		{name: "left arrow", src: "<-", want: `
			AbbreviatedEdgePattern @1:1
			  Direction: pointing left`},
		{name: "tilde", src: "~", want: `
			AbbreviatedEdgePattern @1:1
			  Direction: undirected`},
		{name: "right arrow", src: "->", want: `
			AbbreviatedEdgePattern @1:1
			  Direction: pointing right`},
		{name: "left arrow tilde", src: "<~", want: `
			AbbreviatedEdgePattern @1:1
			  Direction: left or undirected`},
		{name: "tilde right arrow", src: "~>", want: `
			AbbreviatedEdgePattern @1:1
			  Direction: undirected or right`},
		{name: "left minus right", src: "<->", want: `
			AbbreviatedEdgePattern @1:1
			  Direction: left or right`},
		{name: "minus sign", src: "-", want: `
			AbbreviatedEdgePattern @1:1
			  Direction: any direction`},
		{name: "pointing left", src: "<-[e]-", want: `
			FullEdgePattern @1:1
			  Direction: pointing left
			  Filler: ElementPatternFiller @1:4
			    Variable: ElementVariableDeclaration @1:4
			      Variable: Identifier @1:4
			        Name: "e"
			        Form: regular`},
		{name: "undirected", src: "~[e]~", want: `
			FullEdgePattern @1:1
			  Direction: undirected
			  Filler: ElementPatternFiller @1:3
			    Variable: ElementVariableDeclaration @1:3
			      Variable: Identifier @1:3
			        Name: "e"
			        Form: regular`},
		{name: "pointing right", src: "-[]->", want: `
			FullEdgePattern @1:1
			  Direction: pointing right
			  Filler: ElementPatternFiller @1:3`},
		{name: "left or undirected", src: "<~[e]~", want: `
			FullEdgePattern @1:1
			  Direction: left or undirected
			  Filler: ElementPatternFiller @1:4
			    Variable: ElementVariableDeclaration @1:4
			      Variable: Identifier @1:4
			        Name: "e"
			        Form: regular`},
		{name: "undirected or right", src: "~[e]~>", want: `
			FullEdgePattern @1:1
			  Direction: undirected or right
			  Filler: ElementPatternFiller @1:3
			    Variable: ElementVariableDeclaration @1:3
			      Variable: Identifier @1:3
			        Name: "e"
			        Form: regular`},
		{name: "left or right", src: "<-[TEMP e]->", want: `
			FullEdgePattern @1:1
			  Direction: left or right
			  Filler: ElementPatternFiller @1:4
			    Variable: ElementVariableDeclaration @1:4
			      Temp: true
			      Variable: Identifier @1:9
			        Name: "e"
			        Form: regular`},
		{name: "any direction", src: "-[e]-", want: `
			FullEdgePattern @1:1
			  Direction: any direction
			  Filler: ElementPatternFiller @1:3
			    Variable: ElementVariableDeclaration @1:3
			      Variable: Identifier @1:3
			        Name: "e"
			        Form: regular`},
		{name: "left or undirected wrong closer", src: "<~[e]~>", err: "1:5: syntax error: found \"]~>\", expected \"]~\""},
		{name: "pointing right wrong closer", src: "-[e]~", err: "1:4: syntax error: found \"]~\", expected \"]->\" or \"]-\""},
		{name: "a node is not an edge", src: "(a)", err: "1:1: syntax error: found \"(\", expected <edge pattern>"},
	})
}

func TestPATFullEdgePattern(t *testing.T) {
	testProduction(t, (*parser).parseFullEdgePattern, []productionCase{
		{name: "not a full edge", src: "->", err: "1:1: syntax error: found \"->\", expected <full edge pattern>"},
		{name: "left or undirected wrong closer", src: "<~[]~>", err: "1:4: syntax error: found \"]~>\", expected \"]~\""},
	})
}

func TestPATFullEdgePointingLeft(t *testing.T) {
	testProduction(t, (*parser).parseFullEdgePointingLeft, []productionCase{
		{name: "pointing left", src: "<-[e]-", want: `
			FullEdgePattern @1:1
			  Direction: pointing left
			  Filler: ElementPatternFiller @1:4
			    Variable: ElementVariableDeclaration @1:4
			      Variable: Identifier @1:4
			        Name: "e"
			        Form: regular`},
		{name: "wrong closer", src: "<-[e]->", err: "1:5: syntax error: found \"]->\", expected \"]-\""},
	})
}

func TestPATFullEdgeUndirected(t *testing.T) {
	testProduction(t, (*parser).parseFullEdgeUndirected, []productionCase{
		{name: "undirected", src: "~[e]~", want: `
			FullEdgePattern @1:1
			  Direction: undirected
			  Filler: ElementPatternFiller @1:3
			    Variable: ElementVariableDeclaration @1:3
			      Variable: Identifier @1:3
			        Name: "e"
			        Form: regular`},
		{name: "wrong closer", src: "~[e]~>", err: "1:4: syntax error: found \"]~>\", expected \"]~\""},
	})
}

func TestPATFullEdgePointingRight(t *testing.T) {
	testProduction(t, (*parser).parseFullEdgePointingRight, []productionCase{
		{name: "pointing right", src: "-[e]->", want: `
			FullEdgePattern @1:1
			  Direction: pointing right
			  Filler: ElementPatternFiller @1:3
			    Variable: ElementVariableDeclaration @1:3
			      Variable: Identifier @1:3
			        Name: "e"
			        Form: regular`},
		{name: "wrong closer", src: "-[e]-", err: "1:4: syntax error: found \"]-\", expected \"]->\""},
	})
}

func TestPATFullEdgeLeftOrUndirected(t *testing.T) {
	testProduction(t, (*parser).parseFullEdgeLeftOrUndirected, []productionCase{
		{name: "left or undirected", src: "<~[e]~", want: `
			FullEdgePattern @1:1
			  Direction: left or undirected
			  Filler: ElementPatternFiller @1:4
			    Variable: ElementVariableDeclaration @1:4
			      Variable: Identifier @1:4
			        Name: "e"
			        Form: regular`},
		{name: "wrong opener", src: "~[e]~", err: "1:1: syntax error: found \"~[\", expected \"<~[\""},
	})
}

func TestPATFullEdgeUndirectedOrRight(t *testing.T) {
	testProduction(t, (*parser).parseFullEdgeUndirectedOrRight, []productionCase{
		{name: "undirected or right", src: "~[e]~>", want: `
			FullEdgePattern @1:1
			  Direction: undirected or right
			  Filler: ElementPatternFiller @1:3
			    Variable: ElementVariableDeclaration @1:3
			      Variable: Identifier @1:3
			        Name: "e"
			        Form: regular`},
		{name: "wrong closer", src: "~[e]~", err: "1:4: syntax error: found \"]~\", expected \"]~>\""},
	})
}

func TestPATFullEdgeLeftOrRight(t *testing.T) {
	testProduction(t, (*parser).parseFullEdgeLeftOrRight, []productionCase{
		{name: "left or right", src: "<-[e]->", want: `
			FullEdgePattern @1:1
			  Direction: left or right
			  Filler: ElementPatternFiller @1:4
			    Variable: ElementVariableDeclaration @1:4
			      Variable: Identifier @1:4
			        Name: "e"
			        Form: regular`},
		{name: "wrong closer", src: "<-[e]-", err: "1:5: syntax error: found \"]-\", expected \"]->\""},
	})
}

func TestPATFullEdgeAnyDirection(t *testing.T) {
	testProduction(t, (*parser).parseFullEdgeAnyDirection, []productionCase{
		{name: "any direction", src: "-[e]-", want: `
			FullEdgePattern @1:1
			  Direction: any direction
			  Filler: ElementPatternFiller @1:3
			    Variable: ElementVariableDeclaration @1:3
			      Variable: Identifier @1:3
			        Name: "e"
			        Form: regular`},
		{name: "wrong closer", src: "-[e]->", err: "1:4: syntax error: found \"]->\", expected \"]-\""},
	})
}

func TestPATAbbreviatedEdgePattern(t *testing.T) {
	testProduction(t, (*parser).parseAbbreviatedEdgePattern, []productionCase{
		{name: "minus sign", src: "-", want: `
			AbbreviatedEdgePattern @1:1
			  Direction: any direction`},
		{name: "full edge is not abbreviated", src: "-[", err: "1:1: syntax error: found \"-[\", expected <abbreviated edge pattern>"},
	})
}

func TestPATParenthesizedPathPatternExpression(t *testing.T) {
	testProduction(t, (*parser).parseParenthesizedPathPatternExpression, []productionCase{
		{name: "everything but where", src: "(p = TRAIL PATHS (a)-(b)|(c))", want: `
			ParenthesizedPathPatternExpression @1:1
			  Subpath: SubpathVariableDeclaration @1:2
			    Variable: Identifier @1:2
			      Name: "p"
			      Form: regular
			  Mode: PathModePrefix @1:6
			    Mode: PathMode @1:6
			      Mode: TRAIL
			    PathOrPaths: PathOrPaths @1:12
			      Paths: true
			  Expression: PathPatternUnion @1:18
			    Terms: [2]
			      [0] PathTerm @1:18
			        Factors: [3]
			          [0] PathFactor @1:18
			            Primary: NodePattern @1:18
			              Filler: ElementPatternFiller @1:19
			                Variable: ElementVariableDeclaration @1:19
			                  Variable: Identifier @1:19
			                    Name: "a"
			                    Form: regular
			          [1] PathFactor @1:21
			            Primary: AbbreviatedEdgePattern @1:21
			              Direction: any direction
			          [2] PathFactor @1:22
			            Primary: NodePattern @1:22
			              Filler: ElementPatternFiller @1:23
			                Variable: ElementVariableDeclaration @1:23
			                  Variable: Identifier @1:23
			                    Name: "b"
			                    Form: regular
			      [1] PathTerm @1:26
			        Factors: [1]
			          [0] PathFactor @1:26
			            Primary: NodePattern @1:26
			              Filler: ElementPatternFiller @1:27
			                Variable: ElementVariableDeclaration @1:27
			                  Variable: Identifier @1:27
			                    Name: "c"
			                    Form: regular`},
		{name: "nested", src: "((a))", want: `
			ParenthesizedPathPatternExpression @1:1
			  Expression: PathTerm @1:2
			    Factors: [1]
			      [0] PathFactor @1:2
			        Primary: NodePattern @1:2
			          Filler: ElementPatternFiller @1:3
			            Variable: ElementVariableDeclaration @1:3
			              Variable: Identifier @1:3
			                Name: "a"
			                Form: regular`},
		{name: "empty", src: "()", err: "1:2: syntax error: found \")\", expected <path primary>"},
		{name: "unclosed", src: "((a)", err: "1:5: syntax error: found end of input, expected \")\""},
		{name: "search prefix is not allowed", src: "(ANY (a))", err: "1:2: syntax error: found \"ANY\", expected <path primary>"},
	})
}

func TestPATSubpathVariableDeclaration(t *testing.T) {
	testProduction(t, (*parser).parseSubpathVariableDeclaration, []productionCase{
		{name: "declaration", src: "q =", want: `
			SubpathVariableDeclaration @1:1
			  Variable: Identifier @1:1
			    Name: "q"
			    Form: regular`},
		{name: "missing equals", src: "q (a)", err: "1:3: syntax error: found \"(\", expected \"=\""},
	})
}

// TestPATBracketsPair pins that every bracket area PAT opens it closes again:
// a path of many brackets, none nested in another, parses at MaxDepth 1, which
// it could not if a pair left a level behind. Each full edge's two delimiters
// pair, the arc forms <~[ ]~ and ~[ ]~> included, and so do a node's parens and
// a property specification's braces, inside a node at depth 2.
func TestPATBracketsPair(t *testing.T) {
	src := "(a)-[e]->(b)~[f]~>(c)<~[g]~(d)<-[h]->(e)-[i]-(f)<-[j]-(g)~[k]~(h)" +
		"(a)-[e]->(b)~[f]~>(c)<~[g]~(d)<-[h]->(e)-[i]-(f)<-[j]-(g)~[k]~(h)"
	p, err := newParser([]byte(src), []Option{MaxDepth(1)})
	mustNoError(t, err)
	_, err = p.parsePathPatternExpression()
	mustNoError(t, p.finish(err))
	mustTrue(t, p.atEOF(), "parse stopped short")
	mustEqual(t, 0, p.depth)

	p, err = newParser([]byte("(-[e]->)"), []Option{MaxDepth(1)})
	mustNoError(t, err)
	_, err = p.parsePathPrimary()
	mustErrorText(t, p.finish(err), `1:2: syntax error: brackets nested too deep: found "-["`)
}

// TestPATPathPatternAfterComma pins the fourth choice of pat.go's file comment:
// directly inside a select graph match, a comma after a path pattern goes on to
// another path pattern only when what follows it can open one and is not a
// graph expression and MATCH or OPTIONAL (bd gqlc-ie2fj.6.7.1).
func TestPATPathPatternAfterComma(t *testing.T) {
	cases := []struct {
		src           string
		selectMatch   bool
		bracketsAbove int
		want          bool
	}{
		{src: ", (m)", selectMatch: true, want: true},
		{src: ", (m) -> (o)", selectMatch: true, want: true},
		{src: ", (m:L) MATCH", selectMatch: true, want: true},
		{src: ", -> (m)", selectMatch: true, want: true},
		{src: ", -/ :L /-> (m)", selectMatch: true, want: true},
		{src: ", p = (m)", selectMatch: true, want: true},
		{src: ", WALK (m)", selectMatch: true, want: true},
		{src: ", ANY SHORTEST (m)", selectMatch: true, want: true},
		{src: ", h MATCH", selectMatch: true, want: false},
		{src: ", h OPTIONAL", selectMatch: true, want: false},
		{src: ", `h` MATCH", selectMatch: true, want: false},
		{src: ", walk MATCH", selectMatch: true, want: false},
		{src: ", walk OPTIONAL", selectMatch: true, want: false},
		{src: ", trail.g MATCH", selectMatch: true, want: false},
		{src: ", s.h MATCH", selectMatch: true, want: false},
		{src: ", (h) MATCH", selectMatch: true, want: false},
		{src: ", (h) OPTIONAL", selectMatch: true, want: false},
		{src: ", ($g) MATCH", selectMatch: true, want: false},
		{src: ", /g MATCH", selectMatch: true, want: false},
		{src: ", $g MATCH", selectMatch: true, want: false},
		{src: ", CURRENT_GRAPH MATCH", selectMatch: true, want: false},
		{src: ",", selectMatch: true, want: false},
		// Outside a select graph match no graph expression can follow the
		// comma, so it always goes on to a path pattern.
		{src: ", h MATCH", want: true},
		{src: ", (h) MATCH", want: true},
		// Inside a bracket the select graph match opened, as in an OPTIONAL
		// { ... } block, the same holds.
		{src: ", (h) MATCH", selectMatch: true, bracketsAbove: 1, want: true},
	}
	for _, c := range cases {
		p, err := newParser([]byte(c.src), nil)
		mustNoError(t, err)
		if c.selectMatch {
			p.selectMatchDepth = p.depth + 1
		}
		p.depth += c.bracketsAbove
		mustEqual(t, c.want, p.pathPatternAfterComma(), "%q, select match %v, brackets above %d", c.src, c.selectMatch, c.bracketsAbove)
	}
}

// TestPATSelectMatchComma pins, through a whole select statement body, where
// the comma after a select graph match's last path pattern goes (bd
// gqlc-ie2fj.6.7.1): matches lists how many path patterns each select graph
// match reads, -1 for one that is not a simple match statement.
func TestPATSelectMatchComma(t *testing.T) {
	cases := []struct {
		src     string
		matches []int
		err     string
	}{
		{src: "FROM g MATCH (n), h MATCH (m)", matches: []int{1, 1}},
		{src: "FROM g MATCH (n), `h` OPTIONAL MATCH (m)", matches: []int{1, 1}},
		// (h) is a node pattern and a parenthesized graph expression; only
		// the reading with two select graph matches completes.
		{src: "FROM g MATCH (n), (h) MATCH (m)", matches: []int{1, 1}},
		{src: "FROM g MATCH (n), (h), k MATCH (m)", matches: []int{2, 1}},
		{src: "FROM g MATCH (n), (h) -> (m)", matches: []int{2}},
		{src: "FROM g MATCH (n), h MATCH (m), (o)", matches: []int{1, 2}},
		{src: "FROM g OPTIONAL MATCH (n), h MATCH (m)", matches: []int{1, 1}},
		// Inside an OPTIONAL block the comma cannot open a select graph match.
		{src: "FROM g OPTIONAL { MATCH (n), h MATCH (m) }", err: `1:30: syntax error: found "h", expected <path primary>`},
		// The stated limit: a parenthesized graph expression of more than
		// one token reads as a path pattern.
		{src: "FROM g MATCH (n), (s.h) MATCH (m)", err: `1:21: syntax error: found ".", `},
	}
	for _, c := range cases {
		t.Run(c.src, func(t *testing.T) {
			p, err := newParser([]byte(c.src), nil)
			mustNoError(t, err)
			body, err := p.parseSelectStatementBody()
			err = p.finish(err)
			if err == nil && !p.atEOF() {
				err = p.unexpected("end of input")
			}
			if c.err != "" {
				if err == nil || !strings.HasPrefix(err.Error(), c.err) {
					t.Fatalf("got error %v, want one starting %q", err, c.err)
				}
				return
			}
			mustNoError(t, err)
			var got []int
			for _, m := range body.Matches.Matches {
				stmt := ast.Node(m.Match)
				if opt, ok := m.Match.(*ast.OptionalMatchStatement); ok {
					stmt = opt.Operand
				}
				s, ok := stmt.(*ast.SimpleMatchStatement)
				if !ok {
					got = append(got, -1)
					continue
				}
				got = append(got, len(s.Pattern.Pattern.Paths.Patterns))
			}
			mustEqual(t, fmt.Sprint(c.matches), fmt.Sprint(got))
		})
	}
}
