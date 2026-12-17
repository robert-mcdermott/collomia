package completionpolicy

import (
	"testing"

	"github.com/robert-mcdermott/collomia/internal/taskmode"
)

func TestParseAndResolve(t *testing.T) {
	for value, want := range map[string]Policy{"": Auto, " AUTO ": Auto, "trust": Trust, "Nudge": Nudge, "strict": Strict} {
		got, err := Parse(value)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %q, %v; want %q", value, got, err, want)
		}
	}
	if _, err := Parse("lenient"); err == nil {
		t.Error("unknown policy accepted")
	}
	cases := []struct {
		setting Policy
		mode    taskmode.Mode
		want    Policy
	}{
		{Auto, taskmode.Developer, Nudge},
		{Auto, taskmode.Work, Trust},
		{Strict, taskmode.Work, Strict},
		{Trust, taskmode.Developer, Trust},
		{Nudge, taskmode.Work, Nudge},
	}
	for _, tc := range cases {
		if got := Resolve(tc.setting, tc.mode); got != tc.want {
			t.Errorf("Resolve(%q, %q) = %q; want %q", tc.setting, tc.mode, got, tc.want)
		}
	}
}
