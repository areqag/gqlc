package gql

import (
	"strings"

	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// lowerCopyOfISO is lowerCopyOf over the tree: it reduces a COPY OF source to
// a reference, or names why the spelling is declined (ADR 0034 §3.3). The
// checks run in the order lowerCopyOf runs them: a parameter, the name, an
// object parent, then the schema half.
func lowerCopyOfISO(c *ast.CopyOfGraphType) (reference, error) {
	switch ref := c.Reference.(type) {
	case *ast.ReferenceParameterSpecification:
		return reference{}, ErrReferenceParameter
	case *ast.CatalogGraphTypeParentAndName:
		return lowerParentAndName(ref)
	}
	// An <external object reference>, which the parser never builds (its
	// syntax is Syntax Rules prose), or an alternative added later.
	return reference{}, ErrUnsupportedSource
}

func lowerParentAndName(pn *ast.CatalogGraphTypeParentAndName) (reference, error) {
	name, err := isoSegment(pn.Name)
	if err != nil {
		return reference{}, err
	}
	var parent *ast.SchemaObjectParentReference
	switch p := pn.Parent.(type) {
	case nil:
		return reference{anchor: anchorCurrent, segs: []string{name}, text: name}, nil
	case *ast.ObjectParentReference:
		return reference{}, ErrObjectParentReference
	case *ast.SchemaObjectParentReference:
		parent = p
	default:
		return reference{}, ErrUnsupportedSource
	}
	if len(parent.Objects) > 0 {
		return reference{}, ErrObjectParentReference
	}
	lowered, err := lowerSchemaReferenceISO(parent.Schema)
	if err != nil {
		return reference{}, err
	}
	lowered.segs = append(lowered.segs, name)
	lowered.text = referenceText(lowered)
	return lowered, nil
}

// lowerSchemaReferenceISO is lowerSchemaReference over the tree: the schema
// half of a reference, with no name yet.
func lowerSchemaReferenceISO(sr ast.SchemaReference) (reference, error) {
	switch s := sr.(type) {
	case *ast.ReferenceParameterSpecification:
		return reference{}, ErrReferenceParameter
	case *ast.RootSchemaReference:
		return reference{anchor: anchorAbsolute}, nil
	case *ast.AbsoluteDirectorySchemaReference:
		return absoluteDirectoryReference(s)
	case *ast.PredefinedSchemaReference:
		if s.Schema == ast.HomeSchema {
			return reference{}, ErrHomeSchemaReference
		}
		// CURRENT_SCHEMA and the bare period are the same referent.
		return reference{anchor: anchorCurrent}, nil
	case *ast.RelativeDirectorySchemaReference:
		return relativeDirectoryReference(s)
	}
	return reference{}, ErrUnsupportedSource
}

// absoluteDirectoryReference lowers /dir/.../schema.
func absoluteDirectoryReference(s *ast.AbsoluteDirectorySchemaReference) (reference, error) {
	var dirs *ast.SimpleDirectoryPath
	if s.Directory != nil {
		dirs = s.Directory.Path
	}
	segs, err := isoDirectorySegments(dirs, s.Schema)
	if err != nil {
		return reference{}, err
	}
	return reference{anchor: anchorAbsolute, segs: segs}, nil
}

// relativeDirectoryReference lowers ../.../dir/schema: a climb of one per
// double period, then the directories.
func relativeDirectoryReference(s *ast.RelativeDirectorySchemaReference) (reference, error) {
	var dirs *ast.SimpleDirectoryPath
	climb := 0
	if s.Directory != nil {
		dirs, climb = s.Directory.Path, s.Directory.Parents
	}
	segs, err := isoDirectorySegments(dirs, s.Schema)
	if err != nil {
		return reference{}, err
	}
	return reference{anchor: anchorClimb, climb: climb, segs: segs}, nil
}

func isoDirectorySegments(dirs *ast.SimpleDirectoryPath, schemaName *ast.Identifier) ([]string, error) {
	var ids []*ast.Identifier
	if dirs != nil {
		ids = append(ids, dirs.Directories...)
	}
	ids = append(ids, schemaName)
	segs := make([]string, 0, len(ids))
	for _, id := range ids {
		seg, err := isoSegment(id)
		if err != nil {
			return nil, err
		}
		segs = append(segs, seg)
	}
	return segs, nil
}

// isoSegment reads one name as a path segment, refusing a delimited one
// (ErrDelimitedReferenceSegment): it may hold a solidus or a period, or
// nothing, so it is not one safe path element.
func isoSegment(id *ast.Identifier) (string, error) {
	if id.Form == ast.DoubleQuotedIdentifier || id.Form == ast.AccentQuotedIdentifier {
		return "", ErrDelimitedReferenceSegment
	}
	return id.Name, nil
}

// referenceText spells a lowered reference back for diagnostics, as the
// author would have written it.
func referenceText(r reference) string {
	var b strings.Builder
	switch r.anchor {
	case anchorAbsolute:
		b.WriteString("/")
	case anchorClimb:
		b.WriteString(strings.Repeat("../", r.climb))
	case anchorCurrent:
		if len(r.segs) > 1 {
			b.WriteString("./")
		}
	}
	b.WriteString(strings.Join(r.segs, "/"))
	return b.String()
}
