<!-- PipeNode Studio: parte fissa delle note di rilascio (installer e pacchetti), aggiunta da
     .github/scripts/prepare_release.py; {version} diventa la versione. -->
### Installers / Installer
| File | System |
| --- | --- |
| `pipenode_{version}-1_amd64.deb`, `..._arm64.deb` | Debian, Ubuntu — `sudo apt install ./pipenode_{version}-1_amd64.deb` |
| `pipenode-{version}-1.x86_64.rpm`, `...aarch64.rpm` | RHEL, AlmaLinux, Fedora — `sudo dnf install ./pipenode-{version}-1.x86_64.rpm` |
| `pipenode-{version}-1-x86_64.pkg.tar.zst`, `...aarch64...` | Arch Linux — `sudo pacman -U ...` |
| `pipenode-windows-setup.exe` | Windows 10/11 (64-bit) |
| `pipenode-macos.pkg` | macOS 11+ (universal): installs the app in Applications, examples and manuals in Library/PipeNodeStudio — not notarised: right click → Open |
| `pipenode-macos.dmg` | macOS 11+ (universal): the installer, the app to drag to Applications, the Examples folder and the manuals |

### Portable packages / Pacchetti portabili
| File | Contents |
| --- | --- |
| `pipenode-linux.tar.gz` | amd64 native GUI (glibc 2.28+), arm64 CLI + browser editor, `install.sh` |
| `pipenode-windows.zip` | amd64 native GUI (`pipenode.exe`, `pipenode-gui.exe`); arm64 CLI + browser editor |
| `pipenode-macos.zip` | CLI + browser editor |
| `pipenode-macos-app.zip` | PipeNode Studio.app (universal) |
| `pipenode-{version}-bin.tar.gz` | all the packages built on Linux |
| `pipenode-{version}-src.tar.gz` | source code |
| `PipeNodeStudio-manual.pdf`, `PipeNodeStudio-manuale.pdf` | user manual (English, Italian) |

### Linux packages / Pacchetti Linux
The `.deb`, `.rpm` and Arch packages install their dependencies. The portable package needs the graphics libraries: / Il pacchetto portabile richiede le librerie grafiche:
- **Debian / Ubuntu**: `sudo apt install libgl1 libxcursor1 libxrandr2 libxinerama1 libxi6 libxxf86vm1 libwayland-client0 libxkbcommon0`
- **RedHat / Fedora / AlmaLinux**: `sudo dnf install mesa-libGL libXcursor libXrandr libXinerama libXi libXxf86vm libwayland-client libxkbcommon`
- **Arch**: `sudo pacman -S mesa libxcursor libxrandr libxinerama libxi libxxf86vm wayland libxkbcommon`

See [README.md](README.md) / [README.it.md](README.it.md) for building from source and the optional packages.

Examples / Esempi: installed with every package (`/usr/share/doc/pipenode/examples`, `C:\Program Files\PipeNodeStudio\examples`, `Library/PipeNodeStudio/examples`) and built into the program: *File → Open example…* copies them to `~/PipeNodeStudio/examples`. / installati con ogni pacchetto e incorporati nel programma: *File → Apri esempio…* li copia in `~/PipeNodeStudio/examples`.
