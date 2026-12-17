// Command benchmarks compares Mailnook with Mailpit on the same machine:
// SMTP throughput, the delay before a message shows up, memory, start time
// and binary size. It runs each tool fresh with its default storage, and
// Mailnook a second time on disk, as Mailpit stores by default. It
// draws the medians of several runs as cards in art/.
//
//	go run . run -mailnook ../bin/mailnook -mailpit /path/to/mailpit > run.json
//	go run . chart 'results/*.json' ../art
package main

import (
	"fmt"
	"os"
)

func main() {
	var err error
	switch {
	case len(os.Args) > 1 && os.Args[1] == "run":
		err = run(os.Args[2:])
	case len(os.Args) == 4 && os.Args[1] == "chart":
		err = chart(os.Args[2], os.Args[3])
	default:
		err = fmt.Errorf("usage: go run . run -mailnook BIN -mailpit BIN | go run . chart PATTERN DIR")
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
