"""MkDocs hook: build-time assembly for the monorepo docs site.

Done at build time so a plain `mkdocs build --strict`, `mkdocs serve` and
`mike deploy` all work with no extra step and no files copied into the tracked
tree. Two things are assembled:

1. First-party integration docs. Discovery is manifest-driven: every
   `integrations/*/integration.yaml` with a `documentation.source` contributes
   its Markdown pages under the site path `integrations/<id>/<page>.md`. A future
   integration is picked up automatically -- the only root change needed is
   adding its pages to the nav in mkdocs.yml.
   - Authored pages (top of the integration's docs dir) get a correct GitHub edit
     link pointing back to their real source path.
   - Generated pages (the `generated/` subdir) are injected without an edit link --
     they must be regenerated, never hand-edited.
   - Files whose basename starts with `_` are snippet fragments (included via
     pymdownx.snippets), not standalone pages, so they are skipped.

2. The `changelog.md` page, assembled from the Changesets-generated
   `release/units/*/CHANGELOG.md` files (one section per release unit, core
   first). It is injected as virtual content -- nothing is written to the tree --
   so there is no drift and it always reflects the current release history. Before
   the first release it shows a placeholder.
"""
from __future__ import annotations

import glob
import json
import os
import re
from collections import namedtuple

import yaml
from mkdocs.plugins import event_priority
from mkdocs.structure.files import File


def _repo_root(config) -> str:
    return os.path.dirname(os.path.abspath(config["config_file_path"]))


def _integration_docs(config):
    """Yield (integration_id, docs_dir_abs) for each discovered integration."""
    root = _repo_root(config)
    for manifest_path in sorted(glob.glob(os.path.join(root, "integrations", "*", "integration.yaml"))):
        with open(manifest_path, encoding="utf-8") as fh:
            manifest = yaml.safe_load(fh)
        if not manifest:
            continue
        integ_id = manifest.get("id") or os.path.basename(os.path.dirname(manifest_path))
        source = (manifest.get("documentation") or {}).get("source")
        if not source:
            continue
        docs_dir = os.path.join(root, source)
        if os.path.isdir(docs_dir):
            yield integ_id, docs_dir


def _pages(docs_dir: str):
    """Yield (abs_path, basename, is_generated) for each injectable Markdown page."""
    for path in sorted(glob.glob(os.path.join(docs_dir, "*.md"))):
        base = os.path.basename(path)
        if not base.startswith("_"):
            yield path, base, False
    for path in sorted(glob.glob(os.path.join(docs_dir, "generated", "*.md"))):
        base = os.path.basename(path)
        if not base.startswith("_"):
            yield path, base, True


_FENCE = re.compile(r"^\s*(```|~~~)")
_HEADING = re.compile(r"^#{1,6}\s")

# Versions whose Changesets entry exists -- the version bump succeeded -- but whose
# publishing transaction was abandoned, so the version was never released. The
# Changesets files are the historical record and must not be rewritten to hide them,
# so the assembled page says it instead. Keep in step with the post-mortems on
# docs/maintainers/releases-abandoned.md, which docs-check (o) enforces in both
# directions.
#
# One record per version, not one shared paragraph. They did not fail the same way:
# 3.2.0 and 5.2.0 are tagged and resolve through the module proxy, while 5.2.2 was
# never tagged at all, so prose saying "their tags resolve" and "neither has a GitHub
# Release" is wrong for the third and cannot stretch to a fourth. Each record carries
# its own supersedor and its own post-mortem anchor, because they are two transactions.
_Ghost = namedtuple("_Ghost", "version superseded_by what_happened anchor")

_PROXY_ONLY = (
    "tagged and resolvable through the Go module proxy, but never given a GitHub "
    "Release"
)
_ANCHOR_320_520 = "abandoned-transaction-522e9507410f16fc-320-520"

_UNRELEASED = (
    _Ghost("3.2.0", "3.2.1", _PROXY_ONLY, _ANCHOR_320_520),
    _Ghost("5.2.0", "5.2.1", _PROXY_ONLY, _ANCHOR_320_520),
    _Ghost(
        "5.2.2",
        "5.2.3",
        "never published at all — no module tag, no operator image, no chart — "
        "because every publisher skipped while the run still reported success",
        "abandoned-transaction-3bf445d36fd2c3fc-522",
    ),
)

_UNRELEASED_VERSIONS = tuple(g.version for g in _UNRELEASED)

_UNRELEASED_NOTE = (
    '!!! warning "Some versions have release notes below, but were never released"\n\n'
    "    A version bump can succeed and its publishing transaction still be abandoned "
    "part-way through. `pacto update` and the installer script's `--version` both "
    "resolve releases through the GitHub API, so none of the versions below is "
    "installable by either route. Use the superseding version instead: it contains "
    "everything listed under the version it replaces.\n\n"
    + "".join(
        "    - **{g.version}** — {g.what_happened}. Superseded by **{g.superseded_by}** "
        "([post-mortem](maintainers/releases-abandoned.md#{g.anchor})).\n".format(g=g)
        for g in _UNRELEASED
    )
)

_CHANGELOG_INTRO = (
    "Version history for every Pacto release unit, generated from "
    "[Changesets](https://github.com/changesets/changesets). The core group "
    "(engine, CLI and dashboard) and the Kubernetes integration are versioned "
    "independently, so each release unit has its own section below.\n\n"
    "This site is published only by a release. A merge to `main` validates the "
    "documentation but does not deploy it."
    "\n\n" + _UNRELEASED_NOTE
)


def _demote_headings(md: str) -> str:
    """Add one level to every ATX heading outside fenced code blocks, so an
    included document nests cleanly under the page's own H1."""
    out, in_fence = [], False
    for line in md.splitlines():
        if _FENCE.match(line):
            in_fence = not in_fence
        elif not in_fence and _HEADING.match(line):
            line = "#" + line
        out.append(line)
    return "\n".join(out)


def _follow_redirects(text: str, config) -> str:
    """Point links at pages the docs cut moved to where they live now.

    A CHANGELOG.md is a shipped record and is never rewritten, but the page
    assembled from it links into today's site, where an old path only exists as
    a redirect (mkdocs.yml `redirect_maps`). The link goes to the redirect's
    target, so the strict build resolves it.
    """
    plugin = config["plugins"].get("redirects")
    maps = dict(plugin.config.get("redirect_maps") or {}) if plugin else {}

    def repl(m):
        # The redirect's own target, anchor included: an old anchor may not exist there.
        return m.group(1) + maps.get(m.group(2), m.group(2) + (m.group(3) or ""))

    return re.sub(r"(\]\()([\w./-]+\.md)(#[\w-]*)?(?=\))", repl, text)


def _changelog_markdown(config) -> str:
    """Assemble the Changelog page from every release unit's CHANGELOG.md."""
    root = _repo_root(config)
    unit_dirs = glob.glob(os.path.join(root, "release", "units", "*"))
    # core first, then the rest alphabetically by directory name.
    unit_dirs.sort(key=lambda d: (os.path.basename(d) != "pacto-core", os.path.basename(d)))

    sections = []
    for unit_dir in unit_dirs:
        changelog = os.path.join(unit_dir, "CHANGELOG.md")
        if not os.path.isfile(changelog):
            continue
        display = os.path.basename(unit_dir)
        pkg = os.path.join(unit_dir, "package.json")
        if os.path.isfile(pkg):
            with open(pkg, encoding="utf-8") as fh:
                display = json.load(fh).get("name", display)
        with open(changelog, encoding="utf-8") as fh:
            lines = fh.read().strip().splitlines()
        # Drop the Changesets top-level "# <package>" H1; we add our own heading.
        if lines and lines[0].startswith("# "):
            lines = lines[1:]
        body = _follow_redirects(_demote_headings("\n".join(lines).strip()), config)
        sections.append(f"## {display}\n\n{body}".rstrip())

    if not sections:
        return (
            f"# Changelog\n\n{_CHANGELOG_INTRO}\n\n"
            "No release has been published yet. The per-unit history appears here "
            "after the first `npm run release:version`.\n"
        )
    return f"# Changelog\n\n{_CHANGELOG_INTRO}\n\n" + "\n\n".join(sections) + "\n"


# Ahead of the plugins (default priority 0): mkdocs-redirects reads the file list
# in its own on_files, and redirects that land on assembled pages need them there.
@event_priority(50)
def on_files(files, config):
    root = _repo_root(config)
    files.append(File.generated(config, "changelog.md", content=_changelog_markdown(config)))
    for integ_id, docs_dir in _integration_docs(config):
        rel_docs_dir = os.path.relpath(docs_dir, root)  # e.g. integrations/kubernetes/docs
        for abs_path, base, is_generated in _pages(docs_dir):
            src_uri = f"integrations/{integ_id}/{base}"
            f = File.generated(config, src_uri, abs_src_path=abs_path)
            if not is_generated:
                # Correct the edit link back to the real source. The global edit_uri
                # is `edit/main/docs/`; the leading `../` cancels the `docs/` segment
                # so the link resolves to the integration's own docs dir.
                f.edit_uri = f"../{rel_docs_dir}/{base}"
            files.append(f)
    return files


def on_serve(server, config, builder):
    """Live-reload when an integration's source docs change (they live outside docs_dir)."""
    for _integ_id, docs_dir in _integration_docs(config):
        server.watch(docs_dir)
    return server
