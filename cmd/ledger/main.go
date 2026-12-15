// Command ledger is an interactive shell over the who-owns-what ledger. It
// reads one command per line from stdin and keeps everything in memory.
//
//	go run ./cmd/ledger -operator demo < examples/demo.txt
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/jacob-rubin/who-owns-what/internal/ledger"
)

func main() {
	operator := flag.String("operator", "unknown", "name recorded as recorded_by on every entry")
	flag.Parse()

	info, err := os.Stdin.Stat()
	interactive := err == nil && info.Mode()&os.ModeCharDevice != 0
	if err := run(os.Stdin, os.Stdout, ledger.New(time.Now, *operator), interactive); err != nil {
		fmt.Fprintln(os.Stderr, "error reading input:", err)
		os.Exit(1)
	}
}

// run executes commands from in until EOF. Interactive input gets a "> "
// prompt; piped input echoes each command so the output reads as a transcript.
// A failed command prints "error: <reason>" and the loop continues, so run
// returns only read errors.
func run(in io.Reader, out io.Writer, l *ledger.Ledger, interactive bool) error {
	scanner := bufio.NewScanner(in)
	for {
		if interactive {
			fmt.Fprint(out, "> ")
		}
		if !scanner.Scan() {
			break
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !interactive {
			fmt.Fprintf(out, "> %s\n", line)
		}
		if err := execute(out, l, strings.Fields(line)); err != nil {
			fmt.Fprintf(out, "error: %v\n", err)
		}
	}
	if interactive {
		fmt.Fprintln(out) // leave the shell prompt on a fresh line
	}
	return scanner.Err()
}
