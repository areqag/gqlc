package ast_test

import (
	"reflect"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// TestValueExpressionChoices pins the package doc's decision that a choice
// production whose alternatives are all value expressions, <result>, <cast
// operand> and <case operand>, has no sealed interface of its own: its fields
// are ValueExpression (bd gqlc-ie2fj.6.10.1).
func TestValueExpressionChoices(t *testing.T) {
	want := reflect.TypeFor[ast.ValueExpression]()
	for _, f := range []struct {
		node  any
		field string
	}{
		{ast.SimpleWhenClause{}, "Result"},
		{ast.SearchedWhenClause{}, "Result"},
		{ast.ElseClause{}, "Result"},
		{ast.CastSpecification{}, "Operand"},
		{ast.SimpleCase{}, "Operand"},
	} {
		typ := reflect.TypeOf(f.node)
		sf, ok := typ.FieldByName(f.field)
		if !ok {
			t.Fatalf("%s has no field %s", typ.Name(), f.field)
		}
		if sf.Type != want {
			t.Errorf("%s.%s is %s, want %s", typ.Name(), f.field, sf.Type, want)
		}
	}
}
