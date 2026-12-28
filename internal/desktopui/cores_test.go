package desktopui

import (
	"testing"

	"github.com/AlexGalhardo/transylo/internal/cpu"
)

func TestDefaultCoreBudgetUsesEveryCore(t *testing.T) {
	used, total := DefaultCoreBudget()

	if want := cpu.Limit(); used != want || total != want {
		t.Fatalf("DefaultCoreBudget() = %d, %d; want every core, %d", used, total, want)
	}
}
