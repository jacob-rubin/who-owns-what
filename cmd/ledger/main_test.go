package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/jacob-rubin/who-owns-what/internal/ledger"
)

var demoTime = time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)

// runScript runs input as piped (non-interactive) input against a new ledger
// whose clock is fixed at demoTime.
func runScript(t *testing.T, operator, input string) string {
	t.Helper()
	l := ledger.New(func() time.Time { return demoTime }, operator)
	var out bytes.Buffer
	if err := run(strings.NewReader(input), &out, l, false); err != nil {
		t.Fatalf("run: %v", err)
	}
	return out.String()
}

func TestREPL(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			"create a fund",
			"create-fund Growth 100\n",
			"> create-fund Growth 100\nfund-1\n",
		},
		{
			"name with a space",
			"create-fund Growth Fund 100\n",
			"> create-fund Growth Fund 100\nerror: usage: create-fund <name> <total_units>\n",
		},
		{
			"quantity not a number",
			"issue fund-1 inv-1 ten\n",
			"> issue fund-1 inv-1 ten\nerror: quantity must be a whole number\n",
		},
		{
			"unknown command",
			"frobnicate\n",
			"> frobnicate\nerror: unknown command \"frobnicate\"\n",
		},
		{
			"bad --as-of time",
			"owners fund-1 --as-of yesterday\n",
			"> owners fund-1 --as-of yesterday\nerror: --as-of needs an RFC3339 time, like 2026-01-01T00:00:00Z\n",
		},
		{
			"both --as-of flags",
			"owners fund-1 --as-of 2026-01-01T00:00:00Z --as-of-entry 1\n",
			"> owners fund-1 --as-of 2026-01-01T00:00:00Z --as-of-entry 1\nerror: usage: owners <fund> [--as-of <RFC3339> | --as-of-entry <id>]\n",
		},
		{
			"blank line and comment",
			"\n# comment\n",
			"",
		},
		{
			"valid command after an error",
			"frobnicate\ncreate-fund Growth 100\n",
			"> frobnicate\nerror: unknown command \"frobnicate\"\n> create-fund Growth 100\nfund-1\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := runScript(t, "tester", tc.input); got != tc.want {
				t.Errorf("output =\n%s\nwant\n%s", got, tc.want)
			}
		})
	}
}

func TestRunReturnsReadError(t *testing.T) {
	readErr := errors.New("read failed")
	l := ledger.New(func() time.Time { return demoTime }, "tester")
	if err := run(iotest.ErrReader(readErr), &bytes.Buffer{}, l, false); !errors.Is(err, readErr) {
		t.Fatalf("run: err = %v, want %v", err, readErr)
	}
}

func TestDemo(t *testing.T) {
	script, err := os.ReadFile("../../examples/demo.txt")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../../examples/demo-output.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := runScript(t, "demo", string(script)); got != string(want) {
		t.Errorf("demo output =\n%s\nwant (examples/demo-output.txt)\n%s", got, want)
	}
}
