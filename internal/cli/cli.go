// Package cli parses the ytif command line.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/undervoke/agent-protocol-kit/session"
	"github.com/undervoke/ytif/internal/allow"
	"github.com/undervoke/ytif/internal/board"
	"github.com/undervoke/ytif/internal/check"
	"github.com/undervoke/ytif/internal/cirecords"
	"github.com/undervoke/ytif/internal/gate"
	"github.com/undervoke/ytif/internal/gitx"
	"github.com/undervoke/ytif/internal/guard"
	"github.com/undervoke/ytif/internal/initcmd"
	"github.com/undervoke/ytif/internal/inventory"
	"github.com/undervoke/ytif/internal/launch"
	"github.com/undervoke/ytif/internal/record"
	"github.com/undervoke/ytif/internal/storage"
)

const usageText = `usage: ytif <command> [flags]

gates:
  commit                 run verifications enabled at commit
  push                   run verifications selected for push
  ci                     run all verifications

other:
  migrate                convert the legacy inventory to ytif-verifications.yaml
  init [--hosts LIST] [--jobs N]
                         pin this ytif, wire gates, register selected agent hosts,
                         and set this machine's gate process limit
  list                   show verifications and reconciliation findings
  board [--out PATH]     write the verification board as one HTML file and open it
  guard [--host cursor]   agent hook: refuse long verification runs over the guard limit
  allow [DURATION|--off] lift the verification time limit for DURATION
  update                 replace the ytif on PATH with the latest release
  version                print the version

Inside a Go module that pins ytif, commands other than update, init and migrate
run the pinned version.

gate flags:
  --report github        emit GitHub Actions annotations
  --hook                 record commit/push as a hook-triggered run
  --records PATH         record file (required for CI recording)
  --base REF             comparison base (scope comes from the ledger)
  --profile NAME         CI policy profile (ci only)
  --head REF             comparison head for explicit CI context
  --target-branch NAME   target identity for an explicit CI comparison
  --jobs N               bound concurrent processes (git config ytif.jobs, else 4)
`

// Run executes one command and returns its exit code.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer, version string) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return gate.ExitUsage
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	cmd, rest := args[0], args[1:]
	switch cmd {
	case check.GateCommit, check.GatePush, check.GateCI:
		return runGate(ctx, cmd, rest, stdin, stdout, stderr)
	case "migrate":
		if len(rest) != 0 {
			fmt.Fprintln(stderr, "ytif migrate: takes no arguments")
			return gate.ExitUsage
		}
		root, code := repoRoot(stderr)
		if code != 0 {
			return code
		}
		if err := inventory.Migrate(root, stdout); err != nil {
			fmt.Fprintf(stderr, "ytif migrate: %v\n", err)
			return gate.ExitUsage
		}
		return gate.ExitPass
	case "init":
		return runInit(rest, stdin, stdout, stderr, version)
	case "list":
		return runList(ctx, rest, stdout, stderr)
	case "board":
		return runBoard(rest, stdout, stderr)
	case "guard":
		return runGuard(rest, stdin, stdout, stderr)
	case "allow":
		return runAllow(rest, stdout, stderr)
	case "update":
		if len(rest) != 0 {
			fmt.Fprintf(stderr, "ytif update: takes no arguments\n%s", usageText)
			return gate.ExitUsage
		}
		return launch.Update(stdout, stderr, version)
	case "version", "--version":
		fmt.Fprintln(stdout, version)
		return gate.ExitPass
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usageText)
		return gate.ExitPass
	}
	fmt.Fprintf(stderr, "ytif: unknown command %q\n%s", cmd, usageText)
	return gate.ExitUsage
}

func runGate(ctx context.Context, name string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs, report, records := gateFlags(name, stderr)
	var hook bool
	if name == check.GateCommit || name == check.GatePush {
		fs.BoolVar(&hook, "hook", false, "record this hook-triggered run")
	}
	jobs := fs.Int("jobs", 0, "run at most N processes at once (default: git config "+gate.JobsKey+", else "+strconv.Itoa(gate.DefaultJobs)+")")
	base := fs.String("base", "", "comparison base (scope comes from the ledger)")
	var profile, head, targetBranch string
	if name == check.GateCI {
		fs.StringVar(&profile, "profile", "", "CI policy profile")
		fs.StringVar(&head, "head", "", "comparison head; does not change the checkout")
		fs.StringVar(&targetBranch, "target-branch", "", "target branch identity for the comparison")
	}
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return usageError(stderr, fs, "takes no arguments")
	}
	if *report != "" && *report != "github" {
		return usageError(stderr, fs, fmt.Sprintf("--report %q: want github", *report))
	}
	if *jobs < 1 && given(fs, "jobs") {
		return usageError(stderr, fs, fmt.Sprintf("--jobs %d: want 1 or more", *jobs))
	}
	root, code := repoRoot(stderr)
	if code != 0 {
		return code
	}
	var refs io.Reader
	if name == check.GatePush && pipedStdin(stdin) {
		refs = stdin
	}
	return gate.Run(ctx, root, gate.Options{
		Gate: name, Base: deref(base), Profile: profile, Head: head, TargetBranch: targetBranch,
		Jobs: *jobs, Report: *report, Records: *records, Stdin: refs,
		Record: hook || name == check.GateCI && *records != "",
		Stdout: stdout, Stderr: stderr, Sources: sources(), Config: configChecker(),
	})
}

func runList(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	summary := fs.Bool("summary", false, "print only counts")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return usageError(stderr, fs, "takes no arguments")
	}
	root, code := repoRoot(stderr)
	if code != 0 {
		return code
	}
	return gate.List(ctx, root, sources(), configChecker(), stdout, stderr, *summary)
}

func runBoard(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("board", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("out", "", "write the board to PATH and do not open it")
	var paths multiFlag
	fs.Var(&paths, "records", "record file to read (repeatable); default: local records")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return usageError(stderr, fs, "takes no arguments")
	}
	root, code := repoRoot(stderr)
	if code != 0 {
		return code
	}
	common, err := gitx.CommonDir(root)
	if err != nil {
		fmt.Fprintf(stderr, "ytif: %v\n", err)
		return gate.ExitUsage
	}
	now := time.Now()
	var lines []record.Line
	var malformed int
	var localStorage *storage.Pool
	if len(paths) == 0 {
		status, maintenanceErr := record.Maintain(common, now)
		localStorage = &status
		if errors.Is(maintenanceErr, storage.ErrBusy) {
			if receipt, err := storage.ReadReceipt(common); err == nil {
				status = receipt.Local
			}
		} else if maintenanceErr != nil {
			fmt.Fprintf(stderr, "ytif: record maintenance: %v\n", maintenanceErr)
		}
		lines, malformed, err = record.ReadManaged(common)
	} else {
		lines, malformed, err = record.Read(paths)
	}
	if err != nil {
		fmt.Fprintf(stderr, "ytif: %v\n", err)
		if localStorage == nil {
			return gate.ExitUsage
		}
		localStorage.Error = err.Error()
	}
	if malformed > 0 {
		fmt.Fprintf(stderr, "ytif: skipped %d malformed record lines\n", malformed)
	}
	src := board.Sources{Local: lines, LocalStorage: localStorage}
	if _, ok := cirecords.Origin(root); ok {
		client := cirecords.Client{Token: cirecords.Token()}
		result, err := client.Sync(root, common, now)
		if err != nil {
			fmt.Fprintf(stderr, "ytif: CI records: %s; showing cached records\n", strings.ReplaceAll(err.Error(), "\n", "; "))
		}
		src.Remote, src.RemoteBranch, src.Status = result.Lines, result.Branch, &result.Status
	}
	if src.Branch, err = gitx.Branch(root); err != nil {
		fmt.Fprintf(stderr, "ytif: %v\n", err)
		return gate.ExitUsage
	}
	html, err := board.Render(board.Assets, root, src, now)
	if err != nil {
		fmt.Fprintf(stderr, "ytif: %v\n", err)
		return gate.ExitUsage
	}
	path := *out
	if path == "" {
		path = board.DefaultPath(common)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fmt.Fprintf(stderr, "ytif: %v\n", err)
		return gate.ExitUsage
	}
	if err := os.WriteFile(path, html, 0o644); err != nil {
		fmt.Fprintf(stderr, "ytif: %v\n", err)
		return gate.ExitUsage
	}
	fmt.Fprintln(stdout, path)
	if *out == "" {
		if err := board.Open(path); err != nil {
			fmt.Fprintf(stderr, "ytif: open the board yourself: %v\n", err)
		}
	}
	return gate.ExitPass
}

func runAllow(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("allow", flag.ContinueOnError)
	fs.SetOutput(stderr)
	off := fs.Bool("off", false, "withdraw the permission now")
	if err := fs.Parse(args); err != nil || fs.NArg() > 1 || *off && fs.NArg() != 0 {
		return usageError(stderr, fs, "takes a DURATION or --off")
	}
	root, code := repoRoot(stderr)
	if code != 0 {
		return code
	}
	common, err := gitx.CommonDir(root)
	if err != nil {
		fmt.Fprintf(stderr, "ytif: %v\n", err)
		return gate.ExitUsage
	}
	now := time.Now()
	switch {
	case *off:
		err = allow.Clear(common)
	case fs.NArg() == 1:
		d, perr := time.ParseDuration(fs.Arg(0))
		if perr != nil || d <= 0 {
			return usageError(stderr, fs, fmt.Sprintf("%q: want a positive duration such as 8h or 90m", fs.Arg(0)))
		}
		err = allow.Set(common, now.Add(d))
	}
	if err != nil {
		fmt.Fprintf(stderr, "ytif: %v\n", err)
		return gate.ExitUsage
	}
	if until, ok := allow.Until(common, now); ok {
		fmt.Fprintf(stdout, "agents may exceed the verification time limit until %s\n", until.Local().Format("2006-01-02 15:04 MST"))
	} else {
		fmt.Fprintln(stdout, "agents are held to the verification time limit")
	}
	return gate.ExitPass
}

func gateFlags(name string, stderr io.Writer) (*flag.FlagSet, *string, *string) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	report := fs.String("report", "", "annotation format: github")
	records := fs.String("records", "", "record file (required for CI recording)")
	return fs, report, records
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func repoRoot(stderr io.Writer) (string, int) {
	root, err := gitx.Root(".")
	if err != nil {
		fmt.Fprintf(stderr, "ytif: not inside a git repository: %v\n", err)
		return "", gate.ExitUsage
	}
	return root, 0
}

func usageError(stderr io.Writer, fs *flag.FlagSet, msg string) int {
	fmt.Fprintf(stderr, "ytif %s: %s\n%s", fs.Name(), msg, usageText)
	return gate.ExitUsage
}

// pipedStdin reports whether stdin carries data from a pipe or file rather
// than a terminal, so a manual push run never blocks on keyboard input.
func pipedStdin(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return r != nil
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice == 0
}

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

func runInit(args []string, stdin io.Reader, stdout, stderr io.Writer, version string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	hosts := fs.String("hosts", "", "comma-separated claude-code,codex,opencode,kilo,cursor,pi; none for gates only (default: prompt)")
	jobs := fs.Int("jobs", 0, "processes gates run at once on this machine, stored as git config "+gate.JobsKey+" (default: prompt)")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return gate.ExitPass
		}
		return gate.ExitUsage
	}
	if fs.NArg() != 0 {
		return usageError(stderr, fs, "takes no positional arguments")
	}
	if *jobs < 1 && given(fs, "jobs") {
		return usageError(stderr, fs, fmt.Sprintf("--jobs %d: want 1 or more", *jobs))
	}
	root, code := repoRoot(stderr)
	if code != 0 {
		return code
	}
	selected, err := initcmd.SelectHosts(root, *hosts, stdin, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "ytif init: %v\n", err)
		return gate.ExitUsage
	}
	n, err := initcmd.SelectJobs(root, *jobs, stdin, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "ytif init: %v\n", err)
		return gate.ExitUsage
	}
	return initcmd.Run(root, version, selected, n, stdout, stderr)
}

// given reports whether the command line set the named flag.
func given(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}

// guardSurfaces are the hosts whose events Agent Protocol Kit reads. The codex
// host is also Codex CLI, which runs the hooks of the same file.
var guardSurfaces = map[string]session.Surface{
	"claude-code": session.ClaudeCode,
	"codex":       session.CodexDesktop,
	"opencode":    session.OpenCode,
	"pi":          session.Pi,
}

func runGuard(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("guard", flag.ContinueOnError)
	fs.SetOutput(stderr)
	host := fs.String("host", "", "the agent whose event to read: claude-code, codex, opencode, pi, or cursor (default: a bare PreToolUse payload)")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return gate.ExitPass
		}
		return gate.ExitUsage
	}
	if fs.NArg() != 0 {
		return usageError(stderr, fs, "takes no positional arguments")
	}
	switch *host {
	case "":
		guard.RunPreToolUse(stdin, stdout, stderr)
	case "cursor":
		guard.RunCursor(stdin, stdout, stderr)
	default:
		surface, ok := guardSurfaces[*host]
		if !ok {
			return usageError(stderr, fs, "unknown host: "+*host)
		}
		if err := guard.Run(surface, stdin, stdout, stderr); err != nil {
			fmt.Fprintf(stderr, "ytif guard: %v\n", err)
			return gate.ExitFail // hosts read ExitUsage as a refusal
		}
	}
	return gate.ExitPass
}
