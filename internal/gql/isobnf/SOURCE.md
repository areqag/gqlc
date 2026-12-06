# ISO GQL BNF production names — source of `productions.go`

`productions.go` vendors the **name** of every production ISO/IEC 39075's BNF
artefact defines: all 814. The production **bodies** are not vendored, for the
reason `internal/schema/gql/isobnf/SOURCE.md` gives, with one exception: the
keyword terminals that the alternatives of `<reserved word>`, `<pre-reserved
word>` and `<non-reserved word>` spell, and nothing else of those three bodies
(see "Keyword lists" below). That file also records the
artefact's provenance, URL, fetch date and licence; this list is derived from the
same artefact, and `isobnf.SourceSHA256` here must equal the one there
(`TestSameArtefactAsTheDDLClosure`).

## Regeneration

```bash
scratch=$(mktemp -d); trap 'rm -rf "$scratch"' EXIT
curl -sSL 'https://standards.iso.org/iso-iec/39075/ed-1/en/ISO_IEC_39075(en).bnf.txt' -o "$scratch/iso39075.bnf.txt"
python3 extract_productions.py "$scratch/iso39075.bnf.txt" > productions.go
```

The script refuses an artefact whose SHA-256 or production count differs from
the pinned ones, so a new edition cannot land as a silent regeneration.

## Keyword lists

The script also emits `ReservedWords`, `PreReservedWords` and
`NonReservedWords`: the keywords the alternatives of `<reserved word>`,
`<pre-reserved word>` and `<non-reserved word>` spell out (222, 40 and 48). These
are terminal spellings, the words themselves, which any lexer of the language
has to list anyway; no production body beyond them is vendored. The script
refuses a body with an alternative that is not a keyword, and a count other than
the pinned one. The parser's `reservedWords` is held to them by content
(`internal/gql/parser/keywords_test.go`, bd `gqlc-ie2fj.2.10`).

## What this list is not

A production list, not a grammar. Twenty-three of the 814 productions carry `!! See
the Syntax Rules.` in their body, as the whole of it or as one alternative: ISO
defers even their syntax to prose gqlc has not bought (`gqlc-lir`). The script
lists them as `ProseOnly`, and refuses an artefact with a different count. Each
is implemented as gqlc's reading, a listed decision pinned by a test (ADR 0049),
and the parser's production gate counts that decision, not a parse function.
