#!/usr/bin/env python3
# PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
#
# Prepares a release: new version in main.go and in the READMEs, the
# CHANGELOG "Unreleased" section closed with version and date, release notes
# in .github/release-notes/v<version>.md (from the CHANGELOG plus the fixed
# part of the previous notes: installers and packages). No commit: the
# prepare-release workflow does that.
#
#   prepare_release.py [version] [--date YYYY-MM-DD] [--check]
#
# Without a version: year.month.N, N+1 if the month is the current version's,
# otherwise 0. With --check it only validates and prints the version.
import datetime
import os
import re
import sys

REPO = "https://github.com/guidocauli/pipenode-studio"


def die(msg):
    print("prepare_release: " + msg, file=sys.stderr)
    sys.exit(1)


def read(p):
    with open(p, encoding="utf-8") as f:
        return f.read()


def write(p, s):
    with open(p, "w", encoding="utf-8") as f:
        f.write(s)


def key(v):
    return tuple(int(x) for x in v.split("."))


def parse_args(argv):
    version, date, check = "", None, False
    i = 0
    while i < len(argv):
        a = argv[i]
        if a == "--check":
            check = True
        elif a == "--date":
            i += 1
            if i >= len(argv):
                die("--date needs a value")
            date = datetime.date.fromisoformat(argv[i])
        elif a.startswith("--"):
            die("unknown option " + a)
        else:
            version = a.strip()
        i += 1
    return version, date or datetime.date.today(), check


def main():
    version, today, check = parse_args(sys.argv[1:])

    m = re.search(r'^const version = "([^"]+)"', read("main.go"), re.M)
    if not m:
        die("version not found in main.go")
    old = m.group(1)
    y, mo, n = (int(x) for x in old.split("."))
    if version:
        new = version.lstrip("v")
    elif (y, mo) == (today.year, today.month):
        new = "%d.%d.%d" % (y, mo, n + 1)
    else:
        new = "%d.%d.0" % (today.year, today.month)
    if not re.fullmatch(r"\d{4}\.\d{1,2}\.\d+", new):
        die("invalid version: %s (year.month.number)" % new)
    if key(new) <= key(old):
        die("version %s is not newer than %s" % (new, old))

    ch = read("CHANGELOG.md")
    m = re.search(r"^## \[Unreleased\][^\n]*\n(.*?)(?=^## \[)", ch, re.M | re.S)
    if not m:
        die("section ## [Unreleased] not found in CHANGELOG.md")
    body = m.group(1).strip()
    if not re.search(r"^\s*[-*] ", body, re.M):
        die("the Unreleased section of CHANGELOG.md is empty: nothing to release")
    if check:
        print(new)
        return

    ch = (ch[:m.start()] + "## [Unreleased]\n\n## [%s] — %s\n\n%s\n\n" % (new, today.isoformat(), body)
          + ch[m.end():])
    link = "[Unreleased]: %s/compare/v%s...HEAD\n[%s]: %s/compare/v%s...v%s" % (REPO, new, new, REPO, old, new)
    if re.search(r"^\[Unreleased\]: .*$", ch, re.M):
        ch = re.sub(r"^\[Unreleased\]: .*$", lambda _: link, ch, count=1, flags=re.M)
    write("CHANGELOG.md", ch)

    src = read("main.go")
    write("main.go", src.replace('const version = "%s"' % old, 'const version = "%s"' % new, 1))
    for f in ("README.md", "README.it.md"):
        if os.path.exists(f):
            # la nota sul vecchio nome (DataPipe) cita una versione storica: resta invariata
            lines = read(f).split("\n")
            write(f, "\n".join(l if "DataPipe" in l else l.replace(old, new) for l in lines))

    notes = ".github/release-notes/v%s.md" % new
    if not os.path.exists(notes):
        prev_path = ".github/release-notes/v%s.md" % old
        prev = read(prev_path) if os.path.exists(prev_path) else ""
        first = prev.splitlines()[0] if prev else ""
        out = ""
        if first.startswith("**"):
            out += first.replace(old, new).replace("DataPipe", "PipeNode Studio") + "\n\n"
        out += "### Changes / Novità\n\n" + re.sub(r"^#+ ", "#### ", body, flags=re.M) + "\n\n"
        out += "Full history: [CHANGELOG.md](%s/blob/v%s/CHANGELOG.md)\n\n" % (REPO, new)
        tpl = ".github/release-notes/_installers.md"
        if os.path.exists(tpl):
            fixed = re.sub(r"(?s)^<!--.*?-->\n", "", read(tpl)).replace("{version}", new)
            out += fixed
        else:
            i = prev.find("### Installers")
            if i >= 0:
                out += prev[i:].replace(old, new)
        write(notes, out.rstrip() + "\n")

    print(new)
    if os.environ.get("GITHUB_OUTPUT"):
        with open(os.environ["GITHUB_OUTPUT"], "a") as f:
            f.write("version=%s\ntag=v%s\n" % (new, new))


if __name__ == "__main__":
    main()
