package deaths

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var trackedPlayers = []string{"Enivio", "Isaias", "Luiz"}

type PlayerDeaths struct {
	Name   string `json:"name"`
	Deaths int    `json:"deaths"`
}

type Summary struct {
	Date    string         `json:"date"`
	Total   int            `json:"total"`
	Players []PlayerDeaths `json:"players"`
}

type persistedData struct {
	Date   string         `json:"date"`
	Counts map[string]int `json:"counts"`
}

// Tracker keeps per-day death counts with name normalization and optional JSON persistence.
type Tracker struct {
	mu       sync.Mutex
	filePath string
	loc      *time.Location
	now      func() time.Time
	date     string
	counts   map[string]int
}

func NewTracker(filePath, tzName string) *Tracker {
	loc := loadLocation(tzName)
	t := &Tracker{
		filePath: filePath,
		loc:      loc,
		now:      time.Now,
		counts:   make(map[string]int),
	}
	t.date = t.todayLocked()
	t.loadFromDiskLocked()
	return t
}

func loadLocation(tzName string) *time.Location {
	tzName = strings.TrimSpace(tzName)
	if tzName == "" {
		tzName = "America/Sao_Paulo"
	}
	if loc, err := time.LoadLocation(tzName); err == nil {
		return loc
	}
	// Fallback when tzdata is not installed in slim containers (BRT = UTC-3).
	return time.FixedZone("BRT", -3*3600)
}

// NormalizePlayerName groups known nickname variations into canonical player names.
func NormalizePlayerName(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	folded := foldAccents(strings.ToLower(trimmed))
	switch {
	case strings.Contains(folded, "enivio"):
		return "Enivio"
	case strings.Contains(folded, "khaus") || strings.Contains(folded, "isaias"):
		return "Isaias"
	case strings.Contains(folded, "luiz"):
		return "Luiz"
	default:
		return trimmed
	}
}

func foldAccents(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case 'á', 'à', 'â', 'ã', 'ä':
			b.WriteByte('a')
		case 'é', 'è', 'ê', 'ë':
			b.WriteByte('e')
		case 'í', 'ì', 'î', 'ï':
			b.WriteByte('i')
		case 'ó', 'ò', 'ô', 'õ', 'ö':
			b.WriteByte('o')
		case 'ú', 'ù', 'û', 'ü':
			b.WriteByte('u')
		case 'ç':
			b.WriteByte('c')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (t *Tracker) RecordDeath(rawPlayerName string) (string, int) {
	canonical := NormalizePlayerName(rawPlayerName)
	if canonical == "" {
		return "", 0
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.rolloverLocked()
	t.counts[canonical]++
	count := t.counts[canonical]
	t.saveToDiskLocked()
	return canonical, count
}

func (t *Tracker) Summary() Summary {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.rolloverLocked()

	seen := make(map[string]struct{}, len(trackedPlayers)+len(t.counts))
	players := make([]PlayerDeaths, 0, len(trackedPlayers)+len(t.counts))
	total := 0

	for _, name := range trackedPlayers {
		c := t.counts[name]
		players = append(players, PlayerDeaths{Name: name, Deaths: c})
		seen[name] = struct{}{}
		total += c
	}

	for name, c := range t.counts {
		if _, ok := seen[name]; ok {
			continue
		}
		players = append(players, PlayerDeaths{Name: name, Deaths: c})
		total += c
	}

	sort.Slice(players, func(i, j int) bool {
		if players[i].Deaths != players[j].Deaths {
			return players[i].Deaths > players[j].Deaths
		}
		return players[i].Name < players[j].Name
	})

	return Summary{
		Date:    t.date,
		Total:   total,
		Players: players,
	}
}

func (t *Tracker) todayLocked() string {
	return t.now().In(t.loc).Format("2006-01-02")
}

func (t *Tracker) rolloverLocked() {
	today := t.todayLocked()
	if t.date != today {
		t.date = today
		t.counts = make(map[string]int)
		t.saveToDiskLocked()
	}
}

func (t *Tracker) loadFromDiskLocked() {
	if t.filePath == "" {
		return
	}
	raw, err := os.ReadFile(t.filePath)
	if err != nil {
		return
	}
	var data persistedData
	if err := json.Unmarshal(raw, &data); err != nil {
		log.Printf("[deaths] aviso: falha ao ler %s: %v", t.filePath, err)
		return
	}
	if data.Date != t.date {
		return
	}
	for name, count := range data.Counts {
		if count <= 0 {
			continue
		}
		canonical := NormalizePlayerName(name)
		if canonical != "" {
			t.counts[canonical] += count
		}
	}
}

func (t *Tracker) saveToDiskLocked() {
	if t.filePath == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(t.filePath), 0o755); err != nil {
		log.Printf("[deaths] aviso: falha ao criar diretório para %s: %v", t.filePath, err)
		return
	}
	payload, err := json.MarshalIndent(persistedData{
		Date:   t.date,
		Counts: t.counts,
	}, "", "  ")
	if err != nil {
		return
	}
	tmpPath := t.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, payload, 0o644); err != nil {
		log.Printf("[deaths] aviso: falha ao salvar %s: %v", t.filePath, err)
		return
	}
	if err := os.Rename(tmpPath, t.filePath); err != nil {
		log.Printf("[deaths] aviso: falha ao mover %s: %v", t.filePath, err)
	}
}
