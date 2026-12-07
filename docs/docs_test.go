// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
package docs

import (
	"testing"

	"github.com/guidocauli/pipenode-studio/i18n"
)

// Le due lingue hanno gli stessi capitoli, nello stesso ordine.
func TestManualLanguages(t *testing.T) {
	_, it := Sections(i18n.Italian)
	_, en := Sections(i18n.English)
	if len(it) < 15 || len(it) != len(en) {
		t.Fatalf("capitoli: it %d, en %d", len(it), len(en))
	}
	for i := range it {
		if len(it[i].Body) < 100 || len(en[i].Body) < 100 {
			t.Errorf("capitolo %d vuoto: %q / %q", i, it[i].Title, en[i].Title)
		}
	}
	if Manual("xx") != Manual(i18n.English) {
		t.Error("riserva inglese")
	}
}
