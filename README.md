# DataPipe

**DataPipe 2026.12.0 — Guido Cauli <guido.cauli@gmail.com>**

*[Leggi in italiano](README.it.md)*

DataPipe is a graphical editor of node pipelines for Linux, Windows and macOS. Each node is an installed program (a binary, a bash or python script, any interpreter) or a construct: condition, merge, "for each" loop, sub-pipeline. The output preview of every node updates live while you edit.

The interface is available in **English** and **Italian**, with a user manual built into the program: **?** in the toolbar or F1 (in the browser editor, **?** opens it in a new tab; from the terminal, `datapipe manual`). Every button explains itself in a tooltip.

## Download

Release packages, one per system, each with an `amd64/` and an `arm64/` folder:

| Package | Contents |
| --- | --- |
| `datapipe-linux.tar.gz` | amd64 with the native GUI; arm64 with CLI and browser editor |
| `datapipe-windows.zip` | amd64 with the native GUI (`datapipe.exe` with console, `datapipe-gui.exe` window only); arm64 with CLI and browser editor |
| `datapipe-macos.zip` | CLI and browser editor (built on Linux) |
| `datapipe-macos-gui.zip` | native GUI for macOS, built by GitHub Actions |
| `datapipe-2026.12.0-bin.tar.gz` | the three system packages together |
| `datapipe-2026.12.0-src.tar.gz` | source code |

## Getting started

```sh
datapipe                                   # native interface with a new pipeline
datapipe examples/en/failed-logins.pipe.yaml
datapipe serve file.pipe.yaml              # editor in the browser (also remotely with an SSH tunnel)
```

## Features

**Building pipelines**
- Nodes for any program, inline scripts (bash, sh, python, PowerShell, node, perl, ruby or any interpreter), conditions, merges, *For each* (lines, blocks, files) and sub-pipelines.
- Import of a shell one-liner (`cat log | grep -i error | sort | uniq -c`) as a chain of nodes; 40 built-in node templates plus your own.
- Undo/redo, autosave with recovery after a crash, multiple selection, alignment, copy/paste of node groups between pipelines, node search.
- Program autocompletion from the PATH, with the resolved path and the version on request.

**Live preview**
- Only the nodes whose configuration or input changed are rerun; the others come from the cache.
- The input is a sample (1000 lines or 1 MB, adjustable); *For each* processes the first 20 files; 10 s timeout per node.
- Table (CSV/TSV) and tree (JSON) views, coloured logs, comparison with the previous output or a reference, sweep of a variable.
- **Freeze output** pins the output of a slow or remote node in `.datapipe/frozen/`.
- Optional sandbox (Linux, bubblewrap): preview commands see a read-only filesystem and have no network.

**Execution**
- Local, via **SSH** or in a **container** (podman/docker).
- **Multiple cores**: every node reserves the cores it uses (`{cpus}`, `DATAPIPE_CPUS`), with priority to the critical path. Line-by-line filters can split the input and run the parts in parallel; with a recombination command (`sort -m {parts}`) this also works for nodes that need the full input.
- **Large files**: outputs over 32 MB go to disk; with `--stream` linear chains of commands run as a system pipe.
- **Persistent cache**: results of slow local nodes survive between sessions.
- Export to a standalone **bash** script, or to a folder of steps for **make**, **Snakemake** or **HTCondor DAGMan**.
- Scheduling with systemd timers or cron, folder watching, e-mail notifications.

**Reproducibility**
- History of full runs with program versions, SHA-256 hashes and outputs (provenance), with integrity check.
- Secret variables in the system keyring, never written to the pipeline file and masked in previews.

## Command line

```sh
datapipe run      file.pipe.yaml [-i input] [--set var=value]... [--sample] [--stream] [--jobs N] [--cache] [-q] [notifications]
datapipe check    file.pipe.yaml
datapipe export   file.pipe.yaml [--format bash|makefile|snakemake|dagman] [-o destination]
datapipe import   'cat log | grep -i error | sort | uniq -c' [-o new.pipe.yaml]
datapipe sweep    file.pipe.yaml --var threshold --values 5,10,20|1:50:5 [--node id] [--full] [--jobs N] [--cache]
datapipe watch    file.pipe.yaml --dir /srv/incoming [--pattern '*.csv'] [--interval 10s] [--input-new]
datapipe schedule file.pipe.yaml --every hourly|daily|weekly|"<OnCalendar>" [--install]
datapipe history  file.pipe.yaml [--show id] [--verify id]
datapipe cache    [--clear] [--prune]
datapipe manual   [--lang it|en]
datapipe version
```

Notifications (`run`, `watch`, `schedule`) are configured with `--mail-to a@b,c@d`, `--mail-on error` to receive them only on errors, and `--smtp host:port --smtp-user user` (without `--smtp` sendmail is used). The SMTP password is read from `DATAPIPE_SMTP_PASSWORD` or from the `smtp` secret in the keyring.

## Language

DataPipe follows the system language: Italian on an Italian system, English otherwise. To choose:

- **GUI**: pipeline settings → *Language* (applied at the next start).
- **Environment**: `DATAPIPE_LANG=it` or `DATAPIPE_LANG=en`, for the GUI, the CLI and the browser editor.
- **Browser editor**: it follows the browser language, unless `DATAPIPE_LANG` is set.

The texts are in `i18n/locales/it.json` and `i18n/locales/en.json` as key → text pairs; a test checks that both languages have the same keys and the same placeholders.

## Nodes

| Type | Inputs | Outputs | Function |
| --- | --- | --- | --- |
| Input | — | out | Reads a file or pasted text |
| Command | in, in2… | stdout, stderr | Runs a program, without a shell; locally, via SSH or in a container |
| Script | in, in2… | stdout, stderr | Inline code: bash, sh, python, PowerShell, node, perl, ruby or another interpreter |
| Condition | in | true, false | Regex, exit code, number of lines, empty input, test command |
| Merge | in1, in2… | out | First active branch (if/else) or concatenation |
| For each | in | stdout, stderr | A command, a script or a sub-pipeline for each line, block or file, also in parallel |
| Sub-pipeline | in | stdout, stderr | Another .pipe.yaml file used as a node |
| Output | in | — | Writes to a file, only in the full run |

Placeholders: `{in}` `{in2}` (input as a file), `{out}` (the program writes to a file), `{dir}` (pipeline folder), `{tmp}`, `{cpus}`, `{var:name}`; in *For each* also `{item}`, `{index}`, `{file}`.

Node flags: **side effects** (runs only in the full run), **nondeterministic** (no cache), **needs the full input** (a preview on a sample is marked as partial).

## Remote nodes and containers

- **SSH**: the node runs on the given host, with the `~/.ssh` configuration (aliases, keys, ProxyJump) in BatchMode. Stdin and stdout pass directly; if the command uses `{in}`, `{in2}`…, `{out}` or `{tmp}`, the files go to a temporary folder on the host (`/tmp/datapipe-…`, removed at the end) and travel in a tar archive over the same connection: the host only needs `sh` and `tar`. The node's environment variables and `DATAPIPE_CPUS` apply on the host. The SSH command is configurable, so a wrapper can be used.
- **Container**: `podman` or `docker run --rm -i`, with the pipeline folder on `/work` read-only and the node's files on `/pd`; no network by default.

## Cache

- Results stay in memory during the session. Results of local nodes that take at least 250 ms also go to disk (`~/.cache/datapipe/results` on Linux), with a 2 GB limit and a 7-day lifetime.
- A result is no longer valid if the configuration, the input, the program or interpreter executable, or a file named in the arguments (e.g. `grep -f patterns.txt`) changes.
- Remote and container nodes, nodes with secret variables and nondeterministic nodes never go to disk.
- GUI: pipeline settings → *Cache*. CLI: `datapipe run --cache` uses it, `datapipe cache --clear` clears it. `DATAPIPE_NO_DISK_CACHE=1` disables it.

## History and provenance

Every full run (from the GUI, `run` or `watch`) creates `.datapipe/runs/<id>/` with:

- the pipeline used and its hash;
- host, user, variables (secret ones stay masked);
- for each node: status, duration, command, program version, SHA-256 hash and output (up to 16 MB per output), and whether the result came from the cache.

`datapipe history --verify` checks the hashes again. In the GUI, *History* reopens the results, compares them with the current preview or restores the pipeline of that run.

## Secret variables

A variable marked as secret is never written to the .pipe.yaml file. Its value is read from `DATAPIPE_SECRET_<NAME>` or from the system keyring: Secret Service on Linux, Keychain on macOS, Credential Manager on Windows.

## Examples

The same examples are in `examples/en` (English names and texts) and `examples/it` (Italian):

- `failed-logins.pipe.yaml` / `accessi-falliti.pipe.yaml`: failed SSH attempts per IP, with a python script, a slider variable, a condition and an Output.
- `compare-configs.pipe.yaml` / `confronto-config.pipe.yaml`: two-input `diff`, condition on the exit code, Merge.
- `log-summary.pipe.yaml` / `riepilogo-log.pipe.yaml`: For each `.log` file of the folder, with the sub-pipeline `extract-ips.pipe.yaml` / `estrai-ip.pipe.yaml`.

The logs `auth-sample.log` and `auth-esempio.log` contain synthetic data.

## Linux notes

Running the binaries only needs the system graphics libraries (OpenGL, X11 or Wayland), normally present on a desktop.

Packages to **build** the native GUI:

- **Debian / Ubuntu**: `sudo apt install golang gcc libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev wayland-protocols`
- **RedHat / Fedora / AlmaLinux**: `sudo dnf install golang gcc libXcursor-devel libXrandr-devel mesa-libGL-devel libXi-devel libXinerama-devel libXxf86vm-devel wayland-devel libxkbcommon-devel wayland-protocols-devel`
- **Arch**: `sudo pacman -S go gcc libxcursor libxrandr libxinerama libxi mesa wayland libxkbcommon wayland-protocols`

Optional: `bubblewrap` (preview sandbox), `podman` or `docker` (container nodes), `openssh` (remote nodes), a Secret Service provider such as gnome-keyring or KeePassXC (secret variables).

## Windows and macOS notes

- **Windows**: `datapipe.exe` opens the GUI and offers the CLI from the console; `datapipe-gui.exe` opens only the window. Bash scripts need Git Bash or WSL. Every node runs in a job object, so child processes still running at the end of the node are terminated too.
- **macOS**: the native GUI is built on a Mac (`go build`) or by the GitHub Action `.github/workflows/build.yml`, which attaches `datapipe-macos-gui.zip` to each release. The `datapipe-macos.zip` package built on Linux includes only the CLI and the browser editor. The binaries are not signed: on first start use right click → Open.

## Building

Go 1.26 or later is required.

```sh
go build -o datapipe .                # with the native GUI (CGO)
go build -tags nogui -o datapipe .    # CLI and browser editor only, without CGO
./build.sh                            # packages for Linux, Windows and macOS in dist/
go test ./...
```

## Known limitations

- Data spooled to disk stays in the temporary folder until DataPipe is closed.
- *For each* in lines or blocks mode loads its input in memory.
- In streaming mode intermediate nodes cannot be frozen and the history records only their outcome.
- No cycles in the graph: use *For each* for repetitions.
- The browser editor covers editing and running, not all the features of the native interface (history, sweep, scheduling, cache settings).
