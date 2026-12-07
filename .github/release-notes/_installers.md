<!-- DataPipe: parte fissa delle note di rilascio (installer e pacchetti), aggiunta da
     .github/scripts/prepare_release.py; {version} diventa la versione. -->
### Installers / Installer
| File | System |
| --- | --- |
| `datapipe_{version}-1_amd64.deb`, `..._arm64.deb` | Debian, Ubuntu — `sudo apt install ./datapipe_{version}-1_amd64.deb` |
| `datapipe-{version}-1.x86_64.rpm`, `...aarch64.rpm` | RHEL, AlmaLinux, Fedora — `sudo dnf install ./datapipe-{version}-1.x86_64.rpm` |
| `datapipe-{version}-1-x86_64.pkg.tar.zst`, `...aarch64...` | Arch Linux — `sudo pacman -U ...` |
| `datapipe-windows-setup.exe` | Windows 10/11 (64-bit) |
| `datapipe-macos.pkg` | macOS 11+ (universal): installs the app in Applications, examples and manuals in Library/DataPipe — not notarised: right click → Open |
| `datapipe-macos.dmg` | macOS 11+ (universal): the installer, the app to drag to Applications, the Examples folder and the manuals |

### Portable packages / Pacchetti portabili
| File | Contents |
| --- | --- |
| `datapipe-linux.tar.gz` | amd64 native GUI (glibc 2.28+), arm64 CLI + browser editor, `install.sh` |
| `datapipe-windows.zip` | amd64 native GUI (`datapipe.exe`, `datapipe-gui.exe`); arm64 CLI + browser editor |
| `datapipe-macos.zip` | CLI + browser editor |
| `datapipe-macos-app.zip` | DataPipe.app (universal) |
| `datapipe-{version}-bin.tar.gz` | all the packages built on Linux |
| `datapipe-{version}-src.tar.gz` | source code |
| `DataPipe-manual.pdf`, `DataPipe-manuale.pdf` | user manual (English, Italian) |

### Linux packages / Pacchetti Linux
The `.deb`, `.rpm` and Arch packages install their dependencies. The portable package needs the graphics libraries: / Il pacchetto portabile richiede le librerie grafiche:
- **Debian / Ubuntu**: `sudo apt install libgl1 libxcursor1 libxrandr2 libxinerama1 libxi6 libxxf86vm1 libwayland-client0 libxkbcommon0`
- **RedHat / Fedora / AlmaLinux**: `sudo dnf install mesa-libGL libXcursor libXrandr libXinerama libXi libXxf86vm libwayland-client libxkbcommon`
- **Arch**: `sudo pacman -S mesa libxcursor libxrandr libxinerama libxi libxxf86vm wayland libxkbcommon`

See [README.md](README.md) / [README.it.md](README.it.md) for building from source and the optional packages.

Examples / Esempi: installed with every package (`/usr/share/doc/datapipe/examples`, `C:\Program Files\DataPipe\examples`, `Library/DataPipe/examples`) and built into the program: *File → Open example…* copies them to `~/DataPipe/examples`. / installati con ogni pacchetto e incorporati nel programma: *File → Apri esempio…* li copia in `~/DataPipe/examples`.
