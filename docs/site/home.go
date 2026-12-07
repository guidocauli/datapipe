// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Home del sito, in ogni lingua: presentazione con la schermata principale,
// gli ambiti biologici (con gli esempi di examples/bio e le sezioni del
// manuale), una galleria di schermate e, sotto, il README.

package main

import (
	"fmt"
	"html/template"
	"regexp"
	"strings"
)

type field struct {
	Title, Text string
	Example     string // file in examples/bio/<lingua>/, vuoto = nessuno
	Section     string // titolo della sezione ### del capitolo di bioinformatica
	Chapter     string // in alternativa: inizio del titolo di un altro capitolo
}

type homeText struct {
	Tagline, Intro               string
	Manual, Download, BioLink    string
	BioTitle, BioIntro, BioOutro string
	ShotsTitle, MoreTitle        string
	ExampleLabel, ManualLabel    string
	BioChapter                   string // inizio del titolo del capitolo di bioinformatica
	Highlights                   string // id della sezione delle caratteristiche nel README
	Fields                       []field
}

// immagini della galleria (docs/manual/img/<lingua>-<nome>.png), didascalie da images.json
var gallery = []string{"menu", "examples", "bio", "logic", "wizard", "repeat", "json", "history", "galaxy", "export"}

var homes = map[string]homeText{
	"en": {
		Tagline:    "Graphical editor of node pipelines, with a live preview of every step",
		Intro:      "An analysis is defined by connecting installed programs — command-line tools, bash, Python or R scripts, containers — and the output of every node is updated during editing, on a sample of the data. The pipeline is then executed on the complete dataset, on the local machine or on a Slurm or HTCondor cluster, and can be exported to Galaxy, Nextflow, Snakemake, CWL, a shell script or a standalone Python 3 script. Available for Linux, Windows and macOS; interface in English and Italian.",
		Manual:     "User manual",
		Download:   "Download",
		BioLink:    "Use in biology",
		BioTitle:   "Use in biology",
		Highlights: "key-features",
		BioIntro:   "PipeNode Studio contains no bioinformatics tools of its own: every node runs existing programs, taken from a **conda** environment (bioconda, conda-forge) created and pinned by PipeNode Studio, or from a container image. The live preview on a sample of the reads, variants or spectra allows filters and parameters to be evaluated before the full run. The examples in `examples/bio` use synthetic data, are installed with the program and can be opened, ready for execution, with *File → Open example…*.",
		BioOutro:   "The same approach applies to any tool available on bioconda or as a container image: alignment, RNA-seq quantification, metagenomic classification, phylogenetics. A *For each* node repeats a step for every sample, and sub-pipelines can be shared as versioned modules within a group.",
		Fields: []field{
			{"Sequencing quality control", "FASTQ filtering by quality and length, share of reads kept, GC content histogram (seqkit).", "fastq-qc.pipe.yaml", "FASTQ quality control", ""},
			{"Variant analysis", "VCF filtering, variants shared by two samples or private to one with logic gates, annotation with the GFF3 genes, `bcftools stats` for every file.", "variant-comparison.pipe.yaml", "Variant comparison", ""},
			{"Genomics", "Indexing with `samtools faidx`, GC in sliding windows, anomalous regions written as BED.", "genome-gc.pipe.yaml", "Genome GC", ""},
			{"Proteomics", "FDR filtering of peptide-spectrum matches, proteins per sample with logic gates, log2 fold change with pandas, sequence coverage.", "proteomics.pipe.yaml", "Proteomics", ""},
			{"Many samples from a samplesheet", "A *For each* node reads a CSV or TSV samplesheet, as nf-core pipelines do, and runs a step for every sample with its columns as `{col:NAME}`; a second one groups the results by condition. On a cluster several samples can share one job.", "sample-qc.pipe.yaml", "Per-sample quality control", ""},
			{"Iterative steps and retries", "A *Repeat* node runs a step until convergence or until a condition is met, with an iteration limit; failed steps are retried with memory and time scaled at each attempt. GC baseline estimated with iterative sigma clipping.", "gc-baseline.pipe.yaml", "GC baseline", ""},
			{"Clusters and shared cache", "Command and *For each* nodes are submitted as Slurm or HTCondor jobs with cores, memory and time limits; a cache shared by the group on a common filesystem avoids recomputing the same steps.", "", "", "Cluster execution"},
			{"Reproducibility and FAIR data", "Conda lockfiles and container digests pin every version; each full run records hashes, programs and outputs, exported as RO-Crate (Workflow Run Crate) and W3C PROV; pipelines can be exported to Galaxy (usegalaxy.it), Nextflow, Snakemake, CWL and Python.", "", "", "Reproducibility"},
		},
		ShotsTitle:   "Screenshots",
		MoreTitle:    "Overview",
		ExampleLabel: "Example",
		ManualLabel:  "Manual",
		BioChapter:   "Bioinformatics",
	},
	"it": {
		Tagline:    "Editor grafico di pipeline a nodi, con l'anteprima dal vivo di ogni passo",
		Intro:      "Un'analisi viene definita collegando programmi installati — strumenti da riga di comando, script bash, Python o R, container — e l'output di ciascun nodo viene aggiornato durante la modifica, su un campione dei dati. La pipeline viene quindi eseguita sull'intero insieme di dati, sulla macchina locale o su un cluster Slurm o HTCondor, e può essere esportata verso Galaxy, Nextflow, Snakemake, CWL, uno script di shell o uno script Python 3 autonomo. Disponibile per Linux, Windows e macOS; interfaccia in italiano e in inglese.",
		Manual:     "Manuale d'uso",
		Download:   "Download",
		BioLink:    "Ambiti biologici",
		BioTitle:   "Ambiti biologici",
		Highlights: "caratteristiche",
		BioIntro:   "PipeNode Studio non contiene strumenti di bioinformatica propri: ogni nodo esegue programmi esistenti, provenienti da un ambiente **conda** (bioconda, conda-forge) che PipeNode Studio crea e fissa con un lockfile, o da un'immagine container. L'anteprima dal vivo su un campione di read, varianti o spettri consente di valutare filtri e parametri prima del run completo. Gli esempi in `examples/bio` utilizzano dati sintetici, vengono installati con il programma e possono essere aperti, pronti per l'esecuzione, con *File → Apri esempio…*.",
		BioOutro:   "Lo stesso approccio si applica a qualunque strumento disponibile su bioconda o come immagine container: allineamento, quantificazione RNA-seq, classificazione metagenomica, filogenesi. Un nodo *Per ogni* ripete un passo per ogni campione, e le sotto-pipeline possono essere condivise nel gruppo come moduli con versione.",
		Fields: []field{
			{"Controllo qualità del sequenziamento", "Filtro dei FASTQ per qualità e lunghezza, quota di read conservate, istogramma del contenuto GC (seqkit).", "qc-fastq.pipe.yaml", "Controllo qualità FASTQ", ""},
			{"Analisi delle varianti", "Filtro dei VCF, varianti comuni a due campioni o private di uno con le porte logiche, annotazione con i geni del GFF3, `bcftools stats` per ogni file.", "confronto-varianti.pipe.yaml", "Confronto delle varianti", ""},
			{"Genomica", "Indicizzazione con `samtools faidx`, GC a finestre scorrevoli, regioni anomale scritte in BED.", "gc-genoma.pipe.yaml", "GC del genoma", ""},
			{"Proteomica", "Filtro FDR dei peptide-spectrum match, proteine per campione con le porte logiche, log2 fold change con pandas, copertura delle sequenze.", "proteomica.pipe.yaml", "Proteomica", ""},
			{"Più campioni da un samplesheet", "Un nodo *Per ogni* legge un samplesheet CSV o TSV, come le pipeline nf-core, ed esegue un passo per ciascun campione con le sue colonne come `{col:NOME}`; un secondo raggruppa i risultati per condizione. Su un cluster più campioni possono condividere un job.", "qc-campioni.pipe.yaml", "Controllo qualità per campione", ""},
			{"Passi iterativi e tentativi", "Un nodo *Ripeti* esegue un passo fino a convergenza o fino al verificarsi di una condizione, con un limite di iterazioni; i passi non riusciti vengono ritentati con memoria e tempo scalati a ogni tentativo. GC di fondo stimato con sigma clipping iterativo.", "gc-fondo.pipe.yaml", "GC di fondo", ""},
			{"Cluster e cache condivisa", "I nodi Comando e *Per ogni* vengono sottomessi come job Slurm o HTCondor con core, memoria e limiti di tempo; una cache condivisa dal gruppo su un filesystem comune evita di ricalcolare gli stessi passi.", "", "", "Esecuzione su cluster"},
			{"Riproducibilità e dati FAIR", "Lockfile conda e digest dei container fissano ogni versione; ogni run completo registra hash, programmi e output, esportati come RO-Crate (Workflow Run Crate) e W3C PROV; le pipeline sono esportabili verso Galaxy (usegalaxy.it), Nextflow, Snakemake, CWL e Python.", "", "", "Riproducibilità"},
		},
		ShotsTitle:   "Schermate",
		MoreTitle:    "Panoramica",
		ExampleLabel: "Esempio",
		ManualLabel:  "Manuale",
		BioChapter:   "Bioinformatica",
	},
}

// inline: markdown di una riga senza il paragrafo attorno.
func inline(s string) string {
	h := strings.TrimSpace(string(render(s)))
	h = strings.TrimPrefix(h, "<p>")
	return strings.TrimSuffix(h, "</p>")
}

// homeHTML compone la home di una lingua; readme è il README già in HTML.
func homeHTML(L lang, chs []chapter, imgs []image, readme string) template.HTML {
	h := homes[L.Code]
	find := func(prefix string) *chapter {
		for i := range chs {
			if strings.HasPrefix(chs[i].Title, prefix) {
				return &chs[i]
			}
		}
		return nil
	}
	caption := func(name string) string {
		for _, im := range imgs {
			if im.Image == name {
				return strings.ReplaceAll(im.Caption, "*", "")
			}
		}
		return ""
	}
	esc := template.HTMLEscapeString
	var b strings.Builder
	bio := find(h.BioChapter)

	// presentazione
	b.WriteString(`<section class="hero"><h1>PipeNode Studio</h1>`)
	fmt.Fprintf(&b, `<p class="tagline">%s</p><p>%s</p>`, esc(h.Tagline), inline(h.Intro))
	fmt.Fprintf(&b, `<p class="cta"><a class="btn primary" href="%s/releases/latest">%s</a><a class="btn" href="manual/index.html">%s</a><a class="btn" href="#bio">%s</a></p>`,
		repo, esc(h.Download), esc(h.Manual), esc(h.BioLink))
	fmt.Fprintf(&b, `<figure class="shot"><a href="../img/%[1]s-main.png"><img src="../img/%[1]s-main.png" alt="%[2]s"></a><figcaption>%[2]s</figcaption></figure></section>`,
		L.Code, esc(caption("main")))

	// caratteristiche: la sezione del README, mostrata come schede e tolta dalla panoramica
	if sec, rest, ok := cutSection(readme, h.Highlights); ok {
		readme = rest
		fmt.Fprintf(&b, `<section id="features"><h2>%s</h2><div class="cards">`, sec.title)
		for _, it := range sec.items {
			fmt.Fprintf(&b, `<div class="card"><h3>%s</h3><p>%s</p></div>`, it[0], it[1])
		}
		b.WriteString(`</div></section>`)
	}

	// ambiti biologici
	fmt.Fprintf(&b, `<section id="bio"><h2>%s</h2><p>%s</p><div class="cards">`, esc(h.BioTitle), inline(h.BioIntro))
	for _, f := range h.Fields {
		fmt.Fprintf(&b, `<div class="card"><h3>%s</h3><p>%s</p><p class="links">`, esc(f.Title), inline(f.Text))
		if f.Example != "" {
			fmt.Fprintf(&b, `<a href="%s/blob/main/examples/bio/%s/%s">%s: <code>%s</code></a>`, repo, L.Code, f.Example, esc(h.ExampleLabel), esc(f.Example))
		}
		if f.Section != "" && bio != nil {
			for _, s := range bio.Subs {
				if s.Title == f.Section {
					fmt.Fprintf(&b, `<a href="manual/%s.html#%s">%s: %s</a>`, bio.Slug, s.ID, esc(h.ManualLabel), esc(s.Title))
				}
			}
		}
		if f.Chapter != "" {
			if c := find(f.Chapter); c != nil {
				fmt.Fprintf(&b, `<a href="manual/%s.html">%s: %s</a>`, c.Slug, esc(h.ManualLabel), esc(c.Title))
			}
		}
		b.WriteString(`</p></div>`)
	}
	fmt.Fprintf(&b, `</div><p>%s</p></section>`, inline(h.BioOutro))

	// galleria
	fmt.Fprintf(&b, `<section id="screenshots"><h2>%s</h2><div class="gallery">`, esc(h.ShotsTitle))
	for _, name := range gallery {
		fmt.Fprintf(&b, `<figure><a href="../img/%[1]s-%[2]s.png"><img src="../img/%[1]s-%[2]s.png" alt="%[3]s" loading="lazy"></a><figcaption>%[3]s</figcaption></figure>`,
			L.Code, name, esc(caption(name)))
	}
	b.WriteString(`</div></section>`)

	// README senza il titolo (c'è già la presentazione)
	readme = strings.Replace(readme, "<h1>PipeNode Studio</h1>", "", 1)
	fmt.Fprintf(&b, `<section id="overview" class="readme"><h2 class="big">%s</h2>%s</section>`, esc(h.MoreTitle), readme)
	return template.HTML(b.String())
}

type highlights struct {
	title string
	items [][2]string // titolo e testo (HTML)
}

var (
	reSection = regexp.MustCompile(`(?s)<h2 id="([^"]+)">(.*?)</h2>\s*<ul>(.*?)</ul>\s*`)
	reItem    = regexp.MustCompile(`(?s)<li><strong>(.*?)</strong>\s*(.*?)</li>`)
)

// cutSection estrae dal README (HTML) la sezione con l'id indicato, un elenco
// di voci "**Titolo.** testo", e restituisce il README senza la sezione.
func cutSection(readme, id string) (highlights, string, bool) {
	for _, m := range reSection.FindAllStringSubmatchIndex(readme, -1) {
		if readme[m[2]:m[3]] != id {
			continue
		}
		h := highlights{title: readme[m[4]:m[5]]}
		for _, it := range reItem.FindAllStringSubmatch(readme[m[6]:m[7]], -1) {
			h.items = append(h.items, [2]string{strings.TrimSuffix(it[1], "."), it[2]})
		}
		return h, readme[:m[0]] + readme[m[1]:], len(h.items) > 0
	}
	return highlights{}, readme, false
}
