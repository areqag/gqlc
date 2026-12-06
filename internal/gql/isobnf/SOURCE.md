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

A production list, not a grammar. Sixteen of the 814 productions have `!! See the
Syntax Rules.` as their whole body: ISO defers even their syntax to prose gqlc has
not bought (`gqlc-lir`). A parse function for one of those is a reading, not a
transcription, and says so where it is written.
