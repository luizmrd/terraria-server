package terraria

import "testing"

func TestCleanLine(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "plain text",
			raw:  "  LuizSemPcGamer has joined.  ",
			want: "LuizSemPcGamer has joined.",
		},
		{
			name: "ansi clear screen",
			raw:  "\x1b[H\x1b[2JTerraria Server v1.4.6.2",
			want: "Terraria Server v1.4.6.2",
		},
		{
			name: "osc title and csi sequence",
			raw:  "\x1b]0;Terraria Server: TENTAREMOSV5\x07\x1b[6nServer started",
			want: "Server started",
		},
		{
			name: "prompt prefix",
			raw:  ": : Server started",
			want: "Server started",
		},
		{
			name: "only escape codes",
			raw:  "\x1b[H\x1b[2J",
			want: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CleanLine(tc.raw)
			if got != tc.want {
				t.Fatalf("CleanLine(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestParseLine(t *testing.T) {
	tests := []struct {
		name       string
		raw        string
		wantKind   EventKind
		wantPlayer string
	}{
		{
			name:     "server started with osc and csi",
			raw:      "\x1b]0;Terraria Server: TENTAREMOSV5\x07\x1b[6nServer started",
			wantKind: EventServerStarted,
		},
		{
			name:     "listening on port",
			raw:      "Listening on port 7777",
			wantKind: EventServerStarted,
		},
		{
			name:       "player joined",
			raw:        "LuizSemPcGamer has joined.",
			wantKind:   EventPlayerJoined,
			wantPlayer: "LuizSemPcGamer",
		},
		{
			name:       "player left",
			raw:        "LuizSemPcGamer has left.",
			wantKind:   EventPlayerLeft,
			wantPlayer: "LuizSemPcGamer",
		},
		{
			name:     "spoofed join in chat ignored",
			raw:      "<Troll> Fake has joined.",
			wantKind: EventNone,
		},
		{
			name:     "spoofed leave in chat ignored",
			raw:      "<Troll> LuizSemPcGamer has left.",
			wantKind: EventNone,
		},
		{
			name:     "regular log line",
			raw:      "Loading world data: 99%",
			wantKind: EventNone,
		},
		{
			name:     "empty line",
			raw:      "   ",
			wantKind: EventNone,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseLine(tc.raw)
			if got.Kind != tc.wantKind {
				t.Fatalf("ParseLine(%q).Kind = %v, want %v", tc.raw, got.Kind, tc.wantKind)
			}
			if got.Player != tc.wantPlayer {
				t.Fatalf("ParseLine(%q).Player = %q, want %q", tc.raw, got.Player, tc.wantPlayer)
			}
		})
	}
}
