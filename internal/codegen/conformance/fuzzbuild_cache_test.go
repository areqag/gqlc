package conformance_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/chibidi-io/gqlc/internal/codegen"
)

// TestFuzzGeneratedBuildsCacheChoice runs FuzzGeneratedBuilds in a child test
// binary, failed by cacheProbeEnv right after it chose its base, and reads
// the choice back from the failure. It asks the target itself rather than a helper, so it
// fails when the target stops consulting -test.fuzz or the environment, not
// only when a rule it could have stopped calling changes.
func TestFuzzGeneratedBuildsCacheChoice(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside-base")
	for _, tc := range []struct {
		name string
		args []string
		env  string // buildCacheEnv's value, or "" for unset
		want string // regexp over the skip message's quoted base
	}{
		// The seed pass `just test` runs: the default GOCACHE, no base.
		{"seed pass", []string{"-test.run=^FuzzGeneratedBuilds$"}, "", `^""$`},
		// Fuzzing: a fresh base under the target's own TempDir.
		{"fuzzing", []string{"-test.run=^$", "-test.fuzz=^FuzzGeneratedBuilds$", "-test.fuzztime=1x", "-test.fuzzcachedir=" + t.TempDir()}, "", `/gocache"$`},
		// Set from outside: honoured as is, fuzzing or not. The fuzzing case is
		// also what a worker sees, having inherited the coordinator's value.
		{"set from outside", []string{"-test.run=^FuzzGeneratedBuilds$"}, outside, "^" + regexp.QuoteMeta(`"`+outside+`"`) + "$"},
		{"set from outside, fuzzing", []string{"-test.run=^$", "-test.fuzz=^FuzzGeneratedBuilds$", "-test.fuzztime=1x", "-test.fuzzcachedir=" + t.TempDir()}, outside, "^" + regexp.QuoteMeta(`"`+outside+`"`) + "$"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
				return strings.HasPrefix(kv, buildCacheEnv+"=") || strings.HasPrefix(kv, cacheProbeEnv+"=")
			})
			env = append(env, cacheProbeEnv+"=1")
			if tc.env != "" {
				env = append(env, buildCacheEnv+"="+tc.env)
			}
			cmd := exec.CommandContext(t.Context(), os.Args[0], append(tc.args, "-test.v")...)
			cmd.Env = env
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("the child passed; the probe must fail it:\n%s", out)
			}
			m := regexp.MustCompile(`build cache base: (".*")`).FindSubmatch(out)
			if m == nil {
				t.Fatalf("the child never reported its cache base:\n%s", out)
			}
			if !regexp.MustCompile(tc.want).Match(m[1]) {
				t.Fatalf("cache base %s, want a match for %s", m[1], tc.want)
			}
		})
	}
}

// TestWarmBuildUsesTheBase runs FuzzGeneratedBuilds' seed pass in a child
// with the base set to a regular file, which the go command refuses as a
// GOCACHE before compiling anything. The warm build must be the step that
// fails, naming that path: a warm build that ignored the base would succeed
// against the default GOCACHE, and every later build would start cold.
func TestWarmBuildUsesTheBase(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, buildCacheEnv+"=") || strings.HasPrefix(kv, cacheProbeEnv+"=")
	})
	env = append(env, buildCacheEnv+"="+file)
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^FuzzGeneratedBuilds$")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("the seed pass passed with a regular file as its base:\n%s", out)
	}
	if !strings.Contains(string(out), "the seed fixtures' goldens do not compile") || !strings.Contains(string(out), file) {
		t.Fatalf("the warm build did not fail on the base %s:\n%s", file, out)
	}
}

// TestBuildEmittedUsesALinkedCopy builds one trivial package through
// buildEmitted with a base, and looks at the copy while it still exists:
// base's files must be in it as hard links, the build's own entries must have
// landed in it and not in base, and the copy must be gone after the build's
// cleanup.
func TestBuildEmittedUsesALinkedCopy(t *testing.T) {
	module, err := filepath.Abs(filepath.Dir(fuzzSeedRoot))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	base := filepath.Join(root, "gocache")
	if err := os.Mkdir(base, 0o755); err != nil {
		t.Fatal(err)
	}
	// In a two-hex subdirectory, where the go command keeps its entries, so
	// that a copy which does not recurse misses it.
	if err := os.Mkdir(filepath.Join(base, "ab"), 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(base, "ab", "marker")
	if err := os.WriteFile(marker, []byte("base"), 0o644); err != nil {
		t.Fatal(err)
	}
	emitted := map[string]emission{
		"pkg": {files: []codegen.File{{Path: "a.go", Contents: []byte("package " + fuzzPackage + "\n")}}},
	}
	t.Setenv(buildCacheEnv, base)
	t.Run("build", func(t *testing.T) {
		if out, err := buildEmitted(t, module, emitted); err != nil {
			t.Fatalf("go build: %v\n%s", err, out)
		}
		copies, err := filepath.Glob(filepath.Join(root, "build-*"))
		if err != nil || len(copies) != 1 {
			t.Fatalf("want one build-* copy beside base, got %v (%v)", copies, err)
		}
		baseInfo, err := os.Stat(marker)
		if err != nil {
			t.Fatal(err)
		}
		copyInfo, err := os.Stat(filepath.Join(copies[0], "ab", "marker"))
		if err != nil || !os.SameFile(baseInfo, copyInfo) {
			t.Fatalf("base's marker is not hard-linked into the copy (%v)", err)
		}
		entries, err := filepath.Glob(filepath.Join(copies[0], "??", "*-[ad]"))
		if err != nil || len(entries) == 0 {
			t.Fatalf("the build wrote no cache entry into the copy (%v)", err)
		}
		if n := countFiles(t, base); n != 1 {
			t.Fatalf("base holds %d files, want only the marker: the build wrote into base", n)
		}
	})
	copies, err := filepath.Glob(filepath.Join(root, "build-*"))
	if err != nil || len(copies) != 0 {
		t.Fatalf("the build's cleanup left %v (%v)", copies, err)
	}
}

func countFiles(t *testing.T, dir string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}
