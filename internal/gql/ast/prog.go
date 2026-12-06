package ast

// Area PROG, bead gqlc-ie2fj.6.1.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area PROG owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area PROG adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// GQLProgram is a <GQL-program>: a program activity followed by an optional
// session close command, or a session close command alone, in which case
// Activity is nil.
type GQLProgram struct {
	Pos
	Activity     ProgramActivity
	SessionClose *SessionCloseCommand
}

// ProgramActivity is a <program activity>: a <session activity>, which is not
// written yet, or a TransactionActivity.
type ProgramActivity interface {
	Node
	isProgramActivity()
}

// TransactionActivity is a <transaction activity>. ISO admits three shapes: a
// start transaction command with an optional procedure and an end that only
// follows a procedure; a procedure with an optional end; or an end alone.
type TransactionActivity struct {
	Pos
	Start     *StartTransactionCommand
	Procedure *ProcedureSpecification
	End       EndTransactionCommand
}

// StartTransactionCommand is a <start transaction command>. Its <transaction
// characteristics> are not written yet.
type StartTransactionCommand struct {
	Pos
}

// EndTransactionCommand is an <end transaction command>: a CommitCommand or a
// RollbackCommand.
type EndTransactionCommand interface {
	Node
	isEndTransactionCommand()
}

// CommitCommand is a <commit command>.
type CommitCommand struct {
	Pos
}

// RollbackCommand is a <rollback command>.
type RollbackCommand struct {
	Pos
}

// SessionCloseCommand is a <session close command>.
type SessionCloseCommand struct {
	Pos
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*CommitCommand) isEndTransactionCommand()   {}
func (*RollbackCommand) isEndTransactionCommand() {}
func (*TransactionActivity) isProgramActivity()   {}
