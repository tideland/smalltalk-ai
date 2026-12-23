package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/tideland/smalltalk-ai/internal/webui"
	"github.com/tideland/smalltalk-ai/internal/workspace"
)

const version = "dev"

// main runs the stai command and exits with its status code.
//
// Implements: J-01@1/AC-02, J-15@1/AC-01.
func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run handles command-line arguments, writes to stdout and stderr, and returns
// the process exit code: 0 for success or help, 1 for server failure, and 2 for
// invalid arguments.
//
// Implements: J-01@1/AC-02, J-05@1/AC-01, J-10@9/AC-26, J-14@1/AC-01, J-15@1/AC-01, J-17@1/AC-11, J-17@1/AC-13, J-20@1/AC-16, J-20@4/AC-24.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("stai", flag.ContinueOnError)
	flags.SetOutput(stderr)
	export := flags.String("export-demobank", "", "create a fresh saved DemoBank .db file and exit")
	var start webui.Startup
	flags.StringVar(&start.Project, "project", "", "open a project by name")
	flags.StringVar(&start.Copy, "copy-from", "", "initialize a new project from a saved .db file")
	flags.StringVar(&start.Entry, "entry", "DemoApplication", "entry class for --run")
	flags.BoolVar(&start.Diagnostics, "diagnostics", false, "enable read-only execution diagnostics with --run")
	flags.BoolVar(&start.Direct, "run", false, "run the selected project directly")
	web := flags.Bool("web", false, "serve the local Web UI")
	directory := flags.String("data-dir", ".", "daemon data directory containing projects/, briefs/ and files/")
	port := flags.Int("port", 0, "loopback HTTP port (0 selects an available port)")
	logPath := flags.String("log-file", "", "append Web UI logs to a file")
	showVersion := flags.Bool("version", false, "print version and exit")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected argument: %s\n", flags.Arg(0))
		return 2
	}
	if *showVersion {
		fmt.Fprintf(stdout, "stai %s\n", version)
		return 0
	}
	var invalid string
	if start.Diagnostics && !start.Direct {
		invalid = "--diagnostics needs --run"
	}
	flags.Visit(func(option *flag.Flag) {
		switch option.Name {
		case "entry", "project", "copy-from", "export-demobank":
			if strings.TrimSpace(option.Value.String()) == "" {
				invalid = "--" + option.Name + " needs a nonempty value"
			} else if option.Name == "entry" && !start.Direct {
				invalid = "--entry needs --run"
			}
		}
	})
	if invalid != "" {
		fmt.Fprintln(stderr, invalid)
		return 2
	}
	if (start.Direct || start.Copy != "") && start.Project == "" {
		fmt.Fprintln(stderr, "--project is required for --run and --copy-from")
		return 2
	}
	if *export != "" {
		if *web || start.Project != "" || !strings.HasSuffix(*export, ".db") {
			fmt.Fprintln(stderr, "use --export-demobank FILE.db separately from project launch")
			return 2
		}
		if err := exportDemoBank(*export); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "Initial project:", *export)
		return 0
	}
	if *web || start.Project != "" {
		logOutput := io.Discard
		if *logPath != "" {
			file, err := os.OpenFile(*logPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			defer file.Close()
			logOutput = file
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := webui.RunStartup(ctx, *directory, *port, stdout, logOutput, start); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	flags.Usage()
	return 0
}

// exportDemoBank publishes a validated saved copy of the bundled classes,
// Briefs and MCP definitions without reading any user project or host registry.
//
// Implements: J-17@1/AC-13.
func exportDemoBank(path string) (err error) {
	dir, err := os.MkdirTemp("", "stai-bank-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	source := filepath.Join(dir, "initial.db")
	service := workspace.NewWithSourceExecution(nil)
	defer func() { err = errors.Join(err, service.Shutdown()) }()
	if err := service.Open(source, true); err != nil {
		return err
	}
	if err := service.StageBank(service.Snapshot().ID); err != nil {
		return err
	}
	if err := service.Save(); err != nil {
		return err
	}
	return service.CopySavedProject(source, path)
}
