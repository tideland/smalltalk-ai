package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

const version = "dev"

// main runs the ide command and exits with its status code.
//
// Implements: J-01@1/AC-02.
func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run handles command-line arguments, writes to stdout and stderr, and returns
// the process exit code: 0 for success or help, and 2 for invalid arguments.
//
// Implements: J-01@1/AC-02.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("ide", flag.ContinueOnError)
	flags.SetOutput(stderr)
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
		fmt.Fprintf(stdout, "ide %s\n", version)
		return 0
	}
	flags.Usage()
	return 0
}
