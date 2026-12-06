package parser

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// productionCase is one row of a per-production table test: src parsed as one
// production must give the tree want, as ast.Dump prints it, or fail with the
// error whose text is err.
//
// want is compared after dedent, so it can be written as an indented raw
// string. err is the whole error text, so its leading line:col pins the
// position; for an ErrUnimplemented it reads "1:1: ISO production <x> is not
// implemented".
//
// A row may expect its own area's ErrUnimplemented, but never another area's:
// that row would go red when the other area lands, and only an edit to this
// area's test file could fix it (review finding 7, PR #3187). A row whose parse
// runs on into another area's production states instead its eventual result
// and the stubs it may stop at on the way:
//
//   - pending lists the hand-overs the row's author knows of: each the whole
//     text of another area's ErrUnimplemented, so its line:col pins where this
//     area hands over. The parse may stop at any stub that is still absent (the
//     gate's implemented) and owned by another area than the row's. A stop at a
//     production pending names must match its text, position included; a stop
//     at one it does not name is a later hand-over, decided by the area the
//     row handed over to: when area Y lands and calls area Z's stub, area X's
//     row now stops at Z, which X could not have listed (review round 2,
//     R2-1). Once a stop's production lands, the row must go on past it, so
//     after the last area on its path lands it reaches its eventual result.
//   - The eventual result is want, err or errAt, or none of them: then the
//     parse must succeed and consume src. With pending set, want is a prefix of
//     the dump, because the other area shapes the rest of the tree, and errAt
//     ("line:col") pins a *SyntaxError whose wording is the other area's.
//
// Without pending, exactly one of want and err is set, and errAt is not.
type productionCase struct {
	name    string
	src     string
	want    string
	err     string
	errAt   string
	pending []string
	opts    []Option
}

// testProduction runs cases against parse, one subtest each. A parse that
// succeeds must also consume the whole of src: a production that stops short
// fails the case, naming the token it stopped at.
//
// The error is the one ParseProgram would return, so a lexical error the parse
// met replaces the failure it caused.
func testProduction[N ast.Node](t *testing.T, parse func(*parser) (N, error), cases []productionCase) {
	t.Helper()
	area := callerArea(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			checkRow(t, area, c)
			p, err := newParser([]byte(c.src), c.opts)
			mustNoError(t, err)
			n, err := parse(p)
			err = p.finish(err)
			if err == nil && !p.atEOF() {
				err = p.unexpected("end of input")
			}
			if len(c.pending) > 0 {
				checkAcrossAreas(t, area, c, n, err)
				return
			}
			if c.err != "" {
				mustErrorText(t, err, c.err)
				return
			}
			mustNoError(t, err)
			mustEqual(t, dedent(c.want), ast.Dump(n))
		})
	}
}

// checkRow refuses a row testProduction cannot hold in every landing order.
func checkRow(t *testing.T, area string, c productionCase) {
	t.Helper()
	if problem := rowProblem(area, readPartition(t), c); problem != "" {
		t.Fatal(problem)
	}
}

// rowProblem says what is wrong with row c of area's test file, or "".
func rowProblem(area string, owner map[string]string, c productionCase) string {
	if len(c.pending) == 0 {
		if (c.want == "") == (c.err == "") || c.errAt != "" {
			return "set exactly one of want and err; errAt goes with pending"
		}
		if p, ok := unimplementedProduction(c.err); ok && owner[p] != area {
			return fmt.Sprintf("the row expects area %s's stub <%s>, which goes red when that area lands: name it in pending and state the eventual result (productionCase)", owner[p], p)
		}
		return ""
	}
	set := 0
	for _, f := range []string{c.want, c.err, c.errAt} {
		if f != "" {
			set++
		}
	}
	if set > 1 {
		return "set at most one of want, err and errAt"
	}
	for _, stop := range c.pending {
		p, ok := unimplementedProduction(stop)
		if !ok {
			return fmt.Sprintf("pending %q is not an ErrUnimplemented's text", stop)
		}
		if owner[p] == area {
			return fmt.Sprintf("pending names <%s>, area %s's own stub: expect it with err", p, area)
		}
	}
	return ""
}

// checkAcrossAreas holds area's row c, which has pending stops, to stopping
// only at other areas' absent stubs, and otherwise to its eventual result.
func checkAcrossAreas(t *testing.T, area string, c productionCase, n ast.Node, err error) {
	t.Helper()
	in, loadErr := loadGate()
	mustNoError(t, loadErr)
	absent := func(p string) bool { return !implemented(in, p) }
	if problem := acrossAreasProblem(area, in.owner, c, n, err, absent); problem != "" {
		t.Fatal(problem)
	}
}

// acrossAreasProblem says how the outcome n, err of area's row c, which has
// pending stops, fails the row, or "". owner maps each production to its
// area; absent reports whether a production is still absent.
func acrossAreasProblem(area string, owner map[string]string, c productionCase, n ast.Node, err error, absent func(string) bool) string {
	if u := (ErrUnimplemented{}); errors.As(err, &u) {
		return stopProblem(area, owner, c, u, absent)
	}
	switch {
	case c.err != "":
		if err == nil || err.Error() != c.err {
			return fmt.Sprintf("eventual error:\nwant: %q\ngot:  %v", c.err, err)
		}
	case c.errAt != "":
		var se *SyntaxError
		if !errors.As(err, &se) || se.Pos.String() != c.errAt {
			return fmt.Sprintf("want a syntax error at %s, got %v", c.errAt, err)
		}
	case err != nil:
		return fmt.Sprintf("want the parse to succeed, got %v", err)
	case c.want != "" && !strings.HasPrefix(ast.Dump(n), dedent(c.want)):
		return fmt.Sprintf("dump:\n%s\nwant prefix:\n%s", ast.Dump(n), dedent(c.want))
	}
	return ""
}

// stopProblem says why area's row c may not stop at the stub u, or "".
func stopProblem(area string, owner map[string]string, c productionCase, u ErrUnimplemented, absent func(string) bool) string {
	switch {
	case owner[u.Production] == area:
		return fmt.Sprintf("the parse stopped at %q, area %s's own stub: the row's own area must not stop short", u.Error(), area)
	case !absent(u.Production):
		return fmt.Sprintf("<%s> is implemented now, so the row must go on past it, not stop with %q", u.Production, u.Error())
	}
	if slices.Contains(c.pending, u.Error()) {
		return ""
	}
	for _, stop := range c.pending {
		if p, _ := unimplementedProduction(stop); p == u.Production {
			return fmt.Sprintf("the parse stopped at %q, but pending pins <%s> at %q", u.Error(), p, stop)
		}
	}
	return ""
}

// unimplementedProduction returns the production an ErrUnimplemented's text
// names.
func unimplementedProduction(text string) (string, bool) {
	m := unimplementedText.FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	return m[1], true
}

var unimplementedText = regexp.MustCompile(`^\d+:\d+: ISO production <(.+)> is not implemented$`)

// callerArea is the area of the test file that called testProduction: the
// area that owns the source file of its stem, as gateArea says.
func callerArea(t *testing.T) string {
	t.Helper()
	pcs := make([]uintptr, 16)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	for {
		f, more := frames.Next()
		file := filepath.Base(f.File)
		if strings.HasSuffix(file, "_test.go") && file != "helpers_test.go" {
			src := strings.TrimSuffix(file, "_test.go") + ".go"
			area, ok := areaOfFile(gateAreas, src)
			mustTrue(t, ok, "%s is the test file of %s, which no area registers", file, src)
			return area
		}
		if !more {
			t.Fatal("testProduction was not called from a test file")
		}
	}
}

// dedent removes the indentation common to the non-blank lines of s and its
// leading and trailing blank lines, and ends it with one newline.
func dedent(s string) string {
	lines := strings.Split(strings.TrimRight(strings.TrimLeft(s, "\n"), " \t\n"), "\n")
	indent := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		n := len(l) - len(strings.TrimLeft(l, " \t"))
		if indent < 0 || n < indent {
			indent = n
		}
	}
	indent = max(indent, 0)
	for i, l := range lines {
		if len(l) >= indent {
			lines[i] = l[indent:]
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestDedent(t *testing.T) {
	mustEqual(t, "a\n  b\n", dedent("\n\t\ta\n\t\t  b\n\t"))
	mustEqual(t, "\n", dedent(""))
}

// testStubs calls each stub, named by its production, on empty input, where
// it must report that production as unimplemented at 1:1.
func testStubs(t *testing.T, stubs map[string]func(*parser) error) {
	t.Helper()
	for name, call := range stubs {
		p, err := newParser(nil, nil)
		mustNoError(t, err)
		mustErrorText(t, call(p), "1:1: ISO production <"+name+"> is not implemented", "stub for <%s>", name)
	}
}
