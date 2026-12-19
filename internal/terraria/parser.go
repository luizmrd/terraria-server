package terraria

import (
	"regexp"
	"strings"
)

var (
	oscRegex  = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	ansiRegex = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)
)

type EventKind int

const (
	EventNone EventKind = iota
	EventServerStarted
	EventPlayerJoined
	EventPlayerLeft
)

type ParsedEvent struct {
	Kind   EventKind
	Player string
	Clean  string
}

// CleanLine strips terminal ANSI/OSC escape sequences and Terraria prompt prefixes.
func CleanLine(raw string) string {
	s := oscRegex.ReplaceAllString(raw, "")
	s = ansiRegex.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	for strings.HasPrefix(s, ": ") {
		s = strings.TrimSpace(strings.TrimPrefix(s, ": "))
	}
	return s
}

// ParseLine extracts lifecycle and player presence events from a Terraria server log line.
func ParseLine(raw string) ParsedEvent {
	clean := CleanLine(raw)
	if clean == "" {
		return ParsedEvent{Kind: EventNone}
	}

	if strings.Contains(clean, "Server started") || strings.HasPrefix(clean, "Listening on port ") {
		return ParsedEvent{Kind: EventServerStarted, Clean: clean}
	}

	// Ignore player chat lines ("<PlayerName> message") to prevent spoofed join/leave events.
	if !strings.HasPrefix(clean, "<") {
		if strings.HasSuffix(clean, " has joined.") {
			name := strings.TrimSpace(strings.TrimSuffix(clean, " has joined."))
			if name != "" {
				return ParsedEvent{Kind: EventPlayerJoined, Player: name, Clean: clean}
			}
		}
		if strings.HasSuffix(clean, " has left.") {
			name := strings.TrimSpace(strings.TrimSuffix(clean, " has left."))
			if name != "" {
				return ParsedEvent{Kind: EventPlayerLeft, Player: name, Clean: clean}
			}
		}
	}

	return ParsedEvent{Kind: EventNone, Clean: clean}
}
