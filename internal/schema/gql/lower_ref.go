package gql

import (
	"github.com/chibidi-io/gqlc/internal/gql/ast"
)

// lowerCopyOf reduces a COPY OF source to a reference, or names why the
// spelling is declined (ADR 0034 §3.3). Every rejection is a judgment about the
// spelling and not about any catalogue, which is why Parse and Load report
// them identically. The checks run in this order: a parameter, the name, an
// object parent, then the schema half. src is the source the tree was parsed
// from; the reference's text is read out of it.
func lowerCopyOf(c *ast.CopyOfGraphType, src []byte) (reference, error) {
	switch ref := c.Reference.(type) {
	case *ast.ReferenceParameterSpecification:
		return reference{}, ErrReferenceParameter
	case *ast.CatalogGraphTypeParentAndName:
		lowered, err := lowerParentAndName(ref)
		if err != nil {
			return reference{}, err
		}
		lowered.text = referenceText(src, ref)
		return lowered, nil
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
		return reference{anchor: anchorCurrent, segs: []string{name}}, nil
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
	lowered, err := lowerSchemaReference(parent.Schema)
	if err != nil {
		return reference{}, err
	}
	lowered.segs = append(lowered.segs, name)
	return lowered, nil
}

// lowerSchemaReference lowers the schema half of a reference: everything before
// the graph type name. The returned reference carries no name yet; its caller
// appends one. An alternative added to the tree later has no justification of
// its own to name yet, so it reports the bare class, ErrUnsupportedSource,
// rather than being dropped (ADR 0016).
func lowerSchemaReference(sr ast.SchemaReference) (reference, error) {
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

// referenceText is the reference as the author wrote it, for the Loader's
// COPY OF diagnostics: the source from its first token to the end of its graph
// type name, comments and white space inside it included. A re-spelling of the
// lowered reference cannot be that, since CURRENT_SCHEMA/gt, ./gt and gt lower
// to the same one (bd gqlc-ie2fj.3.1). The name is a regular identifier, since
// lowerParentAndName refuses a delimited one before this runs, so its spelling
// is its source bytes and ends the span.
func referenceText(src []byte, pn *ast.CatalogGraphTypeParentAndName) string {
	start, end := pn.Position().Offset, pn.Name.Offset+len(pn.Name.Name)
	if start < 0 || start > end || end > len(src) {
		return pn.Name.Name
	}
	return string(src[start:end])
}
