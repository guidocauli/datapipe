// PipeNode Studio — Guido Cauli
//
// Esportazione tabellare dei risultati di un nodo: TXT (il testo così com'è),
// CSV, TSV, ODS (OpenDocument, LibreOffice) e XLSX (Excel). Le righe si
// ricavano dall'output: CSV/TSV riconosciuti, altrimenti campi separati da
// spazi quando tutte le righe ne hanno lo stesso numero, altrimenti una
// colonna per riga. ODS e XLSX si scrivono senza librerie esterne.
package engine

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"hash/crc32"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// TableFormats sono i formati di esportazione, nell'ordine dei menu.
var TableFormats = []string{"txt", "csv", "tsv", "ods", "xlsx"}

// TableRows ricava le righe di una tabella dal testo di un output.
func TableRows(data string) [][]string {
	data = strings.TrimRight(data, "\n")
	if data == "" {
		return nil
	}
	switch f := DetectFormat(data); f {
	case "csv", "tsv":
		return parseTableAll(data, f)
	}
	lines := strings.Split(data, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], "\r")
	}
	// tabulazioni presenti in ogni riga: TSV anche se irregolare
	tabs := true
	for _, l := range lines {
		if !strings.Contains(l, "\t") {
			tabs = false
			break
		}
	}
	if tabs {
		return parseTableAll(data, "tsv")
	}
	// campi separati da spazi, se il numero di campi è costante e > 1
	n := -1
	rows := make([][]string, len(lines))
	for i, l := range lines {
		rows[i] = strings.Fields(l)
		if n == -1 {
			n = len(rows[i])
		}
		if len(rows[i]) != n {
			n = 0
		}
	}
	if n > 1 {
		return rows
	}
	for i, l := range lines {
		rows[i] = []string{l}
	}
	return rows
}

func parseTableAll(s, format string) [][]string {
	r := csv.NewReader(strings.NewReader(s))
	if format == "tsv" {
		r.Comma = '\t'
	} else {
		first := strings.SplitN(s, "\n", 2)[0]
		if strings.Count(first, ";") > strings.Count(first, ",") {
			r.Comma = ';'
		}
	}
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	var out [][]string
	for {
		rec, err := r.Read()
		if err != nil {
			break
		}
		out = append(out, rec)
	}
	return out
}

// WriteTable scrive le righe nel formato indicato; header: la prima riga è
// l'intestazione delle colonne (in grassetto e bloccata in ODS e XLSX).
// raw è il testo originale, usato per TXT.
func WriteTable(w io.Writer, format string, rows [][]string, header bool, name, raw string) error {
	switch format {
	case "txt":
		_, err := io.WriteString(w, raw)
		return err
	case "csv", "tsv":
		cw := csv.NewWriter(w)
		if format == "tsv" {
			cw.Comma = '\t'
		}
		cw.WriteAll(rows)
		return cw.Error()
	case "ods":
		return writeODS(w, rows, header, sheetName(name))
	case "xlsx":
		return writeXLSX(w, rows, header, sheetName(name))
	}
	return fmt.Errorf("formato %q non previsto", format)
}

var badSheet = regexp.MustCompile(`[\[\]:*?/\\]`)

func sheetName(s string) string {
	s = strings.TrimSpace(badSheet.ReplaceAllString(s, "_"))
	if s == "" {
		s = "PipeNode"
	}
	if r := []rune(s); len(r) > 31 {
		s = string(r[:31])
	}
	return s
}

// number: la cella è un numero (senza zeri iniziali, che andrebbero persi).
func number(s string) (string, bool) {
	t := strings.TrimSpace(s)
	if t == "" || len(t) > 15 || (len(t) > 1 && t[0] == '0' && t[1] != '.') {
		return "", false
	}
	if _, err := strconv.ParseFloat(t, 64); err != nil || strings.ContainsAny(t, "xXpPnNiI_") {
		return "", false
	}
	return t, true
}

func xmlText(s string) string {
	var b bytes.Buffer
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r == '\t' || r == '\n' || r == '\r' || r >= 0x20 && r != 0xFFFE && r != 0xFFFF:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func zipFile(z *zip.Writer, name, content string, store bool) error {
	h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()}
	if store {
		// senza descrittore dei dati: ODF vuole mimetype leggibile a offset fisso
		h.Method = zip.Store
		h.CRC32 = crc32.ChecksumIEEE([]byte(content))
		h.CompressedSize64 = uint64(len(content))
		h.UncompressedSize64 = uint64(len(content))
		f, err := z.CreateRaw(h)
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, content)
		return err
	}
	f, err := z.CreateHeader(h)
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, content)
	return err
}

func colName(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

func writeXLSX(w io.Writer, rows [][]string, header bool, name string) error {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetViews><sheetView workbookViewId="0">`)
	if header && len(rows) > 1 {
		b.WriteString(`<pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/>`)
	}
	b.WriteString(`</sheetView></sheetViews><sheetData>`)
	for i, r := range rows {
		fmt.Fprintf(&b, `<row r="%d">`, i+1)
		for j, c := range r {
			ref := colName(j) + strconv.Itoa(i+1)
			style := ""
			if header && i == 0 {
				style = ` s="1"`
			}
			if v, ok := number(c); ok && !(header && i == 0) {
				fmt.Fprintf(&b, `<c r="%s"%s><v>%s</v></c>`, ref, style, v)
			} else if c != "" {
				fmt.Fprintf(&b, `<c r="%s"%s t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, style, xmlText(c))
			}
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData></worksheet>`)

	z := zip.NewWriter(w)
	files := []struct{ name, content string }{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="` + xmlText(name) + `" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`},
		{"xl/styles.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/></cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`},
		{"xl/worksheets/sheet1.xml", b.String()},
	}
	for _, f := range files {
		if err := zipFile(z, f.name, f.content, false); err != nil {
			return err
		}
	}
	return z.Close()
}

func writeODS(w io.Writer, rows [][]string, header bool, name string) error {
	cols := 1
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" office:version="1.2"><office:automatic-styles><style:style style:name="hd" style:family="table-cell"><style:text-properties fo:font-weight="bold"/></style:style></office:automatic-styles><office:body><office:spreadsheet>`)
	fmt.Fprintf(&b, `<table:table table:name="%s"><table:table-column table:number-columns-repeated="%d"/>`, xmlText(name), cols)
	row := func(r []string, hd bool) {
		b.WriteString(`<table:table-row>`)
		for _, c := range r {
			style := ""
			if hd {
				style = ` table:style-name="hd"`
			}
			if v, ok := number(c); ok && !hd {
				fmt.Fprintf(&b, `<table:table-cell%s office:value-type="float" office:value="%s"><text:p>%s</text:p></table:table-cell>`, style, v, xmlText(c))
			} else {
				fmt.Fprintf(&b, `<table:table-cell%s office:value-type="string"><text:p>%s</text:p></table:table-cell>`, style, xmlText(c))
			}
		}
		if len(r) == 0 {
			b.WriteString(`<table:table-cell/>`)
		}
		b.WriteString(`</table:table-row>`)
	}
	for i, r := range rows {
		if header && i == 0 {
			b.WriteString(`<table:table-header-rows>`)
			row(r, true)
			b.WriteString(`</table:table-header-rows>`)
			continue
		}
		row(r, false)
	}
	if len(rows) == 0 {
		row(nil, false)
	}
	b.WriteString(`</table:table></office:spreadsheet></office:body></office:document-content>`)

	z := zip.NewWriter(w)
	// il tipo MIME deve essere il primo file, non compresso
	if err := zipFile(z, "mimetype", "application/vnd.oasis.opendocument.spreadsheet", true); err != nil {
		return err
	}
	if err := zipFile(z, "META-INF/manifest.xml", `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.2"><manifest:file-entry manifest:full-path="/" manifest:version="1.2" manifest:media-type="application/vnd.oasis.opendocument.spreadsheet"/><manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/></manifest:manifest>`, false); err != nil {
		return err
	}
	if err := zipFile(z, "content.xml", b.String(), false); err != nil {
		return err
	}
	return z.Close()
}
