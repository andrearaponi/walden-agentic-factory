package serve_test

import (
	"os"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func TestMain(m *testing.M) { os.Exit(herdrtest.RunIsolated(m)) }
