package parser_test

import (
	"strings"

	"pgregory.net/rapid"
)

// Generators of valid GQL programs, drawn from ISO's grammar, for the print,
// re-parse, compare-equal property (print_test.go, ADR 0052 Testing 5). Each
// generator writes text, not a tree: the parser builds the tree, so the
// property needs no generator of trees to agree with the parser on shapes.
//
// The text is valid by construction. Where ISO's operand rules (expr.go's
// operand sets) restrict what may stand where, the generators follow them: a
// value is drawn as a boolean or as a plain value, and every compound operand
// is parenthesised. A generated program that does not parse is a failure of
// the property in its own right: either the generator strays from ISO, which
// is a bug here, or the parser refuses ISO, which is a bug there.
//
// The generators cover the grammar's main families, not each of its 814
// productions; the per-production test rows, every one held to the same
// property by testProduction, are the census. A shape found missing is added
// here.

// gen draws one program's pieces from t. depth bounds the nesting still
// allowed, so a draw terminates.
type gen struct {
	t     *rapid.T
	depth int
}

// pick draws one of alternatives and returns its text. At depth 0 only the
// first is drawn, so the first alternative of every recursive choice is a leaf.
func (g *gen) pick(label string, alternatives ...func() string) string {
	if g.depth <= 0 {
		return alternatives[0]()
	}
	i := rapid.IntRange(0, len(alternatives)-1).Draw(g.t, label)
	g.depth--
	defer func() { g.depth++ }()
	return alternatives[i]()
}

// from draws one of choices.
func (g *gen) from(label string, choices ...string) string {
	return rapid.SampledFrom(choices).Draw(g.t, label)
}

// maybe draws whether to write s, and returns s or "".
func (g *gen) maybe(label, s string) string {
	if rapid.Bool().Draw(g.t, label) {
		return s
	}
	return ""
}

// some draws between lo and hi texts from each and joins them with sep.
func (g *gen) some(label string, lo, hi int, sep string, each func() string) string {
	n := rapid.IntRange(lo, hi).Draw(g.t, label)
	parts := make([]string, n)
	for i := range parts {
		parts[i] = each()
	}
	return strings.Join(parts, sep)
}

// join writes parts with one space between those that are not empty.
func join(parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " ")
}

// --- names ---

// variable draws a <binding variable>, which ISO makes a <regular
// identifier>: never a delimited one.
func (g *gen) variable() string {
	return g.from("variable", "a", "b", "n", "m", "x", "y", "_v1", "名前", "name", "Ünïcode")
}

func (g *gen) label() string {
	return g.from("label", "Person", "City", "KNOWS", "lives_in", "`Odd Label`", `"Q""uote"`)
}

func (g *gen) property() string {
	return g.from("property", "name", "age", "p", "`weird prop`", `"since"`)
}

func (g *gen) parameter() string {
	return g.from("parameter", "$p", "$limit", "$1st", `$"param name"`, "$`acc`")
}

func (g *gen) graphTypeName() string { return g.from("graph type", "t", "social", "`Graph Type`") }

// schemaPath draws the <catalog schema parent and name> of CREATE and DROP
// SCHEMA, which ISO makes absolute.
func (g *gen) schemaPath() string {
	return g.from("schema path", "/s", "/a/b/c", "/`odd dir`/x")
}

// schemaReference draws a <schema reference>. The root, /, is left out: before
// a non-reserved word such as GRAPH it reads as a path into a schema of that
// name, which no generator can tell from what follows.
func (g *gen) schemaReference() string {
	return g.from("schema reference", "/s", "/a/b/c", "../s", "../../s", "/`odd dir`/x", "HOME_SCHEMA", "CURRENT_SCHEMA", ".")
}

// --- literals ---

func (g *gen) literal() string {
	return g.pick("literal",
		g.numericLiteral,
		g.stringLiteral,
		func() string { return g.from("simple literal", "TRUE", "false", "UNKNOWN", "NULL") },
		g.temporalLiteral,
		func() string { return g.from("byte string", "X'0aF1'", "x''", "X'00 ff'") },
		func() string { return "[" + g.some("list", 0, 3, ", ", g.literal) + "]" },
		g.recordLiteral,
	)
}

func (g *gen) numericLiteral() string {
	return g.from("number", "0", "1", "42", "1_000", "0x1F", "0o17", "0b1010", "0x_ff",
		"1.5", ".5", "1.", "1e3", "2.5E-3", "7M", "3.25d", "1.5f", "6E+2D")
}

func (g *gen) stringLiteral() string {
	return g.from("string", "'x'", `"double"`, "'it''s'", `'tab\there'`, `@'no\escape'`, `'été'`, `''`, `"say ""hi"""`)
}

func (g *gen) temporalLiteral() string {
	return g.from("temporal", "DATE '2020-01-01'", "TIME '10:00:00'", "TIMESTAMP '2020-01-01T00:00:00'",
		"DATETIME '2020-01-01 10:00'", "DURATION 'P1D'", "DURATION 'PT1H30M'", "date '1999-12-31'")
}

func (g *gen) recordLiteral() string {
	field := func() string { return g.property() + ": " + g.literal() }
	return g.maybe("RECORD", "RECORD ") + "{" + g.some("fields", 0, 2, ", ", field) + "}"
}

// --- value expressions ---

// value draws a value expression of no particular type: it may stand anywhere
// a <value expression> may.
func (g *gen) value() string {
	return g.pick("value",
		g.primary,
		g.boolean,
		g.arithmetic,
		g.concatenation,
		func() string { return g.from("sign", "-", "+") + " " + g.paren(g.primary()) },
		g.caseExpression,
		g.function,
	)
}

// numeric draws a value that is not a boolean, for the operand of a function
// whose operand ISO types, such as ABS or UPPER: a primary, or a compound
// value in parentheses, which is a primary too.
func (g *gen) numeric() string {
	return g.pick("numeric",
		g.primary,
		func() string { return g.paren(g.value()) },
		func() string { return g.from("sign", "-", "+") + " " + g.primary() },
		g.function,
	)
}

// primary draws a <value expression primary>, which needs no parentheses as
// an operand.
func (g *gen) primary() string {
	return g.pick("primary",
		g.variable,
		g.literal,
		func() string { return g.variable() + "." + g.property() },
		g.parameter,
		func() string { return "(" + g.value() + ")" },
		func() string { return "CAST(" + g.value() + " AS " + g.valueType() + ")" },
		func() string { return "[" + g.some("list", 0, 3, ", ", g.value) + "]" },
		func() string {
			return g.from("list kw", "LIST", "ARRAY") + "[" + g.some("list", 1, 2, ", ", g.value) + "]"
		},
		func() string { return "SESSION_USER" },
		func() string {
			return "LET " + g.some("defs", 1, 2, ", ", func() string { return g.variable() + " = " + g.value() }) + " IN " + g.value() + " END"
		},
		func() string { return "VALUE { " + g.query() + " }" },
	)
}

// listValue draws a <list value expression>: list primaries, concatenated.
func (g *gen) listValue() string {
	list := func() string {
		return g.pick("list primary",
			func() string { return "[" + g.some("list", 0, 3, ", ", g.value) + "]" },
			g.variable,
			g.parameter,
			func() string { return g.variable() + "." + g.property() },
		)
	}
	return g.some("list concatenation", 1, 2, " || ", list)
}

// paren parenthesises a compound operand.
func (g *gen) paren(s string) string { return "(" + s + ")" }

func (g *gen) arithmetic() string {
	return g.paren(g.value()) + " " + g.from("arithmetic", "+", "-", "*", "/") + " " + g.paren(g.value())
}

func (g *gen) concatenation() string {
	return g.primary() + " || " + g.primary()
}

// boolean draws a <boolean value expression>.
func (g *gen) boolean() string {
	return g.pick("boolean",
		func() string { return g.from("truth", "TRUE", "FALSE", "UNKNOWN") },
		g.comparison,
		func() string { return "NOT " + g.paren(g.boolean()) },
		func() string {
			return g.paren(g.boolean()) + " " + g.from("connective", "AND", "OR", "XOR") + " " + g.paren(g.boolean())
		},
		func() string {
			return g.paren(g.boolean()) + " IS " + g.maybe("NOT", "NOT ") + g.from("truth value", "TRUE", "FALSE", "UNKNOWN")
		},
		func() string { return g.primary() + " IS " + g.maybe("NOT", "NOT ") + "NULL" },
		func() string {
			return g.variable() + " IS " + g.maybe("NOT", "NOT ") + "LABELED " + g.labelExpression()
		},
		func() string { return g.variable() + " IS " + g.maybe("NOT", "NOT ") + "DIRECTED" },
		func() string {
			return g.variable() + " IS " + g.maybe("NOT", "NOT ") + g.from("endpoint", "SOURCE", "DESTINATION") + " OF " + g.variable()
		},
		func() string { return g.primary() + " IS " + g.maybe("NOT", "NOT ") + "TYPED " + g.valueType() },
		func() string { return "EXISTS { " + g.graphPattern() + " }" },
		func() string { return "ALL_DIFFERENT(" + g.variable() + ", " + g.variable() + ")" },
		func() string { return "SAME(" + g.variable() + ", " + g.variable() + ")" },
		func() string { return "PROPERTY_EXISTS(" + g.variable() + ", " + g.property() + ")" },
	)
}

func (g *gen) comparison() string {
	return g.paren(g.value()) + " " + g.from("comparison", "=", "<>", "<", ">", "<=", ">=") + " " + g.paren(g.value())
}

func (g *gen) caseExpression() string {
	return g.pick("case",
		func() string { return "NULLIF(" + g.value() + ", " + g.value() + ")" },
		func() string { return "COALESCE(" + g.value() + ", " + g.some("coalesce", 1, 2, ", ", g.value) + ")" },
		func() string {
			when := func() string { return "WHEN " + g.boolean() + " THEN " + g.value() }
			return "CASE " + g.some("whens", 1, 2, " ", when) + g.maybe("else", " ELSE "+g.value()) + " END"
		},
		func() string {
			when := func() string { return "WHEN " + g.literal() + " THEN " + g.value() }
			return "CASE " + g.from("case operand", "a", "n.p", "$p", "1") + " " + g.some("whens", 1, 2, " ", when) + " END"
		},
	)
}

func (g *gen) function() string {
	one := func(name string) func() string { return func() string { return name + "(" + g.numeric() + ")" } }
	return g.pick("function",
		one("ABS"),
		func() string { return "upper(" + g.primary() + ")" },
		func() string { return "LOWER(" + g.primary() + ")" },
		func() string { return "CHAR_LENGTH(" + g.primary() + ")" },
		one("SIN"),
		one("FLOOR"),
		one("SQRT"),
		func() string { return "ELEMENT_ID(" + g.variable() + ")" },
		func() string { return "MOD(" + g.numeric() + ", " + g.numeric() + ")" },
		func() string { return "POWER(" + g.numeric() + ", " + g.numeric() + ")" },
		func() string {
			return "TRIM(" + g.from("trim spec", "", "BOTH ", "LEADING ", "TRAILING ") + "'x' FROM " + g.primary() + ")"
		},
		func() string { return "LEFT(" + g.primary() + ", 2)" },
		func() string { return "CURRENT_DATE" },
		func() string { return "LOCAL_TIMESTAMP" },
		func() string { return "DURATION_BETWEEN(" + g.primary() + ", " + g.primary() + ")" },
		func() string { return "SIZE(" + g.listValue() + ")" },
		func() string { return "PATH_LENGTH(" + g.variable() + ")" },
	)
}

// aggregate draws an aggregate function, which a RETURN may hold.
func (g *gen) aggregate() string {
	return g.pick("aggregate",
		func() string { return "COUNT(*)" },
		func() string {
			return g.from("aggregate fn", "COUNT", "SUM", "AVG", "MIN", "MAX", "COLLECT_LIST", "STDDEV_SAMP") +
				"(" + g.maybe("set quantifier", g.from("quantifier", "DISTINCT ", "ALL ")) + g.numeric() + ")"
		},
		func() string { return "PERCENTILE_CONT(" + g.numeric() + ", 0.5)" },
	)
}

// --- types ---

func (g *gen) valueType() string {
	return g.pick("type",
		g.predefinedType,
		func() string {
			return g.from("list", "LIST", "ARRAY") + "<" + g.valueType() + ">" + g.maybe("max", "[4]")
		},
		func() string { return g.predefinedType() + " " + g.from("postfix list", "LIST", "ARRAY") },
		func() string {
			field := func() string { return g.property() + " " + g.maybe("typed", ":: ") + g.valueType() }
			return g.maybe("RECORD", "RECORD ") + "{" + g.some("fields", 0, 2, ", ", field) + "}"
		},
		func() string { return g.from("special", "ANY", "ANY RECORD", "PATH", "NULL", "NOTHING", "ANY VALUE") },
		func() string { return g.from("ref", "ANY NODE", "VERTEX", "ANY EDGE", "RELATIONSHIP") },
	)
}

func (g *gen) predefinedType() string {
	t := g.from("predefined", "BOOL", "BOOLEAN", "STRING", "VARCHAR(10)", "CHAR(2)", "BYTES", "BINARY(4)",
		"INT", "INTEGER", "INT8", "INT32", "BIGINT", "SMALLINT", "UINT16", "UNSIGNED INTEGER", "INTEGER64",
		"FLOAT", "FLOAT32", "DOUBLE", "DOUBLE PRECISION", "REAL", "DECIMAL(10, 2)", "DEC", "FLOAT(10)",
		"DATE", "LOCAL DATETIME", "ZONED DATETIME", "TIMESTAMP WITH TIME ZONE", "TIME WITHOUT TIME ZONE",
		"LOCAL TIME", "DURATION(YEAR TO MONTH)", "DURATION(DAY TO SECOND)")
	if t == "DEC" {
		return t // ISO admits DECIMAL's NOT NULL only after a precision
	}
	return t + g.maybe("not null", " NOT NULL")
}

// --- label expressions and patterns ---

func (g *gen) labelExpression() string {
	return g.pick("label expression",
		g.label,
		func() string { return "%" },
		func() string { return "!" + g.labelPrimary() },
		func() string { return g.labelPrimary() + " & " + g.labelPrimary() },
		func() string { return g.labelPrimary() + " | " + g.labelPrimary() },
	)
}

func (g *gen) labelPrimary() string {
	return g.pick("label primary", g.label, func() string { return "(" + g.labelExpression() + ")" })
}

// filler draws an <element pattern filler>, whose predicate is a WHERE clause
// or a property specification, never both.
func (g *gen) filler() string {
	predicate := g.pick("element predicate",
		func() string { return "" },
		func() string {
			return "{" + g.some("props", 1, 2, ", ", func() string { return g.property() + ": " + g.value() }) + "}"
		},
		func() string { return "WHERE " + g.boolean() },
	)
	return join(
		g.maybe("element variable", g.variable()),
		g.maybe("label", g.from("is label", ":", "IS ")+g.labelExpression()),
		predicate,
	)
}

func (g *gen) nodePattern() string { return "(" + g.filler() + ")" }

func (g *gen) edgePattern() string {
	if rapid.Bool().Draw(g.t, "abbreviated") {
		return g.from("abbreviated edge", "->", "<-", "~", "<~", "~>", "<->", "-")
	}
	open, closing := g.edgeDelimiters()
	return open + g.filler() + closing
}

func (g *gen) edgeDelimiters() (string, string) {
	d := rapid.SampledFrom([][2]string{
		{"-[", "]->"}, {"<-[", "]-"}, {"~[", "]~"}, {"<~[", "]~"}, {"~[", "]~>"}, {"<-[", "]->"}, {"-[", "]-"},
	}).Draw(g.t, "full edge")
	return d[0], d[1]
}

func (g *gen) quantifier() string {
	return g.from("quantifier", "", "*", "+", "?", "{2}", "{1,3}", "{,4}", "{1,}")
}

// pathTerm draws a <path term>: elements, alternating node and edge.
func (g *gen) pathTerm() string {
	parts := []string{g.pathFactor()}
	for range rapid.IntRange(0, 2).Draw(g.t, "hops") {
		parts = append(parts, g.edgePattern()+g.edgeQuantifier(), g.pathFactor())
	}
	return strings.Join(parts, " ")
}

func (g *gen) edgeQuantifier() string {
	q := g.from("edge quantifier", "", "", "*", "+", "{1,2}")
	if q == "" {
		return ""
	}
	return " " + q
}

func (g *gen) pathFactor() string {
	return g.pick("path factor",
		g.nodePattern,
		func() string {
			return "(" + g.maybe("subpath variable", g.variable()+" = ") + g.pathExpression() +
				g.maybe("subpath where", " WHERE "+g.boolean()) + ")" + g.quantifier()
		},
	)
}

func (g *gen) pathExpression() string {
	return g.pick("path expression",
		g.pathTerm,
		func() string { return g.pathTerm() + " | " + g.pathTerm() },
		func() string { return g.pathTerm() + " |+| " + g.pathTerm() },
	)
}

func (g *gen) pathPattern() string {
	prefix := g.from("path prefix", "", "WALK", "TRAIL PATH", "SIMPLE", "ACYCLIC PATHS", "ALL", "ANY",
		"ANY 2", "ALL SHORTEST", "ANY SHORTEST TRAIL", "SHORTEST 2 GROUPS", "SHORTEST 3 PATHS")
	return join(g.maybe("path variable", g.variable()+" ="), prefix, g.pathExpression())
}

func (g *gen) graphPattern() string {
	mode := g.from("match mode", "", "REPEATABLE ELEMENTS", "DIFFERENT EDGES", "DIFFERENT RELATIONSHIP BINDINGS")
	return join(mode, g.some("paths", 1, 2, ", ", g.pathPattern),
		g.maybe("keep", "KEEP "+g.from("keep", "WALK", "ANY SHORTEST")),
		g.maybe("graph where", "WHERE "+g.boolean()))
}

// --- statements ---

func (g *gen) returnItem() string {
	return g.pick("return item",
		func() string { return g.value() + g.maybe("alias", " AS "+g.variable()) },
		func() string { return g.aggregate() + " AS " + g.variable() },
	)
}

func (g *gen) returnStatement() string {
	items := g.pick("return items",
		func() string { return g.some("items", 1, 3, ", ", g.returnItem) },
		func() string { return "*" },
	)
	return join("RETURN", g.maybe("quantifier", g.from("distinct", "DISTINCT", "ALL")), items,
		g.maybe("group by", "GROUP BY "+g.some("grouping", 1, 2, ", ", g.variable)),
		g.orderAndPage())
}

func (g *gen) orderAndPage() string {
	sort := func() string {
		return join(g.value(), g.from("ordering", "", "ASC", "DESCENDING"), g.from("nulls", "", "NULLS FIRST", "NULLS LAST"))
	}
	return join(
		g.maybe("order by", "ORDER BY "+g.some("sort keys", 1, 2, ", ", sort)),
		g.maybe("offset", g.from("offset kw", "OFFSET", "SKIP")+" "+g.from("count", "1", "$n")),
		g.maybe("limit", "LIMIT "+g.from("count", "10", "$n")),
	)
}

// statement draws a <simple query statement> or a CALL.
func (g *gen) statement() string {
	return g.pick("statement",
		func() string { return join(g.maybe("optional", "OPTIONAL"), "MATCH", g.graphPattern()) },
		func() string { return g.from("filter", "FILTER", "FILTER WHERE") + " " + g.boolean() },
		func() string {
			return "LET " + g.some("lets", 1, 2, ", ", func() string { return g.maybe("VALUE", "VALUE ") + g.variable() + " = " + g.value() })
		},
		func() string {
			return "FOR " + g.variable() + " IN " + g.listValue() + g.maybe("ordinality", " WITH "+g.from("ord", "ORDINALITY", "OFFSET")+" "+g.variable())
		},
		func() string { return "ORDER BY " + g.value() },
		func() string { return "LIMIT 3" },
		func() string { return "CALL { " + g.query() + " }" },
		func() string { return "CALL (" + g.variable() + ") { " + g.query() + " }" },
		func() string {
			return "CALL proc(" + g.some("args", 0, 2, ", ", g.value) + ")" + g.maybe("yield", " YIELD "+g.variable())
		},
		func() string { return "OPTIONAL CALL { " + g.query() + " }" },
	)
}

func (g *gen) dataModifying() string {
	return g.pick("data-modifying",
		func() string { return "INSERT " + g.insertPattern() },
		func() string { return "SET " + g.some("set items", 1, 3, ", ", g.setItem) },
		func() string { return "REMOVE " + g.some("remove items", 1, 3, ", ", g.removeItem) },
		func() string {
			return join(g.from("delete mode", "", "DETACH", "NODETACH"), "DELETE", g.some("delete items", 1, 2, ", ", g.value))
		},
	)
}

func (g *gen) setItem() string {
	return g.pick("set item",
		func() string { return g.variable() + "." + g.property() + " = " + g.value() },
		func() string { return g.variable() + " " + g.from("is", ":", "IS") + " " + g.label() },
		func() string { return g.variable() + " = {" + g.property() + ": " + g.value() + "}" },
	)
}

func (g *gen) removeItem() string {
	return g.pick("remove item",
		func() string { return g.variable() + "." + g.property() },
		func() string { return g.variable() + " " + g.from("is", ":", "IS") + " " + g.label() },
	)
}

func (g *gen) insertFiller() string {
	labels := func() string { return g.from("is label", ":", "IS ") + g.some("labels", 1, 2, "&", g.label) }
	props := func() string {
		return "{" + g.some("props", 1, 2, ", ", func() string { return g.property() + ": " + g.value() }) + "}"
	}
	return join(g.maybe("variable", g.variable()), g.maybe("labels", labels()), g.maybe("props", props()))
}

func (g *gen) insertPattern() string {
	path := func() string {
		text := "(" + g.insertFiller() + ")"
		for range rapid.IntRange(0, 2).Draw(g.t, "insert hops") {
			d := rapid.SampledFrom([][2]string{{"-[", "]->"}, {"<-[", "]-"}, {"~[", "]~"}}).Draw(g.t, "insert edge")
			text += " " + d[0] + g.insertFiller() + d[1] + " "
			text += "(" + g.insertFiller() + ")"
		}
		return text
	}
	return g.some("insert paths", 1, 2, ", ", path)
}

// dataModifyingQuery draws a <linear data-modifying statement>: query
// statements and at least one data-modifying statement, then an optional
// RETURN. ISO admits one only as a statement of a procedure, never inside a
// query.
func (g *gen) dataModifyingQuery() string {
	stmt := func() string {
		return g.pick("data-modifying statement", g.dataModifying, g.statement, g.dataModifying)
	}
	return join(g.maybe("use", "USE "+g.graphRef()), g.some("data statements", 0, 2, " ", stmt), g.dataModifying(),
		g.maybe("data result", g.returnStatement()))
}

// linearQuery draws a linear query: statements, then a result.
func (g *gen) linearQuery() string {
	if rapid.IntRange(0, 4).Draw(g.t, "select") == 0 {
		return "SELECT " + g.maybe("distinct", "DISTINCT ") + g.some("select items", 1, 2, ", ", g.returnItem) +
			" FROM " + g.graphRef() + " MATCH " + g.graphPattern()
	}
	stmts := g.some("statements", 0, 3, " ", g.statement)
	result := g.pick("result",
		g.returnStatement,
		func() string { return "FINISH" },
	)
	return join(g.maybe("use", "USE "+g.graphRef()), stmts, result)
}

func (g *gen) graphRef() string {
	return g.from("graph ref", "g", "/g", "/a/g", "../s/g", "CURRENT_GRAPH", "HOME_GRAPH", "$$g", "CURRENT_PROPERTY_GRAPH")
}

// query draws a composite query: linear queries joined by set operators.
func (g *gen) query() string {
	q := g.linearQuery()
	for range rapid.IntRange(0, 1).Draw(g.t, "conjunctions") {
		op := g.from("set operator", "UNION", "UNION ALL", "EXCEPT DISTINCT", "INTERSECT", "OTHERWISE")
		q += " " + op + " " + g.linearQuery()
	}
	return q
}

// --- catalog ---

func (g *gen) catalogStatement() string {
	return g.pick("catalog",
		func() string { return "CREATE SCHEMA " + g.maybe("if not exists", "IF NOT EXISTS ") + g.schemaPath() },
		func() string { return "DROP SCHEMA " + g.maybe("if exists", "IF EXISTS ") + g.schemaPath() },
		g.createGraphType,
		func() string {
			return "DROP " + g.maybe("property", "PROPERTY ") + "GRAPH TYPE " + g.maybe("if exists", "IF EXISTS ") + g.graphTypeName()
		},
		func() string {
			return join(g.from("create graph", "CREATE GRAPH", "CREATE OR REPLACE PROPERTY GRAPH", "CREATE GRAPH IF NOT EXISTS"),
				g.from("graph name", "g", "/s/g", "`My Graph`"), g.graphSource())
		},
		func() string {
			return "DROP GRAPH " + g.maybe("if exists", "IF EXISTS ") + g.from("graph name", "g", "/s/g")
		},
	)
}

func (g *gen) graphSource() string {
	return g.from("graph source", "ANY", ":: ANY", "ANY PROPERTY GRAPH", "TYPED t", ":: t", "LIKE g", "ANY AS COPY OF g",
		"TYPED /s/t AS COPY OF /s/g", "{ (:A) }", "TYPED { (a :A), (a)-[:E]->(a) }")
}

func (g *gen) createGraphType() string {
	head := g.from("create graph type", "CREATE GRAPH TYPE", "CREATE PROPERTY GRAPH TYPE",
		"CREATE OR REPLACE GRAPH TYPE", "CREATE GRAPH TYPE IF NOT EXISTS")
	source := g.pick("graph type source",
		func() string {
			return g.maybe("AS", "AS ") + "{ " + g.some("element types", 1, 3, ", ", g.elementType) + " }"
		},
		func() string { return "AS COPY OF " + g.from("copy source", "t", "/s/t", "../s/t") },
		func() string { return "LIKE " + g.from("like source", "g", "/s/g") },
	)
	return join(head, g.graphTypeName(), source)
}

func (g *gen) propertyTypes() string {
	prop := func() string { return g.property() + " " + g.maybe("typed", ":: ") + g.valueType() }
	return "{" + g.some("property types", 0, 3, ", ", prop) + "}"
}

// labelSet draws a <label set phrase>: LABEL and one label, or LABELS or
// <is or colon> and a label set.
func (g *gen) labelSet() string {
	if rapid.Bool().Draw(g.t, "single label") {
		return "LABEL " + g.label()
	}
	return g.from("label set phrase", ":", "IS ", "LABELS ") + g.some("label set", 1, 2, " & ", g.label)
}

func (g *gen) elementType() string {
	return g.pick("element type",
		func() string {
			return "(" + join(g.maybe("node alias", "a"), g.maybe("node labels", g.labelSet()), g.maybe("node props", g.propertyTypes())) + ")"
		},
		func() string {
			return join(g.from("node kw", "NODE", "NODE TYPE", "VERTEX"), g.label(),
				"("+join(g.maybe("node alias", "a"), g.maybe("node labels", g.labelSet()))+")")
		},
		func() string {
			open, closing := g.typeEdgeDelimiters()
			endpoint := func() string { return "(" + g.from("endpoint", "a", ":A", "", "LABEL B") + ")" }
			filler := g.pick("edge filler",
				g.labelSet,
				g.propertyTypes,
				func() string { return g.labelSet() + " " + g.propertyTypes() },
			)
			return endpoint() + open + filler + closing + endpoint()
		},
		func() string {
			return join(g.from("directed", "DIRECTED EDGE", "DIRECTED RELATIONSHIP TYPE", "UNDIRECTED EDGE"),
				g.label(), g.maybe("edge labels", g.labelSet()), "CONNECTING (a "+g.from("connector", "TO", "->", "~")+" b)")
		},
	)
}

func (g *gen) typeEdgeDelimiters() (string, string) {
	d := rapid.SampledFrom([][2]string{{"-[", "]->"}, {"<-[", "]-"}, {"~[", "]~"}}).Draw(g.t, "type edge")
	return d[0], d[1]
}

// --- programs ---

// procedure draws a <procedure body>: an optional AT schema, binding variable
// definitions, and statements joined by NEXT.
func (g *gen) procedure() string {
	def := func() string {
		return g.pick("definition",
			func() string { return "VALUE " + g.variable() + " = " + g.value() },
			func() string {
				return g.from("graph def", "GRAPH", "PROPERTY GRAPH") + " " + g.variable() + " = " + g.graphRef()
			},
			func() string {
				return g.from("table def", "TABLE", "BINDING TABLE") + " " + g.variable() + " = { " + g.query() + " }"
			},
		)
	}
	statement := func() string {
		return g.pick("program statement", g.query, g.catalogStatement, g.dataModifyingQuery)
	}
	next := func() string {
		return "NEXT " + g.maybe("yield", "YIELD "+g.variable()+" ") + statement()
	}
	return join(g.maybe("at", "AT "+g.schemaReference()), g.some("definitions", 0, 1, " ", def), statement(), g.some("nexts", 0, 2, " ", next))
}

func (g *gen) sessionCommand() string {
	return g.pick("session command",
		func() string { return "SESSION SET SCHEMA " + g.schemaReference() },
		func() string { return "SESSION SET " + g.maybe("property", "PROPERTY ") + "GRAPH " + g.graphRef() },
		func() string { return "SESSION SET TIME ZONE " + g.stringLiteral() },
		func() string {
			return "SESSION SET VALUE " + g.maybe("if not exists", "IF NOT EXISTS ") + g.parameter() + " = " + g.value()
		},
		func() string { return "SESSION SET GRAPH " + g.parameter() + " = " + g.graphRef() },
		func() string { return "SESSION SET BINDING TABLE " + g.parameter() + " = { " + g.query() + " }" },
	)
}

func (g *gen) sessionReset() string {
	return "SESSION RESET" + g.from("reset target", "", " ALL PARAMETERS", " ALL CHARACTERISTICS", " SCHEMA",
		" PROPERTY GRAPH", " TIME ZONE", " PARAMETER $p", " $p")
}

// program draws a <GQL-program>.
func (g *gen) program() string {
	return g.pick("program",
		g.procedure,
		func() string {
			start := "START TRANSACTION" + g.from("access mode", "", " READ ONLY", " READ WRITE")
			return join(start, g.procedure(), g.from("end", "COMMIT", "ROLLBACK", "commit"))
		},
		func() string {
			return g.some("sets", 1, 2, " ", g.sessionCommand) + g.maybe("resets", " "+g.sessionReset())
		},
		g.sessionReset,
		func() string { return g.procedure() + " " + g.from("close", "SESSION CLOSE", "COMMIT", "ROLLBACK") },
		func() string { return "SESSION CLOSE" },
	)
}

// genProgram is the rapid generator of whole programs. maxDepth bounds the
// nesting of the drawn choices.
func genProgram(maxDepth int) *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		g := &gen{t: t, depth: maxDepth}
		return g.program()
	})
}

// genValueProgram draws a program that is one RETURN of a value expression,
// which exercises the expression engine harder than whole programs do.
func genValueProgram(maxDepth int) *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		g := &gen{t: t, depth: maxDepth}
		return "RETURN " + g.value()
	})
}

// genPatternProgram draws a program that is one MATCH and a RETURN, which
// exercises the pattern grammar.
func genPatternProgram(maxDepth int) *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		g := &gen{t: t, depth: maxDepth}
		return "MATCH " + g.graphPattern() + " RETURN *"
	})
}

// genSchemaProgram draws a program that is one graph type DDL statement, the
// subset gqlc's schema layer reads.
func genSchemaProgram(maxDepth int) *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		g := &gen{t: t, depth: maxDepth}
		return g.createGraphType()
	})
}
