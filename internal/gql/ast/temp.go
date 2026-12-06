package ast

// Area TEMP, bead gqlc-ie2fj.6.14.
//
// The datetime and duration value functions, and DURATION_BETWEEN. The
// operators of <datetime value expression> and <duration value expression>
// are the engine's BinaryExpression and UnaryExpression (expr.go), whatever
// their operands' types, so this file declares only the functions.

// DatetimeValueFunction is a <datetime value function>, a choice: each
// alternative's node implements it.
type DatetimeValueFunction interface {
	ValueExpression
	isDatetimeValueFunction()
}

// DateFunction is a <date function>: Name is CURRENT_DATE, or DATE with
// parentheses and Parameters if any.
type DateFunction struct {
	Pos
	Name       string
	Parameters DateFunctionParameters
}

// TimeFunction is a <time function>: Name is CURRENT_TIME, or ZONED_TIME with
// parentheses and Parameters if any.
type TimeFunction struct {
	Pos
	Name       string
	Parameters TimeFunctionParameters
}

// LocaltimeFunction is a <localtime function>: LOCAL_TIME, and parentheses
// when Parenthesized, holding Parameters if any.
type LocaltimeFunction struct {
	Pos
	Parenthesized bool
	Parameters    TimeFunctionParameters
}

// DatetimeFunction is a <datetime function>: Name is CURRENT_TIMESTAMP, or
// ZONED_DATETIME with parentheses and Parameters if any.
type DatetimeFunction struct {
	Pos
	Name       string
	Parameters DatetimeFunctionParameters
}

// LocaldatetimeFunction is a <localdatetime function>: Name is
// LOCAL_TIMESTAMP, or LOCAL_DATETIME with parentheses and Parameters if any.
type LocaldatetimeFunction struct {
	Pos
	Name       string
	Parameters DatetimeFunctionParameters
}

// DateFunctionParameters is a <date function parameters>, a choice: each
// alternative's node implements it. Its alternatives include nodes of area
// AGGL and LIT.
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

// DatetimeSubtraction is a <datetime subtraction>: DURATION_BETWEEN, its
// Parameters in parentheses, and a Qualifier if any.
type DatetimeSubtraction struct {
	Pos
	Parameters *DatetimeSubtractionParameters
	Qualifier  *TemporalDurationQualifier
}

// DatetimeSubtractionParameters is a <datetime subtraction parameters>: the
// two datetime value expressions, First before the comma and Second after it.
type DatetimeSubtractionParameters struct {
	Pos
	First  ValueExpression
	Second ValueExpression
}

// DurationValueFunction is a <duration value function>, a choice: each
// alternative's node implements it.
type DurationValueFunction interface {
	ValueExpression
	isDurationValueFunction()
}

// DurationFunction is a <duration function>: DURATION and its Parameters in
// parentheses.
type DurationFunction struct {
	Pos
	Parameters DurationFunctionParameters
}

// DurationAbsoluteValueFunction is a <duration absolute value function>: ABS
// and the duration value expression in parentheses.
type DurationAbsoluteValueFunction struct {
	Pos
	Operand ValueExpression
}

func (*DateFunction) isValueExpression()                        {}
func (*DateFunction) isDatetimeValueFunction()                  {}
func (*TimeFunction) isValueExpression()                        {}
func (*TimeFunction) isDatetimeValueFunction()                  {}
func (*LocaltimeFunction) isValueExpression()                   {}
func (*LocaltimeFunction) isDatetimeValueFunction()             {}
func (*DatetimeFunction) isValueExpression()                    {}
func (*DatetimeFunction) isDatetimeValueFunction()              {}
func (*LocaldatetimeFunction) isValueExpression()               {}
func (*LocaldatetimeFunction) isDatetimeValueFunction()         {}
func (*DatetimeSubtraction) isValueExpression()                 {}
func (*DurationFunction) isValueExpression()                    {}
func (*DurationFunction) isDurationValueFunction()              {}
func (*DurationAbsoluteValueFunction) isValueExpression()       {}
func (*DurationAbsoluteValueFunction) isDurationValueFunction() {}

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
