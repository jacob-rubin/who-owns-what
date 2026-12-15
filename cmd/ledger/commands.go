package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/jacob-rubin/who-owns-what/internal/ledger"
)

type command struct {
	usage     string
	argCounts []int
	run       func(out io.Writer, l *ledger.Ledger, args []string) error
}

var commands = map[string]command{
	"create-fund":     {"create-fund <name> <total_units>", []int{2}, createFund},
	"create-investor": {"create-investor <name>", []int{1}, createInvestor},
	"issue":           {"issue <fund> <investor> <qty>", []int{3}, issue},
	"transfer":        {"transfer <fund> <from> <to> <qty>", []int{4}, transfer},
	"reverse":         {"reverse <entry_id>", []int{1}, reverse},
	"owners":          {"owners <fund> [--as-of <RFC3339> | --as-of-entry <id>]", []int{1, 3}, owners},
	"history":         {"history <fund>", []int{1}, history},
}

var (
	errUsage               = errors.New("usage")
	errTotalUnitsNotNumber = errors.New("total_units must be a whole number")
	errQuantityNotNumber   = errors.New("quantity must be a whole number")
	errEntryIDNotNumber    = errors.New("entry id must be a whole number")
	errBadAsOfTime         = errors.New("--as-of needs an RFC3339 time, like 2026-01-01T00:00:00Z")
)

// execute checks a command's shape and parses its arguments, then leaves the
// ledger to enforce the rules. A handler returns errUsage for malformed input.
func execute(out io.Writer, l *ledger.Ledger, fields []string) error {
	name, args := fields[0], fields[1:]
	cmd, ok := commands[name]
	if !ok {
		return fmt.Errorf("unknown command %q", name)
	}
	if !slices.Contains(cmd.argCounts, len(args)) {
		return fmt.Errorf("usage: %s", cmd.usage)
	}
	err := cmd.run(out, l, args)
	if errors.Is(err, errUsage) {
		return fmt.Errorf("usage: %s", cmd.usage)
	}
	return err
}

// Command handlers

func createFund(out io.Writer, l *ledger.Ledger, args []string) error {
	units, err := parseNumber(args[1], errTotalUnitsNotNumber)
	if err != nil {
		return err
	}
	id, err := l.CreateFund(args[0], units)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, id)
	return nil
}

func createInvestor(out io.Writer, l *ledger.Ledger, args []string) error {
	id, err := l.CreateInvestor(args[0])
	if err != nil {
		return err
	}
	fmt.Fprintln(out, id)
	return nil
}

func issue(out io.Writer, l *ledger.Ledger, args []string) error {
	qty, err := parseNumber(args[2], errQuantityNotNumber)
	if err != nil {
		return err
	}
	n, err := l.Issue(args[0], args[1], qty)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "entry %d\n", n)
	return nil
}

func transfer(out io.Writer, l *ledger.Ledger, args []string) error {
	qty, err := parseNumber(args[3], errQuantityNotNumber)
	if err != nil {
		return err
	}
	n, err := l.Transfer(args[0], args[1], args[2], qty)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "entry %d\n", n)
	return nil
}

func reverse(out io.Writer, l *ledger.Ledger, args []string) error {
	entryID, err := parseNumber(args[0], errEntryIDNotNumber)
	if err != nil {
		return err
	}
	n, err := l.Reverse(entryID)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "entry %d (reverses %d)\n", n, entryID)
	return nil
}

func owners(out io.Writer, l *ledger.Ledger, args []string) error {
	holdings, err := queryOwners(l, args)
	if err != nil {
		return err
	}
	printOwners(out, l, holdings)
	return nil
}

func history(out io.Writer, l *ledger.Ledger, args []string) error {
	entries, err := l.History(args[0])
	if err != nil {
		return err
	}
	printHistory(out, entries)
	return nil
}

// Argument parsing

func queryOwners(l *ledger.Ledger, args []string) ([]ledger.Holding, error) {
	fund := args[0]
	if len(args) == 1 {
		return l.Owners(fund)
	}
	switch option, value := args[1], args[2]; option {
	case "--as-of":
		t, err := time.Parse(time.RFC3339, value)
		if err != nil {
			return nil, errBadAsOfTime
		}
		return l.OwnersAsOf(fund, t)
	case "--as-of-entry":
		entryID, err := parseNumber(value, errEntryIDNotNumber)
		if err != nil {
			return nil, err
		}
		return l.OwnersAsOfEntry(fund, entryID)
	default:
		return nil, errUsage
	}
}

func parseNumber(s string, errNotNumber error) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, errNotNumber
	}
	return n, nil
}
