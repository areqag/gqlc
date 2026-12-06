package gql

import "path"

// anchor is where a lowered graph type reference starts counting from. ISO's
// catalogue path grammar has three shapes that survive the lowering (ADR 0034
// §3.2); the rest are declined by name in lowerSchemaReference.
type anchor int

const (
	// anchorAbsolute: /gt, /schemas/base/Source — from the catalogue root.
	anchorAbsolute anchor = iota + 1
	// anchorCurrent: bare Source, ./gt, CURRENT_SCHEMA/gt — three spellings for
	// the directory of the file the reference is written in.
	anchorCurrent
	// anchorClimb: ../s/gt — climb directories from that same directory first.
	anchorClimb
)

// reference is a graph type reference reduced to the only three things
// resolution needs. It is produced during the walk, so `Parse` builds one too
// and then refuses it (ErrCopyOfSource) — the difference between Parse and Load
// is the catalogue, not the reading.
type reference struct {
	anchor anchor
	// climb is the number of directories to pop, and is non-zero only under
	// anchorClimb.
	climb int
	// segs is the directory segments followed by the graph type name, so it is
	// never empty and its last element is the name the referenced file must
	// declare.
	segs []string
	// text is the reference as the author wrote it, for diagnostics that point
	// at the source line rather than at the file that failed to exist.
	text string
}

// name is the trailing segment: the graph type the reference names, and the
// name the file it resolves to must declare (ADR 0034 §3.4).
func (r reference) name() string { return r.segs[len(r.segs)-1] }

// target resolves the reference against dir — the directory, relative to the
// catalogue root, of the file the reference was written in — and returns the
// root-relative path of the referenced file, extension included.
//
// The climb guard is the whole of ADR 0034 §3.2's hermeticity rule: a pop from
// the root has nowhere to go, and everything a generated package depends on
// lives under the schema tree. It is lexical on purpose — a correctness rule,
// not a sandbox.
func (r reference) target(dir string) (string, error) {
	base := dir
	if r.anchor == anchorAbsolute {
		base = "."
	}
	for range r.climb {
		if base == "." {
			return "", ErrReferenceOutsideCatalogue
		}
		base = path.Dir(base)
	}
	return path.Join(append([]string{base}, r.segs...)...) + ".gql", nil
}
