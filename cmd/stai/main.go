package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/tideland/smalltalk-ai/internal/webui"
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
// Implements: J-01@1/AC-02, J-05@1/AC-01, J-10@9/AC-26, J-14@1/AC-01, J-15@1/AC-01.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("stai", flag.ContinueOnError)
	flags.SetOutput(stderr)
	web := flags.Bool("web", false, "serve the local Web UI")
	directory := flags.String("data-dir", ".", "daemon data directory containing projects/ and briefs/")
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
	if *web {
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
		if err := webui.Run(ctx, *directory, *port, stdout, logOutput); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	flags.Usage()
	return 0
}
