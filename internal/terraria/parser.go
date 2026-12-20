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
	EventPlayerDied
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

var nonDeathPrefixes = []string{
	"has joined.",
	"has left.",
	"is connecting",
	"was booted",
	"has arrived",
	"wants to settle",
	"has awoken",
	"has been defeated",
}

var deathPhraseMarkers = []string{
	"was slain",
	"was eviscerated",
	"was murdered",
	"face was torn off",
	"entrails were ripped out",
	"was destroyed",
	"skull was crushed",
	"got massacred",
	"got impaled",
	"was torn in half",
	"was decapitated",
	"arms get torn off",
	"innards become outards",
	"brutally dissected",
	"extremities were detached",
	"body was mangled",
	"vital organs were ruptured",
	"pile of flesh",
	"was removed from",
	"snapped in half",
	"cut down the middle",
	"was chopped up",
	"plead for death",
	"meat was ripped off",
	"flailing about",
	"head removed",
	"fell to their death",
	"didn't bounce",
	"victim of gravity",
	"faceplanted",
	"small crater",
	"forgot to breathe",
	"sleeping with the fishes",
	"drowned",
	"shark food",
	"got melted",
	"was incinerated",
	"swim in lava",
	"play in magma",
	"put the fire out",
	"burned alive",
	"find the antidote",
	"couldn't breathe",
	"suffocated",
	"take the heat",
	"was licked",
	"blown up",
	"didn't materialize",
	"legs appeared",
	"became a statue",
	"was shattered",
	"starved to death",
	"was killed",
	"was squished",
	"was crushed",
	"was electrocuted",
	"was stung",
	"was poked",
	"exploded",
	"was obliterated",
	"was vaporized",
	"was eaten",
	"was devoured",
	"was flattened",
	"was pulverized",
	"was torn apart",
	"was burned",
	"was frozen",
	"was poisoned",
	"was cursed",
	"was hexed",
	"was smited",
	"was struck",
	"was bitten",
	"was mauled",
	"was trampled",
	"died.",
}

// ParseDeath checks whether a cleaned Terraria log line is a death message for a currently online player.
func ParseDeath(clean string, onlinePlayers map[string]struct{}) (string, bool) {
	if clean == "" || strings.HasPrefix(clean, "<") || len(onlinePlayers) == 0 {
		return "", false
	}

	var matchedPlayer string
	var rest string

	for name := range onlinePlayers {
		if name == "" || len(name) <= len(matchedPlayer) {
			continue
		}
		if strings.HasPrefix(clean, name+"'s ") {
			matchedPlayer = name
			rest = strings.TrimSpace(clean[len(name)+3:])
		} else if strings.HasPrefix(clean, name+" ") {
			matchedPlayer = name
			rest = strings.TrimSpace(clean[len(name)+1:])
		}
	}

	if matchedPlayer == "" || rest == "" {
		return "", false
	}

	lowerRest := strings.ToLower(rest)
	for _, prefix := range nonDeathPrefixes {
		if strings.HasPrefix(lowerRest, prefix) {
			return "", false
		}
	}

	for _, marker := range deathPhraseMarkers {
		if strings.Contains(lowerRest, marker) {
			return matchedPlayer, true
		}
	}

	return "", false
}
