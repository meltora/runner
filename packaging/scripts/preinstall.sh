#!/bin/sh
set -eu

if ! id -u meltora-runner >/dev/null 2>&1; then
    useradd --system --home-dir /var/lib/meltora-runner --shell /usr/sbin/nologin meltora-runner
fi
