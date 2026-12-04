# DataPipe user manual

## Introduction

DataPipe builds **pipelines**: chains of programs that pass text or files to each other, drawn as nodes connected by edges. Each node is a program installed on your system (grep, sed, awk, jq, python, Rscript, samtools…), an inline script, or a construct: condition, merge, "for each" loop, sub-pipeline.

While you edit, DataPipe runs the pipeline on a **sample** of the input and shows the output of every node. When the result is right, a **full run** processes the whole input and writes the files.

A pipeline is saved as a readable `.pipe.yaml` file, which can be versioned with git, run from the command line, scheduled, or exported as a bash script or as steps for make, Snakemake and HTCondor DAGMan.

## Installation

- **Debian and Ubuntu**: `sudo apt install ./datapipe_<version>_amd64.deb`.
- **RHEL, AlmaLinux, Fedora**: `sudo dnf install ./datapipe-<version>.x86_64.rpm`.
- **Arch Linux**: `sudo pacman -U datapipe-<version>-x86_64.pkg.tar.zst`.
- **Other Linux distributions**: unpack `datapipe-linux.tar.gz` and run `./install.sh` (for your user) or `sudo ./install.sh --system` (for everybody). `./install.sh --uninstall` removes it.
- **Windows**: run `datapipe-windows-setup.exe`. You can choose a desktop shortcut, the PATH entry for the command line and "Open with" for `.yaml` files. DataPipe is uninstalled from Settings → Apps.
- **macOS**: open `datapipe-macos.dmg` and drag DataPipe to Applications. The first time, right click → Open, because the app is not notarised.

After installing, DataPipe is in the applications menu, with its icon. On Linux the binary of the portable package, started without installing it, also registers the menu entry and the icon for the user on first start (in `~/.local/share`); the entry follows the program if it is moved and gives way to the package's one if the package is installed. `DATAPIPE_NO_DESKTOP_ENTRY=1` turns this off. On Linux, `.pipe.yaml` files open in DataPipe with a double click. The programs used by the nodes (grep, python…) are those installed on the system: DataPipe does not include them.

## First steps

1. Open an example: **Open** and choose `examples/en/failed-logins.pipe.yaml` (in the Italian folder `examples/it` there are the same examples with Italian names).
2. DataPipe shows the programs that the pipeline launches and asks whether to trust it: choose **Authorise and run**.
3. Click a node: the **Preview** at the bottom shows its output, the **inspector** on the right its settings.
4. Change something, for example the `threshold` variable on the left: the previews update by themselves (the **Live** box in the toolbar must be checked).
5. When the result is right, **▶ Full run** processes the whole input and writes the files of the Output nodes.
6. **Save** writes the `.pipe.yaml` file.

To build a new pipeline: **New**, then add nodes from the **Nodes** palette on the left and connect them by dragging from an output port (right side of a node) to an input port (left side of another node).

A quick way to start: **Import** turns a shell command with pipes, such as `cat auth.log | grep -i failed | sort | uniq -c`, into a chain of nodes.

## The window

- **Toolbar**: icons for New, Open, Save, Save as, undo/redo, **Live**, **Full run** (▶), **Stop**, Import, Check, Export, Schedule, History and this manual (?). Hover over an icon to see the name of the command and what it does.
- **Left panel**: the node palette, the node **templates** (ready-made commands, searchable) and the pipeline **variables**.
- **Canvas**: the nodes and their connections. Drag the background to move the view, use the mouse wheel to zoom and the icons at the bottom right to zoom and fit the view.
- **Inspector** (right): the settings of the selected node; with no node selected, the settings of the pipeline. The **i** icons next to the fields explain them when you hover over them.
- **Preview** (bottom): the output of the selected node, with the tabs Output, Text, Errors, Compare and Details.

The status line at the top right reports the result of the last run; the core meter shows how many processor cores are in use.

## Nodes

| Node | What it does |
| --- | --- |
| **Input** | Reads a file, pasted text, the output of a command with its options or a stream (character device, FIFO). |
| **Command** | Runs a program with its arguments, without a shell. |
| **Script** | Runs inline code: bash, sh, python, PowerShell, node, perl, ruby or another interpreter. |
| **Condition** | Sends the data to the *true* or the *false* branch. |
| **Merge** | Joins branches: the first active one, or all of them concatenated. |
| **Logic gate** | Combines streams as sets: union, intersection, exclusion, exclusive, at least K inputs, by key. |
| **For each** | Runs a command, a script or a sub-pipeline for each line, block or file. |
| **Sub-pipeline** | Uses another `.pipe.yaml` file as a single node. |
| **Output** | Writes the data to a file, only in the full run. |

**Wizard.** Clicking a type in the palette opens a short wizard: a few steps with the main choices of the node (the source for Input, the test for Condition, the operation and the key for Logic gate…), a summary and **Create**. **Without wizard** adds the node directly; unchecking **Use the wizard** (or, in the pipeline settings, **Wizard for new nodes**) makes the palette always add nodes without the wizard.

**Input sources.**

- **File**: a file; relative paths start from the folder of the pipeline.
- **Pasted text**: text written in the node.
- **Command output**: a program with its options (`journalctl -u nginx --since today`, `df -h`, `curl -s URL`…); its stdout is the input. The accepted codes apply, as for the Command node.
- **Stream (device)**: a character device (serial port `/dev/ttyUSB0`, `/dev/urandom`…) or a FIFO.

For commands and streams, **Max lines**, **Max bytes** and **Max seconds** stop reading at the first limit reached: stopping at a limit is normal, not an error, so even endless commands such as `tail -f` can be read. A character device never ends: the full run needs at least one limit. In the preview the sample limits and the preview timeout apply as well, and the result is marked as a sample. A stream is never cached. In the wizard, **Try** reads a short sample right away. To configure a serial port before reading it use a command: `sh -c 'stty -F /dev/ttyUSB0 115200 raw; cat /dev/ttyUSB0'` with a limit.

**Ports.** Data enters from the left (`in`, `in2`…) and leaves from the right. Command and Script nodes have two outputs: `stdout` and `stderr`. A Condition has `true` and `false`.

**Command node.** The program is looked up in the PATH or given as a path; the field suggests the installed programs. The arguments are written as in bash, quotes included, but no shell is involved: for pipes, redirections and globs use a Script node. Other settings:

- **Input**: `stdin` (the data arrives on standard input), `file {in}` (the data is written to a file whose path replaces `{in}` in the arguments) or none.
- **Output**: `stdout`, or `file {out}` when the program writes to a file given in the arguments.
- **Accepted codes**: the exit codes that count as success (for `grep`, 1 means "nothing found": use `0, 1`).
- **Inputs**: how many input ports the node has (for programs such as `diff` or `join`).
- **Timeout**: seconds after which the preview stops the program.

**Node flags.**

- **Side effects**: the node writes, deletes or uses the network. It never runs in the live preview, only in the full run.
- **Nondeterministic**: the result changes from one run to the next (dates, random numbers, network). The node is never cached.
- **Needs the full input**: the node gives meaningful results only on the whole input (`sort`, `wc`, `tail`). On a sample its preview is marked as *partial*.

## Placeholders and variables

Placeholders can be used in arguments, paths and environment variables:

| Placeholder | Value |
| --- | --- |
| `{in}`, `{in2}`… | the data of the input ports, written to files |
| `{out}` | the file the program must write (with output `file {out}`) |
| `{dir}` | the folder of the pipeline file |
| `{tmp}` | a temporary folder of the node, deleted at the end |
| `{cpus}` | the cores reserved for the node |
| `{var:name}` | the value of a pipeline variable |
| `{item}`, `{index}`, `{file}` | in *For each*: the item, its number, the file name |

**Variables** are created with **+** in the left panel. A numeric variable can have minimum, maximum and step: it then shows a slider, and moving it updates the previews. **Sweep…** runs the pipeline for several values of the variable (for example `5, 10, 20` or `1:50:5`) and shows the results side by side.

## Live preview and full run

The **live preview** runs every time you change something, if **Live** is checked:

- the input is a sample: the first 1000 lines or 1 MB, adjustable in the pipeline settings;
- only the nodes whose configuration or input changed are run again; the others come from the cache;
- nodes with side effects do not run (their status is *waiting*), and Output nodes write nothing;
- every node has a timeout (10 s by default).

The **full run** (▶ Full run, Ctrl+R) processes the whole input, runs the nodes with side effects and writes the Output files. **Stop** (Ctrl+.) interrupts it. If a node fails, **Go to error** selects it.

**Run up to here**, in the inspector of every node except Output, makes a full run of that node and of the nodes it depends on only: the rest of the pipeline does not run and keeps the results it had. It is not recorded in the history. From the command line: `datapipe run file.pipe.yaml --until id`, which writes the data of the node to stdout.

**Node status** is shown in the header of each node: *ok*, *error*, *skipped* (its branch is not active), *blocked* (a node upstream failed), *waiting* (side effects, only in the full run), *cache*, *partial*, *frozen*.

**Preview tabs.**

- **Output**: the output, with table view for CSV/TSV, tree view for JSON and colours for logs.
- **Text**: the plain output.
- **Errors**: the standard error of the program.
- **Compare**: the differences from the previous output, or from a pinned reference (**Pin**).
- **Details**: status, message, exit code, duration and configuration.

## Logic gates

The **Logic gate** node compares the records (lines) of its inputs by **key** and combines them as sets:

| Operation | Result |
| --- | --- |
| **Union (OR)** | the records of all the inputs, in order |
| **Intersection (AND)** | the records of the first input whose key is in all the others |
| **Exclusion** | the records of the first input whose key is in none of the others |
| **Exclusive (XOR)** | the records whose key is in one input only |
| **In at least K inputs** | the records whose key is in at least K inputs |

The **key** is the whole line, one or more **fields** (`2`, `1,3`, `2-4`, `3-`: several fields form a composite key; literal separator such as `,` `;` `:`, or spaces and tabs) or the part found by a **regular expression** (POSIX ERE, longest leftmost match; lines without a match are ignored). **Ignore case** compares in lowercase (with the regular expression the line is lowercased: write the expression in lowercase), **Trim spaces** removes the spaces around the key, **Keep duplicates** outputs every record, not only the first one of each key.

There are 2 or more inputs (up to 8). An input whose branch is not active counts as empty. Example: failed logins in input 1, banned IPs in input 2, key the field with the IP: the intersection gives the logins from IPs already banned, the exclusion those still to ban. In the bash export the gate becomes an equivalent `awk` program; towards Galaxy a wrapper tool (custom servers).

## Regular expression tester

**Test…** next to the regular expressions (Condition, key of the Logic gate, arguments of `grep` and `sed` in the Command node) opens the tester: the expression is tried on the data that reach the node (the sample can be edited), the matches are highlighted line by line, with the count and the groups of the first match. The **dialect** follows the node: RE2 for Conditions (`\d`, `(?i)`), POSIX ERE for the logic gates and awk, `grep -E`, `grep -P` and basic grep (BRE, as in sed) tried with the system grep. **Use** puts the expression back in the node.

## Conditions and branches

A **Condition** node tests its input and passes it unchanged to the *true* or the *false* output; the nodes on the other branch are skipped. Available tests:

- **regular expression**: true if at least one line matches (RE2 syntax);
- **exit code of the upstream node**, compared with a value;
- **number of lines**, compared with a value;
- **empty input**;
- **command**: a program that reads the input; exit code 0 means true.

A **Merge** node joins the branches again: *first active branch* behaves like if/else, *concatenate* joins all the active branches in order.

## For each and sub-pipelines

**For each** repeats a body for every item of its input:

- **items**: each line, each block (separated by blank lines) or each file matching a pattern (`{dir}/*.log`);
- **body**: a command, a script or a sub-pipeline;
- **parallel**: how many items run at the same time.

The outputs of the items are joined in the order of the items. In the preview only the first 20 files are processed.

A **Sub-pipeline** node runs another `.pipe.yaml` file: the data goes to its first Input node, and the output is the data reaching its Output nodes, or, if it has none, that of its final nodes (or the node given in *Output node*). Variables can be passed one per line as `name=value`. **Open** opens the sub-pipeline for editing.

## Multiple cores

DataPipe runs independent nodes at the same time and assigns the cores of the machine:

- **Program cores**: how many cores a program uses on its own (`sort --parallel`, `samtools -@`). The scheduler reserves them, and the value is available as `{cpus}` and in the `DATAPIPE_CPUS` variable.
- **Split the input**: a line-by-line filter (grep, sed, awk, `jq -c`) can split its input at line boundaries and run the parts in parallel; the results are joined in order. Inputs under 256 KB are not split.
- **Recombination**: for nodes that need the full input, a command recombines the parts: `sort -m {parts}` for `sort`, `awk '{s+=$1} END {print s}'` for `wc -l`.
- **Maximum cores** (pipeline settings) limits the cores used by the pipeline; from the command line `--jobs N`.

When cores are short, the node with the most work downstream starts first.

## Remote nodes and containers

In the **Execution** field of a Command or Script node:

- **on a remote host (SSH)**: the node runs on the given host (`user@server` or an alias of `~/.ssh/config`), in BatchMode, so key authentication is needed. Stdin and stdout pass over the connection. If the command uses `{in}`, `{out}` or `{tmp}`, the files are copied to a temporary folder on the host and back, in a tar archive over the same connection: the host only needs `sh` and `tar`. The node's environment variables apply on the host.
- **in a container**: the node runs with `podman` or `docker run --rm -i`. The pipeline folder is mounted read-only on `/work`, the node's files on `/pd`. The network is off unless **Network enabled** is checked.

The result of a remote node depends on the state of the host: consider the *Nondeterministic* flag, or **Freeze output** to avoid running it at every change.

## Cache and frozen outputs

**Cache.** Results are kept in memory during the session. Results of local nodes that take at least a quarter of a second are also kept on disk between sessions (2 GB limit, 7-day lifetime). A result stops being valid when the configuration, the input, the program executable or a file named in the arguments changes. Remote and container nodes, nodes with secret variables and nondeterministic nodes never go to disk. In the pipeline settings, **Disk cache** turns it on or off and **Clear** empties it.

**Freeze output.** For a slow or remote node, **Freeze output** saves its current output in `.datapipe/frozen/`: the nodes downstream work on that data and the node is no longer run, until **Unfreeze**. It is not available for a node whose output was not kept (streaming run).

## Export and scheduling

**Export** produces:

- **Bash script**: a standalone script equivalent to the full run;
- **Makefile**, **Snakemake** or **HTCondor DAGMan**: a folder with one script per node in `steps/` and the orchestration file. Conditions and merges work through state files in `work/`. DAGMan requires a shared filesystem;
- **Galaxy workflow**: see *Export to Galaxy*.

Secret variables are not written to the exported files: the script asks for them in the environment.

**Schedule** generates a systemd service and timer (hourly, daily, weekly or an OnCalendar expression) and the equivalent crontab line. **Install** writes the units to `~/.config/systemd/user`. You can add an address for e-mail notifications, also only on errors, and a folder to watch: the pipeline then runs on every new file.

## Export to Galaxy

**Export → Galaxy workflow (gxformat2)** translates the pipeline into a [Galaxy](https://galaxyproject.org) workflow that uses the tools installed on the server. The default server is **usegalaxy.it**; **Servers…** adds custom servers (your institute's Galaxy, a local instance) and stores the API key of each one in the system keyring. DataPipe reads the list of tools installed on the chosen server (kept in cache for one day; **Reload tools** reads it again) and uses only tools that are present.

How the nodes are translated:

| DataPipe | Galaxy |
|---|---|
| Input | workflow input (dataset); pasted text is saved in `data/` to be uploaded |
| Command, Script | `grep`, `sed`, `awk`, `head`, `tail`, `tac` become the *Text processing* tools; `sort`, `uniq`, `wc`, `cut`, `tr` become `awk` programs; one-line bash scripts with pipes become a chain of steps |
| Condition (lines, empty, regex) | a boolean computed from the data that enables the steps of the branch (`when`, Galaxy 23.0 or later) |
| Merge | *first active branch* → `pick_value`; *concatenate* → `tp_cat` |
| For each (files) | list collection input, steps mapped over the collection, then `tp_cat` |
| Sub-pipeline | subworkflow |
| Output (or the final nodes) | workflow outputs |

Variables get their current values; **secret variables are never written** into a workflow. SSH and container nodes, `{dir}` and `{tmp}`, the `.err` port and nested conditions cannot be exported. The report lists, node by node, the translation and any approximation (for example `sort` emulated with `gawk` in the C locale).

**Wrappers** (custom servers): a node without an equivalent tool becomes a Galaxy tool written for it (`tools/datapipe_….xml`, with the script and the accepted exit codes), plus `tools/datapipe_tool_conf.xml` to add to `tool_config_file` in `galaxy.yml`. On a server you administer this makes every pipeline exportable, including conditions on the exit code. On public servers such as usegalaxy.it you cannot install tools: leave the option off.

**Save…** writes a folder with the workflow (`.gxwf.yml`), the data to upload, the wrappers and `REPORT.txt`. The workflow can be imported from *Workflows → Import* in Galaxy. **Send to Galaxy** imports it directly into your account through the API: the key is in *User → Preferences → Manage API Key*.

From the command line:

```
datapipe export file.pipe.yaml --format galaxy [--galaxy-url URL] [--wrappers] [--offline] [--push] [-o folder]
datapipe galaxy servers | add URL [name] | remove URL | key URL | tools URL
```

`--offline` uses the list of usegalaxy.it tools without contacting the server; the API key can also be given in `DATAPIPE_GALAXY_KEY`.

## History and provenance

Every full run is recorded in `.datapipe/runs/<id>/`: the pipeline used, host, user, variables (secret ones masked) and, for each node, status, duration, command, program version, SHA-256 hash and output (up to 16 MB).

**History** lists the runs. For each run you can see the saved outputs, **Verify** the hashes, **Compare** an output with the current preview, and **Restore** the pipeline of that run. Recording can be turned off in the pipeline settings.

## Secret variables and security

**Trusting a pipeline.** A pipeline is executable code. When you open a file, DataPipe lists the programs it launches and runs nothing until you authorise it.

**Secret variables.** Check **secret** on a variable: its value is saved in the system keyring (Secret Service on Linux, Keychain on macOS, Credential Manager on Windows), never in the `.pipe.yaml` file, and is masked in previews and history. It can also be given as `DATAPIPE_SECRET_<NAME>`.

**Sandbox.** On Linux with bubblewrap installed, the **Sandbox** setting runs the preview commands with a read-only filesystem, a private `/tmp` and no network; optionally also in the full run.

## Browser editor

`datapipe serve file.pipe.yaml` opens the editor in the browser, listening only on 127.0.0.1 with a random token. It can be used on a remote server through an SSH tunnel (`ssh -L 8080:127.0.0.1:8080 server`, then `datapipe serve --port 8080` on the server). The browser editor covers editing, live preview, full run, check, bash export and Galaxy export; history, sweep, scheduling and cache settings are in the native interface and on the command line.

## Command line

```
datapipe run      file.pipe.yaml [-i input] [--set var=value]... [--sample] [--stream] [--jobs N] [--cache] [--until id] [-q]
datapipe check    file.pipe.yaml
datapipe export   file.pipe.yaml [--format bash|makefile|snakemake|dagman|galaxy] [-o destination]
datapipe galaxy   servers | add URL [name] | remove URL | key URL | tools URL
datapipe import   'cmd | cmd ...' [-o new.pipe.yaml]
datapipe sweep    file.pipe.yaml --var name --values 5,10,20|min:max:step [--node id] [--full]
datapipe watch    file.pipe.yaml --dir folder [--pattern '*.log'] [--interval 10s] [--input-new]
datapipe schedule file.pipe.yaml --every hourly|daily|weekly|OnCalendar [--install]
datapipe history  file.pipe.yaml [--show id] [--verify id]
datapipe cache    [--clear] [--prune]
datapipe manual
```

`run` returns a non-zero exit code if a node fails. Notifications: `--mail-to a@b,c@d`, `--mail-on error`, `--smtp host:port --smtp-user user` (password in `DATAPIPE_SMTP_PASSWORD`).

## Keyboard shortcuts

| Keys | Action |
| --- | --- |
| Ctrl+S / Ctrl+O | Save / Open |
| Ctrl+Z, Ctrl+Shift+Z or Ctrl+Y | Undo, Redo |
| Ctrl+C, Ctrl+V, Ctrl+D | Copy, paste, duplicate nodes |
| Ctrl+A | Select all nodes |
| Shift+click, Shift+drag | Add to the selection, select an area |
| Del | Delete the selected node or edge |
| Ctrl+F | Find a node |
| Ctrl+R / Ctrl+. | Full run / Stop |
| F1 | This manual |

On macOS use Cmd instead of Ctrl.

## Language

The interface follows the language of the system: Italian on an Italian system, English otherwise. To choose it: pipeline settings → **Language** (applied at the next start), or the variable `DATAPIPE_LANG=it` or `DATAPIPE_LANG=en`. The browser editor follows the language of the browser.

## Troubleshooting

- **"program not found"**: the program is not in the PATH. Give its full path, or check with **Check**.
- **A node is "partial"**: it needs the full input; the preview works on a sample. The full run gives the real result.
- **grep fails when nothing matches**: add 1 to the accepted codes (`0, 1`).
- **Nothing runs after opening a file**: the pipeline is not authorised yet; check **Live**.
- **An SSH node fails with code 255**: the connection failed. Try `ssh -o BatchMode=yes host true` in a terminal; key authentication is required.
- **The output is cut**: in the preview only the first part of large outputs is kept; the full run keeps everything.
- **Linux, the window does not open**: the OpenGL, X11 or Wayland libraries are missing; see the Linux notes in the README.
