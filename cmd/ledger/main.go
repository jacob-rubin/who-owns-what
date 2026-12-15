// Command ledger is an interactive shell over the who-owns-what ledger. It
// reads one command per line from stdin and keeps everything in memory.
//
//	go run ./cmd/ledger -operator demo < examples/demo.txt
package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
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

// run reads commands from in until EOF and writes results to out. Interactive
// input gets a "> " prompt; piped input echoes each command as "> <line>", so
// the output reads as a transcript. A failed command prints "error: <reason>"
// and the loop continues. run returns only read errors.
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
		fmt.Fprintln(out) // end the last prompt so the shell starts on a new line
	}
	return scanner.Err()
}

const (
	usageCreateFund     = "create-fund <name> <total_units>"
	usageCreateInvestor = "create-investor <name>"
	usageIssue          = "issue <fund> <investor> <qty>"
	usageTransfer       = "transfer <fund> <from> <to> <qty>"
	usageReverse        = "reverse <entry_id>"
	usageOwners         = "owners <fund> [--as-of <RFC3339> | --as-of-entry <id>]"
	usageHistory        = "history <fund>"
)

var (
	errTotalUnitsNotNumber = errors.New("total_units must be a whole number")
	errQuantityNotNumber   = errors.New("quantity must be a whole number")
	errEntryIDNotNumber    = errors.New("entry id must be a whole number")
	errBadAsOfTime         = errors.New("--as-of needs an RFC3339 time, like 2026-01-01T00:00:00Z")
)

func usage(syntax string) error { return fmt.Errorf("usage: %s", syntax) }

// execute runs one command. It checks the command's shape and parses numbers
// and times before calling the ledger, which enforces the rules.
func execute(out io.Writer, l *ledger.Ledger, fields []string) error {
	cmd, args := fields[0], fields[1:]
	switch cmd {
	case "create-fund":
		if len(args) != 2 {
			return usage(usageCreateFund)
		}
		units, err := strconv.Atoi(args[1])
		if err != nil {
			return errTotalUnitsNotNumber
		}
		id, err := l.CreateFund(args[0], units)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, id)

	case "create-investor":
		if len(args) != 1 {
			return usage(usageCreateInvestor)
		}
		id, err := l.CreateInvestor(args[0])
		if err != nil {
			return err
		}
		fmt.Fprintln(out, id)

	case "issue":
		if len(args) != 3 {
			return usage(usageIssue)
		}
		qty, err := strconv.Atoi(args[2])
		if err != nil {
			return errQuantityNotNumber
		}
		n, err := l.Issue(args[0], args[1], qty)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "entry %d\n", n)

	case "transfer":
		if len(args) != 4 {
			return usage(usageTransfer)
		}
		qty, err := strconv.Atoi(args[3])
		if err != nil {
			return errQuantityNotNumber
		}
		n, err := l.Transfer(args[0], args[1], args[2], qty)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "entry %d\n", n)

	case "reverse":
		if len(args) != 1 {
			return usage(usageReverse)
		}
		entryID, err := strconv.Atoi(args[0])
		if err != nil {
			return errEntryIDNotNumber
		}
		n, err := l.Reverse(entryID)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "entry %d (reverses %d)\n", n, entryID)

	case "owners":
		holdings, err := owners(l, args)
		if err != nil {
			return err
		}
		printOwners(out, l, holdings)

	case "history":
		if len(args) != 1 {
			return usage(usageHistory)
		}
		entries, err := l.History(args[0])
		if err != nil {
			return err
		}
		printHistory(out, entries)

	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
	return nil
}

// owners runs "owners <fund>", optionally with --as-of or --as-of-entry.
func owners(l *ledger.Ledger, args []string) ([]ledger.Holding, error) {
	switch {
	case len(args) == 1:
		return l.Owners(args[0])
	case len(args) == 3 && args[1] == "--as-of":
		t, err := time.Parse(time.RFC3339, args[2])
		if err != nil {
			return nil, errBadAsOfTime
		}
		return l.OwnersAsOf(args[0], t)
	case len(args) == 3 && args[1] == "--as-of-entry":
		entryID, err := strconv.Atoi(args[2])
		if err != nil {
			return nil, errEntryIDNotNumber
		}
		return l.OwnersAsOfEntry(args[0], entryID)
	default:
		return nil, usage(usageOwners)
	}
}

// printOwners prints one row per holder, with the fund's own row named
// "unissued", and a TOTAL row last.
func printOwners(out io.Writer, l *ledger.Ledger, holdings []ledger.Holding) {
	rows := [][]string{{"HOLDER", "NAME", "UNITS"}}
	total := 0
	for _, h := range holdings {
		name := "unissued"
		if inv, ok := l.Investor(h.Holder); ok {
			name = inv.Name
		}
		rows = append(rows, []string{h.Holder, name, strconv.Itoa(h.Units)})
		total += h.Units
	}
	rows = append(rows, []string{"TOTAL", "", strconv.Itoa(total)})
	printTable(out, rows)
}

// printHistory prints one row per entry. Times are RFC3339 in UTC, and
// REVERSED_ENTRY_ID is blank except on reversals.
func printHistory(out io.Writer, entries []ledger.Entry) {
	rows := [][]string{{"ID", "TYPE", "FROM", "TO", "UNITS", "RECORDED_AT", "BY", "REVERSED_ENTRY_ID"}}
	for _, e := range entries {
		reverses := ""
		if e.Reverses != 0 {
			reverses = strconv.Itoa(e.Reverses)
		}
		rows = append(rows, []string{
			strconv.Itoa(e.ID), e.Type, e.From, e.To, strconv.Itoa(e.Quantity),
			e.RecordedAt.UTC().Format(time.RFC3339), e.RecordedBy, reverses,
		})
	}
	printTable(out, rows)
}

// printTable aligns rows into columns two spaces apart and trims trailing
// spaces, which a blank last column would otherwise leave behind.
func printTable(out io.Writer, rows [][]string) {
	var buf bytes.Buffer
	w := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	for _, row := range rows {
		fmt.Fprintln(w, strings.Join(row, "\t"))
	}
	w.Flush()
	for _, line := range strings.SplitAfter(buf.String(), "\n") {
		if line != "" {
			fmt.Fprintln(out, strings.TrimRight(line, " \n"))
		}
	}
}
