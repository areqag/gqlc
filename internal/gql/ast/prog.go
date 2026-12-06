package ast

import "strconv"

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

// ProgramActivity is a <program activity>: a SessionActivity or a
// TransactionActivity.
type ProgramActivity interface {
	Node
	isProgramActivity()
}

// SessionActivity is a <session activity>: one or more session reset commands,
// or one or more session set commands followed by any number of session reset
// commands. ISO admits no set after a reset.
type SessionActivity struct {
	Pos
	Sets   []*SessionSetCommand
	Resets []*SessionResetCommand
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

// EndTransactionCommand is an <end transaction command>: a CommitCommand or a
// RollbackCommand.
type EndTransactionCommand interface {
	Node
	isEndTransactionCommand()
}

// SessionSetCommand is a <session set command>: SESSION SET and one clause.
type SessionSetCommand struct {
	Pos
	Clause SessionSetClause
}

// SessionSetClause is the clause of a <session set command>, which ISO spells
// as an unnamed choice: a SessionSetSchemaClause, a SessionSetGraphClause, a
// SessionSetTimeZoneClause or a SessionSetParameterClause.
type SessionSetClause interface {
	Node
	isSessionSetClause()
}

// SessionSetSchemaClause is a <session set schema clause>: SCHEMA and a schema
// reference.
type SessionSetSchemaClause struct {
	Pos
	Schema SchemaReference
}

// SessionSetGraphClause is a <session set graph clause>: [ PROPERTY ] GRAPH and
// a graph expression. Property records whether PROPERTY was written.
type SessionSetGraphClause struct {
	Pos
	Property bool
	Graph    GraphExpression
}

// SessionSetTimeZoneClause is a <session set time zone clause>: TIME ZONE and a
// set time zone value.
type SessionSetTimeZoneClause struct {
	Pos
	Value *SetTimeZoneValue
}

// SetTimeZoneValue is a <set time zone value>: a time zone string.
type SetTimeZoneValue struct {
	Pos
	String *TimeZoneString
}

// SessionSetParameterClause is a <session set parameter clause>: a
// SessionSetGraphParameterClause, a SessionSetBindingTableParameterClause or a
// SessionSetValueParameterClause.
type SessionSetParameterClause interface {
	SessionSetClause
	isSessionSetParameterClause()
}

// SessionSetGraphParameterClause is a <session set graph parameter clause>:
// [ PROPERTY ] GRAPH, the parameter's name and its initializer.
type SessionSetGraphParameterClause struct {
	Pos
	Property    bool
	Name        *SessionSetParameterName
	Initializer *OptTypedGraphInitializer
}

// SessionSetBindingTableParameterClause is a <session set binding table
// parameter clause>: [ BINDING ] TABLE, the parameter's name and its
// initializer. Binding records whether BINDING was written.
type SessionSetBindingTableParameterClause struct {
	Pos
	Binding     bool
	Name        *SessionSetParameterName
	Initializer *OptTypedBindingTableInitializer
}

// SessionSetValueParameterClause is a <session set value parameter clause>:
// VALUE, the parameter's name and its initializer.
type SessionSetValueParameterClause struct {
	Pos
	Name        *SessionSetParameterName
	Initializer *OptTypedValueInitializer
}

// SessionSetParameterName is a <session set parameter name>: an optional IF NOT
// EXISTS and a session parameter specification.
type SessionSetParameterName struct {
	Pos
	IfNotExists bool
	Parameter   *SessionParameterSpecification
}

// SessionParameterSpecification is a <session parameter specification>: a
// general parameter reference.
type SessionParameterSpecification struct {
	Pos
	Reference *GeneralParameterReference
}

// SessionResetCommand is a <session reset command>: SESSION RESET and optional
// arguments. Arguments is nil when none were written.
type SessionResetCommand struct {
	Pos
	Arguments *SessionResetArguments
}

// SessionResetTarget is what a <session reset arguments> resets.
type SessionResetTarget int

// The targets of <session reset arguments>, one per alternative.
const (
	// ResetParameters is [ ALL ] PARAMETERS.
	ResetParameters SessionResetTarget = iota + 1
	// ResetCharacteristics is [ ALL ] CHARACTERISTICS.
	ResetCharacteristics
	// ResetSchema is SCHEMA.
	ResetSchema
	// ResetGraph is [ PROPERTY ] GRAPH.
	ResetGraph
	// ResetTimeZone is TIME ZONE.
	ResetTimeZone
	// ResetParameter is [ PARAMETER ] and a session parameter specification.
	ResetParameter
)

// String names the target as the source spells it.
func (t SessionResetTarget) String() string {
	switch t {
	case ResetParameters:
		return "PARAMETERS"
	case ResetCharacteristics:
		return "CHARACTERISTICS"
	case ResetSchema:
		return "SCHEMA"
	case ResetGraph:
		return "GRAPH"
	case ResetTimeZone:
		return "TIME ZONE"
	case ResetParameter:
		return "PARAMETER"
	}
	return "SessionResetTarget(" + strconv.Itoa(int(t)) + ")"
}

// SessionResetArguments is a <session reset arguments>. Target says which
// alternative was written. All records an ALL before PARAMETERS or
// CHARACTERISTICS, Property a PROPERTY before GRAPH, and Keyword a PARAMETER
// before a parameter, which Parameter then holds.
//
// gqlc's decision (bd gqlc-ie2fj.6.1.1): the six-alternative choice stays one
// struct with a Target enum rather than a sealed interface. Every alternative
// is keywords but one, so six node types would carry almost no fields between
// them, and the flat shape is lossless, as IsOrColon and Typed are. The cost is
// that the struct can hold states ISO cannot spell, such as All with
// ResetSchema or Parameter with ResetGraph. The parser never builds one: it
// sets All only with ResetParameters or ResetCharacteristics, Property only
// with ResetGraph, and Keyword and Parameter only with ResetParameter, and
// TestParseSessionResetArguments pins the whole tree of every alternative. A
// consumer may rely on that and switch on Target alone.
type SessionResetArguments struct {
	Pos
	Target    SessionResetTarget
	All       bool
	Property  bool
	Keyword   bool
	Parameter *SessionParameterSpecification
}

// StartTransactionCommand is a <start transaction command>: START TRANSACTION
// and optional transaction characteristics.
type StartTransactionCommand struct {
	Pos
	Characteristics *TransactionCharacteristics
}

// TransactionCharacteristics is a <transaction characteristics>: one or more
// transaction modes, separated by commas.
type TransactionCharacteristics struct {
	Pos
	Modes []TransactionMode
}

// TransactionMode is a <transaction mode>: a TransactionAccessMode. gqlc reads
// no <implementation-defined access mode> (internal/gql/parser, prog.go), so
// that alternative has no node.
type TransactionMode interface {
	Node
	isTransactionMode()
}

// AccessMode is the mode a <transaction access mode> names.
type AccessMode int

// The modes of <transaction access mode>.
const (
	// ReadOnly is READ ONLY.
	ReadOnly AccessMode = iota + 1
	// ReadWrite is READ WRITE.
	ReadWrite
)

// String names the mode as the source spells it.
func (m AccessMode) String() string {
	switch m {
	case ReadOnly:
		return "READ ONLY"
	case ReadWrite:
		return "READ WRITE"
	}
	return "AccessMode(" + strconv.Itoa(int(m)) + ")"
}

// TransactionAccessMode is a <transaction access mode>: READ ONLY or READ
// WRITE.
type TransactionAccessMode struct {
	Pos
	Mode AccessMode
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

func (*SessionActivity) isProgramActivity()     {}
func (*TransactionActivity) isProgramActivity() {}

func (*CommitCommand) isEndTransactionCommand()   {}
func (*RollbackCommand) isEndTransactionCommand() {}

func (*SessionSetSchemaClause) isSessionSetClause()                {}
func (*SessionSetGraphClause) isSessionSetClause()                 {}
func (*SessionSetTimeZoneClause) isSessionSetClause()              {}
func (*SessionSetGraphParameterClause) isSessionSetClause()        {}
func (*SessionSetBindingTableParameterClause) isSessionSetClause() {}
func (*SessionSetValueParameterClause) isSessionSetClause()        {}

func (*SessionSetGraphParameterClause) isSessionSetParameterClause()        {}
func (*SessionSetBindingTableParameterClause) isSessionSetParameterClause() {}
func (*SessionSetValueParameterClause) isSessionSetParameterClause()        {}

func (*TransactionAccessMode) isTransactionMode() {}
