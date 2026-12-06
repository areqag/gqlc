package parser

import (
	"fmt"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area EDGE's tests, and its registration with the ISO production gate
// (gate_test.go). Area EDGE owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.
//
// <label set phrase>, <property types specification> and <node type filler>
// belong to areas LABEL and NODE. A case that reaches one pins their tree
// under its own, so the position of their node says which token the parse
// hands to the other area. Where the case pins one of edge.go's decisions, the
// tree shows which reading was taken.

func init() {
	registerArea(gateArea{name: "EDGE", bead: "gqlc-ie2fj.2.5", files: []string{"edge.go"}, absentRatchet: 0})
}

func TestEdgeTypeSpecification(t *testing.T) {
	testProduction(t, (*parser).parseEdgeTypeSpecification, []productionCase{
		{name: "bare pattern", src: `(a)-[=>]->(b)`, want: `
			EdgeTypePattern @1:1
			  Endpoints: EdgeTypePatternPointingRight @1:1
			    Source: NodeTypeReferenceAlias @1:1
			      Alias: Identifier @1:2
			        Name: "a"
			        Form: regular
			    Arc: ArcTypePointingRight @1:4
			      Filler: EdgeTypeFillerKeyLabelSet @1:6
			        Key: EdgeTypeKeyLabelSet @1:6
			          Implies: Implies @1:6
			    Destination: NodeTypeReferenceAlias @1:11
			      Alias: Identifier @1:12
			        Name: "b"
			        Form: regular
		`},
		{name: "pattern with full prefix", src: `DIRECTED EDGE TYPE e (a)-[=>]->(b)`, want: `
			EdgeTypePattern @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Type: true
			  Name: Identifier @1:20
			    Name: "e"
			    Form: regular
			  Endpoints: EdgeTypePatternPointingRight @1:22
			    Source: NodeTypeReferenceAlias @1:22
			      Alias: Identifier @1:23
			        Name: "a"
			        Form: regular
			    Arc: ArcTypePointingRight @1:25
			      Filler: EdgeTypeFillerKeyLabelSet @1:27
			        Key: EdgeTypeKeyLabelSet @1:27
			          Implies: Implies @1:27
			    Destination: NodeTypeReferenceAlias @1:32
			      Alias: Identifier @1:33
			        Name: "b"
			        Form: regular
		`},
		{name: "pattern opening with its synonym", src: `RELATIONSHIP "e" ()~[=>]~()`, want: `
			EdgeTypePattern @1:1
			  Synonym: EdgeSynonym @1:1
			    Relationship: true
			  Name: Identifier @1:14
			    Name: "e"
			    Form: double-quoted
			  Endpoints: EdgeTypePatternUndirected @1:18
			    Source: NodeTypeReferenceFiller @1:18
			    Arc: ArcTypeUndirected @1:20
			      Filler: EdgeTypeFillerKeyLabelSet @1:22
			        Key: EdgeTypeKeyLabelSet @1:22
			          Implies: Implies @1:22
			    Destination: NodeTypeReferenceFiller @1:26
		`},
		{name: "phrase", src: `UNDIRECTED EDGE e CONNECTING (a ~ b)`, want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			    Undirected: true
			  Synonym: EdgeSynonym @1:12
			  Filler: EdgeTypePhraseFillerName @1:17
			    Name: Identifier @1:17
			      Name: "e"
			      Form: regular
			  Endpoints: EndpointPairPhrase @1:19
			    Pair: EndpointPairUndirected @1:30
			      Source: Identifier @1:31
			        Name: "a"
			        Form: regular
			      Connector: ConnectorUndirected @1:33
			      Destination: Identifier @1:35
			        Name: "b"
			        Form: regular
		`},
		// TYPE is non-reserved, so it can be the name. Before ( it can only be
		// the name; before a filler both readings parse, and it is the keyword.
		{name: "TYPE named pattern", src: `EDGE TYPE (a)-[=>]->(b)`, want: `
			EdgeTypePattern @1:1
			  Synonym: EdgeSynonym @1:1
			  Name: Identifier @1:6
			    Name: "TYPE"
			    Form: regular
			  Endpoints: EdgeTypePatternPointingRight @1:11
			    Source: NodeTypeReferenceAlias @1:11
			      Alias: Identifier @1:12
			        Name: "a"
			        Form: regular
			    Arc: ArcTypePointingRight @1:14
			      Filler: EdgeTypeFillerKeyLabelSet @1:16
			        Key: EdgeTypeKeyLabelSet @1:16
			          Implies: Implies @1:16
			    Destination: NodeTypeReferenceAlias @1:21
			      Alias: Identifier @1:22
			        Name: "b"
			        Form: regular
		`},
		{name: "TYPE TYPE pattern", src: `DIRECTED EDGE TYPE TYPE ()-[=>]->()`, want: `
			EdgeTypePattern @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Type: true
			  Name: Identifier @1:20
			    Name: "TYPE"
			    Form: regular
			  Endpoints: EdgeTypePatternPointingRight @1:25
			    Source: NodeTypeReferenceFiller @1:25
			    Arc: ArcTypePointingRight @1:27
			      Filler: EdgeTypeFillerKeyLabelSet @1:29
			        Key: EdgeTypeKeyLabelSet @1:29
			          Implies: Implies @1:29
			    Destination: NodeTypeReferenceFiller @1:34
		`},
		{name: "TYPE named phrase without filler", src: `DIRECTED EDGE TYPE CONNECTING (a -> b)`, want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Filler: EdgeTypePhraseFillerName @1:15
			    Name: Identifier @1:15
			      Name: "TYPE"
			      Form: regular
			  Endpoints: EndpointPairPhrase @1:20
			    Pair: EndpointPairPointingRight @1:31
			      Source: Identifier @1:32
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:34
			      Destination: Identifier @1:37
			        Name: "b"
			        Form: regular
		`},
		{name: "TYPE keyword then a name spelled CONNECTING", src: `DIRECTED EDGE TYPE CONNECTING CONNECTING (a <- b)`, want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Type: true
			  Filler: EdgeTypePhraseFillerName @1:20
			    Name: Identifier @1:20
			      Name: "CONNECTING"
			      Form: regular
			  Endpoints: EndpointPairPhrase @1:31
			    Pair: EndpointPairPointingLeft @1:42
			      Destination: Identifier @1:43
			        Name: "a"
			        Form: regular
			      Source: Identifier @1:48
			        Name: "b"
			        Form: regular
		`},
		{name: "TYPE before a filler is the keyword", src: `DIRECTED EDGE TYPE => CONNECTING (a -> b)`, want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Type: true
			  Filler: EdgeTypeFillerKeyLabelSet @1:20
			    Key: EdgeTypeKeyLabelSet @1:20
			      Implies: Implies @1:20
			  Endpoints: EndpointPairPhrase @1:23
			    Pair: EndpointPairPointingRight @1:34
			      Source: Identifier @1:35
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:37
			      Destination: Identifier @1:40
			        Name: "b"
			        Form: regular
		`},
		// CONNECTING is non-reserved, so it can be the name too. Without a kind
		// only a pattern can follow, and TYPE before it is the keyword.
		{name: "pattern named CONNECTING", src: `EDGE TYPE CONNECTING (a)-[=>]->(b)`, want: `
			EdgeTypePattern @1:1
			  Synonym: EdgeSynonym @1:1
			  Type: true
			  Name: Identifier @1:11
			    Name: "CONNECTING"
			    Form: regular
			  Endpoints: EdgeTypePatternPointingRight @1:22
			    Source: NodeTypeReferenceAlias @1:22
			      Alias: Identifier @1:23
			        Name: "a"
			        Form: regular
			    Arc: ArcTypePointingRight @1:25
			      Filler: EdgeTypeFillerKeyLabelSet @1:27
			        Key: EdgeTypeKeyLabelSet @1:27
			          Implies: Implies @1:27
			    Destination: NodeTypeReferenceAlias @1:32
			      Alias: Identifier @1:33
			        Name: "b"
			        Form: regular
		`},
		// With a kind, TYPE CONNECTING ( opens a pattern named CONNECTING or a
		// phrase named TYPE: an arc after the parenthesis makes it the pattern.
		// "TYPE named phrase without filler" is the other half.
		{name: "kinded pattern named CONNECTING", src: `DIRECTED EDGE TYPE CONNECTING (a)-[=>]->(b)`, want: `
			EdgeTypePattern @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Type: true
			  Name: Identifier @1:20
			    Name: "CONNECTING"
			    Form: regular
			  Endpoints: EdgeTypePatternPointingRight @1:31
			    Source: NodeTypeReferenceAlias @1:31
			      Alias: Identifier @1:32
			        Name: "a"
			        Form: regular
			    Arc: ArcTypePointingRight @1:34
			      Filler: EdgeTypeFillerKeyLabelSet @1:36
			        Key: EdgeTypeKeyLabelSet @1:36
			          Implies: Implies @1:36
			    Destination: NodeTypeReferenceAlias @1:41
			      Alias: Identifier @1:42
			        Name: "b"
			        Form: regular
		`},
		{name: "kinded undirected pattern named CONNECTING", src: `UNDIRECTED EDGE TYPE CONNECTING (a)~[=>]~(b)`, want: `
			EdgeTypePattern @1:1
			  Kind: EdgeKind @1:1
			    Undirected: true
			  Synonym: EdgeSynonym @1:12
			  Type: true
			  Name: Identifier @1:22
			    Name: "CONNECTING"
			    Form: regular
			  Endpoints: EdgeTypePatternUndirected @1:33
			    Source: NodeTypeReferenceAlias @1:33
			      Alias: Identifier @1:34
			        Name: "a"
			        Form: regular
			    Arc: ArcTypeUndirected @1:36
			      Filler: EdgeTypeFillerKeyLabelSet @1:38
			        Key: EdgeTypeKeyLabelSet @1:38
			          Implies: Implies @1:38
			    Destination: NodeTypeReferenceAlias @1:42
			      Alias: Identifier @1:43
			        Name: "b"
			        Form: regular
		`},
		{name: "kind and synonym then a node reference is a pattern missing its name", src: `DIRECTED EDGE (a)-[=>]->(b)`, err: `1:15: syntax error: found "(", expected <edge type name> or <edge type filler>`},
		{name: "kind without synonym", src: `DIRECTED e (a)-[=>]->(b)`, err: `1:10: syntax error: found "e", expected EDGE or RELATIONSHIP`},
		{name: "pattern prefix needs its name", src: `EDGE (a)-[=>]->(b)`, err: `1:6: syntax error: found "(", expected <edge type name>`},
		{name: "a phrase needs its kind", src: `EDGE e CONNECTING (a -> b)`, err: `1:8: syntax error: found "CONNECTING", expected "("`},
		{name: "neither", src: `NODE n`, err: `1:1: syntax error: found "NODE", expected <edge type specification>`},
		{name: "empty", src: ``, err: `1:1: syntax error: found end of input, expected <edge type specification>`},
	})
}

func TestEdgeTypePattern(t *testing.T) {
	testProduction(t, (*parser).parseEdgeTypePattern, []productionCase{
		{name: "pointing left", src: `(b)<-[=>]-(a)`, want: `
			EdgeTypePattern @1:1
			  Endpoints: EdgeTypePatternPointingLeft @1:1
			    Destination: NodeTypeReferenceAlias @1:1
			      Alias: Identifier @1:2
			        Name: "b"
			        Form: regular
			    Arc: ArcTypePointingLeft @1:4
			      Filler: EdgeTypeFillerKeyLabelSet @1:7
			        Key: EdgeTypeKeyLabelSet @1:7
			          Implies: Implies @1:7
			    Source: NodeTypeReferenceAlias @1:11
			      Alias: Identifier @1:12
			        Name: "a"
			        Form: regular
		`},
		{name: "undirected keyword implies", src: `()~[IMPLIES]~()`, want: `
			EdgeTypePattern @1:1
			  Endpoints: EdgeTypePatternUndirected @1:1
			    Source: NodeTypeReferenceFiller @1:1
			    Arc: ArcTypeUndirected @1:3
			      Filler: EdgeTypeFillerKeyLabelSet @1:5
			        Key: EdgeTypeKeyLabelSet @1:5
			          Implies: Implies @1:5
			            Keyword: true
			    Destination: NodeTypeReferenceFiller @1:14
		`},
		{name: "a node reference with a filler goes to area NODE", src: `(:Person)-[=>]->(b)`, want: `
			EdgeTypePattern @1:1
			  Endpoints: EdgeTypePatternPointingRight @1:1
			    Source: NodeTypeReferenceFiller @1:1
			      Filler: NodeTypeLabelSet @1:2
			        LabelSet: LabelSetPhraseIsOrColon @1:2
			          IsOrColon: IsOrColon @1:2
			          Labels: LabelSetSpecification @1:3
			            Names: [1]
			              [0] Identifier @1:3
			                Name: "Person"
			                Form: regular
			    Arc: ArcTypePointingRight @1:10
			      Filler: EdgeTypeFillerKeyLabelSet @1:12
			        Key: EdgeTypeKeyLabelSet @1:12
			          Implies: Implies @1:12
			    Destination: NodeTypeReferenceAlias @1:17
			      Alias: Identifier @1:18
			        Name: "b"
			        Form: regular
		`},
		{name: "the reference's filler is skipped to find the arc", src: `(a)~[=>]~(LABEL x)`, want: `
			EdgeTypePattern @1:1
			  Endpoints: EdgeTypePatternUndirected @1:1
			    Source: NodeTypeReferenceAlias @1:1
			      Alias: Identifier @1:2
			        Name: "a"
			        Form: regular
			    Arc: ArcTypeUndirected @1:4
			      Filler: EdgeTypeFillerKeyLabelSet @1:6
			        Key: EdgeTypeKeyLabelSet @1:6
			          Implies: Implies @1:6
			    Destination: NodeTypeReferenceFiller @1:10
			      Filler: NodeTypeLabelSet @1:11
			        LabelSet: LabelSetPhraseLabel @1:11
			          Name: Identifier @1:17
			            Name: "x"
			            Form: regular
		`},
		// Each bracket is given back as it closes, so a pattern of brackets
		// side by side never nests past one.
		{name: "brackets do not nest", src: `(a)-[=>]->(b)`, opts: []Option{MaxDepth(1)}, want: `
			EdgeTypePattern @1:1
			  Endpoints: EdgeTypePatternPointingRight @1:1
			    Source: NodeTypeReferenceAlias @1:1
			      Alias: Identifier @1:2
			        Name: "a"
			        Form: regular
			    Arc: ArcTypePointingRight @1:4
			      Filler: EdgeTypeFillerKeyLabelSet @1:6
			        Key: EdgeTypeKeyLabelSet @1:6
			          Implies: Implies @1:6
			    Destination: NodeTypeReferenceAlias @1:11
			      Alias: Identifier @1:12
			        Name: "b"
			        Form: regular
		`},
		{name: "no arc", src: `(a)(b)`, err: `1:4: syntax error: found "(", expected "-[", "<-[" or "~["`},
		{name: "unclosed reference", src: `(a`, err: `1:2: syntax error: found "a", expected <node type filler>`},
		{name: "not a reference", src: `a`, err: `1:1: syntax error: found "a", expected "("`},
		{name: "arc closed the wrong way", src: `(a)-[=>]-(b)`, err: `1:8: syntax error: found "]-", expected "]->"`},
		{name: "delimited alias is not a regular identifier", src: `("a")-[=>]->(b)`, err: `1:2: syntax error: found "\"a\"", expected <node type filler>`},
		{name: "reserved alias", src: `(NULL)-[=>]->(b)`, err: `1:2: syntax error: found "NULL", expected <node type filler>`},
	})
}

func TestEdgeTypePatternDirected(t *testing.T) {
	testProduction(t, (*parser).parseEdgeTypePatternDirected, []productionCase{
		{name: "right", src: `()-[=>]->()`, want: `
			EdgeTypePatternPointingRight @1:1
			  Source: NodeTypeReferenceFiller @1:1
			  Arc: ArcTypePointingRight @1:3
			    Filler: EdgeTypeFillerKeyLabelSet @1:5
			      Key: EdgeTypeKeyLabelSet @1:5
			        Implies: Implies @1:5
			  Destination: NodeTypeReferenceFiller @1:10
		`},
		{name: "left", src: `()<-[=>]-()`, want: `
			EdgeTypePatternPointingLeft @1:1
			  Destination: NodeTypeReferenceFiller @1:1
			  Arc: ArcTypePointingLeft @1:3
			    Filler: EdgeTypeFillerKeyLabelSet @1:6
			      Key: EdgeTypeKeyLabelSet @1:6
			        Implies: Implies @1:6
			  Source: NodeTypeReferenceFiller @1:10
		`},
		{name: "undirected is not directed", src: `()~[=>]~()`, err: `1:3: syntax error: found "~[", expected "-["`},
	})
}

func TestEdgeTypePatternPointingRight(t *testing.T) {
	testProduction(t, (*parser).parseEdgeTypePatternPointingRight, []productionCase{
		{name: "left arc", src: `()<-[=>]-()`, err: `1:3: syntax error: found "<-[", expected "-["`},
	})
}

func TestEdgeTypePatternPointingLeft(t *testing.T) {
	testProduction(t, (*parser).parseEdgeTypePatternPointingLeft, []productionCase{
		{name: "right arc", src: `()-[=>]->()`, err: `1:3: syntax error: found "-[", expected "<-["`},
	})
}

func TestEdgeTypePatternUndirected(t *testing.T) {
	testProduction(t, (*parser).parseEdgeTypePatternUndirected, []productionCase{
		{name: "right arc", src: `()-[=>]->()`, err: `1:3: syntax error: found "-[", expected "~["`},
		{name: "closed as right", src: `()~[=>]->()`, err: `1:7: syntax error: found "]->", expected "]~"`},
	})
}

func TestArcTypes(t *testing.T) {
	testProduction(t, (*parser).parseArcTypePointingRight, []productionCase{
		{name: "right", src: `-[=>]->`, want: `
			ArcTypePointingRight @1:1
			  Filler: EdgeTypeFillerKeyLabelSet @1:3
			    Key: EdgeTypeKeyLabelSet @1:3
			      Implies: Implies @1:3
		`},
		{name: "empty filler", src: `-[]->`, err: `1:3: syntax error: found "]->", expected <edge type filler>`},
		{name: "spaced bracket is not the token", src: `- [=>]->`, err: `1:1: syntax error: found "-", expected "-["`},
	})
	testProduction(t, (*parser).parseArcTypePointingLeft, []productionCase{
		{name: "left", src: `<-[=>]-`, want: `
			ArcTypePointingLeft @1:1
			  Filler: EdgeTypeFillerKeyLabelSet @1:4
			    Key: EdgeTypeKeyLabelSet @1:4
			      Implies: Implies @1:4
		`},
		{name: "unclosed", src: `<-[=>`, err: `1:6: syntax error: found end of input, expected "]-"`},
	})
	testProduction(t, (*parser).parseArcTypeUndirected, []productionCase{
		{name: "undirected", src: `~[=>]~`, want: `
			ArcTypeUndirected @1:1
			  Filler: EdgeTypeFillerKeyLabelSet @1:3
			    Key: EdgeTypeKeyLabelSet @1:3
			      Implies: Implies @1:3
		`},
		{name: "label set goes to area LABEL", src: `~[:L]~`, want: `
			ArcTypeUndirected @1:1
			  Filler: EdgeTypeLabelSet @1:3
			    LabelSet: LabelSetPhraseIsOrColon @1:3
			      IsOrColon: IsOrColon @1:3
			      Labels: LabelSetSpecification @1:4
			        Names: [1]
			          [0] Identifier @1:4
			            Name: "L"
			            Form: regular
		`},
	})
}

func TestNodeTypeReferences(t *testing.T) {
	testProduction(t, (*parser).parseSourceNodeTypeReference, []productionCase{
		{name: "alias", src: `(a)`, want: `
			NodeTypeReferenceAlias @1:1
			  Alias: Identifier @1:2
			    Name: "a"
			    Form: regular
		`},
		{name: "non-reserved word as alias", src: `(LABEL)`, want: `
			NodeTypeReferenceAlias @1:1
			  Alias: Identifier @1:2
			    Name: "LABEL"
			    Form: regular
		`},
		{name: "empty", src: `( )`, want: `
			NodeTypeReferenceFiller @1:1
		`},
		{name: "filler", src: `(LABEL a)`, want: `
			NodeTypeReferenceFiller @1:1
			  Filler: NodeTypeLabelSet @1:2
			    LabelSet: LabelSetPhraseLabel @1:2
			      Name: Identifier @1:8
			        Name: "a"
			        Form: regular
		`},
		{name: "not a reference", src: `a`, err: `1:1: syntax error: found "a", expected "("`},
	})
	testProduction(t, (*parser).parseDestinationNodeTypeReference, []productionCase{
		{name: "alias", src: `(b)`, want: `
			NodeTypeReferenceAlias @1:1
			  Alias: Identifier @1:2
			    Name: "b"
			    Form: regular
		`},
		{name: "empty", src: `()`, want: `
			NodeTypeReferenceFiller @1:1
		`},
		{name: "filler", src: `({})`, want: `
			NodeTypeReferenceFiller @1:1
			  Filler: NodeTypePropertyTypes @1:2
			    PropertyTypes: PropertyTypesSpecification @1:2
		`},
	})
}

func TestEdgeTypePhrase(t *testing.T) {
	testProduction(t, (*parser).parseEdgeTypePhrase, []productionCase{
		{name: "relationship type with filler", src: `DIRECTED RELATIONSHIP TYPE r => CONNECTING (a TO b)`, want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			    Relationship: true
			  Type: true
			  Filler: EdgeTypePhraseFillerName @1:28
			    Name: Identifier @1:28
			      Name: "r"
			      Form: regular
			    Filler: EdgeTypeFillerKeyLabelSet @1:30
			      Key: EdgeTypeKeyLabelSet @1:30
			        Implies: Implies @1:30
			  Endpoints: EndpointPairPhrase @1:33
			    Pair: EndpointPairPointingRight @1:44
			      Source: Identifier @1:45
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:47
			        To: true
			      Destination: Identifier @1:50
			        Name: "b"
			        Form: regular
		`},
		// TO is both connectors: the kind decides. Under UNDIRECTED it is the
		// undirected connector, which the ANTLR grammar could not produce.
		{name: "TO under UNDIRECTED is undirected", src: `UNDIRECTED EDGE e CONNECTING (a TO b)`, want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			    Undirected: true
			  Synonym: EdgeSynonym @1:12
			  Filler: EdgeTypePhraseFillerName @1:17
			    Name: Identifier @1:17
			      Name: "e"
			      Form: regular
			  Endpoints: EndpointPairPhrase @1:19
			    Pair: EndpointPairUndirected @1:30
			      Source: Identifier @1:31
			        Name: "a"
			        Form: regular
			      Connector: ConnectorUndirected @1:33
			        To: true
			      Destination: Identifier @1:36
			        Name: "b"
			        Form: regular
		`},
		// A kind that contradicts an unambiguous connector is recorded as
		// written; refusing it is the schema layer's policy.
		{name: "UNDIRECTED with an arrow is kept as written", src: `UNDIRECTED EDGE e CONNECTING (a -> b)`, want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			    Undirected: true
			  Synonym: EdgeSynonym @1:12
			  Filler: EdgeTypePhraseFillerName @1:17
			    Name: Identifier @1:17
			      Name: "e"
			      Form: regular
			  Endpoints: EndpointPairPhrase @1:19
			    Pair: EndpointPairPointingRight @1:30
			      Source: Identifier @1:31
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:33
			      Destination: Identifier @1:36
			        Name: "b"
			        Form: regular
		`},
		{name: "DIRECTED with a tilde is kept as written", src: `DIRECTED EDGE e CONNECTING (a ~ b)`, want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Filler: EdgeTypePhraseFillerName @1:15
			    Name: Identifier @1:15
			      Name: "e"
			      Form: regular
			  Endpoints: EndpointPairPhrase @1:17
			    Pair: EndpointPairUndirected @1:28
			      Source: Identifier @1:29
			        Name: "a"
			        Form: regular
			      Connector: ConnectorUndirected @1:31
			      Destination: Identifier @1:33
			        Name: "b"
			        Form: regular
		`},
		{name: "no endpoint pair phrase", src: `DIRECTED EDGE e`, err: `1:16: syntax error: found end of input, expected CONNECTING`},
		{name: "no kind", src: `EDGE e CONNECTING (a -> b)`, err: `1:1: syntax error: found "EDGE", expected DIRECTED or UNDIRECTED`},
		{name: "no synonym", src: `DIRECTED TYPE e CONNECTING (a -> b)`, err: `1:10: syntax error: found "TYPE", expected EDGE or RELATIONSHIP`},
		{name: "no filler", src: `DIRECTED EDGE CONNECTING (a -> b)`, err: `1:26: syntax error: found "(", expected CONNECTING`},
	})
}

// TestEdgeTypePhraseFillerName pins phraseHasName: LABEL and LABELS open a
// <label set phrase> and are also non-reserved, so they can be the <edge type
// name>. Where the label set phrase's parse goes to area LABEL, the position
// of the label set phrase's node shows which reading was taken.
func TestEdgeTypePhraseFillerName(t *testing.T) {
	phrase := func(filler string) string { return `DIRECTED EDGE ` + filler + ` CONNECTING (a -> b)` }
	testProduction(t, (*parser).parseEdgeTypePhrase, []productionCase{
		{name: "LABEL alone is the name", src: phrase(`LABEL`), want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Filler: EdgeTypePhraseFillerName @1:15
			    Name: Identifier @1:15
			      Name: "LABEL"
			      Form: regular
			  Endpoints: EndpointPairPhrase @1:21
			    Pair: EndpointPairPointingRight @1:32
			      Source: Identifier @1:33
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:35
			      Destination: Identifier @1:38
			        Name: "b"
			        Form: regular
		`},
		{name: "LABELS then implies is the name", src: phrase(`LABELS =>`), want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Filler: EdgeTypePhraseFillerName @1:15
			    Name: Identifier @1:15
			      Name: "LABELS"
			      Form: regular
			    Filler: EdgeTypeFillerKeyLabelSet @1:22
			      Key: EdgeTypeKeyLabelSet @1:22
			        Implies: Implies @1:22
			  Endpoints: EndpointPairPhrase @1:25
			    Pair: EndpointPairPointingRight @1:36
			      Source: Identifier @1:37
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:39
			      Destination: Identifier @1:42
			        Name: "b"
			        Form: regular
		`},
		// A label set after the <implies> still belongs to the filler, so
		// LABELS here is no name.
		{name: "a key label set then an implied label set is a filler", src: phrase(`LABELS a => LABEL b`), want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Filler: EdgeTypeFillerKeyLabelSet @1:15
			    Key: EdgeTypeKeyLabelSet @1:15
			      LabelSet: LabelSetPhraseLabels @1:15
			        Labels: LabelSetSpecification @1:22
			          Names: [1]
			            [0] Identifier @1:22
			              Name: "a"
			              Form: regular
			      Implies: Implies @1:24
			    ImpliedContent: EdgeTypeLabelSet @1:27
			      LabelSet: LabelSetPhraseLabel @1:27
			        Name: Identifier @1:33
			          Name: "b"
			          Form: regular
			  Endpoints: EndpointPairPhrase @1:35
			    Pair: EndpointPairPointingRight @1:46
			      Source: Identifier @1:47
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:49
			      Destination: Identifier @1:52
			        Name: "b"
			        Form: regular
		`},
		{name: "LABEL and a label is a filler", src: phrase(`LABEL x`), want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Filler: EdgeTypeLabelSet @1:15
			    LabelSet: LabelSetPhraseLabel @1:15
			      Name: Identifier @1:21
			        Name: "x"
			        Form: regular
			  Endpoints: EndpointPairPhrase @1:23
			    Pair: EndpointPairPointingRight @1:34
			      Source: Identifier @1:35
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:37
			      Destination: Identifier @1:40
			        Name: "b"
			        Form: regular
		`},
		{name: "LABEL named CONNECTING is a filler", src: phrase(`LABEL CONNECTING`), want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Filler: EdgeTypeLabelSet @1:15
			    LabelSet: LabelSetPhraseLabel @1:15
			      Name: Identifier @1:21
			        Name: "CONNECTING"
			        Form: regular
			  Endpoints: EndpointPairPhrase @1:32
			    Pair: EndpointPairPointingRight @1:43
			      Source: Identifier @1:44
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:46
			      Destination: Identifier @1:49
			        Name: "b"
			        Form: regular
		`},
		{name: "LABEL then a label set is the name and a filler", src: phrase(`LABEL LABEL x`), want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Filler: EdgeTypePhraseFillerName @1:15
			    Name: Identifier @1:15
			      Name: "LABEL"
			      Form: regular
			    Filler: EdgeTypeLabelSet @1:21
			      LabelSet: LabelSetPhraseLabel @1:21
			        Name: Identifier @1:27
			          Name: "x"
			          Form: regular
			  Endpoints: EndpointPairPhrase @1:29
			    Pair: EndpointPairPointingRight @1:40
			      Source: Identifier @1:41
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:43
			      Destination: Identifier @1:46
			        Name: "b"
			        Form: regular
		`},
		{name: "LABEL LABEL alone is a filler", src: phrase(`LABEL LABEL`), want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Filler: EdgeTypeLabelSet @1:15
			    LabelSet: LabelSetPhraseLabel @1:15
			      Name: Identifier @1:21
			        Name: "LABEL"
			        Form: regular
			  Endpoints: EndpointPairPhrase @1:27
			    Pair: EndpointPairPointingRight @1:38
			      Source: Identifier @1:39
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:41
			      Destination: Identifier @1:44
			        Name: "b"
			        Form: regular
		`},
		{name: "LABELS and a conjunction is a filler", src: phrase(`LABELS x & y => {}`), want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Filler: EdgeTypeFillerKeyLabelSet @1:15
			    Key: EdgeTypeKeyLabelSet @1:15
			      LabelSet: LabelSetPhraseLabels @1:15
			        Labels: LabelSetSpecification @1:22
			          Names: [2]
			            [0] Identifier @1:22
			              Name: "x"
			              Form: regular
			            [1] Identifier @1:26
			              Name: "y"
			              Form: regular
			      Implies: Implies @1:28
			    ImpliedContent: EdgeTypePropertyTypes @1:31
			      PropertyTypes: PropertyTypesSpecification @1:31
			  Endpoints: EndpointPairPhrase @1:34
			    Pair: EndpointPairPointingRight @1:45
			      Source: Identifier @1:46
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:48
			      Destination: Identifier @1:51
			        Name: "b"
			        Form: regular
		`},
		{name: "a filler with properties", src: phrase(`LABEL x {}`), want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Filler: EdgeTypeImpliedContentLabelSet @1:15
			    LabelSet: EdgeTypeLabelSet @1:15
			      LabelSet: LabelSetPhraseLabel @1:15
			        Name: Identifier @1:21
			          Name: "x"
			          Form: regular
			    PropertyTypes: EdgeTypePropertyTypes @1:23
			      PropertyTypes: PropertyTypesSpecification @1:23
			  Endpoints: EndpointPairPhrase @1:26
			    Pair: EndpointPairPointingRight @1:37
			      Source: Identifier @1:38
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:40
			      Destination: Identifier @1:43
			        Name: "b"
			        Form: regular
		`},
		{name: "a name then properties", src: phrase(`e {}`), want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Filler: EdgeTypePhraseFillerName @1:15
			    Name: Identifier @1:15
			      Name: "e"
			      Form: regular
			    Filler: EdgeTypePropertyTypes @1:17
			      PropertyTypes: PropertyTypesSpecification @1:17
			  Endpoints: EndpointPairPhrase @1:20
			    Pair: EndpointPairPointingRight @1:31
			      Source: Identifier @1:32
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:34
			      Destination: Identifier @1:37
			        Name: "b"
			        Form: regular
		`},
		{name: "a name then a key label set", src: phrase(`e :x =>`), want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Filler: EdgeTypePhraseFillerName @1:15
			    Name: Identifier @1:15
			      Name: "e"
			      Form: regular
			    Filler: EdgeTypeFillerKeyLabelSet @1:17
			      Key: EdgeTypeKeyLabelSet @1:17
			        LabelSet: LabelSetPhraseIsOrColon @1:17
			          IsOrColon: IsOrColon @1:17
			          Labels: LabelSetSpecification @1:18
			            Names: [1]
			              [0] Identifier @1:18
			                Name: "x"
			                Form: regular
			        Implies: Implies @1:20
			  Endpoints: EndpointPairPhrase @1:23
			    Pair: EndpointPairPointingRight @1:34
			      Source: Identifier @1:35
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:37
			      Destination: Identifier @1:40
			        Name: "b"
			        Form: regular
		`},
		{name: "a delimited name", src: phrase(`"LABEL" IS x`), want: `
			EdgeTypePhrase @1:1
			  Kind: EdgeKind @1:1
			  Synonym: EdgeSynonym @1:10
			  Filler: EdgeTypePhraseFillerName @1:15
			    Name: Identifier @1:15
			      Name: "LABEL"
			      Form: double-quoted
			    Filler: EdgeTypeLabelSet @1:23
			      LabelSet: LabelSetPhraseIsOrColon @1:23
			        IsOrColon: IsOrColon @1:23
			          Keyword: true
			        Labels: LabelSetSpecification @1:26
			          Names: [1]
			            [0] Identifier @1:26
			              Name: "x"
			              Form: regular
			  Endpoints: EndpointPairPhrase @1:28
			    Pair: EndpointPairPointingRight @1:39
			      Source: Identifier @1:40
			        Name: "a"
			        Form: regular
			      Connector: ConnectorPointingRight @1:42
			      Destination: Identifier @1:45
			        Name: "b"
			        Form: regular
		`},
	})
}

func TestEdgeTypeFiller(t *testing.T) {
	testProduction(t, (*parser).parseEdgeTypeFiller, []productionCase{
		{name: "implies alone", src: `=>`, want: `
			EdgeTypeFillerKeyLabelSet @1:1
			  Key: EdgeTypeKeyLabelSet @1:1
			    Implies: Implies @1:1
		`},
		{name: "key label set with a label set", src: `:a => `, want: `
			EdgeTypeFillerKeyLabelSet @1:1
			  Key: EdgeTypeKeyLabelSet @1:1
			    LabelSet: LabelSetPhraseIsOrColon @1:1
			      IsOrColon: IsOrColon @1:1
			      Labels: LabelSetSpecification @1:2
			        Names: [1]
			          [0] Identifier @1:2
			            Name: "a"
			            Form: regular
			    Implies: Implies @1:4
		`},
		{name: "implies then implied content", src: `=> {}`, want: `
			EdgeTypeFillerKeyLabelSet @1:1
			  Key: EdgeTypeKeyLabelSet @1:1
			    Implies: Implies @1:1
			  ImpliedContent: EdgeTypePropertyTypes @1:4
			    PropertyTypes: PropertyTypesSpecification @1:4
		`},
		{name: "implies then implied label set", src: `=> IS a`, want: `
			EdgeTypeFillerKeyLabelSet @1:1
			  Key: EdgeTypeKeyLabelSet @1:1
			    Implies: Implies @1:1
			  ImpliedContent: EdgeTypeLabelSet @1:4
			    LabelSet: LabelSetPhraseIsOrColon @1:4
			      IsOrColon: IsOrColon @1:4
			        Keyword: true
			      Labels: LabelSetSpecification @1:7
			        Names: [1]
			          [0] Identifier @1:7
			            Name: "a"
			            Form: regular
		`},
		{name: "implied content alone", src: `{}`, want: `
			EdgeTypePropertyTypes @1:1
			  PropertyTypes: PropertyTypesSpecification @1:1
		`},
		{name: "nothing", src: `x`, err: `1:1: syntax error: found "x", expected <edge type filler>`},
	})
}

func TestEdgeTypeImpliedContent(t *testing.T) {
	testProduction(t, (*parser).parseEdgeTypeImpliedContent, []productionCase{
		{name: "label set alone", src: `LABEL a`, want: `
			EdgeTypeLabelSet @1:1
			  LabelSet: LabelSetPhraseLabel @1:1
			    Name: Identifier @1:7
			      Name: "a"
			      Form: regular
		`},
		{name: "property types alone", src: `{}`, want: `
			EdgeTypePropertyTypes @1:1
			  PropertyTypes: PropertyTypesSpecification @1:1
		`},
		{name: "label set then property types", src: `LABEL a {}`, want: `
			EdgeTypeImpliedContentLabelSet @1:1
			  LabelSet: EdgeTypeLabelSet @1:1
			    LabelSet: LabelSetPhraseLabel @1:1
			      Name: Identifier @1:7
			        Name: "a"
			        Form: regular
			  PropertyTypes: EdgeTypePropertyTypes @1:9
			    PropertyTypes: PropertyTypesSpecification @1:9
		`},
		{name: "label set", src: `LABELS a & b`, want: `
			EdgeTypeLabelSet @1:1
			  LabelSet: LabelSetPhraseLabels @1:1
			    Labels: LabelSetSpecification @1:8
			      Names: [2]
			        [0] Identifier @1:8
			          Name: "a"
			          Form: regular
			        [1] Identifier @1:12
			          Name: "b"
			          Form: regular
		`},
		{name: "property types", src: `{}`, want: `
			EdgeTypePropertyTypes @1:1
			  PropertyTypes: PropertyTypesSpecification @1:1
		`},
		{name: "nothing", src: `=>`, err: `1:1: syntax error: found "=>", expected <edge type implied content>`},
	})
	testProduction(t, (*parser).parseEdgeTypeLabelSet, []productionCase{
		{name: "label set", src: `LABEL a`, want: `
			EdgeTypeLabelSet @1:1
			  LabelSet: LabelSetPhraseLabel @1:1
			    Name: Identifier @1:7
			      Name: "a"
			      Form: regular
		`},
	})
	testProduction(t, (*parser).parseEdgeTypePropertyTypes, []productionCase{
		{name: "property types", src: `{}`, want: `
			EdgeTypePropertyTypes @1:1
			  PropertyTypes: PropertyTypesSpecification @1:1
		`},
	})
}

func TestEdgeTypeKeyLabelSet(t *testing.T) {
	testProduction(t, (*parser).parseEdgeTypeKeyLabelSet, []productionCase{
		{name: "implies", src: `IMPLIES`, want: `
			EdgeTypeKeyLabelSet @1:1
			  Implies: Implies @1:1
			    Keyword: true
		`},
		{name: "label set first", src: `LABEL a =>`, want: `
			EdgeTypeKeyLabelSet @1:1
			  LabelSet: LabelSetPhraseLabel @1:1
			    Name: Identifier @1:7
			      Name: "a"
			      Form: regular
			  Implies: Implies @1:9
		`},
		{name: "nothing", src: `{}`, err: `1:1: syntax error: found "{", expected <label set phrase>, "=>" or IMPLIES`},
	})
}

func TestEdgeKindAndSynonym(t *testing.T) {
	testProduction(t, (*parser).parseEdgeKind, []productionCase{
		{name: "directed", src: `directed`, want: `
			EdgeKind @1:1
		`},
		{name: "undirected", src: `Undirected`, want: `
			EdgeKind @1:1
			  Undirected: true
		`},
		{name: "other", src: `EDGE`, err: `1:1: syntax error: found "EDGE", expected DIRECTED or UNDIRECTED`},
	})
	testProduction(t, (*parser).parseEdgeSynonym, []productionCase{
		{name: "edge", src: `edge`, want: `
			EdgeSynonym @1:1
		`},
		{name: "relationship", src: `RELATIONSHIP`, want: `
			EdgeSynonym @1:1
			  Relationship: true
		`},
		{name: "other", src: `NODE`, err: `1:1: syntax error: found "NODE", expected EDGE or RELATIONSHIP`},
	})
}

// TestEndpointPairTO pins the reading of TO, which is both a <connector
// pointing right> and a <connector undirected>: the enclosing phrase's <edge
// kind> decides (edge.go). The other connectors decide for themselves.
func TestEndpointPairTO(t *testing.T) {
	for _, c := range []struct {
		src        string
		undirected bool
		want       string
	}{
		{`(a TO b)`, false, "*ast.EndpointPairPointingRight"},
		{`(a TO b)`, true, "*ast.EndpointPairUndirected"},
		{`(a -> b)`, true, "*ast.EndpointPairPointingRight"},
		{`(a <- b)`, true, "*ast.EndpointPairPointingLeft"},
		{`(a <- b)`, false, "*ast.EndpointPairPointingLeft"},
		{`(a ~ b)`, false, "*ast.EndpointPairUndirected"},
	} {
		p, err := newParser([]byte(c.src), nil)
		mustNoError(t, err)
		pair, err := p.parseEndpointPair(c.undirected)
		mustNoError(t, err, c.src)
		mustTrue(t, p.atEOF(), c.src)
		mustEqual(t, c.want, fmt.Sprintf("%T", pair), "%s, undirected=%v", c.src, c.undirected)
	}
}

func TestEndpointPair(t *testing.T) {
	testProduction(t, (*parser).parseEndpointPairDirected, []productionCase{
		{name: "left", src: `(b<-a)`, want: `
			EndpointPairPointingLeft @1:1
			  Destination: Identifier @1:2
			    Name: "b"
			    Form: regular
			  Source: Identifier @1:5
			    Name: "a"
			    Form: regular
		`},
		{name: "right", src: `(a->b)`, want: `
			EndpointPairPointingRight @1:1
			  Source: Identifier @1:2
			    Name: "a"
			    Form: regular
			  Connector: ConnectorPointingRight @1:3
			  Destination: Identifier @1:5
			    Name: "b"
			    Form: regular
		`},
	})
	testProduction(t, func(p *parser) (ast.EndpointPair, error) { return p.parseEndpointPair(false) }, []productionCase{
		{name: "no connector", src: `(a b)`, err: `1:4: syntax error: found "b", expected TO, "->", "<-" or "~"`},
		{name: "delimited alias", src: `("a" -> b)`, err: `1:2: syntax error: found "\"a\"", expected <source node type alias>`},
		{name: "reserved alias", src: `(a -> NULL)`, err: `1:7: syntax error: found "NULL", expected <destination node type alias>`},
		{name: "unclosed", src: `(a -> b`, err: `1:8: syntax error: found end of input, expected ")"`},
		{name: "no parenthesis", src: `a -> b`, err: `1:1: syntax error: found "a", expected "("`},
		{name: "empty", src: `()`, err: `1:2: syntax error: found ")", expected <source node type alias>`},
	})
	testProduction(t, (*parser).parseEndpointPairPointingRight, []productionCase{
		{name: "tilde", src: `(a ~ b)`, err: `1:4: syntax error: found "~", expected TO or "->"`},
	})
	testProduction(t, (*parser).parseEndpointPairPointingLeft, []productionCase{
		{name: "TO", src: `(a TO b)`, err: `1:4: syntax error: found "TO", expected "<-"`},
	})
	testProduction(t, (*parser).parseEndpointPairUndirected, []productionCase{
		{name: "arrow", src: `(a -> b)`, err: `1:4: syntax error: found "->", expected TO or "~"`},
	})
	testProduction(t, func(p *parser) (*ast.EndpointPairPhrase, error) { return p.parseEndpointPairPhrase(false) }, []productionCase{
		{name: "phrase", src: `connecting (a to b)`, want: `
			EndpointPairPhrase @1:1
			  Pair: EndpointPairPointingRight @1:12
			    Source: Identifier @1:13
			      Name: "a"
			      Form: regular
			    Connector: ConnectorPointingRight @1:15
			      To: true
			    Destination: Identifier @1:18
			      Name: "b"
			      Form: regular
		`},
		{name: "the pair's parentheses are one level", src: `CONNECTING (a ~ b)`, opts: []Option{MaxDepth(1)}, want: `
			EndpointPairPhrase @1:1
			  Pair: EndpointPairUndirected @1:12
			    Source: Identifier @1:13
			      Name: "a"
			      Form: regular
			    Connector: ConnectorUndirected @1:15
			    Destination: Identifier @1:17
			      Name: "b"
			      Form: regular
		`},
		{name: "no CONNECTING", src: `(a to b)`, err: `1:1: syntax error: found "(", expected CONNECTING`},
	})
}

func TestConnectorsAndAliases(t *testing.T) {
	testProduction(t, (*parser).parseConnectorPointingRight, []productionCase{
		{name: "TO", src: `TO`, want: `
			ConnectorPointingRight @1:1
			  To: true
		`},
		{name: "arrow", src: `->`, want: `
			ConnectorPointingRight @1:1
		`},
		{name: "tilde", src: `~`, err: `1:1: syntax error: found "~", expected TO or "->"`},
	})
	testProduction(t, (*parser).parseConnectorUndirected, []productionCase{
		{name: "TO", src: `to`, want: `
			ConnectorUndirected @1:1
			  To: true
		`},
		{name: "tilde", src: `~`, want: `
			ConnectorUndirected @1:1
		`},
		{name: "arrow", src: `->`, err: `1:1: syntax error: found "->", expected TO or "~"`},
	})
	testProduction(t, (*parser).parseSourceNodeTypeAlias, []productionCase{
		{name: "regular", src: `a`, want: `
			Identifier @1:1
			  Name: "a"
			  Form: regular
		`},
		{name: "delimited", src: "`a`", err: "1:1: syntax error: found \"`a`\", expected <source node type alias>"},
	})
	testProduction(t, (*parser).parseDestinationNodeTypeAlias, []productionCase{
		{name: "regular", src: `b`, want: `
			Identifier @1:1
			  Name: "b"
			  Form: regular
		`},
		{name: "reserved", src: `NULL`, err: `1:1: syntax error: found "NULL", expected <destination node type alias>`},
	})
}

// TestTypeConnectingWindow pins how a kinded TYPE CONNECTING ( is told apart
// within a fixed window (edgeTypeIsPattern): a phrase named TYPE when an
// identifier, a connector and an identifier follow the parenthesis, a pattern
// named CONNECTING otherwise, including when the connector keyword TO, which is
// not reserved, is a label or a property name in the reference's filler.
func TestTypeConnectingWindow(t *testing.T) {
	const pattern, phrase = "*ast.EdgeTypePattern", "*ast.EdgeTypePhrase"
	for _, c := range []struct{ src, want string }{
		{"DIRECTED EDGE TYPE CONNECTING (a -> b)", phrase},
		{"DIRECTED EDGE TYPE CONNECTING (a <- b)", phrase},
		{"DIRECTED EDGE TYPE CONNECTING (a TO b)", phrase},
		{"UNDIRECTED EDGE TYPE CONNECTING (a ~ b)", phrase},
		{"DIRECTED EDGE TYPE CONNECTING (a)-[=>]->(b)", pattern},
		{"DIRECTED EDGE TYPE CONNECTING ()-[=>]->(b)", pattern},
		{"DIRECTED EDGE TYPE CONNECTING (:TO)-[=>]->(b)", pattern},
		{"DIRECTED EDGE TYPE CONNECTING (LABEL TO)-[=>]->(b)", pattern},
		{"DIRECTED EDGE TYPE CONNECTING ({TO INT})-[=>]->(b)", pattern},
		// UUID is not reserved, so TO UUID is identifier, identifier: only
		// the parenthesis' first token, a brace, keeps this from the window
		// (review of PR #3270, round 2, finding 2).
		{"DIRECTED EDGE TYPE CONNECTING ({TO UUID})-[=>]->(b)", pattern},
		{"DIRECTED EDGE TYPE CONNECTING (:A {a INT})<-[=>]-(b)", pattern},
	} {
		p, err := newParser([]byte(c.src), nil)
		mustNoError(t, err)
		got, err := p.parseEdgeTypeSpecification()
		mustNoError(t, err, "%q", c.src)
		mustEqual(t, c.want, fmt.Sprintf("%T", got), "%q", c.src)
		mustEqual(t, tokEOF, p.tok().kind, "%q: read whole", c.src)
	}
}
