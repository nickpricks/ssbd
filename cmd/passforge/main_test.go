package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/passforge/passforge/internal/core"
	"github.com/spf13/cobra"
)

// captureStreams runs a cobra command with args and returns what it wrote to
// stdout and to stderr, and the error it ended with.
func captureStreams(t *testing.T, cmd *cobra.Command, args []string) (stdout, stderr string, execErr error) {
	t.Helper()

	outBuf, errBuf := new(bytes.Buffer), new(bytes.Buffer)
	cmd.SetOut(outBuf)
	cmd.SetErr(errBuf)
	cmd.SetArgs(args)

	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w

	execErr = cmd.Execute()

	w.Close()
	os.Stdout = old

	var pipeBuf bytes.Buffer
	pipeBuf.ReadFrom(r)

	return outBuf.String() + pipeBuf.String(), errBuf.String(), execErr
}

// captureOutput runs a cobra command that must succeed and returns stdout and
// stderr together.
func captureOutput(t *testing.T, cmd *cobra.Command, args []string) string {
	t.Helper()

	stdout, stderr, err := captureStreams(t, cmd, args)
	combined := stderr + stdout
	if err != nil {
		t.Fatalf("command %v failed: %v\noutput: %s", args, err, combined)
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
	const base = "summer2024"
	stdout, _, err := captureStreams(t, newRootCmd(), []string{"improve", base, "--json"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got struct {
		Password    string `json:"password"`
		ScoreBefore *int   `json:"score_before"`
		ScoreAfter  *int   `json:"score_after"`
		Label       string `json:"label"`
		RandomAdded *int   `json:"random_added"`
		Changed     *bool  `json:"changed"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", err, stdout)
	}
	if got.ScoreBefore == nil || got.ScoreAfter == nil || got.RandomAdded == nil || got.Changed == nil {
		t.Fatalf("JSON output is missing a field: %s", stdout)
	}
	if *got.ScoreBefore != core.Score(base).Score || *got.ScoreAfter != core.Score(got.Password).Score {
		t.Errorf("scores do not match the passwords: %s", stdout)
	}
	if got.Label != core.LabelForScore(*got.ScoreAfter) || *got.RandomAdded != core.ImproveRecommendedAdded || !*got.Changed {
		t.Errorf("unexpected values: %s", stdout)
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
		{"target out of reach", []string{"improve", "12345678901234567890", "--min-score", "100"}, core.ErrTargetUnreached},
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
	stdout, stderr, err := captureStreams(t, newRootCmd(), []string{"improve", "summer2024", "--min-added", "2"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stderr, warning) {
		t.Errorf("--min-added 2 should warn on stderr: %q", stderr)
	}
	if strings.Contains(stdout, warning) {
		t.Errorf("the warning must stay out of stdout, which scripts read: %q", stdout)
	}
	if !strings.Contains(stdout, "Improved: ") {
		t.Errorf("--min-added 2 should still print the result: %q", stdout)
	}
}

func TestImproveCmd_AlreadyStrong(t *testing.T) {
	base := "Tr0ub4dor&3-Horse-Battery"

	out := captureOutput(t, newRootCmd(), []string{"improve", base, "--min-added", "0"})
	if !strings.Contains(out, "Nothing to improve") || strings.Contains(out, "Improved: ") {
		t.Errorf("--min-added 0 on a strong password should change nothing: %q", out)
	}

	out = captureOutput(t, newRootCmd(), []string{"improve", base})
	if strings.Contains(out, "Nothing to improve") || !strings.Contains(out, "Improved: "+base) {
		t.Errorf("default run should still append random characters: %q", out)
	}
}

// A shortfall still has variants worth having: they are printed, and the
// command still ends with the error.
func TestRotateCmd_PrintsPartialResultsOnShortfall(t *testing.T) {
	stdout, _, err := captureStreams(t, newRootCmd(), []string{"rotate", "ab", "-n", "50"})
	if !errors.Is(err, core.ErrNoVariants) {
		t.Fatalf("want ErrNoVariants, got %v", err)
	}
	if lines := strings.Count(stdout, "\n"); lines != 11 {
		t.Errorf("want the 11 variants \"ab\" has, got %d lines: %q", lines, stdout)
	}

	stdout, _, err = captureStreams(t, newRootCmd(), []string{"rotate", "ab", "-n", "50", "--json"})
	if !errors.Is(err, core.ErrNoVariants) {
		t.Fatalf("json: want ErrNoVariants, got %v", err)
	}
	var got struct {
		Variants []string `json:"variants"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil || len(got.Variants) != 11 {
		t.Errorf("json: want 11 variants, got %v (%q)", err, stdout)
	}
}

// The password reached is printed even when it falls short of the target.
func TestImproveCmd_PrintsResultWhenTargetUnreached(t *testing.T) {
	stdout, _, err := captureStreams(t, newRootCmd(), []string{"improve", "12345678901234567890", "--min-score", "100"})
	if !errors.Is(err, core.ErrTargetUnreached) {
		t.Fatalf("want ErrTargetUnreached, got %v", err)
	}
	if !strings.Contains(stdout, "Improved: ") {
		t.Errorf("want the password reached printed: %q", stdout)
	}
	if !strings.Contains(err.Error(), "--min-score") || strings.Contains(err.Error(), "--intensity") {
		t.Errorf("want advice to lower --min-score only: %v", err)
	}
}

// A result still labelled Weak is printed but ends with ErrWeak (exit code 1),
// as check does.
func TestImproveCmd_WeakResultExitsWeak(t *testing.T) {
	stdout, _, err := captureStreams(t, newRootCmd(), []string{"improve", "abc", "--min-added", "0", "--min-score", "20"})
	if !errors.Is(err, core.ErrWeak) {
		t.Fatalf("want ErrWeak, got %v", err)
	}
	if !strings.Contains(stdout, "Improved: ") || !strings.Contains(stdout, "Weak") {
		t.Errorf("want the weak result printed: %q", stdout)
	}
}
