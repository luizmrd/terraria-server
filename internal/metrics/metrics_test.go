package metrics

import "testing"

func TestParseCPUMax(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    float64
		wantOK  bool
	}{
		{name: "one vcpu", content: "100000 100000\n", want: 1.0, wantOK: true},
		{name: "half vcpu", content: "50000 100000\n", want: 0.5, wantOK: true},
		{name: "two vcpus", content: "200000 100000\n", want: 2.0, wantOK: true},
		{name: "unlimited max", content: "max 100000\n", want: 0, wantOK: false},
		{name: "invalid", content: "bad", want: 0, wantOK: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseCPUMax(tc.content)
			if ok != tc.wantOK {
				t.Fatalf("parseCPUMax(%q) ok = %v, want %v", tc.content, ok, tc.wantOK)
			}
			if got != tc.want {
				t.Fatalf("parseCPUMax(%q) = %v, want %v", tc.content, got, tc.want)
			}
		})
	}
}

func TestParseCPUStatUsageNs(t *testing.T) {
	content := "usage_usec 123456\nuser_usec 100000\nsystem_usec 23456\n"
	got, ok := parseCPUStatUsageNs(content)
	if !ok {
		t.Fatal("expected parseCPUStatUsageNs to succeed")
	}
	if got != 123456000 {
		t.Fatalf("parseCPUStatUsageNs = %d, want 123456000", got)
	}

	if _, ok := parseCPUStatUsageNs("user_usec 100\n"); ok {
		t.Fatal("expected parseCPUStatUsageNs to return false when usage_usec missing")
	}
}

func TestParseMemoryStatInactiveFile(t *testing.T) {
	v2 := "anon 1024\ninactive_file 4096\nactive_file 2048\n"
	if got := parseMemoryStatInactiveFile(v2, "inactive_file"); got != 4096 {
		t.Fatalf("v2 inactive_file = %d, want 4096", got)
	}

	v1 := "cache 8192\ntotal_inactive_file 2048\n"
	if got := parseMemoryStatInactiveFile(v1, "total_inactive_file"); got != 2048 {
		t.Fatalf("v1 total_inactive_file = %d, want 2048", got)
	}

	if got := parseMemoryStatInactiveFile(v2, "missing"); got != 0 {
		t.Fatalf("missing key = %d, want 0", got)
	}
}

func TestClampAndRound(t *testing.T) {
	if got := clamp(120.5, 0, 100); got != 100 {
		t.Fatalf("clamp(120.5) = %v, want 100", got)
	}
	if got := clamp(-3.2, 0, 100); got != 0 {
		t.Fatalf("clamp(-3.2) = %v, want 0", got)
	}
	if got := round1(42.36); got != 42.4 {
		t.Fatalf("round1(42.36) = %v, want 42.4", got)
	}
	if got := round2(0.456); got != 0.46 {
		t.Fatalf("round2(0.456) = %v, want 0.46", got)
	}
}
