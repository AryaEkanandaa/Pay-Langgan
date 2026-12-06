// Deprecated: payments is kept for one release; use `worker -jobs=payments (recovery: worker recover-payment ...)` instead.
// It runs the shared worker with the payments job only.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"pay-langgan/internal/workerapp"
)

func main() {
	if err := workerapp.Main(os.Args[1:], workerapp.Preset{Program: "payments", Jobs: workerapp.JobPayments, Recovery: true}); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "payments failed:", err)
		}
		os.Exit(1)
	}
}
