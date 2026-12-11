package types

import "testing"

func TestParseAgentModeAliases(t *testing.T) {
	cases := []struct {
		in   string
		want AgentMode
	}{
		{"", DefaultAgentMode},
		{"  ", DefaultAgentMode},
		{"plan", ModePlan},
		{"PLAN", ModePlan},
		{"planning", ModePlan},
		{"ask", ModeAsk},
		{"Ask", ModeAsk},
		{"qa", ModeAsk},
		{"question", ModeAsk},
		{"interactive", ModeInteractive},
		{"chat", ModeInteractive},
		{"default", ModeInteractive},
		{"auto", ModeAuto},
		{"Autonomous", ModeAuto},
		{"yolo", ModeAuto},
	}
	for _, tc := range cases {
		got, err := ParseAgentMode(tc.in)
		if err != nil {
			t.Errorf("ParseAgentMode(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseAgentMode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseAgentModeInvalid(t *testing.T) {
	for _, bad := range []string{"bogus", "auto mode", "plan-mode", "semi", "safe"} {
		if got, err := ParseAgentMode(bad); err == nil {
			t.Errorf("ParseAgentMode(%q) expected error, got %q", bad, got)
		}
	}
}

func TestNormalizeAgentMode(t *testing.T) {
	if got := NormalizeAgentMode("garbage"); got != DefaultAgentMode {
		t.Errorf("NormalizeAgentMode(garbage) = %q, want %q", got, DefaultAgentMode)
	}
	if got := NormalizeAgentMode(""); got != DefaultAgentMode {
		t.Errorf("NormalizeAgentMode(empty) = %q, want %q", got, DefaultAgentMode)
	}
	if got := NormalizeAgentMode("Auto"); got != ModeAuto {
		t.Errorf("NormalizeAgentMode(Auto) = %q, want %q", got, ModeAuto)
	}
}

func TestAgentModeReadOnlyAndPolicy(t *testing.T) {
	if !ModePlan.IsReadOnly() || !ModeAsk.IsReadOnly() {
		t.Errorf("plan/ask modes must be read-only")
	}
	if ModeInteractive.IsReadOnly() || ModeAuto.IsReadOnly() {
		t.Errorf("interactive/auto modes must not be read-only")
	}
	if ModePlan.ApprovalPolicy() != ApprovalStrictAsk {
		t.Errorf("plan approval = %q, want strict_ask", ModePlan.ApprovalPolicy())
	}
	if ModeAsk.ApprovalPolicy() != ApprovalStrictAsk {
		t.Errorf("ask approval = %q, want strict_ask", ModeAsk.ApprovalPolicy())
	}
	if ModeInteractive.ApprovalPolicy() != ApprovalSmartAuto {
		t.Errorf("interactive approval = %q, want smart_auto", ModeInteractive.ApprovalPolicy())
	}
	if ModeAuto.ApprovalPolicy() != ApprovalFullAuto {
		t.Errorf("auto approval = %q, want full_auto", ModeAuto.ApprovalPolicy())
	}
}

func TestAllAgentModesOrder(t *testing.T) {
	got := AllAgentModes()
	want := []AgentMode{ModePlan, ModeAsk, ModeInteractive, ModeAuto}
	if len(got) != len(want) {
		t.Fatalf("AllAgentModes len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("AllAgentModes()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}