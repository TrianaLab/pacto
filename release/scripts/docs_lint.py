#!/usr/bin/env python3
"""Deterministic documentation quality gate for the Pacto monorepo (`make docs-lint`).

Three tools, three concerns, no overlap -- a rule has exactly one home:

  (a) markdownlint  Markdown SYNTAX      .markdownlint-cli2.jsonc
  (b) Vale          PROSE                .vale.ini + .vale/styles/Pacto/
  (c) budgets       STRUCTURE            the limits below
  (d) links         ROOT CROSS-REFS      what `mkdocs build --strict` cannot see
  (e) inventory     THE CUT'S RECORD     release/docs-inventory.yaml against the tree
  (f) anatomy       PAGE SHAPE           purpose, steps, one `## Next` (opted-in rows)
  (g) visual        FIRST SCREEN         a diagram, terminal or image after the H1 (done rows)
  (h) wording       PLATFORM, NOT IDP    narrative pages and nav labels
  (i) interactive   DIAGRAM FIRST        boxes and arrows open their details
  (j) internals     NO IMPLEMENTATION    narrative pages say what, never how
  (k) guided        PAGE SHAPE           orientation, takeaways, Try it, Next
  (l) numbers       FEWER PAGES          nav entries, pages, narrative, groups
  (m) redirects     OLD URLS WORK        mkdocs.yml redirect_maps against the inventory

No model is involved in any of them: the same input always produces the same
verdict, which is the point. `make docs-check` runs this, so CI and a laptop run
the identical command.

This file owns the SCOPE. Both external tools are handed an explicit file list
rather than a glob, so "which files are gated" is answered in one place
(`scope()`) instead of drifting across two config formats.

Neither tool is vendored. markdownlint runs through npx, pinned by version.
Vale is the `vale` on PATH: CI installs the checksummed release binary of the
pinned version (see docs-check.yml), and a laptop may use any Vale, such as a
Homebrew one -- CI's pinned verdict is the one that counts, and the gate prints
a note when the local version differs. With no `vale` on PATH it falls back to
`go run` of the pinned version, because `make docs-check` already requires Go;
that builds Vale from source and verifies its modules against sum.golang.org on
every cold run, the network flake CI no longer depends on. A missing tool is a
hard failure, never a silent skip -- a gate that quietly passes when it could
not run is worse than no gate.

Exit code is non-zero if any check fails.
"""
from __future__ import annotations

import glob
import os
import re
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

# Reused rather than re-derived: integration docs are discovered from each
# integration.yaml (so a future integration is gated with no change here), and
# generated_paths() is already the repository's answer to "what is machine-written".
from docs_check import REPO_ROOT, generated_paths, integration_docs_dirs  # noqa: E402

# Pinned. An unpinned linter turns a green PR red on someone else's release.
MARKDOWNLINT = "markdownlint-cli2@0.18.1"
# Bumping VALE_VERSION means bumping the version AND the sha256 in docs-check.yml;
# the workflow refuses to run when the two disagree.
VALE_VERSION = "3.9.1"
VALE_MODULE = f"github.com/errata-ai/vale/v3/cmd/vale@v{VALE_VERSION}"

# Structural budgets, in PARAGRAPH words. Front matter, fenced code, tables and
# lists do not count. That exemption is the rule, not a loophole: what makes a
# long section unreadable is unbroken running text, and a table or a bulleted
# reference list is already broken up. Counting them punished pages for being
# reference pages -- the ten-bullet source list in operational-graph.md scored
# 714 "prose" words while reading as a list.
#
# These are a BUDGET, not a description of the corpus. Fitted to the existing
# distribution they would have been 3000/500, which is the shape of the writing
# rather than a limit on it -- the three longest pages had converged on 2996,
# 2995 and 2986, so the cap was documenting the habit it was meant to break.
# 1200/250 sat below the corpus and cost ~11k words to adopt. The section cap
# does the real work: padding is a restated sentence, and a restated sentence
# always lands inside one section, so 250 bites on all 533 of them rather than
# on a handful of long pages. The page cap only answers "is this secretly three
# pages?" -- 1200 prose words is roughly five to eight sections.
#
# Raising either number is a decision about the documentation, not a fix for a
# failing build. A page that cannot make 1200 is usually two pages: split it, add
# the nav entry and rewrite the inbound anchors. That is not free -- a page
# that moves needs a redirect (leg m) and every inbound anchor rewritten.
# Splitting is the escape hatch; paying that price deliberately is the point.
#
# There is deliberately no maximum-paragraphs rule. It was measured and rejected:
# the longest paragraph runs in this corpus are its SHORTEST paragraphs (11
# paragraphs totalling 218 words), so the rule would penalise exactly the writing
# it was supposed to encourage. The word budgets already catch walls of text.
MAX_PAGE_WORDS = 1200
MAX_SECTION_WORDS = 250
MAX_HEADING_DEPTH = 4

# Violations printed per leg before the tail is summarised. A gate that dumps
# hundreds of lines is a gate people stop reading.
CAP = 60

ledger: list[tuple[bool, str, str]] = []


def record(ok: bool, name: str, detail: str = "") -> None:
    ledger.append((ok, name, detail))
    print(f"[{'PASS' if ok else 'FAIL'}] {name}" + (f" -- {detail}" if detail else ""))


def scope() -> list[str]:
    """Every hand-written Markdown file the gate covers, repo-relative and sorted.

    In:  docs/ (the published site), each integration's hand-written docs, the
         root Markdown a reader meets on GitHub, and release/README.md, which
         is contributor documentation that left the site.
    Out: docs/superpowers/ (gitignored working notes, never published),
         docs/demo/ (the gitignored WASM demo build, third-party files included),
         release/units/*/CHANGELOG.md (shipped records, never rewritten), and
         anything generated -- docs/cli-reference.md and the per-integration
         generated/ trees are drift-gated by docs_check.py against their real
         sources, and prose rules would only fight the generator.
    """
    generated = {os.path.normpath(p) for p in generated_paths()}

    def is_generated(rel: str) -> bool:
        return any(rel == g or rel.startswith(g + os.sep) for g in generated)

    files = set()
    for p in glob.glob(os.path.join(REPO_ROOT, "docs", "**", "*.md"), recursive=True):
        rel = os.path.relpath(p, REPO_ROOT)
        ignored = rel.startswith(("docs" + os.sep + "superpowers" + os.sep, "docs" + os.sep + "demo" + os.sep))
        if not ignored and not is_generated(rel):
            files.add(rel)
    for d in integration_docs_dirs():
        for p in glob.glob(os.path.join(d, "*.md")):
            rel = os.path.relpath(p, REPO_ROOT)
            if not is_generated(rel) and not os.path.basename(p).startswith("_"):
                files.add(rel)
    for p in glob.glob(os.path.join(REPO_ROOT, "*.md")):
        files.add(os.path.relpath(p, REPO_ROOT))
    # Non-recursive on purpose: release/README.md is prose, the CHANGELOG.md
    # under every release/units/ entry is a shipped record and off limits.
    for p in glob.glob(os.path.join(REPO_ROOT, "release", "*.md")):
        files.add(os.path.relpath(p, REPO_ROOT))
    return sorted(files)


# --- structural budgets -----------------------------------------------------

FRONT_MATTER = re.compile(r"\A---\n.*?\n---\n", re.S)
# Captures the fence indent and length so a ```` ```` fence wrapping a ``` fence
# closes on its own marker. Applied repeatedly until stable, which drains nesting.
FENCE = re.compile(r"^(?P<i>[ \t]*)(?P<f>`{3,}|~{3,})[^\n]*\n.*?^(?P=i)(?P=f)[ \t]*$\n?", re.M | re.S)
HEADING = re.compile(r"^(#{1,6}) +(\S.*)$")
LIST_ITEM = re.compile(r"^[ \t]*(?:[-*+]|\d+[.)])[ \t]")
DEF_ITEM = re.compile(r"^:[ \t]{3}")
IMAGE_LINE = re.compile(r"^[ \t]*!\[[^\]]*\]\([^)]*\)[ \t]*$")


def prose(text: str) -> str:
    """Drop front matter, HTML comments and fenced code: what is left is prose."""
    text = FRONT_MATTER.sub("", text)
    text = re.sub(r"<!--.*?-->", "", text, flags=re.S)
    # The details markup of an interactive diagram: its text counts, its tags do not.
    text = re.sub(r"^[ \t]*</?(?:div|section)\b[^>]*>[ \t]*$", "", text, flags=re.M)
    prev = None
    while prev != text:
        prev, text = text, FENCE.sub("", text)
    return text


def sections(raw: str) -> list[tuple[str, int, int]]:
    """(heading, depth, counted prose words) per section, in page order.

    The one place that decides what counts as a word, so the budgets and the
    `--stats` numbers can never disagree. Depth 0 is the text before the first
    heading.
    """
    out: list[tuple[str, int, int]] = []
    heading, depth, words = "(before the first heading)", 0, 0
    in_list = False
    lines = prose(raw).split("\n")
    # A definition list (a term line, then `:   definition`) is structure like a list.
    terms = {i - 1 for i, ln in enumerate(lines) if DEF_ITEM.match(ln)}
    for i, line in enumerate(lines):
        # An image line is a visual, and visuals never count; its alt text is for screen readers.
        if i in terms or IMAGE_LINE.match(line):
            continue
        m = HEADING.match(line)
        if m:
            out.append((heading, depth, words))
            heading, depth, words, in_list = m.group(2)[:50], len(m.group(1)), 0, False
            continue
        if not line.strip():  # a blank line ends the list block
            in_list = False
            continue
        if LIST_ITEM.match(line) or DEF_ITEM.match(line):
            in_list = True
        # Tables and lists are structure, not running text; an item's wrapped
        # continuation lines belong to the item, so they go with it.
        if in_list or line.lstrip().startswith("|"):
            continue
        words += len(line.split())
    out.append((heading, depth, words))
    return out


def counted_words(raw: str) -> int:
    """Counted prose words of a page: what MAX_PAGE_WORDS is measured against."""
    return sum(w for _, _, w in sections(raw))


def budget_violations(rel: str, raw: str | None = None, page_cap: bool = True) -> list[str]:
    if raw is None:
        with open(os.path.join(REPO_ROOT, rel), encoding="utf-8") as fh:
            raw = fh.read()
    out: list[str] = []
    for heading, depth, words in sections(raw):
        if depth > MAX_HEADING_DEPTH:
            out.append(f"{rel}: heading '{heading}' is h{depth} (max h{MAX_HEADING_DEPTH})")
        if words > MAX_SECTION_WORDS:
            out.append(f"{rel}: section '{heading}' is {words} prose words (max {MAX_SECTION_WORDS})")
    page = counted_words(raw)
    if page_cap and page > MAX_PAGE_WORDS:
        out.append(f"{rel}: page is {page} prose words (max {MAX_PAGE_WORDS})")
    return out


# --- root Markdown cross-references -----------------------------------------

# `mkdocs build --strict` resolves every link and anchor inside docs_dir, and the
# integration hook copies integrations/*/docs into it, so both are already gated.
# The root Markdown a reader meets on GitHub is outside docs_dir and was gated by
# nothing at all. This closes that one hole; it is not a second link checker.
LINK = re.compile(r"\[[^\]]*\]\(([^)\s]+)\)")


def slugs(text: str) -> set[str]:
    """GitHub's heading anchors: lowercased, punctuation dropped, spaces to dashes."""
    return {
        re.sub(r"[^\w\- ]", "", m.group(2).lower()).strip().replace(" ", "-")
        for m in map(HEADING.match, prose(text).split("\n"))
        if m
    }


def link_violations(rel: str) -> list[str]:
    with open(os.path.join(REPO_ROOT, rel), encoding="utf-8") as fh:
        raw = fh.read()
    out: list[str] = []
    for target in LINK.findall(prose(raw)):
        if re.match(r"^(?:[a-z][a-z0-9+.-]*:|//|#\Z)", target):
            continue
        path, _, anchor = target.partition("#")
        dest = os.path.normpath(os.path.join(os.path.dirname(rel), path)) if path else rel
        if not os.path.exists(os.path.join(REPO_ROOT, dest)):
            out.append(f"{rel}: link target does not exist: {target}")
            continue
        if anchor and dest.endswith(".md"):
            with open(os.path.join(REPO_ROOT, dest), encoding="utf-8") as fh:
                if anchor.lower() not in slugs(fh.read()):
                    out.append(f"{rel}: no such heading: {target}")
    return out


def check_links(files: list[str]) -> None:
    bad = [v for rel in files if os.sep not in rel for v in link_violations(rel)]
    record(not bad, "(d) root Markdown links and anchors",
           f"{len(bad)} broken\n" + "\n".join("        " + b for b in bad) if bad else "")


def selftest() -> None:
    """Prove the counter still ignores what it claims to ignore.

    Without this the gate can fail open: a regression in `prose()` or in the
    list/table skip does not raise, it just quietly counts fewer words, and a
    budget nothing can exceed reads exactly like a corpus in good shape.
    The page below is one word of running text and a mountain of everything the
    counter is supposed to skip.
    """
    word = " zz" * (MAX_PAGE_WORDS + 50)
    page = (
        f"---\ntitle:{word}\n---\n"
        "# H1\n\n"
        f"<!-- {word} -->\n\n"
        f"````\n```\n{word}\n```\n````\n\n"
        f"| a | b |\n|---|---|\n| {word} | x |\n\n"
        f"- bullet{word}\n  continued{word}\n"
        f"1. numbered{word}\n\n"
        "counted\n"
    )
    assert budget_violations("x.md", page) == [], "counter is over-counting skipped blocks"
    assert budget_violations("x.md", page + word) != [], "counter no longer sees running text"
    long = "".join(f"## S{i}\n\n" + " zz" * 200 + "\n\n" for i in range(8))
    assert budget_violations("x.md", long) != [] and budget_violations("x.md", long, page_cap=False) == [], \
        "the page cap is not switchable for a reference page"
    assert counted_words(page) == 1, "--stats and the budgets disagree on what a word is"
    assert budget_violations("x.md", "# H1\n\n##### deep\n") == [
        "x.md: heading 'deep' is h5 (max h4)"
    ], "heading-depth check is not firing"
    # The link leg fails open the same way: a regex that matches nothing reports
    # a clean bill of health.
    assert LINK.findall("see [x](b.md#c)") == ["b.md#c"], "link regex no longer matches"
    # Two headings, not one: a slugger that only sees the last line of a page
    # reports every anchor above it as broken, or none of them as anything.
    assert slugs("# A\n\n## Hello, `World`!\n\nbody\n") == {"a", "hello-world"}, \
        "slugger drifted from GitHub"
    selftest_inventory()
    selftest_anatomy()
    selftest_visual()
    selftest_wording()
    selftest_interactive()
    selftest_internals()
    selftest_guided()
    selftest_numbers()
    selftest_redirects()


def selftest_visual() -> None:
    """The first-screen leg sees a diagram, a terminal or an image in the window and nothing past it."""
    def row(path, **kw):
        return {"path": path, "type": "guide", "done": True, **kw}

    body = "# Title\n\nWhat you get.\n\n"
    pages = {
        "mermaid.md": body + "```mermaid\nflowchart LR\n  a --> b\n```\n",
        "console.md": "---\ntitle: x\n---\n" + body + "```console\n$ pacto check\n```\n",
        "image.md": body + "![The fleet map](assets/x.png)\n",
        "landing.md": "<h1 hidden>Landing</h1>\n\n```bash\npacto version\n```\n",
        "late.md": body + "words\n" * 30 + "```mermaid\nflowchart LR\n  a --> b\n```\n",
        "yaml.md": body + "```yaml\nservice: {name: a}\n```\n",
        "plain.md": body + "No visual at all.\n",
        "install.md": body + "```bash\ncurl -fsSL https://example.com/get.sh | bash\n```\n",
        "brew.md": body + "```console\n$ brew install pacto\n```\n",
        "install-then.md": body + "```bash\ngo install x@latest\n```\n\n```console\n$ pacto version\npacto 5.0.0\n```\n",
    }
    read = pages.get
    good = [row(p) for p in ("mermaid.md", "console.md", "image.md", "landing.md", "install-then.md")]
    assert visual_violations(good, read) == [], "visual leg rejects a page with a first-screen visual"
    for p in ("late.md", "yaml.md", "plain.md", "install.md", "brew.md"):
        got = "".join(visual_violations([row(p)], read))
        assert f"{p}: no diagram" in got, f"visual leg missed {p}: {got!r}"
    quiet = [row("plain.md", visual="a lookup table"), row("plain.md", done=False),
             row("plain.md", type="reference"), row("gone.md")]
    assert visual_violations(quiet, read) == [], "visual leg judges an exempt, pending, reference or missing row"


def selftest_wording() -> None:
    """IDP is flagged in prose and nav labels; IdP, the idp profile value and code are left alone."""
    assert idp_violations("p.md", "# T\n\nSit on top of any IDP.\n") == ["p.md: says 'IDP' (write 'platform')"]
    assert idp_violations("p.md", "Two IDPs here.\n") == ["p.md: says 'IDPs' (write 'platform')"]
    clean = "Map IdP groups. Set `profile: idp`.\n\n```text\nIDP\n```\n<!-- IDP -->\nIDPX\n"
    assert idp_violations("p.md", clean) == [], "wording leg flags IdP, a value, code or a comment"
    hero = "{# any IDP #}<!-- IDP --><h1>Sit on any IDP</h1><code>IDP</code>"
    assert hero_idp_violations("h.html", hero) == ["h.html: says 'IDP' (write 'platform')"], "hero wording missed IDP"
    assert hero_idp_violations("h.html", "{# IDP #}<p>Map IdP groups.</p><code>IDP</code>") == [], \
        "hero wording flags a comment, IdP or code"
    assert "reference" in WORDING_TYPES and NARRATIVE <= WORDING_TYPES and "README.md" in WORDING_FILES \
        and "MANIFEST.md" in WORDING_FILES, "wording leg scope shrank"
    nav = [{"Guides": [{"Delivery and IDP": ["a.md"]}, {"Sit on top of any platform": "b.md"}]}, "index.md"]
    assert nav_labels(nav) == ["Guides", "Delivery and IDP", "Sit on top of any platform"], "nav walk drifted"


def selftest_inventory() -> None:
    """Each inventory rule fires on its own broken row and stays quiet on a good one."""
    def row(path, **kw):
        base = {"path": path, "type": "guide", "audience": "all", "job": "j.", "decision": "keep"}
        return {**base, **kw}

    tree = {"docs/a.md": 10, "docs/b.md": 900}
    exists, words = tree.__contains__, tree.__getitem__
    good = [row("docs/a.md", canonical_for=["x"]), row("docs/b.md")]
    assert inventory_violations(good, list(tree), exists, words) == [], "inventory leg rejects a good inventory"
    cases = {
        "no inventory row": [row("docs/a.md")],
        "does not exist": good + [row("docs/gone.md")],
        "page still exists": [row("docs/a.md", decision="merge", to="docs/b.md", done=True), row("docs/b.md")],
        "names no 'to'": [row("docs/a.md", decision="delete"), row("docs/b.md")],
        "canonical pages": [row("docs/a.md", canonical_for=["x"]), row("docs/b.md", canonical_for=["x"])],
        "max_words": [row("docs/a.md"), row("docs/b.md", max_words=600, done=True)],
        "2 rows": good + [row("docs/a.md")],
        "type": [row("docs/a.md", type="tutorial"), row("docs/b.md")],
    }
    for want, rows in cases.items():
        got = "\n".join(inventory_violations(rows, list(tree), exists, words))
        assert want in got, f"inventory leg missed {want!r}: {got!r}"
    # Not done yet: the merge row's page may still exist and be over its target.
    pending = [row("docs/a.md", decision="merge", to="docs/b.md"), row("docs/b.md", max_words=600)]
    assert inventory_violations(pending, list(tree), exists, words) == [], "inventory leg judges undone rows"


def selftest_anatomy() -> None:
    good = ("# Title\n\nOne sentence of purpose.\n\n## Step 1 of 2: a\n\nx\n\n## Step 2 of 2: b\n\n"
            "### Verify\n\ny\n\n## Next\n\nRead [the next page](n.md).\n")
    assert anatomy_violations("p.md", good) == [], "anatomy leg rejects a good page"
    cases = {
        "purpose sentence": good.replace("One sentence of purpose.\n\n", ""),
        "2 '## Next'": good + "\n## Next\n\n[z](z.md)\n",
        "holds 2 links": good.replace("[the next page](n.md).", "[a](a.md) or [b](b.md)."),
        "not the last H2": good + "\n## Extra\n\nz\n",
        "Step 2 of 2": good.replace("Step 2 of 2", "Step 2 of 3"),
        "0 '## Next'": good.replace("## Next", "## Then"),
    }
    for want, page in cases.items():
        got = "\n".join(anatomy_violations("p.md", page))
        assert want in got, f"anatomy leg missed {want!r}: {got!r}"
    hero = """<a href="{{ 'demo/' | url }}#/fleet">d</a><a href="{{ 'a/' | url }}">a</a><a href="#x">in page</a>"""
    body = "[b](b.md) [c](c.md#y) [again](c.md) [up](#top)\n"
    assert landing_violations("i.md", body, hero) == [], "landing leg rejects four targets"
    assert "5 targets" in "".join(landing_violations("i.md", body + "[e](e.md)", hero)), \
        "landing leg missed a fifth target"


# A Reference entry is one page per subject since the 2026-11-30 amendment: the
# hand-written reference pages merged into their section page, each former page
# one H2 with its old anchor. Such a page is several pages by design, so the page
# cap asks the wrong question of it; the section cap and the heading depth still
# hold, and every narrative page keeps the page cap.


def reference_paths() -> set[str]:
    if not os.path.exists(INVENTORY):
        return set()
    return {r["path"] for r in load_inventory() if r.get("type") == "reference"}


def check_budgets(files: list[str]) -> None:
    ref = reference_paths()
    bad = [v for rel in files for v in budget_violations(rel, page_cap=rel not in ref)]
    record(not bad, "(c) structural budgets (page/section words, heading depth)",
           f"{len(bad)} over budget\n" + "\n".join("        " + b for b in bad) if bad else "")


def report(label: str, bad: list[str]) -> None:
    shown = bad[:CAP] + ([f"... and {len(bad) - CAP} more"] if len(bad) > CAP else [])
    record(not bad, label, f"{len(bad)} problems\n" + "\n".join("        " + b for b in shown) if bad else "")


# --- (e) the page inventory -------------------------------------------------

# release/docs-inventory.yaml is the record of the docs cut (#494): one row per
# hand-written page under docs/ and integrations/*/docs/, plus the root records.
# This leg keeps it honest. A row only promises its end state once its phase
# has applied it (`done: true`): before that a merge row's page still exists
# and a start page may still be over its target, by design.
TYPES = {"start", "guide", "concept", "reference", "record"}
AUDIENCES = {"newcomer", "developer", "platform", "agent", "operator", "all"}
DECISIONS = {"keep", "rewrite", "merge", "move-to-reference", "delete"}
GONE = {"merge", "delete"}  # decisions whose page no longer exists once done
NEEDS_TO = GONE | {"move-to-reference"}


def in_inventory_scope(rel: str) -> bool:
    return rel.startswith("docs" + os.sep) or (rel.startswith("integrations" + os.sep) and
                                               os.sep + "docs" + os.sep in rel)


def inventory_violations(rows: list[dict], files: list[str], exists=None, words=None) -> list[str]:
    """Everything wrong with the inventory against the tree; `exists`/`words` are seams for the self-test."""
    exists = exists or (lambda p: os.path.exists(os.path.join(REPO_ROOT, p)))
    words = words or (lambda p: counted_words(open(os.path.join(REPO_ROOT, p), encoding="utf-8").read()))
    out: list[str] = []
    seen: dict[str, int] = {}
    canonical: dict[str, list[str]] = {}
    for r in rows:
        p = r.get("path", "?")
        seen[p] = seen.get(p, 0) + 1
        if r.get("type") not in TYPES:
            out.append(f"{p}: type {r.get('type')!r} is not one of {sorted(TYPES)}")
        if r.get("audience") not in AUDIENCES:
            out.append(f"{p}: audience {r.get('audience')!r} is not one of {sorted(AUDIENCES)}")
        decision = r.get("decision")
        if decision not in DECISIONS:
            out.append(f"{p}: decision {decision!r} is not one of {sorted(DECISIONS)}")
        if not str(r.get("job") or "").strip():
            out.append(f"{p}: has no job")
        if decision in NEEDS_TO and not r.get("to"):
            out.append(f"{p}: decision {decision} names no 'to' page")
        for concept in r.get("canonical_for") or []:
            canonical.setdefault(concept, []).append(p)
        done = r.get("done") is True
        if done and decision in GONE:
            if exists(p):
                out.append(f"{p}: decision {decision} is done but the page still exists")
        elif not exists(p):
            out.append(f"{p}: row names a page that does not exist")
        elif done and r.get("max_words") and words(p) > r["max_words"]:
            out.append(f"{p}: {words(p)} prose words (row max_words {r['max_words']})")
        if done and r.get("to") and not exists(r["to"].split("#")[0]):
            out.append(f"{p}: 'to' page {r['to']} does not exist")
    out += [f"{p}: {n} rows" for p, n in seen.items() if n > 1]
    out += [f"concept {c!r} has {len(ps)} canonical pages: {', '.join(ps)}"
            for c, ps in canonical.items() if len(ps) > 1]
    out += [f"{rel}: in scope but has no inventory row" for rel in files
            if in_inventory_scope(rel) and rel not in seen]
    return out


def load_inventory() -> list[dict]:
    import yaml
    with open(INVENTORY, encoding="utf-8") as fh:
        return yaml.safe_load(fh) or []


def check_inventory(files: list[str]) -> list[dict]:
    rows = load_inventory()
    report("(e) page inventory (release/docs-inventory.yaml)", inventory_violations(rows, files))
    return rows


# --- (f) page anatomy -------------------------------------------------------

# Rows with `anatomy: true` follow the one shape every start and guide page
# shares (plan Decision 5): a purpose sentence under the H1, numbered steps that
# say "Step n of m" when the page is a guided task, and exactly one `## Next`,
# last, with exactly one link. Structure only: whether the next step is the
# right one is the reader review's call, not a regex's.
STEP = re.compile(r"^Step (\d+)\b(?: of (\d+)\b)?")
NOT_A_SENTENCE = re.compile(r"^(?:#|[-*+] |\d+[.)] |\||!!!|\?\?\?|===|<|!\[|--8<--|>)")


def anatomy_violations(rel: str, raw: str) -> list[str]:
    out: list[str] = []
    lines = prose(raw).split("\n")
    h1 = next((i for i, ln in enumerate(lines) if re.match(r"^# \S", ln)), None)
    if h1 is None:
        return [f"{rel}: no H1"]
    first = next((ln.strip() for ln in lines[h1 + 1:] if ln.strip()), "")
    if not first or NOT_A_SENTENCE.match(first):
        out.append(f"{rel}: no purpose sentence directly under the H1")
    h2 = [(i, m.group(2).strip()) for i, ln in enumerate(lines)
          for m in [HEADING.match(ln)] if m and len(m.group(1)) == 2]
    out += next_violations(rel, lines, h2)
    steps = [(t, STEP.match(t)) for _, t in h2 if STEP.match(t)]
    for n, (title, m) in enumerate(steps, 1):
        if int(m.group(1)) != n or m.group(2) is None or int(m.group(2)) != len(steps):
            out.append(f"{rel}: H2 '{title}' should read 'Step {n} of {len(steps)}'")
    return out


def next_violations(rel: str, lines: list[str], h2: list[tuple[int, str]]) -> list[str]:
    """Exactly one `## Next`, the last H2, holding exactly one link."""
    nexts = [i for i, t in h2 if t == "Next"]
    if len(nexts) != 1:
        return [f"{rel}: has {len(nexts)} '## Next' sections (want exactly 1)"]
    if h2[-1][1] != "Next":
        return [f"{rel}: '## Next' is not the last H2"]
    end = next((i for i in range(nexts[0] + 1, len(lines)) if re.match(r"^#{1,2} ", lines[i])), len(lines))
    links = LINK.findall("\n".join(lines[nexts[0] + 1:end]))
    if len(links) != 1:
        return [f"{rel}: '## Next' holds {len(links)} links (want exactly 1)"]
    return []


# The landing is the one exception (`anatomy: landing`): it has no `## Next`,
# because its paths are the hero's one action and the three rung cards (See, Gate, Deliver)
# (plan Decision 2). It links exactly four targets, counted over the page body
# and the hero template it renders under; in-page anchors do not count.
HERO = os.path.join(REPO_ROOT, "overrides", "home.html")
HERO_LINK = re.compile(r"""href="\{\{ '([^']*)' \| url \}\}""")
LANDING_TARGETS = 4


def landing_violations(rel: str, raw: str, hero: str) -> list[str]:
    # Links inside box and arrow details open in a drawer: the reader's visible
    # choices are the hero and the page text, so only those count.
    visible = prose(DETAILS_BLOCK.sub("", raw))
    targets = {t.split("#")[0].removesuffix(".md").removesuffix("/")
               for t in LINK.findall(visible) + HERO_LINK.findall(hero) if not t.startswith("#")}
    if len(targets) != LANDING_TARGETS:
        return [f"{rel}: the landing links {len(targets)} targets (want {LANDING_TARGETS}: "
                f"the demo and three rung pages): {', '.join(sorted(targets))}"]
    return []


def check_anatomy(rows: list[dict]) -> None:
    bad: list[str] = []
    for r in rows:
        if not r.get("anatomy") or not os.path.exists(os.path.join(REPO_ROOT, r["path"])):
            continue
        with open(os.path.join(REPO_ROOT, r["path"]), encoding="utf-8") as fh:
            raw = fh.read()
        if r["anatomy"] == "landing":
            with open(HERO, encoding="utf-8") as fh:
                bad += landing_violations(r["path"], raw, fh.read())
        else:
            bad += anatomy_violations(r["path"], raw)
    report(f"(f) page anatomy ({sum(1 for r in rows if r.get('anatomy'))} pages opted in)", bad)


# --- (g) a visual in the first screen ---------------------------------------

# The 2026-11-28 readability amendment: every narrative page shows before it
# tells. A start, guide or concept row whose phase has applied it (`done: true`,
# the same promise the inventory leg reads) has a diagram, a short terminal
# block or an image within the first VISUAL_WINDOW lines after its H1, or its
# row says why not in `visual: <reason>`. Structure only: whether the visual is
# a good one is the reader review's call.
NARRATIVE = {"start", "guide", "concept"}
VISUAL_WINDOW = 25
VISUAL = re.compile(r"^\s*(?:(?:`{3,}|~{3,})\s*(?:mermaid|console|text|bash|sh|shell)\b|!\[|<img\b|<figure\b)")
H1_LINE = re.compile(r"^(?:# \S|<h1\b)")
# A fence whose only content is one install command shows nothing of the
# product, so it is no visual.
INSTALL_ONLY = re.compile(r"^\s*(?:\$ )?(?:curl|brew|go install|helm install|pip3?)\b")


def first_visual(lines: list[str]) -> bool:
    """True when a line opens a visual; a fence holding one install line does not count."""
    for i, ln in enumerate(lines):
        if not VISUAL.match(ln):
            continue
        fence = re.match(r"^\s*(`{3,}|~{3,})", ln)
        if not fence:
            return True
        body = []
        for inner in lines[i + 1:]:
            if inner.strip().startswith(fence.group(1)):
                break
            body.append(inner)
        body = [b for b in body if b.strip()]
        if not (len(body) == 1 and INSTALL_ONLY.match(body[0])):
            return True
    return False


def visual_violations(rows: list[dict], read) -> list[str]:
    """`read(path)` returns the page's text, or None when it does not exist (a seam for the self-test)."""
    out: list[str] = []
    for r in rows:
        if r.get("type") not in NARRATIVE or r.get("done") is not True or r.get("visual"):
            continue
        raw = read(r["path"])
        if raw is None:
            continue
        lines = FRONT_MATTER.sub("", raw).split("\n")
        h1 = next((i for i, ln in enumerate(lines) if H1_LINE.match(ln)), -1)
        if not first_visual(lines[h1 + 1:h1 + 1 + VISUAL_WINDOW]):
            out.append(f"{r['path']}: no diagram, terminal block or image in the {VISUAL_WINDOW} lines after "
                       "the H1 (add one, or say why in the row's 'visual')")
    return out


def read_page(rel: str) -> str | None:
    path = os.path.join(REPO_ROOT, rel)
    if not os.path.exists(path):
        return None
    with open(path, encoding="utf-8") as fh:
        return fh.read()


def check_visuals(rows: list[dict]) -> None:
    pending = sum(1 for r in rows if r.get("type") in NARRATIVE and r.get("done") is not True)
    report(f"(g) first-screen visual ({pending} narrative rows wait for their phase)", visual_violations(rows, read_page))


# --- (h) "platform", never "IDP" --------------------------------------------

# The 2026-11-28 wording amendment: user-facing text says "platform" where it
# meant an internal developer platform. Case-sensitive on purpose: "IdP" (an
# identity provider) and the chart value `idp` stay. Prose only, so code and
# comments are free. Checked, done or not: every narrative and reference row
# (generated reference is never a row), the root README.md and MANIFEST.md, the
# landing hero template and every nav label.
IDP = re.compile(r"\bIDPs?\b")
WORDING_TYPES = NARRATIVE | {"reference"}
WORDING_FILES = ("README.md", "MANIFEST.md")


def idp_violations(rel: str, raw: str) -> list[str]:
    text = re.sub(r"`[^`\n]*`", "", prose(raw))
    return [f"{rel}: says '{w}' (write 'platform')" for w in sorted(set(IDP.findall(text)))]


def hero_idp_violations(rel: str, html: str) -> list[str]:
    """The hero template: Jinja and HTML comments and <code> are free, the rest is copy."""
    text = re.sub(r"\{#.*?#\}|<!--.*?-->|<code\b.*?</code>", "", html, flags=re.S)
    return [f"{rel}: says '{w}' (write 'platform')" for w in sorted(set(IDP.findall(text)))]


def nav_labels(node) -> list[str]:
    """Every label in a mkdocs nav, in order; bare page paths carry none."""
    if isinstance(node, list):
        return [label for n in node for label in nav_labels(n)]
    if isinstance(node, dict):
        return [label for k, v in node.items() for label in [k] + nav_labels(v)]
    return []


def check_wording(rows: list[dict]) -> None:
    paths = [r["path"] for r in rows if r.get("type") in WORDING_TYPES] + list(WORDING_FILES)
    bad = [v for p in paths for raw in [read_page(p)] if raw is not None for v in idp_violations(p, raw)]
    with open(HERO, encoding="utf-8") as fh:
        bad += hero_idp_violations(os.path.relpath(HERO, REPO_ROOT), fh.read())
    bad += [f"mkdocs.yml nav: '{label}' says IDP (write 'platform')"
            for label in nav_labels([{n: c} for n, c in nav_tabs()]) if IDP.search(label)]
    report("(h) wording: platform, never IDP (narrative and reference pages, root records, hero, nav)", bad)


# --- (i) interactive diagrams -----------------------------------------------

# The 2026-11-29 diagram-first amendment: a narrative page leads with a diagram
# whose boxes and arrows open their details (javascripts/pacto-diagram.js). Rows
# with `interactive: true` have at least one diagram with details; every box and
# every labelled arrow of their diagrams has a details section; every section
# names a box (its Mermaid id) or an arrow (`from-to-to`) that exists.
DETAILS_BLOCK = re.compile(r'^<div class="pd-details"[^>]*>.*?^</div>[ \t]*$', re.S | re.M)
SECTION_KEY = re.compile(r'<section\b[^>]*\bdata-for="([^"]+)"')
MERMAID_FENCE = re.compile(r"^```mermaid[^\n]*\n(.*?)^```", re.S | re.M)
_OPEN, _CLOSE = r"\(\[|\[\[|\[\(|\(\(|\{\{|\(|\[|\{|>", r"\]\)|\]\]|\)\]|\)\)|\}\}|\)|\]|\}"
SHAPE = re.compile(rf'\b([A-Za-z][A-Za-z0-9]*)(?:{_OPEN})\s*(?:"[^"]*"|[^"\]\)\}}]*)\s*(?:{_CLOSE})')
EDGE = re.compile(
    r'\b([A-Za-z][A-Za-z0-9]*)\s*'
    r'(?:--\s*"([^"]*)"\s*-->|-\.\s*"([^"]*)"\s*\.->|==\s*"([^"]*)"\s*==>'
    r'|(?:-->|-\.->|==>)\s*\|([^|]*)\||-->|-\.->|==>|---)\s*([A-Za-z][A-Za-z0-9]*)\b')
SKIP_LINE = re.compile(r"^\s*(?:%%|accTitle|accDescr|subgraph\b|end\b|direction\b|classDef\b|class\b|style\b|linkStyle\b|flowchart\b|graph\b)")


def diagram_graph(code: str) -> tuple[set[str], dict[str, str]]:
    """(box ids, {"from-to-to": label}) of one Mermaid flowchart."""
    nodes: set[str] = set()
    edges: dict[str, str] = {}
    for line in code.split("\n"):
        if not line.strip() or SKIP_LINE.match(line):
            continue
        nodes.update(m.group(1) for m in SHAPE.finditer(line))
        flat = re.sub(r":::[A-Za-z][\w-]*", "", SHAPE.sub(lambda m: m.group(1), line))
        pos = 0
        while (m := EDGE.search(flat, pos)):
            a, b = m.group(1), m.group(6)
            label = next((g for g in m.groups()[1:5] if g), "")
            nodes.update((a, b))
            edges[f"{a}-to-{b}"] = label.strip()
            pos = m.start(6)
    return nodes, edges


def interactive_violations(rel: str, raw: str) -> list[str]:
    out: list[str] = []
    nodes: set[str] = set()
    edges: dict[str, str] = {}
    for code in MERMAID_FENCE.findall(raw):
        n, e = diagram_graph(code)
        nodes |= n
        edges.update(e)
    keys = SECTION_KEY.findall(raw)
    if not nodes or not keys:
        return [f"{rel}: no interactive diagram (a mermaid fence followed by a pd-details block)"]
    for k in sorted(set(keys)):
        if k not in nodes and k not in edges:
            out.append(f"{rel}: details '{k}' names no box or arrow of the page's diagrams")
    for n in sorted(nodes - set(keys)):
        out.append(f"{rel}: box '{n}' has no details")
    for k, label in sorted(edges.items()):
        if label and k not in keys:
            out.append(f"{rel}: arrow '{k}' ({label}) has no details")
    dupes = sorted({k for k in keys if keys.count(k) > 1})
    out += [f"{rel}: details '{k}' is written twice" for k in dupes]
    return out


# A diagram's accessible title and description reach the drawing as text that
# is escaped once more on the way, so `<` or `>` would show as `&lt;` to a
# screen reader. Say it in words ("at least", "below") instead.
ACC_LINE = re.compile(r"^\s*(accTitle|accDescr)\s*:(.*)$", re.M)


def acc_violations(rel: str, raw: str) -> list[str]:
    return [f"{rel}: {m.group(1)} holds '<' or '>' (write it in words)"
            for code in MERMAID_FENCE.findall(raw) for m in ACC_LINE.finditer(code)
            if re.search(r"[<>]", m.group(2))]


def selftest_interactive() -> None:
    """The diagram parser sees every shape and arrow form the site uses."""
    code = (
        'flowchart LR\n  %% caption: x\n  subgraph s["S"]\n    direction TB\n'
        '    reg[("Registry")]:::registry\n  end\n'
        '  reg -- "contracts" --> g("Graph<br><span class=\'sub\'>x</span>"):::core\n'
        '  g -->|MCP| ag(["Agents"]):::agent --> ppl{{"Gate"}}:::gate\n  g --> st[["dev"]]:::stage\n'
    )
    nodes, edges = diagram_graph(code)
    assert nodes == {"reg", "g", "ag", "ppl", "st"}, nodes
    assert edges == {"reg-to-g": "contracts", "g-to-ag": "MCP", "ag-to-ppl": "", "g-to-st": ""}, edges
    sec = lambda k: f'<section data-for="{k}" markdown>\n## T\n\nText.\n</section>\n'
    good = ("# T\n\nValue.\n\n```mermaid\n" + code + "```\n\n<div class=\"pd-details\" markdown>\n"
            + "".join(sec(k) for k in ["reg", "g", "ag", "ppl", "st", "reg-to-g", "g-to-ag"]) + "</div>\n")
    assert interactive_violations("p.md", good) == [], interactive_violations("p.md", good)
    bad = good.replace(sec("st"), sec("nope")).replace(sec("g-to-ag"), "")
    got = interactive_violations("p.md", bad)
    for want in ["details 'nope' names no box", "box 'st' has no details", "arrow 'g-to-ag' (MCP) has no details"]:
        assert any(want in g for g in got), f"interactive leg missed {want!r}: {got!r}"
    assert "no interactive diagram" in interactive_violations("p.md", "# T\n\ntext\n")[0]
    assert acc_violations("p.md", "```mermaid\nflowchart LR\n  accDescr: ranges >=2.0.0\n```\n"), "acc leg missed '>'"
    assert acc_violations("p.md", "```mermaid\nflowchart LR\n  accDescr: ranges of 2.x\n  a -- \">=2\" --> b\n```\n") == []
    rows = [{"path": "a.md", "type": "guide", "decision": "rewrite"},
            {"path": "b.md", "type": "concept", "decision": "keep", "interactive": True},
            {"path": "c.md", "type": "guide", "decision": "merge"},
            {"path": "d.md", "type": "reference", "decision": "keep"}]
    assert [v.split(":")[0] for v in missing_interactive(rows)] == ["a.md"], missing_interactive(rows)
    assert counted_words(good) == 1 + 7, "details tags are counted as prose words"
    assert counted_words("# H\n\nIn the CLI\n:   `pacto x`\n\n![a b c](i.png)\n\nword\n") == 1, \
        "a definition list or an image line is counted as prose"
    hero = '<a href="{{ \'demo/\' | url }}">'
    landing = ("# T\n\n[a](a.md) [b](b.md) [c](c.md)\n\n<div class=\"pd-details\" markdown>\n"
               '<section data-for="x" markdown>\n[d](d.md)\n</section>\n</div>\n')
    assert landing_violations("i.md", landing, hero) == [], "landing leg counts links inside drawers"


# A narrative row that is merged, moved or deleted leaves the narrative, so its
# target page carries the diagram; every other start, guide and concept row is
# diagram-first.
LEAVING = {"merge", "move-to-reference", "delete"}


def missing_interactive(rows: list[dict]) -> list[str]:
    return [f"{r['path']}: narrative row is not diagram-first (set interactive: true once it is)"
            for r in rows if r.get("type") in NARRATIVE and r.get("decision") not in LEAVING
            and r.get("interactive") is not True]


def check_interactive(rows: list[dict], files: list[str]) -> None:
    bad: list[str] = missing_interactive(rows)
    for rel in files:
        with open(os.path.join(REPO_ROOT, rel), encoding="utf-8") as fh:
            bad += acc_violations(rel, fh.read())
    for r in rows:
        if r.get("interactive") is not True:
            continue
        raw = read_page(r["path"])
        if raw is not None:
            bad += interactive_violations(r["path"], raw)
    done = sum(1 for r in rows if r.get("interactive") is True)
    report(f"(i) interactive diagrams ({done} narrative rows diagram-first)", bad)


# --- (j) no implementation details -------------------------------------------

# The 2026-11-29 amendment: narrative pages and their drawers say what a reader
# can do and get, never how Pacto is built. Checked on diagram-first rows
# (`interactive: true`), so it grows with the restructure. Prose and inline code
# (fenced code is free): no `pkg/` or `internal/` source paths, no Go qualified
# names such as `validation.Evaluate`, and no CamelCase or call-style name named
# as a function, type, struct, method or interface, in either order ("the
# `Query` type", "a pure function, `Evaluate`"). User-facing names that look
# like code go in INTERNALS_ALLOW.
INTERNALS = re.compile(
    r"(?<![\w/.-])(?:pkg|internal)/[a-z]"
    r"|\b(?:validation|evidence|contract|fleet|finding|impact)\.[A-Z]\w+"
    r"|\b[A-Z][a-z0-9]+[A-Z]\w*(?:\([^)]*\))?`?\s+(?:function|type|struct|method|interface)\b"
    r"|\b(?:function|method|struct)\s+`?[A-Z][A-Za-z0-9]+\("
    r"|\b(?:function|type|struct|method|interface),?\s+`[A-Z][A-Za-z0-9]*`")
INTERNALS_ALLOW: set[str] = set()


def internals_violations(rel: str, raw: str) -> list[str]:
    return [f"{rel}: '{m.group(0)}' is an implementation detail (say what the reader does and gets)"
            for m in INTERNALS.finditer(prose(raw)) if m.group(0).split()[0].strip("`") not in INTERNALS_ALLOW]


def selftest_internals() -> None:
    assert internals_violations("p.md", "Run `pacto fleet search`; the `Compliant` state.\n```go\nvalidation.Evaluate(c)\n```\n") == []
    assert internals_violations("p.md", "The finding type `HEALTH_FAILING` and the workload type `service`.\n") == []
    for bad in ["It lives in `pkg/fleet`.", "The QueryResult type holds it.", "Call `validation.Evaluate`.",
                "The pure function `Evaluate(contract, evidence)` decides.",
                "In code that comparison is a pure function, `Evaluate`.", "The type `QueryResult` holds it."]:
        assert internals_violations("p.md", bad + "\n"), f"internals leg missed: {bad}"


def check_internals(rows: list[dict]) -> None:
    bad = [v for r in rows if r.get("interactive") is True
           for raw in [read_page(r["path"])] if raw is not None for v in internals_violations(r["path"], raw)]
    report("(j) no implementation details on diagram-first pages", bad)


# --- (k) guided pages ---------------------------------------------------------

# The 2026-11-29 middle-ground amendment: a diagram-first page reads as a short
# guided page, never a gallery of loose diagrams. Outside the drawers, on every
# `interactive: true` row: the value sentence and a short orientation paragraph
# come before the first diagram; each diagram is introduced by a sentence right
# above it and followed by three to five short takeaways (a list, after the
# diagram or after its details); two diagrams never sit back to back without a
# line saying how they relate; a `## Try it` section shows it working; and one
# `## Next` closes the page. The landing (`anatomy: landing`) keeps only the
# diagram rules: its hero carries the value, the action and the paths.
TAKEAWAYS = (3, 5)
TAKEAWAY_WORDS = 30
TOP_ITEM = re.compile(r"^(?:[-*+]|\d+[.)])[ \t]")


def page_blocks(raw: str) -> list[tuple[str, str]]:
    """(kind, text) per block of what the reader sees around the drawers.

    Kinds: mermaid, fence, details, heading, list, para, other (tables, images,
    admonitions, HTML).
    """
    text = re.sub(r"<!--.*?-->", "", FRONT_MATTER.sub("", raw), flags=re.S)
    text = DETAILS_BLOCK.sub("\n<pd-details>\n", text)
    out: list[tuple[str, str]] = []
    buf: list[str] = []

    def flush() -> None:
        if not buf:
            return
        block, first = "\n".join(buf), buf[0].lstrip()
        buf.clear()
        if first == "<pd-details>":
            kind = "details"
        elif TOP_ITEM.match(first):
            kind = "list"
        elif NOT_A_SENTENCE.match(first) or IMAGE_LINE.match(first):
            kind = "other"
        else:
            kind = "para"
        out.append((kind, block))

    lines = text.split("\n")
    i = 0
    while i < len(lines):
        ln = lines[i]
        fence = re.match(r"^[ \t]*(`{3,}|~{3,})(\w*)", ln)
        if fence:
            flush()
            j = i + 1
            while j < len(lines) and not lines[j].strip().startswith(fence.group(1)):
                j += 1
            out.append(("mermaid" if fence.group(2) == "mermaid" else "fence", "\n".join(lines[i:j + 1])))
            i = j + 1
            continue
        if HEADING.match(ln):
            flush()
            out.append(("heading", ln))
        elif not ln.strip():
            flush()
        else:
            buf.append(ln)
        i += 1
    flush()
    return out


def guided_violations(rel: str, raw: str, landing: bool = False) -> list[str]:
    out: list[str] = []
    blocks = page_blocks(raw)
    diagrams = [i for i, (k, _) in enumerate(blocks) if k == "mermaid"]
    after_prev = 0  # where the previous diagram's takeaways end
    for n, i in enumerate(diagrams, 1):
        between = [k for k, _ in blocks[after_prev:i]]
        if n > 1 and "para" not in between:
            out.append(f"{rel}: diagram {n} follows diagram {n - 1} with no bridge (one line on how they relate)")
        elif not i or blocks[i - 1][0] != "para":
            out.append(f"{rel}: diagram {n} has no introducing sentence right above it")
        # The takeaways sit right under the diagram, or under its details.
        j = i + 2 if i + 1 < len(blocks) and blocks[i + 1][0] == "details" else i + 1
        is_list = j < len(blocks) and blocks[j][0] == "list"
        items = [ln for ln in blocks[j][1].split("\n") if TOP_ITEM.match(ln)] if is_list else []
        if not TAKEAWAYS[0] <= len(items) <= TAKEAWAYS[1]:
            out.append(f"{rel}: diagram {n} is followed by {len(items)} takeaways "
                       f"(want {TAKEAWAYS[0]} to {TAKEAWAYS[1]} in a list under it)")
        else:
            out += [f"{rel}: diagram {n} takeaway '{it[:40]}...' is over {TAKEAWAY_WORDS} words"
                    for it in re.split(r"\n(?=\S)", blocks[j][1]) if len(it.split()) > TAKEAWAY_WORDS + 1]
        after_prev = j + 1 if items else i + 1
    if landing:
        return out
    if diagrams:
        paras = sum(1 for k, _ in blocks[:diagrams[0]] if k == "para")
        if paras < 3:
            out.append(f"{rel}: before the first diagram, want the value sentence, an orientation "
                       f"paragraph and the introducing sentence ({paras} paragraphs)")
    heads = [(i, t) for i, (k, t) in enumerate(blocks) if k == "heading"]
    tries = [i for i, t in heads if t.strip() == "## Try it"]
    if len(tries) != 1:
        out.append(f"{rel}: has {len(tries)} '## Try it' sections (want exactly 1)")
    elif not any(k in ("fence", "para", "list") for k, _ in blocks[tries[0] + 1:tries[0] + 3]):
        out.append(f"{rel}: '## Try it' shows no command or click")
    visible = [t for k, t in blocks if k not in ("details", "fence", "mermaid") for t in t.split("\n")]
    h2 = [(i, m.group(2).strip()) for i, ln in enumerate(visible)
          for m in [HEADING.match(ln)] if m and len(m.group(1)) == 2]
    out += next_violations(rel, visible, h2)
    return out


def selftest_guided() -> None:
    """The guided-page leg sees each part of the shape, and nothing inside a drawer."""
    fence = "```mermaid\nflowchart LR\n  a(\"A\") --> b(\"B\")\n```\n\n"
    details = '<div class="pd-details" markdown>\n<section data-for="a" markdown>\n## A\n\nx\n</section>\n</div>\n\n'
    take = "- You get one.\n- You get two.\n- You get three.\n\n"
    good = ("# T\n\nValue.\n\nOrientation one. Orientation two.\n\nThe diagram shows it.\n\n"
            + fence + take + details + "The second diagram zooms in.\n\n" + fence + details + take
            + "## Try it\n\n```bash\npacto x\n```\n\n## Next\n\n[Go on](next.md)\n")
    assert guided_violations("p.md", good) == [], guided_violations("p.md", good)
    cases = {
        "no bridge": good.replace("The second diagram zooms in.\n\n", ""),
        "diagram 1 has no introducing": good.replace("The diagram shows it.\n\n", "## H\n\n"),
        "0 takeaways": good.replace(fence + take, fence, 1),
        "2 takeaways": good.replace(take, "- One.\n- Two.\n\n", 1),
        "over 30 words": good.replace("- You get one.", "- " + "w " * 40, 1),
        "orientation": good.replace("Orientation one. Orientation two.\n\n", ""),
        "0 '## Try it'": good.replace("## Try it", "## Run"),
        "0 '## Next'": good.replace("## Next", "## Later"),
        "holds 2 links": good.replace("[Go on](next.md)", "[Go on](next.md) or [back](b.md)"),
    }
    for want, page in cases.items():
        got = guided_violations("p.md", page)
        assert any(want in g for g in got), f"guided leg missed {want!r}: {got!r}"
    landing = "# T\n\nIntro.\n\n" + fence + take + details
    assert guided_violations("i.md", landing, landing=True) == [], "guided leg asks the landing for a Try it"


def check_guided(rows: list[dict]) -> None:
    bad = [v for r in rows if r.get("interactive") is True
           for raw in [read_page(r["path"])] if raw is not None
           for v in guided_violations(r["path"], raw, landing=r.get("anatomy") == "landing")]
    report("(k) guided pages (orientation, introduced diagrams, takeaways, bridge, Try it, Next)", bad)


# --- (l) the numbers of the cut ---------------------------------------------

# The 2026-11-30 amendment: far fewer pages, organised by reader job. The nav
# has at most NAV_MAX entries (pages a reader can click, counted over every
# tab), no group holds more than GROUP_MAX, Changelog is no longer a tab, and
# at most NARRATIVE_MAX start, guide and concept pages exist. The page total
# (PAGES_MAX hand-written pages in scope) and the nav total bind once the
# reference is consolidated (REFERENCE_CONSOLIDATED, set by phase P5k).
NAV_MAX, GROUP_MAX, NARRATIVE_MAX, PAGES_MAX = 30, 8, 18, 45
REFERENCE_CONSOLIDATED = True


def group_sizes(name: str, node) -> list[tuple[str, int]]:
    """(label, entries) for every list in a nav subtree: a tab and each group in it."""
    out: list[tuple[str, int]] = []
    if isinstance(node, list):
        out.append((name, len(node)))
        for n in node:
            if isinstance(n, dict):
                for k, v in n.items():
                    out += group_sizes(k, v)
    return out


def numbers_violations(tabs: list[tuple[str, list]], rows: list[dict], files: list[str],
                       consolidated: bool, exists=None) -> list[str]:
    exists = exists or (lambda p: os.path.exists(os.path.join(REPO_ROOT, p)))
    out: list[str] = []
    if any(name == "Changelog" for name, _ in tabs):
        out.append("nav: Changelog is a tab (it belongs under Reference)")
    for name, children in tabs:
        if name == "Reference" and not consolidated:
            continue
        for label, n in group_sizes(name, children):
            if n > GROUP_MAX:
                out.append(f"nav: '{label}' has {n} entries (max {GROUP_MAX})")
    narrative = [r["path"] for r in rows if r.get("type") in NARRATIVE and exists(r["path"])]
    if len(narrative) > NARRATIVE_MAX:
        out.append(f"{len(narrative)} narrative pages (start, guide, concept; max {NARRATIVE_MAX})")
    if consolidated:
        entries = sum(leaves(c) for _, c in tabs)
        if entries > NAV_MAX:
            out.append(f"nav: {entries} entries (max {NAV_MAX})")
        if len(files) > PAGES_MAX:
            out.append(f"{len(files)} hand-written pages in scope (max {PAGES_MAX})")
    return out


def selftest_numbers() -> None:
    tabs = [("Home", ["index.md"]), ("Use", [{"Jobs": [f"j{i}.md" for i in range(8)]}]),
            ("Reference", [{"Big": [f"r{i}.md" for i in range(9)]}])]
    rows = [{"path": f"n{i}.md", "type": "guide"} for i in range(18)]
    yes = lambda p: True
    assert numbers_violations(tabs, rows, ["a.md"], False, yes) == [], "numbers leg rejects a good nav"
    got = numbers_violations(tabs + [("Changelog", ["c.md"])], rows + [{"path": "x.md", "type": "concept"}],
                             [f"f{i}.md" for i in range(46)], True, yes)
    for want in ["Changelog is a tab", "'Big' has 9 entries", "19 narrative pages", "hand-written pages"]:
        assert any(want in g for g in got), f"numbers leg missed {want!r}: {got!r}"
    many = [("Use", [f"p{i}.md" for i in range(8)]), ("More", [f"q{i}.md" for i in range(8)]),
            ("Most", [f"s{i}.md" for i in range(8)]), ("Last", [f"t{i}.md" for i in range(7)])]
    assert any("31 entries" in g for g in numbers_violations(many, [], [], True, yes)), "numbers leg missed the nav total"


def check_numbers(rows: list[dict], files: list[str]) -> None:
    report(f"(l) numbers (nav, groups, narrative{', pages' if REFERENCE_CONSOLIDATED else ''})",
           numbers_violations(nav_tabs(), rows, files, REFERENCE_CONSOLIDATED))


# --- (m) redirects ------------------------------------------------------------

# Every page the cut removed keeps its URL alive through mkdocs-redirects. One
# map, `redirect_maps` in mkdocs.yml, cross-checked here: every done merge or
# delete row has a redirect from its page to its `to` (anchor included), every
# redirect lands on a page that exists, and no redirect lands on another
# redirect (a chain). Site paths: docs/x.md is x.md and
# integrations/<id>/docs/x.md is integrations/<id>/x.md.


def site_path(rel: str) -> str:
    m = re.match(r"integrations/([^/]+)/docs/(.*)", rel)
    if m:
        return f"integrations/{m.group(1)}/{m.group(2)}"
    return rel[len("docs/"):] if rel.startswith("docs/") else rel


def redirect_map() -> dict[str, str]:
    import yaml

    class Loader(yaml.SafeLoader):
        pass

    Loader.add_multi_constructor("tag:yaml.org,2002:python/", lambda *_: None)
    with open(os.path.join(REPO_ROOT, "mkdocs.yml"), encoding="utf-8") as fh:
        plugins = yaml.load(fh, Loader=Loader).get("plugins") or []
    for p in plugins:
        if isinstance(p, dict) and "redirects" in p:
            return dict((p["redirects"] or {}).get("redirect_maps") or {})
    return {}


def redirect_violations(rows: list[dict], redirects: dict[str, str], site_exists) -> list[str]:
    out: list[str] = []
    for r in rows:
        if r.get("decision") in GONE and r.get("done") is True and r.get("to"):
            src, want = site_path(r["path"]), site_path(r["to"])
            if redirects.get(src) != want:
                out.append(f"{r['path']}: merged or deleted, but redirect_maps sends {src} to "
                           f"{redirects.get(src)!r} (want {want!r})")
    for src, dst in sorted(redirects.items()):
        page = dst.split("#")[0]
        if page in redirects:
            out.append(f"redirect {src} -> {dst} lands on another redirect ({page} -> {redirects[page]})")
        elif not site_exists(page):
            out.append(f"redirect {src} -> {dst}: {page} does not exist")
        if site_exists(src):
            out.append(f"redirect {src} -> {dst}: {src} still exists, so the redirect hides a page")
    return out


def selftest_redirects() -> None:
    assert site_path("integrations/kubernetes/docs/a.md") == "integrations/kubernetes/a.md"
    assert site_path("docs/x/y.md") == "x/y.md"
    rows = [{"path": "docs/old.md", "decision": "merge", "to": "docs/new.md#old", "done": True},
            {"path": "docs/pending.md", "decision": "merge", "to": "docs/new.md"}]
    site = {"new.md", "other.md"}.__contains__
    good = {"old.md": "new.md#old", "gone.md": "other.md"}
    assert redirect_violations(rows, good, site) == [], redirect_violations(rows, good, site)
    cases = {
        "want 'new.md#old'": {"gone.md": "other.md"},
        "lands on another redirect": {**good, "older.md": "old.md"},
        "missing.md does not exist": {**good, "x.md": "missing.md"},
        "still exists": {**good, "other.md": "new.md"},
    }
    for want, red in cases.items():
        got = "\n".join(redirect_violations(rows, red, site))
        assert want in got, f"redirect leg missed {want!r}: {got!r}"


def site_page_exists(page: str) -> bool:
    m = re.match(r"integrations/([^/]+)/(.*)", page)
    rel = f"integrations/{m.group(1)}/docs/{m.group(2)}" if m else f"docs/{page}"
    if os.path.exists(os.path.join(REPO_ROOT, rel)):
        return True
    # Pages the build assembles (changelog.md) or generates count as pages too.
    gen = [os.path.normpath(g) for g in generated_paths()]
    m2 = re.match(r"integrations/([^/]+)/(.*)", page)
    if m2 and os.path.exists(os.path.join(REPO_ROOT, "integrations", m2.group(1), "docs", "generated", m2.group(2))):
        return True
    return page == "changelog.md" or os.path.normpath(rel) in gen


def check_redirects(rows: list[dict]) -> None:
    red = redirect_map()
    report(f"(m) redirects ({len(red)} old URLs kept)", redirect_violations(rows, red, site_page_exists))


# --- external linters -------------------------------------------------------

def vale_cmd() -> list[str]:
    """The `vale` on PATH, else `go run` of the pinned version."""
    try:
        out = subprocess.run(["vale", "--version"], capture_output=True, text=True).stdout
    except FileNotFoundError:
        return ["go", "run", VALE_MODULE]
    if out.split()[-1:] != [VALE_VERSION]:
        print(f"docs-lint: note: {out.strip() or 'vale'} is not the pinned {VALE_VERSION}; "
              "CI runs the pinned version\n")
    return ["vale"]


def gate(label: str, cmd: list[str], files: list[str]) -> None:
    try:
        proc = subprocess.run(cmd + files, cwd=REPO_ROOT, capture_output=True, text=True)
    except FileNotFoundError:
        record(False, label, f"{cmd[0]} not found -- it is required, not optional")
        return
    output = (proc.stdout + proc.stderr).strip()
    if proc.returncode == 0:
        record(True, label)
        return
    # Keep the tool's own file:line:rule lines; drop its banner and summary noise.
    lines = [ln.strip() for ln in output.split("\n") if re.match(r"^[\w./-]+[:(]\d+", ln.strip())]
    lines = lines or output.split("\n")
    shown = lines[:CAP]
    detail = f"{len(lines)} violations\n" + "\n".join("        " + ln for ln in shown)
    if len(lines) > CAP:
        detail += f"\n        ... and {len(lines) - CAP} more (rerun `{cmd[0]}` directly for the full list)"
    record(False, label, detail)


# --- before and after numbers (`--stats`) -----------------------------------

INVENTORY = os.path.join(REPO_ROOT, "release", "docs-inventory.yaml")


def nav_tabs() -> list[tuple[str, list]]:
    """(tab, children) from mkdocs.yml's nav; the python tags elsewhere are ignored."""
    import yaml

    class Loader(yaml.SafeLoader):
        pass

    Loader.add_multi_constructor("tag:yaml.org,2002:python/", lambda *_: None)
    with open(os.path.join(REPO_ROOT, "mkdocs.yml"), encoding="utf-8") as fh:
        nav = yaml.load(fh, Loader=Loader)["nav"]
    tabs = []
    for entry in nav:
        name, value = next(iter(entry.items())) if isinstance(entry, dict) else (entry, entry)
        tabs.append((name, value if isinstance(value, list) else [value]))
    return tabs


def leaves(node) -> int:
    if isinstance(node, list):
        return sum(leaves(n) for n in node)
    if isinstance(node, dict):
        return sum(leaves(v) for v in node.values())
    return 1


def stats(files: list[str]) -> None:
    """Pages and counted prose words per inventory type, raw words and the nav shape.

    Same counter as the budgets (`counted_words`), so the before and after
    numbers of the cut and the budget verdict come from one definition.
    """
    types: dict[str, str] = {}
    if os.path.exists(INVENTORY):
        import yaml
        with open(INVENTORY, encoding="utf-8") as fh:
            types = {r["path"]: r["type"] for r in yaml.safe_load(fh) or []}
    per: dict[str, list[int]] = {}
    total = [0, 0, 0]
    for rel in files:
        with open(os.path.join(REPO_ROOT, rel), encoding="utf-8") as fh:
            raw = fh.read()
        n, r = counted_words(raw), len(raw.split())
        total = [total[0] + 1, total[1] + n, total[2] + r]
        if types:
            row = per.setdefault(types.get(rel, "(no row)"), [0, 0, 0])
            row[:] = [row[0] + 1, row[1] + n, row[2] + r]
    print(f"{'type':<12}{'pages':>7}{'prose':>9}{'raw':>9}")
    for t in sorted(per):
        print(f"{t:<12}{per[t][0]:>7}{per[t][1]:>9}{per[t][2]:>9}")
    narrative = [sum(per.get(t, [0, 0, 0])[i] for t in ("start", "guide", "concept")) for i in range(3)]
    if types:  # Decision 12's target: the narrative halves
        print(f"{'narrative':<12}{narrative[0]:>7}{narrative[1]:>9}{narrative[2]:>9}")
    print(f"{'total':<12}{total[0]:>7}{total[1]:>9}{total[2]:>9}")
    tabs = nav_tabs()
    print(f"\nnav tabs: {len(tabs)}")
    for name, children in tabs:
        groups = [(k, leaves(v)) for c in children if isinstance(c, dict)
                  for k, v in c.items() if isinstance(v, list)]
        largest = max(groups, key=lambda g: g[1]) if groups else ("-", 0)
        print(f"  {name}: {len(children)} entries, {leaves(children)} pages, "
              f"largest group {largest[0]!r} ({largest[1]} pages)")


def main() -> int:
    selftest()
    files = scope()
    if "--stats" in sys.argv[1:]:
        stats(files)
        return 0
    print(f"docs-lint: {len(files)} hand-written Markdown files in scope\n")

    gate("(a) markdownlint (Markdown syntax)",
         ["npx", "--yes", MARKDOWNLINT], files)
    # No --no-exit: that flag makes Vale exit 0 even when it has alerts, which
    # would turn this leg into a gate that cannot fail. MinAlertLevel is set in
    # .vale.ini, so the threshold lives with the rules.
    gate("(b) Vale (prose: marketing, filler, claims, absolutes, retired names, serial comma, negatives, terminology)",
         vale_cmd() + ["--output=line"], files)
    check_budgets(files)
    check_links(files)
    rows = check_inventory(files)
    check_anatomy(rows)
    check_visuals(rows)
    check_wording(rows)
    check_interactive(rows, files)
    check_internals(rows)
    check_guided(rows)
    check_numbers(rows, files)
    check_redirects(rows)

    failed = [n for ok, n, _ in ledger if not ok]
    print("\n" + "=" * 60)
    print(f"docs-lint: {len(ledger) - len(failed)}/{len(ledger)} checks passed")
    if failed:
        print("FAILED: " + "; ".join(failed))
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
