package parser

import "testing"

// Area LABEL's tests, and its registration with the ISO production gate
// (gate_test.go). Area LABEL owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "LABEL", bead: "gqlc-ie2fj.2.6", files: []string{"label.go"}, absentRatchet: 0})
}

func TestParseIsOrColon(t *testing.T) {
	testProduction(t, (*parser).parseIsOrColon, []productionCase{
		{name: "is", src: "IS", want: `
			IsOrColon @1:1
			  Keyword: true
		`},
		{name: "is in any case", src: " is", want: `
			IsOrColon @1:2
			  Keyword: true
		`},
		{name: "colon", src: ":", want: `IsOrColon @1:1`},
		{name: "double colon is not a colon", src: "::", err: `1:1: syntax error: found "::", expected IS or ":"`},
		{name: "word", src: "City", err: `1:1: syntax error: found "City", expected IS or ":"`},
		{name: "end", src: "", err: `1:1: syntax error: found end of input, expected IS or ":"`},
	})
}

func TestParseLabelSetPhrase(t *testing.T) {
	testProduction(t, (*parser).parseLabelSetPhrase, []productionCase{
		{name: "label", src: "LABEL City", want: `
			LabelSetPhraseLabel @1:1
			  Name: Identifier @1:7
			    Name: "City"
			    Form: regular
		`},
		{name: "label named label", src: "label LABEL", want: `
			LabelSetPhraseLabel @1:1
			  Name: Identifier @1:7
			    Name: "LABEL"
			    Form: regular
		`},
		{name: "label delimited", src: "LABEL `my city`", want: `
			LabelSetPhraseLabel @1:1
			  Name: Identifier @1:7
			    Name: "my city"
			    Form: accent-quoted
		`},
		{name: "labels", src: "LABELS City & Place", want: `
			LabelSetPhraseLabels @1:1
			  Labels: LabelSetSpecification @1:8
			    Names: [2]
			      [0] Identifier @1:8
			        Name: "City"
			        Form: regular
			      [1] Identifier @1:15
			        Name: "Place"
			        Form: regular
		`},
		{name: "labels one", src: "LABELS City", want: `
			LabelSetPhraseLabels @1:1
			  Labels: LabelSetSpecification @1:8
			    Names: [1]
			      [0] Identifier @1:8
			        Name: "City"
			        Form: regular
		`},
		{name: "colon", src: ":City&Place", want: `
			LabelSetPhraseIsOrColon @1:1
			  IsOrColon: IsOrColon @1:1
			  Labels: LabelSetSpecification @1:2
			    Names: [2]
			      [0] Identifier @1:2
			        Name: "City"
			        Form: regular
			      [1] Identifier @1:7
			        Name: "Place"
			        Form: regular
		`},
		{name: "is", src: "IS City", want: `
			LabelSetPhraseIsOrColon @1:1
			  IsOrColon: IsOrColon @1:1
			    Keyword: true
			  Labels: LabelSetSpecification @1:4
			    Names: [1]
			      [0] Identifier @1:4
			        Name: "City"
			        Form: regular
		`},
		{name: "label takes one name", src: "LABEL City & Place", err: `1:12: syntax error: found "&", expected end of input`},
		{name: "label without name", src: "LABEL", err: `1:6: syntax error: found end of input, expected <label name>`},
		{name: "label reserved word", src: "LABEL NULL", err: `1:7: syntax error: found "NULL", expected <label name>`},
		{name: "labels without names", src: "LABELS {", err: `1:8: syntax error: found "{", expected <label name>`},
		{name: "colon without names", src: ": ", err: `1:3: syntax error: found end of input, expected <label name>`},
		{name: "not a phrase", src: "City", err: `1:1: syntax error: found "City", expected LABEL, LABELS, IS or ":"`},
		{name: "double colon", src: "::City", err: `1:1: syntax error: found "::", expected LABEL, LABELS, IS or ":"`},
	})
}

func TestParseLabelSetSpecification(t *testing.T) {
	testProduction(t, (*parser).parseLabelSetSpecification, []productionCase{
		{name: "three, repeats kept", src: "A & \"b\" & A", want: `
			LabelSetSpecification @1:1
			  Names: [3]
			    [0] Identifier @1:1
			      Name: "A"
			      Form: regular
			    [1] Identifier @1:5
			      Name: "b"
			      Form: double-quoted
			    [2] Identifier @1:11
			      Name: "A"
			      Form: regular
		`},
		{name: "trailing ampersand", src: "A &", err: `1:4: syntax error: found end of input, expected <label name>`},
		{name: "leading ampersand", src: "& A", err: `1:1: syntax error: found "&", expected <label name>`},
		{name: "double ampersand", src: "A && B", err: `1:4: syntax error: found "&", expected <label name>`},
		{name: "bar is not ampersand", src: "A | B", err: `1:3: syntax error: found "|", expected end of input`},
		{name: "comma is not ampersand", src: "A, B", err: `1:2: syntax error: found ",", expected end of input`},
	})
}

// The rows below end inside area LABEL, before any property type reaches area
// STMT's <typed> or area VPRE's <value type>. The rows of
// TestParsePropertyTypesAcrossAreas run on into those areas and pin the whole
// tree, the value type under each property type included.
func TestParsePropertyTypesSpecification(t *testing.T) {
	testProduction(t, (*parser).parsePropertyTypesSpecification, []productionCase{
		{name: "empty", src: "{}", want: `PropertyTypesSpecification @1:1`},
		{name: "empty spaced", src: "{ \n }", want: `PropertyTypesSpecification @1:1`},
		{name: "no brace", src: "name STRING", err: `1:1: syntax error: found "name", expected "{"`},
		{name: "unclosed", src: "{", err: `1:2: syntax error: found end of input, expected <property type> or "}"`},
		{name: "leading comma", src: "{, a STRING}", err: `1:2: syntax error: found ",", expected <property type> or "}"`},
		{name: "reserved name", src: "{NULL STRING}", err: `1:2: syntax error: found "NULL", expected <property type> or "}"`},
		{name: "brackets", src: "[]", err: `1:1: syntax error: found "[", expected "{"`},
	})
}

func TestParsePropertyTypesAcrossAreas(t *testing.T) {
	testProduction(t, (*parser).parsePropertyTypesSpecification, []productionCase{
		{name: "one", src: "{name STRING}", want: `
			PropertyTypesSpecification @1:1
			  List: PropertyTypeList @1:2
			    Types: [1]
			      [0] PropertyType @1:2
			        Name: Identifier @1:2
			          Name: "name"
			          Form: regular
			        Type: CharacterStringType @1:7
			          Name: "STRING"
		`},
		{name: "double colon", src: "{ age :: INT }", want: `
			PropertyTypesSpecification @1:1
			  List: PropertyTypeList @1:3
			    Types: [1]
			      [0] PropertyType @1:3
			        Name: Identifier @1:3
			          Name: "age"
			          Form: regular
			        Typed: Typed @1:7
			        Type: SignedBinaryExactNumericType @1:10
			          Name: "INT"
		`},
		{name: "typed keyword", src: "{`a b` typed INT}", want: `
			PropertyTypesSpecification @1:1
			  List: PropertyTypeList @1:2
			    Types: [1]
			      [0] PropertyType @1:2
			        Name: Identifier @1:2
			          Name: "a b"
			          Form: accent-quoted
			        Typed: Typed @1:8
			          Keyword: true
			        Type: SignedBinaryExactNumericType @1:14
			          Name: "INT"
		`},
		{name: "two", src: "{a STRING, b :: INT}", want: `
			PropertyTypesSpecification @1:1
			  List: PropertyTypeList @1:2
			    Types: [2]
			      [0] PropertyType @1:2
			        Name: Identifier @1:2
			          Name: "a"
			          Form: regular
			        Type: CharacterStringType @1:4
			          Name: "STRING"
			      [1] PropertyType @1:12
			        Name: Identifier @1:12
			          Name: "b"
			          Form: regular
			        Typed: Typed @1:14
			        Type: SignedBinaryExactNumericType @1:17
			          Name: "INT"
		`},
		{name: "missing comma", src: "{a STRING b INT}", err: `1:11: syntax error: found "b", expected "," or "}"`},
		{name: "trailing comma", src: "{a STRING,}", err: `1:11: syntax error: found "}", expected <property name>`},
		{name: "unclosed", src: "{a STRING", err: `1:10: syntax error: found end of input, expected "," or "}"`},
		{name: "name without type", src: "{a}", err: `1:3: syntax error: found "}", expected <value type>`},
	})
	// Each production reaches area VPRE the same way when parsed on its own.
	testProduction(t, (*parser).parsePropertyTypeList, []productionCase{
		{name: "list", src: "a STRING", want: `
			PropertyTypeList @1:1
			  Types: [1]
			    [0] PropertyType @1:1
			      Name: Identifier @1:1
			        Name: "a"
			        Form: regular
			      Type: CharacterStringType @1:3
			        Name: "STRING"
		`},
	})
	testProduction(t, (*parser).parsePropertyType, []productionCase{
		{name: "type", src: "a STRING", want: `
			PropertyType @1:1
			  Name: Identifier @1:1
			    Name: "a"
			    Form: regular
			  Type: CharacterStringType @1:3
			    Name: "STRING"
		`},
	})
	testProduction(t, (*parser).parsePropertyValueType, []productionCase{
		{name: "value type", src: "STRING", want: `
			CharacterStringType @1:1
			  Name: "STRING"
		`},
	})
}

func TestParsePropertyTypeErrors(t *testing.T) {
	testProduction(t, (*parser).parsePropertyType, []productionCase{
		{name: "reserved name", src: "NULL STRING", err: `1:1: syntax error: found "NULL", expected <property name>`},
		{name: "empty", src: "", err: `1:1: syntax error: found end of input, expected <property name>`},
	})
	testProduction(t, (*parser).parsePropertyTypeList, []productionCase{
		{name: "empty", src: "", err: `1:1: syntax error: found end of input, expected <property name>`},
	})
}

// The brace of a <property types specification> counts one level of nesting
// for MaxDepth, and gives it back when it closes.
func TestPropertyTypesSpecificationDepth(t *testing.T) {
	p := mustParser(t, "{ }", MaxDepth(1))
	_, err := p.parsePropertyTypesSpecification()
	mustNoError(t, err)
	mustEqual(t, 0, p.depth, "the closing brace gives its level back")

	p = mustParser(t, "(\n {}", MaxDepth(1))
	mustNoError(t, p.openBracket("("))
	_, err = p.parsePropertyTypesSpecification()
	mustErrorIs(t, err, ErrTooDeep)
	mustErrorText(t, err, `2:2: syntax error: brackets nested too deep: found "{"`)
}
