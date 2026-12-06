package gql

import (
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/schema"
)

// rawNode is a node type collected during the walk, before resolution — one of
// the "raw" intermediate forms (with [rawEdge] and [rawEndpoint]) that exist only
// between collection and resolve(). Its labels are still raw LabelSets, not yet
// canonical keys, and it keeps the declaration-local alias, which is used only to
// resolve edge endpoints and is never part of the persisted identity.
//
// The two label fields mirror <node type filler> rather than the
// final model: keyLabels is the phrase before `=>` and impliedLabels the label
// set after it. Applying GG22 — inferring an absent key label set from the
// implied content — is resolve()'s job, so this form stays a faithful reading of
// the syntax tree and the semantic rule stays testable in plain Go.
type rawNode struct {
	// hasKeyLabelSet records whether a nodeTypeKeyLabelSet child was present,
	// which keyLabels alone cannot say: `labelSetPhrase?` is optional, so the
	// explicitly empty `(=> :Thing)` and the `=>`-less `(:Thing)` both leave
	// keyLabels empty and must resolve differently. Only the latter gets GG22's
	// inference; the former declared an empty identity and is rejected.
	hasKeyLabelSet bool
	keyLabels      graph.LabelSet
	impliedLabels  graph.LabelSet
	name           string
	alias          string
	props          map[string]schema.Property
}
