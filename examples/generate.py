#!/usr/bin/env python3
# PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
#
# Genera gli esempi avanzati e bioinformatici, in italiano e in inglese, con
# la stessa struttura (cambiano solo nomi e commenti), e i loro dati sintetici.
# Generates the advanced and bioinformatics examples in Italian and English,
# with the same structure, and their synthetic data.
#
#   python3 examples/generate.py
import json
import math
import os
import random

HERE = os.path.dirname(os.path.abspath(__file__))


def tr(it, en):
    return {"it": it, "en": en}


def pick(v, lang):
    if isinstance(v, dict) and set(v) == {"it", "en"}:
        return v[lang]
    return v


# ------------------------------------------------------------------ YAML

def q(s):
    return json.dumps(s, ensure_ascii=False)


def scalar(v):
    if isinstance(v, bool):
        return "true" if v else "false"
    if isinstance(v, (int, float)):
        return str(v)
    return q(v)


def flow(lst):
    return "[" + ", ".join(scalar(x) for x in lst) + "]"


def add_titles(p):
    """Inserisce un nodo sed '1i == titolo ==' davanti alle porte indicate in p["titles"]."""
    for port, text in p.get("titles", {}).items():
        src = [e for e in p["edges"] if e[1] == port][0]
        nid = "t_" + port.replace(".", "_")
        tgt = [n for n in p["nodes"] if n["id"] == port.split(".")[0]][0]
        srcn = [n for n in p["nodes"] if n["id"] == src[0].split(".")[0]][0]
        p["nodes"].insert(p["nodes"].index(tgt), {"id": nid, "type": "command", "label": tr("Titolo: " + text["it"], "Title: " + text["en"]),
                          "pos": [srcn["pos"][0] + 140, srcn["pos"][1] + 70], "program": "sed",
                          "args": [tr("1i == " + text["it"] + " ==", "1i == " + text["en"] + " ==")]})
        p["edges"][p["edges"].index(src)] = (src[0], nid + ".in")
        p["edges"].append((nid + ".out", port))


def node_rows(n):
    """Numero di righe di porte di un nodo, come nel canvas di PipeNode Studio."""
    t = n["type"]
    k = n.get("inputs", 1)
    ins = 0 if t == "input" else (k if t in ("merge", "logic", "command", "script", "repeat") else 1)
    outs = {"input": 1, "merge": 1, "logic": 1, "condition": 2, "output": 0}.get(t, 2)
    return max(1, ins, outs)


def auto_layout(p):
    """Dispone i nodi per colonne (profondità nel grafo) senza sovrapposizioni."""
    ids = [n["id"] for n in p["nodes"]]
    preds = {i: [] for i in ids}
    for a, b in p["edges"]:
        preds[b.split(".")[0]].append(a.split(".")[0])
    depth = {}

    def d(i):
        if i not in depth:
            depth[i] = 1 + max((d(x) for x in preds[i]), default=-1)
        return depth[i]
    for i in ids:
        d(i)
    byid = {n["id"]: n for n in p["nodes"]}
    ypos = {}
    for col in range(max(depth.values()) + 1):
        nodes = [i for i in ids if depth[i] == col]
        # ordine: baricentro dei predecessori, poi ordine nel file
        nodes.sort(key=lambda i: (sum(ypos[x] for x in preds[i]) / len(preds[i]) if preds[i] else ids.index(i) * 1000, ids.index(i)))
        y = 40
        for i in nodes:
            want = sum(ypos[x] for x in preds[i]) / len(preds[i]) if preds[i] else y
            y = max(y, want)
            byid[i]["pos"] = [40 + col * 290, int(y)]
            ypos[i] = y
            y += 80 + 22 * node_rows(byid[i]) + 40


def emit_pipeline(p, lang):
    out = []
    for line in pick(p["comment"], lang).strip().split("\n"):
        out.append("# " + line if line else "#")
    # formato 3 con nodi Ripeti o tentativi, 2 con ambienti conda dei nodi, altrimenti 1
    ver = 1
    if any(n.get("conda") for n in p["nodes"]):
        ver = 2
    if any(n["type"] == "repeat" or n.get("retries") for n in p["nodes"]):
        ver = 3
    if any(n["type"] == "foreach" and (n.get("split") in ("samplesheet", "groups") or n.get("batch")) for n in p["nodes"]):
        ver = 4
    out.append("pipenode: %d" % ver)
    out.append("name: " + q(pick(p["name"], lang)))
    if p.get("vars"):
        out.append("vars:")
        for v in p["vars"]:
            out.append("  - name: " + v["name"])
            out.append("    value: " + q(str(v["value"])))
            for k in ("min", "max", "step"):
                if k in v:
                    out.append("    %s: %s" % (k, v[k]))
    out.append("nodes:")
    for n in p["nodes"]:
        out.append("  - id: " + n["id"])
        out.append("    type: " + n["type"])
        out.append("    label: " + q(pick(n["label"], lang)))
        out.append("    pos: " + flow(n["pos"]))
        for k, v in n.items():
            if k in ("id", "type", "label", "pos", "code2"):
                continue
            v = pick(v, lang)
            if k == "code" and "code2" in n:
                v = v + pick(n["code2"], lang)
            if isinstance(v, list):
                out.append("    %s: %s" % (k, flow([pick(x, lang) for x in v])))
            elif isinstance(v, str) and "\n" in v:
                out.append("    %s: |" % k)
                for line in v.rstrip("\n").split("\n"):
                    out.append(("      " + line) if line else "")
            else:
                out.append("    %s: %s" % (k, scalar(v)))
    out.append("edges:")
    for a, b in p["edges"]:
        out.append("  - [%s, %s]" % (a, b))
    return "\n".join(out) + "\n"


def write(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8") as f:
        f.write(text)


# ------------------------------------------------------------------ dati: sistemi

def gen_access_log(rng):
    ips = ["192.0.2.%d" % i for i in range(10, 40)] + ["198.51.100.%d" % i for i in range(1, 15)] + ["203.0.113.%d" % i for i in (5, 7, 9, 77)]
    heavy = ["198.51.100.7", "192.0.2.15", "203.0.113.77"]
    paths = ["/", "/index.html", "/login", "/api/v1/items", "/api/v1/items/42", "/api/v1/orders", "/static/app.js",
             "/static/style.css", "/images/logo.png", "/search?q=pipeline", "/admin", "/health", "/api/v1/report"]
    agents = ["Mozilla/5.0 (X11; Linux x86_64)", "curl/8.5.0", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)", "Prometheus/2.51"]
    lines = []
    # carico giornaliero: picchi a metà mattina e nel primo pomeriggio
    weights = [2, 1, 1, 1, 1, 2, 4, 8, 14, 18, 17, 15, 12, 13, 16, 15, 12, 9, 7, 6, 5, 4, 3, 2]
    secs = sorted(h * 3600 + rng.randint(0, 3599) for h in rng.choices(range(24), weights, k=3000))
    for sec in secs:
        h, m, s = sec // 3600, sec // 60 % 60, sec % 60
        ip = rng.choice(heavy) if rng.random() < 0.25 else rng.choice(ips)
        path = rng.choice(paths)
        method = "POST" if path in ("/login", "/api/v1/orders") and rng.random() < 0.6 else "GET"
        st = rng.choices([200, 304, 301, 404, 403, 500, 502, 503], [70, 8, 3, 9, 2, 3, 2, 3])[0]
        # un guasto dell'API tra le 13 e le 14
        if 13 <= h < 14 and path.startswith("/api/v1/report"):
            st = rng.choice([500, 502, 503])
        size = 0 if st == 304 else rng.randint(200, 60000) if path.startswith(("/images", "/static")) else rng.randint(80, 9000)
        lines.append('%s - - [04/Dec/2026:%02d:%02d:%02d +0100] "%s %s HTTP/1.1" %d %d "-" "%s"' % (ip, h, m, s, method, path, st, size, rng.choice(agents)))
    return "\n".join(lines) + "\n"


def gen_auth_log(rng):
    users = ["root", "admin", "oracle", "test", "ubuntu", "backup", "git", "postgres"]
    attackers = ["203.0.113.5", "203.0.113.9", "198.51.100.23", "198.51.100.66", "192.0.2.200", "192.0.2.201", "10.20.0.8"]
    weights = [40, 25, 12, 7, 6, 3, 9]
    good = ["10.20.0.4", "10.20.0.5"]
    lines = []
    for i in range(1400):
        sec = i * 55 + rng.randint(0, 50)
        h, m, s = sec // 3600 % 24, sec // 60 % 60, sec % 60
        pid = rng.randint(1000, 60000)
        ts = "Dec  4 %02d:%02d:%02d srv01 sshd[%d]: " % (h, m, s, pid)
        r = rng.random()
        if r < 0.55:
            ip = rng.choices(attackers, weights)[0]
            lines.append(ts + "Failed password for %s from %s port %d ssh2" % (rng.choice(users), ip, rng.randint(1024, 65000)))
        elif r < 0.7:
            ip = rng.choices(attackers, weights)[0]
            lines.append(ts + "Invalid user %s from %s port %d" % (rng.choice(users) + str(rng.randint(1, 99)), ip, rng.randint(1024, 65000)))
        elif r < 0.85:
            lines.append(ts + "Accepted publickey for deploy from %s port %d ssh2: ED25519 SHA256:x" % (rng.choice(good), rng.randint(1024, 65000)))
        else:
            lines.append(ts + "pam_unix(sshd:session): session closed for user deploy")
    return "\n".join(lines) + "\n"


def gen_inventory(rng):
    hosts = ["web01", "web02", "web03", "db01", "db02", "cache01", "mq01", "build01", "build02", "ldap01", "ldap02", "mon01", "backup01", "proxy01"]
    osn = ["AlmaLinux 9.5", "Debian 13", "Ubuntu 24.04", "AlmaLinux 8.10"]
    inv = ["hostname,ip,os,owner"]
    for i, h in enumerate(hosts):
        inv.append("%s,10.10.%d.%d,%s,%s" % (h, i // 8 + 1, 10 + i, rng.choice(osn), rng.choice(["ops", "dev", "data"])))
    mon = ["hostname,status,last_seen"]
    monitored = [h for h in hosts if h not in ("build02", "backup01")] + ["old-web09", "test-vm3"]
    for h in monitored:
        st = rng.choices(["up", "down", "degraded"], [85, 8, 7])[0]
        name = h.upper() if h == "db02" else (" " + h if h == "ldap02" else h)
        mon.append("%s,%s,2026-12-04T%02d:%02d:00Z" % (name, st, rng.randint(6, 20), rng.randint(0, 59)))
    return "\n".join(inv) + "\n", "\n".join(mon) + "\n"


def gen_encoded_requests(rng):
    """Richieste HTTP con parametri codificati da uno a tre livelli (percent-encoding)."""
    from urllib.parse import quote
    clean = ["/index.html", "/search?q=pipeline+editor", "/api/v1/items?page=2", "/static/app.js", "/login?next=%2Fadmin",
             "/images/logo.png", "/api/v1/orders?status=open"]
    attacks = ["/download?file=../../etc/passwd", "/search?q=' OR 1=1--", "/page?id=<script>alert(1)</script>",
               "/static/../../../../etc/shadow", "/api/v1/items?sort=1;DROP TABLE items", "/view?tpl=..\\..\\windows\\win.ini"]
    lines = []
    for _ in range(60):
        if rng.random() < 0.7:
            lines.append(rng.choice(clean))
            continue
        a = rng.choice(attacks)
        path, _, query = a.partition("?")
        enc = query if query else path
        for _ in range(rng.choice([1, 2, 2, 3])):
            enc = quote(enc, safe="=&+")
        lines.append(path + "?" + enc if query else enc)
    return "\n".join(lines) + "\n"


# ------------------------------------------------------------------ dati: biologia

def gen_genome(rng):
    contigs = [("chr1", 12000), ("chr2", 8000), ("plasmid1", 3000)]
    seqs = {}
    for name, ln in contigs:
        s = []
        for i in range(ln):
            # regioni ricche di GC a metà del cromosoma 1 e all'inizio del plasmide
            gc = 0.42
            if name == "chr1" and 5000 <= i < 6500:
                gc = 0.68
            if name == "plasmid1" and i < 800:
                gc = 0.25
            r = rng.random()
            s.append(rng.choice("GC") if r < gc else rng.choice("AT"))
        seqs[name] = "".join(s)
    fa = "".join(">%s synthetic contig\n%s\n" % (n, "\n".join(seqs[n][i:i + 60] for i in range(0, len(seqs[n]), 60))) for n, _ in contigs)
    return seqs, fa


def mutate(rng, s, rate):
    out = []
    for c in s:
        if rng.random() < rate:
            out.append(rng.choice([b for b in "ACGT" if b != c]))
        else:
            out.append(c)
    return "".join(out)


def gen_fastq(rng, seqs):
    names = list(seqs)
    recs = []
    for i in range(3000):
        name = rng.choices(names, [12, 8, 3])[0]
        g = seqs[name]
        ln = rng.randint(35, 150)
        pos = rng.randint(0, len(g) - ln)
        read = g[pos:pos + ln]
        bad = rng.random() < 0.12  # letture di bassa qualità
        if rng.random() < 0.5:
            read = read[::-1].translate(str.maketrans("ACGT", "TGCA"))
        read = mutate(rng, read, 0.04 if bad else 0.005)
        quals = []
        for j in range(ln):
            base = rng.randint(8, 22) if bad else rng.randint(28, 40)
            base -= j // 40  # la qualità cala verso la fine
            quals.append(chr(33 + max(2, base)))
        recs.append("@read%05d %s:%d\n%s\n+\n%s\n" % (i + 1, name, pos + 1, read, "".join(quals)))
    return "".join(recs)


def gen_sample_fastqs(rng, seqs):
    """FASTQ brevi di quattro campioni (due condizioni) e il samplesheet."""
    names = list(seqs)
    samples = [("A1", "ctrl", 0.05, "Control, replicate 1"), ("A2", "ctrl", 0.08, "Control, replicate 2"),
               ("B1", "treat", 0.25, "Treated, replicate 1"), ("B2", "treat", 0.30, "Treated \"batch 7\", replicate 2")]
    files = {}
    sheet = ["sample,condition,fastq,description"]
    for sid, cond, bad_rate, desc in samples:
        recs = []
        for i in range(400):
            g = seqs[rng.choice(names)]
            ln = rng.randint(50, 120)
            pos = rng.randint(0, len(g) - ln)
            read = g[pos:pos + ln]
            bad = rng.random() < bad_rate
            quals = "".join(chr(33 + (rng.randint(8, 22) if bad else rng.randint(28, 40))) for _ in range(ln))
            recs.append("@%s_%04d\n%s\n+\n%s\n" % (sid, i + 1, mutate(rng, read, 0.03 if bad else 0.005), quals))
        files["sample_%s.fastq" % sid] = "".join(recs)
        sheet.append('%s,%s,../data/sample_%s.fastq,"%s"' % (sid, cond, sid, desc.replace('"', '""')))
    files["samples.csv"] = "\n".join(sheet) + "\n"
    return files


def vcf_header(sample, seqs):
    h = ["##fileformat=VCFv4.2", "##source=PipeNode Studio synthetic data"]
    for n, s in seqs.items():
        h.append("##contig=<ID=%s,length=%d>" % (n, len(s)))
    h.append('##INFO=<ID=DP,Number=1,Type=Integer,Description="Total depth">')
    h.append('##FORMAT=<ID=GT,Number=1,Type=String,Description="Genotype">')
    h.append("#CHROM\tPOS\tID\tREF\tALT\tQUAL\tFILTER\tINFO\tFORMAT\t" + sample)
    return "\n".join(h) + "\n"


def gen_vcfs(rng, seqs):
    names = list(seqs)
    pool = []
    used = set()
    while len(pool) < 140:
        c = rng.choices(names, [12, 8, 3])[0]
        p = rng.randint(10, len(seqs[c]) - 10)
        if (c, p) in used:
            continue
        used.add((c, p))
        ref = seqs[c][p - 1]
        r = rng.random()
        if r < 0.8:
            alt = rng.choice([b for b in "ACGT" if b != ref])
        elif r < 0.9:  # inserzione
            alt = ref + "".join(rng.choice("ACGT") for _ in range(rng.randint(1, 4)))
        else:  # delezione
            k = rng.randint(1, 4)
            ref = seqs[c][p - 1:p - 1 + k + 1]
            alt = ref[0]
        pool.append((c, p, ref, alt))
    order = {n: i for i, n in enumerate(names)}
    out = {}
    for sample, keep in (("sampleA", 0.75), ("sampleB", 0.65)):
        recs = []
        for v in pool:
            if rng.random() > keep:
                continue
            qual = round(rng.uniform(5, 99), 1)
            dp = rng.randint(3, 80)
            gt = rng.choice(["0/1", "1/1", "0/1"])
            recs.append((order[v[0]], v[1], "%s\t%d\t.\t%s\t%s\t%s\tPASS\tDP=%d\tGT\t%s" % (v[0], v[1], v[2], v[3], qual, dp, gt)))
        recs.sort()
        out[sample] = vcf_header(sample, seqs) + "\n".join(r[2] for r in recs) + "\n"
    return out


def gen_gff(rng, seqs):
    lines = ["##gff-version 3"]
    for n, s in seqs.items():
        lines.append("##sequence-region %s 1 %d" % (n, len(s)))
    gid = 0
    for n, s in seqs.items():
        pos = 200
        while pos < len(s) - 900:
            gid += 1
            ln = rng.randint(400, 1500)
            end = min(pos + ln, len(s) - 50)
            strand = rng.choice("+-")
            name = "dp%s%03d" % ({"chr1": "A", "chr2": "B"}.get(n, "P"), gid)
            lines.append("%s\tsynthetic\tgene\t%d\t%d\t.\t%s\t.\tID=gene%03d;Name=%s" % (n, pos, end, strand, gid, name))
            lines.append("%s\tsynthetic\tCDS\t%d\t%d\t.\t%s\t0\tParent=gene%03d" % (n, pos, end, strand, gid))
            pos = end + rng.randint(150, 900)
    return "\n".join(lines) + "\n"


AA = "ACDEFGHIKLMNPQRSTVWY"
AAF = [8.3, 1.4, 5.5, 6.8, 3.9, 7.1, 2.3, 5.9, 5.8, 9.7, 2.4, 4.1, 4.7, 3.9, 5.3, 6.6, 5.4, 6.9, 1.1, 2.9]


def tryptic(seq):
    peps, cur = [], ""
    for i, a in enumerate(seq):
        cur += a
        if a in "KR" and (i + 1 == len(seq) or seq[i + 1] != "P"):
            peps.append(cur)
            cur = ""
    if cur:
        peps.append(cur)
    return peps


def gen_proteomics(rng):
    prots = []
    for i in range(40):
        ln = rng.randint(150, 600)
        seq = "M" + "".join(rng.choices(AA, AAF, k=ln - 1))
        prots.append(("DP%04d" % (i + 1), "PROT%d" % (i + 1), seq))
    fa = "".join(">dp|%s|%s Synthetic protein %d OS=Exemplum datapipi\n%s\n" % (acc, name, i + 1, "\n".join(seq[j:j + 60] for j in range(0, len(seq), 60)))
                 for i, (acc, name, seq) in enumerate(prots))
    rows = ["psm_id\tpeptide\tprotein\tscore\tqvalue\tcharge\tintensity\tsample"]
    k = 0
    for idx, (acc, name, seq) in enumerate(prots):
        peps = [p for p in tryptic(seq) if 7 <= len(p) <= 30]
        presentA = idx < 30
        presentB = 6 <= idx < 36
        change = 2 ** rng.uniform(-3, 3) if idx % 5 == 0 else 2 ** rng.uniform(-0.4, 0.4)
        base = 10 ** rng.uniform(5, 7)
        for sample, present, fold in (("A", presentA, 1.0), ("B", presentB, change)):
            if not present:
                continue
            for p in rng.sample(peps, min(len(peps), rng.randint(1, 7))):
                k += 1
                qv = rng.choice([0.0001, 0.001, 0.003, 0.008, 0.02, 0.05]) if rng.random() < 0.25 else round(rng.uniform(0, 0.009), 4)
                inten = int(base * fold * rng.uniform(0.5, 1.5))
                rows.append("psm%05d\t%s\t%s\t%.1f\t%.4f\t%d\t%d\t%s" % (k, p, acc, rng.uniform(20, 120), qv, rng.choice([2, 2, 3]), inten, sample))
    for i in range(60):  # decoy
        k += 1
        fake = "".join(rng.choices(AA, AAF, k=rng.randint(8, 20))) + "K"
        rows.append("psm%05d\t%s\tDECOY_DP%04d\t%.1f\t%.4f\t2\t%d\t%s" % (k, fake, rng.randint(1, 40), rng.uniform(5, 40), rng.uniform(0.01, 0.4), rng.randint(10000, 900000), rng.choice("AB")))
    return fa, "\n".join(rows) + "\n"


PROTEIN_QUANT = r'''#!/usr/bin/env python3
# PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
# Example: protein-level quantification from a PSM table (pandas).
# Esempio: quantificazione a livello di proteina da una tabella di PSM (pandas).
# Reads the PSM table on stdin, writes protein, intensity A and B, log2(B/A).
import argparse
import sys

import numpy as np
import pandas as pd

ap = argparse.ArgumentParser()
ap.add_argument("--min-psm", type=int, default=2)
args = ap.parse_args()

psm = pd.read_csv(sys.stdin, sep="\t")
counts = psm.groupby(["protein", "sample"]).size().unstack(fill_value=0)
inten = psm.groupby(["protein", "sample"])["intensity"].sum().unstack(fill_value=0)
for s in ("A", "B"):
    if s not in inten:
        inten[s] = 0
        counts[s] = 0
ok = (counts["A"] >= args.min_psm) & (counts["B"] >= args.min_psm)
t = inten[ok].copy()
t["log2FC"] = np.log2(t["B"] / t["A"]).round(2)
t = t.sort_values("log2FC")
t.index.name = "protein"
out = t[["A", "B", "log2FC"]].astype({"A": "int64", "B": "int64"})
out.to_csv(sys.stdout, sep="\t")
'''

# ------------------------------------------------------------------ pipeline: sistemi

ADV = []

ADV.append({"file": tr("traffico-web.pipe.yaml", "web-traffic.pipe.yaml"),
 "comment": tr("""PipeNode Studio — esempio avanzato: rapporto sul traffico di un server web (log nginx).
Codici di stato, errori 5xx con soglia, IP per traffico e richieste per ora,
riuniti in un unico rapporto. Il log contiene dati sintetici.""", """PipeNode Studio — advanced example: traffic report of a web server (nginx log).
Status codes, 5xx errors with a threshold, IPs by traffic and requests per hour,
joined into one report. The log contains synthetic data."""),
 "name": tr("Rapporto traffico web", "Web traffic report"),
 "vars": [{"name": "max_5xx", "value": 40, "min": 1, "max": 500, "step": 5}, {"name": "top", "value": 5, "min": 1, "max": 50, "step": 1}],
 "nodes": [
  {"id": "log", "type": "input", "label": "access.log", "pos": [40, 300], "source": "file", "path": "../data/access.log"},
  {"id": "status", "type": "script", "label": tr("Codici di stato", "Status codes"), "pos": [320, 40], "lang": "sh", "flags": ["full_input"],
   "code": "awk '{print $9}' | sort | uniq -c | sort -k1,1nr -k2,2 | awk '{printf \"%-5s %8d\\n\", $2, $1}' | sed '1i == HTTP status =='\n"},
  {"id": "err", "type": "command", "label": tr("Errori 5xx", "5xx errors"), "pos": [320, 230], "program": "grep", "args": ["-E", "\" 5[0-9][0-9] "], "ok_codes": [0, 1]},
  {"id": "many", "type": "condition", "label": tr("Troppi errori?", "Too many errors?"), "pos": [600, 230], "test": "lines", "op": ">", "value": "{var:max_5xx}"},
  {"id": "alert", "type": "script", "label": tr("Allarme: URL in errore", "Alert: failing URLs"), "pos": [880, 170], "lang": "sh", "flags": ["full_input"],
   "code": "awk '{print $7}' | sort | uniq -c | sort -k1,1nr -k2,2 | head -n \"$1\" |\n  sed \"1i == $(echo \"$2\") ==\"\n", "args": ["{var:top}", tr("ALLARME: errori 5xx oltre la soglia, URL principali", "ALERT: 5xx errors above the threshold, top URLs")]},
  {"id": "fine", "type": "command", "label": tr("Errori nella norma", "Errors within threshold"), "pos": [880, 300], "program": "echo", "args": [tr("== Errori 5xx nella norma ==", "== 5xx errors within the threshold ==")], "input": "none"},
  {"id": "verdict", "type": "merge", "label": tr("Esito 5xx", "5xx verdict"), "pos": [1160, 230], "mode": "first", "inputs": 2},
  {"id": "bytes", "type": "script", "label": tr("Traffico per IP", "Traffic per IP"), "pos": [320, 420], "lang": "sh", "flags": ["full_input"],
   "code": "awk '{b[$1] += $10} END {for (i in b) printf \"%s %d\\n\", i, b[i]}' |\n  sort -k2,2nr -k1,1 | head -n \"$1\" | sed '1i == Top IP (bytes) =='\n", "args": ["{var:top}"]},
  {"id": "hourly", "type": "script", "label": tr("Richieste per ora", "Requests per hour"), "pos": [320, 560], "lang": "python", "flags": ["full_input"],
   "code": tr("""TITLE = "Richieste per ora"
""", """TITLE = "Requests per hour"
"""), "code2": """import re
import sys
from collections import Counter

hours = Counter()
for line in sys.stdin:
    m = re.search(r"\\[\\d+/\\w+/\\d+:(\\d\\d):", line)
    if m:
        hours[m.group(1)] += 1
top = max(hours.values()) if hours else 1
print("== %s ==" % TITLE)
for h in sorted(hours):
    print("%s:00 %6d %s" % (h, hours[h], "#" * round(40 * hours[h] / top)))
"""},
  {"id": "report", "type": "merge", "label": tr("Rapporto", "Report"), "pos": [1440, 300], "mode": "concat", "inputs": 4},
  {"id": "out", "type": "output", "label": tr("Salva rapporto", "Save report"), "pos": [1720, 300], "path": "{dir}/results/web-report.txt"},
 ],
 "edges": [("log.out", "status.in"), ("log.out", "err.in"), ("err.out", "many.in"), ("many.true", "alert.in"), ("many.false", "fine.in"),
           ("alert.out", "verdict.in1"), ("fine.out", "verdict.in2"), ("log.out", "bytes.in"), ("log.out", "hourly.in"),
           ("status.out", "report.in1"), ("verdict.out", "report.in2"), ("bytes.out", "report.in3"), ("hourly.out", "report.in4"), ("report.out", "out.in")],
 "final": "report"})

ADV.append({"file": tr("correlazione-sicurezza.pipe.yaml", "security-correlation.pipe.yaml"),
 "comment": tr("""PipeNode Studio — esempio avanzato: correlazione tra gli accessi SSH falliti, la blocklist
del firewall e la allowlist con le porte logiche. Produce le regole nftables per gli
IP da bloccare e un rapporto. I dati sono sintetici.""", """PipeNode Studio — advanced example: correlation of failed SSH logins, the firewall blocklist
and the allowlist with logic gates. It produces the nftables rules for the IPs to
block and a report. The data are synthetic."""),
 "name": tr("Correlazione di sicurezza", "Security correlation"),
 "vars": [{"name": "min_fail", "value": 10, "min": 1, "max": 200, "step": 1}],
 "nodes": [
  {"id": "auth", "type": "input", "label": "auth.log", "pos": [40, 60], "source": "file", "path": "../data/auth.log"},
  {"id": "fw", "type": "input", "label": tr("Blocklist del firewall", "Firewall blocklist"), "pos": [40, 300], "source": "file", "path": "../data/firewall-blocklist.txt"},
  {"id": "allow", "type": "input", "label": "Allowlist", "pos": [40, 460], "source": "file", "path": "../data/allowlist.txt"},
  {"id": "fails", "type": "script", "label": tr("Fallimenti per IP", "Failures per IP"), "pos": [320, 60], "lang": "sh", "flags": ["full_input"],
   "code": "grep -E 'Failed password|Invalid user' | grep -oE 'from [0-9.]+' |\n  awk -v m=\"$1\" '{c[$2]++} END {for (i in c) if (c[i] >= m) printf \"%s %d\\n\", i, c[i]}' | sort\n", "args": ["{var:min_fail}"]},
  {"id": "toban", "type": "logic", "label": tr("Da bloccare", "To block"), "pos": [620, 60], "logic_op": "diff", "inputs": 3, "key": "regex", "key_regex": "[0-9]+(\\.[0-9]+){3}"},
  {"id": "known", "type": "logic", "label": tr("Già bloccati", "Already blocked"), "pos": [620, 260], "logic_op": "intersect", "inputs": 2, "key": "regex", "key_regex": "[0-9]+(\\.[0-9]+){3}"},
  {"id": "trusted", "type": "logic", "label": tr("Fidati con fallimenti", "Trusted with failures"), "pos": [620, 420], "logic_op": "intersect", "inputs": 2, "key": "regex", "key_regex": "[0-9]+(\\.[0-9]+){3}"},
  {"id": "any", "type": "condition", "label": tr("Nessuno da bloccare?", "Nothing to block?"), "pos": [900, 60], "test": "empty"},
  {"id": "rules", "type": "command", "label": tr("Regole nftables", "nftables rules"), "pos": [1180, 0], "program": "awk", "args": ["{print \"add element inet filter blocklist { \" $1 \" }\"}"]},
  {"id": "saverules", "type": "output", "label": tr("Salva regole", "Save rules"), "pos": [1460, 0], "path": "{dir}/results/ban-rules.nft"},
  {"id": "h1", "type": "command", "label": tr("Sezione: da bloccare", "Section: to block"), "pos": [1180, 130], "program": "sed", "args": ["1i == " ]},
  {"id": "h2", "type": "command", "label": tr("Sezione: già bloccati", "Section: already blocked"), "pos": [900, 260], "program": "sed", "args": ["1i == "]},
  {"id": "h3", "type": "command", "label": tr("Sezione: fidati", "Section: trusted"), "pos": [900, 420], "program": "sed", "args": ["1i == "]},
  {"id": "report", "type": "merge", "label": tr("Rapporto", "Report"), "pos": [1460, 260], "mode": "concat", "inputs": 3},
  {"id": "out", "type": "output", "label": tr("Salva rapporto", "Save report"), "pos": [1740, 260], "path": "{dir}/results/security-report.txt"},
 ],
 "edges": [("auth.out", "fails.in"), ("fails.out", "toban.in1"), ("fw.out", "toban.in2"), ("allow.out", "toban.in3"),
           ("fails.out", "known.in1"), ("fw.out", "known.in2"), ("fails.out", "trusted.in1"), ("allow.out", "trusted.in2"),
           ("toban.out", "any.in"), ("any.false", "rules.in"), ("rules.out", "saverules.in"), ("any.false", "h1.in"),
           ("known.out", "h2.in"), ("trusted.out", "h3.in"), ("h1.out", "report.in1"), ("h2.out", "report.in2"), ("h3.out", "report.in3"), ("report.out", "out.in")],
 "final": "report"})
# titoli delle sezioni (tradotti)
_sec = {"h1": tr("IP da bloccare (fallimenti)", "IPs to block (failures)"), "h2": tr("IP già nella blocklist", "IPs already in the blocklist"),
        "h3": tr("IP fidati con accessi falliti: verificare", "Trusted IPs with failed logins: check")}
for n in ADV[-1]["nodes"]:
    if n["id"] in _sec:
        n["args"] = [tr("1i == " + _sec[n["id"]]["it"] + " ==", "1i == " + _sec[n["id"]]["en"] + " ==")]

ADV.append({"file": tr("verifica-inventario.pipe.yaml", "inventory-check.pipe.yaml"),
 "comment": tr("""PipeNode Studio — esempio avanzato: confronto tra l'inventario dei server e il sistema di
monitoraggio con le porte logiche (chiave: il nome host, senza distinguere le
maiuscole e senza spazi). Il riepilogo JSON è prodotto da uno script Python.""", """PipeNode Studio — advanced example: comparison between the server inventory and the
monitoring system with logic gates (key: the host name, case-insensitive and trimmed).
The JSON summary is produced by a Python script."""),
 "name": tr("Verifica dell'inventario", "Inventory check"),
 "nodes": [
  {"id": "inv", "type": "input", "label": tr("Inventario (CSV)", "Inventory (CSV)"), "pos": [40, 60], "source": "file", "path": "../data/inventory.csv"},
  {"id": "mon", "type": "input", "label": tr("Monitoraggio (CSV)", "Monitoring (CSV)"), "pos": [40, 300], "source": "file", "path": "../data/monitoring.csv"},
  {"id": "invb", "type": "command", "label": tr("Senza intestazione", "Without header"), "pos": [320, 60], "program": "tail", "args": ["-n", "+2"]},
  {"id": "monb", "type": "command", "label": tr("Senza intestazione ", "Without header "), "pos": [320, 300], "program": "tail", "args": ["-n", "+2"]},
  {"id": "both", "type": "logic", "label": tr("Monitorati", "Monitored"), "pos": [620, 0], "logic_op": "intersect", "inputs": 2, "key": "fields", "key_fields": "1", "key_sep": ",", "ignore_case": True, "trim": True},
  {"id": "missing", "type": "logic", "label": tr("Non monitorati", "Not monitored"), "pos": [620, 160], "logic_op": "diff", "inputs": 2, "key": "fields", "key_fields": "1", "key_sep": ",", "ignore_case": True, "trim": True},
  {"id": "stale", "type": "logic", "label": tr("Fuori inventario", "Not in inventory"), "pos": [620, 320], "logic_op": "diff", "inputs": 2, "key": "fields", "key_fields": "1", "key_sep": ",", "ignore_case": True, "trim": True},
  {"id": "down", "type": "command", "label": tr("Non attivi", "Not up"), "pos": [620, 480], "program": "awk", "args": ["-F", ",", "$2 != \"up\""]},
  {"id": "summary", "type": "script", "label": tr("Riepilogo JSON", "JSON summary"), "pos": [920, 220], "lang": "python", "input": "none", "inputs": 4,
   "args": ["{in}", "{in2}", "{in3}", "{in4}"],
   "code": """import json
import sys

def rows(path):
    with open(path) as f:
        return [l.rstrip("\\n").split(",") for l in f if l.strip()]

monitored, missing, stale, down = (rows(p) for p in sys.argv[1:5])
print(json.dumps({
    "monitored": len(monitored),
    "not_monitored": sorted(r[0] for r in missing),
    "not_in_inventory": sorted(r[0].strip().lower() for r in stale),
    "not_up": {r[0].strip().lower(): r[1] for r in down},
}, indent=2, sort_keys=True))
"""},
  {"id": "out", "type": "output", "label": tr("Salva riepilogo", "Save summary"), "pos": [1200, 220], "path": "{dir}/results/inventory-summary.json"},
 ],
 "edges": [("inv.out", "invb.in"), ("mon.out", "monb.in"), ("invb.out", "both.in1"), ("monb.out", "both.in2"), ("invb.out", "missing.in1"), ("monb.out", "missing.in2"),
           ("monb.out", "stale.in1"), ("invb.out", "stale.in2"), ("monb.out", "down.in"),
           ("both.out", "summary.in"), ("missing.out", "summary.in2"), ("stale.out", "summary.in3"), ("down.out", "summary.in4"), ("summary.out", "out.in")],
 "final": "summary"})

ADV.append({"file": tr("spazio-dischi.pipe.yaml", "disk-usage.pipe.yaml"),
 "comment": tr("""PipeNode Studio — esempio avanzato: input generato da un comando (df) e soglia regolabile.
Il risultato dipende dalla macchina: il nodo di input è marcato non deterministico.""", """PipeNode Studio — advanced example: input generated by a command (df) and an adjustable threshold.
The result depends on the machine: the input node is marked nondeterministic."""),
 "name": tr("Spazio sui dischi", "Disk usage"),
 "vars": [{"name": "threshold", "value": 80, "min": 10, "max": 100, "step": 5}],
 "nodes": [
  {"id": "df", "type": "input", "label": "df -P -k", "pos": [40, 120], "source": "command", "program": "df", "args": ["-P", "-k"], "flags": ["nondeterministic"]},
  {"id": "full", "type": "command", "label": tr("Oltre la soglia", "Above the threshold"), "pos": [320, 120], "program": "awk",
   "args": ["-v", "t={var:threshold}", "NR > 1 { p = $5; sub(/%/, \"\", p); if (p + 0 >= t) printf \"%-30s %4s%%  %s\\n\", $6, p, $1 }"]},
  {"id": "ok", "type": "condition", "label": tr("Tutto sotto la soglia?", "All below the threshold?"), "pos": [600, 120], "test": "empty"},
  {"id": "good", "type": "command", "label": tr("Nessun problema", "No problems"), "pos": [880, 40], "program": "echo", "args": [tr("Tutti i filesystem sono sotto la soglia.", "All the filesystems are below the threshold.")], "input": "none"},
  {"id": "bad", "type": "command", "label": tr("Allarme", "Alert"), "pos": [880, 200], "program": "sed", "args": [tr("1i Filesystem oltre la soglia:", "1i Filesystems above the threshold:")]},
  {"id": "res", "type": "merge", "label": tr("Esito", "Result"), "pos": [1160, 120], "mode": "first", "inputs": 2},
 ],
 "edges": [("df.out", "full.in"), ("full.out", "ok.in"), ("ok.true", "good.in"), ("ok.false", "bad.in"), ("good.out", "res.in1"), ("bad.out", "res.in2")],
 "final": None})

# ------------------------------------------------------------------ pipeline: biologia

ADV.append({"file": tr("decodifica-url.pipe.yaml", "url-decoding.pipe.yaml"),
 "comment": tr("""PipeNode Studio — esempio avanzato: decodifica ripetuta di richieste HTTP codificate più volte
(percent-encoding a più livelli, una tecnica comune per eludere i filtri). Il nodo Ripeti
decodifica un livello per giro finché i dati non cambiano più (convergenza), poi un filtro
individua path traversal, SQL injection e XSS. Dati sintetici.""", """PipeNode Studio — advanced example: repeated decoding of HTTP requests encoded several times
(multi-level percent-encoding, a common technique to evade filters). The Repeat node decodes
one level per iteration until the data no longer change (convergence), then a filter finds
path traversal, SQL injection and XSS. Synthetic data."""),
 "name": tr("Decodifica ripetuta degli URL", "Repeated URL decoding"),
 "nodes": [
  {"id": "req", "type": "input", "label": tr("Richieste (path e query)", "Requests (path and query)"), "pos": [40, 160], "source": "file", "path": "../data/encoded-requests.txt"},
  {"id": "dec", "type": "repeat", "label": tr("Decodifica fino alla convergenza", "Decode until convergence"), "pos": [320, 160],
   "body": "script", "lang": "python", "test": "converged", "max_iter": 8,
   "code": tr("""import sys
from urllib.parse import unquote

# un livello di percent-encoding per giro
for line in sys.stdin:
    sys.stdout.write(unquote(line))
""", """import sys
from urllib.parse import unquote

# one level of percent-encoding per iteration
for line in sys.stdin:
    sys.stdout.write(unquote(line))
""")},
  {"id": "attacks", "type": "command", "label": tr("Richieste sospette", "Suspicious requests"), "pos": [600, 160], "program": "grep",
   "args": ["-E", "-i", "\\.\\.[/\\\\]|' or |;drop |<script"], "ok_codes": [0, 1]},
  {"id": "count", "type": "command", "label": tr("Conteggio per tipo", "Count per type"), "pos": [880, 160], "program": "awk",
   "args": ["{ t = tolower($0) ~ /<script/ ? \"xss\" : tolower($0) ~ /( or |;drop )/ ? \"sqli\" : \"traversal\"; c[t]++ } END { for (k in c) print k \"\\t\" c[k] }"]},
  {"id": "report", "type": "merge", "label": tr("Rapporto", "Report"), "pos": [1160, 160], "mode": "concat", "inputs": 2},
  {"id": "out", "type": "output", "label": tr("Salva rapporto", "Save report"), "pos": [1440, 160], "path": "{dir}/results/decoded-attacks.txt"},
 ],
 "edges": [("req.out", "dec.in"), ("dec.out", "attacks.in"), ("attacks.out", "count.in"), ("count.out", "report.in1"), ("attacks.out", "report.in2"), ("report.out", "out.in")],
 "titles": {"report.in1": tr("Richieste sospette per tipo", "Suspicious requests by type"), "report.in2": tr("Richieste decodificate", "Decoded requests")},
 "final": "report"})

ENVF = "../environment.yml"  # ambiente conda dei nodi (lockfile accanto)
BIO = []

BIO.append({"file": tr("qc-fastq.pipe.yaml", "fastq-qc.pipe.yaml"),
 "comment": tr("""PipeNode Studio — esempio bioinformatico: controllo di qualità di letture FASTQ con seqkit
(ambiente conda dei nodi da environment.yml, creato da PipeNode Studio e fissato dal lockfile). Filtra per lunghezza e
qualità media, confronta le statistiche prima e dopo, verifica la quota di letture
conservate e calcola la distribuzione del GC. Dati sintetici.""", """PipeNode Studio — bioinformatics example: quality control of FASTQ reads with seqkit
(conda environment of the nodes from environment.yml, created by PipeNode Studio and pinned by the lockfile). Filters by length and
average quality, compares the statistics before and after, checks the share of reads
kept and computes the GC distribution. Synthetic data."""),
 "name": tr("Controllo qualità FASTQ", "FASTQ quality control"),
 "vars": [{"name": "min_len", "value": 50, "min": 20, "max": 150, "step": 5},
          {"name": "min_qual", "value": 20, "min": 5, "max": 40, "step": 1}, {"name": "min_kept", "value": 70, "min": 10, "max": 100, "step": 5}],
 "nodes": [
  {"id": "reads", "type": "input", "label": "reads.fastq", "pos": [40, 200], "source": "file", "path": "../data/reads.fastq"},
  {"id": "raw", "type": "command", "label": tr("Statistiche (grezze)", "Statistics (raw)"), "pos": [320, 40], "program": "seqkit", "conda": ENVF, "args": ["stats", "-T", "-a"], "flags": ["full_input"]},
  {"id": "filt", "type": "command", "label": tr("Filtro lunghezza e qualità", "Length and quality filter"), "pos": [320, 220], "program": "seqkit", "conda": ENVF,
   "args": ["seq", "-m", "{var:min_len}", "-Q", "{var:min_qual}"]},
  {"id": "fstats", "type": "command", "label": tr("Statistiche (filtrate)", "Statistics (filtered)"), "pos": [600, 120], "program": "seqkit", "conda": ENVF, "args": ["stats", "-T", "-a"], "flags": ["full_input"]},
  {"id": "stats", "type": "merge", "label": tr("Prima e dopo", "Before and after"), "pos": [880, 60], "mode": "concat", "inputs": 2},
  {"id": "kept", "type": "script", "label": tr("Letture conservate", "Reads kept"), "pos": [1160, 60], "lang": "python", "flags": ["full_input"],
   "code": """import sys

rows = [l.rstrip("\\n").split("\\t") for l in sys.stdin if l.strip()]
head = rows[0]
data = [dict(zip(head, r)) for r in rows if r[0] != "file"]
raw, filt = data[0], data[1]
pct = 100 * int(filt["num_seqs"]) / int(raw["num_seqs"])
print("kept_pct\\t%.1f" % pct)
for k in ("num_seqs", "sum_len", "avg_len", "Q20(%)", "Q30(%)", "GC(%)"):
    print("%s\\t%s\\t%s" % (k, raw[k], filt[k]))
"""},
  {"id": "low", "type": "condition", "label": tr("Conservate sotto la soglia?", "Kept below the threshold?"), "pos": [1440, 60], "test": "command", "program": "awk",
   "args": ["-v", "m={var:min_kept}", "NR == 1 { exit !($2 < m) }"]},
  {"id": "warn", "type": "command", "label": tr("Avviso", "Warning"), "pos": [1720, 0], "program": "sed", "args": [tr("1i ATTENZIONE: il filtro scarta troppe letture", "1i WARNING: the filter discards too many reads")]},
  {"id": "good", "type": "command", "label": tr("Filtro accettabile", "Filter acceptable"), "pos": [1720, 130], "program": "sed", "args": [tr("1i Filtro di qualità accettabile", "1i Quality filter acceptable")]},
  {"id": "verdict", "type": "merge", "label": tr("Esito", "Verdict"), "pos": [2000, 60], "mode": "first", "inputs": 2},
  {"id": "gc", "type": "command", "label": tr("GC e lunghezza per lettura", "GC and length per read"), "pos": [600, 320], "program": "seqkit", "conda": ENVF, "args": ["fx2tab", "-n", "-i", "-l", "-g"]},
  {"id": "hist", "type": "script", "label": tr("Distribuzione del GC", "GC distribution"), "pos": [880, 320], "lang": "python", "flags": ["full_input"],
   "code": """import sys
from collections import Counter

bins, n = Counter(), 0
for line in sys.stdin:
    f = line.split("\\t")
    if len(f) >= 3:
        bins[int(float(f[2]) // 5 * 5)] += 1
        n += 1
print("GC(%)    reads")
top = max(bins.values()) if bins else 1
for b in sorted(bins):
    print("%3d-%-3d %6d %s" % (b, b + 4, bins[b], "#" * round(30 * bins[b] / top)))
"""},
  {"id": "report", "type": "merge", "label": tr("Rapporto", "Report"), "pos": [2280, 200], "mode": "concat", "inputs": 3},
  {"id": "outr", "type": "output", "label": tr("Salva rapporto", "Save report"), "pos": [2560, 200], "path": "{dir}/results/fastq-qc-report.txt"},
  {"id": "outq", "type": "output", "label": tr("Salva letture filtrate", "Save filtered reads"), "pos": [600, 460], "path": "{dir}/results/reads.filtered.fastq"},
 ],
 "edges": [("reads.out", "raw.in"), ("reads.out", "filt.in"), ("filt.out", "fstats.in"), ("raw.out", "stats.in1"), ("fstats.out", "stats.in2"),
           ("stats.out", "kept.in"), ("kept.out", "low.in"), ("low.true", "warn.in"), ("low.false", "good.in"), ("warn.out", "verdict.in1"), ("good.out", "verdict.in2"),
           ("filt.out", "gc.in"), ("gc.out", "hist.in"), ("verdict.out", "report.in1"), ("stats.out", "report.in2"), ("hist.out", "report.in3"),
           ("report.out", "outr.in"), ("filt.out", "outq.in")],
 "titles": {"report.in2": tr("Statistiche seqkit prima e dopo il filtro", "seqkit statistics before and after the filter"), "report.in3": tr("Distribuzione del GC delle letture filtrate", "GC distribution of the filtered reads")},
 "final": "report"})

QUERY = "%CHROM:%POS:%REF:%ALT\\t%QUAL\\t%INFO/DP\\n"
BIO.append({"file": tr("confronto-varianti.pipe.yaml", "variant-comparison.pipe.yaml"),
 "comment": tr("""PipeNode Studio — esempio bioinformatico: confronto delle varianti di due campioni (VCF) con
bcftools e le porte logiche (varianti comuni, esclusive di A e di B), annotazione con
i geni del GFF3 (script Python con due ingressi) e statistiche bcftools di tutti i VCF
della cartella con "Per ogni". Ambiente conda dei nodi: environment.yml. Dati sintetici.""", """PipeNode Studio — bioinformatics example: comparison of the variants of two samples (VCF) with
bcftools and logic gates (shared variants, private to A and to B), annotation with the
genes of the GFF3 (Python script with two inputs) and bcftools statistics of all the
VCF files of the folder with "For each". conda environment of the nodes: environment.yml. Synthetic data."""),
 "name": tr("Confronto delle varianti", "Variant comparison"),
 "vars": [{"name": "min_qual", "value": 30, "min": 0, "max": 99, "step": 5}, {"name": "min_dp", "value": 10, "min": 1, "max": 80, "step": 1}],
 "nodes": [
  {"id": "a", "type": "input", "label": "sampleA.vcf", "pos": [40, 40], "source": "file", "path": "../data/sampleA.vcf"},
  {"id": "b", "type": "input", "label": "sampleB.vcf", "pos": [40, 260], "source": "file", "path": "../data/sampleB.vcf"},
  {"id": "genes", "type": "input", "label": "genes.gff3", "pos": [40, 480], "source": "file", "path": "../data/genes.gff3"},
  {"id": "fa", "type": "command", "label": tr("Filtro A", "Filter A"), "pos": [320, 40], "program": "bcftools", "conda": ENVF, "args": ["view", "-i", "QUAL>={var:min_qual} && INFO/DP>={var:min_dp}", "-"]},
  {"id": "fb", "type": "command", "label": tr("Filtro B", "Filter B"), "pos": [320, 260], "program": "bcftools", "conda": ENVF, "args": ["view", "-i", "QUAL>={var:min_qual} && INFO/DP>={var:min_dp}", "-"]},
  {"id": "qa", "type": "command", "label": tr("Tabella A", "Table A"), "pos": [600, 40], "program": "bcftools", "conda": ENVF, "args": ["query", "-f", QUERY, "-"]},
  {"id": "qb", "type": "command", "label": tr("Tabella B", "Table B"), "pos": [600, 260], "program": "bcftools", "conda": ENVF, "args": ["query", "-f", QUERY, "-"]},
  {"id": "shared", "type": "logic", "label": tr("Comuni", "Shared"), "pos": [880, 0], "logic_op": "intersect", "inputs": 2, "key": "fields", "key_fields": "1", "key_sep": "\t"},
  {"id": "onlya", "type": "logic", "label": tr("Solo A", "Only A"), "pos": [880, 150], "logic_op": "diff", "inputs": 2, "key": "fields", "key_fields": "1", "key_sep": "\t"},
  {"id": "onlyb", "type": "logic", "label": tr("Solo B", "Only B"), "pos": [880, 300], "logic_op": "diff", "inputs": 2, "key": "fields", "key_fields": "1", "key_sep": "\t"},
  {"id": "counts", "type": "script", "label": tr("Conteggi SNV/indel", "SNV/indel counts"), "pos": [1160, 150], "lang": "python", "input": "none", "inputs": 3,
   "args": ["{in}", "{in2}", "{in3}"],
   "code": """import sys

print("set\\tvariants\\tSNV\\tindel")
for name, path in zip(("shared", "only_A", "only_B"), sys.argv[1:4]):
    snv = indel = 0
    for line in open(path):
        chrom, pos, ref, alt = line.split("\\t")[0].split(":")
        if len(ref) == 1 and len(alt) == 1:
            snv += 1
        else:
            indel += 1
    print("%s\\t%d\\t%d\\t%d" % (name, snv + indel, snv, indel))
"""},
  {"id": "annot", "type": "script", "label": tr("Varianti comuni per gene", "Shared variants per gene"), "pos": [1160, 400], "lang": "python", "inputs": 2,
   "args": ["{in2}"],
   "code": """import sys

genes = []
for line in open(sys.argv[1]):
    f = line.rstrip("\\n").split("\\t")
    if len(f) == 9 and f[2] == "gene":
        name = dict(kv.split("=") for kv in f[8].split(";"))["Name"]
        genes.append((f[0], int(f[3]), int(f[4]), name))
hits = {}
intergenic = 0
for line in sys.stdin:
    chrom, pos = line.split(":")[:2]
    pos = int(pos)
    found = [g[3] for g in genes if g[0] == chrom and g[1] <= pos <= g[2]]
    for g in found:
        hits[g] = hits.get(g, 0) + 1
    intergenic += not found
print("gene\\tshared_variants")
for g in sorted(hits, key=lambda g: (-hits[g], g)):
    print("%s\\t%d" % (g, hits[g]))
print("intergenic\\t%d" % intergenic)
"""},
  {"id": "each", "type": "foreach", "label": tr("Statistiche di ogni VCF", "Statistics of every VCF"), "pos": [320, 600], "split": "files", "glob": "{dir}/../data/*.vcf",
   "body": "command", "program": "bcftools", "conda": ENVF, "args": ["stats", "{file}"], "input": "none", "workers": 2},
  {"id": "sn", "type": "command", "label": tr("Righe di riepilogo (SN)", "Summary lines (SN)"), "pos": [600, 600], "program": "awk", "args": ["-F", "\t", "$1 == \"ID\" {n = split($3, p, \"/\"); print \"== \" p[n] \" ==\"} $1 == \"SN\" && $3 ~ /records|SNPs|indels/ {print $3, $4}"]},
  {"id": "report", "type": "merge", "label": tr("Rapporto", "Report"), "pos": [1440, 300], "mode": "concat", "inputs": 3},
  {"id": "out", "type": "output", "label": tr("Salva rapporto", "Save report"), "pos": [1720, 300], "path": "{dir}/results/variant-report.tsv"},
 ],
 "edges": [("a.out", "fa.in"), ("b.out", "fb.in"), ("fa.out", "qa.in"), ("fb.out", "qb.in"), ("qa.out", "shared.in1"), ("qb.out", "shared.in2"),
           ("qa.out", "onlya.in1"), ("qb.out", "onlya.in2"), ("qb.out", "onlyb.in1"), ("qa.out", "onlyb.in2"),
           ("shared.out", "counts.in"), ("onlya.out", "counts.in2"), ("onlyb.out", "counts.in3"), ("shared.out", "annot.in"), ("genes.out", "annot.in2"),
           ("each.out", "sn.in"), ("counts.out", "report.in1"), ("annot.out", "report.in2"), ("sn.out", "report.in3"), ("report.out", "out.in")],
 "titles": {"report.in1": tr("Varianti per insieme", "Variants per set"), "report.in2": tr("Varianti comuni per gene", "Shared variants per gene"), "report.in3": tr("bcftools stats di ogni VCF", "bcftools stats of every VCF")},
 "final": "report"})

BIO.append({"file": tr("gc-genoma.pipe.yaml", "genome-gc.pipe.yaml"),
 "comment": tr("""PipeNode Studio — esempio bioinformatico: indice del genoma con samtools faidx (ingresso e
uscita su file), contenuto GC a finestre scorrevoli con seqkit e regioni anomale
(|z| oltre la soglia) in formato BED. Ambiente conda dei nodi: environment.yml. Dati sintetici.""", """PipeNode Studio — bioinformatics example: genome index with samtools faidx (input and output
as files), GC content in sliding windows with seqkit and anomalous regions (|z| above
the threshold) in BED format. conda environment of the nodes: environment.yml. Synthetic data."""),
 "name": tr("GC del genoma", "Genome GC"),
 "vars": [{"name": "win", "value": 500, "min": 100, "max": 5000, "step": 100},
          {"name": "step", "value": 250, "min": 50, "max": 5000, "step": 50}, {"name": "z", "value": 2.5, "min": 1, "max": 5, "step": 0.5}],
 "nodes": [
  {"id": "g", "type": "input", "label": "genome.fa", "pos": [40, 160], "source": "file", "path": "../data/genome.fa"},
  {"id": "fai", "type": "command", "label": "samtools faidx", "pos": [320, 40], "program": "samtools", "conda": ENVF, "args": ["faidx", "{in}", "--fai-idx", "{out}"], "input": "file", "output": "file"},
  {"id": "len", "type": "command", "label": tr("Lunghezza dei contig", "Contig lengths"), "pos": [600, 40], "program": "awk", "args": ["BEGIN {print \"contig\\tlength\"} {print $1 \"\\t\" $2}"]},
  {"id": "win", "type": "command", "label": tr("Finestre scorrevoli", "Sliding windows"), "pos": [320, 220], "program": "seqkit", "conda": ENVF, "args": ["sliding", "-W", "{var:win}", "-s", "{var:step}"]},
  {"id": "gcw", "type": "command", "label": tr("GC per finestra", "GC per window"), "pos": [600, 220], "program": "seqkit", "conda": ENVF, "args": ["fx2tab", "-n", "-i", "-g"]},
  {"id": "outl", "type": "script", "label": tr("Regioni anomale (BED)", "Anomalous regions (BED)"), "pos": [880, 220], "lang": "python", "flags": ["full_input"], "args": ["{var:z}"],
   "code": """import statistics
import sys

zmax = float(sys.argv[1])
wins = []
for line in sys.stdin:
    name, gc = line.rstrip("\\n").split("\\t")[:2]
    contig, rng = name.rsplit("_sliding:", 1)
    start, end = (int(x) for x in rng.split("-"))
    wins.append((contig, start - 1, end, float(gc)))
mean = statistics.mean(w[3] for w in wins)
sd = statistics.pstdev(w[3] for w in wins) or 1
for contig, start, end, gc in wins:
    z = (gc - mean) / sd
    if abs(z) > zmax:
        print("%s\\t%d\\t%d\\tGC=%.1f\\t%.2f" % (contig, start, end, gc, z))
"""},
  {"id": "none", "type": "condition", "label": tr("Nessuna anomalia?", "No anomalies?"), "pos": [1160, 220], "test": "empty"},
  {"id": "bed", "type": "output", "label": tr("Salva BED", "Save BED"), "pos": [1440, 300], "path": "{dir}/results/gc-outliers.bed"},
  {"id": "report", "type": "merge", "label": tr("Rapporto", "Report"), "pos": [1440, 100], "mode": "concat", "inputs": 2},
  {"id": "out", "type": "output", "label": tr("Salva rapporto", "Save report"), "pos": [1720, 100], "path": "{dir}/results/genome-report.tsv"},
 ],
 "edges": [("g.out", "fai.in"), ("fai.out", "len.in"), ("g.out", "win.in"), ("win.out", "gcw.in"), ("gcw.out", "outl.in"), ("outl.out", "none.in"),
           ("none.false", "bed.in"), ("len.out", "report.in1"), ("outl.out", "report.in2"), ("report.out", "out.in")],
 "titles": {"report.in1": tr("Contig (samtools faidx)", "Contigs (samtools faidx)"), "report.in2": tr("Finestre con GC anomalo (BED)", "Windows with anomalous GC (BED)")},
 "final": "report"})

BIO.append({"file": tr("gc-fondo.pipe.yaml", "gc-baseline.pipe.yaml"),
 "comment": tr("""PipeNode Studio — esempio bioinformatico: stima robusta del contenuto GC di fondo del genoma
con il sigma clipping iterativo. Il nodo Ripeti scarta a ogni giro le finestre con |z| oltre
la soglia, ricalcolando media e deviazione standard sulle finestre rimaste, finché nessuna
finestra viene più scartata. Le finestre escluse sono le regioni con GC anomalo. Il nodo
seqkit ha due tentativi in caso di esaurimento della memoria (codice 137), con limite di
memoria raddoppiato a ogni tentativo. Ambiente conda dei nodi: environment.yml. Dati sintetici.""",
 """PipeNode Studio — bioinformatics example: robust estimate of the baseline GC content of the
genome with iterative sigma clipping. At each iteration the Repeat node discards the windows
with |z| above the threshold, recomputing mean and standard deviation on the remaining
windows, until no window is discarded. The excluded windows are the regions with anomalous
GC. The seqkit node has two retries when it runs out of memory (code 137), with the memory
limit doubled at each attempt. conda environment of the nodes: environment.yml. Synthetic data."""),
 "name": tr("GC di fondo (sigma clipping iterativo)", "GC baseline (iterative sigma clipping)"),
 "vars": [{"name": "win", "value": 500, "min": 100, "max": 5000, "step": 100},
          {"name": "step", "value": 250, "min": 50, "max": 5000, "step": 50}, {"name": "k", "value": 2.5, "min": 1.5, "max": 5, "step": 0.5}],
 "nodes": [
  {"id": "g", "type": "input", "label": "genome.fa", "pos": [40, 160], "source": "file", "path": "../data/genome.fa"},
  {"id": "win", "type": "command", "label": tr("Finestre scorrevoli", "Sliding windows"), "pos": [320, 160], "program": "seqkit", "conda": ENVF,
   "args": ["sliding", "-W", "{var:win}", "-s", "{var:step}"], "mem_limit": 1024, "retries": 2, "retry_codes": [137], "retry_factor": 2},
  {"id": "gcw", "type": "command", "label": tr("GC per finestra", "GC per window"), "pos": [600, 160], "program": "seqkit", "conda": ENVF, "args": ["fx2tab", "-n", "-i", "-g"]},
  {"id": "bed", "type": "command", "label": tr("Finestre in BED con GC", "Windows as BED with GC"), "pos": [880, 160], "program": "awk",
   "args": ["-F", "\t", "{ n = split($1, a, \"_sliding:\"); split(a[2], r, \"-\"); printf \"%s\\t%d\\t%d\\t%s\\n\", a[1], r[1] - 1, r[2], $2 }"]},
  {"id": "clip", "type": "repeat", "label": tr("Sigma clipping", "Sigma clipping"), "pos": [1160, 160], "program": "awk", "test": "converged", "max_iter": 20,
   "args": ["-F", "\t", "-v", "k={var:k}",
            "{ l[NR] = $0; g[NR] = $4; s += $4; ss += $4 * $4 } END { if (NR == 0) exit; m = s / NR; sd = sqrt(ss / NR - m * m); if (sd == 0) sd = 1; for (i = 1; i <= NR; i++) { z = (g[i] - m) / sd; if (z <= k && z >= -k) print l[i] } }"]},
  {"id": "base", "type": "command", "label": tr("GC di fondo", "Baseline GC"), "pos": [1440, 60], "program": "awk",
   "args": ["-F", "\t", "{ s += $4; ss += $4 * $4 } END { m = s / NR; printf \"windows\\t%d\\nmean_gc\\t%.2f\\nsd_gc\\t%.2f\\n\", NR, m, sqrt(ss / NR - m * m) }"]},
  {"id": "excl", "type": "logic", "label": tr("Finestre escluse", "Excluded windows"), "pos": [1440, 240], "logic_op": "diff", "inputs": 2},
  {"id": "report", "type": "merge", "label": tr("Rapporto", "Report"), "pos": [1720, 160], "mode": "concat", "inputs": 2},
  {"id": "out", "type": "output", "label": tr("Salva rapporto", "Save report"), "pos": [2000, 160], "path": "{dir}/results/gc-baseline.tsv"},
 ],
 "edges": [("g.out", "win.in"), ("win.out", "gcw.in"), ("gcw.out", "bed.in"), ("bed.out", "clip.in"), ("clip.out", "base.in"),
           ("bed.out", "excl.in1"), ("clip.out", "excl.in2"), ("base.out", "report.in1"), ("excl.out", "report.in2"), ("report.out", "out.in")],
 "titles": {"report.in1": tr("GC di fondo (finestre conservate)", "Baseline GC (retained windows)"), "report.in2": tr("Finestre escluse (BED, GC %)", "Excluded windows (BED, GC %)")},
 "final": "report"})

BIO.append({"file": tr("proteomica.pipe.yaml", "proteomics.pipe.yaml"),
 "comment": tr("""PipeNode Studio — esempio di proteomica: filtro FDR di una tabella di PSM (escluse le decoy),
proteine identificate nei campioni A e B confrontate con le porte logiche,
quantificazione con pandas nell'ambiente conda dei nodi (scripts/protein_quant.py) e
copertura di sequenza dal FASTA delle proteine (digestione triptica in Python).
Dati sintetici.""", """PipeNode Studio — proteomics example: FDR filter of a PSM table (decoys excluded), proteins
identified in samples A and B compared with logic gates, quantification with pandas
in the nodes' conda environment (scripts/protein_quant.py) and sequence coverage from
the protein FASTA (tryptic digestion in Python). Synthetic data."""),
 "name": tr("Proteomica: identificazione e quantificazione", "Proteomics: identification and quantification"),
 "vars": [{"name": "fdr", "value": 0.01, "min": 0.001, "max": 0.1, "step": 0.001}, {"name": "min_psm", "value": 2, "min": 1, "max": 10, "step": 1}],
 "nodes": [
  {"id": "psm", "type": "input", "label": "psms.tsv", "pos": [40, 160], "source": "file", "path": "../data/psms.tsv"},
  {"id": "fasta", "type": "input", "label": "proteins.fasta", "pos": [40, 520], "source": "file", "path": "../data/proteins.fasta"},
  {"id": "filt", "type": "command", "label": tr("Filtro FDR", "FDR filter"), "pos": [320, 160], "program": "awk",
   "args": ["-F", "\t", "-v", "fdr={var:fdr}", "NR == 1 || ($5 <= fdr && $3 !~ /^DECOY_/)"]},
  {"id": "pa", "type": "command", "label": tr("Proteine in A", "Proteins in A"), "pos": [600, 40], "program": "awk",
   "args": ["-F", "\t", "-v", "m={var:min_psm}", "NR > 1 && $8 == \"A\" {c[$3]++} END {for (p in c) if (c[p] >= m) print p}"]},
  {"id": "pb", "type": "command", "label": tr("Proteine in B", "Proteins in B"), "pos": [600, 200], "program": "awk",
   "args": ["-F", "\t", "-v", "m={var:min_psm}", "NR > 1 && $8 == \"B\" {c[$3]++} END {for (p in c) if (c[p] >= m) print p}"]},
  {"id": "common", "type": "logic", "label": tr("In A e B", "In A and B"), "pos": [880, 0], "logic_op": "intersect", "inputs": 2},
  {"id": "onlya", "type": "logic", "label": tr("Solo in A", "Only in A"), "pos": [880, 140], "logic_op": "diff", "inputs": 2},
  {"id": "onlyb", "type": "logic", "label": tr("Solo in B", "Only in B"), "pos": [880, 280], "logic_op": "diff", "inputs": 2},
  {"id": "ident", "type": "script", "label": tr("Riepilogo identificazioni", "Identification summary"), "pos": [1160, 140], "lang": "sh", "input": "none", "inputs": 3,
   "args": ["{in}", "{in2}", "{in3}"],
   "code": "for f in \"$1\" \"$2\" \"$3\"; do sort \"$f\" | paste -sd ' ' -; done |\n  awk 'BEGIN {split(\"in_A_and_B only_A only_B\", n)} {print n[NR] \"\\t\" NF \"\\t\" $0}'\n"},
  {"id": "quant", "type": "command", "label": tr("Quantificazione (pandas)", "Quantification (pandas)"), "pos": [600, 380], "program": "python", "conda": ENVF,
   "args": ["{dir}/../scripts/protein_quant.py", "--min-psm", "{var:min_psm}"], "flags": ["full_input"]},
  {"id": "regulated", "type": "command", "label": tr("Variazione > 2x", "Change > 2x"), "pos": [880, 420], "program": "awk", "args": ["-F", "\t", "NR == 1 || $4 >= 1 || $4 <= -1"]},
  {"id": "cov", "type": "script", "label": tr("Copertura di sequenza", "Sequence coverage"), "pos": [600, 540], "lang": "python", "inputs": 2, "args": ["{in2}"],
   "code": """import csv
import sys

prot, acc = {}, None
for line in sys.stdin:
    line = line.strip()
    if line.startswith(">"):
        acc = line[1:].split("|")[1]
        prot[acc] = ""
    elif acc:
        prot[acc] += line
peps = {}
with open(sys.argv[1]) as f:
    for row in csv.DictReader(f, delimiter="\\t"):
        peps.setdefault(row["protein"], set()).add(row["peptide"])
print("protein\\tlength\\ttryptic_peptides\\tidentified_peptides\\tcoverage_pct")
for acc in sorted(peps):
    seq = prot.get(acc)
    if not seq:
        continue
    covered = [False] * len(seq)
    for p in peps[acc]:
        i = seq.find(p)
        while i >= 0:
            for j in range(i, i + len(p)):
                covered[j] = True
            i = seq.find(p, i + 1)
    tryptic, cur = 0, ""
    for i, a in enumerate(seq):
        cur += a
        if a in "KR" and (i + 1 == len(seq) or seq[i + 1] != "P"):
            tryptic += 7 <= len(cur) <= 30
            cur = ""
    print("%s\\t%d\\t%d\\t%d\\t%.1f" % (acc, len(seq), tryptic, len(peps[acc]), 100 * sum(covered) / len(seq)))
"""},
  {"id": "report", "type": "merge", "label": tr("Rapporto", "Report"), "pos": [1440, 300], "mode": "concat", "inputs": 3},
  {"id": "out", "type": "output", "label": tr("Salva rapporto", "Save report"), "pos": [1720, 300], "path": "{dir}/results/proteomics-report.tsv"},
 ],
 "edges": [("psm.out", "filt.in"), ("filt.out", "pa.in"), ("filt.out", "pb.in"), ("pa.out", "common.in1"), ("pb.out", "common.in2"),
           ("pa.out", "onlya.in1"), ("pb.out", "onlya.in2"), ("pb.out", "onlyb.in1"), ("pa.out", "onlyb.in2"),
           ("common.out", "ident.in"), ("onlya.out", "ident.in2"), ("onlyb.out", "ident.in3"), ("filt.out", "quant.in"), ("quant.out", "regulated.in"),
           ("fasta.out", "cov.in"), ("filt.out", "cov.in2"), ("ident.out", "report.in1"), ("regulated.out", "report.in2"), ("cov.out", "report.in3"), ("report.out", "out.in")],
 "titles": {"report.in1": tr("Proteine identificate", "Identified proteins"), "report.in2": tr("Proteine con variazione oltre 2x", "Proteins changing more than 2x"), "report.in3": tr("Copertura di sequenza", "Sequence coverage")},
 "final": "report"})

BIO.append({"file": tr("qc-campioni.pipe.yaml", "sample-qc.pipe.yaml"),
 "comment": tr("""PipeNode Studio — esempio bioinformatico: controllo qualità di più campioni descritti in un
samplesheet (samples.csv: campione, condizione, FASTQ, descrizione). Il nodo "Per ogni" elabora una
riga del samplesheet alla volta ({item} è il campione, {col:fastq} e {col:condition} sono i campi
delle colonne) e un secondo "Per ogni" raggruppa i risultati per condizione. Sul cluster gli
elementi possono essere eseguiti a lotti ("Elementi per job"). Dati sintetici.""",
 """PipeNode Studio — bioinformatics example: quality control of several samples described in a
samplesheet (samples.csv: sample, condition, FASTQ, description). The "For each" node processes one
row of the samplesheet at a time ({item} is the sample, {col:fastq} and {col:condition} are the
fields of the columns) and a second "For each" groups the results by condition. On the cluster the
items can run in batches ("Items per job"). Synthetic data."""),
 "name": tr("Controllo qualità per campione (samplesheet)", "Per-sample quality control (samplesheet)"),
 "vars": [{"name": "min_q", "value": 25, "min": 10, "max": 40, "step": 1}],
 "nodes": [
  {"id": "sheet", "type": "input", "label": "samples.csv", "pos": [40, 160], "source": "file", "path": "../data/samples.csv"},
  {"id": "qc", "type": "foreach", "label": tr("QC di ogni campione", "QC of every sample"), "pos": [320, 160], "split": "samplesheet",
   "body": "script", "lang": "python", "input": "none", "workers": 2, "args": ["{item}", "{col:condition}", "{col:fastq}", "{var:min_q}"],
   "code": """import sys

sample, condition, path, min_q = sys.argv[1], sys.argv[2], sys.argv[3], float(sys.argv[4])
reads = bases = gc = qsum = good = 0
with open(path) as f:
    while True:
        head = f.readline()
        if not head:
            break
        seq = f.readline().strip()
        f.readline()
        qual = f.readline().strip()
        q = sum(ord(c) - 33 for c in qual) / len(qual)
        reads += 1
        bases += len(seq)
        gc += seq.count("G") + seq.count("C")
        qsum += q
        good += q >= min_q
print("%s\t%s\t%d\t%.1f\t%.1f\t%.1f\t%.1f" % (sample, condition, reads, bases / reads, 100 * gc / bases, qsum / reads, 100 * good / reads))
"""},
  {"id": "table", "type": "command", "label": tr("Tabella per campione", "Per-sample table"), "pos": [600, 60], "program": "sed",
   "args": ["1i sample\tcondition\treads\tmean_length\tgc_pct\tmean_q\tpct_q_ok"]},
  {"id": "bycond", "type": "foreach", "label": tr("Riepilogo per condizione", "Summary per condition"), "pos": [600, 260], "split": "groups",
   "key": "fields", "key_fields": "2", "key_sep": "\\t", "body": "command", "program": "awk", "input": "stdin",
   "args": ["-F", "\t", "-v", "c={item}", "{ n++; r += $3; g += $5; q += $6 } END { printf \"%s\\t%d\\t%d\\t%.1f\\t%.1f\\n\", c, n, r, g / n, q / n }"]},
  {"id": "ctable", "type": "command", "label": tr("Tabella per condizione", "Per-condition table"), "pos": [880, 260], "program": "sed",
   "args": ["1i condition\tsamples\treads\tgc_pct\tmean_q"]},
  {"id": "report", "type": "merge", "label": tr("Rapporto", "Report"), "pos": [1160, 160], "mode": "concat", "inputs": 2},
  {"id": "out", "type": "output", "label": tr("Salva rapporto", "Save report"), "pos": [1440, 160], "path": "{dir}/results/sample-qc.tsv"},
 ],
 "edges": [("sheet.out", "qc.in"), ("qc.out", "table.in"), ("qc.out", "bycond.in"), ("bycond.out", "ctable.in"),
           ("table.out", "report.in1"), ("ctable.out", "report.in2"), ("report.out", "out.in")],
 "titles": {"report.in1": tr("Qualità per campione", "Quality per sample"), "report.in2": tr("Qualità per condizione", "Quality per condition")},
 "final": "report"})

ENV_YML = """# PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
# Environment for the bioinformatics examples / ambiente per gli esempi bioinformatici:
# PipeNode Studio creates it by itself for the nodes with "conda: ../environment.yml"
# and writes the lockfile environment.<platform>.lock next to it.
# PipeNode Studio lo crea da sé per i nodi con "conda: ../environment.yml".
# By hand / a mano:  micromamba create -f environment.yml
name: pipenode-bio
channels:
  - conda-forge
  - bioconda
dependencies:
  - python=3.12
  - pandas
  - numpy
  - seqkit
  - samtools
  - bcftools
"""


def main():
    rng = random.Random(2026)
    data = os.path.join(HERE, "advanced", "data")
    write(os.path.join(data, "access.log"), gen_access_log(rng))
    write(os.path.join(data, "auth.log"), gen_auth_log(rng))
    write(os.path.join(data, "firewall-blocklist.txt"), "# firewall blocklist (nftables set inet filter blocklist)\n203.0.113.5\n198.51.100.66\n192.0.2.99\n")
    write(os.path.join(data, "allowlist.txt"), "# trusted hosts\n10.20.0.4\n10.20.0.5\n10.20.0.8\n")
    inv, mon = gen_inventory(rng)
    write(os.path.join(data, "inventory.csv"), inv)
    write(os.path.join(data, "monitoring.csv"), mon)
    write(os.path.join(data, "encoded-requests.txt"), gen_encoded_requests(random.Random(7)))

    brng = random.Random(42)
    bdata = os.path.join(HERE, "bio", "data")
    seqs, fa = gen_genome(brng)
    write(os.path.join(bdata, "genome.fa"), fa)
    write(os.path.join(bdata, "reads.fastq"), gen_fastq(brng, seqs))
    for s, txt in gen_vcfs(brng, seqs).items():
        write(os.path.join(bdata, s + ".vcf"), txt)
    write(os.path.join(bdata, "genes.gff3"), gen_gff(brng, seqs))
    pfa, psms = gen_proteomics(brng)
    write(os.path.join(bdata, "proteins.fasta"), pfa)
    write(os.path.join(bdata, "psms.tsv"), psms)
    for name, txt in gen_sample_fastqs(random.Random(11), seqs).items():
        write(os.path.join(bdata, name), txt)
    write(os.path.join(HERE, "bio", "scripts", "protein_quant.py"), PROTEIN_QUANT)
    write(os.path.join(HERE, "bio", "environment.yml"), ENV_YML)

    for p in ADV + BIO:
        add_titles(p)
        auto_layout(p)
    for group, pipes in (("advanced", ADV), ("bio", BIO)):
        for lang in ("it", "en"):
            for p in pipes:
                write(os.path.join(HERE, group, lang, pick(p["file"], lang)), emit_pipeline(p, lang))
    # elenco per i test: file, nodo finale
    index = {g: [{"it": p["file"]["it"], "en": p["file"]["en"], "final": p["final"]} for p in pipes] for g, pipes in (("advanced", ADV), ("bio", BIO))}
    write(os.path.join(HERE, "index.json"), json.dumps(index, indent=1) + "\n")


if __name__ == "__main__":
    main()
