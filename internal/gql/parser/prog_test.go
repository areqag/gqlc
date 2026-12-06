package parser

import "testing"

// Area PROG's tests, and its registration with the ISO production gate
// (gate_test.go). Area PROG owns this file: it adds its per-production table
// tests here (testProduction, helpers_test.go), and keeps absentRatchet equal to
// the count of its productions still absent, which the gate prints.

func init() {
	registerArea(gateArea{name: "PROG", bead: "gqlc-ie2fj.6.1", files: []string{"prog.go"}, absentRatchet: 18})
}

// The rows below end inside area PROG, so they hold whatever order the other
// areas land in. Which statement the program hands to which area is pinned on
// lookahead alone: statementStart (proc_test.go) and primitiveAhead
// (cat_test.go).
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
		{name: "empty", src: " // nothing\n", err: `2:1: syntax error: found end of input, expected <statement>, START, COMMIT, ROLLBACK or SESSION`},
		{name: "start then end is not ISO", src: "START TRANSACTION COMMIT", err: `1:19: syntax error: found "COMMIT", expected end of input`},
		{name: "start without transaction", src: "START x", err: `1:7: syntax error: found "x", expected TRANSACTION`},
		{name: "transaction characteristics", src: "START TRANSACTION READ ONLY", err: `1:19: ISO production <transaction characteristics> is not implemented`},
		{name: "two ends", src: "COMMIT COMMIT", err: `1:8: syntax error: found "COMMIT", expected end of input`},
		{name: "session set", src: "SESSION SET SCHEMA /s", err: `1:1: ISO production <session set command> is not implemented`},
		{name: "session reset", src: "SESSION RESET", err: `1:1: ISO production <session reset command> is not implemented`},
		{name: "session then nonsense", src: "SESSION x", err: `1:9: syntax error: found "x", expected SET, RESET or CLOSE`},
		{name: "session then end", src: "SESSION", err: `1:8: syntax error: found end of input, expected SET, RESET or CLOSE`},
		{name: "not a statement", src: "GRANT x", err: `1:1: syntax error: found "GRANT", expected <statement>, START, COMMIT, ROLLBACK or SESSION`},
		{name: "lexical error first", src: "# CREATE", err: `1:1: syntax error: character cannot begin a token: found "#"`},
	})
}

func TestParseEndTransactionCommand(t *testing.T) {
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
