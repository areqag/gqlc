package gql_test

import "github.com/chibidi-io/gqlc/internal/schema/gql"

// corpusAreaB holds the corpus entries for node types, label sets and property
// types. One area variable per author so that two authors never edit the same Go
// file; corpusAreas fixes the directories these entries may live in.
var corpusAreaB = []corpusEntry{
	{
		file:    "18.2-node-type/pattern_multi_label.gql",
		outcome: resolves,
		feature: "mandatory",
	},
	{
		file:     "18.2-node-type/pattern_properties_only.gql",
		outcome:  unsupported,
		sentinel: gql.ErrUnnamedNodeType,
		feature:  "mandatory",
		bead:     "gqlc-0ri",
		reason:   "property types with no label set — the schema model keys node types by label set (the `Nodes: make(map[graph.LabelSetKey]schema.NodeType)` construction in func (rawSchema) resolve, resolve.go), and an empty key is not a blank name but the same key for every unlabelled type, so a second one would collide rather than differ. Decided in ADR 0018: declined on gqlc's model, not on a reading of the standard. nodeTypeImpliedContent alternative 2 has no other route",
	},
	{
		file:    "18.2-node-type/pattern_label_implication.gql",
		outcome: resolves,
		feature: "GG21",
	},
	{
		file:     "18.2-node-type/implied_key_label.gql",
		outcome:  unsupported,
		sentinel: gql.ErrImpliedLabelIsKeyLabel,
		feature:  "GG21",
		bead:     "gqlc-0ri",
		reason:   "an implied label that is also a declared type's key label is the one part of GG21 gqlc declines: Fabric inherits that type's properties, Neo4j forbids the schema, and the standard's position is unresolved — see ADR 0015",
	},
	{
		file:     "18.2-node-type/implied_key_label_declared_later.gql",
		outcome:  unsupported,
		sentinel: gql.ErrImpliedLabelIsKeyLabel,
		feature:  "GG21",
		bead:     "gqlc-0ri",
		reason:   "implied_key_label.gql in the order that discriminates: the implying declaration comes first, so the key label it collides with is only read afterwards. resolve() defers rejectInheritance past the node loop for exactly this, a collision being a property of the whole body rather than of a prefix of it",
	},
	{
		file:     "18.2-node-type/implied_key_label_not_first.gql",
		outcome:  unsupported,
		sentinel: gql.ErrImpliedLabelIsKeyLabel,
		feature:  "GG21",
		bead:     "gqlc-0ri",
		reason:   "implied_key_label.gql with the collision moved off the front of the implied label set. rejectInheritance checks every label a declaration implies rather than only the first, and its comment says so — `(:A&B)` holds both A and B as key labels, so implying either collides — but every other GG21 file collides on the first label, so narrowing the loop to that one left nothing red. Zeta is second as written and in sort order, so the case discriminates however the implied set comes to be ordered",
	},
	{
		file:     "18.2-node-type/implied_key_label_second_implying_declaration.gql",
		outcome:  unsupported,
		sentinel: gql.ErrImpliedLabelIsKeyLabel,
		feature:  "GG21",
		bead:     "gqlc-0ri",
		reason:   "implied_key_label_not_first.gql moved out one level: rejectInheritance walks the implying declarations and then each one's implied labels, and the outer loop needed its own case. Manager implies Staff, which nothing holds as a key label, so a check that stops at the first implying declaration accepts a body whose second one collides on Person",
	},
	{
		file:     "18.2-node-type/empty_key_label_set.gql",
		outcome:  unsupported,
		sentinel: gql.ErrUnnamedNodeType,
		feature:  "GG21",
		bead:     "gqlc-0ri",
		reason:   "`(=> :Thing)` declares an explicitly empty key label set, and a node type with no identity has nothing to key Schema.Nodes on; GG22's inference does not apply because a key label set was declared",
	},
	{
		file:    "18.2-node-type/phrase_form.gql",
		outcome: resolves,
		feature: "mandatory",
	},
	{
		file:    "18.2-node-type/phrase_unnamed.gql",
		outcome: resolves,
		feature: "mandatory",
	},
	{
		file:     "18.2-node-type/phrase_name_only.gql",
		outcome:  unsupported,
		sentinel: gql.ErrUnnamedNodeType,
		feature:  "mandatory",
		bead:     "gqlc-0ri",
		reason:   "`NODE TYPE Person` names the type and declares no labels, so it lands where every unlabelled type lands. The name reaches NodeType.Name and still confers no identity, Schema.Nodes being keyed on the key label set — ADR 0018's argument, reached through nodeTypePhraseFiller alternative 1 rather than through a pattern",
	},
	{
		file:    "18.2-node-type/pattern_key_label_set_only.gql",
		outcome: resolves,
		feature: "GG21",
	},
	{
		file:    "18.2-node-type/phrase_key_label_set_only.gql",
		outcome: resolves,
		feature: "GG21",
		reason:  "the phrase spelling of pattern_key_label_set_only.gql. The two node collectors copy fillerContent's fields through separate hand-written assignments, so the pattern file grounds only its own; every other key-label-set file is pattern form, and narrowing EnterNodeTypePhrase's hasKeyLabelSet copy to a constant false left the suite green",
	},
	{
		file:     "18.2-node-type/phrase_unsupported_property_type.gql",
		outcome:  unsupported,
		sentinel: gql.ErrPathValueType,
		feature:  "mandatory",
		bead:     "gqlc-0ri",
		reason:   "the value type is incidental — constructed_path.gql already pins that PATH declines. This file pins that the phrase-form node collector forwards the decline at all: every value-type decline in the corpus is written as a pattern-form node, so dropping the l.fail from EnterNodeTypePhrase's error arm left the suite green, silently discarding a phrase-form node that carries an unsupported property type. It spelled RECORD until gqlc-h9n.33 made records resolve, at which point the file would have pinned nothing; the family moved to a permanently declined one so the guard survives the next lifted decline too",
	},
	{
		file:    "18.2-node-type/pattern_empty_property_block.gql",
		outcome: resolves,
		feature: "mandatory",
	},
	{
		file:    "18.2-node-type/pattern_property_typed_elided.gql",
		outcome: resolves,
		feature: "mandatory",
	},
	{
		file:     "18.2-node-type/property_name_repeated.gql",
		outcome:  unsupported,
		sentinel: gql.ErrDuplicatePropertyName,
		feature:  "mandatory",
		bead:     "gqlc-0ri",
		reason:   "ADR 0030 rejects a repeated property name rather than deciding a precedence between the two declarations. The free ISO BNF admits the syntax — <property type list> states no uniqueness constraint — so which reading the standard intends is Syntax Rules prose gqlc does not have, and rejection was chosen because keeping one declaration and discarding the other is the only reading that can be wrong silently. Declined permanently as a gqlc decision, not a reading of ISO (ADR 0049). This was a resolves entry with a semanticCase pinning the accidental last-wins; the sentinel supersedes both",
	},
	{
		file:    "18.4-label-set/label_forms.gql",
		outcome: resolves,
		feature: "mandatory",
	},
}

// semanticAreaB holds this area's semantic cases: files above that resolve to a
// model known to be wrong. If the linter reports this unused, corpusAreas has lost
// its `semantic:` entry — TestCorpusManifest says so too, by area name. Wire it
// back rather than deleting this. Should the list ever empty out again, keep the
// []semanticCase{} spelling: the manifest requires non-nil, so
// `var x []semanticCase` reads as a lost wiring.
//
// It is empty again as of gqlc-4np: its one case — property_name_repeated.gql,
// two declarations of `id` resolving to one property — stopped being a blind
// spot when ADR 0030 gave the construct ErrDuplicatePropertyName. The file did
// not go; it is now an unsupported entry above, the same passage
// kind_undirected_arc_directed made under gqlc-h9n.3.
var semanticAreaB = []semanticCase{}
