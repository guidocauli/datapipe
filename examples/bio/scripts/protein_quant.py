#!/usr/bin/env python3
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
