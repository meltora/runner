package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/example/app-runner/internal/updater"
	"github.com/example/app-runner/internal/updaterconfig"
)

const maxTrustBytes = 256 << 10

func runCheckTrust(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("check-trust", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	allowEmpty := flags.Bool("allow-empty", false, "accept an unprovisioned trust file with no keys")
	if err := flags.Parse(args); err != nil || flags.NArg() != 1 {
		return fmt.Errorf("usage: update-manifest check-trust [--allow-empty] FILE")
	}
	summary, err := updaterconfig.CheckTrustFile(flags.Arg(0), time.Now().UTC())
	if errors.Is(err, updater.ErrTrustEmpty) && *allowEmpty {
		_, _ = fmt.Fprintln(stdout, "update trust: empty (allowed for this channel; automatic updates stay disabled)")
		return nil
	}
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "update trust: %d keys, threshold %d, %d currently valid\n", summary.Keys, summary.Threshold, summary.Valid)
	return nil
}
