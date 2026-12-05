package codegen_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/chibidi-io/gqlc/internal/codegen"
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/schema"
)

// TestFieldNameSpellsInitialismsUpperCase pins the §4.2 mangle's
// initialism rule over the input shapes a graph schema writes names in:
// snake_case, camelCase and PascalCase, each with an initialism at the
// start, the middle and the end, plus the words that merely open with one.
func TestFieldNameSpellsInitialismsUpperCase(t *testing.T) {
	rows := []struct{ in, want string }{
		{"id", "ID"},
		{"Id", "ID"},
		{"ID", "ID"},
		{"ids", "IDs"},
		{"userId", "UserID"},
		{"user_id", "UserID"},
		{"UserId", "UserID"},
		{"userID", "UserID"},
		{"userIds", "UserIDs"},
		{"userIDs", "UserIDs"},
		{"userIDsByName", "UserIDsByName"},
		{"APIIds", "APIIDs"},
		{"URLs", "URLs"},
		{"apiKey", "APIKey"},
		{"API_key", "APIKey"},
		{"urlPath", "URLPath"},
		{"URLPath", "URLPath"},
		{"HTTPServer", "HTTPServer"},
		{"httpsUrl", "HTTPSURL"},
		{"ipAddress", "IPAddress"},
		{"utf8Name", "UTF8Name"},
		{"uris", "URIs"},
		// ST1003 splits before a digit, so a trailing digit run does not
		// hide the initialism in front of it.
		{"id2", "ID2"},
		{"userId2", "UserID2"},
		{"nodeId9", "NodeID9"},
		{"ip4Addr", "IP4Addr"},
		{"http2", "HTTP2"},
		{"uuid4", "UUID4"},
		{"utf8", "UTF8"},
		{"md5Sum", "Md5Sum"},
		{"ipv4", "Ipv4"},
		{"x509Cert", "X509Cert"},
		// ST1003 also ends a lower-case word at its first digit, so the
		// letters before that digit are matched on their own; the letters
		// after it are not a word of their own to ST1003 (bd gqlc-pooqc).
		{"id2fa", "ID2fa"},
		{"ip4addr", "IP4addr"},
		{"http2server", "HTTP2server"},
		{"uuid4hex", "UUID4hex"},
		{"addr4id", "Addr4id"},
		{"ipv4addr", "Ipv4addr"},
		// Not on ST1003's list, so not an initialism here.
		{"oauthToken", "OauthToken"},
		// A word is an initialism only whole.
		{"identity", "Identity"},
		{"idle", "Idle"},
		{"userIdentity", "UserIdentity"},
		{"IDentity", "IDentity"},
		// An ALL-CAPS segment is kept as written.
		{"MIN_AGE", "MINAGE"},
		{"min_age", "MinAge"},
		// strings.ToUpper folds dotless ı onto I; that is not "id".
		{"ıd", "Id"},
		{"пользователь_id", "ПользовательID"},
		{"_", ""},
	}
	for _, row := range rows {
		t.Run(row.in, func(t *testing.T) {
			require.Equal(t, row.want, codegen.ParamFieldName(row.in))
		})
	}
}

// TestEdgeLabelSpellsInitialismsUpperCase covers Rule 3's caller, which
// lower-cases an ALL-CAPS segment before the shared mangle and so reaches
// the initialism rule from SCREAMING_SNAKE.
func TestEdgeLabelSpellsInitialismsUpperCase(t *testing.T) {
	rows := []struct{ in, want string }{
		{"HAS_ID", "HasID"},
		{"LINKS_URLS", "LinksURLs"},
		{"ACTED_IN", "ActedIn"},
	}
	for _, row := range rows {
		t.Run(row.in, func(t *testing.T) {
			require.Equal(t, row.want, codegen.EdgeLabelFieldName(row.in))
		})
	}
}

func nodeSchema(nodes map[string][]string) schema.Schema {
	s := schema.Schema{Name: "Test", Nodes: map[graph.LabelSetKey]schema.NodeType{}}
	for label, props := range nodes {
		key := graph.LabelSetKey(label)
		ps := make(map[string]schema.Property, len(props))
		for _, p := range props {
			ps[p] = schema.Property{Name: p, Type: graph.TypeInt64}
		}
		s.Nodes[key] = schema.NodeType{KeyLabels: key, CompleteLabels: key, Properties: ps}
	}
	return s
}

// TestInitialismSpellingKeepsTheWireName holds the rule to the Go side:
// the property's own name stays the driver's map key.
func TestInitialismSpellingKeepsTheWireName(t *testing.T) {
	prepared, err := codegen.Prepare(codegen.Input{Schema: nodeSchema(map[string][]string{"Person": {"userId"}})}, stubTypeMap{}, "")
	require.NoError(t, err)
	require.Len(t, prepared.Entities, 1)
	require.Len(t, prepared.Entities[0].Fields, 1)
	require.Equal(t, "userId", prepared.Entities[0].Fields[0].PropName)
	require.Equal(t, "UserID", prepared.Entities[0].Fields[0].Field)
}

// TestInitialismSpellingCollisionsAreRefused covers names that were
// distinct Go identifiers before the initialism rule and are one after
// it. Each meets the refusal its position already had.
func TestInitialismSpellingCollisionsAreRefused(t *testing.T) {
	rows := []struct {
		name    string
		nodes   map[string][]string
		want    error
		message string
	}{
		{
			name:    "property fields",
			nodes:   map[string][]string{"Person": {"userId", "userID"}},
			want:    codegen.ErrPropertyFieldCollision,
			message: `entity "Person" properties "userID" and "userId" both mangle to "UserID"`,
		},
		{
			name:    "entity structs",
			nodes:   map[string][]string{"ApiKey": nil, "APIKey": nil},
			want:    codegen.ErrIdentifierCollision,
			message: `identifier "APIKey" emitted by both entity struct "APIKey"`,
		},
		{
			name:    "reserved declaration",
			nodes:   map[string][]string{"Uuid": nil},
			want:    codegen.ErrIdentifierCollision,
			message: `emitted by both the generated package's fixed declaration "UUID" and entity struct "UUID"`,
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			_, err := codegen.Prepare(codegen.Input{Schema: nodeSchema(row.nodes)}, stubTypeMap{}, "")
			require.ErrorIs(t, err, row.want)
			require.ErrorContains(t, err, row.message)
		})
	}
}
