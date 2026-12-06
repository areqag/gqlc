package parser

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// Area PROG, bead gqlc-ie2fj.6.1.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area PROG owns this file. Each stub below is a production
// another area calls, and returns ErrUnimplemented until area PROG writes it;
// area PROG replaces the stubs and adds a parse function for each of its other
// productions here (doc.go).

// The foundation wrote the productions below so that ParseProgram reads the
// statement sequence the schema parser reads today (internal/schema/gql.parse),
// in ISO's shape. Area PROG owns them from here.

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

func (p *parser) atSessionClose() bool {
	return p.atKeyword("SESSION") && p.peekKeyword(1, "CLOSE")
}

// parseSessionCloseCommand parses a <session close command>: SESSION CLOSE.
func (p *parser) parseSessionCloseCommand() (*ast.SessionCloseCommand, error) {
	t, err := p.expectKeywords("SESSION", "CLOSE")
	if err != nil {
		return nil, err
	}
	return &ast.SessionCloseCommand{Pos: t.pos}, nil
}

// parseProgramActivity parses a <program activity>. Its <session activity>
// alternative, the SESSION SET and SESSION RESET commands, is not written.
func (p *parser) parseProgramActivity() (ast.ProgramActivity, error) {
	if p.atKeyword("SESSION") {
		switch {
		case p.peekKeyword(1, "SET"):
			return nil, p.unimplemented("session set command")
		case p.peekKeyword(1, "RESET"):
			return nil, p.unimplemented("session reset command")
		}
		p.next()
		return nil, p.unexpected("SET", "RESET", "CLOSE")
	}
	return widen[ast.ProgramActivity](p.parseTransactionActivity())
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

// parseStartTransactionCommand parses a <start transaction command>. Its
// <transaction characteristics>, which open with READ, are not written.
func (p *parser) parseStartTransactionCommand() (*ast.StartTransactionCommand, error) {
	t, err := p.expectKeywords("START", "TRANSACTION")
	if err != nil {
		return nil, err
	}
	if p.atKeyword("READ") {
		return nil, p.unimplemented("transaction characteristics")
	}
	return &ast.StartTransactionCommand{Pos: t.pos}, nil
}

func (p *parser) atEndTransactionCommand() bool {
	return p.atKeyword("COMMIT") || p.atKeyword("ROLLBACK")
}

// parseEndTransactionCommand parses an <end transaction command>: a <commit
// command> or a <rollback command>.
func (p *parser) parseEndTransactionCommand() (ast.EndTransactionCommand, error) {
	if p.atKeyword("COMMIT") {
		return widen[ast.EndTransactionCommand](p.parseCommitCommand())
	}
	return widen[ast.EndTransactionCommand](p.parseRollbackCommand())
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
