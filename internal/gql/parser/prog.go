package parser

import (
	"slices"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area PROG, bead gqlc-ie2fj.6.1: <GQL-program>, and the session and
// transaction commands around a procedure.
//
// The session commands reach other areas for what they set: a <schema
// reference> (REF), a <graph expression> (STMT), a <time zone string> (LIT),
// and the opt typed initializers (PROC). A session parameter is a <general
// parameter reference>, which the foundation reads.

// gqlc's reading of the one prose-only production area PROG owns
// (readings.go), pinned by TestImplementationDefinedAccessMode.
func init() {
	registerReadings(reading{
		production: "implementation-defined access mode",
		pin:        "TestImplementationDefinedAccessMode",
		decision: "" +
			"None. gqlc defines no access mode of its own, so a <transaction mode> is a <transaction " +
			"access mode>, READ ONLY or READ WRITE, and nothing else is read as one: after START " +
			"TRANSACTION a word other than READ does not open <transaction characteristics>, and after " +
			"a comma in them it is a syntax error expecting READ. Accepting other words there would " +
			"invent syntax gqlc has no source for, and a later reading can widen this without " +
			"breaking any input this one accepts.",
	})
}

// parseGQLProgram parses a <GQL-program>: a program activity and an optional
// session close command, or a session close command alone. Nothing may follow.
func (p *parser) parseGQLProgram() (*ast.GQLProgram, error) {
	prog := &ast.GQLProgram{Pos: p.pos()}
	if !p.atSessionClose() {
		act, err := p.parseProgramActivity()
		if err != nil {
			return nil, err
		}
		prog.Activity = act
	}
	if p.atSessionClose() {
		sc, err := p.parseSessionCloseCommand()
		if err != nil {
			return nil, err
		}
		prog.SessionClose = sc
	}
	if !p.atEOF() {
		return nil, p.unexpected("end of input")
	}
	return prog, nil
}

func (p *parser) atSessionClose() bool { return p.atSessionCommand("CLOSE") }

// parseSessionCloseCommand parses a <session close command>: SESSION CLOSE.
func (p *parser) parseSessionCloseCommand() (*ast.SessionCloseCommand, error) {
	t, err := p.expectKeywords("SESSION", "CLOSE")
	if err != nil {
		return nil, err
	}
	return &ast.SessionCloseCommand{Pos: t.pos}, nil
}

// parseProgramActivity parses a <program activity>: a session activity, which
// opens with SESSION SET or SESSION RESET, or a transaction activity.
func (p *parser) parseProgramActivity() (ast.ProgramActivity, error) {
	if p.atKeyword("SESSION") {
		if p.peekKeyword(1, "SET") || p.peekKeyword(1, "RESET") {
			return widen[ast.ProgramActivity](p.parseSessionActivity())
		}
		return nil, p.unexpectedAhead(1, "SET", "RESET", "CLOSE")
	}
	return widen[ast.ProgramActivity](p.parseTransactionActivity())
}

func (p *parser) atSessionCommand(kw string) bool {
	return p.atKeyword("SESSION") && p.peekKeyword(1, kw)
}

// parseSessionActivity parses a <session activity>: session reset commands, or
// session set commands followed by any number of session reset commands. A
// SESSION that opens neither, nor the session close command that may follow,
// is an error here, where what it may be followed by is known.
func (p *parser) parseSessionActivity() (*ast.SessionActivity, error) {
	if !p.atKeyword("SESSION") {
		return nil, p.unexpected("SESSION")
	}
	if !p.atSessionCommand("SET") && !p.atSessionCommand("RESET") {
		return nil, p.unexpectedAhead(1, "SET", "RESET")
	}
	act := &ast.SessionActivity{Pos: p.pos()}
	var err error
	if act.Sets, err = sessionCommands(p, "SET", (*parser).parseSessionSetCommand); err != nil {
		return nil, err
	}
	if act.Resets, err = sessionCommands(p, "RESET", (*parser).parseSessionResetCommand); err != nil {
		return nil, err
	}
	if p.atKeyword("SESSION") && !p.peekKeyword(1, "CLOSE") {
		if len(act.Resets) == 0 {
			return nil, p.unexpectedAhead(1, "SET", "RESET", "CLOSE")
		}
		return nil, p.unexpectedAhead(1, "RESET", "CLOSE")
	}
	return act, nil
}

// sessionCommands parses the run of session commands that open with SESSION
// and then kw, each with parse.
func sessionCommands[N ast.Node](p *parser, kw string, parse func(*parser) (N, error)) ([]N, error) {
	var cmds []N
	for p.atSessionCommand(kw) {
		cmd, err := parse(p)
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, cmd)
	}
	return cmds, nil
}

// parseSessionSetCommand parses a <session set command>: SESSION SET and one
// of its clauses.
func (p *parser) parseSessionSetCommand() (*ast.SessionSetCommand, error) {
	t, err := p.expectKeywords("SESSION", "SET")
	if err != nil {
		return nil, err
	}
	clause, err := p.sessionSetClause()
	if err != nil {
		return nil, err
	}
	return &ast.SessionSetCommand{Pos: t.pos, Clause: clause}, nil
}

// sessionSetClause parses the clause of a <session set command>, which ISO
// spells as an unnamed choice.
func (p *parser) sessionSetClause() (ast.SessionSetClause, error) {
	switch {
	case p.atKeyword("SCHEMA"):
		return widen[ast.SessionSetClause](p.parseSessionSetSchemaClause())
	case p.atKeyword("TIME"):
		return widen[ast.SessionSetClause](p.parseSessionSetTimeZoneClause())
	case p.atKeyword("PROPERTY") || p.atKeyword("GRAPH"):
		if p.atSessionSetGraphParameterClause() {
			return widen[ast.SessionSetClause](p.parseSessionSetParameterClause())
		}
		return widen[ast.SessionSetClause](p.parseSessionSetGraphClause())
	case p.atKeyword("BINDING") || p.atKeyword("TABLE") || p.atKeyword("VALUE"):
		return widen[ast.SessionSetClause](p.parseSessionSetParameterClause())
	}
	return nil, p.unexpected("SCHEMA", "PROPERTY", "GRAPH", "TIME", "BINDING", "TABLE", "VALUE")
}

// atSessionSetGraphParameterClause reports whether the [ PROPERTY ] GRAPH at
// the current token opens a <session set graph parameter clause> rather than a
// <session set graph clause>. The parameter clause's name opens with IF, or is
// a general parameter reference followed by its initializer, which opens with
// =, ::, TYPED, or a graph reference value type: ANY, PROPERTY or GRAPH. A
// graph expression may be a general parameter reference too, but none
// continues with any of those, and a session activity is followed only by
// another session command or the end.
func (p *parser) atSessionSetGraphParameterClause() bool {
	n := 0
	if p.peekKeyword(n, "PROPERTY") {
		n++
	}
	if !p.peekKeyword(n, "GRAPH") {
		return false
	}
	n++
	if p.peekKeyword(n, "IF") {
		return true
	}
	if p.peek(n).kind != tokGeneralParameter {
		return false
	}
	n++
	if p.peekSymbol(n, "=") || p.peekSymbol(n, "::") {
		return true
	}
	for _, kw := range []string{"TYPED", "ANY", "PROPERTY", "GRAPH"} {
		if p.peekKeyword(n, kw) {
			return true
		}
	}
	return false
}

// parseSessionSetSchemaClause parses a <session set schema clause>: SCHEMA and
// a schema reference.
func (p *parser) parseSessionSetSchemaClause() (*ast.SessionSetSchemaClause, error) {
	t, err := p.expectKeyword("SCHEMA")
	if err != nil {
		return nil, err
	}
	ref, err := p.parseSchemaReference()
	if err != nil {
		return nil, err
	}
	return &ast.SessionSetSchemaClause{Pos: t.pos, Schema: ref}, nil
}

// parseSessionSetGraphClause parses a <session set graph clause>: [ PROPERTY ]
// GRAPH and a graph expression.
func (p *parser) parseSessionSetGraphClause() (*ast.SessionSetGraphClause, error) {
	c := &ast.SessionSetGraphClause{Pos: p.pos(), Property: p.acceptKeyword("PROPERTY")}
	if _, err := p.expectKeyword("GRAPH"); err != nil {
		return nil, err
	}
	g, err := p.parseGraphExpression()
	if err != nil {
		return nil, err
	}
	c.Graph = g
	return c, nil
}

// parseSessionSetTimeZoneClause parses a <session set time zone clause>: TIME
// ZONE and a set time zone value.
func (p *parser) parseSessionSetTimeZoneClause() (*ast.SessionSetTimeZoneClause, error) {
	t, err := p.expectKeywords("TIME", "ZONE")
	if err != nil {
		return nil, err
	}
	v, err := p.parseSetTimeZoneValue()
	if err != nil {
		return nil, err
	}
	return &ast.SessionSetTimeZoneClause{Pos: t.pos, Value: v}, nil
}

// parseSetTimeZoneValue parses a <set time zone value>: a time zone string.
func (p *parser) parseSetTimeZoneValue() (*ast.SetTimeZoneValue, error) {
	pos := p.pos()
	s, err := p.parseTimeZoneString()
	if err != nil {
		return nil, err
	}
	return &ast.SetTimeZoneValue{Pos: pos, String: s}, nil
}

// parseSessionSetParameterClause parses a <session set parameter clause>: a
// graph, binding table or value parameter clause, told apart by their first
// keyword. A caller that may also see a <session set graph clause> asks
// atSessionSetGraphParameterClause first.
func (p *parser) parseSessionSetParameterClause() (ast.SessionSetParameterClause, error) {
	switch {
	case p.atKeyword("PROPERTY") || p.atKeyword("GRAPH"):
		return widen[ast.SessionSetParameterClause](p.parseSessionSetGraphParameterClause())
	case p.atKeyword("BINDING") || p.atKeyword("TABLE"):
		return widen[ast.SessionSetParameterClause](p.parseSessionSetBindingTableParameterClause())
	case p.atKeyword("VALUE"):
		return widen[ast.SessionSetParameterClause](p.parseSessionSetValueParameterClause())
	}
	return nil, p.unexpected("PROPERTY", "GRAPH", "BINDING", "TABLE", "VALUE")
}

// parseSessionSetGraphParameterClause parses a <session set graph parameter
// clause>: [ PROPERTY ] GRAPH, a session set parameter name and an opt typed
// graph initializer.
func (p *parser) parseSessionSetGraphParameterClause() (*ast.SessionSetGraphParameterClause, error) {
	c := &ast.SessionSetGraphParameterClause{Pos: p.pos(), Property: p.acceptKeyword("PROPERTY")}
	if _, err := p.expectKeyword("GRAPH"); err != nil {
		return nil, err
	}
	name, err := p.parseSessionSetParameterName()
	if err != nil {
		return nil, err
	}
	initializer, err := p.parseOptTypedGraphInitializer()
	if err != nil {
		return nil, err
	}
	c.Name, c.Initializer = name, initializer
	return c, nil
}

// parseSessionSetBindingTableParameterClause parses a <session set binding
// table parameter clause>: [ BINDING ] TABLE, a session set parameter name and
// an opt typed binding table initializer.
func (p *parser) parseSessionSetBindingTableParameterClause() (*ast.SessionSetBindingTableParameterClause, error) {
	c := &ast.SessionSetBindingTableParameterClause{Pos: p.pos(), Binding: p.acceptKeyword("BINDING")}
	if _, err := p.expectKeyword("TABLE"); err != nil {
		return nil, err
	}
	name, err := p.parseSessionSetParameterName()
	if err != nil {
		return nil, err
	}
	initializer, err := p.parseOptTypedBindingTableInitializer()
	if err != nil {
		return nil, err
	}
	c.Name, c.Initializer = name, initializer
	return c, nil
}

// parseSessionSetValueParameterClause parses a <session set value parameter
// clause>: VALUE, a session set parameter name and an opt typed value
// initializer.
func (p *parser) parseSessionSetValueParameterClause() (*ast.SessionSetValueParameterClause, error) {
	t, err := p.expectKeyword("VALUE")
	if err != nil {
		return nil, err
	}
	name, err := p.parseSessionSetParameterName()
	if err != nil {
		return nil, err
	}
	initializer, err := p.parseOptTypedValueInitializer()
	if err != nil {
		return nil, err
	}
	return &ast.SessionSetValueParameterClause{Pos: t.pos, Name: name, Initializer: initializer}, nil
}

// parseSessionSetParameterName parses a <session set parameter name>: an
// optional IF NOT EXISTS and a session parameter specification.
func (p *parser) parseSessionSetParameterName() (*ast.SessionSetParameterName, error) {
	n := &ast.SessionSetParameterName{Pos: p.pos()}
	switch {
	case p.atKeyword("IF"):
		if _, err := p.expectKeywords("IF", "NOT", "EXISTS"); err != nil {
			return nil, err
		}
		n.IfNotExists = true
	case p.tok().kind != tokGeneralParameter:
		return nil, p.unexpected("IF", production("session parameter specification"))
	}
	spec, err := p.parseSessionParameterSpecification()
	if err != nil {
		return nil, err
	}
	n.Parameter = spec
	return n, nil
}

// parseSessionParameterSpecification parses a <session parameter
// specification>: a general parameter reference.
func (p *parser) parseSessionParameterSpecification() (*ast.SessionParameterSpecification, error) {
	if p.tok().kind != tokGeneralParameter {
		return nil, p.unexpected(production("session parameter specification"))
	}
	pos := p.pos()
	ref, err := p.parseGeneralParameterReference()
	if err != nil {
		return nil, err
	}
	return &ast.SessionParameterSpecification{Pos: pos, Reference: ref}, nil
}

// parseSessionResetCommand parses a <session reset command>: SESSION RESET and
// optional session reset arguments.
func (p *parser) parseSessionResetCommand() (*ast.SessionResetCommand, error) {
	t, err := p.expectKeywords("SESSION", "RESET")
	if err != nil {
		return nil, err
	}
	cmd := &ast.SessionResetCommand{Pos: t.pos}
	if p.atSessionResetArguments() {
		if cmd.Arguments, err = p.parseSessionResetArguments(); err != nil {
			return nil, err
		}
	}
	return cmd, nil
}

// sessionResetWords are the keywords that open a <session reset arguments>;
// a general parameter reference opens one too.
var sessionResetWords = []string{"ALL", "PARAMETERS", "CHARACTERISTICS", "SCHEMA", "PROPERTY", "GRAPH", "TIME", "PARAMETER"}

func (p *parser) atSessionResetArguments() bool {
	if p.tok().kind == tokGeneralParameter {
		return true
	}
	for _, kw := range sessionResetWords {
		if p.atKeyword(kw) {
			return true
		}
	}
	return false
}

// parseSessionResetArguments parses a <session reset arguments>: [ ALL ]
// PARAMETERS or CHARACTERISTICS, SCHEMA, [ PROPERTY ] GRAPH, TIME ZONE, or
// [ PARAMETER ] and a session parameter specification.
func (p *parser) parseSessionResetArguments() (*ast.SessionResetArguments, error) {
	a := &ast.SessionResetArguments{Pos: p.pos()}
	var err error
	switch {
	case p.atKeyword("ALL"), p.atKeyword("PARAMETERS"), p.atKeyword("CHARACTERISTICS"):
		a.All = p.acceptKeyword("ALL")
		a.Target, err = p.resetAllTarget()
	case p.acceptKeyword("SCHEMA"):
		a.Target = ast.ResetSchema
	case p.atKeyword("PROPERTY"), p.atKeyword("GRAPH"):
		a.Target, a.Property = ast.ResetGraph, p.acceptKeyword("PROPERTY")
		_, err = p.expectKeyword("GRAPH")
	case p.atKeyword("TIME"):
		a.Target = ast.ResetTimeZone
		_, err = p.expectKeywords("TIME", "ZONE")
	case p.atKeyword("PARAMETER"), p.tok().kind == tokGeneralParameter:
		a.Target, a.Keyword = ast.ResetParameter, p.acceptKeyword("PARAMETER")
		a.Parameter, err = p.parseSessionParameterSpecification()
	default:
		return nil, p.unexpected(append(slices.Clone(sessionResetWords), production("session parameter specification"))...)
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}

// resetAllTarget reads the PARAMETERS or CHARACTERISTICS of the session reset
// arguments that ALL may open.
func (p *parser) resetAllTarget() (ast.SessionResetTarget, error) {
	switch {
	case p.acceptKeyword("PARAMETERS"):
		return ast.ResetParameters, nil
	case p.acceptKeyword("CHARACTERISTICS"):
		return ast.ResetCharacteristics, nil
	}
	return 0, p.unexpected("PARAMETERS", "CHARACTERISTICS")
}

// parseTransactionActivity parses a <transaction activity>: a start transaction
// command, optionally followed by a procedure that may itself be followed by an
// end transaction command; or a procedure and an optional end; or an end
// alone. ISO admits no end right after a start: START TRANSACTION COMMIT is not
// a program.
func (p *parser) parseTransactionActivity() (*ast.TransactionActivity, error) {
	if p.atKeyword("START") {
		return p.startedTransactionActivity()
	}
	act := &ast.TransactionActivity{Pos: p.pos()}
	if p.atProcedureSpecification() {
		proc, err := p.parseProcedureSpecification()
		if err != nil {
			return nil, err
		}
		act.Procedure = proc
	}
	if !p.atEndTransactionCommand() {
		if act.Procedure == nil {
			return nil, p.unexpected(production("statement"), "START", "COMMIT", "ROLLBACK", "SESSION")
		}
		return act, nil
	}
	end, err := p.parseEndTransactionCommand()
	if err != nil {
		return nil, err
	}
	act.End = end
	return act, nil
}

// startedTransactionActivity parses the <transaction activity> that opens with
// a start transaction command: the command, then a procedure if one opens,
// then an end if the procedure was there.
func (p *parser) startedTransactionActivity() (*ast.TransactionActivity, error) {
	start, err := p.parseStartTransactionCommand()
	if err != nil {
		return nil, err
	}
	act := &ast.TransactionActivity{Pos: start.Pos, Start: start}
	if !p.atProcedureSpecification() {
		return act, nil
	}
	if act.Procedure, err = p.parseProcedureSpecification(); err != nil {
		return nil, err
	}
	if p.atEndTransactionCommand() {
		if act.End, err = p.parseEndTransactionCommand(); err != nil {
			return nil, err
		}
	}
	return act, nil
}

// parseStartTransactionCommand parses a <start transaction command>: START
// TRANSACTION and, when READ follows, transaction characteristics.
func (p *parser) parseStartTransactionCommand() (*ast.StartTransactionCommand, error) {
	t, err := p.expectKeywords("START", "TRANSACTION")
	if err != nil {
		return nil, err
	}
	cmd := &ast.StartTransactionCommand{Pos: t.pos}
	if p.atKeyword("READ") {
		if cmd.Characteristics, err = p.parseTransactionCharacteristics(); err != nil {
			return nil, err
		}
	}
	return cmd, nil
}

// parseTransactionCharacteristics parses a <transaction characteristics>:
// transaction modes separated by commas.
func (p *parser) parseTransactionCharacteristics() (*ast.TransactionCharacteristics, error) {
	c := &ast.TransactionCharacteristics{Pos: p.pos()}
	for {
		m, err := p.parseTransactionMode()
		if err != nil {
			return nil, err
		}
		c.Modes = append(c.Modes, m)
		if !p.acceptSymbol(",") {
			return c, nil
		}
	}
}

// parseTransactionMode parses a <transaction mode>: a transaction access mode.
// gqlc reads no <implementation-defined access mode> (the reading above).
func (p *parser) parseTransactionMode() (ast.TransactionMode, error) {
	return widen[ast.TransactionMode](p.parseTransactionAccessMode())
}

// parseTransactionAccessMode parses a <transaction access mode>: READ ONLY or
// READ WRITE.
func (p *parser) parseTransactionAccessMode() (*ast.TransactionAccessMode, error) {
	t, err := p.expectKeyword("READ")
	if err != nil {
		return nil, err
	}
	m := &ast.TransactionAccessMode{Pos: t.pos}
	switch {
	case p.acceptKeyword("ONLY"):
		m.Mode = ast.ReadOnly
	case p.acceptKeyword("WRITE"):
		m.Mode = ast.ReadWrite
	default:
		return nil, p.unexpected("ONLY", "WRITE")
	}
	return m, nil
}

func (p *parser) atEndTransactionCommand() bool {
	return p.atKeyword("COMMIT") || p.atKeyword("ROLLBACK")
}

// parseEndTransactionCommand parses an <end transaction command>: a <commit
// command> or a <rollback command>.
func (p *parser) parseEndTransactionCommand() (ast.EndTransactionCommand, error) {
	switch {
	case p.atKeyword("COMMIT"):
		return widen[ast.EndTransactionCommand](p.parseCommitCommand())
	case p.atKeyword("ROLLBACK"):
		return widen[ast.EndTransactionCommand](p.parseRollbackCommand())
	}
	return nil, p.unexpected("COMMIT", "ROLLBACK")
}

// parseCommitCommand parses a <commit command>: COMMIT.
func (p *parser) parseCommitCommand() (*ast.CommitCommand, error) {
	t, err := p.expectKeyword("COMMIT")
	if err != nil {
		return nil, err
	}
	return &ast.CommitCommand{Pos: t.pos}, nil
}

// parseRollbackCommand parses a <rollback command>: ROLLBACK.
func (p *parser) parseRollbackCommand() (*ast.RollbackCommand, error) {
	t, err := p.expectKeyword("ROLLBACK")
	if err != nil {
		return nil, err
	}
	return &ast.RollbackCommand{Pos: t.pos}, nil
}
