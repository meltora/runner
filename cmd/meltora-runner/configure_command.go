package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/example/app-runner/internal/config"
	"github.com/example/app-runner/internal/daemon"
	"github.com/example/app-runner/internal/identity"
	"github.com/example/app-runner/internal/jobnetwork"
	"github.com/example/app-runner/internal/remoteconfig"
)

const configureFlagHelp = "--non-interactive together with --provider-env NAME=VALUE, --provider-binary PATH and --acknowledge-direct as needed"

var providerDisplayNames = map[string]string{
	"codex":    "Codex",
	"claude":   "Claude Code",
	"opencode": "OpenCode",
}

func providerDisplayName(provider string) string {
	if name, ok := providerDisplayNames[provider]; ok {
		return name
	}
	return provider
}

type configureDependencies struct {
	input    io.Reader
	output   io.Writer
	terminal bool
	newFetch func(stateDir, gatewayURL string) (remoteconfig.FetchFunc, error)
	sleep    func(context.Context, time.Duration) error
	signIn   func(providerSignInRequest) error
	doctor   func(stateDir string) error
}

type configureOptions struct {
	gateway           string
	gatewayFromFile   bool
	stateDir          string
	stateDirSet       bool
	providerEnv       map[string]string
	providerBinary    string
	acknowledgeDirect bool
	nonInteractive    bool
	previewHosting    string
	signIn            bool
	noDoctor          bool
	supervisor        string
	noHerdr           bool
	removeHerdr       bool
}

func cmdConfigure(args []string) error {
	return cmdConfigureWithDependencies(args, configureDependencies{
		input: os.Stdin, output: os.Stdout, terminal: stdinIsTerminal(), newFetch: newRemoteFetch,
		signIn: systemProviderSignIn,
		doctor: func(stateDir string) error { return cmdDoctor([]string{"--state-dir", stateDir}) },
	})
}

func newRemoteFetch(stateDir, gatewayURL string) (remoteconfig.FetchFunc, error) {
	fetcher, err := remoteconfig.NewFetcher(stateDir, gatewayURL)
	if err != nil {
		return nil, err
	}
	return fetcher.Fetch, nil
}

func stdinIsTerminal() bool {
	info, err := os.Stdin.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func parseConfigureFlags(args []string) (configureOptions, error) {
	opts := configureOptions{providerEnv: map[string]string{}}
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		name := args[i]
		switch name {
		case "--acknowledge-direct":
			opts.acknowledgeDirect = true
			continue
		case "--non-interactive":
			opts.nonInteractive = true
			continue
		case "--sign-in":
			opts.signIn = true
			continue
		case "--no-doctor":
			opts.noDoctor = true
			continue
		case "--no-herdr":
			opts.noHerdr = true
			continue
		case "--remove-herdr":
			opts.removeHerdr = true
			continue
		case "--gateway", "--state-dir", "--provider-env", "--provider-binary", "--preview-hosting", "--supervisor":
		default:
			return opts, fmt.Errorf("unknown flag %s", name)
		}
		if name != "--provider-env" && seen[name] {
			return opts, fmt.Errorf("flag %s may only be provided once", name)
		}
		seen[name] = true
		if i+1 >= len(args) || args[i+1] == "" {
			return opts, fmt.Errorf("flag %s requires a non-empty value", name)
		}
		i++
		value := args[i]
		switch name {
		case "--gateway":
			opts.gateway = value
		case "--state-dir":
			opts.stateDir = value
			opts.stateDirSet = true
		case "--preview-hosting":
			if value != "on" && value != "off" {
				return opts, fmt.Errorf("--preview-hosting must be on or off")
			}
			opts.previewHosting = value
		case "--supervisor":
			if value != "auto" && value != "herdr" && value != "tmux" && value != "direct" {
				return opts, fmt.Errorf("--supervisor must be auto, herdr, tmux or direct")
			}
			opts.supervisor = value
		case "--provider-binary":
			if !filepath.IsAbs(value) {
				return opts, fmt.Errorf("--provider-binary must be an absolute path")
			}
			opts.providerBinary = value
		case "--provider-env":
			variable, setting, ok := strings.Cut(value, "=")
			if !ok || variable == "" || setting == "" {
				return opts, fmt.Errorf("--provider-env must be NAME=VALUE")
			}
			if _, exists := opts.providerEnv[variable]; exists {
				return opts, fmt.Errorf("--provider-env %s may only be provided once", variable)
			}
			opts.providerEnv[variable] = setting
		}
	}
	if opts.signIn && opts.nonInteractive {
		return opts, fmt.Errorf("--sign-in needs a terminal and cannot be combined with --non-interactive")
	}
	if opts.removeHerdr && (opts.supervisor != "" || opts.noHerdr) {
		return opts, fmt.Errorf("--remove-herdr cannot be combined with --supervisor or --no-herdr")
	}
	if opts.gateway != "" {
		if _, err := remoteconfig.ConfigurationURL(opts.gateway); err != nil {
			return opts, fmt.Errorf("--gateway: %w", err)
		}
	}
	if opts.stateDir == "" {
		opts.stateDir = config.Default().StateDir
		config.WarnIfLegacyDefaultStateDir(opts.stateDir)
	}
	absolute, err := filepath.Abs(opts.stateDir)
	if err != nil {
		return opts, err
	}
	opts.stateDir = absolute
	return opts, nil
}

type configurePrompter struct {
	reader *bufio.Reader
	output io.Writer
}

func (p configurePrompter) ask(prompt string) (string, error) {
	fmt.Fprint(p.output, prompt)
	line, err := p.reader.ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || line == "") {
		return "", fmt.Errorf("configure input ended before all questions were answered")
	}
	return strings.TrimSpace(line), nil
}

func cmdConfigureWithDependencies(args []string, deps configureDependencies) error {
	opts, err := parseConfigureFlags(args)
	if err != nil {
		return err
	}
	if !identity.NewStore(opts.stateDir).Enrolled() {
		return remoteconfig.ErrNotEnrolled
	}
	runnerID, err := daemon.ReadRunnerID(opts.stateDir)
	if err != nil {
		return remoteconfig.ErrNotEnrolled
	}
	if opts.gateway == "" {
		stored, ok, err := loadStoredGatewayURL(opts.stateDir)
		if err != nil {
			return err
		}
		if !ok {
			return errNoKnownGateway
		}
		opts.gateway, opts.gatewayFromFile = stored, true
	}
	interactive := !opts.nonInteractive
	if interactive && !deps.terminal {
		return fmt.Errorf("configure asks for local settings on a terminal; without one, rerun it with %s", configureFlagHelp)
	}
	fetch, err := deps.newFetch(opts.stateDir, opts.gateway)
	if err != nil {
		return err
	}
	policy := remoteconfig.ConfigurePolicy()
	if deps.sleep != nil {
		policy.Sleep = deps.sleep
	}
	policy.OnWaiting = func() {
		fmt.Fprintln(deps.output, "Waiting for the dashboard to save this runner's configuration…")
	}
	raw, err := remoteconfig.FetchWithRetry(context.Background(), fetch, policy)
	if err != nil {
		return err
	}
	delivery, err := remoteconfig.ParseDelivery(raw, runnerID)
	if err != nil {
		return err
	}
	local, err := startingLocal(opts)
	if err != nil {
		return err
	}
	printConfigureSummary(deps.output, delivery)
	prompter := configurePrompter{reader: bufio.NewReader(deps.input), output: deps.output}
	provider := delivery.Remote.Provider
	providerName := providerDisplayName(provider)
	signIn, signable := providerSignIns[provider]
	if len(opts.providerEnv) > 0 {
		local.ProviderEnvironment[provider] = opts.providerEnv
	} else if signable && local.ProviderEnvironment[provider][signIn.variable] == "" {
		local.ProviderEnvironment[provider] = withVariable(local.ProviderEnvironment[provider], signIn.variable, providerLoginDir(opts.stateDir, provider))
	}
	if opts.providerBinary != "" {
		local.ProviderBinaries[provider] = opts.providerBinary
	} else if interactive && delivery.Remote.Isolation == "direct" {
		fmt.Fprintf(deps.output, "Jobs run %s directly on this computer, so the runner needs to find the program.\n", providerName)
		prompt := fmt.Sprintf("Where is %s installed? Press Enter to find it automatically (recommended): ", providerName)
		if saved := local.ProviderBinaries[provider]; saved != "" {
			if !executableRegularFile(saved) {
				fmt.Fprintf(deps.output, "The saved %s program %s is not an executable file.\n", providerName, saved)
			}
			prompt = fmt.Sprintf("Where is %s installed? [current: %s] Press Enter to keep it, or type - to find it automatically: ", providerName, saved)
		}
		answer, err := prompter.ask(prompt)
		if err != nil {
			return err
		}
		switch answer {
		case "":
		case "-":
			delete(local.ProviderBinaries, provider)
		default:
			if !filepath.IsAbs(answer) {
				return fmt.Errorf("the %s program path must start with /", providerName)
			}
			local.ProviderBinaries[provider] = answer
		}
	}
	switch opts.previewHosting {
	case "on":
		local.PreviewHosting.Enabled = true
	case "off":
		local.PreviewHosting = config.PreviewHostingConfig{}
	}
	switch {
	case opts.supervisor == "auto":
		local.Supervisor = ""
	case opts.supervisor != "":
		local.Supervisor = opts.supervisor
	case opts.removeHerdr && local.Supervisor == "herdr":
		local.Supervisor = ""
	}
	if delivery.Remote.Isolation != "direct" {
		local.AcknowledgeDirect = false
	} else if opts.acknowledgeDirect {
		local.AcknowledgeDirect = true
	}
	if delivery.Remote.Isolation == "direct" && !local.AcknowledgeDirect {
		if !interactive {
			return fmt.Errorf("the dashboard selected direct isolation, which is not sandboxed; rerun with --acknowledge-direct to allow it on this host")
		}
		answer, err := prompter.ask("Type direct to allow jobs to run on this host without a sandbox: ")
		if err != nil {
			return err
		}
		if answer != "direct" {
			return fmt.Errorf("direct isolation was not confirmed; nothing was saved")
		}
		local.AcknowledgeDirect = true
	}
	merged, err := remoteconfig.Merge(local, delivery)
	if err != nil {
		return err
	}
	if err := remoteconfig.SaveFiles(opts.stateDir, local, raw); err != nil {
		return err
	}
	fmt.Fprintf(deps.output, "Saved %s and %s in %s.\n", remoteconfig.LocalFileName, remoteconfig.RemoteFileName, opts.stateDir)
	if names := merged.Config.ProviderEnvironmentNames(provider); len(names) > 0 {
		fmt.Fprintf(deps.output, "Provider environment for %s: %s\n", providerName, strings.Join(names, ", "))
	}
	fmt.Fprintln(deps.output, previewHostingSummary(merged.Config.PreviewHosting))
	if signable {
		loginDir := merged.Config.ProviderEnvironment[provider][signIn.variable]
		if err := offerProviderSignIn(deps, prompter, opts, interactive, provider, loginDir, delivery.Remote.JobImage); err != nil {
			return err
		}
	}
	if opts.noDoctor {
		fmt.Fprintf(deps.output, "Host checks skipped (--no-doctor); run %s before you start the runner.\n", doctorHint(opts))
	} else if deps.doctor != nil {
		fmt.Fprintln(deps.output, "Checking this host. This can take a minute, please wait…")
		if err := deps.doctor(opts.stateDir); err != nil {
			return fmt.Errorf("the configuration is saved, but a check failed; fix it, then run %s", doctorHint(opts))
		}
	}
	fmt.Fprintf(deps.output, "Start the runner with: %s\n", startHint(opts))
	return nil
}

func withVariable(variables map[string]string, name, value string) map[string]string {
	out := make(map[string]string, len(variables)+1)
	for key, existing := range variables {
		out[key] = existing
	}
	out[name] = value
	return out
}

func packagedStateDirInUse(opts configureOptions) bool {
	return opts.stateDir == packagedStateDir
}

func startHint(opts configureOptions) string {
	if packagedStateDirInUse(opts) {
		return "sudo meltora-runner start"
	}
	return "meltora-runner start" + stateDirArgument(opts)
}

func doctorHint(opts configureOptions) string {
	if packagedStateDirInUse(opts) {
		return "sudo meltora-runner doctor"
	}
	return "meltora-runner doctor --state-dir " + shellQuote(opts.stateDir)
}

func stateDirSignInHint(stateDir string) string {
	return signInHint(configureOptions{stateDir: stateDir, stateDirSet: stateDir != ""})
}

func signInHint(opts configureOptions) string {
	if packagedStateDirInUse(opts) {
		return "sudo meltora-runner configure --sign-in"
	}
	return "meltora-runner configure --sign-in" + stateDirArgument(opts)
}

func offerProviderSignIn(deps configureDependencies, prompter configurePrompter, opts configureOptions, interactive bool, provider, loginDir, image string) error {
	spec := providerSignIns[provider]
	name := providerDisplayName(provider)
	ready := providerLoginReady(provider, loginDir)
	switching := false
	if ready && !opts.signIn {
		if provider != "claude" || !claudeLoginRefreshing(loginDir) {
			fmt.Fprintf(deps.output, "%s: signed in with the runner's own login. To use another account, run: %s\n", name, signInHint(opts))
			return nil
		}
		proceed, err := offerLongLivedSwitch(deps, prompter, opts, interactive, name)
		if err != nil || !proceed {
			return err
		}
		switching = true
	}
	if !interactive || deps.signIn == nil {
		fmt.Fprintf(deps.output, "%s is not signed in yet. Sign in with: %s\n", name, signInHint(opts))
		return nil
	}
	fmt.Fprintf(deps.output, "The runner uses its own %s login. Sign in with the %s account whose subscription should pay for this runner's jobs; this does not touch your own %s login on this computer.\n", name, spec.account, name)
	if !opts.signIn && !switching {
		answer, err := prompter.ask(fmt.Sprintf("Sign in to %s now? [Y/n] (Enter means yes): ", name))
		if err != nil {
			return err
		}
		if strings.HasPrefix(strings.ToLower(answer), "n") {
			fmt.Fprintf(deps.output, "Skipped. Jobs cannot use %s until you sign in with: %s\n", name, signInHint(opts))
			return nil
		}
	}
	fmt.Fprintln(deps.output, "Starting a short-lived container from the job image for the sign-in. It may use the normal Docker network only during the sign-in and is removed right after. The first run downloads the job image, which can take a few minutes.")
	fmt.Fprintln(deps.output, signInInstructions(provider))
	err := deps.signIn(providerSignInRequest{
		provider: provider, image: image, loginDir: loginDir,
		stdin: deps.input, stdout: deps.output, stderr: deps.output,
	})
	if err != nil {
		return fmt.Errorf("%w; the rest of the configuration is saved, so try again with: %s", err, signInHint(opts))
	}
	if !providerSignInLeftLogin(provider, loginDir) {
		return fmt.Errorf("the %s sign-in finished without a usable login; try again with: %s", name, signInHint(opts))
	}
	fmt.Fprintf(deps.output, "Signed in to %s. The login is stored in %s and only the runner can read it.\n", name, loginDir)
	return nil
}

func offerLongLivedSwitch(deps configureDependencies, prompter configurePrompter, opts configureOptions, interactive bool, name string) (bool, error) {
	if !interactive || deps.signIn == nil {
		fmt.Fprintf(deps.output, "%s: signed in with a refreshing login. A long-lived login avoids refresh problems and allows parallel jobs; switch with: %s\n", name, signInHint(opts))
		return false, nil
	}
	fmt.Fprintf(deps.output, "%s: signed in with a refreshing login. A long-lived login avoids refresh problems and allows parallel jobs.\n", name)
	answer, err := prompter.ask("Switch to a long-lived login now? [Y/n] (Enter means yes): ")
	if err != nil {
		return false, err
	}
	if strings.HasPrefix(strings.ToLower(answer), "n") {
		fmt.Fprintf(deps.output, "Kept the refreshing login. Switch later with: %s\n", signInHint(opts))
		return false, nil
	}
	return true, nil
}

func providerSignInLeftLogin(provider, loginDir string) bool {
	if provider == "claude" {
		return claudeLoginLongLived(loginDir)
	}
	return providerLoginReady(provider, loginDir)
}

func signInInstructions(provider string) string {
	if provider == "codex" {
		return "Open the link it shows in any browser, sign in, and enter the code it shows."
	}
	return "Open the link it shows in any browser, sign in, then paste the code you get back here. The runner saves the long-lived login it creates (valid for one year) and does not show it on screen."
}

func startingLocal(opts configureOptions) (remoteconfig.Local, error) {
	local := remoteconfig.Local{ProviderEnvironment: map[string]map[string]string{}, ProviderBinaries: map[string]string{}}
	existing, err := remoteconfig.LoadLocal(opts.stateDir)
	if err != nil && !errors.Is(err, remoteconfig.ErrNotConfigured) {
		return local, err
	}
	if err == nil {
		for provider, variables := range existing.ProviderEnvironment {
			local.ProviderEnvironment[provider] = variables
		}
		for provider, binary := range existing.ProviderBinaries {
			local.ProviderBinaries[provider] = binary
		}
		local.AcknowledgeDirect = existing.AcknowledgeDirect
		local.Checks = existing.Checks
		local.PreviewHosting = existing.PreviewHosting
		local.PreviewBlueprintDraft = existing.PreviewBlueprintDraft
		local.AssistantBrowser = existing.AssistantBrowser
		local.JobAdmissionConfig = existing.JobAdmissionConfig
		local.Supervisor = existing.Supervisor
		local.ProviderAPIKeys = existing.ProviderAPIKeys
	}
	local.ControlPlaneURL = opts.gateway
	local.StateDir = opts.stateDir
	return local, nil
}

func previewHostingSummary(hosting config.PreviewHostingConfig) string {
	if !hosting.Enabled {
		return "Preview hosting: off (turn it on with meltora-runner configure --preview-hosting on)"
	}
	return fmt.Sprintf("Preview hosting: on, at most %d previews at once", hosting.MaxConcurrent)
}

func printConfigureSummary(output io.Writer, delivery remoteconfig.Delivery) {
	remote := delivery.Remote
	fmt.Fprintf(output, "Runner %s (configuration revision %d)\n", delivery.RunnerID, delivery.ProfileRevision)
	if remote.Isolation == "direct" {
		fmt.Fprintln(output, "Isolation: direct. Jobs are not sandboxed and run with this user's access to the host.")
	} else {
		fmt.Fprintf(output, "Isolation: docker, job image %s\n", remote.JobImage)
		switch remoteconfig.EffectiveJobNetwork(remote) {
		case jobnetwork.ModeRestricted:
			fmt.Fprintf(output, "Job network: restricted, Docker network %s, egress policy %s (checked against the network labels at start)\n", remote.JobNetworkName, remote.EgressPolicyID)
		case jobnetwork.ModeProviderProxy:
			fmt.Fprintf(output, "Job network: provider_proxy; %s\n", jobnetwork.ReachabilitySummary(remote.Provider))
		default:
			fmt.Fprintln(output, "Job network: none (jobs have no network access)")
		}
	}
	fmt.Fprintf(output, "Provider: %s\n", providerDisplayName(remote.Provider))
	fmt.Fprintf(output, "Repositories: %d included, %d omitted%s\n", len(remote.Repositories), len(delivery.OmittedRepositories), omissionBreakdown(delivery.OmittedRepositories))
	if remote.AgentPackTrustedKeySet == nil {
		fmt.Fprintln(output, "Platform trust: no signed key set delivered yet")
		return
	}
	fmt.Fprintln(output, "Platform trust: signed key set delivered; the runner verifies it against this build's trust roots")
}

func omissionBreakdown(omitted []remoteconfig.OmittedRepository) string {
	counts := map[string]int{}
	for _, entry := range omitted {
		counts[entry.Reason]++
	}
	parts := make([]string, 0, 2)
	if count := counts[remoteconfig.OmissionCloneURLUnavailable]; count > 0 {
		parts = append(parts, fmt.Sprintf("%d without a clone URL", count))
	}
	if count := counts[remoteconfig.OmissionInstallationInactive]; count > 0 {
		parts = append(parts, fmt.Sprintf("%d on a suspended or revoked GitHub installation", count))
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

func executableRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

func stateDirArgument(opts configureOptions) string {
	if !opts.stateDirSet {
		return ""
	}
	return " --state-dir " + shellQuote(opts.stateDir)
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
