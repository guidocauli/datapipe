# ---------------------------------------------------------------- runtime
# Motore dello script esportato: legge PIPELINE ed esegue i nodi come il run
# completo di PipeNode Studio. Solo libreria standard (Python 3.8 o successivo).
# Export runtime: reads PIPELINE and runs the nodes like the full run of
# PipeNode Studio. Standard library only (Python 3.8 or later).

import argparse
import base64
import hashlib
import io
import os
import re
import secrets
import shlex
import shutil
import signal
import subprocess
import sys
import tarfile
import tempfile
import threading
import time
from concurrent.futures import ThreadPoolExecutor, FIRST_COMPLETED, wait

WINDOWS = os.name == "nt"
DEVNULL = os.devnull


class NodeFailed(Exception):
    """Un nodo non riuscito: codice di uscita e motivo (timeout, memoria)."""

    def __init__(self, message, code=1, timed_out=False, mem_limit=False):
        super().__init__(message)
        self.code = code
        self.timed_out = timed_out
        self.mem_limit = mem_limit


def msg(key, *args):
    text = MSG.get(key, key)
    return text % args if args else text


def warn(text):
    sys.stderr.write("PipeNode Studio: " + text + "\n")
    sys.stderr.flush()


def copy_file(src, dst):
    if src is None:
        open(dst, "wb").close()
    else:
        shutil.copyfile(src, dst)


def read_bytes(path):
    if path is None:
        return b""
    with open(path, "rb") as f:
        return f.read()


def merge_sep(s):
    """Separatore dell'unione riga per riga: \\t, \\n, \\r e \\\\; vuoto = tabulazione."""
    if s == "":
        return "\t"
    out, i = [], 0
    while i < len(s):
        if s[i] == "\\" and i + 1 < len(s) and s[i + 1] in "tnr\\":
            out.append({"t": "\t", "n": "\n", "r": "\r", "\\": "\\"}[s[i + 1]])
            i += 2
            continue
        out.append(s[i])
        i += 1
    return "".join(out)


def count_lines(path):
    data = read_bytes(path)
    if not data:
        return 0
    return data.count(b"\n") + (0 if data.endswith(b"\n") else 1)


def same_content(a, b):
    if os.path.getsize(a) != os.path.getsize(b):
        return False
    with open(a, "rb") as fa, open(b, "rb") as fb:
        while True:
            x, y = fa.read(1 << 18), fb.read(1 << 18)
            if x != y:
                return False
            if not x:
                return True


def compare(a, op, b):
    return {"": a == b, "=": a == b, "==": a == b, "!=": a != b, "<": a < b, "<=": a <= b,
            ">": a > b, ">=": a >= b}[op]


def crlf_to_lf(path):
    with open(path, "rb") as f:
        data = f.read()
    with open(path, "wb") as f:
        f.write(data.replace(b"\r\n", b"\n"))


def user_cache_dir():
    """La cartella di cache dell'utente, come os.UserCacheDir di Go."""
    if WINDOWS:
        return os.environ.get("LOCALAPPDATA") or os.path.expanduser("~")
    if sys.platform == "darwin":
        return os.path.expanduser("~/Library/Caches")
    return os.environ.get("XDG_CACHE_HOME") or os.path.expanduser("~/.cache")


def conda_platform():
    machine = (platform_machine() or "").lower()
    arch = {"x86_64": "64", "amd64": "64", "aarch64": "aarch64", "arm64": "aarch64", "ppc64le": "ppc64le"}.get(machine, machine)
    if sys.platform == "darwin":
        return "osx-arm64" if arch == "aarch64" else "osx-" + arch
    if WINDOWS:
        return "win-" + arch
    return "linux-" + arch


def platform_machine():
    import platform
    return platform.machine()


# ------------------------------------------------------------------ processi

class Proc:
    """Esito di un processo: codice, tempo superato, memoria superata."""

    def __init__(self, code, timed_out=False, mem_limit=False):
        self.code = code
        self.timed_out = timed_out
        self.mem_limit = mem_limit


def group_rss(pgid):
    """Memoria residente (byte) dei processi di un gruppo: /proc su Linux,
    ps su macOS e sugli altri sistemi POSIX."""
    if not sys.platform.startswith("linux"):
        try:
            out = subprocess.run(["ps", "-A", "-o", "pgid=,rss="], stdout=subprocess.PIPE,
                                 stderr=subprocess.DEVNULL).stdout.decode()
        except OSError:
            return 0
        total = 0
        for line in out.splitlines():
            f = line.split()
            if len(f) == 2 and f[0] == str(pgid) and f[1].isdigit():
                total += int(f[1]) * 1024
        return total
    total = 0
    page = os.sysconf("SC_PAGE_SIZE")
    for pid in os.listdir("/proc"):
        if not pid.isdigit():
            continue
        try:
            with open("/proc/%s/stat" % pid) as f:
                fields = f.read().rsplit(")", 1)[1].split()
            if int(fields[2]) != pgid:
                continue
            total += int(fields[21]) * page
        except (OSError, IndexError, ValueError):
            continue
    return total


def make_key(spec):
    """Funzione che estrae la chiave di una riga (porte logiche, gruppi del
    Per ogni); None se l'espressione regolare non trova nulla."""
    regex = None
    if spec["mode"] == "regex":
        # ERE POSIX nel motore (corrispondenza più lunga a sinistra): con
        # le alternative re di Python sceglie la prima
        regex = re.compile(spec["regex"])

    def key(line):
        s = line[:-1] if line.endswith("\r") else line
        if spec["mode"] == "regex":
            if spec["ic"]:
                s = ascii_lower(s)
            m = regex.search(s)
            if m is None:
                return None
            k = m.group(0)
        elif spec["mode"] == "fields":
            f = [x for x in re.split(r"[ \t]+", s) if x] if spec["sep"] == "" else s.split(spec["sep"])
            parts = []
            for a, b in spec["fields"]:
                b = len(f) if b < 0 else b
                for i in range(a, b + 1):
                    parts.append(f[i - 1] if i <= len(f) else "")
            k = "\x1c".join(parts)
        else:
            k = s
        if spec["trim"]:
            k = k.strip(" \t")
        if spec["ic"] and spec["mode"] != "regex":
            k = ascii_lower(k)
        return k

    return key


def csv_fields(line, sep):
    """Campi di una riga di samplesheet: tra virgolette con "" per una
    virgoletta; come nel motore, ogni record sta su una riga."""
    out, i, n = [], 0, len(line)
    while True:
        f = []
        if i < n and line[i] == '"':
            i += 1
            while i < n:
                if line[i] == '"':
                    if i + 1 < n and line[i + 1] == '"':
                        f.append('"')
                        i += 2
                        continue
                    i += 1
                    break
                f.append(line[i])
                i += 1
        while i < n and line[i] != sep:
            f.append(line[i])
            i += 1
        out.append("".join(f))
        if i >= n:
            return out
        i += 1


def sheet_items(data, cols):
    """Elementi di un samplesheet: (riga, primo campo, colonne)."""
    header, sep, idx, items = None, ",", {}, []
    for line in data.split("\n"):
        if line.endswith("\r"):
            line = line[:-1]
        if not line.strip():
            continue
        if header is None:
            sep = "\t" if "\t" in line else ","
            header = [h.strip() for h in csv_fields(line, sep)]
            for i, h in enumerate(header):
                idx.setdefault(h, i)
            for c in cols:
                if c not in idx:
                    raise NodeFailed(msg("no_column", c, ", ".join(header)))
            continue
        f = csv_fields(line, sep)
        items.append((line, f[0], {c: (f[i] if i < len(f) else "") for c, i in idx.items()}))
    if header is None:
        raise NodeFailed(msg("no_header"))
    return items


class WinJob:
    """Job object di Windows: il limite di memoria vale per il processo e i
    suoi figli (le allocazioni oltre il limite non riescono), e alla chiusura
    il job termina tutti i processi rimasti."""

    def __init__(self, limit):
        import ctypes
        from ctypes import wintypes

        class Basic(ctypes.Structure):
            _fields_ = [("PerProcessUserTimeLimit", ctypes.c_int64), ("PerJobUserTimeLimit", ctypes.c_int64),
                        ("LimitFlags", wintypes.DWORD), ("MinimumWorkingSetSize", ctypes.c_size_t),
                        ("MaximumWorkingSetSize", ctypes.c_size_t), ("ActiveProcessLimit", wintypes.DWORD),
                        ("Affinity", ctypes.c_size_t), ("PriorityClass", wintypes.DWORD), ("SchedulingClass", wintypes.DWORD)]

        class Extended(ctypes.Structure):
            _fields_ = [("BasicLimitInformation", Basic), ("IoInfo", ctypes.c_uint64 * 6),
                        ("ProcessMemoryLimit", ctypes.c_size_t), ("JobMemoryLimit", ctypes.c_size_t),
                        ("PeakProcessMemoryUsed", ctypes.c_size_t), ("PeakJobMemoryUsed", ctypes.c_size_t)]

        self.ctypes, self.Extended, self.limit = ctypes, Extended, limit
        k = ctypes.WinDLL("kernel32", use_last_error=True)
        k.CreateJobObjectW.restype = wintypes.HANDLE
        k.CreateJobObjectW.argtypes = [ctypes.c_void_p, wintypes.LPCWSTR]
        k.SetInformationJobObject.argtypes = [wintypes.HANDLE, ctypes.c_int, ctypes.c_void_p, wintypes.DWORD]
        k.QueryInformationJobObject.argtypes = [wintypes.HANDLE, ctypes.c_int, ctypes.c_void_p, wintypes.DWORD, ctypes.c_void_p]
        k.AssignProcessToJobObject.argtypes = [wintypes.HANDLE, wintypes.HANDLE]
        k.TerminateJobObject.argtypes = [wintypes.HANDLE, wintypes.UINT]
        k.CloseHandle.argtypes = [wintypes.HANDLE]
        self.k = k
        self.job = k.CreateJobObjectW(None, None)
        info = Extended()
        info.BasicLimitInformation.LimitFlags = 0x2000 | (0x200 if limit else 0)  # KILL_ON_JOB_CLOSE, JOB_MEMORY
        info.JobMemoryLimit = limit
        k.SetInformationJobObject(self.job, 9, ctypes.byref(info), ctypes.sizeof(info))

    def assign(self, p):
        self.k.AssignProcessToJobObject(self.job, int(p._handle))

    def peak(self):
        info = self.Extended()
        ok = self.k.QueryInformationJobObject(self.job, 9, self.ctypes.byref(info), self.ctypes.sizeof(info), None)
        return info.PeakJobMemoryUsed if ok else 0

    def terminate(self):
        self.k.TerminateJobObject(self.job, 1)

    def close(self):
        self.k.CloseHandle(self.job)


def kill_tree(p):
    try:
        if WINDOWS:
            subprocess.run(["taskkill", "/F", "/T", "/PID", str(p.pid)], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        else:
            os.killpg(p.pid, signal.SIGKILL)
    except (OSError, ProcessLookupError):
        pass


def run_proc(argv, stdin, stdout, stderr, cwd, env, timeout=0, mem_mb=0):
    """Esegue argv; stdin, stdout e stderr sono percorsi (stdout e stderr
    possono essere file aperti). Il timeout e il limite di memoria fermano
    tutto il gruppo di processi."""
    kw = {}
    if WINDOWS:
        kw["creationflags"] = subprocess.CREATE_NEW_PROCESS_GROUP
    else:
        kw["start_new_session"] = True
    fin = open(stdin or DEVNULL, "rb")
    fout = open(stdout, "wb") if isinstance(stdout, str) else stdout
    ferr = open(stderr, "ab") if isinstance(stderr, str) else stderr
    try:
        try:
            p = subprocess.Popen(argv, stdin=fin, stdout=fout, stderr=ferr, cwd=cwd, env=env, **kw)
        except OSError as e:
            ferr.write(("%s: %s\n" % (argv[0], e)).encode())
            return Proc(127)
        exceeded = []
        job = None
        if WINDOWS:
            try:
                job = WinJob(mem_mb * 1024 * 1024)
                job.assign(p)
            except (OSError, AttributeError):
                job = None
        elif mem_mb:
            def watch():
                while p.poll() is None:
                    if group_rss(p.pid) > mem_mb * 1024 * 1024:
                        exceeded.append(True)
                        kill_tree(p)
                        return
                    time.sleep(0.3 if sys.platform.startswith("linux") else 0.5)
            threading.Thread(target=watch, daemon=True).start()
        try:
            try:
                code = p.wait(timeout=timeout or None)
            except subprocess.TimeoutExpired:
                if job:
                    job.terminate()
                kill_tree(p)
                p.wait()
                return Proc(124, timed_out=True)
            # Windows: il job rifiuta le allocazioni oltre il limite
            if job and mem_mb and job.peak() >= mem_mb * 1024 * 1024 * 98 // 100:
                exceeded.append(True)
            if exceeded:
                return Proc(137, mem_limit=True)
            return Proc(code)
        finally:
            if job:
                job.close()
    finally:
        fin.close()
        if isinstance(stdout, str):
            fout.close()
        if isinstance(stderr, str):
            ferr.close()


# -------------------------------------------------------------------- runner

class Runner:
    def __init__(self, args):
        self.args = args
        self.dir = args.dir or os.environ.get("PNS_DIR") or PIPELINE["dir"] or os.getcwd()
        self.tmp = tempfile.mkdtemp(prefix="pipenode-")
        self.vars = {}
        sets = dict(s.split("=", 1) for s in args.set)
        for v in PIPELINE["vars"]:
            name = v["name"]
            if name in sets:
                self.vars[name] = sets[name]
            elif v.get("secret"):
                val = os.environ.get(name, os.environ.get("PNS_SECRET_" + name.upper()))
                if val is None:
                    raise NodeFailed(msg("secret", name, "PNS_SECRET_" + name.upper()), 2)
                self.vars[name] = val
            else:
                self.vars[name] = os.environ.get(name, v.get("value", ""))
        self.data = {}   # "nodo.porta" -> file (None: porta non attiva)
        self.rc = {}     # nodo -> codice di uscita
        self.lock = threading.Lock()
        self.conda_lock = threading.Lock()
        self.nodes = {n["id"]: n for n in PIPELINE["nodes"]}

    # ---------------------------------------------------------- segnaposto

    def subst(self, s, extra=None):
        extra = extra or {}
        s = re.sub(r"\{var:([A-Za-z_][A-Za-z0-9_]*)\}", lambda m: self.vars.get(m.group(1), ""), s or "")
        s = s.replace("{dir}", extra.get("dir", self.dir))
        for k, v in extra.items():
            s = s.replace("{" + k + "}", v)
        return s

    def resolve(self, path):
        path = os.path.expanduser(path)
        return path if os.path.isabs(path) else os.path.join(self.dir, path)

    def node_tmp(self, n, suffix=""):
        return tempfile.mkdtemp(prefix=n["id"] + suffix + "-", dir=self.tmp)

    def env(self, n, extra):
        e = dict(os.environ)
        cpus = str(max(n.get("cpus") or 1, 1))
        e["PNS_CPUS"] = e["DATAPIPE_CPUS"] = cpus
        for k, v in (n.get("env") or {}).items():
            e[k] = self.subst(v, extra)
        return e

    # ------------------------------------------------------------- conda

    def conda_run(self, n, argv):
        """argv nell'ambiente conda del nodo (creato alla prima esecuzione)."""
        env_file = self.resolve(self.subst(n["conda"]))
        front = os.environ.get("PNS_CONDA")
        front = shutil.which(front) if front else (shutil.which("micromamba") or shutil.which("mamba") or shutil.which("conda"))
        if not front:
            raise NodeFailed(msg("no_conda"), 127)
        micromamba = os.path.basename(front).lower().startswith("micromamba")
        lock = os.path.splitext(env_file)[0] + "." + conda_platform() + ".lock"
        spec = lock if os.path.exists(lock) else env_file
        if not os.path.exists(spec):
            raise NodeFailed(msg("no_file", env_file), 1)
        root = os.environ.get("PNS_CONDA_DIR")
        if not root:
            base = user_cache_dir()
            app = os.path.join(base, "pipenode")
            if not os.path.isdir(app) and os.path.isdir(os.path.join(base, "datapipe")):
                app = os.path.join(base, "datapipe")
            root = os.path.join(app, "conda")
        with open(spec, "rb") as f:
            prefix = os.path.join(root, hashlib.sha256(f.read()).hexdigest()[:16])
        ready = lambda: any(os.path.exists(os.path.join(prefix, m)) for m in (".pipenode-ready", ".datapipe-ready"))
        with self.conda_lock:
            if not ready():
                os.makedirs(root, exist_ok=True)
                creating = prefix + ".creating"
                while True:
                    try:
                        os.mkdir(creating)
                        break
                    except FileExistsError:
                        if ready():
                            break
                        time.sleep(2)
                try:
                    if not ready():
                        warn(msg("conda_create", os.path.basename(env_file)))
                        shutil.rmtree(prefix, ignore_errors=True)
                        if micromamba:
                            cmd = [front, "create", "-y", "-q", "-p", prefix, "-f", spec]
                        elif spec == lock:
                            cmd = [front, "create", "-y", "-q", "-p", prefix, "--file", spec]
                        else:
                            cmd = [front, "env", "create", "-q", "-p", prefix, "-f", spec]
                        r = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
                        if r.returncode != 0:
                            sys.stderr.write(r.stdout.decode(errors="replace"))
                            raise NodeFailed(msg("conda_failed", os.path.basename(env_file)), 1)
                        with open(os.path.join(prefix, ".pipenode-ready"), "w") as f:
                            f.write(spec + "\n")
                finally:
                    shutil.rmtree(creating, ignore_errors=True)
        if micromamba:
            return [front, "run", "-p", prefix] + argv
        return [front, "run", "--no-capture-output", "-p", prefix] + argv

    # --------------------------------------------------- riga di comando

    def interpreter(self, n, local=True):
        if n.get("interpreter"):
            return n["interpreter"]
        cands = PIPELINE["interpreters"].get(n.get("lang") or "")
        if not cands:
            raise NodeFailed(msg("unknown_lang", n.get("lang")), 1)
        if not local:
            return "python3" if n.get("lang") == "python" else cands[0]
        for c in cands:
            if shutil.which(c):
                return c
        raise NodeFailed(msg("no_interp", n.get("lang"), ", ".join(cands)), 127)

    def argv(self, n, script, tmp, extra):
        """Riga di comando del corpo di un nodo (locale, conda, container o
        SSH senza file); restituisce argv e ambiente."""
        if n.get("host"):
            return self.ssh_argv(n, script, extra), dict(os.environ)
        if n.get("container"):
            return self.container_argv(n, script, tmp, extra), dict(os.environ)
        conda = bool(n.get("conda"))
        if script:
            interp = self.interpreter(n, local=not conda)
            sp = os.path.join(tmp, "script" + PIPELINE["script_ext"].get(n.get("lang"), ""))
            with open(sp, "w", newline="") as f:
                f.write(n.get("code") or "")
            argv = [interp]
            base = os.path.basename(interp).lower()
            if base == "py" or base.startswith("py."):
                argv.append("-3")
            if n.get("lang") == "pwsh":
                argv += ["-NoProfile", "-File"]
            argv.append(sp)
        else:
            prog = self.subst((n.get("program") or "").strip(), extra)
            if not prog:
                raise NodeFailed(msg("no_program"), 1)
            if not conda:
                if "/" in prog or "\\" in prog:
                    prog = self.resolve(prog)
                found = shutil.which(prog)
                if not found:
                    raise NodeFailed(msg("not_found", prog), 127)
                prog = found
            argv = [prog]
        argv += [self.subst(a, extra) for a in n.get("args") or []]
        if conda:
            argv = self.conda_run(n, argv)
        if n.get("run_as"):
            argv = self.run_as(n, argv, extra, tmp)
        return argv, self.env(n, extra)

    # ------------------------------------------------------------- esegui come
    def run_as(self, n, argv, extra, tmp):
        """Riga di comando con l'utente del nodo (root = privilegi elevati),
        con il metodo del sistema: Linux e BSD pkexec, sudo, doas, run0;
        macOS osascript, sudo; Windows gsudo, sudo. Nessun cambio se lo
        script gira già con quell'utente."""
        e = n["run_as"]
        user = e.get("user") or ""
        try:
            import getpass
            current = getpass.getuser()
        except Exception:
            current = ""
        if WINDOWS:
            if user.split("\\")[-1].lower() == current.lower():
                return argv
        elif user == current:
            return argv
        if user == "root":
            user = ""  # root è l'utente predefinito di ogni metodo
        system = "windows" if WINDOWS else ("macos" if sys.platform == "darwin" else "linux")
        m = e.get(system) or {}
        method = m.get("method") or ""
        flags = list(m.get("flags") or [])
        if WINDOWS:
            if method == "gsudo":
                return ["gsudo"] + (["-u", user] if user else []) + flags + argv
            if method == "sudo":
                if user:
                    raise NodeFailed(msg("runas_no_user"), 1)
                return ["sudo"] + flags + argv
            raise NodeFailed(msg("runas_method", method, system), 1)
        # sudo e simili non trasmettono l'ambiente: passa con env
        cpus = str(max(n.get("cpus") or 1, 1))
        env = ["PNS_CPUS=" + cpus, "DATAPIPE_CPUS=" + cpus]
        env += [k + "=" + self.subst(n["env"][k], extra) for k in sorted(n.get("env") or {})]
        cmd = ["/usr/bin/env"] + env + argv
        if method == "sudo" or (method == "doas" and system == "linux"):
            return [method] + (["-u", user] if user else []) + flags + ["--"] + cmd
        if method == "run0" and system == "linux":
            return ["run0"] + (["--user=" + user] if user else []) + ["--chdir=" + self.dir] + flags + cmd
        if method == "pkexec" and system == "linux":
            return (["pkexec"] + (["--user", user] if user else []) + flags +
                    ["/bin/sh", "-c", 'cd -- "$1" && shift && exec "$@"', "pns-runas", self.dir] + cmd)
        if method == "osascript" and system == "macos":
            d = tempfile.mkdtemp(prefix="runas", dir=tmp)
            f = {k: os.path.join(d, k) for k in ("in", "out", "err", "code")}
            words = (["/usr/bin/sudo", "-u", shlex.quote(user), "--"] if user else []) + [shlex.quote(a) for a in cmd]
            inner = "cd %s && %s < %s > %s 2> %s; echo $? > %s" % (
                shlex.quote(self.dir), " ".join(words), shlex.quote(f["in"]), shlex.quote(f["out"]),
                shlex.quote(f["err"]), shlex.quote(f["code"]))
            script = ('do shell script "%s" with prompt "PipeNode Studio" with administrator privileges'
                      % inner.replace("\\", "\\\\").replace('"', '\\"'))
            wrap = ('cat > "$1" && /usr/bin/osascript -e "$5" > /dev/null || exit 126\n'
                    'cat "$2"; cat "$3" >&2; exit "$(cat "$4")"')
            return ["/bin/sh", "-c", wrap, "pns-runas", f["in"], f["out"], f["err"], f["code"], script]
        raise NodeFailed(msg("runas_method", method, system), 1)

    def remote_env(self, n, extra):
        cpus = str(max(n.get("cpus") or 1, 1))
        words = ["env", "PNS_CPUS=" + cpus, "DATAPIPE_CPUS=" + cpus]
        for k in sorted(n.get("env") or {}):
            words.append(shlex.quote(k + "=" + self.subst(n["env"][k], extra)))
        return " ".join(words) + " "

    def ssh_argv(self, n, script, extra):
        words = "".join(" " + shlex.quote(self.subst(a, extra)) for a in n.get("args") or [])
        env = self.remote_env(n, extra)
        if script:
            b64 = base64.b64encode((n.get("code") or "").encode()).decode()
            remote = ('t=$(mktemp) && printf %%s %s | base64 -d > "$t" && %s%s "$t"%s; rc=$?; rm -f "$t"; exit $rc'
                      % (shlex.quote(b64), env, shlex.quote(self.interpreter(n, local=False)), words))
        else:
            prog = self.subst((n.get("program") or "").strip(), extra)
            if not prog:
                raise NodeFailed(msg("no_program"), 1)
            remote = env + shlex.quote(prog) + words
        return list(n["ssh"]) + [self.subst(n["host"], extra), "--", remote]

    def container_argv(self, n, script, tmp, extra):
        rt = n.get("runtime")
        rt = shutil.which(rt) if rt else (shutil.which("podman") or shutil.which("docker"))
        if not rt:
            raise NodeFailed(msg("no_runtime"), 127)
        inner = {k: ("/pd" + v[len(tmp):].replace(os.sep, "/") if v.startswith(tmp) else v) for k, v in extra.items()}
        inner["dir"] = "/work"
        if script:
            name = "script" + PIPELINE["script_ext"].get(n.get("lang"), "")
            with open(os.path.join(tmp, name), "w", newline="") as f:
                f.write(n.get("code") or "")
            cmd = [self.interpreter(n, local=False), "/pd/" + name]
        else:
            prog = self.subst((n.get("program") or "").strip(), inner)
            if not prog:
                raise NodeFailed(msg("no_program"), 1)
            cmd = [prog]
        cmd += [self.subst(a, inner) for a in n.get("args") or []]
        podman = "podman" in os.path.basename(rt)
        argv = [rt, "run", "--rm", "-i"]
        if not n.get("container_network"):
            argv.append("--network=none")
        label = ":Z" if podman and sys.platform.startswith("linux") else ""
        if not podman and not WINDOWS:
            argv += ["--user", "%d:%d" % (os.getuid(), os.getgid())]
        os.chmod(tmp, 0o777)
        argv += ["-v", tmp + ":/pd" + label, "-v", self.dir + ":/work" + (":ro,Z" if label else ":ro"), "-w", "/work"]
        for k, v in (n.get("env") or {}).items():
            argv += ["-e", k + "=" + self.subst(v, inner)]
        return argv + [self.subst(n["container"], inner)] + cmd

    def needs_files(self, n):
        if n.get("input") == "file" or n.get("output") == "file":
            return True
        texts = list(n.get("args") or []) + list((n.get("env") or {}).values())
        return any(ph in t for t in texts for ph in ("{in}", "{in2}", "{in3}", "{in4}", "{in5}", "{in6}", "{out}", "{tmp}"))

    def ssh_files(self, n, script, files, stdin, stdout, stderr, out_file, timeout):
        """Nodo remoto con file: archivio tar in andata e ritorno sulla stessa
        connessione, come nel motore di PipeNode Studio."""
        rdir = "/tmp/pipenode-" + secrets.token_hex(8)
        rextra = {"tmp": rdir, "out": rdir + "/out", "cpus": str(max(n.get("cpus") or 1, 1))}
        buf = io.BytesIO()
        with tarfile.open(fileobj=buf, mode="w") as tar:
            def add(name, data, mode=0o600):
                info = tarfile.TarInfo(name)
                info.size, info.mode = len(data), mode
                tar.addfile(info, io.BytesIO(data))
            if stdin is not None:
                add("stdin", read_bytes(stdin))
            texts = list(n.get("args") or []) + list((n.get("env") or {}).values())
            for port, path in files.items():
                rextra[port] = rdir + "/" + port
                if any("{" + port + "}" in t for t in texts) or (port == "in" and n.get("input") == "file"):
                    add(port, read_bytes(path))
            env = self.remote_env(n, rextra)
            if script:
                name = "script" + PIPELINE["script_ext"].get(n.get("lang"), "")
                add(name, (n.get("code") or "").encode(), 0o700)
                cmd = env + shlex.quote(self.interpreter(n, local=False)) + " " + shlex.quote(rdir + "/" + name)
            else:
                prog = self.subst((n.get("program") or "").strip(), rextra)
                if not prog:
                    raise NodeFailed(msg("no_program"), 1)
                cmd = env + shlex.quote(prog)
            for a in n.get("args") or []:
                cmd += " " + shlex.quote(self.subst(a, rextra))
        src = "/dev/null" if stdin is None else '"$d/stdin"'
        remote = "\n".join([
            "d=" + shlex.quote(rdir), "umask 077", 'mkdir "$d" || exit 255', "trap 'rm -rf \"$d\"' EXIT",
            'tar -xf - -C "$d" || { echo "' + msg("ssh_tar") + '" >&2; exit 255; }',
            cmd + " <" + src + ' >"$d/stdout"', 'echo $? >"$d/rc"',
            'set -- rc; [ -f "$d/out" ] && set -- "$@" out', 'tar -cf - -C "$d" "$@" stdout'])
        b64 = base64.b64encode(remote.encode()).decode()
        argv = list(n["ssh"]) + [self.subst(n["host"], {}), "--", 'sh -c "$(echo %s | base64 -d)"' % b64]
        tin = os.path.join(self.node_tmp(n, "-ssh"), "send.tar")
        with open(tin, "wb") as f:
            f.write(buf.getvalue())
        tout = tin + ".back"
        pr = run_proc(argv, tin, tout, stderr, self.dir, dict(os.environ), timeout)
        if pr.timed_out:
            return pr
        try:
            with tarfile.open(tout) as tar:
                names = tar.getnames()
                if "rc" not in names:
                    raise tarfile.TarError()
                rc = int(tar.extractfile("rc").read().decode().strip() or 255)
                with open(stdout, "wb") as f:
                    f.write(tar.extractfile("stdout").read())
                if "out" in names and out_file:
                    with open(out_file, "wb") as f:
                        f.write(tar.extractfile("out").read())
            return Proc(rc)
        except (tarfile.TarError, OSError, ValueError, KeyError):
            open(stdout, "wb").close()
            return Proc(pr.code if pr.code else 255)

    # ----------------------------------------------------- esecuzione corpo

    def run_body(self, n, script, files, stdin, stdout, stderr, extra, attempt, tmp):
        """Esegue una volta il programma o lo script di un nodo. files: porte
        di ingresso -> file; stdin: file o None; stdout e stderr: percorsi.
        Restituisce Proc; {out} (uscita su file) viene copiato in stdout."""
        scale = attempt_scale(n, attempt)
        timeout = (n.get("timeout") or 0) * scale
        mem = int(round((n.get("mem_limit") or 0) * scale))
        extra = dict(extra)
        extra.setdefault("tmp", tmp)
        extra.setdefault("cpus", str(max(n.get("cpus") or 1, 1)))
        for port, path in files.items():
            if n.get("container"):
                # nel container sono visibili solo i file della cartella del nodo (/pd)
                dst = os.path.join(tmp, port)
                if path != dst:
                    copy_file(path, dst)
                path = dst
            extra[port] = path if path is not None else DEVNULL
        out_file = None
        if n.get("output") == "file":
            out_file = os.path.join(tmp, "out")
            extra["out"] = out_file
        if n.get("host") and not n.get("container") and self.needs_files(n):
            pr = self.ssh_files(n, script, files, stdin, stdout, stderr, out_file, timeout)
        else:
            argv, env = self.argv(n, script, tmp, extra)
            pr = run_proc(argv, stdin, stdout, stderr, self.dir, env, timeout, mem)
        if pr.timed_out or pr.mem_limit:
            return pr
        if pr.code in ok_codes(n) and out_file is not None:
            if not os.path.exists(out_file):
                with open(stderr, "ab") as f:
                    f.write((msg("no_out") + "\n").encode())
                return Proc(1)
            shutil.copyfile(out_file, stdout)
        if n.get("crlf_to_lf"):
            crlf_to_lf(stdout)
        return pr

    def body_result(self, n, pr, what):
        if pr.timed_out:
            raise NodeFailed(msg("timeout", what), 124, timed_out=True)
        if pr.mem_limit:
            raise NodeFailed(msg("mem_limit", what), 137, mem_limit=True)
        if pr.code not in ok_codes(n):
            raise NodeFailed(msg("exit_code", what, pr.code), pr.code)

    # ------------------------------------------------------------ nodi

    def run(self):
        order = PIPELINE["order"]
        preds = {i: set() for i in order}
        for to, frm in PIPELINE["edges"].items():
            preds[to.rsplit(".", 1)[0]].add(frm.rsplit(".", 1)[0])
        done, failed = set(), []
        jobs = max(self.args.jobs, 1)
        try:
            with ThreadPoolExecutor(max_workers=jobs) as ex:
                running = {}
                pending = list(order)
                while pending or running:
                    if not failed:
                        for i in list(pending):
                            if len(running) >= jobs:
                                break
                            if preds[i] <= done:
                                pending.remove(i)
                                running[ex.submit(self.node, self.nodes[i])] = i
                    if not running:
                        break
                    finished, _ = wait(running, return_when=FIRST_COMPLETED)
                    for f in finished:
                        i = running.pop(f)
                        e = f.exception()
                        if e is not None:
                            failed.append((i, e))
                        done.add(i)
            if failed:
                i, e = failed[0]
                code = e.code if isinstance(e, NodeFailed) else 1
                warn(msg("failed", self.nodes[i]["name"], str(e) or type(e).__name__))
                return code if 0 < code < 256 else 1
            self.final_outputs()
            return 0
        finally:
            shutil.rmtree(self.tmp, ignore_errors=True)

    def inputs(self, n):
        ins, active, connected = [], [], []
        for port in n["in_ports"]:
            src = PIPELINE["edges"].get(n["id"] + "." + port)
            if src is None:
                ins.append((port, None, None))
                continue
            path = self.data.get(src)
            ins.append((port, path, src))
            connected.append(port)
            if path is not None:
                active.append(port)
        return ins, active, connected

    def set_out(self, n, port, path):
        with self.lock:
            self.data[n["id"] + "." + port] = path

    def node(self, n):
        ins, active, connected = self.inputs(n)
        if n["type"] in ("merge", "logic"):
            if not active:
                return
        elif len(active) != len(connected):
            return  # ramo non attivo a monte: il nodo viene saltato
        if n.get("frozen_ports"):
            for port, rel in n["frozen_ports"].items():
                dst = os.path.join(self.node_tmp(n), port)
                copy_file(self.resolve(rel), dst)
                self.set_out(n, port, dst)
            self.rc[n["id"]] = n.get("frozen_code", 0)
            return
        files = {port: path for port, path, _ in ins}
        kind = n["type"]
        if kind in ("command", "script", "foreach", "repeat"):
            self.with_retries(n, files)
        else:
            getattr(self, "node_" + kind)(n, files)

    def with_retries(self, n, files):
        attempts = 1 + (n.get("retries") or 0)
        for attempt in range(1, attempts + 1):
            try:
                getattr(self, "node_" + n["type"])(n, files, attempt)
                return
            except NodeFailed as e:
                codes = n.get("retry_codes") or []
                retriable = not codes or e.timed_out or e.mem_limit or e.code in codes
                if attempt >= attempts or not retriable:
                    if attempt > 1:
                        e.args = (msg("attempts", attempt, attempts) + " — " + str(e),)
                    raise
                warn(msg("retry", n["name"], attempt, str(e), attempt + 1, attempts))

    def node_input(self, n, files):
        dst = os.path.join(self.node_tmp(n), "out")
        src = n.get("source") or "file"
        if src == "text":
            with open(dst, "w", encoding="utf-8", newline="") as f:
                f.write(n.get("text") or "")
        elif src in ("command", "stream"):
            self.read_source(n, dst)
        else:
            path = self.resolve(self.subst(n.get("path")))
            try:
                shutil.copyfile(path, dst)
            except OSError as e:
                raise NodeFailed(str(e), 1)
        self.rc[n["id"]] = 0
        self.set_out(n, "out", dst)

    def read_source(self, n, dst):
        """Input da un comando o da uno stream, con i limiti di righe, byte e
        secondi: fermarsi a un limite è una fine normale."""
        lines, nbytes, secs = n.get("limit_lines") or 0, n.get("limit_bytes") or 0, n.get("limit_seconds") or 0
        tmp = self.node_tmp(n, "-src")
        proc, stream = None, None
        if n.get("source") == "command":
            argv, env = self.argv(n, False, tmp, {"tmp": tmp, "cpus": str(max(n.get("cpus") or 1, 1))})
            errf = open(os.path.join(tmp, "err"), "wb")
            kw = {"creationflags": subprocess.CREATE_NEW_PROCESS_GROUP} if WINDOWS else {"start_new_session": True}
            proc = subprocess.Popen(argv, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=errf, cwd=self.dir, env=env, **kw)
            stream = proc.stdout
        else:
            stream = open(self.resolve(self.subst(n.get("path"))), "rb", buffering=0)
        stopped = []
        if secs:
            def stop():
                stopped.append(True)
                if proc:
                    kill_tree(proc)
                else:
                    stream.close()
            timer = threading.Timer(secs, stop)
            timer.start()
        got_lines = got_bytes = 0
        try:
            with open(dst, "wb") as out:
                while True:
                    try:
                        chunk = stream.read1(1 << 16) if hasattr(stream, "read1") else stream.read(1 << 16)
                    except (OSError, ValueError):
                        break
                    if not chunk:
                        break
                    if nbytes and got_bytes + len(chunk) >= nbytes:
                        chunk = chunk[:nbytes - got_bytes]
                        stopped.append(True)
                    if lines:
                        # posizione dell'ultima riga ammessa (-1: non ancora raggiunta)
                        pos = -1
                        for _ in range(lines - got_lines):
                            pos = chunk.find(b"\n", pos + 1)
                            if pos < 0:
                                break
                        if pos >= 0:
                            chunk = chunk[:pos + 1]
                            stopped.append(True)
                    out.write(chunk)
                    got_bytes += len(chunk)
                    got_lines += chunk.count(b"\n")
                    if stopped:
                        break
        finally:
            if secs:
                timer.cancel()
            if proc:
                if stopped:
                    kill_tree(proc)
                code = proc.wait()
                errf.close()
                if not stopped and code not in ok_codes(n):
                    sys.stderr.write(read_bytes(os.path.join(tmp, "err")).decode(errors="replace"))
                    raise NodeFailed(msg("exit_code", n["name"], code), code)
            else:
                try:
                    stream.close()
                except OSError:
                    pass

    def node_command(self, n, files, attempt=1):
        self.exec_node(n, files, False, attempt)

    def node_script(self, n, files, attempt=1):
        self.exec_node(n, files, True, attempt)

    def exec_node(self, n, files, script, attempt):
        tmp = self.node_tmp(n)
        out, err = os.path.join(tmp, "stdout"), os.path.join(tmp, "stderr")
        open(err, "wb").close()
        stdin = None if n.get("input") in ("none", "file") else files.get("in")
        if stdin is None and n.get("input") not in ("none", "file"):
            stdin = DEVNULL
        pr = self.run_body(n, script, files, stdin, out, err, {}, attempt, tmp)
        self.rc[n["id"]] = pr.code
        if pr.timed_out or pr.mem_limit or pr.code not in ok_codes(n):
            sys.stderr.write(read_bytes(err).decode(errors="replace"))
        self.body_result(n, pr, n["name"])
        self.set_out(n, "out", out)
        self.set_out(n, "err", err)

    def node_condition(self, n, files):
        path = files.get("in")
        src = PIPELINE["edges"].get(n["id"] + ".in")
        up_rc = self.rc.get(src.rsplit(".", 1)[0], 0) if src else 0
        test = n.get("test") or "regex"
        verdict = self.test(n, test, path, None, up_rc, n.get("program"), n.get("args"), {})
        self.rc[n["id"]] = up_rc
        self.set_out(n, "true" if verdict else "false", path)

    def test(self, n, test, path, prev, rc, program, args, extra):
        """Valuta una condizione sui dati di path (e su prev per "converged")."""
        if test == "converged":
            return prev is not None and same_content(path, prev)
        if test == "empty":
            return os.path.getsize(path) == 0
        if test in ("lines", "exitcode"):
            value = self.subst(n.get("value"), extra).strip()
            try:
                v = float(value)
            except ValueError:
                raise NodeFailed(msg("not_number", value), 1)
            a = count_lines(path) if test == "lines" else rc
            return compare(a, n.get("op") or "", v)
        if test == "command":
            prog = self.subst((program or "").strip(), extra)
            found = shutil.which(prog) if not ("/" in prog or "\\" in prog) else self.resolve(prog)
            if not found:
                raise NodeFailed(msg("not_found", prog), 127)
            argv = [found] + [self.subst(a, extra) for a in args or []]
            pr = run_proc(argv, path, DEVNULL, DEVNULL, self.dir, self.env(n, extra), n.get("timeout") or 0)
            return pr.code == 0
        # espressione regolare (sintassi RE2 di Go, quasi sempre uguale a re)
        try:
            pat = re.compile(self.subst(n.get("pattern"), extra).encode())
        except re.error as e:
            raise NodeFailed(msg("bad_regex", e), 1)
        return pat.search(read_bytes(path)) is not None

    def node_merge(self, n, files):
        dst = os.path.join(self.node_tmp(n), "out")
        actives = [(port, files[port]) for port in n["in_ports"] if files.get(port) is not None]
        if n.get("mode") == "lines":
            # riga per riga, nell'ordine delle porte, con il separatore scelto
            sep = merge_sep(n.get("join_sep") or "").encode()
            parts = []
            for _, path in actives:
                ls = read_bytes(path).split(b"\n")
                if ls and ls[-1] == b"":
                    ls.pop()
                parts.append([l[:-1] if l.endswith(b"\r") else l for l in ls])
            rows = max([len(p) for p in parts] or [0])
            with open(dst, "wb") as out:
                for i in range(rows):
                    out.write(sep.join(p[i] if i < len(p) else b"" for p in parts) + b"\n")
            src = PIPELINE["edges"].get(n["id"] + "." + actives[-1][0]) if actives else None
        elif n.get("mode") == "concat":
            with open(dst, "wb") as out:
                for _, path in actives:
                    out.write(read_bytes(path))
            src = PIPELINE["edges"].get(n["id"] + "." + actives[-1][0])
        else:
            copy_file(actives[0][1], dst)
            src = PIPELINE["edges"].get(n["id"] + "." + actives[0][0])
        self.rc[n["id"]] = self.rc.get(src.rsplit(".", 1)[0], 0) if src else 0
        self.set_out(n, "out", dst)

    def node_logic(self, n, files):
        spec = n["logic"]
        key = make_key(spec)

        recs, count, seen = [], {}, {}
        connected = [port for port in n["in_ports"] if PIPELINE["edges"].get(n["id"] + "." + port)]
        for i, port in enumerate(connected):
            data = read_bytes(files.get(port)).decode("utf-8", errors="surrogateescape")
            lines = data.split("\n")
            if lines and lines[-1] == "":
                lines.pop()
            for line in lines:
                k = key(line)
                if k is None:
                    continue
                recs.append((line, k, i))
                if seen.get(k) != i + 1:
                    seen[k] = i + 1
                    count[k] = count.get(k, 0) + 1
        total, op = len(connected), spec["op"]
        out, done = [], set()
        for line, k, i in recs:
            c = count[k]
            keep = {"union": True, "intersect": i == 0 and c == total, "diff": i == 0 and c == 1,
                    "xor": c == 1, "atleast": c >= spec["k"]}[op]
            if not keep:
                continue
            if not spec["keep"]:
                if k in done:
                    continue
                done.add(k)
            out.append(line + "\n")
        dst = os.path.join(self.node_tmp(n), "out")
        with open(dst, "wb") as f:
            f.write("".join(out).encode("utf-8", errors="surrogateescape"))
        self.rc[n["id"]] = 0
        self.set_out(n, "out", dst)

    def node_output(self, n, files):
        path = self.resolve(self.subst(n.get("path")))
        if not path:
            raise NodeFailed(msg("no_out_path"), 1)
        os.makedirs(os.path.dirname(path) or ".", exist_ok=True)
        tmp = path + ".pipenode-tmp"
        copy_file(files.get("in"), tmp)
        os.replace(tmp, path)
        warn(msg("written", path))

    def node_subpipeline(self, n, files, extra=None, stdin=None, out=None):
        """Sotto-pipeline: la esegue PipeNode Studio (pipenode nel PATH)."""
        own = out is None
        tmp = self.node_tmp(n)
        if own:
            out = os.path.join(tmp, "stdout")
        err = os.path.join(tmp, "stderr")
        exe = shutil.which("pipenode")
        if not exe:
            raise NodeFailed(msg("no_pipenode"), 127)
        argv = [exe, "run", self.subst(n["pipeline"], extra), "-q"]
        argv += ["--result-node", n["output_node"]] if n.get("output_node") else ["--result"]
        argv += ["-i", stdin if stdin is not None else (files.get("in") or DEVNULL)]
        for k in sorted(n.get("set_vars") or {}):
            argv += ["--set", k + "=" + self.subst(n["set_vars"][k], extra)]
        pr = run_proc(argv, None, out, err, self.dir, dict(os.environ))
        if pr.code != 0:
            sys.stderr.write(read_bytes(err).decode(errors="replace"))
            raise NodeFailed(msg("exit_code", n["name"], pr.code), pr.code)
        if own:
            self.rc[n["id"]] = 0
            self.set_out(n, "out", out)
            self.set_out(n, "err", err)
        return Proc(0)

    def node_foreach(self, n, files, attempt=1):
        items = []
        split = n.get("split") or "lines"
        if split == "files":
            pattern = self.resolve(self.subst(n.get("glob")))
            import glob
            for f in sorted(glob.glob(os.path.normpath(pattern))):
                if os.path.isfile(f):
                    items.append((read_bytes(f), f, f))
        elif split == "samplesheet":
            data = read_bytes(files.get("in")).decode("utf-8", errors="surrogateescape")
            for line, first, cols in sheet_items(data, n.get("sheet_cols") or []):
                items.append(((line + "\n").encode("utf-8", errors="surrogateescape"), first, "", cols))
        elif split == "groups":
            key = make_key(n["logic"])
            order, groups = [], {}
            for line in read_bytes(files.get("in")).decode("utf-8", errors="surrogateescape").split("\n"):
                if line.endswith("\r"):
                    line = line[:-1]
                if not line:
                    continue
                k = key(line)
                if k is None:
                    continue
                if k not in groups:
                    groups[k] = []
                    order.append(k)
                groups[k].append(line + "\n")
            join = n["logic"]["sep"] or " "
            for k in order:
                items.append(("".join(groups[k]).encode("utf-8", errors="surrogateescape"), k.replace("\x1c", join), ""))
        elif split == "blocks":
            data = read_bytes(files.get("in")).replace(b"\r\n", b"\n")
            for blk in data.split(b"\n\n"):
                blk = blk.strip(b"\n")
                if blk.strip():
                    items.append((blk + b"\n", blk.decode(errors="replace"), ""))
        else:
            for line in read_bytes(files.get("in")).split(b"\n"):
                line = line.rstrip(b"\r")
                if line:
                    items.append((line + b"\n", line.decode(errors="replace"), ""))
        base = self.node_tmp(n)

        def one(idx):
            text, name, path = items[idx][:3]
            cols = items[idx][3] if len(items[idx]) > 3 else {}
            tmp = os.path.join(base, "item%d" % (idx + 1))
            os.makedirs(tmp)
            inf = os.path.join(tmp, "in")
            with open(inf, "wb") as f:
                f.write(text)
            out, err = os.path.join(tmp, "stdout"), os.path.join(tmp, "stderr")
            open(err, "wb").close()
            extra = {"item": name, "index": str(idx + 1), "file": path}
            for c, v in cols.items():
                extra["col:" + c] = v
            if n.get("body") == "pipeline":
                try:
                    self.node_subpipeline(n, {}, extra, inf, out)
                    return out, err, None
                except NodeFailed as e:
                    return out, err, e
            stdin = None if n.get("input") in ("none", "file") else inf
            pr = self.run_body(n, n.get("body") == "script", {"in": inf}, stdin, out, err, extra, attempt, tmp)
            try:
                self.body_result(n, pr, "%s [%d]" % (n["name"], idx + 1))
                return out, err, None
            except NodeFailed as e:
                return out, err, e

        workers = min(max(n.get("workers") or 1, 1), 32)
        with ThreadPoolExecutor(max_workers=workers) as ex:
            results = list(ex.map(one, range(len(items))))
        tmp = self.node_tmp(n)
        out, err = os.path.join(tmp, "stdout"), os.path.join(tmp, "stderr")
        with open(out, "wb") as fo, open(err, "wb") as fe:
            for o, e, _ in results:
                fo.write(read_bytes(o) if os.path.exists(o) else b"")
                fe.write(read_bytes(e) if os.path.exists(e) else b"")
        failures = [e for _, _, e in results if e is not None]
        if failures:
            sys.stderr.write(read_bytes(err).decode(errors="replace"))
            raise failures[0]
        self.rc[n["id"]] = 0
        self.set_out(n, "out", out)
        self.set_out(n, "err", err)

    def node_repeat(self, n, files, attempt=1):
        base = self.node_tmp(n)
        cur = os.path.join(base, "start")
        copy_file(files.get("in"), cur)
        consts = {p: v for p, v in files.items() if p != "in"}
        src = PIPELINE["edges"].get(n["id"] + ".in")
        rc = self.rc.get(src.rsplit(".", 1)[0], 0) if src else 0
        err = os.path.join(base, "stderr")
        open(err, "wb").close()
        before = n.get("check") == "before"
        test, maxit = n.get("test") or "regex", n.get("max_iter") or PIPELINE["default_max_iter"]
        prev, it, reached = None, 0, False

        def cond():
            v = self.test(n, test, cur, prev, rc, n.get("test_program"), n.get("test_args"), {"iter": str(it)})
            return not v if n.get("negate") else v

        while True:
            if before:
                if not cond():
                    break
                if it >= maxit:
                    reached = True
                    break
            it += 1
            tmp = os.path.join(base, "iter%d" % it)
            os.makedirs(tmp)
            nxt = os.path.join(tmp, "stdout")
            extra = {"iter": str(it)}
            if n.get("body") == "pipeline":
                try:
                    self.node_subpipeline(n, {}, extra, cur, nxt)
                    rc = 0
                except NodeFailed as e:
                    raise NodeFailed(msg("iter_failed", it, str(e)), e.code)
            else:
                ins = dict(consts)
                ins["in"] = cur
                stdin = None if n.get("input") in ("none", "file") else cur
                pr = self.run_body(n, n.get("body") == "script", ins, stdin, nxt, err, extra, attempt, tmp)
                rc = pr.code
                try:
                    self.body_result(n, pr, "%s [%d]" % (n["name"], it))
                except NodeFailed as e:
                    sys.stderr.write(read_bytes(err).decode(errors="replace"))
                    raise NodeFailed(msg("iter_failed", it, str(e)), e.code, e.timed_out, e.mem_limit)
            prev, cur = cur, nxt
            if not before:
                if cond():
                    break
                if it >= maxit:
                    reached = True
                    break
        if reached:
            if n.get("max_fail"):
                raise NodeFailed(msg("limit_error", maxit), 1)
            warn(msg("limit", n["name"], maxit))
        self.rc[n["id"]] = rc
        self.set_out(n, "out", cur)
        self.set_out(n, "err", err)

    def final_outputs(self):
        """Senza nodi Output, come "pipenode run": l'output dei nodi finali su stdout."""
        if any(n["type"] == "output" for n in PIPELINE["nodes"]):
            return
        used = {frm.rsplit(".", 1)[0] for frm in PIPELINE["edges"].values()}
        out = sys.stdout.buffer
        for i in sorted(PIPELINE["order"]):
            if i in used:
                continue
            for port in ("out", "true", "false"):
                path = self.data.get(i + "." + port)
                if path is not None:
                    out.write(read_bytes(path))
                    break
        out.flush()


def ascii_lower(s):
    return "".join(chr(ord(c) + 32) if "A" <= c <= "Z" else c for c in s)


def ok_codes(n):
    return n.get("ok_codes") or [0]


def attempt_scale(n, attempt):
    f = n.get("retry_factor") or 0
    return f ** (attempt - 1) if f > 0 and attempt > 1 else 1


def main():
    if sys.version_info < (3, 8):
        sys.stderr.write("Python 3.8 or later is required\n")
        return 2
    ap = argparse.ArgumentParser(description=PIPELINE["description"])
    ap.add_argument("--set", action="append", default=[], metavar="NAME=VALUE", help=MSG["help_set"])
    ap.add_argument("--dir", help=MSG["help_dir"])
    ap.add_argument("-j", "--jobs", type=int, default=1, help=MSG["help_jobs"])
    args = ap.parse_args()
    for s in args.set:
        if "=" not in s:
            ap.error("--set " + s)
    try:
        runner = Runner(args)
        os.chdir(runner.dir)
        return runner.run()
    except NodeFailed as e:
        warn(str(e))
        return e.code if 0 < e.code < 256 else 1
    except KeyboardInterrupt:
        return 130


if __name__ == "__main__":
    sys.exit(main())
