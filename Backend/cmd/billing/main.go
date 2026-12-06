// Deprecated: billing is kept for one release; use `worker -jobs=renewal -once [-at=...]` instead.
// It runs the shared worker with the renewal job only.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"pay-langgan/internal/workerapp"
)

func main() {
	if err := workerapp.Main(os.Args[1:], workerapp.Preset{Program: "billing", Jobs: workerapp.JobRenewal, Once: true}); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "billing failed:", err)
		}
		os.Exit(1)
	}
}
