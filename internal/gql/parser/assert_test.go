package parser

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// The package's assertions, on the standard library alone. The package's tests
// are in-package, because they drive unexported state, and an in-package test
// that imports third-party code takes those call edges out of govulncheck's
// graph (just vuln-root-residual, bd gqlc-m5rc). Each assertion stops the test
// on failure; the trailing arguments are a format string and its arguments,
// added to the failure message.

func failf(tb testing.TB, msg []any, format string, args ...any) {
	tb.Helper()
	text := fmt.Sprintf(format, args...)
	if len(msg) > 0 {
		if f, ok := msg[0].(string); ok {
			text += "\n" + fmt.Sprintf(f, msg[1:]...)
		} else {
			text += "\n" + fmt.Sprint(msg...)
		}
	}
	tb.Fatal(text)
}

func mustEqual(tb testing.TB, want, got any, msg ...any) {
	tb.Helper()
	if !reflect.DeepEqual(want, got) {
		failf(tb, msg, "not equal:\nwant: %#v\ngot:  %#v", want, got)
	}
}

func mustTrue(tb testing.TB, cond bool, msg ...any) {
	tb.Helper()
	if !cond {
		failf(tb, msg, "want true")
	}
}

func mustFalse(tb testing.TB, cond bool, msg ...any) {
	tb.Helper()
	if cond {
		failf(tb, msg, "want false")
	}
}

func mustNoError(tb testing.TB, err error, msg ...any) {
	tb.Helper()
	if err != nil {
		failf(tb, msg, "unexpected error: %v", err)
	}
}

// mustErrorText requires an error whose text is want.
func mustErrorText(tb testing.TB, err error, want string, msg ...any) {
	tb.Helper()
	if err == nil {
		failf(tb, msg, "want error %q, got none", want)
		return
	}
	if err.Error() != want {
		failf(tb, msg, "error text:\nwant: %q\ngot:  %q", want, err.Error())
	}
}

func mustErrorIs(tb testing.TB, err, target error, msg ...any) {
	tb.Helper()
	if !errors.Is(err, target) {
		failf(tb, msg, "error %v is not %v", err, target)
	}
}

func mustNotErrorIs(tb testing.TB, err, target error, msg ...any) {
	tb.Helper()
	if errors.Is(err, target) {
		failf(tb, msg, "error %v is %v", err, target)
	}
}

// mustErrorAs requires errors.As(err, target), target a pointer as for errors.As.
func mustErrorAs(tb testing.TB, err error, target any) {
	tb.Helper()
	if !errors.As(err, target) {
		failf(tb, nil, "error %v is not a %T", err, target)
	}
}

func mustNotErrorAs(tb testing.TB, err error, target any, msg ...any) {
	tb.Helper()
	if errors.As(err, target) {
		failf(tb, msg, "error %v is a %T", err, target)
	}
}

func mustNil(tb testing.TB, v any, msg ...any) {
	tb.Helper()
	if v != nil && (reflect.ValueOf(v).Kind() != reflect.Pointer || !reflect.ValueOf(v).IsNil()) {
		failf(tb, msg, "want nil, got %#v", v)
	}
}

// mustLen requires a string, slice, array or map of length n.
func mustLen(tb testing.TB, v any, n int, msg ...any) {
	tb.Helper()
	if got := reflect.ValueOf(v).Len(); got != n {
		failf(tb, msg, "want length %d, got %d", n, got)
	}
}

func mustEmpty(tb testing.TB, v any, msg ...any) {
	tb.Helper()
	if v != nil && reflect.ValueOf(v).Len() != 0 {
		failf(tb, msg, "want empty, got %#v", v)
	}
}

func mustNotEmpty(tb testing.TB, v any, msg ...any) {
	tb.Helper()
	if v == nil || reflect.ValueOf(v).Len() == 0 {
		failf(tb, msg, "want non-empty")
	}
}

// contains reports whether container, a string, slice, array or map, holds
// item: a substring, an element, or a key.
func contains(container, item any) bool {
	if s, ok := container.(string); ok {
		sub, isString := item.(string)
		return isString && strings.Contains(s, sub)
	}
	v := reflect.ValueOf(container)
	if v.Kind() == reflect.Map {
		return v.MapIndex(reflect.ValueOf(item)).IsValid()
	}
	for i := range v.Len() {
		if reflect.DeepEqual(v.Index(i).Interface(), item) {
			return true
		}
	}
	return false
}

func mustContain(tb testing.TB, container, item any, msg ...any) {
	tb.Helper()
	if !contains(container, item) {
		failf(tb, msg, "%#v does not contain %#v", container, item)
	}
}

// mustSameElements requires two string slices to hold the same elements, in
// any order.
func mustSameElements(tb testing.TB, want, got []string, msg ...any) {
	tb.Helper()
	count := map[string]int{}
	for _, s := range want {
		count[s]++
	}
	for _, s := range got {
		count[s]--
	}
	for s, n := range count {
		if n != 0 {
			failf(tb, msg, "%q: %d more in want than in got", s, n)
		}
	}
}

func mustPanic(tb testing.TB, f func(), msg ...any) {
	tb.Helper()
	defer func() {
		if recover() == nil {
			failf(tb, msg, "want a panic")
		}
	}()
	f()
}

func TestAssertions(t *testing.T) {
	mustTrue(t, contains("abc", "b"))
	mustFalse(t, contains("abc", "d"))
	mustTrue(t, contains([]int{1, 2}, 2))
	mustTrue(t, contains(map[string]int{"k": 1}, "k"))
	mustFalse(t, contains(map[string]int{"k": 1}, "v"))
	mustNil(t, (*parser)(nil))
	mustNil(t, nil)
	mustSameElements(t, []string{"a", "b", "a"}, []string{"b", "a", "a"})
	mustPanic(t, func() { panic("x") })
}
