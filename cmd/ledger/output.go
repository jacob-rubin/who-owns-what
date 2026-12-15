package main

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jacob-rubin/who-owns-what/internal/ledger"
)

// printOwners prints one row per holder, naming the fund's own row "unissued",
// followed by a TOTAL row.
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

// printTable aligns columns two spaces apart and trims the trailing spaces a
// blank last column would leave.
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
