#!/bin/sh
set -eu

if ! id -u meltora-runner >/dev/null 2>&1; then
    useradd --system --home-dir /var/lib/meltora-runner --shell /usr/sbin/nologin meltora-runner || true
fi
mkdir -p /var/lib/meltora-runner/state /var/log/meltora-runner
chown meltora-runner:meltora-runner /var/lib/meltora-runner /var/lib/meltora-runner/state
chown -R meltora-runner:meltora-runner /var/log/meltora-runner
chmod 700 /var/lib/meltora-runner /var/lib/meltora-runner/state
if [ -f /etc/meltora-runner/config.yaml ]; then
    chown root:meltora-runner /etc/meltora-runner/config.yaml
    chmod 640 /etc/meltora-runner/config.yaml
fi

if command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload || true
    systemctl enable meltora-runner.service || true
fi

echo "meltora-runner installed. Enroll with:"
echo "  1. install and verify rootless Docker for the meltora-runner user"
echo "  2. write the one-time code to /var/lib/meltora-runner/state/enrollment-code"
echo "  3. chown meltora-runner:meltora-runner /var/lib/meltora-runner/state/enrollment-code && chmod 600 /var/lib/meltora-runner/state/enrollment-code"
echo "  4. sudo -u meltora-runner /usr/bin/meltora-runner enroll --state-dir /var/lib/meltora-runner/state --code-file /var/lib/meltora-runner/state/enrollment-code --url <https-url>"
echo "  5. remove the code file, run doctor, then: systemctl start meltora-runner"
