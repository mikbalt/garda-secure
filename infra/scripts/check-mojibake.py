#!/usr/bin/env python3
"""Fail if tracked text holds mojibake (TAQ-93).

Mojibake here is UTF-8 that was decoded as cp1252/latin-1 and saved again, so an
em dash ends up stored as the three characters a-circumflex, euro, right quote.
The pattern works on bytes, so it behaves the same on every OS and locale: a
UTF-8 lead byte read as U+00C2..U+00F4 (C3 82..C3 B4), then a continuation byte
read as latin-1 (C2 80..C2 BF) or as a cp1252 special (euro, dashes, quotes...).
Fix a hit by reversing the decoding (cp1252 -> UTF-8), not by retyping.
"""
import re
import subprocess
import sys

GLOBS = ["*.md", "*.go", "*.ts", "*.tsx", "*.dart", "*.yml", "*.yaml"]
SELF = "infra/scripts/check-mojibake.py"
MOJIBAKE = re.compile(
    rb"\xC3[\x82-\xB4](?:\xC2[\x80-\xBF]|\xE2\x80[\x93\x94\x98-\x9A\x9C-\x9E\xA0-\xA2\xA6\xB0\xB9\xBA]"
    rb"|\xE2\x82\xAC|\xE2\x84\xA2|\xC5[\x92\x93\xA0\xA1\xB8\xBD\xBE]|\xC6\x92|\xCB[\x86\x9C])"
)

files = subprocess.run(["git", "ls-files", "-z", "--", *GLOBS, ":!" + SELF],
                       capture_output=True, check=True).stdout.split(b"\0")
hits = 0
for name in filter(None, files):
    with open(name, "rb") as f:
        for n, line in enumerate(f, 1):
            if MOJIBAKE.search(line):
                hits += 1
                print(f"{name.decode()}:{n}: {line.decode('utf-8', 'replace').rstrip()}")
if hits:
    sys.exit(f"{hits} line(s) with mojibake (double-encoded UTF-8) above")
print("no mojibake found")
