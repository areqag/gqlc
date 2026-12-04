package codegen

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// packageIdent is the Go package-identifier grammar (spec §5.1). Digits
// inside are legal; underscores are legal; digit-leading is not; non-ASCII
// is not.
var packageIdent = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// exportedGoIdentRe is the ASCII exported Go identifier grammar (spec §4.5
// Rule 1). Explicit entity Names must satisfy it; the single-label mangle
// (Rule 2 / Rule 3) also lands its result on this predicate. C1's queryfile
// front end uses the same grammar for method names — deliberately, so a
// schema-side identifier reads the same as a query-side one.
var exportedGoIdentRe = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)

// rowBareIdent matches column text of shape "name" — a bare identifier
// projection like RETURN n or RETURN name (spec §4.3 shape 1). Anchored so
// substring matches are impossible.
var rowBareIdent = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// rowPropAccess matches column text of shape "n.name" — a single-dot
// property access projection like RETURN p.name (spec §4.3 shape 2).
// Anchored so substring matches are impossible.
var rowPropAccess = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\.[A-Za-z_][A-Za-z0-9_]*$`)

// exportedGoIdent reports whether s matches ^[A-Z][A-Za-z0-9]*$ — the
// exported-Go-identifier grammar spec §4.5 Rule 1 pins for entity names.
// ASCII-only; Unicode escape hatch lives on field-name mangle only.
func exportedGoIdent(s string) bool {
	return exportedGoIdentRe.MatchString(s)
}

// paramFieldName derives the Params-struct field name for a parameter
// whose annotation was $<raw> (spec §4.2). Splits on '_' and drops empty
// segments; an ALL-CAPS segment is kept as written, and any other is split
// into camelCase words, each word's first rune upper-cased and its other
// runes kept, except that a word spelling a common initialism, or one
// followed by a plural s, is upper-cased whole: user_id and userId both
// give UserID, ids gives IDs, identity stays Identity.
func paramFieldName(raw string) string {
	var b strings.Builder
	for _, seg := range strings.Split(raw, "_") {
		if seg == "" {
			continue
		}
		if isAllCaps(seg) {
			b.WriteString(seg)
			continue
		}
		for _, word := range camelWords(seg) {
			b.WriteString(initialismCase(word))
		}
	}
	return b.String()
}

// commonInitialisms is staticcheck ST1003's default initialism list
// (honnef.co/go/tools v0.6.1, config.DefaultConfig.Initialisms), the
// successor of golint's commonInitialisms. Kept to that list, so what
// the mangle upper-cases is what ST1003 would ask of a hand-written name.
var commonInitialisms = map[string]bool{
	"ACL": true, "API": true, "ASCII": true, "CPU": true, "CSS": true, "DNS": true,
	"EOF": true, "GUID": true, "HTML": true, "HTTP": true, "HTTPS": true, "ID": true,
	"IP": true, "JSON": true, "QPS": true, "RAM": true, "RPC": true, "SLA": true,
	"SMTP": true, "SQL": true, "SSH": true, "TCP": true, "TLS": true, "TTL": true,
	"UDP": true, "UI": true, "GID": true, "UID": true, "UUID": true, "URI": true,
	"URL": true, "UTF8": true, "VM": true, "XML": true, "XMPP": true, "XSRF": true,
	"XSS": true, "SIP": true, "RTP": true, "AMQP": true, "DB": true, "TS": true,
}

// camelWords splits a segment into words: before an upper-case rune that
// follows a lower-case rune or a digit (userId → user, Id), and before the
// last rune of an upper-case run that a lower-case rune follows
// (APIIds → API, Ids).
func camelWords(seg string) []string {
	runes := []rune(seg)
	var words []string
	start := 0
	for i := 1; i < len(runes); i++ {
		prev, cur := runes[i-1], runes[i]
		if !unicode.IsUpper(cur) {
			continue
		}
		afterLower := unicode.IsLower(prev) || unicode.IsDigit(prev)
		endsRun := unicode.IsUpper(prev) && i+1 < len(runes) && unicode.IsLower(runes[i+1])
		if afterLower || endsRun {
			words = append(words, string(runes[start:i]))
			start = i
		}
	}
	return append(words, string(runes[start:]))
}

// initialismCase spells one word of a field name: an initialism, or an
// initialism with a plural s, upper-cased (id → ID, ids → IDs); any other
// word with its first rune upper-cased and the rest kept. A word is an
// initialism only whole, so identity and idle are not, but ST1003 ends a
// word at the first digit after a lower-case letter, so the letters before
// that digit are matched on their own: it asks for IP4Addr, HTTP2, ID2fa
// and HTTP2server, and utf8 still matches UTF8 whole first. ASCII only,
// because strings.ToUpper folds some non-ASCII letters onto ASCII ones
// (ı → I).
func initialismCase(word string) string {
	if isASCII(word) {
		if upper, ok := initialismSpelling(word); ok {
			return upper
		}
		if i := strings.IndexAny(word, "0123456789"); i > 0 {
			if upper, ok := initialismSpelling(word[:i]); ok {
				return upper + word[i:]
			}
		}
	}
	runes := []rune(word)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func initialismSpelling(word string) (string, bool) {
	if upper := strings.ToUpper(word); commonInitialisms[upper] {
		return upper, true
	}
	if stem, ok := strings.CutSuffix(word, "s"); ok {
		if upper := strings.ToUpper(stem); commonInitialisms[upper] {
			return upper + "s", true
		}
	}
	return "", false
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// goFieldName reports whether s can be written as a struct field name,
// by the Go identifier grammar rather than by the ASCII one
// exportedGoIdent pins: letter { letter | unicode_digit }, where a letter
// is any unicode letter or '_'.
//
// Unicode-aware DELIBERATELY, and that is the whole reason it is not a
// regexp beside the others above. paramFieldName's escape hatch is that a
// field name keeps whatever script the author wrote it in, so a schema
// written in Cyrillic or Japanese mangles to a legal struct field and
// must be admitted. What it does not do is drop characters, so a name a
// delimited identifier can hold — a hyphen, a space, a '%' — survives
// into a spelling that is not Go at all.
//
// The empty string answers false, though recordFieldLegality reports that
// case separately: "mangles to no Go field name" tells the author
// something different from a name it can quote back at them.
func goFieldName(s string) bool {
	for i, r := range s {
		switch {
		case r == '_' || unicode.IsLetter(r):
		case i > 0 && unicode.IsDigit(r):
		default:
			return false
		}
	}
	return s != ""
}

// edgeLabelFieldName derives the entity struct name for an edge type's
// label (spec §4.5 Rule 3: `ACTED_IN` → `ActedIn`, `KNOWS` → `Knows`).
//
// It differs from paramFieldName in exactly one disposition, and the
// difference is the point rather than an inconsistency: §4.2 preserves an
// ALL-CAPS segment because a parameter acronym ($ID, $URL) wants its case
// kept, and Rule 2 inherits that for node labels (`PERSON` → `PERSON`).
// An edge label is a second caller with the opposite convention — Neo4j
// relationship types are SCREAMING_SNAKE by convention, so preserving the
// case there yields a Go type named LINKED, or runs the segments together
// into ACTEDIN with no word boundary left. Both are valid exported
// identifiers, so nothing downstream refuses them (bd gqlc-ghdz).
//
// Lower-casing an ALL-CAPS segment before the shared mangle, rather than
// re-implementing the walk, keeps the '_' split, the empty-segment drop
// and the leading-digit failure disposition in one place.
func edgeLabelFieldName(raw string) string {
	segments := strings.Split(raw, "_")
	for i, seg := range segments {
		if isAllCaps(seg) {
			segments[i] = strings.ToLower(seg)
		}
	}
	return paramFieldName(strings.Join(segments, "_"))
}

// isAllCaps reports whether every letter rune in s is uppercase (and s
// contains at least one letter). ALL-CAPS segments preserve their case
// under §4.2 so acronyms like API / URL / ID keep their form.
func isAllCaps(s string) bool {
	hasLetter := false
	for _, r := range s {
		if unicode.IsLetter(r) {
			hasLetter = true
			if !unicode.IsUpper(r) {
				return false
			}
		}
	}
	return hasLetter
}

// rowFieldName derives the Row-struct field name for a column whose
// text is one of the two clean shapes (spec §4.3). Returns "", false
// for anything else — the caller emits ErrAliasRequired.
func rowFieldName(colText string) (string, bool) {
	if rowBareIdent.MatchString(colText) {
		return paramFieldName(colText), true
	}
	if rowPropAccess.MatchString(colText) {
		dot := strings.IndexByte(colText, '.')
		return paramFieldName(colText[dot+1:]), true
	}
	return "", false
}

// LowerFirstRune lowercases the first rune of s. Used for the
// package-internal query-text const name (Query.Bare).
func LowerFirstRune(s string) string {
	if s == "" {
		return ""
	}
	runes := []rune(s)
	runes[0] = unicode.ToLower(runes[0])
	return string(runes)
}

// ParamArg is the identifier an emitted query method binds its
// parameters to, whatever their number. The two-or-more form has always
// bound a generated *Params struct under this name; the single-parameter
// form binds the value itself under it, rather than under the name the
// query author wrote after the dollar sign.
//
// Deriving that argument from the query text put an author-chosen
// identifier into the same scope as the receiver, the context argument,
// every local the emitted body declares and every package-level name it
// resolves. $q and $ctx redeclared the two the signature binds itself;
// $err, $records, $out, $stmt and $rows displaced a body local; $fmt and
// $agtypeArgs displaced an import and a helper; $_ mangled to the empty
// string and reached gofmt as a parameter with no name. Generation
// reported none of it, because the format gate parses the emission and
// does not type-check it.
//
// Renaming the generator's own names out of the way instead would need a
// reserved set kept in sync with every future change to the emitted
// body, and that set is not enumerable: fmt cannot be renamed without
// aliasing the import, and the decode<Entity> helpers vary with the
// user's schema. One generator-owned argument name closes the class
// instead of shrinking it.
//
// Nothing the author wrote is lost. The parameter name stays the
// driver-binding key, so the server still substitutes what the query
// says; it stays the *Params and *Row field name, which is exported and
// reached qualified (arg.MinAge) and so cannot be captured by anything;
// and the Go argument is positional at every call site, so only godoc
// and an editor hint ever read it.
//
// Shared rather than per backend because the signature it appears in is
// backend-invariant surface (TestBackendInvariantSurface): every target
// emits the same one.
const ParamArg = "arg"

// QueryTextConst names the package-level const holding a query's source
// text, derived from the method name the author declares in the
// //  name: annotation.
//
// Method names are unique across the package; the names derived from them
// are not. This one lands in the unexported namespace the decode<Entity>
// helpers occupy, and those derive from schema labels rather than from
// method names, so the two can meet: a node label FooQueryText alongside
// a query named DecodeFoo derives decodeFooQueryText as both a const and
// a func. sweepIdentifiers carries this as source 7 and refuses the pair
// at generate time (bd gqlc-igs4); before it did, generation exited 0 and
// the redeclaration surfaced at go build.
func QueryTextConst(p Query) string {
	return p.Bare + "QueryText"
}

// IterHoldDoc is the paragraph every backend appends to a :iter method's
// emitted doc comment, already `// `-prefixed and newline-terminated. It
// discloses the one cost a caller pays for streaming that the signature does
// not show: the sequence is backed by a live server-side resource held for
// the whole of the consumer's loop.
//
// It lives here, shared, rather than being written out in each backend's own
// writeDocComment, because TestBackendInvariantSurface reads doc comments as
// part of the caller-visible surface and demands they match byte for byte
// across every target a fixture is enrolled in. Two copies would satisfy that
// on the day they were written and drift the first time one was edited.
//
// The wording is backend-neutral because the hold is not AGE-specific, which
// was not obvious: the pooled connection pgx holds until Rows.Close is the
// concrete form under apache-age-pgx-v5, but neo4j streams out of an open
// transaction that stays open for exactly as long, so naming either
// mechanism would have been a true sentence about one backend and a false
// one about the other. What a caller must do is the same under both.
const IterHoldDoc = `//
// The returned sequence holds a database connection for as long as the
// consumer keeps ranging, and releases it when the range ends — by
// exhaustion, by break, or by an error item, which is always the sequence's
// last. Ranging over it while doing per-row work that itself needs a
// connection can deadlock against a bounded pool.
`
