// Package gql implements schema.Parser for GQL graph types: internal/gql/parser
// reads the source into an ISO syntax tree, a walk over that tree (lower.go)
// collects raw element types, and a post-walk pass resolves edge endpoints
// (forward references are legal in a graph type body). ADR 0052 made this the
// only pipeline; the ANTLR listener it replaced was deleted at the cutover (bd
// gqlc-ie2fj.4).
package gql

import (
	"github.com/chibidi-io/gqlc/internal/graph"
	"github.com/chibidi-io/gqlc/internal/schema"
)

// rawEdge is an edge type collected during the walk, before resolution — one of
// the "raw" intermediate forms (with [rawNode] and [rawEndpoint]) that exist only
// between collection and resolve(). Its endpoints stay unresolved (as rawEndpoint)
// because a GQL graph type is an order-independent set: an endpoint may name a
// node type declared later in the body, so it can't be resolved until every node
// type is known (see resolve.go). source and target are already in canonical
// source->target order — the grammar normalises a left-pointing arc, exposing the
// arrow's tail as the source.
//
// Its two label fields split at `=>` exactly as [rawNode]'s do; see there for why
// the key/implied split is preserved into the raw form instead of being collapsed
// during the walk.
type rawEdge struct {
	hasKeyLabelSet bool
	keyLabels      graph.LabelSet
	impliedLabels  graph.LabelSet
	name           string
	props          map[string]schema.Property
	source         rawEndpoint
	target         rawEndpoint
}

// rawEndpoint is one end of a [rawEdge] before resolution: either an alias bound
// to a node type elsewhere in the body, or an inline node-type filler whose label
// set is its identity (inline properties are ignored — the filler only names which
// declared node type the endpoint is). It is its own type, rather than four loose
// fields on rawEdge, so source and target each read as a single endpoint.
type rawEndpoint struct {
	alias  string
	labels graph.LabelSet
}
