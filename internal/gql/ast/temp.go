package ast

// Area TEMP, bead gqlc-ie2fj.6.14.
//
// Laid down by the foundation (gqlc-ie2fj.2.1), generated from ISO's BNF and the
// area partition. Area TEMP owns this file. It declares the node of each of the
// area's productions that another area names, with no fields yet: area TEMP adds
// the fields, and declares the rest of its nodes, here. A production that is a
// choice between alternatives is a sealed interface; the marker methods below
// the types make each alternative's node satisfy it (doc.go).

// DateFunctionParameters is a <date function parameters>, a choice: each
// alternative's node implements it. Its alternatives include nodes of area AGGL
// and LIT.
type DateFunctionParameters interface {
	Node
	isDateFunctionParameters()
}

// DatetimeFunctionParameters is a <datetime function parameters>, a choice:
// each alternative's node implements it. Its alternatives include nodes of area
// AGGL and LIT.
type DatetimeFunctionParameters interface {
	Node
	isDatetimeFunctionParameters()
}

// DurationFunctionParameters is a <duration function parameters>, a choice:
// each alternative's node implements it. Its alternatives include nodes of area
// AGGL and LIT.
type DurationFunctionParameters interface {
	Node
	isDurationFunctionParameters()
}

// TimeFunctionParameters is a <time function parameters>, a choice: each
// alternative's node implements it. Its alternatives include nodes of area AGGL
// and LIT.
type TimeFunctionParameters interface {
	Node
	isTimeFunctionParameters()
}

// The markers that make other areas' nodes alternatives of this area's
// sealed interfaces. They live here so that neither area edits the other's
// file.
func (*DateString) isDateFunctionParameters()            {}
func (*DatetimeString) isDatetimeFunctionParameters()    {}
func (*DurationString) isDurationFunctionParameters()    {}
func (*RecordConstructor) isDateFunctionParameters()     {}
func (*RecordConstructor) isDatetimeFunctionParameters() {}
func (*RecordConstructor) isDurationFunctionParameters() {}
func (*RecordConstructor) isTimeFunctionParameters()     {}
func (*TimeString) isTimeFunctionParameters()            {}
