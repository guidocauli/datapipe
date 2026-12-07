#!/usr/bin/env python3
# PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
#
# Prepara il manuale Markdown (docs/manual/<lang>.md) per pandoc: toglie il
# titolo (va nel frontespizio), aggiunge le immagini dopo il primo paragrafo
# dei capitoli indicati e scrive il risultato su stdout.
#
#   prep.py it|en cartella-immagini
import json
import os
import sys

# capitolo o sezione -> (immagine, didascalia): docs/manual/images.json,
# condiviso con il sito della documentazione (docs/site)
def load_images():
    here = os.path.dirname(os.path.abspath(__file__))
    with open(os.path.join(here, "..", "manual", "images.json"), encoding="utf-8") as f:
        data = json.load(f)
    return {lang: {e["after"]: (e["image"], e["caption"]) for e in items} for lang, items in data.items()}


IMAGES = load_images()


def main():
    lang, imgdir = sys.argv[1], sys.argv[2]
    here = os.path.dirname(os.path.abspath(__file__))
    with open(os.path.join(here, "..", "manual", lang + ".md"), encoding="utf-8") as f:
        lines = f.read().split("\n")
    if lines and lines[0].startswith("# "):
        lines = lines[1:]
    out, pending, incode, used = [], None, False, set()
    for i, line in enumerate(lines):
        if line.startswith("```"):
            incode = not incode
            if incode and line.strip() == "```":
                # un linguaggio per l'evidenziazione (e lo sfondo dei blocchi)
                nxt = lines[i + 1] if i + 1 < len(lines) else ""
                line = "```yaml" if nxt.startswith(("pipenode:", "name:", "#")) and ":" in nxt else "```bash"
        out.append(line)
        if incode:
            continue
        if line in IMAGES[lang] and line not in used:
            used.add(line)
            pending, seen_text = IMAGES[lang][line], False
            continue
        if pending:
            if line.strip():
                seen_text = True
            elif seen_text:
                name, cap = pending
                path = os.path.join(imgdir, "%s-%s.png" % (lang, name))
                if os.path.exists(path):
                    out.append("![%s](%s){width=100%%}" % (cap, path))
                    out.append("")
                pending = None
    missing = set(IMAGES[lang]) - used
    if missing:
        sys.exit("prep.py: titoli non trovati nel manuale %s: %s" % (lang, ", ".join(sorted(missing))))
    sys.stdout.write("\n".join(out))


if __name__ == "__main__":
    main()
