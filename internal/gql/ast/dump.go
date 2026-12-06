package ast

import (
	"fmt"
	"reflect"
	"strings"
)

// Dump renders a tree as indented text, one field per line, for golden tests
// and for reading. A node prints as its type name and position, then each
// field that is set, indented by two spaces:
//
//	Program @1:1
//	  Activity: TransactionActivity @1:1
//	    End: EndTransactionCommand @1:1
//	      Commit: true
//
// A field holding its zero value (nil, false, 0, "", an empty slice) is left
// out, so a test pins only what the source said. A slice prints its length,
// then each element as [i]. Strings print quoted, and a value with a String
// method prints through it.
//
// Dump walks any value the parser builds; it panics on a map, a channel or a
// function, which no node holds.
func Dump(n Node) string {
	if n == nil {
		return "nil\n"
	}
	var b strings.Builder
	d := dumper{&b}
	d.value(reflect.ValueOf(n), 0)
	return b.String()
}

type dumper struct{ b *strings.Builder }

var (
	posType      = reflect.TypeFor[Pos]()
	stringerType = reflect.TypeFor[fmt.Stringer]()
)

// value writes v, whose first line continues the current one, and whose other
// lines are indented by depth.
func (d dumper) value(v reflect.Value, depth int) {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			d.b.WriteString("nil\n")
			return
		}
		d.value(v.Elem(), depth)
	case reflect.Struct:
		d.node(v, depth)
	case reflect.Slice:
		fmt.Fprintf(d.b, "[%d]\n", v.Len())
		for i := range v.Len() {
			d.indent(depth + 1)
			fmt.Fprintf(d.b, "[%d] ", i)
			d.value(v.Index(i), depth+1)
		}
	case reflect.String:
		fmt.Fprintf(d.b, "%q\n", v.String())
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		d.scalar(v)
	default:
		panic(fmt.Sprintf("ast.Dump: a node holds a %s, which Dump does not print", v.Kind()))
	}
}

func (d dumper) scalar(v reflect.Value) {
	if v.Type().Implements(stringerType) {
		fmt.Fprintf(d.b, "%s\n", v.Interface())
		return
	}
	fmt.Fprintf(d.b, "%v\n", v.Interface())
}

// node writes a struct: its type name, its embedded Pos when it has one, and
// then each field that is set.
func (d dumper) node(v reflect.Value, depth int) {
	t := v.Type()
	d.b.WriteString(t.Name())
	if p, ok := v.Interface().(Node); ok {
		fmt.Fprintf(d.b, " @%s", p.Position())
	}
	d.b.WriteByte('\n')
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() || (f.Anonymous && f.Type == posType) || v.Field(i).IsZero() {
			continue
		}
		d.indent(depth + 1)
		d.b.WriteString(f.Name + ": ")
		d.value(v.Field(i), depth+1)
	}
}

func (d dumper) indent(depth int) {
	d.b.WriteString(strings.Repeat("  ", depth))
}
