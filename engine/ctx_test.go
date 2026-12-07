package engine

import (
	"context"
	"github.com/guidocauli/pipenode-studio/i18n"
	"os"
	"testing"
)

type contextT = context.Context

func backgroundCtx() context.Context { return context.Background() }

func TestMain(m *testing.M) {
	i18n.SetLang(i18n.Italian) // i test confrontano i messaggi in italiano
	code := m.Run()
	CleanupSpool()
	os.Exit(code)
}
