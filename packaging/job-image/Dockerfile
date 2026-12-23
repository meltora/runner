FROM node:24.24.0-bookworm-slim@sha256:57701ab7c5e907b8a28c043c4ae5dad66156fc2016bc05602f07d688cf2c0202

ARG TARGETARCH

RUN apt-get update && apt-get install -y --no-install-recommends \
    git ca-certificates bubblewrap socat ripgrep xz-utils libatomic1 \
    && rg --version \
    && find / -xdev -type f -perm /6000 ! -path /usr/bin/bwrap -exec chmod a-s {} + \
    && chmod u+s /usr/bin/bwrap \
    && install -d -o root -g root -m 0755 /usr/local/lib/our-runner/unprivileged-bwrap \
    && install -o root -g root -m 0755 /usr/bin/bwrap /usr/local/lib/our-runner/unprivileged-bwrap/bwrap \
    && test "$(find / -xdev -type f -perm /6000)" = "/usr/bin/bwrap" \
    && test "$(stat -c '%a %U:%G' /usr/local/lib/our-runner/unprivileged-bwrap/bwrap)" = "755 root:root" \
    && cmp /usr/bin/bwrap /usr/local/lib/our-runner/unprivileged-bwrap/bwrap \
    && rm -rf /var/lib/apt/lists/*

RUN set -eu; \
    case "$TARGETARCH" in \
      amd64) arch=x64; sum22=d97f6cf3dcda8aac8401ffc168b0e6b6debb387a10816752e40e4bc88de33fa2; sum26=382e7f8a496c242fcfa2063d23d7904cb5b0629a6cb059e26548f047511e41ae ;; \
      arm64) arch=arm64; sum22=2c80687029b236cb3db838be270e061391b6cee0bf32ac9aa303a3f15c405152; sum26=47740c479c839dec174bfffccda8207540211c4d33031759fa168472f2fa6420 ;; \
      *) echo "unsupported architecture: $TARGETARCH" >&2; exit 1 ;; \
    esac; \
    for spec in "22.24.0 $sum22" "26.15.1 $sum26"; do \
      version="${spec% *}"; sum="${spec#* }"; major="${version%%.*}"; \
      name="node-v${version}-linux-${arch}"; archive="/tmp/${name}.tar.xz"; \
      node -e 'fetch(process.argv[1],{redirect:"error"}).then(async r=>{if(!r.ok)throw new Error(String(r.status));require("fs").writeFileSync(process.argv[2],Buffer.from(await r.arrayBuffer()))}).catch(e=>{console.error(e);process.exit(1)})' \
        "https://nodejs.org/dist/v${version}/${name}.tar.xz" "$archive"; \
      echo "${sum}  ${archive}" | sha256sum -c -; \
      install -d -o root -g root -m 0755 "/opt/node/${major}/bin"; \
      tar -xJf "$archive" -C "/opt/node/${major}/bin" --strip-components=2 --no-same-owner "${name}/bin/node"; \
      rm -f "$archive"; \
      test "$("/opt/node/${major}/bin/node" --version)" = "v${version}"; \
    done; \
    install -d -o root -g root -m 0755 /opt/node/24/bin; \
    ln -s /usr/local/bin/node /opt/node/24/bin/node; \
    test "$(/opt/node/24/bin/node --version)" = "v24.24.0"; \
    test "$(find /opt/node -xdev -type f -perm /6000)" = ""

# npm 12.0.2 still bundles four older transitive packages. The build replaces
# their installed copies with separately locked fixed releases. The source
# lockfile is deliberately removed from the runtime layer afterward because it
# describes npm's upstream bundle before those replacements.
COPY packaging/job-image/package.json packaging/job-image/package-lock.json /opt/agent-tools/
RUN npm ci --omit=dev --prefix /opt/agent-tools \
    && node /opt/agent-tools/node_modules/@anthropic-ai/claude-code/install.cjs \
    && rm -rf /usr/local/lib/node_modules/npm \
              /opt/agent-tools/node_modules/npm/node_modules/brace-expansion \
              /opt/agent-tools/node_modules/npm/node_modules/ip-address \
              /opt/agent-tools/node_modules/npm/node_modules/tar \
              /opt/agent-tools/node_modules/npm/node_modules/undici \
    && rm -f /usr/local/bin/npm /usr/local/bin/npx \
    && cp -a /opt/agent-tools/node_modules/brace-expansion \
             /opt/agent-tools/node_modules/npm/node_modules/brace-expansion \
    && cp -a /opt/agent-tools/node_modules/ip-address \
             /opt/agent-tools/node_modules/npm/node_modules/ip-address \
    && cp -a /opt/agent-tools/node_modules/tar \
             /opt/agent-tools/node_modules/npm/node_modules/tar \
    && cp -a /opt/agent-tools/node_modules/undici \
             /opt/agent-tools/node_modules/npm/node_modules/undici \
    && ln -s /opt/agent-tools/node_modules/.bin/npm /usr/local/bin/npm \
    && ln -s /opt/agent-tools/node_modules/.bin/npx /usr/local/bin/npx \
    && ln -s /opt/agent-tools/node_modules/.bin/claude /usr/local/bin/claude \
    && ln -s /opt/agent-tools/node_modules/.bin/codex /usr/local/bin/codex \
	&& ln -s /opt/agent-tools/node_modules/.bin/opencode /usr/local/bin/opencode \
    && ln -s /opt/agent-tools/node_modules/.bin/srt /usr/local/bin/srt \
    && rm -f /usr/local/bin/pnpm /usr/local/bin/pnpx \
    && ln -s /opt/agent-tools/node_modules/.bin/pnpm /usr/local/bin/pnpm \
    && test "$(pnpm --version)" = "10.29.3" \
    && corepack --version \
    && test "$(node -p "require('/opt/agent-tools/node_modules/npm/node_modules/brace-expansion/package.json').version")" = "5.0.9" \
    && test "$(node -p "require('/opt/agent-tools/node_modules/npm/node_modules/ip-address/package.json').version")" = "10.3.1" \
    && test "$(node -p "require('/opt/agent-tools/node_modules/npm/node_modules/tar/package.json').version")" = "7.5.22" \
    && test "$(node -p "require('/opt/agent-tools/node_modules/npm/node_modules/undici/package.json').version")" = "6.28.0" \
    && claude --version \
    && claude --version | grep -Eq '^2\.1\.326 ' \
    && codex --version \
	&& opencode --version \
    && srt --version \
    && npm cache clean --force \
    && rm -f /opt/agent-tools/package-lock.json

ARG NODE_VERSIONS="22.24.0 24.24.0 26.15.1"
ARG PACKAGE_MANAGERS="npm@12.0.2 pnpm@10.29.3"
RUN set -eu; \
    for version in $NODE_VERSIONS; do \
      major="${version%%.*}"; \
      test "$("/opt/node/${major}/bin/node" --version)" = "v${version}"; \
      for spec in $PACKAGE_MANAGERS; do \
        test "$(PATH="/opt/node/${major}/bin:$PATH" "${spec%%@*}" --version)" = "${spec#*@}"; \
      done; \
    done
LABEL com.ourplatform.node-versions="${NODE_VERSIONS}" \
      com.ourplatform.package-managers="${PACKAGE_MANAGERS}"

RUN useradd --create-home --uid 10001 runner
COPY --chown=root:root --chmod=0755 bin/meltora-runner-linux /usr/local/bin/our-runner

# The runner bind-mounts a private, per-job Codex requirements file over this
# root-owned placeholder. Creating the exact target at image build time avoids
# Docker treating a missing file target as a directory.
RUN mkdir -p /etc/codex \
    && touch /etc/codex/requirements.toml \
    && chown root:root /etc/codex/requirements.toml \
    && chmod 0644 /etc/codex/requirements.toml

USER runner
WORKDIR /home/runner
