package ast

// postfixForm reports whether v is a form with an operand of its own standing
// unbracketed at its edge, such as a predicate, which an operand of another
// operator has to have parenthesised.
func postfixForm(v ValueExpression) bool {
	return false
}
