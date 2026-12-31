# Usage Guide: Codeshot

## What This Does

Codeshot turns a CodeGraph index into diagrams you commit to your docs and checks your CI runs: a whole-repo architecture diagram (with `--forbid` rules that fail the build), a diagram of what a diff touches, or one symbol's caller/callee trail. `--embed` keeps a diagram inside a markdown doc, and `--check` exits 1 when the code has drifted from it — pulled live from the code, not hand-drawn or remembered.

## How to Use It

**One-time setup, per machine:** follow [README.md](README.md#install)'s "Install" section (installs Codeshot, `codegraph`, and `graphviz`, and indexes the repo you want to graph). If `codegraph` or `graphviz` is missing when you run Codeshot, it tells you exactly what's missing and how to install it — you don't need to guess.

**Every time you want a diagram:**

1. `cd` into (or point `--path` at) the repo you want to graph.
2. Run `codeshot <SymbolName>`.
3. Codeshot prints the path to the generated PNG on success — open that file to see the diagram.

Optional flags:
- Point at a different repo: `codeshot <SymbolName> --path /path/to/other/repo`
- Choose where the image is saved: `codeshot <SymbolName> --out ~/Desktop/diagram.png`
- Fetch more callers/callees for a heavily-used symbol: `codeshot <SymbolName> --limit 200` (default is 50)
- Keep the image readable for a heavily-used symbol: `codeshot <SymbolName> --limit 200 --max-render 30` — fetches up to 200 (so the truncation warning stays accurate) but only draws the first 30 distinct callers/callees, instead of a huge image
- Render as SVG instead of PNG: `codeshot <SymbolName> --format svg --out diagram.svg` — stays crisp when you zoom in and keeps text selectable, useful for a diagram you'll want to inspect closely rather than just glance at
- See callers-of-callers / callees-of-callees, not just the direct trail: `codeshot <SymbolName> --depth 2` — each extra hop is drawn in a progressively lighter, thinner line so you can tell how far a node is from the symbol; Codeshot fetches this itself (CodeGraph has no multi-hop query of its own), so a heavily-connected symbol at `--depth 3`+ can be slow, and Codeshot will warn on stderr if it hit its node-discovery safety cap before finishing (raise it with `--max-depth-nodes`, default `200`)
- If the symbol name itself starts with a dash (rare — e.g. a mangled/generated name), put flags first and separate the name with `--`: `codeshot --path /path/to/repo -- -MangledName`

**Reading the diagram:** boxes are code symbols; the symbol you asked about is highlighted darker. Arrows point in call direction — an arrow into your symbol is a caller, an arrow out is something it calls. Dashed arrows mean the caller is test code, so you can tell "is this only exercised by tests" at a glance. A dotted gray arrow labeled "file" means CodeGraph could only trace a module-level/import reference, not an actual function call site (common with dependency-injection patterns) — treat it with more skepticism than a solid arrow.

## Generating a whole-repo architecture diagram

This is a different question from "what touches this symbol" — it's "how do
the files in this repo depend on each other." Run:

```bash
codeshot --architecture --path /path/to/repo --out architecture.svg --format svg
```

Codeshot enumerates every symbol CodeGraph knows about in that repo, probes
each one's callees, and rolls the results up into a file-to-file graph — a
box per file, an arrow per pair of files with at least one call between
them, labeled with how many calls. Boxes for test files render dashed, same
as symbol mode. Unlike symbol mode, there's no `<SymbolName>` argument — the
`--architecture` flag replaces it, and combining the two is rejected.

**Too many files to read? Group them.** On anything bigger than a handful of
files, a box per file is a hairball. `--group-depth <n>` draws directories
instead — files roll up into their first `n` path segments, and the call counts
between them are summed:

```bash
codeshot --architecture --path /path/to/repo --group-depth 1 --out modules.svg --format svg
```

`--group-depth 1` gives you the top-level module map (`src/` → `lib/`,
`test/` → `src/`); `--group-depth 2` splits one level finer (`src/api/` →
`src/db/`). Calls *inside* a group don't draw an arrow — the diagram is about
coupling between modules, the same reason calls inside one file don't draw one.
Prefer this over `--max-render` when the graph is dense: `--max-render` throws
the quiet files away entirely, while grouping keeps every *cross-module* call
and just zooms out. Calls between two files in the same group don't draw an
arrow, so the weights on a grouped diagram add up to less than the per-file
one's — that difference is the repo's intra-module traffic, not a dropped edge.
Files at the repo root have no directory to roll into, so they stay as
themselves.

**Mostly test files?** `--exclude-tests` leaves them out of the drawing, so
the per-file graph shows only how the code itself fits together. Rules still
see the test files: a test that breaks a `--forbid` rule still fails the run. Codeshot says on stderr how many edges and test files
it left out and which directories they were in, so a real package that only
looks like tests (one named `spec/`) is noticed.

`--architecture` takes about a second: Codeshot reads codegraph's index file directly.
`--max-symbols <n>` (default 500) caps how many enumerated symbols are
counted; Codeshot tells you on stderr if it stopped early. Note what "partial"
means: symbols are probed in path order, so the cut is a prefix, not a sample —
files late in path order go unprobed and can therefore appear to call nothing
when they really do. Raise `--max-symbols` before trusting a sparse-looking
corner of a big repo's diagram. `--max-render`
carries over from symbol mode (see above), capping files or groups drawn.
`--limit` has no effect here (the index read is complete); passing it prints a warning.
`--depth`/`--max-depth-nodes` don't apply here and are rejected unless left
at their defaults.

### Enforcing architecture rules

`--forbid` turns the diagram into a check. Say UI code must never reach the
database layer directly:

```bash
codeshot --architecture --path . --forbid 'src/ui/->src/db/' --out arch.svg --format svg
```

A side ending in `/` is a directory (every file under it); anything else is one
exact file. Repeat `--forbid` for more rules. If any call crosses a forbidden
line, Codeshot lists each offending file edge and its weight, draws it red in
the diagram (under `--group-depth`, the directory edge it rolls up into), and
exits 1 — so a CI step fails and the image shows where. Without a broken rule
nothing is red and the diagram is unchanged. Rules are
checked on every per-file edge, even ones `--group-depth` merges or
`--max-render` leaves out of the picture. They can only see calls the scan
found, so raise `--limit`/`--max-symbols` if Codeshot warns the scan was cut.

If either side of a `--forbid` flag matches no file in the graph, Codeshot
warns on stderr so you can check for a typo or a moved file. A file counts
if it appears at either end of a cross-file call, even when hidden from the
diagram. The warning alone leaves the exit code unchanged. A rule whose
sides both match files but have no forbidden call between them stays quiet.

#### A rules file

For more than a couple of rules, put them in a file and pass `--rules`:

```bash
codeshot --architecture --path . --rules .codeshot.yaml --out arch.svg --format svg
```

```yaml
version: 1

# Top to bottom: a layer may use itself and any layer below it, never one above.
layers:
  - name: ui
    paths: [src/ui/]
  - name: services
    paths: [src/services/]
  - name: db
    paths: [src/db/, "lib/*/storage/"]

forbid:
  - from: src/services/billing/
    to: src/services/auth/
    reason: billing calls auth through its API only

allow:                      # exceptions to the layers and every forbid rule
  - from: src/db/migrations/seed.go
    to: src/services/
```

- **layers** — an edge from a lower layer to a higher one breaks the rule
  (`db` calling into `ui` here). Layer paths are directories; a file in no
  layer isn't checked against the layers, and a file in two layers is an
  error.
- **forbid** — like `--forbid`, with an optional `reason` printed next to
  each violation.
- **allow** — an edge an allow rule matches is never a violation, whether a
  layer, a forbid rule in the file or a `--forbid` flag would flag it. An
  allow may carry a `reason` too, as a note for readers; it isn't printed.

In the file, a side (and a layer path) may use `*`, `?` and `[...]`
wildcards, matched one path segment at a time: `lib/*/storage/` is every
`storage/` directory one level under `lib/`, and `pkg/*_test.go` is every test
file directly in `pkg/`. A backslash makes the next character literal, so a
Next.js route directory is `app/\[slug\]/`. `**` isn't supported; a side
ending in `/` already covers everything below it. `--forbid` flags don't take
wildcards: their sides are matched exactly as written, as they always were.

Each violation names what it breaks (`breaks the layers in .codeshot.yaml
('db' may not depend on 'services', a layer above it)`), and is drawn red, as
with `--forbid`. An edge that breaks two rules is listed once per rule, and the
count says so (`2 file edge(s) break an architecture rule (3 violations)`).
An empty trailing `---` is fine.
`--forbid` flags still work beside the file. The file is read and checked
before any graph work: a typo in a key, a missing `version: 1`, a second YAML
document (`---`), a side starting with `/`, two layers whose directories
overlap or a bad pattern fails at once, naming the entry. (Layers whose paths
are patterns are checked for overlap file by file instead.) This repo checks its own
[`.codeshot.yaml`](.codeshot.yaml) in CI.

#### Code-scanning alerts with `--sarif`

`--sarif <file>` also writes the violations as [SARIF
2.1.0](https://docs.oasis-open.org/sarif/sarif/v2.1.0/sarif-v2.1.0.html), the
format GitHub code scanning reads, so each one shows up as an alert on the line
of the pull request that added it:

```yaml
jobs:
  architecture:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      security-events: write      # upload-sarif needs it
    steps:
      - uses: actions/checkout@v4
      # ... install codeshot, codegraph and graphviz, build the index ...
      - run: codeshot --architecture --path . --rules .codeshot.yaml --sarif codeshot.sarif --format svg --out arch.svg
      - uses: github/codeql-action/upload-sarif@v3
        if: always()              # upload even when the rules failed the step
        with:
          sarif_file: codeshot.sarif
          category: codeshot
```

Each result sits in the depending file, at the first line where it calls or
refers to the other file (the smallest line codegraph, the snapshot or the
SCIP index records; the calling function's first line when only that is
known), with the depended-on file as a related location. When no source knows
a line, the result points at line 1 of the file. codeshot sets the alert's
fingerprint (`primaryLocationLineHash`, which GitHub uses to track an alert)
from the rule and the two files, not the line, the rules file's name or a
rule's `reason`, so moving the call or rewording a reason doesn't open a new
alert. (upload-sarif logs a warning per result that the fingerprint differs
from the one it would compute from the line's text; it keeps codeshot's.) The file is written on every run, with an empty list when nothing
breaks a rule (which is what closes fixed alerts), and also with `--check`.
`--sarif` needs a rule to check (a `--forbid` flag, or a rules file with a
forbid rule or at least two layers): a run that checks none would upload an
empty list and close every open alert. For the same reason, a `--sarif` run
whose scan `--max-symbols` cut writes no file and exits 1, naming the
`--max-symbols` to rerun with: a partial list would close the alerts of
violations past the cut. Paths are the ones in the diagram, so run from the repository
root (`--path .`) for them to match what GitHub checked out.

### Drawing from another tool's graph

`--source snapshot:<file>` draws the architecture from a graph-assay snapshot
(`graph-assay/snapshot@1`) instead of codegraph's index, so you can compare
what different code-graph tools see, or diagram a repo without codegraph
installed:

```bash
graph-assay snapshot . snap.json          # or any tool's snapshot v1 export
codeshot --architecture --source snapshot:snap.json --out arch.svg --format svg
```

Every other `--architecture` flag (`--forbid`, `--group-depth`, `--embed
--check`, ...) works the same. With `--embed`, the diagram gets its own marker
and image name, `codeshot-arch-snapshot-<tool>.svg` (the tool is the
snapshot's `subject.name`), so you can embed several tools' diagrams in one
doc and compare them. Codeshot rejects a whole snapshot whose `schema` isn't
`graph-assay/snapshot@1`, that lacks a required field (or has it `null`), or
whose edges point at nodes it doesn't have. If the snapshot has edge kinds
codeshot doesn't draw, stderr names them and their counts: those dependencies
are missing from the diagram and from `--forbid`.

A snapshot also feeds symbol mode and `--diff`:

```bash
codeshot RunSymbolMode --source snapshot:snap.json --depth 2 --out sym.svg --format svg
codeshot --diff --source snapshot:snap.json --out diff.svg --format svg
```

A symbol is matched by its exact name, or a qualified one such as
`Client.Edges`, `pkg::run` or `Type#method`, which draws only the definitions it
names; a partial or misspelled name is reported as not found, never guessed. A
name defined in several files gets each file's own callers and callees. With
`--limit`, the callers or callees kept are the first in file-path order. Edge
kinds codeshot doesn't follow (e.g. another tool's `invokes`) are named in a
warning. `--diff` still asks git under `--path` which files
changed, so the snapshot's paths must be relative to that repository's root.
With `--embed`, the marker and image name end in `-snapshot-<tool>`.

`--source scip[:<file>]` draws it from a [SCIP](https://github.com/scip-code/scip)
index instead, `index.scip` under `--path` unless you name the file:

```bash
scip-go                                   # writes ./index.scip
codeshot --architecture --source scip --out arch.svg --format svg
```

A file depends on another when it refers to a symbol defined there (a call, a
type, a constant); a reference to a package alone, such as a Go import, draws
nothing. Documents outside the project root (scip-go's cgo output in the Go
build cache) are left out. Edges are per file, so `--max-symbols` counts
files. With `--embed`, the marker and image name end in `-scip-<indexer>`,
e.g. `codeshot-arch-scip-go.svg`; bare `--source scip` also adds `--path`'s
subdirectory to the image name, as the codegraph source does, so two docs in
one directory diagramming different subtrees don't share an image. (Two
subtrees embedded in the same doc share one marker block, as they do with
codegraph.)

A SCIP index also feeds symbol mode and `--diff`:

```bash
codeshot Router.ServeHTTP --source scip --depth 2 --out sym.svg --format svg
codeshot --diff --source scip --out diff.svg --format svg
```

A reference is drawn from the innermost function, method or type whose
enclosing range (written by scip-go, scip-typescript and scip-python) holds
it, from the definition's own line on; code outside every definition is drawn
from its file. SCIP records references, not calls, so a type used in a
signature and a package-level constant are callees too. Names are matched as
with a snapshot: exact, or qualified (`Router.ServeHTTP`). A definition the
indexer gave no enclosing range can't be a caller, and stderr counts them;
old-style JavaScript property functions (`req.accepts = function () {}`) get
no range and no node from scip-typescript, so they aren't drawn at all. With
`--embed`, the marker and image name end in `-scip-<indexer>`.

### Several sources in one architecture diagram

A comma list draws one `--architecture` diagram from every source in it:

```bash
codeshot --architecture --source codegraph,scip --out arch.svg --format svg
```

Each source builds its file edges on its own (with its own `--max-symbols`
budget), then the edges are merged. An edge every source found is drawn as
usual, labeled with its weight: the highest any one source gives it, because
the sources count different things (codegraph calls, SCIP references), so
adding them would mix units. An edge only some sources found is dashed, and
its label gives each of those sources' own weight (`scip-go 3`). In svg,
every edge's tooltip shows every source's own weight (`codegraph 3, scip-go
5`). A line under the diagram names the sources.

codegraph's paths are relative to its index, which can sit above `--path`.
When codegraph is in the list and `--path` is below its index, codeshot looks
each snapshot's or SCIP index's files up on disk: paths that resolve under
`--path` are rebased onto the index root, and paths that already resolve
from the index root (one repo-wide index) are left as they are, so a file
both sources see is one box. When none of a source's files are on disk (an
index from another checkout), the paths decide: if any already begins with
`--path`'s directory, they are taken to start at the index root, otherwise at
`--path`, and a warning says which. In a list, every snapshot and SCIP path
is also cleaned (`./src/a.go` and `src/a.go` are one box), and an absolute
path is never prefixed.

`--forbid` checks the merged graph, so an edge any one source sees can fail
the run, and the violation lists which sources saw it. With `--group-depth`,
a group edge's weight is the highest per-source total of the file edges in
it. It is drawn solid only when every source saw every file edge inside it;
otherwise it is dashed and labeled with each source's own total. A source
that finds no edges at all is named in a
warning, and a source that fails (no codegraph index, an unreadable file)
stops the run with its label on the error rather than being left out. The `--embed` marker and image
name list every source in order (`codeshot-arch-codegraph-scip-go.svg`).

Lists work only with `--architecture`; symbol mode and `--diff` read one
source, because matching one symbol across sources is a separate problem.
Two consequences of the shared paths: with `--path` below codegraph's index,
codegraph still draws the whole index, so with a bare `--source scip` read
from `--path`, edges outside `--path` show as codegraph's alone. And adding
codegraph to a `--path <sub>` SCIP or snapshot run moves that source's paths
onto the index root, so a `--forbid` rule written against the old paths
(`handlers/->db/`) needs the `<sub>/` prefix. Codeshot warns if either side
no longer matches a file in the merged graph.
Two entries with the same label (two scip-go indexes, say) are refused,
since the label is how the diagram tells them apart, and so are an empty
entry (`codegraph,`) and the same entry twice. A snapshot or SCIP file whose
name contains a comma still works on its own when the file exists. Listing
the sources in another order changes the edge order, the labels and the
`--embed` marker, so it is a different diagram.

### Drawing with Mermaid instead of graphviz

`--format mermaid` writes the architecture diagram as a
[Mermaid](https://mermaid.js.org/) flowchart, which GitHub, GitLab and many
docs sites render straight from markdown:

```bash
codeshot --architecture --path . --group-depth 2 --format mermaid --embed README.md
```

With `--embed`, the diagram goes into the doc as a ```` ```mermaid ```` block
between its own markers (`codeshot:arch-mermaid`, `arch-d2-mermaid`, ..., so it
can sit beside the graphviz image of the same graph), so there is no image file to commit and graphviz isn't
needed at all; `--out` also writes the text to a `.mmd` file. `--embed
--check` compares the block (and the `--out` file, if named) byte for byte. It
is the same graph the image shows: the same files and edges, `--group-depth`,
`--max-render`, test files dashed, `--forbid` and `--rules` violations red, and
with several sources, edges only some found dashed with each source's weight
and a title naming the sources. The alt text becomes the diagram's accessible
title.

GitHub won't render a Mermaid diagram with more than 500 edges or 50,000
characters, and codeshot warns when one does: narrow it with `--max-render` or
`--group-depth` (a per-file graph of a large repo is past that; a grouped one
usually isn't). Mermaid is `--architecture` only for now; symbol mode and
`--diff` draw with graphviz.

## Diagramming just what a diff touched

A third question, narrower than either of the above: "what does *this
change* touch." Run:

```bash
codeshot --diff --path /path/to/repo --out changed.svg --format svg
```

With no ref, that diagrams the symbols defined in files your **working
tree** currently changes vs `HEAD` — staged and unstaged edits both (this is
`git diff HEAD`, not bare `git diff`, which only covers unstaged changes and
would miss anything already `git add`ed). To scope it to a specific range
instead — a PR's diff, say — pass `--diff-ref`:

```bash
codeshot --diff --diff-ref origin/main...HEAD --path /path/to/repo --out pr.svg --format svg
```

Every symbol codegraph attributes to a changed file is drawn bold, as a
diagram root, with its direct callers/callees fanned out around it — same
house style as symbol mode, just one root per changed symbol instead of one
you named. Like `--architecture`, there's no `<SymbolName>` argument here;
`--diff` (or `--diff-ref`) replaces it.

Use `--diff-ref`, not the working-tree default, for anything you'll
`--embed --check` in CI — there's no working tree on a CI runner to diff
against, so the default would make the check fail (or pass) for reasons
unrelated to the code. `--diff-ref` also gives its embed its own marker id
and filename (`codeshot:diff-<ref>`), so a range-scoped diagram won't
overwrite a plain `--diff` one embedded in the same doc. `--limit`,
`--max-render`, and `--max-symbols` carry over, with `--max-symbols` now
bounding how many *changed* symbols get probed rather than the whole repo's;
`--depth`/`--max-depth-nodes` don't apply here and are rejected unless left at their defaults.

## Embedding a diagram in your docs, and keeping it fresh

Every mode — symbol, `--architecture`, and `--diff` — takes `--embed <file.md>` to write the diagram straight into an
existing markdown doc and keep it refreshed in place — the same idempotent
HTML-comment-marker approach `doctoc`/`terraform-docs` use:

```bash
codeshot --architecture --path . --out architecture.svg --embed TECHNICAL.md --format svg
```

This writes the image to `architecture.svg` and inserts (or, on re-runs, updates in place) a
block:

```markdown
<!-- codeshot:arch:start -->
![Architecture — generated by codeshot](architecture.svg)
<!-- codeshot:arch:end -->
```

Symbol mode works the same way, keyed by the symbol name
(`<!-- codeshot:<symbol>:start -->`), so several distinct diagrams can live in
one doc without clobbering each other. `--group-depth` gets its own key too
(`<!-- codeshot:arch-d1:start -->`), so you can commit both the per-file and the
per-module architecture picture in the same doc and `--check` both; so does
`--exclude-tests` (`arch-no-tests`, or `arch-d1-no-tests` with both). `--embed` **refreshes an existing doc —
it won't create one**, and a stray/half-present marker pair is an error rather
than a silent mangle. Without `--out` the image goes next to the doc under a
fixed name (`codeshot-arch.svg`, `codeshot-arch-d1.svg`, `codeshot-diff.svg`; a `--path` below the repo root adds its subpath, e.g. `codeshot-arch-services_api.svg`),
the same in every clone, so `--check` agrees between your checkout and CI's.

**Stop it going stale — `--check`.** A committed diagram silently rots the
moment the code changes. Add `--check` to *verify* the committed image and the
doc's block are current (regenerating in memory, mutating nothing) — exit `0`
if up to date, exit `1` (with what's stale) if not:

```bash
codeshot --architecture --path . --out architecture.svg --embed TECHNICAL.md --format svg --check
```

Drop that into CI or a pre-commit hook to fail the build when someone changes
the code but not the diagram. For `svg` output (the recommended `--embed`
format) `--check` compares the diagram's **structure** — the set of nodes and
call edges — not the raw rendered bytes, so it is **graphviz-version
independent**: the committed image and the CI machine can run different
`graphviz` builds without a spurious mismatch. By design it only fails on
*structural* drift (a caller/callee/edge appearing or disappearing); a
cosmetic-only change with the identical graph — e.g. a re-color — is not
flagged. Non-`svg` formats (png, svgz, …) have no recoverable structure and
fall back to a raw byte-compare, which does require CI to use the same
`graphviz` version that generated the committed image.

## What to Do When Something Breaks

- **"codeshot: 'codegraph' not found on PATH"** — Install CodeGraph and make sure it's on your PATH, then try again.
- **"codeshot: codegraph has no index for '...' yet"** — CodeGraph is installed but this repo has never been indexed. Run the exact command the message gives you (`codegraph init <path>`), then rerun codeshot. Codeshot reads CodeGraph's index; it deliberately doesn't build one for you (indexing is a heavy, persistent operation and CodeGraph's call to make).
- **"codeshot: 'dot' not found on PATH"** — Install Graphviz (`brew install graphviz` on Mac, `apt install graphviz` on Ubuntu/WSL), then try again.
- **The command runs but the diagram is empty or missing edges** — The repo probably hasn't been indexed yet, or the index is stale. Run `codegraph init` (or re-run indexing) in the target repo first. Codeshot no longer draws a blank picture silently: it warns on stderr in the two cases below.
- **"codeshot: '...' has no callers or callees in codegraph's index"** — The symbol exists but nothing calls it and it calls nothing, so the diagram is just that one box. It may be genuinely unused (dead code) or a top-level entry point — or codegraph's index is incomplete for its file (see the sparse-diagram note below). The image is still written; the warning just explains why it's a lone box.
- **"codeshot: --architecture found no cross-file call edges — the diagram is blank"** — codegraph reported no resolved calls *between files* in this repo, so there's nothing for the file-level graph to draw. Expected for a small or single-file repo; otherwise the index is likely missing or stale — run `codegraph init <path>`, then `codegraph status` to confirm it built. A blank image is still written so the `--out` path exists — except under `--embed`, where Codeshot refuses (exit 1) rather than replace a real committed diagram with a blank one, and under `--embed --check`, which fails without comparing so it doesn't send you to rerun the `--embed` that would be refused.
- **"codeshot: codegraph's index has N unresolved reference(s) from an interrupted run"** — A previous CodeGraph indexing run was cut short, so callers/callees can come back incomplete and the diagram may be silently partial. Run the `codegraph sync <path>` the message gives you (or `codegraph index` for a full rebuild), then check `codegraph status` shows 0 before trusting the diagram. Codeshot still draws the image; the warning is there so you don't trust it blindly.
- **"codeshot: symbol '...' not found in codegraph's index"** — Double-check the exact spelling/casing of the symbol name, and confirm `--path` points at the repo that actually contains it.
- **"codeshot: --architecture reads codegraph's index directly and needs codegraph 1.6.0 or later"** — Your codegraph's `query --json` carries no `qualifiedName`, which Codeshot needs to match enumerated symbols to the index. Upgrade codegraph to 1.6.0+.
- **"codeshot: --architecture could not find codegraph's index" / "could not read codegraph's index"** — There is no `.codegraph/codegraph.db` at or above `--path` (run `codegraph init`), or the index's schema isn't one Codeshot knows (a new codegraph build changed it): file an issue with your `codegraph --version`.
- **The diagram is real but looks sparse — CodeGraph's index has known gaps.** Tested against several real codebases: same-named methods on unrelated classes are sometimes merged or one silently dropped, aliased imports (`import x as y`) can return zero callers for a genuinely well-used function, and dependency-injection patterns (e.g. FastAPI's `Depends()`) often don't resolve to real caller functions at all. Codeshot only draws what CodeGraph reports — if a diagram looks thinner than you expect for a symbol you know is heavily used, that's more likely a CodeGraph indexing gap than a Codeshot bug. A `dotted gray "file"` edge (see above) is one visible symptom of this; a *missing* edge is the invisible version and harder to catch — spot-check against the real source if it matters.
- **`--out diagram.svg` produced a PNG (or vice versa)** — Codeshot only ever writes what `--format` says; it never infers format from `--out`'s extension. If you see this, you forgot `--format svg` (or whichever format matches the extension you wanted) — Codeshot now warns about this mismatch on stderr before it happens, so check for that warning first.
- **The image looks unreadable / too cluttered** — This usually means the symbol has a very large number of callers or callees. Rerun with `--max-render <n>` (e.g. `--max-render 30`) to cap how many are drawn — Codeshot will still tell you on stderr how many were left out. If the nodes themselves are legible but hard to read at the zoom level a PNG forces on you, try `--format svg` instead — it stays crisp at any zoom, so it's worth trying before reaching for `--max-render` if you still want to see everything.
- **"codeshot: showing N of M callers/callees — codegraph's --limit (L) cut off …; rerun with --limit M"** — The result was cut off and CodeGraph told Codeshot the real total. Rerun with the `--limit` the message suggests if you need the full picture.
- **"codeshot: showing N callers/callees — ... may have cut off more"** — Same situation, but your CodeGraph version doesn't report a total, so Codeshot is guessing from the count landing exactly on `--limit`. Rerun with a higher `--limit` if you need the full picture; if the count doesn't grow, nothing was actually cut (see `TECHNICAL.md` for why this older signal can be a false alarm).
- **"codeshot: --depth traversal stopped early (safety cap of 200 discovered nodes)"** — The symbol is heavily connected enough that `--depth` hit its node-discovery cap before finishing; the graph you got is real but incomplete beyond that point. Try a smaller `--depth` (2 instead of 3), a lower `--limit`, a more specific, less-central symbol, or raise the cap itself with `codeshot <Symbol> --depth 3 --max-depth-nodes 500` (default is 200).
- **`--depth` runs slowly** — Each additional hop makes one sequential `codegraph` call per newly discovered node (CodeGraph itself has no multi-hop traversal for `callers`/`callees`, so Codeshot does this client-side), so a well-connected symbol at `--depth 2` or higher can take noticeably longer than the default `--depth 1`. This is expected, not a bug.
- **`--architecture` is taking a long time** — The edge read itself takes about a second, so the time is almost always codegraph's own `query` enumerating a very large index. Rerun with a smaller `--max-symbols` (e.g. `--max-symbols 100`) for a faster, partial scan — Codeshot warns on stderr when the cap cuts the scan short.
- **`--architecture`'s diagram is a hairball / unreadable** — Reach for `--group-depth 1` first: it draws one box per top-level directory instead of one per file, so no *module-to-module* call is thrown away, the picture just zooms out (see "Generating a whole-repo architecture diagram" above). If it's still dense at group level, `--max-render <n>` (e.g. `--max-render 20`) then keeps only the busiest N nodes by total call-edge weight and drops the rest. Some remaining nodes can end up with no surviving edges if all their edges pointed at a dropped one — that's expected, not a bug, at aggressive `--max-render` values.
- **"codeshot: --diff found no changed files"** — `--diff` with no ref compares your working tree to `HEAD`, and there's nothing changed. Pass `--diff-ref <range>` (e.g. `origin/main...HEAD`) to diagram a branch or PR instead. With `--embed`, Codeshot refuses rather than replace a real committed diagram with a blank one; with `--embed --check`, it reports there's nothing to check and exits 0.
- **"codeshot: --diff found N changed file(s) but no matching symbols"** — The changed files don't define symbols CodeGraph knows about: they may be docs/config, in a language CodeGraph doesn't index, or the index is stale (`codegraph sync <path>`). Same `--embed`/`--check` handling as above.
- **"codeshot: --diff: N changed symbol name(s) also exist in another file ..."** — codegraph gave no per-file answer for those roots (per-definition results need a codegraph with upstream #1801, not in any npm release through 1.6.0), so each one shows the merged callers/callees of every same-named symbol. On npm codegraph, that is expected until a release includes #1801; with it, no definition matched the root's file. Either way, spot-check those edges against the code.
- **"codeshot: --check: diagram '...' is out of date"** (or **"the codeshot:… block in '...' is out of date or missing"**) — The code changed but the committed diagram didn't. Rerun the same command without `--check`, then commit the updated image and doc.
- **"codeshot: --group-depth N left no edges to draw"** — Every call in the repo is between files that share a group at that depth, so the grouped diagram is blank. The message tells you which of the two causes it is. *"every file falls into a single group"* (common at `--group-depth 1` where everything lives under `src/`) means the depth is too coarse — try 2 or 3. *"the N groups at this depth have no calls between them"* means the modules genuinely don't call each other at this depth; going deeper will stay blank, so drop the flag for the per-file graph.

For anything not covered here, check `TECHNICAL.md` or open an issue on the GitHub repo.

## FAQ

**Do I need to run this from inside the repo I want to graph?**
No — use `--path` to point at any repo. Running from inside it is just the default.

**Does this modify my code or my repo's index?**
It never touches CodeGraph's index or your code. It writes an image (and a short-lived temp `.dot` file that it deletes automatically). The one exception is `--embed`, which you ask for explicitly: it writes the image next to the doc you name and updates that doc's `codeshot` block. `--check` writes nothing.

**Can I graph a symbol in a repo I haven't indexed yet?**
No — CodeGraph needs to index the repo first (`codegraph init`) before Codeshot has anything to query.

**Where does the output file go if I don't specify `--out`?**
Your system's temp directory, with a name like `callgraph-<Symbol>-<timestamp>.png` (or `arch-<repoName>-<timestamp>.png` for `--architecture`, `diff-<repoName>-<timestamp>.png` for `--diff`; either with `.svg` etc. if you passed `--format`). Codeshot always prints the exact path so you don't have to guess.

**What output formats does `--format` support?**
Anything the `dot` binary on your system supports via `-T<format>` — `png` (default), `svg`, `pdf`, and many more. Run `dot -T` with no argument to see the exact list your graphviz install supports.
