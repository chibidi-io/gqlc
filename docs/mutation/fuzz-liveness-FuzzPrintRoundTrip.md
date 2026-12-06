# Liveness rows: FuzzPrintRoundTrip

FuzzPrintRoundTrip (`internal/gql/parser/print_test.go`) holds ADR 0052's
Testing 5 print, re-parse, compare-equal property under fuzzing. Every input
that parses is printed by `ast.Print`, parsed again, and must give the same
tree, positions aside. These rows answer §10's question of
[the nightly fuzzing plan](../specs/nightly-fuzzing-plan.md) for it: can this
harness find a defect at all, and which detector reports it? They are run by

    just fuzz-liveness FuzzPrintRoundTrip

which executes `.github/scripts/fuzz-liveness/FuzzPrintRoundTrip.rows` through
`driver.sh` beside it. Each row plants one `sed` mutation in the AST printer,
`internal/gql/ast/print.go`, in a `git archive HEAD` extract under
`mktemp -d`, never in a checkout.

## The run

Measured 2026-12-06 at `ff3835b0` (bd gqlc-ie2fj.5.2's branch, with bd
gqlc-ie2fj.5.9 folded in), go1.27.4, 16 CPUs shared with other agents (load
~20-25), and budget `LIVENESS_BUDGET=2m` rather than the plan's 5m, as for
[FuzzParseProgram](fuzz-liveness-FuzzParseProgram.md). Every row and control
started from an empty grown corpus (`GQLC_FUZZ_CACHEDIR` set per row).

The md5 columns pin **movement, not identity** (see [README](README.md)): they
are the first 8 hex digits of the file before and after the `sed`, and the
diffs below are the bytes.

| row | kind | mutation | md5 before | md5 after | command | verdict | detector | wall |
|---|---|---|---|---|---|---|---|---|
| C1 | control | none | - | - | `go test -count=1 -run '^FuzzPrintRoundTrip$' ./internal/gql/parser` | GREEN | - | 2s |
| C2 | control | none | - | - | `just fuzz FuzzPrintRoundTrip 2m` | GREEN | - | 149s |
| R1 | property round trip | `IMPLIES` is printed as `=>` | ead6c4ec | 1d682979 | C1's command | **KILLED** | detector=property crashers=0 | 1s |
| R2 | mutation-reach | an identifier holding `J` is printed with `_` after it | ead6c4ec | 1807ded3 | `just fuzz FuzzPrintRoundTrip 2m` | **KILLED** | detector=property crashers=1 | 20s |
| R3 | slow call | R2's condition sleeps 7 s | ead6c4ec | 7e384a30 | `just fuzz FuzzPrintRoundTrip 2m` | **KILLED** | detector=fuzzkit.Guard crashers=1 | 23s |

What each row means:

- **R2 is the row that shows the fuzzer, not the corpus, finds defects.**
  Before fuzzing, the driver re-ran the mutant's seeds, and they were green.
- **R1** breaks something the seeds already reach, so the seed pass reports
  it (`crashers=0`). It shows the property is checked. It does not show that
  mutation reaches it.
- **R3's evidence pins the 7 s**, not just any slow input.
- **What this record is not:** it records the rows above, not a census of
  what the target can miss. One known limit: an input that does not parse is
  skipped, since FuzzParseProgram holds those to their own properties. So a
  printer defect shows only on inputs the parser accepts.

The diffs:

- R1: `-		p.kw("IMPLIES")` / `+		p.kw("=>")` in `(*Implies).printTo`.
- R2: at the head of `identifierText`, `+	if strings.Contains(n.Name, "J") {` / `+		return n.Name + "_"` / `+	}`.
- R3: R2's lines with `time.Sleep(7 * time.Second)` in place of the return,
  and `+	"time"` in the imports.

Evidence lines, as the driver printed them:

- R1: `print_test.go:142: property round trip: the printed text parses back to another tree`
- R2: `print_test.go:142: property round trip: the printed text parses back to another tree`
- R3: `print_test.go:136: fuzzkit.Guard: slow input: the call took 7.000647601s, over the 2s limit`
