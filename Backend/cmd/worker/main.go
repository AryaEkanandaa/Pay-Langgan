// Worker runs the background jobs in one process:
//
//	worker [-jobs=renewal,email,payments,platform,retention] [-once] [-at=RFC3339] [-max-conns=N]
//	worker recover-payment -retry-event=ID | -recover-checkout=ID [-session-id=..] | -recover-autopay=ID -request-id=..
//
// Each of renewal, payments, platform and retention runs on one replica at a time
// (PostgreSQL advisory lock), so -jobs can be split over several services.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"pay-langgan/internal/workerapp"
)

func main() {
	if err := workerapp.Main(os.Args[1:], workerapp.Preset{Program: "worker"}); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "worker failed:", err)
		}
		os.Exit(1)
	}
}
