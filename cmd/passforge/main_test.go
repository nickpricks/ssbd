package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/passforge/passforge/internal/core"
	"github.com/spf13/cobra"
)

// captureOutput runs a cobra command with args and captures stdout.
func captureOutput(t *testing.T, cmd *cobra.Command, args []string) string {
	t.Helper()

	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetErr(buf)
	cmd.SetArgs(args)

	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w

	execErr := cmd.Execute()

	w.Close()
	os.Stdout = old

	var pipeBuf bytes.Buffer
	pipeBuf.ReadFrom(r)

	combined := buf.String() + pipeBuf.String()

	if execErr != nil {
		t.Fatalf("command %v failed: %v\noutput: %s", args, execErr, combined)
	}

	return combined
}

func TestRootCmd_Version(t *testing.T) {
	out := captureOutput(t, newRootCmd(), []string{"--version"})

	for _, want := range []string{"passforge", "dev", "none", "unknown"} {
		if !strings.Contains(out, want) {
			t.Errorf("--version: expected %q in output: %q", want, out)
		}
	}
}

func TestRotateAlias_SSBD(t *testing.T) {
	rotateOut := captureOutput(t, newRootCmd(), []string{"rotate", "p@sSwor4", "--count", "3"})
	ssbdOut := captureOutput(t, newRootCmd(), []string{"ssbd", "p@sSwor4", "--count", "3"})

	rotateLines := strings.Split(strings.TrimSpace(rotateOut), "\n")
	ssbdLines := strings.Split(strings.TrimSpace(ssbdOut), "\n")

	if len(rotateLines) != 3 {
		t.Errorf("rotate: expected 3 lines, got %d: %q", len(rotateLines), rotateOut)
	}
	if len(ssbdLines) != 3 {
		t.Errorf("ssbd: expected 3 lines, got %d: %q", len(ssbdLines), ssbdOut)
	}

	for i, line := range ssbdLines {
		if !strings.Contains(line, ":") {
			t.Errorf("ssbd line %d missing colon-separated format: %q", i, line)
		}
	}
}

func TestRotateAlias_SSBD_JSON(t *testing.T) {
	out := captureOutput(t, newRootCmd(), []string{"ssbd", "--json", "p@sSwor4", "--count", "2"})

	if !strings.Contains(out, `"base"`) {
		t.Errorf("ssbd --json: expected 'base' key in output: %q", out)
	}
	if !strings.Contains(out, `"variants"`) {
		t.Errorf("ssbd --json: expected 'variants' key in output: %q", out)
	}
}

func TestRotateCmd_MinMaxLengthFlags(t *testing.T) {
	out := captureOutput(t, newRootCmd(), []string{
		"rotate", "p@sSwor4", "--count", "5", "--min-length", "8", "--max-length", "11",
	})

	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 lines, got %d: %q", len(lines), out)
	}

	for i, line := range lines {
		parts := strings.SplitN(line, ": ", 2)
		if len(parts) != 2 {
			continue
		}
		variant := parts[1]
		vLen := len([]rune(variant))
		if vLen < 8 || vLen > 11 {
			t.Errorf("line %d variant %q length %d outside [8, 11]", i, variant, vLen)
		}
	}
}

func TestRotateCmd_StrictLengthFlag(t *testing.T) {
	base := "p@sSwor4"
	baseLen := len([]rune(base))
	out := captureOutput(t, newRootCmd(), []string{
		"rotate", base, "--count", "5", "--strict-length",
	})

	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i, line := range lines {
		parts := strings.SplitN(line, ": ", 2)
		if len(parts) != 2 {
			continue
		}
		variant := parts[1]
		if len([]rune(variant)) != baseLen {
			t.Errorf("line %d variant %q length %d != base %d with --strict-length", i, variant, len([]rune(variant)), baseLen)
		}
	}
}

func TestCheckCmd_ExitCodes(t *testing.T) {
	cmd := newRootCmd()
	cmd.SetOut(new(bytes.Buffer)) // suppress output
	cmd.SetErr(new(bytes.Buffer))
	// "123" guarantees a score of under 10 (well below 40 threshold)
	cmd.SetArgs([]string{"check", "123"})
	err := cmd.Execute()
	if !errors.Is(err, core.ErrWeak) {
		t.Errorf("expected ErrWeak, got %v", err)
	}

	cmd = newRootCmd()
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetErr(new(bytes.Buffer))
	cmd.SetArgs([]string{"check", "SuperSecretPassword123!@#$"})
	err = cmd.Execute()
	if err != nil {
		t.Errorf("expected nil error for strong password, got %v", err)
	}
}

func TestRotateCmd_IntensityFlag(t *testing.T) {
	base := "correcthorsebatterystaple" // 25 changeable characters
	out := captureOutput(t, newRootCmd(), []string{"rotate", base, "-n", "4", "-i", "3"})

	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 lines, got %d: %q", len(lines), out)
	}
	for i, line := range lines {
		parts := strings.SplitN(line, ": ", 2)
		if len(parts) != 2 {
			t.Fatalf("line %d not in 'N: variant' form: %q", i, line)
		}
		changed := 0
		for j, r := range []rune(parts[1]) {
			if r != []rune(base)[j] {
				changed++
			}
		}
		if changed != 8 { // a third of 25, rounded
			t.Errorf("line %d %q: changed %d characters, want 8", i, parts[1], changed)
		}
	}
}

// runExpectingError runs the CLI with args and returns the error it ends with.
func runExpectingError(t *testing.T, args []string) error {
	t.Helper()
	cmd := newRootCmd()
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetErr(new(bytes.Buffer))
	cmd.SetArgs(args)
	return cmd.Execute()
}

// Every error below is neither ErrWeak nor ErrBreached, so main() maps it to exit code 3.
func TestRotateCmd_Errors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want error
	}{
		{"intensity above range", []string{"rotate", "abc", "-i", "9"}, core.ErrInvalidConfig},
		{"intensity below range", []string{"rotate", "abc", "-i", "0"}, core.ErrInvalidConfig},
		{"count below one", []string{"rotate", "abc", "-n", "0"}, core.ErrInvalidConfig},
		{"nothing to vary", []string{"rotate", "999"}, core.ErrInvalidConstraint},
		{"min above max", []string{"rotate", "abc", "--min-length", "9", "--max-length", "4"}, core.ErrInvalidConstraint},
		{"more variants than exist", []string{"rotate", "ab", "-n", "50"}, core.ErrNoVariants},
	}
	for _, tt := range tests {
		err := runExpectingError(t, tt.args)
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: want %v, got %v", tt.name, tt.want, err)
		}
		if errors.Is(err, core.ErrWeak) || errors.Is(err, core.ErrBreached) {
			t.Errorf("%s: error %v would exit 1 or 2, want 3", tt.name, err)
		}
	}
}

func TestRotateCmd_ReadsPasswordFromStdin(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString("p@sSwor4\n"); err != nil {
		t.Fatal(err)
	}
	w.Close()

	old := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = old }()

	out := captureOutput(t, newRootCmd(), []string{"rotate", "-", "--json", "-n", "2"})

	// The trailing newline from the pipe must not become part of the password.
	if !strings.Contains(out, `"base": "p@sSwor4"`) {
		t.Errorf("expected trimmed base password in output: %q", out)
	}
}

func TestRotateCmd_MinScoreFlag(t *testing.T) {
	out := captureOutput(t, newRootCmd(), []string{"rotate", "p@sSwor4", "-n", "3", "--min-score", "40"})

	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d: %q", len(lines), out)
	}
	for i, line := range lines {
		parts := strings.SplitN(line, ": ", 2)
		if len(parts) != 2 {
			t.Fatalf("line %d not in 'N: variant' form: %q", i, line)
		}
		if got := core.Score(parts[1]).Score; got < 40 {
			t.Errorf("line %d %q scores %d, below --min-score 40", i, parts[1], got)
		}
	}
}

func TestRotateCmd_MinScoreErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want error
	}{
		{"min score above range", []string{"rotate", "p@sSwor4", "--min-score", "101"}, core.ErrInvalidConfig},
		{"min score below range", []string{"rotate", "p@sSwor4", "--min-score", "-1"}, core.ErrInvalidConfig},
		{"min score out of reach", []string{"rotate", "p@sSwor4", "--min-score", "100"}, core.ErrNoVariants},
	}
	for _, tt := range tests {
		if err := runExpectingError(t, tt.args); !errors.Is(err, tt.want) {
			t.Errorf("%s: want %v, got %v", tt.name, tt.want, err)
		}
	}
}

func TestImproveCmd(t *testing.T) {
	out := captureOutput(t, newRootCmd(), []string{"improve", "summer2024"})

	var improved string
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(line, "Improved: "); ok {
			improved = rest
		}
	}
	if improved == "" {
		t.Fatalf("no 'Improved: ' line in output: %q", out)
	}
	if got := core.Score(improved).Score; got < core.StrongThreshold {
		t.Errorf("improved password %q scores %d, below %d", improved, got, core.StrongThreshold)
	}
}

func TestImproveCmd_JSON(t *testing.T) {
	out := captureOutput(t, newRootCmd(), []string{"improve", "summer2024", "--json"})
	for _, key := range []string{`"password"`, `"score_before"`, `"score_after"`, `"label"`, `"random_added"`} {
		if !strings.Contains(out, key) {
			t.Errorf("JSON output missing %s: %q", key, out)
		}
	}
}

func TestImproveCmd_Errors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want error
	}{
		{"intensity above range", []string{"improve", "abc", "-i", "9"}, core.ErrInvalidConfig},
		{"min score above range", []string{"improve", "abc", "--min-score", "101"}, core.ErrInvalidConfig},
		{"target out of reach", []string{"improve", "abc", "--min-score", "100", "--min-added", "0"}, core.ErrTargetUnreached},
		{"min added above range", []string{"improve", "abc", "--min-added", "99"}, core.ErrInvalidConfig},
	}
	for _, tt := range tests {
		err := runExpectingError(t, tt.args)
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: want %v, got %v", tt.name, tt.want, err)
		}
		if errors.Is(err, core.ErrWeak) || errors.Is(err, core.ErrBreached) {
			t.Errorf("%s: error %v would exit 1 or 2, want 3", tt.name, err)
		}
	}
}

func TestImproveCmd_WarnsBelowRecommendedMinAdded(t *testing.T) {
	const warning = "below the recommended"

	if out := captureOutput(t, newRootCmd(), []string{"improve", "summer2024"}); strings.Contains(out, warning) {
		t.Errorf("default run should not warn: %q", out)
	}
	out := captureOutput(t, newRootCmd(), []string{"improve", "summer2024", "--min-added", "2"})
	if !strings.Contains(out, warning) {
		t.Errorf("--min-added 2 should warn: %q", out)
	}
	if !strings.Contains(out, "Improved: ") {
		t.Errorf("--min-added 2 should still print the result: %q", out)
	}
}
