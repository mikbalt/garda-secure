#!/usr/bin/env python3
"""Fail if tracked text cites a decision or a doc that does not exist (TAQ-114).

Three checks over tracked md/go/ts/tsx/dart/yml files:
- every D-NNN cited has a file docs/decisions/D-NNN-<slug>.md (TAQ-113);
- every relative path to a .md file exists: markdown link targets (in .md files) resolve from
  the citing file's directory, bare paths such as docs/ops/README.md from the repo
  root or the citing file's directory (bare paths need a `/` and an existing
  first directory; a lone README.md is ambiguous and skipped);
- every `#anchor` on a markdown link to a .md file (or to the same file)
  matches a heading in it, slugged the way GitHub does.
"""
import os
import posixpath
import re
import subprocess
import sys
from urllib.parse import unquote

GLOBS = ["*.md", "*.go", "*.ts", "*.tsx", "*.dart", "*.yml", "*.yaml"]
DECISIONS = "docs/decisions"
INDEX = DECISIONS + "/README.md"  # generated; names the next free and unused numbers on purpose
DEFINED = re.compile(r"^docs/decisions/D-(\d{3})-[^/]+\.md$")
CITED = re.compile(r"(?<![\w-])D-(\d{3})(?!\d)")
LINK = re.compile(r"\]\(<?([^()\s<>]+)>?(?:\s+\"[^\"]*\")?\)")
BARE = re.compile(r"(?<![\w./#-])((?:\.\.?/)*[\w.-]+(?:/[\w.-]+)*/[\w.-]+\.md)(?![\w/])")
HEADING = re.compile(r"^#{1,6}\s+(.*?)\s*#*\s*$")
HTML_ANCHOR = re.compile(r"<a\s+(?:id|name)=\"([^\"]+)\"")
FENCE = re.compile(r"^\s*(```|~~~)")


def slugs(path, cache={}):
    """GitHub heading anchors of a markdown file."""
    if path not in cache:
        seen, out, fenced = {}, set(), False
        with open(path, encoding="utf-8", errors="replace") as f:
            for line in f:
                if FENCE.match(line):
                    fenced = not fenced
                    continue
                out.update(HTML_ANCHOR.findall(line))
                m = None if fenced else HEADING.match(line)
                if not m:
                    continue
                text = re.sub(r"\[([^\]]*)\]\([^)]*\)", r"\1", m.group(1))
                slug = re.sub(r"[^\w\- ]", "", text.lower()).replace(" ", "-")
                n = seen.get(slug, 0)
                seen[slug] = n + 1
                out.add(slug if n == 0 else f"{slug}-{n}")
        cache[path] = out
    return cache[path]


def check(name, text, defined, tracked, dirs):
    base = posixpath.dirname(name)
    is_md = name.endswith(".md")  # in code, "[x](y.md)" is usually a string fixture, not a link

    def resolve(path):  # repo-relative, case-exact like the Linux CI checkout
        return posixpath.normpath(posixpath.join(base, path))

    errs = []
    for n, line in enumerate(text.splitlines(), 1):
        for d in CITED.findall(line) if name != INDEX else ():
            if d not in defined:
                errs.append(f"{name}:{n}: D-{d} is cited but has no file in {DECISIONS}/")
        link_targets = set()
        for target in LINK.findall(line) if is_md else ():
            if "://" in target or target.startswith("mailto:"):
                continue
            path, _, anchor = unquote(target).partition("#")
            if path and not path.endswith(".md"):
                continue
            link_targets.add(path)
            full = resolve(path) if path else name
            if full not in tracked:
                errs.append(f"{name}:{n}: link to missing file {path}")
            elif anchor and anchor not in slugs(full):
                errs.append(f"{name}:{n}: no heading #{anchor} in {path or name}")
        for path in BARE.findall(line):
            if path in link_targets:
                continue
            top = path.split("/")[0]
            if top not in dirs and resolve(top) not in dirs:
                continue  # prose such as "README/CLAUDE.md", not a path
            if posixpath.normpath(path) not in tracked and resolve(path) not in tracked:
                errs.append(f"{name}:{n}: path {path} does not exist")
    return errs


def git_files(*globs):
    out = subprocess.run(["git", "ls-files", "-z", "--", *globs],
                         capture_output=True, check=True, text=True).stdout
    return [f for f in out.split("\0") if f and os.path.isfile(f)]  # skip deleted in the work tree


def main():
    tracked = set(git_files())
    defined = {m.group(1) for f in tracked if (m := DEFINED.match(f))}
    dirs = {posixpath.dirname(f) for f in tracked} | {"."}
    dirs |= {d.rsplit("/", i)[0] for d in list(dirs) for i in range(d.count("/") + 1)}
    errs = []
    for name in git_files(*GLOBS):
        with open(name, encoding="utf-8", errors="replace") as f:
            errs += check(name, f.read(), defined, tracked, dirs)
    for e in errs:
        print(e)
    if errs:
        sys.exit(f"{len(errs)} broken reference(s) above")
    print("all D-numbers, .md paths and anchors resolve")


if __name__ == "__main__":
    main()
