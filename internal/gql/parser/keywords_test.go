package parser

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// nonReservedWords are ISO's <non-reserved word>s, from the BNF, and gqlc's
// extension keywords UUID and VECTOR. The parser needs no list of them: a
// non-reserved word is a regular identifier wherever the grammar wants a name,
// and a keyword wherever the grammar names it. The list is here to hold the
// two classes apart.
var nonReservedWords = []string{
	"ACYCLIC", "BINDING", "BINDINGS", "CONNECTING", "DESTINATION",
	"DIFFERENT", "DIRECTED", "EDGE", "EDGES", "ELEMENT", "ELEMENTS",
	"FIRST", "GRAPH", "GROUPS", "KEEP", "LABEL", "LABELED", "LABELS",
	"LAST", "NFC", "NFD", "NFKC", "NFKD", "NO", "NODE", "NORMALIZED",
	"ONLY", "ORDINALITY", "PROPERTY", "READ", "RELATIONSHIP",
	"RELATIONSHIPS", "REPEATABLE", "SHORTEST", "SIMPLE", "SOURCE", "TABLE",
	"TEMP", "TO", "TRAIL", "TRANSACTION", "TYPE", "UNDIRECTED", "VERTEX",
	"WALK", "WITHOUT", "WRITE", "ZONE", "UUID", "VECTOR",
}

func TestReservedWords(t *testing.T) {
	require.Len(t, reservedWords, 262, "ISO's reserved and pre-reserved words")
	require.Len(t, nonReservedWords, 50, "ISO's 48 non-reserved words, and UUID and VECTOR")
	for w := range reservedWords {
		require.Equal(t, asciiUpper(w), w, "reserved words are kept in upper case")
	}
	for _, w := range nonReservedWords {
		require.False(t, isReserved(w), "%s is non-reserved", w)
	}
	for _, w := range []string{"match", "Match", "CREATE", "abstract", "element_id"} {
		require.True(t, isReserved(w), "%s", w)
	}
	for _, w := range []string{"graph", "\u017fchema", "creat", "CREATED", ""} {
		require.False(t, isReserved(w), "%q", w)
	}
}

func TestASCIIUpper(t *testing.T) {
	require.Equal(t, "MATCH", asciiUpper("match"))
	require.Equal(t, "\u017fCHEMA", asciiUpper("\u017fchema"), "only ASCII letters change")
	require.Equal(t, "\u00e4B", asciiUpper("\u00e4b"))
	require.Equal(t, "X1_", asciiUpper("x1_"))
	require.Equal(t, "ABC", asciiUpper("ABC"))
}
