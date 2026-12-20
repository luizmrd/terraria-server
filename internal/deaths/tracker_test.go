package deaths

import (
	"path/filepath"
	"testing"
	"time"
)

func TestNormalizePlayerName(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{raw: "enivio", want: "Enivio"},
		{raw: "EnivioBR", want: "Enivio"},
		{raw: "Enívio_123", want: "Enivio"},
		{raw: "khaus", want: "Isaias"},
		{raw: "Khaus_99", want: "Isaias"},
		{raw: "KHAUS", want: "Isaias"},
		{raw: "Isaias", want: "Isaias"},
		{raw: "IsaíasBR", want: "Isaias"},
		{raw: "luiz", want: "Luiz"},
		{raw: "LuizSemPcGamer", want: "Luiz"},
		{raw: "LUIZ_PRO", want: "Luiz"},
		{raw: "OutroJogador", want: "OutroJogador"},
		{raw: "   ", want: ""},
	}

	for _, tc := range tests {
		if got := NormalizePlayerName(tc.raw); got != tc.want {
			t.Fatalf("NormalizePlayerName(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestTrackerGroupingAndRanking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deaths.json")
	tracker := NewTracker(path, "America/Sao_Paulo")

	tracker.RecordDeath("Khaus")
	tracker.RecordDeath("IsaíasBR")
	tracker.RecordDeath("LuizSemPcGamer")
	tracker.RecordDeath("EnivioBR")
	tracker.RecordDeath("khaus_alt")

	summary := tracker.Summary()
	if summary.Total != 5 {
		t.Fatalf("Total = %d, want 5", summary.Total)
	}
	if len(summary.Players) != 3 {
		t.Fatalf("len(Players) = %d, want 3", len(summary.Players))
	}
	if summary.Players[0].Name != "Isaias" || summary.Players[0].Deaths != 3 {
		t.Fatalf("top player = %+v, want Isaias with 3 deaths", summary.Players[0])
	}
	if summary.Players[1].Name != "Enivio" || summary.Players[1].Deaths != 1 {
		t.Fatalf("second player = %+v, want Enivio with 1 death", summary.Players[1])
	}
	if summary.Players[2].Name != "Luiz" || summary.Players[2].Deaths != 1 {
		t.Fatalf("third player = %+v, want Luiz with 1 death", summary.Players[2])
	}

	// Reload from disk on the same day should preserve counts.
	reloaded := NewTracker(path, "America/Sao_Paulo")
	if got := reloaded.Summary().Total; got != 5 {
		t.Fatalf("reloaded Total = %d, want 5", got)
	}
}

func TestTrackerDailyRollover(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deaths.json")
	loc := time.FixedZone("BRT", -3*3600)
	current := time.Date(2026, 12, 20, 23, 59, 0, 0, loc)

	tracker := NewTracker(path, "America/Sao_Paulo")
	tracker.loc = loc
	tracker.now = func() time.Time { return current }
	tracker.date = current.Format("2006-01-02")

	tracker.RecordDeath("LuizSemPcGamer")
	if got := tracker.Summary().Total; got != 1 {
		t.Fatalf("before midnight Total = %d, want 1", got)
	}

	// Advance past midnight into the next day.
	current = time.Date(2026, 12, 21, 0, 1, 0, 0, loc)
	summary := tracker.Summary()
	if summary.Date != "2026-12-21" {
		t.Fatalf("after midnight Date = %q, want 2026-12-21", summary.Date)
	}
	if summary.Total != 0 {
		t.Fatalf("after midnight Total = %d, want 0", summary.Total)
	}
}
