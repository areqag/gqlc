package parser

import "testing"

// Area TEMP's tests, and its registration with the ISO production gate
// (gate_test.go). Area TEMP owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "TEMP", bead: "gqlc-ie2fj.6.14", files: []string{"temp.go"}, absentRatchet: 0})
}

// tempRules runs the test with area TEMP's rules and the engine's test
// primaries and postfix forms: a word, a parenthesised expression, IS NULL and
// . name (expr_test.go). Rows that
// read operands use it, so that they do not depend on the areas that own
// identifiers and parentheses.
func tempRules(t *testing.T) {
	t.Helper()
	withRules(t, []primaryRule{wordPrimary, parenPrimary, datetimeValueFunctionRule, durationFunctionRule, datetimeSubtractionRule}, []postfixRule{isNull, dotName})
}

// TestTEMPOperandSets holds the engine to ISO's operands for the datetime and
// duration operators, with area TEMP's rules registered. <datetime
// subtraction> is a <duration value expression> and nothing tighter, so it is
// the left operand of + or -, or a comparison's, but never the right operand
// of + or -, an operand of * or /, a sign's or ||'s, unless parenthesised. A
// datetime value expression is a primary or a sum, never a sign or a product.
// An empty err is a row that parses as a whole <value expression>.
func TestTEMPOperandSets(t *testing.T) {
	tempRules(t)
	for _, c := range []struct{ src, err string }{
		{src: "DURATION_BETWEEN(a, b) + d"},
		{src: "DURATION_BETWEEN(a, b) - d - e"},
		{src: "DURATION_BETWEEN(a, b) = d"},
		{src: "d = DURATION_BETWEEN(a, b)"},
		{src: "(DURATION_BETWEEN(a, b)) * x"},
		{src: "x * (DURATION_BETWEEN(a, b))"},
		{src: "- (DURATION_BETWEEN(a, b))"},
		{src: "CURRENT_DATE + x * y"},
		{src: "x * - CURRENT_TIME"},
		{src: "- LOCAL_TIME"},
		{src: "DURATION_BETWEEN(a - x, b + y)"},
		{src: "DURATION_BETWEEN((-a), (b * x))"},
		// DATE opens area TEMP's function only before a parenthesis: before a
		// string it is area LIT's <date literal>, which these rules leave out.
		{src: "DATE 'x'", err: `1:1: syntax error: found "DATE", expected <value expression primary>`},
		{src: "DURATION 'P1D'", err: `1:1: syntax error: found "DURATION", expected <value expression primary>`},
		// A datetime or duration value function is a primary of its type but
		// not a <value expression primary>, unless parenthesised.
		{src: "(CURRENT_DATE) IS NULL"},
		{src: "(LOCAL_TIME).x"},
		{src: "NOT (CURRENT_DATE = d)"},
		{src: "CURRENT_DATE IS NULL", err: `1:14: syntax error: found "IS", expected end of input`},
		{src: "LOCAL_TIME IS NULL", err: `1:12: syntax error: found "IS", expected end of input`},
		{src: "CURRENT_DATE.x", err: `1:13: syntax error: found ".", expected end of input`},
		{src: "(DURATION('P1D')) IS NULL"},
		{src: "(DURATION('P1D')).x"},
		{src: "DURATION('P1D') IS NULL", err: `1:17: syntax error: found "IS", expected end of input`},
		{src: "DURATION('P1D').x", err: `1:16: syntax error: found ".", expected end of input`},
		{src: "NOT DURATION('P1D')", err: `1:20: syntax error: found end of input`},
		{src: "NOT CURRENT_DATE", err: `1:17: syntax error: found end of input`},
		{src: "d + DURATION_BETWEEN(a, b)", err: `1:5: syntax error: found "DURATION_BETWEEN", expected <value expression primary>`},
		{src: "d * DURATION_BETWEEN(a, b)", err: `1:5: syntax error: found "DURATION_BETWEEN", expected <value expression primary>`},
		{src: "DURATION_BETWEEN(a, b) * x", err: `1:24: syntax error: found "*"`},
		{src: "DURATION_BETWEEN(a, b) / x", err: `1:24: syntax error: found "/"`},
		{src: "- DURATION_BETWEEN(a, b)", err: `1:3: syntax error: found "DURATION_BETWEEN", expected <value expression primary>`},
		{src: "DURATION_BETWEEN(a, b) || d", err: `1:24: syntax error: found "||"`},
		{src: "NOT DURATION_BETWEEN(a, b)", err: `1:27: syntax error: found end of input`},
		{src: "NOT DURATION_BETWEEN(a, b) = d"},
		{src: "DURATION_BETWEEN(-a, b)", err: `1:20: syntax error: found ",", expected "+"`},
		{src: "DURATION_BETWEEN(a * x, b)", err: `1:23: syntax error: found ",", expected "+"`},
		{src: "DURATION_BETWEEN(a, b / x)", err: `1:26: syntax error: found ")", expected "+"`},
		// A <datetime subtraction> is no <datetime value expression>, though
		// one plus a <datetime primary> is.
		{src: "DURATION_BETWEEN(DURATION_BETWEEN(a, b) + c, d)"},
		{src: "DURATION_BETWEEN(a, DURATION_BETWEEN(b, c) + d - e)"},
		{src: "DURATION_BETWEEN(DURATION_BETWEEN(a, b), c)", err: `1:40: syntax error: found ",", expected "+"`},
		{src: "DURATION_BETWEEN(a, DURATION_BETWEEN(b, c))", err: `1:43: syntax error: found ")", expected "+"`},
		{src: "DURATION_BETWEEN(DURATION_BETWEEN(a, b) - c, d)", err: `1:44: syntax error: found ",", expected "+"`},
		{src: "DURATION_BETWEEN(DURATION_BETWEEN(a, b) - c - e, d)", err: `1:48: syntax error: found ",", expected "+"`},
		// A duration plus a <datetime primary> is a datetime, and a
		// parenthesised term is a primary, but an unparenthesised product or
		// signed operand is not one.
		{src: "DURATION_BETWEEN(DURATION_BETWEEN(a, b) + (x * y), d)"},
		{src: "DURATION_BETWEEN(DURATION_BETWEEN(a, b) + (- y), d)"},
		{src: "DURATION_BETWEEN(DURATION_BETWEEN(a, b) + c + x * y, d)"},
		{src: "DURATION_BETWEEN(DURATION_BETWEEN(a, b) - c + d, e)"},
		{src: "DURATION_BETWEEN(c + x * y, d)"},
		{src: "DURATION_BETWEEN(x * y + c, d)"},
		{src: "DURATION_BETWEEN(- y + c, d)"},
		{src: "DURATION_BETWEEN(DURATION_BETWEEN(a, b) + x * y, d)", err: `1:48: syntax error: found ",", expected "+"`},
		{src: "DURATION_BETWEEN(DURATION_BETWEEN(a, b) + - y, d)", err: `1:46: syntax error: found ",", expected "+"`},
		{src: "DURATION_BETWEEN(DURATION_BETWEEN(a, b) - c + x * y, d)", err: `1:52: syntax error: found ",", expected "+"`},
		{src: "DURATION_BETWEEN(x * y - c, d)", err: `1:27: syntax error: found ",", expected "+"`},
		{src: "DURATION_BETWEEN(x * y, d)", err: `1:23: syntax error: found ",", expected "+"`},
		{src: "DURATION_BETWEEN(a, DURATION_BETWEEN(b, c) * x)", err: `1:44: syntax error: found "*", expected "+"`},
	} {
		t.Run(c.src, func(t *testing.T) {
			p, err := newParser([]byte(c.src), nil)
			mustNoError(t, err)
			_, err = p.expression(setValueExpression)
			err = p.finish(err)
			if err == nil && !p.atEOF() {
				err = p.unexpected("end of input")
			}
			if c.err == "" {
				mustNoError(t, err)
				return
			}
			mustErrorText(t, err, c.err)
		})
	}
}

// TestTEMPRulesRegistered holds that area TEMP's rules are the engine's, so
// its functions parse as value expressions with no test rules swapped in.
func TestTEMPRulesRegistered(t *testing.T) {
	testProduction(t, parseExpression, []productionCase{
		{name: "date function", src: "CURRENT_DATE", want: `
			DateFunction @1:1
			  Name: "CURRENT_DATE"
		`},
		{name: "datetime subtraction", src: "DURATION_BETWEEN(CURRENT_DATE, LOCAL_TIMESTAMP) DAY TO SECOND", want: `
			DatetimeSubtraction @1:1
			  Parameters: DatetimeSubtractionParameters @1:18
			    First: DateFunction @1:18
			      Name: "CURRENT_DATE"
			    Second: LocaldatetimeFunction @1:32
			      Name: "LOCAL_TIMESTAMP"
			  Qualifier: TemporalDurationQualifier @1:49
			    Name: "DAY TO SECOND"
		`},
		{
			name: "duration function", src: "DURATION({})",
			want: `
				DurationFunction @1:1
				  Parameters: RecordConstructor @1:10
				    Fields: FieldsSpecification @1:10
			`,
		},
	})
}

func TestParseDatetimeValueExpression(t *testing.T) {
	tempRules(t)
	testProduction(t, (*parser).parseDatetimeValueExpression, []productionCase{
		{name: "primary", src: "LOCAL_DATETIME()", want: `
			LocaldatetimeFunction @1:1
			  Name: "LOCAL_DATETIME"
		`},
		// The sum starts at the left parenthesis (bd gqlc-ie2fj.6.9.1).
		{name: "a parenthesized duration plus a datetime", src: "(d) + CURRENT_DATE", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: testPrimary @1:2
			    UnaryExpression: UnaryExpression @1:2
			      Operator: "d"
			  Right: DateFunction @1:7
			    Name: "CURRENT_DATE"
		`},
		{name: "plus a duration term", src: "CURRENT_DATE + d * x", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: DateFunction @1:1
			    Name: "CURRENT_DATE"
			  Right: BinaryExpression @1:16
			    Operator: "*"
			    Left: testPrimary @1:16
			      UnaryExpression: UnaryExpression @1:16
			        Operator: "d"
			    Right: testPrimary @1:20
			      UnaryExpression: UnaryExpression @1:20
			        Operator: "x"
		`},
		{name: "a duration plus a primary", src: "d + CURRENT_DATE", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: testPrimary @1:1
			    UnaryExpression: UnaryExpression @1:1
			      Operator: "d"
			  Right: DateFunction @1:5
			    Name: "CURRENT_DATE"
		`},
		{name: "left to right", src: "a - d - e", want: `
			BinaryExpression @1:1
			  Operator: "-"
			  Left: BinaryExpression @1:1
			    Operator: "-"
			    Left: testPrimary @1:1
			      UnaryExpression: UnaryExpression @1:1
			        Operator: "a"
			    Right: testPrimary @1:5
			      UnaryExpression: UnaryExpression @1:5
			        Operator: "d"
			  Right: testPrimary @1:9
			    UnaryExpression: UnaryExpression @1:9
			      Operator: "e"
		`},
		{name: "a sign is not one", src: "- CURRENT_DATE", err: `1:15: syntax error: found end of input, expected "+"`},
		{name: "a product is not one", src: "a * x", err: `1:6: syntax error: found end of input, expected "+"`},
		{name: "a subtraction is not one", src: "DURATION_BETWEEN(a, b)", err: `1:23: syntax error: found end of input, expected "+"`},
		{name: "nor is a subtraction minus a term", src: "DURATION_BETWEEN(a, b) - d", err: `1:27: syntax error: found end of input, expected "+"`},
		{name: "a subtraction plus a primary is", src: "DURATION_BETWEEN(a, b) + c", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: DatetimeSubtraction @1:1
			    Parameters: DatetimeSubtractionParameters @1:18
			      First: testPrimary @1:18
			        UnaryExpression: UnaryExpression @1:18
			          Operator: "a"
			      Second: testPrimary @1:21
			        UnaryExpression: UnaryExpression @1:21
			          Operator: "b"
			  Right: testPrimary @1:26
			    UnaryExpression: UnaryExpression @1:26
			      Operator: "c"
		`},
		{name: "a comparison ends it", src: "a + d = b", err: `1:7: syntax error: found "=", expected end of input`},
	})
	testProduction(t, (*parser).parseDatetimeValueExpression1, []productionCase{
		{name: "1", src: "CURRENT_TIMESTAMP", want: `
			DatetimeFunction @1:1
			  Name: "CURRENT_TIMESTAMP"
		`},
	})
	testProduction(t, (*parser).parseDatetimeValueExpression2, []productionCase{
		{name: "2", src: "LOCAL_TIME", want: `
			LocaltimeFunction @1:1
		`},
	})
}

func TestParseDatetimePrimary(t *testing.T) {
	tempRules(t)
	testProduction(t, (*parser).parseDatetimePrimary, []productionCase{
		{name: "function", src: "CURRENT_TIME", want: `
			TimeFunction @1:1
			  Name: "CURRENT_TIME"
		`},
		{name: "parenthesised", src: "(a + d)", want: `
			BinaryExpression @1:2
			  Operator: "+"
			  Left: testPrimary @1:2
			    UnaryExpression: UnaryExpression @1:2
			      Operator: "a"
			  Right: testPrimary @1:6
			    UnaryExpression: UnaryExpression @1:6
			      Operator: "d"
		`},
		{name: "a sum is not one", src: "a + d", err: `1:3: syntax error: found "+", expected end of input`},
		{name: "a subtraction is not one", src: "DURATION_BETWEEN(a, b)", err: `1:1: syntax error: found "DURATION_BETWEEN", expected <value expression primary>`},
		{name: "a sign is not one", src: "- a", err: `1:1: syntax error: found "-", expected <value expression primary>`},
		{name: "a product is not one", src: "a * x", err: `1:3: syntax error: found "*", expected end of input`},
		{name: "a property of a function is not one", src: "CURRENT_DATE.x", err: `1:13: syntax error: found ".", expected end of input`},
	})
}

func TestParseDatetimeValueFunction(t *testing.T) {
	testProduction(t, (*parser).parseDatetimeValueFunction, []productionCase{
		{name: "CURRENT_DATE", src: "current_date", want: `
			DateFunction @1:1
			  Name: "CURRENT_DATE"
		`},
		{name: "DATE", src: "DATE()", want: `
			DateFunction @1:1
			  Name: "DATE"
		`},
		{name: "CURRENT_TIME", src: "CURRENT_TIME", want: `
			TimeFunction @1:1
			  Name: "CURRENT_TIME"
		`},
		{name: "ZONED_TIME", src: "ZONED_TIME ( )", want: `
			TimeFunction @1:1
			  Name: "ZONED_TIME"
		`},
		{name: "LOCAL_TIME", src: "LOCAL_TIME", want: `
			LocaltimeFunction @1:1
		`},
		{name: "CURRENT_TIMESTAMP", src: "CURRENT_TIMESTAMP", want: `
			DatetimeFunction @1:1
			  Name: "CURRENT_TIMESTAMP"
		`},
		{name: "ZONED_DATETIME", src: "ZONED_DATETIME()", want: `
			DatetimeFunction @1:1
			  Name: "ZONED_DATETIME"
		`},
		{name: "LOCAL_TIMESTAMP", src: "LOCAL_TIMESTAMP", want: `
			LocaldatetimeFunction @1:1
			  Name: "LOCAL_TIMESTAMP"
		`},
		{name: "LOCAL_DATETIME", src: "LOCAL_DATETIME()", want: `
			LocaldatetimeFunction @1:1
			  Name: "LOCAL_DATETIME"
		`},
		{name: "a type keyword is not one", src: "TIME", err: `1:1: syntax error: found "TIME", expected <datetime value function>`},
		{name: "DURATION is not one", src: "DURATION('P1D')", err: `1:1: syntax error: found "DURATION", expected <datetime value function>`},
	})
}

func TestParseDateFunction(t *testing.T) {
	testProduction(t, (*parser).parseDateFunction, []productionCase{
		{name: "current", src: "CURRENT_DATE", want: `
			DateFunction @1:1
			  Name: "CURRENT_DATE"
		`},
		{name: "no parameters", src: "DATE()", want: `
			DateFunction @1:1
			  Name: "DATE"
		`},
		{
			name: "a date string", src: "DATE('2024-01-01')",
			want: `
				DateFunction @1:1
				  Name: "DATE"
				  Parameters: DateString @1:6
				    Literal: CharacterStringLiteral @1:6
				      Value: "2024-01-01"
				      Quote: single-quoted
			`,
		},
		{
			name: "a record", src: "DATE({})",
			want: `
				DateFunction @1:1
				  Name: "DATE"
				  Parameters: RecordConstructor @1:6
				    Fields: FieldsSpecification @1:6
			`,
		},
		{name: "DATE needs its parentheses", src: "DATE", err: `1:5: syntax error: found end of input, expected "("`},
		{name: "CURRENT_DATE takes none", src: "CURRENT_DATE()", err: `1:13: syntax error: found "(", expected end of input`},
		{name: "unclosed", src: "DATE(", err: `1:6: syntax error: found end of input, expected <date function parameters>`},
		{name: "a number is no parameter", src: "DATE(1)", err: `1:6: syntax error: found "1", expected <date function parameters>`},
		{name: "another function", src: "CURRENT_TIME", err: `1:1: syntax error: found "CURRENT_TIME", expected CURRENT_DATE or DATE`},
	})
}

func TestParseTimeFunction(t *testing.T) {
	testProduction(t, (*parser).parseTimeFunction, []productionCase{
		{name: "current", src: "CURRENT_TIME", want: `
			TimeFunction @1:1
			  Name: "CURRENT_TIME"
		`},
		{name: "no parameters", src: "ZONED_TIME()", want: `
			TimeFunction @1:1
			  Name: "ZONED_TIME"
		`},
		{
			name: "a time string", src: "ZONED_TIME('12:00:00+01:00')",
			want: `
				TimeFunction @1:1
				  Name: "ZONED_TIME"
				  Parameters: TimeString @1:12
				    Literal: CharacterStringLiteral @1:12
				      Value: "12:00:00+01:00"
				      Quote: single-quoted
			`,
		},
		{name: "ZONED_TIME needs its parentheses", src: "ZONED_TIME", err: `1:11: syntax error: found end of input, expected "("`},
		{name: "another function", src: "LOCAL_TIME", err: `1:1: syntax error: found "LOCAL_TIME", expected CURRENT_TIME or ZONED_TIME`},
	})
}

func TestParseLocaltimeFunction(t *testing.T) {
	testProduction(t, (*parser).parseLocaltimeFunction, []productionCase{
		{name: "bare", src: "LOCAL_TIME", want: `
			LocaltimeFunction @1:1
		`},
		{name: "empty parentheses", src: "LOCAL_TIME()", want: `
			LocaltimeFunction @1:1
			  Parenthesized: true
		`},
		{
			name: "a record", src: "LOCAL_TIME(RECORD {})",
			want: `
				LocaltimeFunction @1:1
				  Parenthesized: true
				  Parameters: RecordConstructor @1:12
				    Record: true
				    Fields: FieldsSpecification @1:19
			`,
		},
		{
			name: "a double-quoted time string", src: `LOCAL_TIME("12:00")`,
			want: `
				LocaltimeFunction @1:1
				  Parenthesized: true
				  Parameters: TimeString @1:12
				    Literal: CharacterStringLiteral @1:12
				      Value: "12:00"
				      Quote: double-quoted
			`,
		},
		{name: "unclosed", src: "LOCAL_TIME(", err: `1:12: syntax error: found end of input, expected <time function parameters>`},
		{name: "a name is no parameter", src: "LOCAL_TIME(x)", err: `1:12: syntax error: found "x", expected <time function parameters>`},
		{name: "another function", src: "CURRENT_TIME", err: `1:1: syntax error: found "CURRENT_TIME", expected LOCAL_TIME`},
	})
}

func TestParseDatetimeFunction(t *testing.T) {
	testProduction(t, (*parser).parseDatetimeFunction, []productionCase{
		{name: "current", src: "CURRENT_TIMESTAMP", want: `
			DatetimeFunction @1:1
			  Name: "CURRENT_TIMESTAMP"
		`},
		{name: "no parameters", src: "ZONED_DATETIME()", want: `
			DatetimeFunction @1:1
			  Name: "ZONED_DATETIME"
		`},
		{
			name: "a datetime string", src: "ZONED_DATETIME('2024-01-01T12:00:00Z')",
			want: `
				DatetimeFunction @1:1
				  Name: "ZONED_DATETIME"
				  Parameters: DatetimeString @1:16
				    Literal: CharacterStringLiteral @1:16
				      Value: "2024-01-01T12:00:00Z"
				      Quote: single-quoted
			`,
		},
		{name: "two parameters", src: "ZONED_DATETIME({}, {})", err: `1:18: syntax error: found ",", expected ")"`},
		{name: "another function", src: "LOCAL_TIMESTAMP", err: `1:1: syntax error: found "LOCAL_TIMESTAMP", expected CURRENT_TIMESTAMP or ZONED_DATETIME`},
	})
}

func TestParseLocaldatetimeFunction(t *testing.T) {
	testProduction(t, (*parser).parseLocaldatetimeFunction, []productionCase{
		{name: "current", src: "LOCAL_TIMESTAMP", want: `
			LocaldatetimeFunction @1:1
			  Name: "LOCAL_TIMESTAMP"
		`},
		{name: "no parameters", src: "LOCAL_DATETIME()", want: `
			LocaldatetimeFunction @1:1
			  Name: "LOCAL_DATETIME"
		`},
		{
			name: "a record", src: "LOCAL_DATETIME({})",
			want: `
				LocaldatetimeFunction @1:1
				  Name: "LOCAL_DATETIME"
				  Parameters: RecordConstructor @1:16
				    Fields: FieldsSpecification @1:16
			`,
		},
		{name: "LOCAL_TIMESTAMP takes none", src: "LOCAL_TIMESTAMP()", err: `1:16: syntax error: found "(", expected end of input`},
		{name: "another function", src: "CURRENT_TIMESTAMP", err: `1:1: syntax error: found "CURRENT_TIMESTAMP", expected LOCAL_TIMESTAMP or LOCAL_DATETIME`},
	})
}

func TestParseTemporalFunctionParameters(t *testing.T) {
	testProduction(t, (*parser).parseDateFunctionParameters, []productionCase{
		{
			name: "string", src: "'2024-01-01'",
			want: `
				DateString @1:1
				  Literal: CharacterStringLiteral @1:1
				    Value: "2024-01-01"
				    Quote: single-quoted
			`,
		},
		{
			name: "record", src: "RECORD {}",
			want: `
				RecordConstructor @1:1
				  Record: true
				  Fields: FieldsSpecification @1:8
			`,
		},
		{name: "neither", src: "x", err: `1:1: syntax error: found "x", expected <date function parameters>`},
	})
	testProduction(t, (*parser).parseTimeFunctionParameters, []productionCase{
		{
			name: "string", src: "'12:00'",
			want: `
				TimeString @1:1
				  Literal: CharacterStringLiteral @1:1
				    Value: "12:00"
				    Quote: single-quoted
			`,
		},
		{
			name: "record", src: "{}",
			want: `
				RecordConstructor @1:1
				  Fields: FieldsSpecification @1:1
			`,
		},
		{name: "neither", src: "12", err: `1:1: syntax error: found "12", expected <time function parameters>`},
	})
	testProduction(t, (*parser).parseDatetimeFunctionParameters, []productionCase{
		{
			name: "string", src: `"2024-01-01T12:00"`,
			want: `
				DatetimeString @1:1
				  Literal: CharacterStringLiteral @1:1
				    Value: "2024-01-01T12:00"
				    Quote: double-quoted
			`,
		},
		{
			name: "record", src: "{}",
			want: `
				RecordConstructor @1:1
				  Fields: FieldsSpecification @1:1
			`,
		},
		{name: "a byte string is not one", src: "X'00'", err: `1:1: syntax error: found "X'00'", expected <datetime function parameters>`},
	})
	testProduction(t, (*parser).parseDurationFunctionParameters, []productionCase{
		{
			name: "string", src: "'P1D'",
			want: `
				DurationString @1:1
				  Literal: CharacterStringLiteral @1:1
				    Value: "P1D"
				    Quote: single-quoted
			`,
		},
		{
			name: "record", src: "{}",
			want: `
				RecordConstructor @1:1
				  Fields: FieldsSpecification @1:1
			`,
		},
		{name: "a name is not one", src: "`P1D`", err: "1:1: syntax error: found \"`P1D`\", expected <duration function parameters>"},
	})
}

func TestParseDurationValueExpression(t *testing.T) {
	tempRules(t)
	testProduction(t, (*parser).parseDurationValueExpression, []productionCase{
		{name: "term", src: "d * x", want: `
			BinaryExpression @1:1
			  Operator: "*"
			  Left: testPrimary @1:1
			    UnaryExpression: UnaryExpression @1:1
			      Operator: "d"
			  Right: testPrimary @1:5
			    UnaryExpression: UnaryExpression @1:5
			      Operator: "x"
		`},
		{name: "sum", src: "d - - e", want: `
			BinaryExpression @1:1
			  Operator: "-"
			  Left: testPrimary @1:1
			    UnaryExpression: UnaryExpression @1:1
			      Operator: "d"
			  Right: UnaryExpression @1:5
			    Operator: "-"
			    Operand: testPrimary @1:7
			      UnaryExpression: UnaryExpression @1:7
			        Operator: "e"
		`},
		{name: "datetime subtraction", src: "DURATION_BETWEEN(a, b)", want: `
			DatetimeSubtraction @1:1
			  Parameters: DatetimeSubtractionParameters @1:18
			    First: testPrimary @1:18
			      UnaryExpression: UnaryExpression @1:18
			        Operator: "a"
			    Second: testPrimary @1:21
			      UnaryExpression: UnaryExpression @1:21
			        Operator: "b"
		`},
		{name: "a comparison ends it", src: "d = e", err: `1:3: syntax error: found "=", expected end of input`},
		{name: "a concatenation ends it", src: "d || e", err: `1:3: syntax error: found "||", expected end of input`},
	})
	testProduction(t, (*parser).parseDurationValueExpression1, []productionCase{
		{name: "1", src: "d + e", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: testPrimary @1:1
			    UnaryExpression: UnaryExpression @1:1
			      Operator: "d"
			  Right: testPrimary @1:5
			    UnaryExpression: UnaryExpression @1:5
			      Operator: "e"
		`},
	})
}

func TestParseDurationAdditionAndSubtraction(t *testing.T) {
	tempRules(t)
	testProduction(t, (*parser).parseDurationAdditionAndSubtraction, []productionCase{
		{name: "plus", src: "d + e", want: `
			BinaryExpression @1:1
			  Operator: "+"
			  Left: testPrimary @1:1
			    UnaryExpression: UnaryExpression @1:1
			      Operator: "d"
			  Right: testPrimary @1:5
			    UnaryExpression: UnaryExpression @1:5
			      Operator: "e"
		`},
		{name: "a subtraction minus a term", src: "DURATION_BETWEEN(a, b) - e", want: `
			BinaryExpression @1:1
			  Operator: "-"
			  Left: DatetimeSubtraction @1:1
			    Parameters: DatetimeSubtractionParameters @1:18
			      First: testPrimary @1:18
			        UnaryExpression: UnaryExpression @1:18
			          Operator: "a"
			      Second: testPrimary @1:21
			        UnaryExpression: UnaryExpression @1:21
			          Operator: "b"
			  Right: testPrimary @1:26
			    UnaryExpression: UnaryExpression @1:26
			      Operator: "e"
		`},
		{name: "a primary is not one", src: "d", err: `1:2: syntax error: found end of input`},
		{name: "a term is not one", src: "d * e", err: `1:6: syntax error: found end of input`},
		{name: "a subtraction alone is not one", src: "DURATION_BETWEEN(a, b)", err: `1:23: syntax error: found end of input, expected "+" or "-"`},
	})
}

func TestParseDatetimeSubtraction(t *testing.T) {
	testProduction(t, (*parser).parseDatetimeSubtraction, []productionCase{
		{name: "no qualifier", src: "DURATION_BETWEEN(CURRENT_DATE, DATE())", want: `
			DatetimeSubtraction @1:1
			  Parameters: DatetimeSubtractionParameters @1:18
			    First: DateFunction @1:18
			      Name: "CURRENT_DATE"
			    Second: DateFunction @1:32
			      Name: "DATE"
		`},
		{name: "YEAR TO MONTH", src: "duration_between(CURRENT_DATE, CURRENT_DATE) year to month", want: `
			DatetimeSubtraction @1:1
			  Parameters: DatetimeSubtractionParameters @1:18
			    First: DateFunction @1:18
			      Name: "CURRENT_DATE"
			    Second: DateFunction @1:32
			      Name: "CURRENT_DATE"
			  Qualifier: TemporalDurationQualifier @1:46
			    Name: "YEAR TO MONTH"
		`},
		{
			name: "a datetime string", src: "DURATION_BETWEEN(ZONED_DATETIME('2024-01-01T00:00Z'), CURRENT_TIMESTAMP)",
			want: `
				DatetimeSubtraction @1:1
				  Parameters: DatetimeSubtractionParameters @1:18
				    First: DatetimeFunction @1:18
				      Name: "ZONED_DATETIME"
				      Parameters: DatetimeString @1:33
				        Literal: CharacterStringLiteral @1:33
				          Value: "2024-01-01T00:00Z"
				          Quote: single-quoted
				    Second: DatetimeFunction @1:55
				      Name: "CURRENT_TIMESTAMP"
			`,
		},
		{name: "an incomplete qualifier", src: "DURATION_BETWEEN(CURRENT_DATE, CURRENT_DATE) DAY", err: `1:49: syntax error: found end of input, expected TO`},
		{name: "a mismatched qualifier", src: "DURATION_BETWEEN(CURRENT_DATE, CURRENT_DATE) DAY TO MONTH", err: `1:53: syntax error: found "MONTH", expected SECOND`},
		{name: "one parameter", src: "DURATION_BETWEEN(CURRENT_DATE)", err: `1:30: syntax error: found ")", expected ","`},
		{name: "no parentheses", src: "DURATION_BETWEEN", err: `1:17: syntax error: found end of input, expected "("`},
		{name: "unclosed", src: "DURATION_BETWEEN(CURRENT_DATE, CURRENT_DATE", err: `1:44: syntax error: found end of input, expected ")"`},
		{name: "not DURATION_BETWEEN", src: "DURATION", err: `1:1: syntax error: found "DURATION", expected DURATION_BETWEEN`},
	})
}

func TestParseDatetimeSubtractionParameters(t *testing.T) {
	tempRules(t)
	testProduction(t, (*parser).parseDatetimeSubtractionParameters, []productionCase{
		{name: "two sums", src: "a + d, b - e", want: `
			DatetimeSubtractionParameters @1:1
			  First: BinaryExpression @1:1
			    Operator: "+"
			    Left: testPrimary @1:1
			      UnaryExpression: UnaryExpression @1:1
			        Operator: "a"
			    Right: testPrimary @1:5
			      UnaryExpression: UnaryExpression @1:5
			        Operator: "d"
			  Second: BinaryExpression @1:8
			    Operator: "-"
			    Left: testPrimary @1:8
			      UnaryExpression: UnaryExpression @1:8
			        Operator: "b"
			    Right: testPrimary @1:12
			      UnaryExpression: UnaryExpression @1:12
			        Operator: "e"
		`},
		{name: "a sign is no datetime", src: "-a, b", err: `1:3: syntax error: found ",", expected "+"`},
		{name: "nor is a product", src: "a, b * x", err: `1:9: syntax error: found end of input, expected "+"`},
	})
}

func TestParseDurationTerm(t *testing.T) {
	tempRules(t)
	testProduction(t, (*parser).parseDurationTerm, []productionCase{
		{name: "factor", src: "- d", want: `
			UnaryExpression @1:1
			  Operator: "-"
			  Operand: testPrimary @1:3
			    UnaryExpression: UnaryExpression @1:3
			      Operator: "d"
		`},
		{name: "term times a duration factor", src: "x * - d", want: `
			BinaryExpression @1:1
			  Operator: "*"
			  Left: testPrimary @1:1
			    UnaryExpression: UnaryExpression @1:1
			      Operator: "x"
			  Right: UnaryExpression @1:5
			    Operator: "-"
			    Operand: testPrimary @1:7
			      UnaryExpression: UnaryExpression @1:7
			        Operator: "d"
		`},
		{name: "a sum ends it", src: "d + e", err: `1:3: syntax error: found "+", expected end of input`},
	})
	testProduction(t, (*parser).parseDurationTerm1, []productionCase{
		{name: "1", src: "d / x", want: `
			BinaryExpression @1:1
			  Operator: "/"
			  Left: testPrimary @1:1
			    UnaryExpression: UnaryExpression @1:1
			      Operator: "d"
			  Right: testPrimary @1:5
			    UnaryExpression: UnaryExpression @1:5
			      Operator: "x"
		`},
	})
	testProduction(t, (*parser).parseDurationTerm2, []productionCase{
		{name: "2", src: "d", want: `
			testPrimary @1:1
			  UnaryExpression: UnaryExpression @1:1
			    Operator: "d"
		`},
	})
}

func TestParseDurationFactor(t *testing.T) {
	tempRules(t)
	testProduction(t, (*parser).parseDurationFactor, []productionCase{
		{name: "signed", src: "+ d", want: `
			UnaryExpression @1:1
			  Operator: "+"
			  Operand: testPrimary @1:3
			    UnaryExpression: UnaryExpression @1:3
			      Operator: "d"
		`},
		{name: "one sign only", src: "- - d", err: `1:3: syntax error: found "-", expected <value expression primary>`},
		{name: "a product ends it", src: "d * x", err: `1:3: syntax error: found "*", expected end of input`},
	})
}

func TestParseDurationPrimary(t *testing.T) {
	tempRules(t)
	testProduction(t, (*parser).parseDurationPrimary, []productionCase{
		{
			name: "function", src: "DURATION({})",
			want: `
				DurationFunction @1:1
				  Parameters: RecordConstructor @1:10
				    Fields: FieldsSpecification @1:10
			`,
		},
		{name: "a sign is not one", src: "- d", err: `1:1: syntax error: found "-", expected <value expression primary>`},
	})
}

func TestParseDurationValueFunction(t *testing.T) {
	tempRules(t)
	testProduction(t, (*parser).parseDurationValueFunction, []productionCase{
		{
			name: "DURATION", src: "DURATION('P1Y2M')",
			want: `
				DurationFunction @1:1
				  Parameters: DurationString @1:10
				    Literal: CharacterStringLiteral @1:10
				      Value: "P1Y2M"
				      Quote: single-quoted
				    ISO8601: ISO8601Duration
				      Form: years and months
				      Years: "1"
				      Months: "2"
			`,
		},
		{name: "ABS", src: "ABS(d)", want: `
			DurationAbsoluteValueFunction @1:1
			  Operand: testPrimary @1:5
			    UnaryExpression: UnaryExpression @1:5
			      Operator: "d"
		`},
		{name: "neither", src: "DURATION_BETWEEN(a, b)", err: `1:1: syntax error: found "DURATION_BETWEEN", expected DURATION or ABS`},
	})
}

func TestParseDurationFunction(t *testing.T) {
	testProduction(t, (*parser).parseDurationFunction, []productionCase{
		{
			name: "record", src: "DURATION(RECORD {})",
			want: `
				DurationFunction @1:1
				  Parameters: RecordConstructor @1:10
				    Record: true
				    Fields: FieldsSpecification @1:17
			`,
		},
		{name: "parameters are required", src: "DURATION()", err: `1:10: syntax error: found ")", expected <duration function parameters>`},
		{name: "a type qualifier is no parameter", src: "DURATION(DAY TO SECOND)", err: `1:10: syntax error: found "DAY", expected <duration function parameters>`},
		{name: "no parentheses", src: "DURATION", err: `1:9: syntax error: found end of input, expected "("`},
	})
}

func TestParseDurationAbsoluteValueFunction(t *testing.T) {
	tempRules(t)
	testProduction(t, (*parser).parseDurationAbsoluteValueFunction, []productionCase{
		{name: "subtraction", src: "ABS(DURATION_BETWEEN(a, b))", want: `
			DurationAbsoluteValueFunction @1:1
			  Operand: DatetimeSubtraction @1:5
			    Parameters: DatetimeSubtractionParameters @1:22
			      First: testPrimary @1:22
			        UnaryExpression: UnaryExpression @1:22
			          Operator: "a"
			      Second: testPrimary @1:25
			        UnaryExpression: UnaryExpression @1:25
			          Operator: "b"
		`},
		{name: "empty", src: "ABS()", err: `1:5: syntax error: found ")", expected <value expression primary>`},
		{name: "a comparison is not one", src: "ABS(d = e)", err: `1:7: syntax error: found "=", expected ")"`},
		{name: "no parentheses", src: "ABS d", err: `1:5: syntax error: found "d", expected "("`},
	})
}

// TestTEMPDepth holds that area TEMP's parentheses count towards MaxDepth.
func TestTEMPDepth(t *testing.T) {
	src := "DURATION_BETWEEN(DURATION_BETWEEN(CURRENT_DATE, CURRENT_DATE) + CURRENT_DATE, CURRENT_DATE)"
	p, err := newParser([]byte(src), []Option{MaxDepth(1)})
	mustNoError(t, err)
	_, err = p.parseDatetimeSubtraction()
	mustErrorText(t, p.finish(err), `1:34: syntax error: brackets nested too deep: found "("`)
}
