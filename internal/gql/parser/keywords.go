package parser

// reservedWords are ISO's <reserved word>s, <pre-reserved word>s included. A
// reserved word is never a <regular identifier>: where the grammar wants a
// name, a reserved word has to be delimited. GRAPH, which is non-reserved, can
// name a label; CREATE can only as "CREATE".
//
// Every other word, ISO's <non-reserved word>s and gqlc's extension keywords
// UUID and VECTOR among them, is a regular identifier wherever the grammar
// wants a name, and a keyword wherever the grammar names it.
// keywords_test.go holds the non-reserved list and checks the two apart.
var reservedWords = map[string]struct{}{
	"ABS": {}, "ABSTRACT": {}, "ACOS": {}, "AGGREGATE": {}, "AGGREGATES": {},
	"ALL": {}, "ALL_DIFFERENT": {}, "ALTER": {}, "AND": {}, "ANY": {},
	"ARRAY": {}, "AS": {}, "ASC": {}, "ASCENDING": {}, "ASIN": {}, "AT": {},
	"ATAN": {}, "AVG": {}, "BIG": {}, "BIGINT": {}, "BINARY": {}, "BOOL": {},
	"BOOLEAN": {}, "BOTH": {}, "BTRIM": {}, "BY": {}, "BYTES": {},
	"BYTE_LENGTH": {}, "CALL": {}, "CARDINALITY": {}, "CASE": {}, "CAST": {},
	"CATALOG": {}, "CEIL": {}, "CEILING": {}, "CHAR": {}, "CHARACTERISTICS": {},
	"CHARACTER_LENGTH": {}, "CHAR_LENGTH": {}, "CLEAR": {}, "CLONE": {},
	"CLOSE": {}, "COALESCE": {}, "COLLECT_LIST": {}, "COMMIT": {},
	"CONSTRAINT": {}, "COPY": {}, "COS": {}, "COSH": {}, "COT": {}, "COUNT": {},
	"CREATE": {}, "CURRENT_DATE": {}, "CURRENT_GRAPH": {},
	"CURRENT_PROPERTY_GRAPH": {}, "CURRENT_ROLE": {}, "CURRENT_SCHEMA": {},
	"CURRENT_TIME": {}, "CURRENT_TIMESTAMP": {}, "CURRENT_USER": {}, "DATA": {},
	"DATE": {}, "DATETIME": {}, "DAY": {}, "DEC": {}, "DECIMAL": {},
	"DEGREES": {}, "DELETE": {}, "DESC": {}, "DESCENDING": {}, "DETACH": {},
	"DIRECTORY": {}, "DISTINCT": {}, "DOUBLE": {}, "DROP": {}, "DRYRUN": {},
	"DURATION": {}, "DURATION_BETWEEN": {}, "ELEMENT_ID": {}, "ELSE": {},
	"END": {}, "EXACT": {}, "EXCEPT": {}, "EXISTING": {}, "EXISTS": {},
	"EXP": {}, "FALSE": {}, "FILTER": {}, "FINISH": {}, "FLOAT": {},
	"FLOAT128": {}, "FLOAT16": {}, "FLOAT256": {}, "FLOAT32": {}, "FLOAT64": {},
	"FLOOR": {}, "FOR": {}, "FROM": {}, "FUNCTION": {}, "GQLSTATUS": {},
	"GRANT": {}, "GROUP": {}, "HAVING": {}, "HOME_GRAPH": {},
	"HOME_PROPERTY_GRAPH": {}, "HOME_SCHEMA": {}, "HOUR": {}, "IF": {},
	"IMPLIES": {}, "IN": {}, "INFINITY": {}, "INSERT": {}, "INSTANT": {},
	"INT": {}, "INT128": {}, "INT16": {}, "INT256": {}, "INT32": {},
	"INT64": {}, "INT8": {}, "INTEGER": {}, "INTEGER128": {}, "INTEGER16": {},
	"INTEGER256": {}, "INTEGER32": {}, "INTEGER64": {}, "INTEGER8": {},
	"INTERSECT": {}, "INTERVAL": {}, "IS": {}, "LEADING": {}, "LEFT": {},
	"LET": {}, "LIKE": {}, "LIMIT": {}, "LIST": {}, "LN": {}, "LOCAL": {},
	"LOCAL_DATETIME": {}, "LOCAL_TIME": {}, "LOCAL_TIMESTAMP": {}, "LOG": {},
	"LOG10": {}, "LOWER": {}, "LTRIM": {}, "MATCH": {}, "MAX": {}, "MIN": {},
	"MINUTE": {}, "MOD": {}, "MONTH": {}, "NEXT": {}, "NODETACH": {},
	"NORMALIZE": {}, "NOT": {}, "NOTHING": {}, "NULL": {}, "NULLIF": {},
	"NULLS": {}, "NUMBER": {}, "NUMERIC": {}, "OCTET_LENGTH": {}, "OF": {},
	"OFFSET": {}, "ON": {}, "OPEN": {}, "OPTIONAL": {}, "OR": {}, "ORDER": {},
	"OTHERWISE": {}, "PARAMETER": {}, "PARAMETERS": {}, "PARTITION": {},
	"PATH": {}, "PATHS": {}, "PATH_LENGTH": {}, "PERCENTILE_CONT": {},
	"PERCENTILE_DISC": {}, "POWER": {}, "PRECISION": {}, "PROCEDURE": {},
	"PRODUCT": {}, "PROJECT": {}, "PROPERTY_EXISTS": {}, "QUERY": {},
	"RADIANS": {}, "REAL": {}, "RECORD": {}, "RECORDS": {}, "REFERENCE": {},
	"REMOVE": {}, "RENAME": {}, "REPLACE": {}, "RESET": {}, "RETURN": {},
	"REVOKE": {}, "RIGHT": {}, "ROLLBACK": {}, "RTRIM": {}, "SAME": {},
	"SCHEMA": {}, "SECOND": {}, "SELECT": {}, "SESSION": {}, "SESSION_USER": {},
	"SET": {}, "SIGNED": {}, "SIN": {}, "SINH": {}, "SIZE": {}, "SKIP": {},
	"SMALL": {}, "SMALLINT": {}, "SQRT": {}, "START": {}, "STDDEV_POP": {},
	"STDDEV_SAMP": {}, "STRING": {}, "SUBSTRING": {}, "SUM": {},
	"SYSTEM_USER": {}, "TAN": {}, "TANH": {}, "TEMPORAL": {}, "THEN": {},
	"TIME": {}, "TIMESTAMP": {}, "TRAILING": {}, "TRIM": {}, "TRUE": {},
	"TYPED": {}, "UBIGINT": {}, "UINT": {}, "UINT128": {}, "UINT16": {},
	"UINT256": {}, "UINT32": {}, "UINT64": {}, "UINT8": {}, "UNION": {},
	"UNIQUE": {}, "UNIT": {}, "UNKNOWN": {}, "UNSIGNED": {}, "UPPER": {},
	"USE": {}, "USMALLINT": {}, "VALUE": {}, "VALUES": {}, "VARBINARY": {},
	"VARCHAR": {}, "VARIABLE": {}, "WHEN": {}, "WHERE": {}, "WHITESPACE": {},
	"WITH": {}, "XOR": {}, "YEAR": {}, "YIELD": {}, "ZONED": {},
	"ZONED_DATETIME": {}, "ZONED_TIME": {},
}

// isReserved reports whether word, in any case, is a reserved word.
func isReserved(word string) bool {
	_, ok := reservedWords[asciiUpper(word)]
	return ok
}

// asciiUpper upper-cases the ASCII letters of s and nothing else. Keywords are
// ASCII, and Unicode case mapping would match words that are not keywords:
// strings.ToUpper maps the long s (U+017F) to S, so "ſchema" would read as
// SCHEMA.
func asciiUpper(s string) string {
	for i := range len(s) {
		if c := s[i]; 'a' <= c && c <= 'z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if 'a' <= b[j] && b[j] <= 'z' {
					b[j] -= 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}
