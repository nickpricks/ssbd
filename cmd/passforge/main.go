package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/passforge/passforge/internal/core"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// Build metadata, overridden at release time via -ldflags "-X main.<name>=<value>".
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		if errors.Is(err, core.ErrBreached) {
			os.Exit(2)
		} else if errors.Is(err, core.ErrWeak) {
			os.Exit(1)
		} else {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(3) // Operational error
		}
	}
}

// newRootCmd builds the full CLI command tree.
func newRootCmd() *cobra.Command {
	var jsonOutput bool

	rootCmd := &cobra.Command{
		Use:   "passforge",
		Short: "Password generator, strength checker, and suggestion engine",
		Long: fmt.Sprintf("PassForge generates passwords and passphrases, scores password strength, suggests fixes, builds a stronger password from a weak one, and makes rotation variants of one you already use. Nothing is stored.\n\n"+
			"Exit codes: 0 = done, and for check a score of %d or more; 1 = weak; 2 = found in a breach; 3 = invalid input or another error.\n\n%s",
			core.WeakThreshold, passwordInputHelp),
		Version:       fmt.Sprintf("%s (commit %s, built %s)", version, commit, date),
		SilenceErrors: true,
		SilenceUsage:  true,
	}

	rootCmd.PersistentFlags().BoolVar(&jsonOutput, "json", false, "output in JSON format")

	rootCmd.AddCommand(generateCmd(&jsonOutput))
	rootCmd.AddCommand(passphraseCmd(&jsonOutput))
	rootCmd.AddCommand(checkCmd(&jsonOutput))
	rootCmd.AddCommand(suggestCmd(&jsonOutput))
	rootCmd.AddCommand(rotateCmd(&jsonOutput))
	rootCmd.AddCommand(improveCmd(&jsonOutput))
	rootCmd.AddCommand(bulkCmd(&jsonOutput))

	return rootCmd
}

// passwordInputHelp closes the help of commands that take a password.
const passwordInputHelp = "A password given as an argument is visible in your shell history and to other processes. Leave it out to be prompted, or pass - to read it from standard input; surrounding whitespace is trimmed from piped input."

// getPassword returns the password from the argument, from piped standard
// input, or from a hidden prompt, in that order.
func getPassword(args []string) (string, error) {
	if len(args) == 1 && args[0] != "-" {
		return args[0], nil
	}

	stat, _ := os.Stdin.Stat()
	if (stat.Mode() & os.ModeCharDevice) == 0 {
		// Piped from stdin
		bytes, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", fmt.Errorf(core.MsgErrReadingStdin, err)
		}
		return strings.TrimSpace(string(bytes)), nil
	}

	// Prompt interactively with hidden echo
	fmt.Fprintf(os.Stderr, "Enter password: ")
	bytes, err := term.ReadPassword(int(os.Stdin.Fd()))
	if err != nil {
		return "", fmt.Errorf(core.MsgErrReadingPassword, err)
	}
	fmt.Fprintln(os.Stderr)
	return string(bytes), nil
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func generateCmd(jsonOutput *bool) *cobra.Command {
	cfg := core.DefaultGeneratorConfig()
	var noUpper, noLower, noDigits, noSymbols bool

	cmd := &cobra.Command{
		Use:   "generate",
		Short: "Generate a random password",
		Long:  "Generate a random password from the enabled character classes: uppercase, lowercase, digits and symbols. Each enabled class appears at least once. Use the --no- flags to leave a class out and --exclude to drop single characters.",
		Example: `  passforge generate
  passforge generate --length 24
  passforge generate --length 6 --no-upper --no-lower --no-symbols
  passforge generate --exclude "0OIl1"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if noUpper {
				cfg.Uppercase = false
			}
			if noLower {
				cfg.Lowercase = false
			}
			if noDigits {
				cfg.Digits = false
			}
			if noSymbols {
				cfg.Symbols = false
			}

			if err := cfg.Validate(); err != nil {
				return err
			}

			pw, err := core.Generate(cfg)
			if err != nil {
				return err
			}
			if *jsonOutput {
				return printJSON(map[string]any{"password": pw})
			}
			fmt.Println(pw)
			return nil
		},
	}

	cmd.Flags().IntVarP(&cfg.Length, "length", "l", cfg.Length, "password length")
	cmd.Flags().BoolVar(&noUpper, "no-upper", false, "exclude uppercase letters")
	cmd.Flags().BoolVar(&noLower, "no-lower", false, "exclude lowercase letters")
	cmd.Flags().BoolVar(&noDigits, "no-digits", false, "exclude digits")
	cmd.Flags().BoolVar(&noSymbols, "no-symbols", false, "exclude symbols")
	cmd.Flags().StringVar(&cfg.ExcludeChars, "exclude", "", "characters to exclude")

	return cmd
}

func passphraseCmd(jsonOutput *bool) *cobra.Command {
	cfg := core.DefaultPassphraseConfig()

	cmd := &cobra.Command{
		Use:   "passphrase",
		Short: "Generate a passphrase from the EFF wordlist",
		Long:  "Generate a passphrase of random words from the EFF Large Wordlist (7776 words). More words make it stronger; four is the default.",
		Example: `  passforge passphrase
  passforge passphrase --words 6 --separator "."
  passforge passphrase --number --capitalize=false`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := cfg.Validate(); err != nil {
				return err
			}

			pp, err := core.GeneratePassphrase(cfg)
			if err != nil {
				return err
			}
			if *jsonOutput {
				return printJSON(map[string]any{"passphrase": pp})
			}
			fmt.Println(pp)
			return nil
		},
	}

	cmd.Flags().IntVarP(&cfg.Words, "words", "w", cfg.Words, "number of words")
	cmd.Flags().StringVarP(&cfg.Separator, "separator", "s", cfg.Separator, "word separator")
	cmd.Flags().BoolVar(&cfg.Capitalize, "capitalize", cfg.Capitalize, "capitalize first letter of each word")
	cmd.Flags().BoolVar(&cfg.AddNumber, "number", cfg.AddNumber, "append a random digit to a random word")

	return cmd
}

func checkCmd(jsonOutput *bool) *cobra.Command {
	var breachCheck bool
	var breachWarnOnly bool

	cmd := &cobra.Command{
		Use:   "check [password|-]",
		Short: "Check the strength of a password",
		Long: fmt.Sprintf("Score a password from %d to %d and list what lowers the score. Labels: Weak below %d, Fair below %d, Strong below %d, Very Strong from %d. The score rates length and character variety, and subtracts for sequences, repeats, keyboard walks and common passwords.\n\n"+
			"--breach looks the password up in Have I Been Pwned. Only the first five characters of its SHA-1 hash are sent. If the lookup fails the command exits with an error, unless --breach-warn-only is set.\n\n"+
			"Exit codes: 0 = score of %d or more, 1 = weak, 2 = found in a breach, 3 = error.\n\n%s",
			core.ScoreMin, core.ScoreMax, core.WeakThreshold, core.StrongThreshold, core.VeryStrongThreshold, core.VeryStrongThreshold, core.WeakThreshold, passwordInputHelp),
		Example: `  passforge check
  passforge check "MyP@ssw0rd"
  passforge check --breach "password123"
  echo "MyP@ssw0rd" | passforge check - --json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			password, err := getPassword(args)
			if err != nil {
				return err
			}

			result := core.Score(password)

			if breachCheck {
				checker := core.NewHIBPChecker()
				breached, err := checker.IsBreached(password)
				if err != nil {
					if breachWarnOnly {
						fmt.Fprintf(os.Stderr, core.MsgWarnBreachFailed, err)
					} else {
						return fmt.Errorf(core.MsgErrBreachInconclusive, err)
					}
				} else if breached {
					result.MarkBreached()
				}
			}

			if *jsonOutput {
				return printJSON(result)
			}

			fmt.Printf("Score: %d/100 — %s\n", result.Score, result.Label)
			fmt.Printf("Entropy: %.1f bits\n", result.Entropy)
			if len(result.Penalties) > 0 {
				fmt.Printf("Issues: %s\n", strings.Join(result.Penalties, "; "))
			}
			if len(result.Suggestions) > 0 {
				fmt.Println("Suggestions:")
				for _, s := range result.Suggestions {
					fmt.Printf("  - %s\n", s)
				}
			}
			if result.Breached {
				fmt.Println("BREACHED: This password has appeared in a known data breach!")
			}

			if result.Breached {
				return core.ErrBreached
			}
			if result.Score < core.WeakThreshold {
				return core.ErrWeak
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&breachCheck, "breach", false, "check against Have I Been Pwned")
	cmd.Flags().BoolVar(&breachWarnOnly, "breach-warn-only", false, "do not fail if breach check is inconclusive")

	return cmd
}

func suggestCmd(jsonOutput *bool) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "suggest [password|-]",
		Short: "Get suggestions to improve a weak password",
		Long:  "Score a password and list what would make it stronger. This command only advises and always exits with code 0; use improve to have a stronger password built for you.\n\n" + passwordInputHelp,
		Example: `  passforge suggest
  passforge suggest "hello123"`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			password, err := getPassword(args)
			if err != nil {
				return err
			}

			result := core.Score(password)

			if *jsonOutput {
				return printJSON(map[string]any{
					"score":       result.Score,
					"label":       result.Label,
					"suggestions": result.Suggestions,
				})
			}

			fmt.Printf("Score: %d/100 — %s\n", result.Score, result.Label)
			if len(result.Suggestions) > 0 {
				fmt.Println("Suggestions:")
				for _, s := range result.Suggestions {
					fmt.Printf("  - %s\n", s)
				}
			} else {
				fmt.Println("No suggestions — this password looks good!")
			}
			return nil
		},
	}

	return cmd
}

func rotateCmd(jsonOutput *bool) *cobra.Command {
	cfg := core.DefaultRotateConfig()

	cmd := &cobra.Command{
		Use:     "rotate [password|-]",
		Aliases: []string{"ssbd"},
		Short:   "Same Same But Different — generate rotation variants of a password",
		Long: fmt.Sprintf("Generate random variants of a password by flipping case and swapping leet-speak characters at randomly chosen positions. Each variant looks different but stays recognizable. Output differs on every run. Built for forced password rotation policies.\n\n"+
			"--intensity sets how much each variant changes, from %d (one character) to %d (two thirds of the changeable characters).\n\n"+
			"--min-score discards variants that score below the given strength (see the check command for scores). If no variant at the chosen intensity can pass, variants that change more or fewer characters are tried. If fewer than --count pass, the ones found are printed and the command exits with an error. The score rates length and variety; every variant can still be derived from the original.\n\n"+
			"With --min-length and --max-length, variants can grow or shrink by up to %d characters via insertions, appends, prepends, or repeat-dropping.\n\n%s",
			core.MinRotateIntensity, core.MaxRotateIntensity, core.MaxLengthDelta, passwordInputHelp),
		Example: `  passforge rotate "p@sSwor4" --count 5
  passforge ssbd "p@sSwor4" -n 5 -i 3
  passforge rotate "p@sSwor4" -n 5 --min-length 8 --max-length 11
  passforge rotate "p@sSwor4" -n 5 --min-score 40`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := cfg.Validate(); err != nil {
				return err
			}

			password, err := getPassword(args)
			if err != nil {
				return err
			}

			// A shortfall still returns the variants found; print them, then
			// report the error.
			variants, err := core.RotateWithConfig(password, cfg)
			if err != nil && (!errors.Is(err, core.ErrNoVariants) || len(variants) == 0) {
				return err
			}

			if *jsonOutput {
				if jsonErr := printJSON(map[string]any{
					"base":     password,
					"variants": variants,
				}); jsonErr != nil {
					return jsonErr
				}
				return err
			}

			for i, v := range variants {
				fmt.Printf("%d: %s\n", i+1, v)
			}
			return err
		},
	}

	cmd.Flags().IntVarP(&cfg.Count, "count", "n", cfg.Count, "number of variants to generate")
	cmd.Flags().IntVarP(&cfg.Intensity, "intensity", "i", cfg.Intensity, fmt.Sprintf("how much each variant changes, %d-%d: 1 = one character, 2 = a sixth, 3 = a third, 4 = half, 5 = two thirds of the changeable characters", core.MinRotateIntensity, core.MaxRotateIntensity))
	cmd.Flags().IntVar(&cfg.MinLength, "min-length", 0, "minimum variant length (default: same as input)")
	cmd.Flags().IntVar(&cfg.MaxLength, "max-length", 0, "maximum variant length (default: same as input)")
	cmd.Flags().BoolVar(&cfg.StrictLength, "strict-length", false, "force all variants to match input length exactly")
	cmd.Flags().IntVar(&cfg.MinScore, "min-score", cfg.MinScore, fmt.Sprintf("discard variants that score below this, %d-%d (default: keep all)", core.ScoreMin, core.ScoreMax))

	return cmd
}

// improveCmd builds the improve command: a stronger password made from the
// one given, by core.Improve.
func improveCmd(jsonOutput *bool) *cobra.Command {
	cfg := core.DefaultImproveConfig()

	cmd := &cobra.Command{
		Use:   "improve [password|-]",
		Short: "Turn a weak password into a stronger one that still resembles it",
		Long: fmt.Sprintf("Build a stronger password from the one you give. Missing character classes are added, then random characters are appended: always --min-added of them (%d by default), then more, up to %d in all, while the score is below --min-score. Output differs on every run.\n\n"+
			"The score rates length and variety, not how guessable your original password is. The appended random characters are what protect the result, so a lower --min-added is allowed but prints a warning.\n\n"+
			"--intensity sets how much of the original changes. At %d it is left as it is, except that one letter changes case when the password has no uppercase or no lowercase letter. From 2 to %d, case and leet-speak swaps change a sixth, a third, half or two thirds of the changeable characters. This differs from rotate, where %d changes one character.\n\n"+
			"If the score is still below --min-score, the password reached is printed and the command exits with an error. A result that still rates Weak exits with code 1, as check does.\n\n%s",
			core.ImproveRecommendedAdded, core.ImproveMaxAdded, core.MinRotateIntensity, core.MaxRotateIntensity, core.MinRotateIntensity, passwordInputHelp),
		Example: `  passforge improve
  passforge improve "summer2024"
  passforge improve "summer2024" --intensity 3 --min-score 80
  passforge improve "summer2024" --json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := cfg.Validate(); err != nil {
				return err
			}

			password, err := getPassword(args)
			if err != nil {
				return err
			}

			// A target out of reach still returns the password reached; print
			// it, then report the error with the one thing that helps.
			result, err := core.Improve(password, cfg)
			switch {
			case errors.Is(err, core.ErrTargetUnreached):
				err = fmt.Errorf(core.MsgHintLowerMinScore, err)
			case err != nil:
				return err
			case result.ScoreAfter < core.WeakThreshold:
				err = core.ErrWeak
			}
			if cfg.MinAdded < core.ImproveRecommendedAdded {
				fmt.Fprintf(cmd.ErrOrStderr(), core.MsgWarnLowMinAdded, cfg.MinAdded, core.ImproveRecommendedAdded)
			}

			if *jsonOutput {
				if jsonErr := printJSON(result); jsonErr != nil {
					return jsonErr
				}
				return err
			}

			if !result.Changed {
				fmt.Printf("Already scores %d/%d — %s. Nothing to improve.\n", result.ScoreAfter, core.ScoreMax, result.Label)
				return err
			}
			fmt.Printf("Improved: %s\n", result.Password)
			fmt.Printf("Score: %d/%d → %d/%d — %s\n", result.ScoreBefore, core.ScoreMax, result.ScoreAfter, core.ScoreMax, result.Label)
			return err
		},
	}

	cmd.Flags().IntVarP(&cfg.Intensity, "intensity", "i", cfg.Intensity, fmt.Sprintf("how much of the original changes, %d-%d: %d = nothing beyond a missing letter case, %d = two thirds of the changeable characters", core.MinRotateIntensity, core.MaxRotateIntensity, core.MinRotateIntensity, core.MaxRotateIntensity))
	cmd.Flags().IntVar(&cfg.MinScore, "min-score", cfg.MinScore, fmt.Sprintf("score the improved password must reach, %d-%d", core.ScoreMin, core.ScoreMax))
	cmd.Flags().IntVar(&cfg.MinAdded, "min-added", cfg.MinAdded, fmt.Sprintf("random characters always appended, 0-%d; fewer than %d is allowed but not recommended", core.ImproveMaxAdded, core.ImproveRecommendedAdded))

	return cmd
}

func bulkCmd(jsonOutput *bool) *cobra.Command {
	cfg := core.DefaultGeneratorConfig()
	var count int
	var noUpper, noLower, noDigits, noSymbols bool

	cmd := &cobra.Command{
		Use:   "bulk",
		Short: "Generate multiple passwords at once",
		Long:  "Generate --count random passwords, one per line. Takes the same character class flags as generate.",
		Example: `  passforge bulk --count 10
  passforge bulk -n 5 --length 20 --no-symbols --json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if noUpper {
				cfg.Uppercase = false
			}
			if noLower {
				cfg.Lowercase = false
			}
			if noDigits {
				cfg.Digits = false
			}
			if noSymbols {
				cfg.Symbols = false
			}

			if err := cfg.Validate(); err != nil {
				return err
			}

			passwords := make([]string, 0, count)
			for i := 0; i < count; i++ {
				pw, err := core.Generate(cfg)
				if err != nil {
					return err
				}
				passwords = append(passwords, pw)
			}

			if *jsonOutput {
				return printJSON(map[string]any{"passwords": passwords})
			}

			for _, pw := range passwords {
				fmt.Println(pw)
			}
			return nil
		},
	}

	cmd.Flags().IntVarP(&count, "count", "n", core.DefaultBulkCount, "number of passwords to generate")
	cmd.Flags().IntVarP(&cfg.Length, "length", "l", cfg.Length, "password length")
	cmd.Flags().BoolVar(&noUpper, "no-upper", false, "exclude uppercase letters")
	cmd.Flags().BoolVar(&noLower, "no-lower", false, "exclude lowercase letters")
	cmd.Flags().BoolVar(&noDigits, "no-digits", false, "exclude digits")
	cmd.Flags().BoolVar(&noSymbols, "no-symbols", false, "exclude symbols")
	cmd.Flags().StringVar(&cfg.ExcludeChars, "exclude", "", "characters to exclude")

	return cmd
}
