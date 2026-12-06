package parser

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// The expression engine takes the first registered primary or postfix rule
// whose at() matches, and registration runs in source file order (expr.go).
// So two areas' rules matching one token sequence would be resolved by
// filename, which no one decided. These tests hold that at most one rule
// matches, over a corpus of token sequences (bd gqlc-ie2fj.2.12).
//
// The corpus is every pair of the lexer's vocabulary, each followed by the
// identifier x: every reserved and non-reserved word, every symbol, and a
// literal of each kind. Only the first two tokens vary, so a rule's at() is
// judged on a third token only where that token is x: one that tests for a
// specific symbol or keyword two tokens ahead is never judged in that shape
// (bd gqlc-ie2fj.2.30). It is a floor, not a census: a rule that looks past
// two tokens, or that needs a token the vocabulary lacks, can overlap unseen.
// Measured 2026-12-06 at acfa630d, every primary and postfix rule matched some
// sequence of the corpus, so none was wholly unjudged then.

// sanctionedOverlaps are the primary rules allowed to overlap others, each
// with the bead that decides its fate. Such a rule is taken only when the rules
// it overlaps decline, so it must be registered after every one of them, which
// the corpus holds instead of the overlap. An entry whose rule is no longer
// registered fails TestPrimaryRulesDoNotOverlap, so the list cannot outlive its
// rule.
//
// None is sanctioned today: VEXP's bridge to AGGL's and LIT's primaries, the
// one entry this list had, was retired (bd gqlc-ie2fj.6.21).
var sanctionedOverlaps = map[string]string{}

// overlapVocabulary is the tokens the corpus is built from.
func overlapVocabulary() []string {
	v := slices.Sorted(maps.Keys(reservedWords))
	v = append(v, nonReservedWords...)
	v = append(v, symbols...)
	return append(v, "x", "1", "1.5", "1e3", "'s'", `"s"`, "`s`", "X'00'", "$p", "@'s'", "::")
}

// overlapCorpus yields the corpus's sequences.
func overlapCorpus(yield func(string) bool) {
	v := overlapVocabulary()
	for _, a := range v {
		for _, b := range v {
			if !yield(a + " " + b + " x") {
				return
			}
		}
	}
}

// matching returns the names of the rules whose at() matches src, in
// registration order. An at() only looks, so the rules share one parser, and
// one that consumes a token fails the test. A sequence the lexer refuses is
// end of input once reached, so it is judged only for the rules that match.
func matching[R any](t *testing.T, src string, rules []R, at func(R) func(*parser) bool, name func(R) string) []string {
	t.Helper()
	var got []string
	p := mustParser(t, src)
	for _, r := range rules {
		if at(r)(p) {
			got = append(got, name(r))
		}
		if p.err == nil && p.pos().Offset != 0 {
			t.Fatalf("<%s>'s at() consumed a token of %q", name(r), src)
		}
	}
	return got
}

// overlaps returns, for each set of rules that open at one corpus sequence,
// the first such sequence. A sanctioned rule registered after the others that
// match is dropped from the set first: it is taken only when they decline.
func overlaps[R any](t *testing.T, rules []R, at func(R) func(*parser) bool, name func(R) string, sanctioned map[string]string) map[string]string {
	t.Helper()
	found := map[string]string{}
	for src := range overlapCorpus {
		got := matching(t, src, rules, at, name)
		if len(got) > 1 && sanctioned[got[len(got)-1]] != "" {
			got = got[:len(got)-1]
		}
		if len(got) > 1 {
			key := "<" + strings.Join(got, "> and <") + ">"
			if _, seen := found[key]; !seen {
				found[key] = src
			}
		}
	}
	return found
}

func primaryAt(r primaryRule) func(*parser) bool { return r.at }
func primaryName(r primaryRule) string           { return r.production }
func postfixAt(r postfixRule) func(*parser) bool { return r.at }
func postfixName(r postfixRule) string           { return r.production }

// TestPrimaryRulesDoNotOverlap holds that no two primary rules, fallbacks
// aside, open at one token sequence; nor two fallback rules.
func TestPrimaryRulesDoNotOverlap(t *testing.T) {
	if testing.Short() {
		t.Skip("walks a corpus of every vocabulary pair")
	}
	for _, fallback := range []bool{false, true} {
		var rules []primaryRule
		for _, r := range primaryRules {
			if r.fallback == fallback {
				rules = append(rules, r)
			}
		}
		mustNotEmpty(t, rules, "fallback %v: the corpus judges something", fallback)
		for key, src := range overlaps(t, rules, primaryAt, primaryName, sanctionedOverlaps) {
			t.Errorf("fallback %v: %s all open at %q; the first registered wins by filename", fallback, key, src)
		}
	}
	for production, bead := range sanctionedOverlaps {
		mustTrue(t, slices.ContainsFunc(primaryRules, func(r primaryRule) bool { return r.production == production }),
			"<%s> is sanctioned to overlap (bd %s) but no longer registered: delete its entry", production, bead)
	}
}

// TestPostfixRulesDoNotOverlap holds that no two postfix rules open at one
// token sequence.
func TestPostfixRulesDoNotOverlap(t *testing.T) {
	if testing.Short() {
		t.Skip("walks a corpus of every vocabulary pair")
	}
	mustNotEmpty(t, postfixRules)
	for key, src := range overlaps(t, postfixRules, postfixAt, postfixName, nil) {
		t.Errorf("%s all open at %q; the first registered wins by filename", key, src)
	}
}

// TestOverlapsNegativeControl holds that the corpus catches two rules opening
// at one sequence, so the tests above cannot go green over nothing, and that a
// sanctioned rule is excused only when it is registered after the rules it
// overlaps.
func TestOverlapsNegativeControl(t *testing.T) {
	if testing.Short() {
		t.Skip("walks a corpus of every vocabulary pair")
	}
	a := primaryRule{production: "a", at: func(p *parser) bool { return p.atKeyword("ELEMENTS") }}
	b := primaryRule{production: "b", at: func(p *parser) bool { return p.atKeyword("ELEMENTS") && p.peekSymbol(1, "(") }}
	bridge := map[string]string{"b": "bd"}
	mustEqual(t, map[string]string{"<a> and <b>": "ELEMENTS ( x"}, overlaps(t, []primaryRule{a, b}, primaryAt, primaryName, nil))
	mustEmpty(t, overlaps(t, []primaryRule{a, b}, primaryAt, primaryName, bridge), "the sanctioned rule is registered last")
	mustEqual(t, map[string]string{"<b> and <a>": "ELEMENTS ( x"}, overlaps(t, []primaryRule{b, a}, primaryAt, primaryName, bridge),
		"the sanctioned rule registered first would win")
	c := postfixRule{production: "c", at: func(p *parser) bool { return p.atKeyword("IS") }}
	mustEqual(t, map[string]string{"<c> and <c>": "IS ABS x"}, overlaps(t, []postfixRule{c, c}, postfixAt, postfixName, nil))
}
