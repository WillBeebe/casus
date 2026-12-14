package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/WillBeebe/casus"
)

const usage = "Usage: casus demo | casus check --observations PATH"

type report struct {
	Schema  string       `json:"schema"`
	Project string       `json:"project"`
	Status  string       `json:"status"`
	Summary string       `json:"summary"`
	Result  casus.Result `json:"result"`
}

func observations(args []string) (casus.Observations, error) {
	if len(args) == 1 && args[0] == "demo" {
		return casus.Demo()
	}
	if len(args) != 3 || args[0] != "check" || args[1] != "--observations" || args[2] == "" {
		return casus.Observations{}, errors.New(usage)
	}
	f, err := os.Open(args[2])
	if err != nil {
		return casus.Observations{}, err
	}
	defer f.Close()
	return casus.Read(f)
}

func run(args []string, out, diagnostics io.Writer) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, usage)
		return 0
	}
	rep := report{Schema: "agent-report/v1", Project: "casus", Status: "error"}
	o, err := observations(args)
	if err != nil {
		fmt.Fprintln(diagnostics, err)
		rep.Summary = "Could not collect valid observations."
		rep.Result.Failures = []string{rep.Summary}
	} else {
		rep.Result = casus.Check(o)
		switch {
		case !rep.Result.Accepted:
			rep.Status, rep.Summary = "attention", "One or more fault checks failed."
		case args[0] == "demo":
			rep.Status, rep.Summary = "ok", "Local simulation passed all transfer and reproduction checks."
		default:
			rep.Status, rep.Summary = "ok", "Submitted observations passed all transfer and reproduction checks."
		}
	}
	if err := json.NewEncoder(out).Encode(rep); err != nil {
		fmt.Fprintln(diagnostics, err)
		return 1
	}
	if !rep.Result.Accepted {
		return 1
	}
	return 0
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
