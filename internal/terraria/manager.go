package terraria

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"os/exec"
	"sort"
	"sync"
	"time"

	"github.com/luizmrd/terraria-server/internal/config"
	"github.com/luizmrd/terraria-server/internal/deaths"
	"github.com/luizmrd/terraria-server/internal/metrics"
)

type State string

const (
	StateStopped  State = "stopped"
	StateStarting State = "starting"
	StateRunning  State = "running"
	StateStopping State = "stopping"
)

var (
	ErrAlreadyRunning = errors.New("o servidor já está em execução")
	ErrIsStopping     = errors.New("o servidor está desligando no momento, aguarde")
	ErrAlreadyStopped = errors.New("o servidor já está parado")
)

type LogEntry struct {
	Time string `json:"time"`
	Line string `json:"line"`
}

type Status struct {
	State             State            `json:"state"`
	Players           []string         `json:"players"`
	PlayerCount       int              `json:"player_count"`
	IdleShutdownInSec *int             `json:"idle_shutdown_in_sec"`
	IdleTimeoutSec    int              `json:"idle_timeout_sec"`
	StartedAt         *time.Time       `json:"started_at,omitempty"`
	UptimeSec         int              `json:"uptime_sec"`
	LastMessage       string           `json:"last_message,omitempty"`
	Resources         metrics.Snapshot `json:"resources"`
	Deaths            deaths.Summary   `json:"deaths"`
}

type StreamEvent struct {
	Type   string    `json:"type"` // "status" or "log"
	Status *Status   `json:"status,omitempty"`
	Log    *LogEntry `json:"log,omitempty"`
}

const maxLogLines = 200

type Manager struct {
	cfg config.Config

	mu          sync.Mutex
	state       State
	cmd         *exec.Cmd
	stdin       io.WriteCloser
	doneCh      chan struct{}
	players     map[string]struct{}
	startedAt   *time.Time
	lastMessage string
	logs        []LogEntry

	idle    IdleTimer
	metrics *metrics.Collector
	deaths  *deaths.Tracker

	subMu       sync.Mutex
	subscribers map[chan StreamEvent]struct{}
}

func NewManager(cfg config.Config) *Manager {
	return &Manager{
		cfg:         cfg,
		state:       StateStopped,
		players:     make(map[string]struct{}),
		logs:        make([]LogEntry, 0, maxLogLines),
		subscribers: make(map[chan StreamEvent]struct{}),
		metrics:     metrics.NewCollector(),
		deaths:      deaths.NewTracker(cfg.DeathsFile, cfg.Timezone),
	}
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.statusLocked()
}

func (m *Manager) statusLocked() Status {
	players := make([]string, 0, len(m.players))
	for p := range m.players {
		players = append(players, p)
	}
	sort.Strings(players)

	var uptime int
	if m.startedAt != nil && (m.state == StateRunning || m.state == StateStarting) {
		uptime = int(time.Since(*m.startedAt).Seconds())
		if uptime < 0 {
			uptime = 0
		}
	}

	return Status{
		State:             m.state,
		Players:           players,
		PlayerCount:       len(players),
		IdleShutdownInSec: m.idle.RemainingSeconds(),
		IdleTimeoutSec:    int(m.cfg.IdleTimeout.Seconds()),
		StartedAt:         m.startedAt,
		UptimeSec:         uptime,
		LastMessage:       m.lastMessage,
		Resources:         m.metrics.Sample(),
		Deaths:            m.deaths.Summary(),
	}
}

func (m *Manager) Logs() []LogEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]LogEntry, len(m.logs))
	copy(out, m.logs)
	return out
}

func (m *Manager) Subscribe() chan StreamEvent {
	ch := make(chan StreamEvent, 64)
	m.subMu.Lock()
	m.subscribers[ch] = struct{}{}
	m.subMu.Unlock()
	return ch
}

func (m *Manager) Unsubscribe(ch chan StreamEvent) {
	m.subMu.Lock()
	delete(m.subscribers, ch)
	m.subMu.Unlock()
	close(ch)
}

func (m *Manager) broadcast(ev StreamEvent) {
	m.subMu.Lock()
	defer m.subMu.Unlock()
	for ch := range m.subscribers {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (m *Manager) broadcastStatus() {
	st := m.Status()
	m.broadcast(StreamEvent{Type: "status", Status: &st})
}

func (m *Manager) appendLog(line string) {
	entry := LogEntry{
		Time: time.Now().Format("15:04:05"),
		Line: line,
	}
	m.mu.Lock()
	if len(m.logs) >= maxLogLines {
		m.logs = append(m.logs[1:], entry)
	} else {
		m.logs = append(m.logs, entry)
	}
	m.mu.Unlock()

	log.Printf("[terraria] %s", line)
	m.broadcast(StreamEvent{Type: "log", Log: &entry})
}

func (m *Manager) Start() error {
	m.mu.Lock()
	if m.state == StateRunning || m.state == StateStarting {
		m.mu.Unlock()
		return ErrAlreadyRunning
	}
	if m.state == StateStopping {
		m.mu.Unlock()
		return ErrIsStopping
	}

	args := []string{
		"--server",
		"TerrariaServer.exe",
		"-nogns",
		"-config",
		m.cfg.TerrariaConfig,
	}
	if m.cfg.ServerPassword != "" {
		args = append(args, "-password", m.cfg.ServerPassword)
	}

	cmd := exec.Command("mono", args...)
	cmd.Dir = m.cfg.TerrariaDir

	stdin, err := cmd.StdinPipe()
	if err != nil {
		m.mu.Unlock()
		return fmt.Errorf("stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		m.mu.Unlock()
		return fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		m.mu.Unlock()
		return fmt.Errorf("stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		m.mu.Unlock()
		return fmt.Errorf("iniciar TerrariaServer.exe: %w", err)
	}

	now := time.Now()
	doneCh := make(chan struct{})
	m.cmd = cmd
	m.stdin = stdin
	m.doneCh = doneCh
	m.state = StateStarting
	m.players = make(map[string]struct{})
	m.startedAt = &now
	m.lastMessage = "Iniciando servidor Terraria..."
	m.mu.Unlock()

	m.appendLog("Iniciando servidor Terraria...")
	m.broadcastStatus()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		m.readOutput(stdout)
	}()
	go func() {
		defer wg.Done()
		m.readOutput(stderr)
	}()

	go func() {
		wg.Wait()
		err := cmd.Wait()

		m.idle.Cancel()

		m.mu.Lock()
		m.cmd = nil
		m.stdin = nil
		m.players = make(map[string]struct{})
		m.startedAt = nil
		wasStopping := m.state == StateStopping
		m.state = StateStopped
		if err != nil && !wasStopping {
			m.lastMessage = fmt.Sprintf("Servidor encerrou inesperadamente: %v", err)
		} else {
			m.lastMessage = "Servidor parado com segurança."
		}
		close(doneCh)
		m.mu.Unlock()

		if err != nil && !wasStopping {
			m.appendLog(fmt.Sprintf("Processo encerrado com erro: %v", err))
		} else {
			m.appendLog("Servidor encerrado.")
		}
		m.broadcastStatus()
	}()

	return nil
}

func (m *Manager) Stop(reason string) error {
	m.mu.Lock()
	if m.state == StateStopped {
		m.mu.Unlock()
		return ErrAlreadyStopped
	}
	if m.state == StateStopping {
		doneCh := m.doneCh
		m.mu.Unlock()
		if doneCh != nil {
			<-doneCh
		}
		return nil
	}

	m.state = StateStopping
	m.lastMessage = reason
	stdin := m.stdin
	cmd := m.cmd
	doneCh := m.doneCh
	m.mu.Unlock()

	m.idle.Cancel()
	m.appendLog(fmt.Sprintf("Salvando e desligando: %s", reason))
	m.broadcastStatus()

	if stdin != nil {
		// Terraria dedicated server's "exit" command saves the world, validates, backs up, and exits cleanly.
		_, _ = io.WriteString(stdin, "exit\n")
	}

	if doneCh == nil {
		return nil
	}

	select {
	case <-doneCh:
		return nil
	case <-time.After(m.cfg.StopTimeout):
		m.appendLog("Tempo limite ao salvar/encerrar atingido. Forçando encerramento do processo...")
		if cmd != nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-doneCh
		return nil
	}
}

func (m *Manager) readOutput(r io.Reader) {
	scanner := bufio.NewScanner(r)
	scanner.Split(scanLinesCRorLF)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 512*1024)

	for scanner.Scan() {
		raw := scanner.Text()
		ev := ParseLine(raw)
		if ev.Clean == "" {
			continue
		}

		m.appendLog(ev.Clean)

		switch ev.Kind {
		case EventServerStarted:
			m.handleServerStarted()
		case EventPlayerJoined:
			m.handlePlayerJoined(ev.Player)
		case EventPlayerLeft:
			m.handlePlayerLeft(ev.Player)
		default:
			m.checkPlayerDeath(ev.Clean)
		}
	}
}

func (m *Manager) handleServerStarted() {
	m.mu.Lock()
	if m.state != StateStarting {
		m.mu.Unlock()
		return
	}
	m.state = StateRunning
	m.lastMessage = "Servidor online e pronto para conexões."
	empty := len(m.players) == 0
	m.mu.Unlock()

	if empty {
		m.scheduleIdleShutdown()
	}
	m.broadcastStatus()
}

func (m *Manager) handlePlayerJoined(name string) {
	m.mu.Lock()
	m.players[name] = struct{}{}
	m.lastMessage = fmt.Sprintf("%s entrou no servidor.", name)
	m.mu.Unlock()

	m.idle.Cancel()
	m.broadcastStatus()
}

func (m *Manager) handlePlayerLeft(name string) {
	m.mu.Lock()
	delete(m.players, name)
	empty := len(m.players) == 0 && m.state == StateRunning
	m.lastMessage = fmt.Sprintf("%s saiu do servidor.", name)
	m.mu.Unlock()

	if empty {
		m.scheduleIdleShutdown()
	}
	m.broadcastStatus()
}

func (m *Manager) checkPlayerDeath(clean string) {
	m.mu.Lock()
	if m.state != StateRunning || len(m.players) == 0 {
		m.mu.Unlock()
		return
	}
	player, ok := ParseDeath(clean, m.players)
	m.mu.Unlock()

	if !ok {
		return
	}

	canonical, count := m.deaths.RecordDeath(player)
	if canonical != "" {
		log.Printf("[deaths] %s (%s) morreu (total hoje: %d)", canonical, player, count)
		m.broadcastStatus()
	}
}

func (m *Manager) scheduleIdleShutdown() {
	timeout := m.cfg.IdleTimeout
	m.appendLog(fmt.Sprintf("Nenhum jogador online. Desligamento automático agendado em %s.", timeout))
	m.idle.Start(timeout, func() {
		m.mu.Lock()
		shouldStop := m.state == StateRunning && len(m.players) == 0
		m.mu.Unlock()
		if shouldStop {
			_ = m.Stop(fmt.Sprintf("Inatividade por %s sem jogadores online", timeout))
		}
	})
}

func scanLinesCRorLF(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		adv := i + 1
		if data[i] == '\r' && adv < len(data) && data[adv] == '\n' {
			adv++
		}
		return adv, data[0:i], nil
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}
