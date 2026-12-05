# Set up a Meltora runner

This page takes you from an empty Linux machine to a runner that picks up
Meltora jobs. You do not need to be a Linux administrator. You type four
commands, answer a few questions, and the runner does the rest.

You need:

- A computer or server running Ubuntu 24.04 (or another Linux with systemd)
  on amd64 or arm64.
- Docker installed from Docker's own package source
  ([docs.docker.com/engine/install](https://docs.docker.com/engine/install/)).
- A user that can run `sudo`.
- A Claude or Codex subscription that should pay for the runner's jobs.
- A Meltora account where you can add a runner.

## The four commands

### 1. Install

```sh
curl -fsSL https://meltora.dev/install.sh | sh
```

The installer checks the release signature before it changes anything. It
creates a separate `meltora-runner` user, gives that user its own private
Docker, and installs the runner as a service. If a Docker add-on the runner
needs is missing, the installer adds it for you. It asks for your `sudo`
password once.

### 2. Connect the runner to Meltora

In the Meltora app, add a runner and copy the one-time enrollment code it
shows. Then run:

```sh
sudo meltora-runner enroll
```

Paste the code when it asks:

```text
Paste or type the enrollment code and press Enter:
```

The code is hidden while you type, and only its last few characters are shown
afterwards. A code works once and expires after a short time; if it has
expired, make a new one in the app.

### 3. Set it up

Choose the runner's settings in the Meltora app (the wizard you used to get
the code shows them), then run:

```sh
sudo meltora-runner configure
```

`configure` downloads the settings you chose, shows a short summary, and asks
only what it cannot know by itself. Each question explains itself and has a
default: press Enter to accept it.

The main question is the sign-in for your coding agent:

```text
The runner uses its own Claude Code login. Sign in with the Claude account whose subscription should pay for this runner's jobs; this does not touch your own Claude Code login on this computer.
Sign in to Claude Code now? [Y/n] (Enter means yes):
```

Press Enter. The runner starts a short-lived container for the sign-in. The
first time, it downloads the job image, which can take a few minutes.

- **Claude Code:** open the link it shows in any browser, sign in, then paste
  the code you get back.
- **Codex:** open the link it shows in any browser, sign in, and enter the
  code it shows.

The login is kept in the runner's own folder, which only the runner can read.
Your own Claude or Codex login on this computer is not changed.

At the end, `configure` checks the host and tells you the next command.
`configure --no-doctor` saves the settings without these checks, for example
in automated tests; it then reminds you to run `meltora-runner doctor` before
you start the runner.

### 4. Start

```sh
sudo meltora-runner start
```

`start` checks the host again, starts the service, and waits until it runs:

```text
The runner is running and starts again after a reboot. Follow it with: sudo journalctl -u meltora-runner -f
```

If a check fails, nothing is started. The line that failed tells you what to
fix; see [What a failed check means](#what-a-failed-check-means).

Back in the Meltora app, the runner's page shows every check in green when
the runner is ready for work.

## What jobs can reach

Git runs on the runner itself, so a job only needs to talk to its coding
agent's service. With the default job network, `provider_proxy`, each job
runs on a private Docker network with no route to the internet. Its only way
out is a small proxy the runner starts next to it, and that proxy lets a job
reach these hosts and nothing else, over HTTPS (port 443):

| Coding agent | Allowed hosts |
| --- | --- |
| Claude Code | `api.anthropic.com`, `platform.claude.com`, `console.anthropic.com`, `claude.ai` |
| Codex | `api.openai.com`, `chatgpt.com`, `ab.chatgpt.com`, `auth.openai.com` |

Telemetry, update checks and other calls the coding agents make to any other
host, such as `github.com` or a logging service, are blocked on purpose.

What this means in practice:

- Package registries such as npm and PyPI are blocked, so a job cannot
  install new dependencies. Dependencies already in the repository's lockfile
  are installed offline from the runner's cache, as with job network `none`.
- A tool that ignores the `HTTPS_PROXY` setting and looks up host names
  itself fails, because the job's network has no DNS to the internet.
- If the proxy stops, jobs fail with a message that says so. Restart the
  runner to start a new proxy:

  ```sh
  sudo systemctl restart meltora-runner
  ```

OpenCode has no fixed list of hosts, so it uses job network `none` or
`restricted` instead. `sudo meltora-runner doctor` shows what jobs can reach
in its `job-network-proxy` line.

## If you want…

### …to use a different Claude or Codex account

Run the sign-in again and sign in with the other account:

```sh
sudo meltora-runner configure --sign-in
```

The new login replaces the old one.

### …to switch from Claude to Codex (or back)

Change the provider in the runner's settings in the Meltora app, then run:

```sh
sudo meltora-runner configure
```

It picks up the new setting and offers the sign-in for the new provider.

### …to turn off automatic updates

The runner installs new signed releases by itself and rolls back if one does
not start. To stop that:

```sh
sudo meltora-runner auto-update off
```

Turn them back on with `sudo meltora-runner auto-update on`, and check the
setting with `sudo meltora-runner auto-update status`. To install with updates
already off:

```sh
curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_AUTO_UPDATE=off sh
```

### …to pause the runner

```sh
sudo meltora-runner pause
```

Running jobs finish; no new jobs start. `sudo meltora-runner resume` starts
taking jobs again.

### …to see what the runner is doing

```sh
sudo meltora-runner status
sudo journalctl -u meltora-runner -f
```

### …to install a specific version

```sh
curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_VERSION=v0.5.1 sh
```

### …to use Docker you set up yourself

The installer sets up a private, rootless Docker for the runner. To skip that
because you already set one up for the `meltora-runner` user:

```sh
curl -fsSL https://meltora.dev/install.sh | MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER=0 sh
```

The runner refuses to run jobs on Docker that runs as root.

### …to write the configuration by hand

Most people never need this. Instead of `configure`, edit the file and start
the runner:

```sh
sudoedit /etc/meltora-runner/config.yaml
sudo meltora-runner start
```

Every setting is described in [configuration.md](configuration.md). When you
run `configure` later, the settings from the Meltora app take over again.

### …to remove the runner

First remove the runner in the Meltora app, so it stops getting jobs. Then:

```sh
sudo systemctl disable --now meltora-runner meltora-runner-updater meltora-runner-updater.socket
sudo rm -f /etc/systemd/system/meltora-runner.service \
  /etc/systemd/system/meltora-runner-updater.service \
  /etc/systemd/system/meltora-runner-updater.socket \
  /etc/tmpfiles.d/meltora-runner-updater.conf /usr/bin/meltora-runner
sudo rm -rf /etc/systemd/system/meltora-runner.service.d
sudo systemctl daemon-reload
sudo rm -rf /opt/meltora-runner /etc/meltora-runner /var/lib/meltora-runner \
  /var/lib/meltora-runner-updater /var/log/meltora-runner
```

Stopping the runner also removes its provider proxy and the two Docker
networks it made for jobs. This deletes the runner's identity, its Claude or
Codex login and its job history. Your own logins on this computer are not
touched.

## What a failed check means

`configure` and `start` print one line per check. `[FAIL]` stops the runner
from starting; `[WARN]` lets it start, but something will not work. Run the
checks again at any time with:

```sh
sudo meltora-runner doctor
```

| Check | What it means | How to fix it |
| --- | --- | --- |
| `docker-mode` says *docker not available* | The runner cannot reach its own Docker. | Run the installer again; it repairs the runner's Docker. |
| `docker-mode` says *rootful* | The runner found Docker that runs as root. Jobs would get root on your machine, so the runner refuses. | Run the installer again without `MELTORA_RUNNER_SETUP_ROOTLESS_DOCKER=0`. |
| `docker-user-mapping` | The runner's Docker cannot map users safely. | Run the installer again; it installs `uidmap` and sets the mapping up. |
| `control-plane-dns` or `control-plane-tcp` | The runner cannot reach Meltora. | Check that this machine has internet access and that no firewall blocks outgoing HTTPS (port 443). |
| `runner-certificate` says *not enrolled* | The runner is not connected to Meltora yet. | Run `sudo meltora-runner enroll` with a new code. |
| `runner-certificate` says *not currently valid* | The runner's certificate expired, usually after a long time switched off. | Make a new code in the app and run `sudo meltora-runner enroll` again. |
| `state-dir` | The runner cannot write to its own folder. | Run the installer again; it restores the folder's owner. |
| `disk-space` | The disk is almost full. | Free some space; jobs need room for repositories and images. |
| `job-image` | No job image is set, so no job can start. | Run `sudo meltora-runner configure` to download the settings again. |
| `job-image-pull` | The job image could not be downloaded. | Check the internet connection, then run `sudo meltora-runner start` again. |
| `job-network-proxy` | The proxy that lets jobs reach the coding agent's service is not running, or it did not answer a test connection. | `sudo systemctl restart meltora-runner`, then run `sudo meltora-runner doctor` again. |
| `claude-login-sync` says *no Claude file login* | The runner is not signed in to Claude Code. | `sudo meltora-runner configure --sign-in` |
| `git-version` | Git is old or missing. Jobs still run, but previews need Git 2.29 or newer. | `sudo apt install git` |
| `auto-update`, `update-manifest`, `updater` | Something is wrong with automatic updates. Jobs still run. | Run the installer again, or turn updates off (see above). |

If a check is not in this list, its line says what to do. If you are stuck,
collect a support bundle and send it to Meltora support:

```sh
sudo meltora-runner support-bundle
```

The bundle holds only the runner's ID and whether it is paused, never your
logins, keys or code.
