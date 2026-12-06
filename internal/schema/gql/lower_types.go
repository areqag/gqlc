package gql

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
	"github.com/chibidi-io/gqlc/internal/graph"
)

// lowerValueType maps a value type of the tree to its PropertyType and its
// outer NOT NULL. The tree names each spelling (ast.BooleanType.Name and the
// rest), so the scalar types are looked up by name in typeSpellings;
// parameterised types are lowered recursively; and the families gqlc declines
// return their sentinel (ADR 0019).
//
// A value type this switch does not name is the bare ErrUnsupportedType, so
// one added to the tree later is refused rather than guessed at.
func lowerValueType(vt ast.ValueType) (graph.PropertyType, bool, error) {
	if pt, notNull, ok, err := lowerScalarType(vt); ok {
		return pt, notNull, err
	}
	switch t := vt.(type) {
	case *ast.UUIDType:
		return graph.TypeUUID, t.NotNull != nil, nil
	case *ast.VectorType:
		return lowerVectorType(t)
	case *ast.OpenDynamicUnionType, *ast.DynamicPropertyValueType:
		// ANY, ANY VALUE, PROPERTY VALUE and ANY PROPERTY VALUE (ADR 0020).
		return graph.TypeAnyPropertyValue, notNullOfNode(t), nil
	case *ast.ListValueType:
		if t.ElementType == nil {
			return graph.TypeList, t.NotNull != nil, nil
		}
		elem, elemNotNull, err := lowerValueType(t.ElementType)
		if err != nil {
			return "", false, err
		}
		return graph.ListOf(elem, elemNotNull), t.NotNull != nil, nil
	case *ast.RecordType:
		return lowerRecordType(t)
	case *ast.ClosedDynamicUnionType:
		return lowerUnionType(t)
	}
	return "", false, declinedValueType(vt)
}

// declinedValueType names the family of a value type gqlc does not model
// (ADR 0019), or the bare ErrUnsupportedType for one it does not name.
func declinedValueType(vt ast.ValueType) error {
	switch vt.(type) {
	case *ast.PathValueType:
		return ErrPathValueType
	case *ast.NullType, *ast.EmptyType:
		return ErrImmaterialValueType
	case ast.ReferenceValueType:
		return ErrReferenceValueType
	}
	return fmt.Errorf("%w: %T", ErrUnsupportedType, vt)
}

// lowerScalarType lowers the predefined scalar types: each is looked up by
// the name the tree records for it, with the binary integers rounding a width
// onto binaryWidths. ok is false for every other value type.
func lowerScalarType(vt ast.ValueType) (pt graph.PropertyType, notNull, ok bool, err error) {
	switch t := vt.(type) {
	case *ast.SignedBinaryExactNumericType:
		pt, notNull, err = signedInteger(t)
	case *ast.UnsignedBinaryExactNumericType:
		pt, notNull, err = unsignedInteger(t)
	case *ast.DateType:
		pt, notNull = graph.TypeDate, t.NotNull != nil
	case *ast.TemporalDurationType:
		// The qualifier is dropped, as every magnitude qualifier is (ADR 0002).
		pt, notNull = graph.TypeDuration, t.NotNull != nil
	default:
		name, nn, named := scalarName(vt)
		if !named {
			return "", false, false, nil
		}
		pt, notNull, err = spelled(name, nn)
	}
	return pt, notNull, true, err
}

// scalarName is the spelling and NOT NULL of the scalar types the tree names
// by keyword. FLOAT(p) keeps the bare type: whether p counts bits or digits
// is not gqlc's to decide (ADR 0049), so the precision is dropped.
func scalarName(vt ast.ValueType) (string, *ast.NotNull, bool) {
	switch t := vt.(type) {
	case *ast.BooleanType:
		return t.Name, t.NotNull, true
	case *ast.CharacterStringType:
		return t.Name, t.NotNull, true
	case *ast.ByteStringType:
		return t.Name, t.NotNull, true
	case *ast.DecimalExactNumericType:
		return t.Name, t.NotNull, true
	case *ast.ApproximateNumericType:
		return t.Name, t.NotNull, true
	case *ast.DatetimeType:
		return t.Name, t.NotNull, true
	case *ast.LocaldatetimeType:
		return t.Name, t.NotNull, true
	case *ast.TimeType:
		return t.Name, t.NotNull, true
	case *ast.LocaltimeType:
		return t.Name, t.NotNull, true
	}
	return "", nil, false
}

// signedInteger and unsignedInteger lower the two binary exact numeric
// types, keyword or verbose, SIGNED and UNSIGNED prefixing the verbose name as
// typeSpellings spells it.
func signedInteger(t *ast.SignedBinaryExactNumericType) (graph.PropertyType, bool, error) {
	if t.Verbose == nil {
		return binaryInteger(t.Name, t.Precision, t.NotNull)
	}
	name := t.Verbose.Name
	if t.Signed {
		name = "SIGNED " + name
	}
	return binaryInteger(name, t.Verbose.Precision, notNullOf(t.NotNull, t.Verbose.NotNull))
}

func unsignedInteger(t *ast.UnsignedBinaryExactNumericType) (graph.PropertyType, bool, error) {
	if t.Verbose == nil {
		return binaryInteger(t.Name, t.Precision, t.NotNull)
	}
	return binaryInteger("UNSIGNED "+t.Verbose.Name, t.Verbose.Precision, notNullOf(t.NotNull, t.Verbose.NotNull))
}

// spelled looks a scalar type up by the name the tree records for it.
func spelled(name string, nn *ast.NotNull) (graph.PropertyType, bool, error) {
	pt, ok := typeSpellings[name]
	if !ok {
		return "", false, fmt.Errorf("%w: %s", ErrUnsupportedType, name)
	}
	return pt, nn != nil, nil
}

// notNullOf is the first non-nil of a type's NOT NULL slots.
func notNullOf(nns ...*ast.NotNull) *ast.NotNull {
	for _, nn := range nns {
		if nn != nil {
			return nn
		}
	}
	return nil
}

// notNullOfNode reads the NOT NULL of the two open dynamic union nodes.
func notNullOfNode(n ast.ValueType) bool {
	switch t := n.(type) {
	case *ast.OpenDynamicUnionType:
		return t.NotNull != nil
	case *ast.DynamicPropertyValueType:
		return t.NotNull != nil
	}
	return false
}

// binaryInteger resolves a binary integer spelling and, for the three heads
// that take one, rounds a parenthesised width up onto binaryWidths: INT(8) is TypeInt8, INT(10) TypeInt16, a width past 256
// the widest constant, and a width of zero the unqualified machine word
// (ADR 0050).
func binaryInteger(name string, prec *ast.Precision, nn *ast.NotNull) (graph.PropertyType, bool, error) {
	pt, notNull, err := spelled(name, nn)
	if err != nil || prec == nil || prec.Value == nil {
		return pt, notNull, err
	}
	bits, ok := precisionBits(prec.Value)
	if !ok {
		return pt, notNull, nil
	}
	widths := binaryWidths[pt]
	if len(widths) == 0 {
		return pt, notNull, nil
	}
	for _, w := range widths {
		if bits <= w.bits {
			return w.pt, notNull, nil
		}
	}
	return widths[len(widths)-1].pt, notNull, nil
}

// precisionBits reads a precision as a count of bits. <unsigned decimal
// integer> admits a leading zero and an underscore between digits, so INT(08)
// and INT(1_6) are read as the numbers they spell. An overflowing width saturates, which is still wider than the
// lattice, and zero is no width at all.
func precisionBits(n *ast.UnsignedInteger) (uint64, bool) {
	bits, err := strconv.ParseUint(strings.ReplaceAll(n.Text, "_", ""), 10, 64)
	if (err != nil && !errors.Is(err, strconv.ErrRange)) || bits == 0 {
		return 0, false
	}
	return bits, true
}

// lowerVectorType lowers VECTOR<elem>(dimension), as resolveVectorType does:
// the dimension is dropped (ADR 0051), and an element that is not a coordinate
// type, or that carries its own NOT NULL, is ErrVectorElementType.
func lowerVectorType(v *ast.VectorType) (graph.PropertyType, bool, error) {
	elem, elemNotNull, err := lowerValueType(v.Element)
	if err != nil {
		return "", false, err
	}
	if elemNotNull {
		return "", false, fmt.Errorf("%w: element %s NOT NULL: a coordinate is never null, so a vector's element takes no qualifier", ErrVectorElementType, elem)
	}
	pt, ok := graph.VectorOf(elem)
	if !ok {
		return "", false, fmt.Errorf("%w: element %s", ErrVectorElementType, elem)
	}
	return pt, v.NotNull != nil, nil
}

// lowerRecordType lowers a <record type>, as resolveRecordType does: a
// braceless RECORD is TypeAnyRecord, RECORD { } the record with no fields, and
// a repeated field name ErrDuplicateFieldName (ADR 0030).
func lowerRecordType(rt *ast.RecordType) (graph.PropertyType, bool, error) {
	notNull := rt.NotNull != nil
	if rt.Fields == nil {
		return graph.TypeAnyRecord, notNull, nil
	}
	if rt.Fields.List == nil {
		return graph.RecordOf(nil), notNull, nil
	}
	declared := rt.Fields.List.Fields
	fields := make([]graph.RecordField, 0, len(declared))
	seen := make(map[string]bool, len(declared))
	for _, ft := range declared {
		name, err := identName(ft.Name)
		if err != nil {
			return "", false, err
		}
		if seen[name] {
			return "", false, fmt.Errorf("%w: %q", ErrDuplicateFieldName, name)
		}
		seen[name] = true
		fieldType, fieldNotNull, err := lowerValueType(ft.Type)
		if err != nil {
			return "", false, err
		}
		fields = append(fields, graph.RecordField{Name: name, Type: fieldType, NotNull: fieldNotNull})
	}
	return graph.RecordOf(fields), notNull, nil
}

// lowerUnionType lowers a <closed dynamic union type>. Neither of its forms
// takes a NOT NULL of its own, so the property is nullable, and a trailing NOT
// NULL is the last member's (ADR 0039).
func lowerUnionType(u *ast.ClosedDynamicUnionType) (graph.PropertyType, bool, error) {
	if u.Components == nil {
		return graph.UnionOf(nil), false, nil
	}
	members := make([]graph.UnionMember, 0, len(u.Components.Types))
	for _, vt := range u.Components.Types {
		memberType, memberNotNull, err := lowerValueType(vt)
		if err != nil {
			return "", false, err
		}
		members = append(members, graph.UnionMember{Type: memberType, NotNull: memberNotNull})
	}
	return graph.UnionOf(members), false, nil
}
