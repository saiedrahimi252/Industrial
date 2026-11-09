#!/usr/bin/env python3
"""Fail CI when application code changes without a semantic version + changelog entry."""
import re
import subprocess
import sys

BASE = sys.argv[1]
HEAD = sys.argv[2]

def git(*args):
    return subprocess.check_output(["git", *args], text=True, stderr=subprocess.STDOUT)

changed = [p for p in git("diff", "--name-only", f"{BASE}..{HEAD}").splitlines() if p]
if not changed:
    print("No changed files.")
    raise SystemExit(0)

# Documentation-only/repository metadata changes do not alter the application.
source_ext = {".go", ".html", ".tmpl", ".js", ".css", ".sql", ".json", ".yaml", ".yml", ".sh", ".ps1"}
source_files = [
    p for p in changed
    if (any(p.startswith(prefix) for prefix in ("cmd/", "internal/", "web/", "migrations/", "scripts/"))
        or p.endswith(tuple(source_ext)))
    and p not in {"internal/version/version.go", "scripts/check_version_bump.py"}
    and not p.startswith(".github/")
]
if not source_files:
    print("No application source changes; version bump not required.")
    raise SystemExit(0)

diff = git("diff", "--unified=0", f"{BASE}..{HEAD}", "--", *source_files)
changed_lines = [
    line[1:].strip() for line in diff.splitlines()
    if line.startswith(("+", "-")) and not line.startswith(("+++", "---"))
]
port_only_pattern = re.compile(
    r"(HTTP_ADDR|ListenAndServe|net\\.Listen|listenAddr|listenAddress|httpAddr|port|پورت|آدرس.*(گوش|شنو)|گوش.?دادن)",
    re.IGNORECASE,
)
if changed_lines and all(port_only_pattern.search(line) for line in changed_lines):
    print("Pure HTTP listening address/port change detected; version bump is exempt.")
    raise SystemExit(0)

def read_at(path, ref):
    try:
        return git("show", f"{ref}:{path}")
    except subprocess.CalledProcessError:
        return ""

old_version_text = read_at("internal/version/version.go", BASE)
new_version_text = read_at("internal/version/version.go", HEAD)
version_re = re.compile(r'const\\s+Current\\s*=\\s*"([^"]+)"')
old_match = version_re.search(old_version_text)
new_match = version_re.search(new_version_text)
if not new_match:
    print("ERROR: internal/version/version.go has no Current version constant.")
    raise SystemExit(1)

new_version = new_match.group(1)
if not old_match:
    bumped = True
else:
    def parts(value):
        match = re.fullmatch(r"(\\d+)\\.(\\d+)\\.(\\d+)", value)
        return tuple(map(int, match.groups())) if match else None
    old_parts, new_parts = parts(old_match.group(1)), parts(new_version)
    bumped = bool(old_parts and new_parts and new_parts > old_parts)

if not bumped:
    print(f"ERROR: application source changed but version was not incremented (base={old_match.group(1) if old_match else 'missing'}, head={new_version}).")
    raise SystemExit(1)

changelog = read_at("CHANGELOG.md", HEAD)
header_re = re.compile(r"^##\\s+.*\\bv?" + re.escape(new_version) + r"\\b", re.MULTILINE)
if not header_re.search(changelog):
    print(f"ERROR: CHANGELOG.md must contain a dated heading for version {new_version}.")
    raise SystemExit(1)

print(f"Version gate passed: {old_match.group(1) if old_match else 'initial'} -> {new_version}; matching CHANGELOG entry found.")
