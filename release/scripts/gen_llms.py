#!/usr/bin/env python3
"""Write docs/llms-full.txt, the pages an agent needs in one file.

docs/llms-full.txt is docs/llms.txt (the agent context `pacto skills --fleet
--delivery` prints) followed by the Markdown of every page whose
release/docs-inventory.yaml row says `llms_full: true`, in nav order, with
`--8<--` snippets expanded and front matter and HTML comments stripped.

MkDocs copies .txt files from docs_dir as they are, so the site serves both.
Deterministic: same sources, same bytes, so docs-check's drift leg covers them.

Usage: python3 release/scripts/gen_llms.py [--check]
"""
from __future__ import annotations

import os
import re
import sys
import tempfile

import yaml

REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))

FRONT_MATTER = re.compile(r"\A---\n.*?\n---\n", re.S)
COMMENT = re.compile(r"<!--.*?-->\n?", re.S)
DETAILS_TAG = re.compile(r"^[ \t]*</?(?:div|section)\b[^>]*>[ \t]*\n", re.M)
SNIPPET = re.compile(r'^([ \t]*)--8<--[ \t]+"([^"]+)"[ \t]*$', re.M)


class _Loader(yaml.SafeLoader):
    pass


_Loader.add_multi_constructor("tag:yaml.org,2002:python/", lambda *_: None)


def source(root: str, nav_path: str) -> str:
    """The file a nav entry is built from: integration pages live in integrations/<n>/docs."""
    m = re.match(r"integrations/([^/]+)/(.*)", nav_path)
    rel = f"integrations/{m.group(1)}/docs/{m.group(2)}" if m else f"docs/{nav_path}"
    return os.path.join(root, rel)


def site_url(nav_path: str) -> str:
    """The page's URL relative to the site root, where llms.txt is served."""
    page = nav_path[:-len(".md")]
    if page == "index":
        return "./"
    return (page[:-len("index")] if page.endswith("/index") else page + "/")


def walk(node, out: list[tuple[str, str]]) -> None:
    """(title, path) of every page under a nav node, in order."""
    for entry in node if isinstance(node, list) else [node]:
        if isinstance(entry, str):
            out.append((entry, entry))
            continue
        for title, value in entry.items():
            if isinstance(value, str):
                out.append((title, value))
            else:
                walk(value, out)


def expand(root: str, text: str, depth: int = 0) -> str:
    def one(m: re.Match) -> str:
        with open(os.path.join(root, m.group(2)), encoding="utf-8") as fh:
            body = expand(root, fh.read(), depth + 1) if depth < 4 else fh.read()
        return "\n".join(m.group(1) + ln if ln else ln for ln in body.rstrip("\n").split("\n"))
    return SNIPPET.sub(one, text)


def clean(root: str, raw: str) -> str:
    text = COMMENT.sub("", FRONT_MATTER.sub("", raw))
    text = DETAILS_TAG.sub("", expand(root, text))
    return re.sub(r"\n{3,}", "\n\n", text).strip() + "\n"


def render(root: str) -> dict[str, str]:
    with open(os.path.join(root, "mkdocs.yml"), encoding="utf-8") as fh:
        conf = yaml.load(fh, Loader=_Loader)
    with open(os.path.join(root, "release", "docs-inventory.yaml"), encoding="utf-8") as fh:
        full = {r["path"] for r in yaml.safe_load(fh) or [] if r.get("llms_full")}
    with open(os.path.join(root, "docs", "llms.txt"), encoding="utf-8") as fh:
        context = fh.read()

    pages: list[tuple[str, str]] = []
    for tab in conf["nav"]:
        name, value = next(iter(tab.items())) if isinstance(tab, dict) else (tab, tab)
        entries: list[tuple[str, str]] = [(name, value)] if isinstance(value, str) else []
        if not entries:
            walk(value, entries)
        for title, path in entries:
            with open(source(root, path), encoding="utf-8") as fh:
                raw = fh.read()
            rel = os.path.relpath(source(root, path), root)
            if rel in full:
                pages.append((site_url(path), clean(root, raw)))
    body = [context.rstrip("\n")]
    for url, text in pages:
        body += ["", "---", "", f"Source: {url}", "", text.rstrip("\n")]
    return {"docs/llms-full.txt": "\n".join(body) + "\n"}


def selftest() -> None:
    """Two pages, one snippet, one page left out of the full text."""
    with tempfile.TemporaryDirectory() as root:
        files = {
            "mkdocs.yml": "site_description: Lead sentence.\nmarkdown_extensions:\n  - x: !!python/name:a.b\n"
                          "nav:\n  - Home: index.md\n  - Guides:\n      - One: one.md\n      - K: integrations/k/two.md\n",
            "release/docs-inventory.yaml": "- path: docs/one.md\n  llms_full: true\n- path: docs/index.md\n  llms_full: false\n",
            "docs/llms.txt": "# Context\n",
            "docs/index.md": "---\nhide: [toc]\n---\n<h1 hidden>Hi</h1>\n\nLanding text. More.\n",
            "docs/one.md": "# One\n\n<!-- note -->\nDo the [first](x.md) thing. Then more.\n\n"
                           "=== \"Tab\"\n\n    --8<-- \"snip.sh\"\n",
            "integrations/k/docs/two.md": "# Two\n\n!!! note\n\nSecond page.\n",
            "snip.sh": "echo a\n\necho b\n",
        }
        for rel, text in files.items():
            os.makedirs(os.path.dirname(os.path.join(root, rel)) or root, exist_ok=True)
            with open(os.path.join(root, rel), "w", encoding="utf-8") as fh:
                fh.write(text)
        out = render(root)
        assert list(out) == ["docs/llms-full.txt"], out
        full = out["docs/llms-full.txt"]
        assert full.startswith("# Context\n\n---\n\nSource: one/\n\n# One\n"), full
        assert "    echo a\n\n    echo b\n" in full and "note -->" not in full, full
        assert "Landing text" not in full and "Second page" not in full, full


def main(argv: list[str]) -> int:
    selftest()
    out = render(REPO_ROOT)
    stale = []
    for rel, text in out.items():
        path = os.path.join(REPO_ROOT, rel)
        if "--check" in argv:
            have = open(path, encoding="utf-8").read() if os.path.exists(path) else None
            if have != text:
                stale.append(rel)
            continue
        with open(path, "w", encoding="utf-8") as fh:
            fh.write(text)
    if stale:
        print(f"gen_llms: {', '.join(stale)} out of date: run make docs-generate", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
