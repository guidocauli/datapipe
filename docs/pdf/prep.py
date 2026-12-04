#!/usr/bin/env python3
# DataPipe — Guido Cauli <guido.cauli@gmail.com>
#
# Prepara il manuale Markdown (docs/manual/<lang>.md) per pandoc: toglie il
# titolo (va nel frontespizio), aggiunge le immagini dopo il primo paragrafo
# dei capitoli indicati e scrive il risultato su stdout.
#
#   prep.py it|en cartella-immagini
import os
import sys

# capitolo o sezione -> (immagine, didascalia)
IMAGES = {
    "it": {
        "## La finestra": ("main", "La finestra principale con l'esempio *Rapporto traffico web*: palette, canvas, ispettore della Condizione e anteprima."),
        "### Wizard": ("wizard", "Il wizard di una Porta logica, al passo della chiave di confronto."),
        "### Schede dell'anteprima": ("json", "La scheda Output mostra un JSON come albero (esempio *Verifica dell'inventario*)."),
        "## Porte logiche": ("logic", "Una porta logica di esclusione a tre ingressi con chiave a espressione regolare (esempio *Correlazione di sicurezza*)."),
        "## Tester delle espressioni regolari": ("regex", "Il tester delle espressioni regolari con il dialetto ERE POSIX sulle righe di auth.log."),
        "## Cache e output congelati": ("settings", "Le impostazioni della pipeline: campione, sandbox, core, storico, wizard, cache e lingua."),
        "## Export e pianificazione": ("export", "L'export come script bash."),
        "## Export verso Galaxy": ("galaxy", "L'export verso Galaxy con il rapporto nodo per nodo."),
        "## Storico e provenance": ("history", "Lo storico di un run completo: hash, programmi e output salvati."),
        "### Esempi avanzati": ("script", "Lo script Python delle richieste per ora, con l'istogramma nell'anteprima."),
        "### Confronto delle varianti": ("bio", "Il confronto delle varianti: la porta logica delle varianti comuni e la tabella nell'anteprima."),
    },
    "en": {
        "## The window": ("main", "The main window with the *Web traffic report* example: palette, canvas, Condition inspector and preview."),
        "### Wizard": ("wizard", "The wizard of a Logic gate, at the comparison key step."),
        "### Preview tabs": ("json", "The Output tab shows JSON as a tree (*Inventory check* example)."),
        "## Logic gates": ("logic", "A three-input exclusion logic gate with a regular expression key (*Security correlation* example)."),
        "## Regular expression tester": ("regex", "The regular expression tester with the POSIX ERE flavor on the lines of auth.log."),
        "## Cache and frozen outputs": ("settings", "The pipeline settings: sample, sandbox, cores, history, wizard, cache and language."),
        "## Export and scheduling": ("export", "The export as a bash script."),
        "## Export to Galaxy": ("galaxy", "The export to Galaxy with the node-by-node report."),
        "## History and provenance": ("history", "The history of a full run: hashes, programs and saved outputs."),
        "### Advanced examples": ("script", "The Python script of the requests per hour, with the histogram in the preview."),
        "### Variant comparison": ("bio", "The variant comparison: the logic gate of the shared variants and the table in the preview."),
    },
}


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
                line = "```yaml" if nxt.startswith(("datapipe:", "name:", "#")) and ":" in nxt else "```bash"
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
