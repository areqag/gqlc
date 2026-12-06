package parser

import "testing"

// Area PROG's tests, and its registration with the ISO production gate
// (gate_test.go). Area PROG owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "PROG", bead: "gqlc-ie2fj.6.1", files: []string{"prog.go"}, absentRatchet: 0})
}

// The rows of the testProduction tables below end inside area PROG, so they
// hold whatever order the other areas land in. Which statement the program
// hands to which area is pinned on lookahead alone: statementStart
// (proc_test.go) and primitiveAhead (cat_test.go). Every area has landed, so
// a row whose parse runs on into another area's production holds the whole
// tree, the other area's part included (bd gqlc-ie2fj.6.1.1).
func TestParseGQLProgram(t *testing.T) {
	testProduction(t, (*parser).parseGQLProgram, []productionCase{
		{name: "commit alone", src: "COMMIT", want: `
			GQLProgram @1:1
			  Activity: TransactionActivity @1:1
			    End: CommitCommand @1:1
		`},
		{name: "rollback alone", src: "  rollback", want: `
			GQLProgram @1:3
			  Activity: TransactionActivity @1:3
			    End: RollbackCommand @1:3
		`},
		{name: "session close alone", src: "SESSION CLOSE", want: `
			GQLProgram @1:1
			  SessionClose: SessionCloseCommand @1:1
		`},
		{name: "end then session close", src: "COMMIT\nSESSION CLOSE -- done", want: `
			GQLProgram @1:1
			  Activity: TransactionActivity @1:1
			    End: CommitCommand @1:1
			  SessionClose: SessionCloseCommand @2:1
		`},
		{name: "start alone", src: "START TRANSACTION", want: `
			GQLProgram @1:1
			  Activity: TransactionActivity @1:1
			    Start: StartTransactionCommand @1:1
		`},
		{name: "start with characteristics", src: "START TRANSACTION READ ONLY SESSION CLOSE", want: `
			GQLProgram @1:1
			  Activity: TransactionActivity @1:1
			    Start: StartTransactionCommand @1:1
			      Characteristics: TransactionCharacteristics @1:19
			        Modes: [1]
			          [0] TransactionAccessMode @1:19
			            Mode: READ ONLY
			  SessionClose: SessionCloseCommand @1:29
		`},
		{name: "session reset activity then close", src: "SESSION RESET SCHEMA\nSESSION RESET\nSESSION CLOSE", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Resets: [2]
			      [0] SessionResetCommand @1:1
			        Arguments: SessionResetArguments @1:15
			          Target: SCHEMA
			      [1] SessionResetCommand @2:1
			  SessionClose: SessionCloseCommand @3:1
		`},
		{name: "empty", src: " // nothing\n", err: `2:1: syntax error: found end of input, expected <statement>, START, COMMIT, ROLLBACK or SESSION`},
		{name: "start then end is not ISO", src: "START TRANSACTION COMMIT", err: `1:19: syntax error: found "COMMIT", expected end of input`},
		{name: "start without transaction", src: "START x", err: `1:7: syntax error: found "x", expected TRANSACTION`},
		{name: "two ends", src: "COMMIT COMMIT", err: `1:8: syntax error: found "COMMIT", expected end of input`},
		{name: "session then nonsense", src: "SESSION x", err: `1:9: syntax error: found "x", expected SET, RESET or CLOSE`},
		{name: "session then end", src: "SESSION", err: `1:8: syntax error: found end of input, expected SET, RESET or CLOSE`},
		{name: "session activity then a transaction", src: "SESSION RESET COMMIT", err: `1:15: syntax error: found "COMMIT", expected end of input`},
		{name: "two closes", src: "SESSION CLOSE SESSION CLOSE", err: `1:15: syntax error: found "SESSION", expected end of input`},
		{name: "not a statement", src: "GRANT x", err: `1:1: syntax error: found "GRANT", expected <statement>, START, COMMIT, ROLLBACK or SESSION`},
		{name: "lexical error first", src: "# CREATE", err: `1:1: syntax error: character cannot begin a token: found "#"`},
	})
}

func TestParseSessionActivity(t *testing.T) {
	testProduction(t, (*parser).parseSessionActivity, []productionCase{
		{name: "one reset", src: "SESSION RESET", want: `
			SessionActivity @1:1
			  Resets: [1]
			    [0] SessionResetCommand @1:1
		`},
		{name: "resets", src: "session reset all parameters session reset time zone", want: `
			SessionActivity @1:1
			  Resets: [2]
			    [0] SessionResetCommand @1:1
			      Arguments: SessionResetArguments @1:15
			        Target: PARAMETERS
			        All: true
			    [1] SessionResetCommand @1:30
			      Arguments: SessionResetArguments @1:44
			        Target: TIME ZONE
		`},
		{name: "set after reset", src: "SESSION RESET SESSION SET SCHEMA /s", err: `1:23: syntax error: found "SET", expected RESET or CLOSE`},
		{name: "reset then nonsense", src: "SESSION RESET SESSION x", err: `1:23: syntax error: found "x", expected RESET or CLOSE`},
		{name: "not a session command", src: "SESSION CLOSE", err: `1:9: syntax error: found "CLOSE", expected SET or RESET`},
		{name: "not session", src: "COMMIT", err: `1:1: syntax error: found "COMMIT", expected SESSION`},
	})
}

func TestParseSessionResetCommand(t *testing.T) {
	testProduction(t, (*parser).parseSessionResetCommand, []productionCase{
		{name: "bare", src: "SESSION RESET", want: `
			SessionResetCommand @1:1
		`},
		{name: "characteristics", src: "SESSION RESET CHARACTERISTICS", want: `
			SessionResetCommand @1:1
			  Arguments: SessionResetArguments @1:15
			    Target: CHARACTERISTICS
		`},
		{name: "not reset", src: "SESSION SET", err: `1:9: syntax error: found "SET", expected RESET`},
	})
}

func TestParseSessionResetArguments(t *testing.T) {
	testProduction(t, (*parser).parseSessionResetArguments, []productionCase{
		{name: "parameters", src: "PARAMETERS", want: `
			SessionResetArguments @1:1
			  Target: PARAMETERS
		`},
		{name: "all parameters", src: "ALL PARAMETERS", want: `
			SessionResetArguments @1:1
			  Target: PARAMETERS
			  All: true
		`},
		{name: "all characteristics", src: "ALL CHARACTERISTICS", want: `
			SessionResetArguments @1:1
			  Target: CHARACTERISTICS
			  All: true
		`},
		{name: "schema", src: "SCHEMA", want: `
			SessionResetArguments @1:1
			  Target: SCHEMA
		`},
		{name: "graph", src: "GRAPH", want: `
			SessionResetArguments @1:1
			  Target: GRAPH
		`},
		{name: "property graph", src: "PROPERTY GRAPH", want: `
			SessionResetArguments @1:1
			  Target: GRAPH
			  Property: true
		`},
		{name: "time zone", src: "TIME ZONE", want: `
			SessionResetArguments @1:1
			  Target: TIME ZONE
		`},
		{name: "parameter", src: "$p", want: `
			SessionResetArguments @1:1
			  Target: PARAMETER
			  Parameter: SessionParameterSpecification @1:1
			    Reference: GeneralParameterReference @1:1
			      Name: Identifier @1:2
			        Name: "p"
			        Form: extended
		`},
		{name: "parameter keyword", src: "PARAMETER $p", want: `
			SessionResetArguments @1:1
			  Target: PARAMETER
			  Keyword: true
			  Parameter: SessionParameterSpecification @1:11
			    Reference: GeneralParameterReference @1:11
			      Name: Identifier @1:12
			        Name: "p"
			        Form: extended
		`},
		{name: "all alone", src: "ALL", err: `1:4: syntax error: found end of input, expected PARAMETERS or CHARACTERISTICS`},
		{name: "all schema", src: "ALL SCHEMA", err: `1:5: syntax error: found "SCHEMA", expected PARAMETERS or CHARACTERISTICS`},
		{name: "property alone", src: "PROPERTY TABLE", err: `1:10: syntax error: found "TABLE", expected GRAPH`},
		{name: "time without zone", src: "TIME", err: `1:5: syntax error: found end of input, expected ZONE`},
		{name: "parameter keyword without parameter", src: "PARAMETER p", err: `1:11: syntax error: found "p", expected <session parameter specification>`},
		{name: "substituted parameter", src: "$$p", err: `1:1: syntax error: found "$$p", expected ALL, PARAMETERS, CHARACTERISTICS, SCHEMA, PROPERTY, GRAPH, TIME, PARAMETER or <session parameter specification>`},
		{name: "nothing", src: "", err: `1:1: syntax error: found end of input, expected ALL, PARAMETERS, CHARACTERISTICS, SCHEMA, PROPERTY, GRAPH, TIME, PARAMETER or <session parameter specification>`},
	})
}

func TestParseSessionSetCommand(t *testing.T) {
	testProduction(t, (*parser).parseSessionSetCommand, []productionCase{
		{name: "not set", src: "SESSION RESET", err: `1:9: syntax error: found "RESET", expected SET`},
		{name: "no clause", src: "SESSION SET", err: `1:12: syntax error: found end of input, expected SCHEMA, PROPERTY, GRAPH, TIME, BINDING, TABLE or VALUE`},
		{name: "unknown clause", src: "SESSION SET LABEL x", err: `1:13: syntax error: found "LABEL", expected SCHEMA, PROPERTY, GRAPH, TIME, BINDING, TABLE or VALUE`},
		{name: "property then table", src: "SESSION SET PROPERTY TABLE $t = x", err: `1:22: syntax error: found "TABLE", expected GRAPH`},
		{name: "time without zone", src: "SESSION SET TIME 'UTC'", err: `1:18: syntax error: found "'UTC'", expected ZONE`},
		{name: "binding without table", src: "SESSION SET BINDING $t = x", err: `1:21: syntax error: found "$t", expected TABLE`},
		{name: "value without name", src: "SESSION SET VALUE x = 1", err: `1:19: syntax error: found "x", expected IF or <session parameter specification>`},
		{name: "if without not exists", src: "SESSION SET VALUE IF EXISTS $v = 1", err: `1:22: syntax error: found "EXISTS", expected NOT`},
		{name: "graph parameter without parameter", src: "SESSION SET GRAPH IF NOT EXISTS g = x", err: `1:33: syntax error: found "g", expected <session parameter specification>`},
	})
}

func TestParseSessionSetParameterClause(t *testing.T) {
	testProduction(t, (*parser).parseSessionSetParameterClause, []productionCase{
		{name: "not a parameter clause", src: "SCHEMA /s", err: `1:1: syntax error: found "SCHEMA", expected PROPERTY, GRAPH, BINDING, TABLE or VALUE`},
	})
}

func TestParseSessionSetParameterName(t *testing.T) {
	testProduction(t, (*parser).parseSessionSetParameterName, []productionCase{
		{name: "bare", src: "$p", want: `
			SessionSetParameterName @1:1
			  Parameter: SessionParameterSpecification @1:1
			    Reference: GeneralParameterReference @1:1
			      Name: Identifier @1:2
			        Name: "p"
			        Form: extended
		`},
		{name: "if not exists", src: "IF NOT EXISTS $`a b`", want: `
			SessionSetParameterName @1:1
			  IfNotExists: true
			  Parameter: SessionParameterSpecification @1:15
			    Reference: GeneralParameterReference @1:15
			      Name: Identifier @1:16
			        Name: "a b"
			        Form: accent-quoted
		`},
		{name: "substituted", src: "$$p", err: `1:1: syntax error: found "$$p", expected IF or <session parameter specification>`},
	})
	testProduction(t, (*parser).parseSessionParameterSpecification, []productionCase{
		{name: "not a parameter", src: "p", err: `1:1: syntax error: found "p", expected <session parameter specification>`},
	})
}

func TestParseStartTransactionCommand(t *testing.T) {
	testProduction(t, (*parser).parseStartTransactionCommand, []productionCase{
		{name: "bare", src: "START TRANSACTION", want: `
			StartTransactionCommand @1:1
		`},
		{name: "read write", src: "start transaction read write", want: `
			StartTransactionCommand @1:1
			  Characteristics: TransactionCharacteristics @1:19
			    Modes: [1]
			      [0] TransactionAccessMode @1:19
			        Mode: READ WRITE
		`},
	})
	testProduction(t, (*parser).parseTransactionCharacteristics, []productionCase{
		{name: "several", src: "READ ONLY, READ WRITE ,READ ONLY", want: `
			TransactionCharacteristics @1:1
			  Modes: [3]
			    [0] TransactionAccessMode @1:1
			      Mode: READ ONLY
			    [1] TransactionAccessMode @1:12
			      Mode: READ WRITE
			    [2] TransactionAccessMode @1:24
			      Mode: READ ONLY
		`},
		{name: "trailing comma", src: "READ ONLY,", err: `1:11: syntax error: found end of input, expected READ`},
		{name: "empty", src: "", err: `1:1: syntax error: found end of input, expected READ`},
	})
	testProduction(t, (*parser).parseTransactionMode, []productionCase{
		{name: "access mode", src: "READ ONLY", want: `
			TransactionAccessMode @1:1
			  Mode: READ ONLY
		`},
	})
	testProduction(t, (*parser).parseTransactionAccessMode, []productionCase{
		{name: "read alone", src: "READ", err: `1:5: syntax error: found end of input, expected ONLY or WRITE`},
		{name: "read committed", src: "READ COMMITTED", err: `1:6: syntax error: found "COMMITTED", expected ONLY or WRITE`},
		{name: "not read", src: "WRITE", err: `1:1: syntax error: found "WRITE", expected READ`},
	})
}

// TestImplementationDefinedAccessMode pins gqlc's reading of <implementation-
// defined access mode> (prog.go): there is none, so a transaction mode is READ
// ONLY or READ WRITE and nothing else is read as one.
func TestImplementationDefinedAccessMode(t *testing.T) {
	testProduction(t, (*parser).parseTransactionMode, []productionCase{
		{name: "isolation level", src: "ISOLATION LEVEL SERIALIZABLE", err: `1:1: syntax error: found "ISOLATION", expected READ`},
		{name: "a word", src: "SERIALIZABLE", err: `1:1: syntax error: found "SERIALIZABLE", expected READ`},
	})
	testProduction(t, (*parser).parseTransactionCharacteristics, []productionCase{
		{name: "after an access mode", src: "READ ONLY, DEFERRABLE", err: `1:12: syntax error: found "DEFERRABLE", expected READ`},
	})
	testProduction(t, (*parser).parseGQLProgram, []productionCase{
		{name: "not characteristics at all", src: "START TRANSACTION DEFERRABLE", err: `1:19: syntax error: found "DEFERRABLE", expected end of input`},
	})
}

func TestParseEndTransactionCommand(t *testing.T) {
	testProduction(t, (*parser).parseEndTransactionCommand, []productionCase{
		{name: "commit", src: "COMMIT", want: `
			CommitCommand @1:1
		`},
		{name: "rollback", src: "ROLLBACK", want: `
			RollbackCommand @1:1
		`},
		{name: "neither", src: "END", err: `1:1: syntax error: found "END", expected COMMIT or ROLLBACK`},
	})
	testProduction(t, (*parser).parseCommitCommand, []productionCase{
		{name: "not commit", src: "END", err: `1:1: syntax error: found "END", expected COMMIT`},
	})
	testProduction(t, (*parser).parseRollbackCommand, []productionCase{
		{name: "not rollback", src: "END", err: `1:1: syntax error: found "END", expected ROLLBACK`},
	})
	testProduction(t, (*parser).parseSessionCloseCommand, []productionCase{
		{name: "close missing", src: "SESSION END", err: `1:9: syntax error: found "END", expected CLOSE`},
	})
}

// TestSessionSetAcrossAreas holds the session set clauses, each of which runs
// on into another area's production: a schema reference, a graph expression, a
// time zone string or an opt typed initializer. Each row's dump pins the
// clause the lookahead picked, what area PROG read before handing over, and
// what the other area read after: every area has landed, so the rows name no
// pending stub and hold the whole tree (bd gqlc-ie2fj.6.1.1).
func TestSessionSetAcrossAreas(t *testing.T) {
	testProduction(t, (*parser).parseGQLProgram, []productionCase{
		{name: "schema", src: "SESSION SET SCHEMA /s", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetSchemaClause @1:13
			          Schema: AbsoluteDirectorySchemaReference @1:20
			            Directory: AbsoluteDirectoryPath @1:20
			            Schema: Identifier @1:21
			              Name: "s"
			              Form: regular
		`},
		{name: "graph", src: "SESSION SET GRAPH g", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetGraphClause @1:13
			          Graph: Identifier @1:19
			            Name: "g"
			            Form: regular
		`},
		{name: "property graph", src: "SESSION SET PROPERTY GRAPH CURRENT_GRAPH", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetGraphClause @1:13
			          Property: true
			          Graph: CurrentGraph @1:28
		`},
		{name: "graph expression a parameter", src: "SESSION SET GRAPH $g", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetGraphClause @1:13
			          Graph: DynamicParameterSpecification @1:19
			            Reference: GeneralParameterReference @1:19
			              Name: Identifier @1:20
			                Name: "g"
			                Form: extended
		`},
		{name: "time zone", src: "SESSION SET TIME ZONE 'UTC'", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetTimeZoneClause @1:13
			          Value: SetTimeZoneValue @1:23
			            String: TimeZoneString @1:23
			              Literal: CharacterStringLiteral @1:23
			                Value: "UTC"
			                Quote: single-quoted
		`},
		{name: "graph parameter", src: "SESSION SET GRAPH $g = g", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetGraphParameterClause @1:13
			          Name: SessionSetParameterName @1:19
			            Parameter: SessionParameterSpecification @1:19
			              Reference: GeneralParameterReference @1:19
			                Name: Identifier @1:20
			                  Name: "g"
			                  Form: extended
			          Initializer: OptTypedGraphInitializer @1:22
			            Initializer: GraphInitializer @1:22
			              Expression: Identifier @1:24
			                Name: "g"
			                Form: regular
		`},
		{name: "property graph parameter if not exists", src: "SESSION SET PROPERTY GRAPH IF NOT EXISTS $g = g", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetGraphParameterClause @1:13
			          Property: true
			          Name: SessionSetParameterName @1:28
			            IfNotExists: true
			            Parameter: SessionParameterSpecification @1:42
			              Reference: GeneralParameterReference @1:42
			                Name: Identifier @1:43
			                  Name: "g"
			                  Form: extended
			          Initializer: OptTypedGraphInitializer @1:45
			            Initializer: GraphInitializer @1:45
			              Expression: Identifier @1:47
			                Name: "g"
			                Form: regular
		`},
		{name: "graph parameter typed", src: "SESSION SET GRAPH $g :: ANY GRAPH = g", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetGraphParameterClause @1:13
			          Name: SessionSetParameterName @1:19
			            Parameter: SessionParameterSpecification @1:19
			              Reference: GeneralParameterReference @1:19
			                Name: Identifier @1:20
			                  Name: "g"
			                  Form: extended
			          Initializer: OptTypedGraphInitializer @1:22
			            Typed: Typed @1:22
			            Type: OpenGraphReferenceValueType @1:25
			              Any: true
			            Initializer: GraphInitializer @1:35
			              Expression: Identifier @1:37
			                Name: "g"
			                Form: regular
		`},
		{name: "graph parameter typed keyword", src: "SESSION SET GRAPH $g TYPED GRAPH = g", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetGraphParameterClause @1:13
			          Name: SessionSetParameterName @1:19
			            Parameter: SessionParameterSpecification @1:19
			              Reference: GeneralParameterReference @1:19
			                Name: Identifier @1:20
			                  Name: "g"
			                  Form: extended
			          Initializer: OptTypedGraphInitializer @1:22
			            Typed: Typed @1:22
			              Keyword: true
			            Type: OpenGraphReferenceValueType @1:28
			            Initializer: GraphInitializer @1:34
			              Expression: Identifier @1:36
			                Name: "g"
			                Form: regular
		`},
		{name: "graph parameter any", src: "SESSION SET GRAPH $g ANY PROPERTY GRAPH = g", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetGraphParameterClause @1:13
			          Name: SessionSetParameterName @1:19
			            Parameter: SessionParameterSpecification @1:19
			              Reference: GeneralParameterReference @1:19
			                Name: Identifier @1:20
			                  Name: "g"
			                  Form: extended
			          Initializer: OptTypedGraphInitializer @1:22
			            Type: OpenGraphReferenceValueType @1:22
			              Any: true
			              Property: true
			            Initializer: GraphInitializer @1:41
			              Expression: Identifier @1:43
			                Name: "g"
			                Form: regular
		`},
		{name: "graph parameter graph type", src: "SESSION SET GRAPH $g PROPERTY GRAPH NOT NULL = g", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetGraphParameterClause @1:13
			          Name: SessionSetParameterName @1:19
			            Parameter: SessionParameterSpecification @1:19
			              Reference: GeneralParameterReference @1:19
			                Name: Identifier @1:20
			                  Name: "g"
			                  Form: extended
			          Initializer: OptTypedGraphInitializer @1:22
			            Type: OpenGraphReferenceValueType @1:22
			              Property: true
			              NotNull: NotNull @1:37
			            Initializer: GraphInitializer @1:46
			              Expression: Identifier @1:48
			                Name: "g"
			                Form: regular
		`},
		{name: "graph parameter bare type", src: "SESSION SET GRAPH $g GRAPH = g", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetGraphParameterClause @1:13
			          Name: SessionSetParameterName @1:19
			            Parameter: SessionParameterSpecification @1:19
			              Reference: GeneralParameterReference @1:19
			                Name: Identifier @1:20
			                  Name: "g"
			                  Form: extended
			          Initializer: OptTypedGraphInitializer @1:22
			            Type: OpenGraphReferenceValueType @1:22
			            Initializer: GraphInitializer @1:28
			              Expression: Identifier @1:30
			                Name: "g"
			                Form: regular
		`},
		{name: "binding table parameter", src: "SESSION SET TABLE $t = t", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetBindingTableParameterClause @1:13
			          Name: SessionSetParameterName @1:19
			            Parameter: SessionParameterSpecification @1:19
			              Reference: GeneralParameterReference @1:19
			                Name: Identifier @1:20
			                  Name: "t"
			                  Form: extended
			          Initializer: OptTypedBindingTableInitializer @1:22
			            Initializer: BindingTableInitializer @1:22
			              Expression: Identifier @1:24
			                Name: "t"
			                Form: regular
		`},
		{name: "binding table parameter with binding", src: "SESSION SET BINDING TABLE IF NOT EXISTS $t = t", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetBindingTableParameterClause @1:13
			          Binding: true
			          Name: SessionSetParameterName @1:27
			            IfNotExists: true
			            Parameter: SessionParameterSpecification @1:41
			              Reference: GeneralParameterReference @1:41
			                Name: Identifier @1:42
			                  Name: "t"
			                  Form: extended
			          Initializer: OptTypedBindingTableInitializer @1:44
			            Initializer: BindingTableInitializer @1:44
			              Expression: Identifier @1:46
			                Name: "t"
			                Form: regular
		`},
		{name: "value parameter", src: "SESSION SET VALUE $v = 1", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetValueParameterClause @1:13
			          Name: SessionSetParameterName @1:19
			            Parameter: SessionParameterSpecification @1:19
			              Reference: GeneralParameterReference @1:19
			                Name: Identifier @1:20
			                  Name: "v"
			                  Form: extended
			          Initializer: OptTypedValueInitializer @1:22
			            Initializer: ValueInitializer @1:22
			              Expression: ExactNumericLiteral @1:24
			                NumberParts: NumberParts
			                  Text: "1"
			                  Base: 10
			                  Mantissa: "1"
		`},
		{name: "value parameter if not exists", src: "SESSION SET VALUE IF NOT EXISTS $v :: INT = 1", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [1]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetValueParameterClause @1:13
			          Name: SessionSetParameterName @1:19
			            IfNotExists: true
			            Parameter: SessionParameterSpecification @1:33
			              Reference: GeneralParameterReference @1:33
			                Name: Identifier @1:34
			                  Name: "v"
			                  Form: extended
			          Initializer: OptTypedValueInitializer @1:36
			            Typed: Typed @1:36
			            Type: SignedBinaryExactNumericType @1:39
			              Name: "INT"
			            Initializer: ValueInitializer @1:43
			              Expression: ExactNumericLiteral @1:45
			                NumberParts: NumberParts
			                  Text: "1"
			                  Base: 10
			                  Mantissa: "1"
		`},
		{name: "sets then resets then close", src: "SESSION SET TIME ZONE 'UTC'\nSESSION SET VALUE $v = 1\nSESSION RESET SESSION CLOSE", want: `
			GQLProgram @1:1
			  Activity: SessionActivity @1:1
			    Sets: [2]
			      [0] SessionSetCommand @1:1
			        Clause: SessionSetTimeZoneClause @1:13
			          Value: SetTimeZoneValue @1:23
			            String: TimeZoneString @1:23
			              Literal: CharacterStringLiteral @1:23
			                Value: "UTC"
			                Quote: single-quoted
			      [1] SessionSetCommand @2:1
			        Clause: SessionSetValueParameterClause @2:13
			          Name: SessionSetParameterName @2:19
			            Parameter: SessionParameterSpecification @2:19
			              Reference: GeneralParameterReference @2:19
			                Name: Identifier @2:20
			                  Name: "v"
			                  Form: extended
			          Initializer: OptTypedValueInitializer @2:22
			            Initializer: ValueInitializer @2:22
			              Expression: ExactNumericLiteral @2:24
			                NumberParts: NumberParts
			                  Text: "1"
			                  Base: 10
			                  Mantissa: "1"
			    Resets: [1]
			      [0] SessionResetCommand @3:1
			  SessionClose: SessionCloseCommand @3:15
		`},
	})
}

// TestAtSessionSetGraphParameterClause pins how the lookahead tells a
// <session set graph parameter clause> from a <session set graph clause>: both
// open with [ PROPERTY ] GRAPH, and a graph expression may be a general
// parameter reference too, so only the token after the parameter tells them
// apart. No graph expression continues with =, ::, TYPED, ANY, PROPERTY or
// GRAPH, and an initializer opens with one of them.
func TestAtSessionSetGraphParameterClause(t *testing.T) {
	for _, c := range []struct {
		src  string
		want bool
	}{
		{"GRAPH g", false},
		{"GRAPH $g", false},
		{"PROPERTY GRAPH $g", false},
		{"GRAPH $$g = g", false},
		{"GRAPH $g.p", false},
		{"GRAPH $g SESSION CLOSE", false},
		{"GRAPH CURRENT_GRAPH", false},
		{"PROPERTY $g = g", false},
		{"GRAPH IF NOT EXISTS $g = g", true},
		{"PROPERTY GRAPH IF", true},
		{"GRAPH $g = g", true},
		{"GRAPH $g :: GRAPH = g", true},
		{"GRAPH $g TYPED GRAPH = g", true},
		{"GRAPH $g ANY = g", true},
		{"PROPERTY GRAPH $g PROPERTY GRAPH = g", true},
		{"GRAPH $g GRAPH = g", true},
	} {
		p, err := newParser([]byte(c.src), nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.atSessionSetGraphParameterClause(); got != c.want {
			t.Errorf("%q: got %v, want %v", c.src, got, c.want)
		}
	}
}
