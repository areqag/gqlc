# ISO GQL BNF production names — source of `productions.go`

`productions.go` vendors the **name** of every production ISO/IEC 39075's BNF
artefact defines: all 814. The production **bodies** are not vendored, for the
reason `internal/schema/gql/isobnf/SOURCE.md` gives. That file also records the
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

## What this list is not

A production list, not a grammar. Twenty-three of the 814 productions carry `!! See
the Syntax Rules.` in their body, as the whole of it or as one alternative: ISO
defers even their syntax to prose gqlc has not bought (`gqlc-lir`). The script
lists them as `ProseOnly`, and refuses an artefact with a different count. Each
is implemented as gqlc's reading, a listed decision pinned by a test (ADR 0049),
and the parser's production gate counts that decision, not a parse function.
