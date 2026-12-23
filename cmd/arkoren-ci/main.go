// Command arkoren-ci maintains repository policy and approved release automation.
package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"arkoren.dev/cmd/arkoren-ci/internal/process"
	"arkoren.dev/cmd/arkoren-ci/internal/repository"
	"arkoren.dev/cmd/arkoren-ci/internal/style"
)

// usage describes the implemented boundary, not future release operations.
const usage = `Usage: arkoren-ci inventory [--repo DIRECTORY] [--commit FULL_SHA]
       arkoren-ci release plan --sha FULL_SHA --output DIRECTORY [--repo ROOT] [--evidence FILE] [--initial-module ROOT] [--historical-v1]
       arkoren-ci release evidence --output FILE [--repo ROOT]
        arkoren-ci release tool
        arkoren-ci release notes prepare|audit|inspect|verify|publish [--manifest FILE] [--output FILE] [--repo ROOT]
        arkoren-ci release publish prepare|preflight|tags|verify|releases [--manifest FILE] [--output FILE] [--verification FILE] [--repo ROOT]
        arkoren-ci release policy check [--locked] [--output FILE] [--repo ROOT]
        arkoren-ci release policy activate --output NEW_DIRECTORY [--repo ROOT]
        arkoren-ci style --module ROOT [--pkg PATTERN] [--repo DIRECTORY] [--details]

Development-only maintenance command, never a public module release target.
Publishing requires the trusted main workflow event and exact-green evidence.
inventory emits one JSON document; diagnostics are JSON on stderr.
Without --commit, inventory includes ignored working-tree modules.
--commit validates the exact committed public inventory against its policy.
--repo defaults to the enclosing Git checkout, never the executable location.
style checks the Go 1.28 literal layout rule (.agents/rework/go1.28.md, rule 3):
call-level and top-level literals take one element per line; a nested literal
may sit on one line when it fits in 100 columns and holds one element or a short
flat record. It prints file:line diagnostics. It fails only for modules listed in
.github/style-modules.txt; for others it prints the violation count (all lines with --details).
`

// main maps command outcomes to process status and cancels owned work on signals.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := run(ctx, os.Args[1:], os.Stdout)

	if err != nil {
		data, _ := json.Marshal(map[string]string{"error": err.Error()})
		// A diagnostic failure cannot turn an already-failed command into success.
		_, _ = fmt.Fprintln(os.Stderr, string(data))
		os.Exit(1)
	}
}

// run keeps help offline and inventory output separate from flag diagnostics.
func run(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, err := io.WriteString(stdout, usage)

		return err
	}
	if args[0] == "release" {
		return releaseCommand(ctx, args[1:], stdout)
	}
	if args[0] == "style" {
		return styleCommand(args[1:], stdout)
	}
	if args[0] != "inventory" {
		return fmt.Errorf("unknown command: %s", args[0])
	}
	flags := flag.NewFlagSet("inventory", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	root := flags.String("repo", "", "checkout directory")
	revision := flags.String("commit", "", "exact commit SHA")
	err := flags.Parse(args[1:])

	if errors.Is(err, flag.ErrHelp) {
		_, err := io.WriteString(stdout, usage)

		return err
	}
	if err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("inventory accepts flags only")
	}
	if *root == "" {
		data, err := process.Run(ctx, ".", "git", "", false, "rev-parse", "--show-toplevel")

		if err != nil {
			return fmt.Errorf("resolve repository root; use --repo: %w", err)
		}
		*root = strings.TrimSpace(string(data))
	}
	result, err := repository.Inspect(ctx, *root, *revision)

	if err != nil {
		return err
	}
	data, err := json.Marshal(result)

	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, string(data))

	return err
}

// styleListPath is the committed list of modules that enforce the literal
// layout rule, relative to the repository root. Each migrated module adds
// itself; the file starts without entries.
const styleListPath = ".github/style-modules.txt"

// styleCommand runs the literal layout check for one module. Violations print
// as file:line lines relative to the repository root. A listed module fails on
// any violation; an unlisted one only reports the count (and the lines with
// --details), so unmigrated modules stay green.
func styleCommand(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("style", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	module := flags.String("module", "", "module root relative to the repository")
	pattern := flags.String("pkg", "./...", "module-relative package pattern")
	root := flags.String("repo", ".", "repository root")
	details := flags.Bool("details", false, "print every violation of a module that is not enforced")

	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		_, err := io.WriteString(stdout, usage)

		return err
	} else if err != nil {
		return err
	}
	if *module == "" || flags.NArg() != 0 {
		return fmt.Errorf("style requires --module and accepts flags only")
	}
	enforced, err := style.Enforced(filepath.Join(*root, filepath.FromSlash(styleListPath)), *module)

	if err != nil {
		return err
	}
	violations, err := style.Check(filepath.Join(*root, filepath.FromSlash(*module)), *pattern)

	if err != nil {
		return err
	}
	for _, violation := range violations {
		if !enforced && !*details {
			break
		}
		if _, err := fmt.Fprintln(stdout, strings.TrimPrefix(violation.String(), filepath.ToSlash(*root)+"/")); err != nil {
			return err
		}
	}
	if enforced && len(violations) > 0 {
		return fmt.Errorf("style: %d violations in %s", len(violations), *module)
	}
	status := "not enforced; list it in " + styleListPath
	if enforced {
		status = "enforced"
	}
	_, err = fmt.Fprintf(stdout, "style: %d violations in %s (%s)\n", len(violations), *module, status)

	return err
}
