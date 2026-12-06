package parser

import (
	"testing"
)

// Area NODE's tests, and its registration with the ISO production gate
// (gate_test.go). Area NODE owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "NODE", bead: "gqlc-ie2fj.2.4", files: []string{"node.go"}, absentRatchet: 0})
}

// The golden rows below end inside area NODE, or in the foundation's names and
// <implies>. The rows further down that run on into area LABEL's <label set
// phrase> and <property types specification> are golden too: area LABEL has
// landed.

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
			  Filler: NodeTypeFillerKeyLabelSet @1:20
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
			  Filler: NodeTypePhraseFillerName @1:6
			    Name: Identifier @1:6
			      Name: "Person"
			      Form: regular
		`},
		{name: "phrase with TYPE and alias", src: "node type Person as p", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Type: true
			  Filler: NodeTypePhraseFillerName @1:11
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
			  Filler: NodeTypePhraseFillerName @1:8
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
			  Filler: NodeTypePhraseFillerName @1:6
			    Name: Identifier @1:6
			      Name: "TYPE"
			      Form: regular
		`},
		{name: "phrase named NODE", src: "NODE NODE", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Filler: NodeTypePhraseFillerName @1:6
			    Name: Identifier @1:6
			      Name: "NODE"
			      Form: regular
		`},
		{name: "phrase filler alone", src: "NODE =>", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Filler: NodeTypeFillerKeyLabelSet @1:6
			    Key: NodeTypeKeyLabelSet @1:6
			      Implies: Implies @1:6
		`},
		{name: "phrase name filler alias", src: "NODE TYPE P => AS p", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Type: true
			  Filler: NodeTypePhraseFillerName @1:11
			    Name: Identifier @1:11
			      Name: "P"
			      Form: regular
			    Filler: NodeTypeFillerKeyLabelSet @1:13
			      Key: NodeTypeKeyLabelSet @1:13
			        Implies: Implies @1:13
			  Alias: Identifier @1:19
			    Name: "p"
			    Form: regular
		`},
		{name: "phrase named LABEL", src: "NODE LABEL", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Filler: NodeTypePhraseFillerName @1:6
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
			  Filler: NodeTypeFillerKeyLabelSet @1:9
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
			NodeTypeFillerKeyLabelSet @1:1
			  Key: NodeTypeKeyLabelSet @1:1
			    Implies: Implies @1:1
		`},
		{name: "IMPLIES", src: "implies", want: `
			NodeTypeFillerKeyLabelSet @1:1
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
			NodeTypePhraseFillerName @1:1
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

// The rows below run on into area LABEL's <label set phrase> and <property
// types specification>. Each pins which reading of the non-reserved words
// (node.go) this area chose.

func TestNodeTypeSpecificationWithLabels(t *testing.T) {
	testProduction(t, (*parser).parseNodeTypeSpecification, []productionCase{
		{name: "pattern labels", src: "(:A)", want: `
			NodeTypePattern @1:1
			  Filler: NodeTypeLabelSet @1:2
			    LabelSet: LabelSetPhraseIsOrColon @1:2
			      IsOrColon: IsOrColon @1:2
			      Labels: LabelSetSpecification @1:3
			        Names: [1]
			          [0] Identifier @1:3
			            Name: "A"
			            Form: regular
		`},
		{name: "pattern LABEL is a phrase", src: "(LABEL x)", want: `
			NodeTypePattern @1:1
			  Filler: NodeTypeLabelSet @1:2
			    LabelSet: LabelSetPhraseLabel @1:2
			      Name: Identifier @1:8
			        Name: "x"
			        Form: regular
		`},
		{name: "pattern alias LABEL then phrase", src: "(LABEL LABEL x)", want: `
			NodeTypePattern @1:1
			  Alias: Identifier @1:2
			    Name: "LABEL"
			    Form: regular
			  Filler: NodeTypeLabelSet @1:8
			    LabelSet: LabelSetPhraseLabel @1:8
			      Name: Identifier @1:14
			        Name: "x"
			        Form: regular
		`},
		{name: "pattern alias LABELS then colon", src: "(LABELS :A)", want: `
			NodeTypePattern @1:1
			  Alias: Identifier @1:2
			    Name: "LABELS"
			    Form: regular
			  Filler: NodeTypeLabelSet @1:9
			    LabelSet: LabelSetPhraseIsOrColon @1:9
			      IsOrColon: IsOrColon @1:9
			      Labels: LabelSetSpecification @1:10
			        Names: [1]
			          [0] Identifier @1:10
			            Name: "A"
			            Form: regular
		`},
		{name: "pattern property types", src: "(n {})", want: `
			NodeTypePattern @1:1
			  Alias: Identifier @1:2
			    Name: "n"
			    Form: regular
			  Filler: NodeTypePropertyTypes @1:4
			    PropertyTypes: PropertyTypesSpecification @1:4
		`},
		{name: "pattern key and content", src: "(n IS A => {})", want: `
			NodeTypePattern @1:1
			  Alias: Identifier @1:2
			    Name: "n"
			    Form: regular
			  Filler: NodeTypeFillerKeyLabelSet @1:4
			    Key: NodeTypeKeyLabelSet @1:4
			      LabelSet: LabelSetPhraseIsOrColon @1:4
			        IsOrColon: IsOrColon @1:4
			          Keyword: true
			        Labels: LabelSetSpecification @1:7
			          Names: [1]
			            [0] Identifier @1:7
			              Name: "A"
			              Form: regular
			      Implies: Implies @1:9
			    ImpliedContent: NodeTypePropertyTypes @1:12
			      PropertyTypes: PropertyTypesSpecification @1:12
		`},
		{name: "pattern labels then properties", src: "(:A {})", want: `
			NodeTypePattern @1:1
			  Filler: NodeTypeImpliedContentLabelSet @1:2
			    LabelSet: NodeTypeLabelSet @1:2
			      LabelSet: LabelSetPhraseIsOrColon @1:2
			        IsOrColon: IsOrColon @1:2
			        Labels: LabelSetSpecification @1:3
			          Names: [1]
			            [0] Identifier @1:3
			              Name: "A"
			              Form: regular
			    PropertyTypes: NodeTypePropertyTypes @1:5
			      PropertyTypes: PropertyTypesSpecification @1:5
		`},
		{name: "pattern head then properties", src: "NODE P (p {})", want: `
			NodeTypePattern @1:1
			  Synonym: NodeSynonym @1:1
			  Name: Identifier @1:6
			    Name: "P"
			    Form: regular
			  Alias: Identifier @1:9
			    Name: "p"
			    Form: regular
			  Filler: NodeTypePropertyTypes @1:11
			    PropertyTypes: PropertyTypesSpecification @1:11
		`},
		{name: "phrase TYPE then filler", src: "NODE TYPE {}", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Type: true
			  Filler: NodeTypePropertyTypes @1:11
			    PropertyTypes: PropertyTypesSpecification @1:11
		`},
		{name: "phrase TYPE then key", src: "NODE TYPE =>", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Type: true
			  Filler: NodeTypeFillerKeyLabelSet @1:11
			    Key: NodeTypeKeyLabelSet @1:11
			      Implies: Implies @1:11
		`},
		{name: "phrase TYPE then IMPLIES", src: "NODE TYPE IMPLIES", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Type: true
			  Filler: NodeTypeFillerKeyLabelSet @1:11
			    Key: NodeTypeKeyLabelSet @1:11
			      Implies: Implies @1:11
			        Keyword: true
		`},
		{name: "phrase named LABEL", src: "NODE LABEL :A", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Filler: NodeTypePhraseFillerName @1:6
			    Name: Identifier @1:6
			      Name: "LABEL"
			      Form: regular
			    Filler: NodeTypeLabelSet @1:12
			      LabelSet: LabelSetPhraseIsOrColon @1:12
			        IsOrColon: IsOrColon @1:12
			        Labels: LabelSetSpecification @1:13
			          Names: [1]
			            [0] Identifier @1:13
			              Name: "A"
			              Form: regular
		`},
		{name: "phrase LABEL is a phrase", src: "NODE LABEL x", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Filler: NodeTypeLabelSet @1:6
			    LabelSet: LabelSetPhraseLabel @1:6
			      Name: Identifier @1:12
			        Name: "x"
			        Form: regular
		`},
		{name: "phrase named LABEL then phrase", src: "NODE LABEL LABEL x", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Filler: NodeTypePhraseFillerName @1:6
			    Name: Identifier @1:6
			      Name: "LABEL"
			      Form: regular
			    Filler: NodeTypeLabelSet @1:12
			      LabelSet: LabelSetPhraseLabel @1:12
			        Name: Identifier @1:18
			          Name: "x"
			          Form: regular
		`},
		{name: "phrase TYPE then LABEL phrase", src: "NODE TYPE LABEL x", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			  Type: true
			  Filler: NodeTypeLabelSet @1:11
			    LabelSet: LabelSetPhraseLabel @1:11
			      Name: Identifier @1:17
			        Name: "x"
			        Form: regular
		`},
		{name: "phrase name labels alias", src: "VERTEX P :A AS p", want: `
			NodeTypePhrase @1:1
			  Synonym: NodeSynonym @1:1
			    Vertex: true
			  Filler: NodeTypePhraseFillerName @1:8
			    Name: Identifier @1:8
			      Name: "P"
			      Form: regular
			    Filler: NodeTypeLabelSet @1:10
			      LabelSet: LabelSetPhraseIsOrColon @1:10
			        IsOrColon: IsOrColon @1:10
			        Labels: LabelSetSpecification @1:11
			          Names: [1]
			            [0] Identifier @1:11
			              Name: "A"
			              Form: regular
			  Alias: Identifier @1:16
			    Name: "p"
			    Form: regular
		`},
		{name: "phrase alias after labels", src: "NODE :A AS", err: `1:11: syntax error: found end of input, expected <local node type alias>`},
	})
}

func TestNodeTypeFillerWithLabels(t *testing.T) {
	testProduction(t, (*parser).parseNodeTypeFiller, []productionCase{
		{name: "key then labels", src: "=> :A", want: `
			NodeTypeFillerKeyLabelSet @1:1
			  Key: NodeTypeKeyLabelSet @1:1
			    Implies: Implies @1:1
			  ImpliedContent: NodeTypeLabelSet @1:4
			    LabelSet: LabelSetPhraseIsOrColon @1:4
			      IsOrColon: IsOrColon @1:4
			      Labels: LabelSetSpecification @1:5
			        Names: [1]
			          [0] Identifier @1:5
			            Name: "A"
			            Form: regular
		`},
		{name: "properties alone", src: "{}", want: `
			NodeTypePropertyTypes @1:1
			  PropertyTypes: PropertyTypesSpecification @1:1
		`},
	})
	testProduction(t, (*parser).parseNodeTypeKeyLabelSet, []productionCase{
		{name: "labels then implies", src: "LABELS A =>", want: `
			NodeTypeKeyLabelSet @1:1
			  LabelSet: LabelSetPhraseLabels @1:1
			    Labels: LabelSetSpecification @1:8
			      Names: [1]
			        [0] Identifier @1:8
			          Name: "A"
			          Form: regular
			  Implies: Implies @1:10
		`},
	})
	testProduction(t, (*parser).parseNodeTypeImpliedContent, []productionCase{
		{name: "labels", src: ":A", want: `
			NodeTypeLabelSet @1:1
			  LabelSet: LabelSetPhraseIsOrColon @1:1
			    IsOrColon: IsOrColon @1:1
			    Labels: LabelSetSpecification @1:2
			      Names: [1]
			        [0] Identifier @1:2
			          Name: "A"
			          Form: regular
		`},
	})
	testProduction(t, (*parser).parseNodeTypeLabelSet, []productionCase{
		{name: "label set phrase", src: "IS A", want: `
			NodeTypeLabelSet @1:1
			  LabelSet: LabelSetPhraseIsOrColon @1:1
			    IsOrColon: IsOrColon @1:1
			      Keyword: true
			    Labels: LabelSetSpecification @1:4
			      Names: [1]
			        [0] Identifier @1:4
			          Name: "A"
			          Form: regular
		`},
	})
	testProduction(t, (*parser).parseNodeTypePropertyTypes, []productionCase{
		{name: "property types", src: "{}", want: `
			NodeTypePropertyTypes @1:1
			  PropertyTypes: PropertyTypesSpecification @1:1
		`},
	})
}
