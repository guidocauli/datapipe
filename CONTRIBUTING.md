# Contributing to PipeNode Studio

PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>

Thanks for your interest. Bug reports, examples and pull requests are welcome; this page explains how the project is organised and what a change needs before it can be merged.

## Reporting a bug

Open an issue with:

- the PipeNode Studio version (`pipenode version`) and the operating system;
- the smallest `.pipe.yaml` that shows the problem (remove secrets and private data), and the input if it matters;
- what you expected and what happened: the output of `pipenode run file.pipe.yaml` or of `pipenode check file.pipe.yaml`, or a screenshot of the interface.

## Development setup

Go 1.26 or later. The native interface uses Fyne and needs CGO and the graphics development libraries:

- **Debian / Ubuntu**: `sudo apt install golang gcc libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev wayland-protocols`
- **RedHat / Fedora / AlmaLinux**: `sudo dnf install golang gcc libXcursor-devel libXrandr-devel mesa-libGL-devel libXi-devel libXinerama-devel libXxf86vm-devel wayland-devel libxkbcommon-devel wayland-protocols-devel`
- **Arch**: `sudo pacman -S go gcc libxcursor libxrandr libxinerama libxi mesa wayland libxkbcommon wayland-protocols`

Without those libraries you can still work on everything else with the `nogui` build tag (CLI and browser editor):

```sh
go build -o pipenode .                 # native interface (CGO)
go build -tags nogui -o pipenode .     # CLI and browser editor, no CGO
./pipenode serve examples/en/failed-logins.pipe.yaml
```

## Repository layout

| Path | Contents |
| --- | --- |
| `engine/` | everything that is not interface: file format, runner, cache, checkpoints, cluster, conda, exports (bash, steps, Nextflow, CWL, Galaxy), provenance, modules, diff, git |
| `gui/` | native interface (Fyne) |
| `web/static/` | browser editor (plain JavaScript, no build step); `server*.go` is its HTTP API |
| `main.go`, `cli_*.go`, `galaxy_cli.go` | command line |
| `i18n/locales/{it,en}.json` | every text of the interface, the CLI and the engine messages |
| `docs/manual/{it,en}.md` | user manual (built into the program, the PDF and the documentation site) |
| `examples/` | example pipelines and data; `examples/generate.py` regenerates them |
| `packaging/`, `build.sh`, `.github/workflows/` | packages, installers, CI and releases |

## Tests

```sh
go test ./engine/ ./i18n/ ./docs/           # engine, translations, manual
go test -race ./engine/                     # what CI runs
go test ./gui/                              # interface, with Fyne's test driver (no display needed)
PNS_SNAP=/tmp/shots go test ./gui/     # also writes screenshots of the tested states
```

Some tests run only when the tools are available or explicitly requested:

| Variable | Effect |
| --- | --- |
| `PNS_TEST_CWL=1` | runs the CWL exports of the examples with `cwltool` and compares the results |
| `PNS_TEST_NEXTFLOW=1` | the same with `nextflow` |
| `PNS_TEST_CONDA=1` | creates a real conda environment (slow) |
| `PNS_SKIP_BIO=1` | skips the bioinformatics examples even when micromamba, mamba or conda are installed |

Slurm and HTCondor are tested with fake schedulers in `engine/testdata/fakecluster`.

Every change in behaviour needs a test. Interface changes need a check that texts do not overflow their space (`TestNoTextOverflow` covers the dialogs listed in `gui/overflow_test.go`: add new dialogs there) and, for visible changes, a look at the screenshots.

### Fuzzing

The file format, the argument parser, the one-liner import, version constraints and logic gates have fuzz tests in `engine/fuzz_test.go`. `go test` runs only the corpus; to search for new failures:

```sh
go test ./engine/ -run '^$' -fuzz '^FuzzParse$' -fuzztime 5m
```

A failing input is written to `engine/testdata/fuzz/<Fuzzer>/`: fix the bug and commit the file, which becomes a regression test. CI runs every fuzzer for a few minutes each week.

## Conventions

- **Formatting**: `gofmt`; CI rejects unformatted files and runs `go vet` for Linux, Windows and macOS (`GOOS=windows go vet -tags nogui ./engine/ ./i18n/ ./docs/ .`).
- **Comments** in the code are in Italian, like the existing ones; identifiers in English.
- **Header**: every source file starts with `// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>` (or the equivalent comment syntax).
- **Texts**: never hard-code a user-visible string. Add the key to both `i18n/locales/it.json` and `en.json` (keys sorted, one-space indentation, as written by `json.dump(..., indent=1, sort_keys=True, ensure_ascii=False)`); `go test ./i18n/` checks that the two files have the same keys and placeholders. Interface texts use technical terms (*Default*, *checkpoint*, *lockfile*), not colloquial ones.
- **Manual**: a new feature gets its paragraph in both `docs/manual/it.md` and `docs/manual/en.md`, which must keep the same chapters; `go test ./docs/` checks them.
- **File format**: new fields are optional and get a zero value that keeps the old behaviour. A field that changes the meaning of a pipeline needs a new format version: raise `FormatVersion`, teach `RequiredFormat` when the new version is needed and, if the structure changes, add a migration in `engine/fileformat.go`. Update the format table in the manual.
- **Changelog**: add a line under *Unreleased* in `CHANGELOG.md`.
- **Exports**: an engine feature should also work, or be reported as approximate, in the exports (bash, make, Snakemake, DAGMan, Nextflow, CWL, Galaxy).

## Commits and pull requests

- One topic per pull request, with a description of what changes for the user.
- Commit messages: a short first line (Italian or English), then the details.
- CI (`.github/workflows/ci.yml`) must pass.

## Releases

Releases are made by the maintainer with the *prepare-release* workflow (Actions → prepare-release → Run workflow): it sets the version in `main.go` and the READMEs, closes *Unreleased* in the changelog, writes the release notes in `.github/release-notes/v<version>.md`, tags `v<version>` and has `.github/workflows/release.yml` build and publish the packages and the PDF manuals. Every push to `main` also builds the packages as artifacts (`.github/workflows/build.yml`), so build problems show up before a release.

## License

PipeNode Studio is distributed under the **GNU Affero General Public License v3.0 or later** (`AGPL-3.0-or-later`, see `LICENSE`). By submitting a contribution you agree that it is distributed under the same license.
