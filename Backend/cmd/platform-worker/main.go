// Deprecated: platform-worker is kept for one release; use `worker -jobs=platform` instead.
// It runs the shared worker with the platform job only.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"pay-langgan/internal/workerapp"
)

func main() {
	if err := workerapp.Main(os.Args[1:], workerapp.Preset{Program: "platform-worker", Jobs: workerapp.JobPlatform}); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "platform-worker failed:", err)
		}
		os.Exit(1)
	}
}
