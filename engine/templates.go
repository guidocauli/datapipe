// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// Modelli di nodo: predefiniti e dell'utente (~/.config/pipenode/templates).
package engine

import (
	"errors"
	"github.com/guidocauli/pipenode-studio/i18n"

	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type Template struct {
	Name     string `yaml:"name"`
	Category string `yaml:"category"`
	Desc     string `yaml:"desc"`
	Node     Node   `yaml:"node"`
	User     bool   `yaml:"-"`
	Path     string `yaml:"-"`
}

func cmdT(cat, name, desc, prog string, args []string, mod func(*Node)) Template {
	n := Node{Type: TypeCommand, Label: name, Program: prog, Args: args, Input: "stdin", Output: "stdout"}
	if mod != nil {
		mod(&n)
	}
	return Template{Name: name, Category: cat, Desc: desc, Node: n}
}

func flags(f ...string) func(*Node) { return func(n *Node) { n.Flags = append(n.Flags, f...) } }

// BuiltinTemplates elenca i modelli inclusi in PipeNode Studio.
func BuiltinTemplates() []Template {
	okOne := func(n *Node) { n.OkCodes = []int{0, 1} }
	return []Template{
		cmdT(i18n.T("tpl.cat.text"), "grep", i18n.T("tpl.grep"), "grep", []string{"-E", "ERROR|WARN"}, okOne),
		cmdT(i18n.T("tpl.cat.text"), "grep -v", i18n.T("tpl.grep_v"), "grep", []string{"-v", "-E", "^#|^$"}, okOne),
		cmdT(i18n.T("tpl.cat.text"), "sed", i18n.T("tpl.sed"), "sed", []string{"-E", "s/vecchio/nuovo/g"}, nil),
		cmdT(i18n.T("tpl.cat.text"), i18n.T("tpl.awk_col.name"), i18n.T("tpl.awk_col"), "awk", []string{"{print $1}"}, nil),
		cmdT(i18n.T("tpl.cat.text"), "cut", i18n.T("tpl.cut"), "cut", []string{"-d", ":", "-f", "1"}, nil),
		cmdT(i18n.T("tpl.cat.text"), i18n.T("tpl.tr_lower.name"), i18n.T("tpl.tr_lower"), "tr", []string{"A-Z", "a-z"}, nil),
		cmdT(i18n.T("tpl.cat.text"), "sort", i18n.T("tpl.sort"), "sort", nil, flags(FlagFullInput)),
		cmdT(i18n.T("tpl.cat.text"), i18n.T("tpl.sort_par.name"), i18n.T("tpl.sort_par"), "sort", nil, func(n *Node) {
			n.Flags, n.Parallel, n.Reduce = []string{FlagFullInput}, -1, "sort -m {parts}"
		}),
		cmdT(i18n.T("tpl.cat.text"), i18n.T("tpl.grep_par.name"), i18n.T("tpl.grep_par"), "grep", []string{"-E", "ERROR|WARN"}, func(n *Node) {
			n.OkCodes, n.Parallel = []int{0, 1}, -1
		}),
		cmdT(i18n.T("tpl.cat.text"), i18n.T("tpl.wc_par.name"), i18n.T("tpl.wc_par"), "wc", []string{"-l"}, func(n *Node) {
			n.Flags, n.Parallel, n.Reduce = []string{FlagFullInput}, -1, "awk '{s+=$1} END {print s}'"
		}),
		cmdT(i18n.T("tpl.cat.text"), "sort -n -r", i18n.T("tpl.sort_nr"), "sort", []string{"-n", "-r"}, flags(FlagFullInput)),
		cmdT(i18n.T("tpl.cat.text"), "uniq -c", i18n.T("tpl.uniq"), "uniq", []string{"-c"}, nil),
		{Name: i18n.T("tpl.count.name"), Category: i18n.T("tpl.cat.text"), Desc: "sort | uniq -c | sort -nr",
			Node: Node{Type: TypeScript, Label: i18n.T("tpl.count.label"), Lang: "sh", Code: "sort | uniq -c | sort -nr\n",
				Input: "stdin", Output: "stdout", Flags: []string{FlagFullInput}}},
		cmdT(i18n.T("tpl.cat.text"), "head", i18n.T("tpl.head"), "head", []string{"-n", "20"}, nil),
		cmdT(i18n.T("tpl.cat.text"), "tail", i18n.T("tpl.tail"), "tail", []string{"-n", "20"}, flags(FlagFullInput)),
		cmdT(i18n.T("tpl.cat.text"), "wc -l", i18n.T("tpl.wc"), "wc", []string{"-l"}, flags(FlagFullInput)),
		cmdT(i18n.T("tpl.cat.text"), "column -t", i18n.T("tpl.column"), "column", []string{"-t"}, flags(FlagFullInput)),
		cmdT(i18n.T("tpl.cat.data"), "jq", i18n.T("tpl.jq"), "jq", []string{"."}, nil),
		cmdT(i18n.T("tpl.cat.data"), i18n.T("tpl.jq_field.name"), i18n.T("tpl.jq_field"), "jq", []string{"-r", ".[] | .name"}, nil),
		cmdT(i18n.T("tpl.cat.data"), "yq", i18n.T("tpl.yq"), "yq", []string{"."}, nil),
		cmdT(i18n.T("tpl.cat.data"), "xmllint", i18n.T("tpl.xml"), "xmllint", []string{"--format", "-"}, nil),
		cmdT(i18n.T("tpl.cat.data"), "csvcut", i18n.T("tpl.csvcut"), "csvcut", []string{"-c", "1,2"}, nil),
		cmdT(i18n.T("tpl.cat.data"), "csvlook", i18n.T("tpl.csvlook"), "csvlook", nil, flags(FlagFullInput)),
		cmdT(i18n.T("tpl.cat.data"), "mlr csv→json", i18n.T("tpl.mlr"), "mlr", []string{"--icsv", "--ojson", "cat"}, nil),
		{Name: "CSV → JSON (python)", Category: i18n.T("tpl.cat.data"), Desc: i18n.T("tpl.csv_py"),
			Node: Node{Type: TypeScript, Label: "CSV → JSON", Lang: "python", Input: "stdin", Output: "stdout",
				Code: "import csv, json, sys\nprint(json.dumps(list(csv.DictReader(sys.stdin)), indent=2, ensure_ascii=False))\n"}},
		cmdT(i18n.T("tpl.cat.file"), "pdftotext", i18n.T("tpl.pdftotext"), "pdftotext", []string{"-layout", "{in}", "-"}, func(n *Node) { n.Input = "file" }),
		cmdT(i18n.T("tpl.cat.file"), "pandoc", i18n.T("tpl.pandoc"), "pandoc", []string{"{in}", "-f", "markdown", "-t", "html", "-o", "{out}"},
			func(n *Node) { n.Input, n.Output = "file", "file" }),
		cmdT(i18n.T("tpl.cat.file"), "gzip -dc", i18n.T("tpl.gunzip"), "gzip", []string{"-dc"}, nil),
		cmdT(i18n.T("tpl.cat.file"), "base64", i18n.T("tpl.base64"), "base64", nil, nil),
		cmdT(i18n.T("tpl.cat.file"), "sha256sum", i18n.T("tpl.sha256"), "sha256sum", nil, nil),
		cmdT(i18n.T("tpl.cat.file"), "file", i18n.T("tpl.file"), "file", []string{"-b", "-"}, nil),
		cmdT(i18n.T("tpl.cat.system"), "openssl x509", i18n.T("tpl.x509"), "openssl", []string{"x509", "-noout", "-text"}, nil),
		cmdT(i18n.T("tpl.cat.system"), "journalctl", i18n.T("tpl.journal"), "journalctl", []string{"-u", "sshd", "--no-pager", "-n", "500"},
			func(n *Node) { n.Input = "none"; n.Flags = []string{FlagNondeterministic} }),
		cmdT(i18n.T("tpl.cat.system"), "curl", i18n.T("tpl.curl"), "curl", []string{"-fsSL", "https://example.org"},
			func(n *Node) { n.Input = "none"; n.Flags = []string{FlagNondeterministic} }),
		cmdT(i18n.T("tpl.cat.system"), "dig", i18n.T("tpl.dig"), "dig", []string{"+short", "example.org"},
			func(n *Node) { n.Input = "none"; n.Flags = []string{FlagNondeterministic} }),
		cmdT(i18n.T("tpl.cat.bio"), "samtools view", i18n.T("tpl.samtools"), "samtools", []string{"view", "{in}"}, func(n *Node) { n.Input = "file" }),
		cmdT(i18n.T("tpl.cat.bio"), "seqkit stats", i18n.T("tpl.seqkit"), "seqkit", []string{"stats"}, nil),
		cmdT(i18n.T("tpl.cat.bio"), "bcftools view", i18n.T("tpl.bcftools"), "bcftools", []string{"view", "-H", "{in}"}, func(n *Node) { n.Input = "file" }),
		{Name: i18n.T("tpl.foreach_line.name"), Category: i18n.T("tpl.cat.constructs"), Desc: i18n.T("tpl.foreach_line"),
			Node: Node{Type: TypeForEach, Label: i18n.T("tpl.foreach_line.label"), Split: "lines", Body: "command", Program: "echo", Args: []string{i18n.T("tpl.foreach_line.args")},
				Input: "none", Output: "stdout", Workers: 4}},
		{Name: i18n.T("tpl.foreach_file.name"), Category: i18n.T("tpl.cat.constructs"), Desc: i18n.T("tpl.foreach_file"),
			Node: Node{Type: TypeForEach, Label: i18n.T("tpl.foreach_file.label"), Split: "files", Glob: "{dir}/*.log", Body: "command", Program: "wc", Args: []string{"-l", "{file}"},
				Input: "none", Output: "stdout", Workers: 4}},
	}
}

// TemplatesDir è la cartella dei modelli dell'utente.
func TemplatesDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(AppDir(d), "templates")
}

// LoadTemplates restituisce i modelli predefiniti seguiti da quelli dell'utente.
func LoadTemplates() []Template {
	all := BuiltinTemplates()
	dir := TemplatesDir()
	if dir == "" {
		return all
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
	sort.Strings(files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var t Template
		if yaml.Unmarshal(b, &t) != nil || t.Node.Type == "" {
			continue
		}
		t.User, t.Path = true, f
		if t.Category == "" || t.Category == i18n.In(i18n.Italian, "tpl.cat.mine") || t.Category == i18n.In(i18n.English, "tpl.cat.mine") {
			t.Category = i18n.T("tpl.cat.mine")
		}
		all = append(all, t)
	}
	return all
}

// SaveTemplate salva un nodo come modello dell'utente.
func SaveTemplate(name, desc string, n *Node) (string, error) {
	dir := TemplatesDir()
	if dir == "" {
		return "", errors.New(i18n.T("eng.err.no_config_dir"))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	c := *n
	c.ID, c.Pos, c.Frozen = "", [2]float64{}, false
	t := Template{Name: name, Desc: desc, Node: c} // categoria vuota: "Miei modelli" nella lingua attiva
	b, err := yaml.Marshal(&t)
	if err != nil {
		return "", err
	}
	fn := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		if r >= 'A' && r <= 'Z' {
			return r + 32
		}
		return '-'
	}, name)
	path := filepath.Join(dir, strings.Trim(fn, "-")+".yaml")
	return path, os.WriteFile(path, b, 0o644)
}
