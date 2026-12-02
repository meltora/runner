package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"

	"github.com/example/app-runner/internal/jobproxy"
)

type jobProxyProbeFlags struct {
	proxy   string
	allowed string
	blocked string
}

func parseJobProxyProbeFlags(args []string) (jobProxyProbeFlags, error) {
	set := flag.NewFlagSet("job-proxy-probe", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	var flags jobProxyProbeFlags
	set.StringVar(&flags.proxy, "proxy", "", "")
	set.StringVar(&flags.allowed, "allowed", "", "")
	set.StringVar(&flags.blocked, "blocked", "", "")
	if err := set.Parse(args); err != nil {
		return jobProxyProbeFlags{}, err
	}
	if set.NArg() != 0 {
		return jobProxyProbeFlags{}, errors.New("job-proxy-probe takes no positional arguments")
	}
	if flags.proxy == "" || flags.allowed == "" || flags.blocked == "" {
		return jobProxyProbeFlags{}, errors.New("job-proxy-probe requires --proxy, --allowed and --blocked")
	}
	if _, _, err := net.SplitHostPort(flags.proxy); err != nil {
		return jobProxyProbeFlags{}, errors.New("job-proxy-probe --proxy must be host:port")
	}
	return flags, nil
}

func cmdJobProxyProbe(args []string) error {
	flags, err := parseJobProxyProbeFlags(args)
	if err != nil {
		return err
	}
	if err := jobproxy.Probe(context.Background(), flags.proxy, flags.allowed, flags.blocked); err != nil {
		return err
	}
	fmt.Fprintln(os.Stdout, "provider proxy reaches "+flags.allowed+" and blocks "+flags.blocked)
	return nil
}
