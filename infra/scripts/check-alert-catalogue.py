#!/usr/bin/env python3
"""Fail if the alert rules and docs/alerts.md drift apart (TAQ-115).

Checks both ways: every `- alert:` rule has a `### <name>` heading in the
catalogue, every `###` heading there names a rule, and every rule's
`annotations.runbook_url` is RUNBOOK_BASE + the lower-cased name (the GitHub
anchor of its heading). Stdlib only: the rule file is read line by line, which
holds for the flat `- alert:` / `annotations:` layout of alerts.yml.

Usage: check-alert-catalogue.py [alerts.yml] [alerts.md]
"""
import re
import sys

RUNBOOK_BASE = "https://github.com/mikbalt/garda-secure/blob/init/docs/alerts.md#"
rules_path = sys.argv[1] if len(sys.argv) > 1 else "infra/prometheus/alerts.yml"
doc_path = sys.argv[2] if len(sys.argv) > 2 else "docs/alerts.md"

rules = []  # [name, line number, runbook_url]
current = None
with open(rules_path, encoding="utf-8") as f:
    for n, line in enumerate(f, 1):
        m = re.match(r"\s*- (alert|record):\s*(\S+)", line)
        if m:
            if m.group(1) == "alert":
                rules.append([m.group(2), n, None])
            current = rules[-1] if m.group(1) == "alert" else None
            continue
        m = re.match(r"\s*runbook_url:\s*(\S+)", line)
        if m and current is not None:
            current[2] = m.group(1).strip("'\"")

headings = {}
with open(doc_path, encoding="utf-8") as f:
    in_code = False
    for n, line in enumerate(f, 1):
        if line.startswith("```"):
            in_code = not in_code
        elif not in_code and line.startswith("### "):
            headings.setdefault(line[4:].strip(), n)

errors = []
names = {r[0] for r in rules}
for name, n, url in rules:
    if name not in headings:
        errors.append(f"{rules_path}:{n}: alert {name} has no '### {name}' heading in {doc_path}")
    want = RUNBOOK_BASE + name.lower()
    if url is None:
        errors.append(f"{rules_path}:{n}: alert {name} has no annotations.runbook_url (want {want})")
    elif url != want:
        errors.append(f"{rules_path}:{n}: alert {name} runbook_url is {url}, want {want}")
for heading, n in headings.items():
    if heading not in names:
        errors.append(f"{doc_path}:{n}: heading '### {heading}' has no alert rule in {rules_path}")

for e in errors:
    print(e)
if errors:
    sys.exit(f"{len(errors)} alert catalogue problem(s) above")
print(f"{len(rules)} alert rules, {len(names)} alert names, all in {doc_path} with matching runbook_url")
