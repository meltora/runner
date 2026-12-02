#!/bin/sh
fake_stub() {
    cat > "$FAKE_BIN/$1"
    chmod 0755 "$FAKE_BIN/$1"
}

fake_host_tools() {
    FAKE_BIN=$1
    mkdir -p "$FAKE_BIN"

    fake_stub fake-fail-check <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >> "$FAKE_LOG"
for pattern in ${FAKE_FAIL:-}; do
    pattern=$(printf '%s' "$pattern" | tr '+' ' ')
    case "$*" in
        $pattern) exit 1 ;;
    esac
done
exit 0
EOF

    fake_stub id <<'EOF'
#!/bin/sh
if [ "$*" = "-u" ]; then
    printf '%s\n' 0
    exit 0
fi
if [ "${1:-}" = "-u" ] && [ "$#" -eq 2 ]; then
    line=$(grep "^$2:" "$DESTDIR/etc/passwd" 2>/dev/null) || {
        printf "id: '%s': no such user\n" "$2" >&2
        exit 1
    }
    printf '%s\n' "$line" | cut -d: -f3
    exit 0
fi
exec /usr/bin/id "$@"
EOF

    fake_stub getent <<'EOF'
#!/bin/sh
case "${1:-}" in
    passwd|group) grep "^$2:" "$DESTDIR/etc/$1" ;;
    *) exit 2 ;;
esac
EOF

    fake_stub uname <<'EOF'
#!/bin/sh
case "${1:-}" in
    -s) printf '%s\n' Linux ;;
    *) exec /usr/bin/uname "$@" ;;
esac
EOF

    fake_stub stat <<'EOF'
#!/bin/sh
if [ "${1:-}" = -c ] && [ "${2:-}" = %d ] && [ -n "${FAKE_OTHER_DEVICE:-}" ] && [ "${3:-}" = "$FAKE_OTHER_DEVICE" ]; then
    printf '%s\n' 4242
    exit 0
fi
if [ "${1:-}" = -c ] && [ "$#" -eq 3 ]; then
    case "$2" in
        *%u*|*%g*)
            owner=$(fake-owner "$3")
            format=$(printf '%s' "$2" | sed -e "s/%u/${owner%%:*}/g" -e "s/%g/${owner#*:}/g")
            exec /usr/bin/stat -c "$format" "$3"
            ;;
    esac
fi
exec /usr/bin/stat "$@"
EOF

    fake_stub cp <<'EOF'
#!/bin/sh
preserve=
for argument in "$@"; do
    [ "$argument" != -p ] || preserve=--preserve=xattr
done
/bin/cp $preserve "$@" || exit $?
fake-swap-check cp "$@"
EOF

    fake_stub fake-owner <<'EOF'
#!/bin/sh
getfattr --absolute-names -n user.fake_owner --only-values "$1" 2>/dev/null || printf '%s' 0:0
EOF

    fake_stub chown <<'EOF'
#!/bin/sh
resolve() {
    case "$2" in
        *[!0-9]*) ;;
        '') return 1 ;;
        *) printf '%s\n' "$2"; return 0 ;;
    esac
    id=$(awk -F: -v name="$2" '$1 == name { print $3; exit }' "$DESTDIR/etc/$1")
    [ -n "$id" ] || return 1
    printf '%s\n' "$id"
}
"$(dirname "$0")/fake-swap-check" chown "$@"
no_dereference=0
if [ "$1" = -h ]; then
    no_dereference=1
    shift
fi
spec=$1
shift
case "$spec" in
    *:*) ;;
    *) echo "chown stub: expected owner:group, got $spec" >&2; exit 2 ;;
esac
uid=$(resolve passwd "${spec%%:*}") || { echo "chown: invalid user: '$spec'" >&2; exit 1; }
gid=$(resolve group "${spec#*:}") || { echo "chown: invalid group: '$spec'" >&2; exit 1; }
for path in "$@"; do
    if [ "$no_dereference" -eq 1 ] && [ -L "$path" ]; then continue; fi
    setfattr -n user.fake_owner -v "$uid:$gid" "$path" || exit 1
done
EOF

    fake_stub sync <<'EOF'
#!/bin/sh
fake-fail-check sync "$@"
exec /bin/sync "$@"
EOF

    fake_stub systemd-tmpfiles <<'EOF'
#!/bin/sh
fake-fail-check systemd-tmpfiles "$@"
EOF

    fake_stub useradd <<'EOF'
#!/bin/sh
fake-fail-check useradd "$@" || exit 1
home=
while [ "$#" -gt 1 ]; do
    case "$1" in
        --home-dir) home=$2; shift ;;
    esac
    shift
done
name=$1
printf '%s:x:%s:%s::%s:/usr/sbin/nologin\n' "$name" 991 991 "$home" >> "$DESTDIR/etc/passwd"
printf '%s:x:%s:\n' "$name" 991 >> "$DESTDIR/etc/group"
EOF

    fake_stub usermod <<'EOF'
#!/bin/sh
fake-fail-check usermod "$@" || exit 1
case "$1" in
    --add-subuids|--add-subgids|--del-subuids|--del-subgids)
        user=
        eval "user=\${$#}"
        grep -q "^$user:" "$DESTDIR/etc/passwd" || { echo "usermod: user '$user' does not exist" >&2; exit 6; }
        while [ "$#" -gt 1 ]; do
            option=$1 range=$2
            shift 2
            start=${range%-*} last=${range#*-}
            count=$((last - start + 1))
            case "$option" in
                *subuids) file="$DESTDIR/etc/subuid" ;;
                *) file="$DESTDIR/etc/subgid" ;;
            esac
            [ -f "$file" ] || { echo "usermod: $file does not exist, you cannot use the flags -v or -V" >&2; exit 1; }
            case "$option" in
                --add-*) printf '%s:%s:%s\n' "$user" "$start" "$count" >> "$file" ;;
                --del-*)
                    grep -vx "$user:$start:$count" "$file" > "$file.stub" || true
                    cat "$file.stub" > "$file" && rm -f "$file.stub"
                    ;;
            esac
        done
        exit 0
        ;;
esac
[ "$1" = -l ] && [ "$3" = -d ] && [ "$#" -eq 5 ] || { echo "usermod stub: unexpected arguments $*" >&2; exit 2; }
new=$2 home=$4 old=$5
grep -q "^$old:" "$DESTDIR/etc/passwd" || { echo "usermod: user '$old' does not exist" >&2; exit 6; }
awk -F: -v OFS=: -v old="$old" -v new="$new" -v home="$home" '$1 == old { $1 = new; $6 = home } { print }' \
    "$DESTDIR/etc/passwd" > "$DESTDIR/etc/passwd.stub" && cat "$DESTDIR/etc/passwd.stub" > "$DESTDIR/etc/passwd" && rm -f "$DESTDIR/etc/passwd.stub"
if [ "${FAKE_USERMOD_RENAMES_SUBIDS:-0}" = 1 ]; then
    for file in "$DESTDIR/etc/subuid" "$DESTDIR/etc/subgid"; do
        [ -f "$file" ] || continue
        sed "s/^$old:/$new:/" "$file" > "$file.stub" && cat "$file.stub" > "$file" && rm -f "$file.stub"
    done
fi
EOF

    fake_stub groupmod <<'EOF'
#!/bin/sh
fake-fail-check groupmod "$@" || exit 1
[ "$1" = -n ] && [ "$#" -eq 3 ] || { echo "groupmod stub: unexpected arguments $*" >&2; exit 2; }
grep -q "^$3:" "$DESTDIR/etc/group" || { echo "groupmod: group '$3' does not exist" >&2; exit 6; }
awk -F: -v OFS=: -v old="$3" -v new="$2" '$1 == old { $1 = new } { print }' \
    "$DESTDIR/etc/group" > "$DESTDIR/etc/group.stub" && cat "$DESTDIR/etc/group.stub" > "$DESTDIR/etc/group" && rm -f "$DESTDIR/etc/group.stub"
EOF

    fake_stub loginctl <<'EOF'
#!/bin/sh
fake-fail-check loginctl "$@" || exit 1
umask 022
mkdir -p "$DESTDIR/var/lib/systemd/linger"
case "$1" in
    enable-linger) : > "$DESTDIR/var/lib/systemd/linger/$2" ;;
    disable-linger) rm -f "$DESTDIR/var/lib/systemd/linger/$2" ;;
esac
EOF

    fake_stub dockerd-rootless-setuptool.sh <<'EOF'
#!/bin/sh
exit 0
EOF

    for tool in newuidmap newgidmap docker; do
        fake_stub "$tool" <<'EOF'
#!/bin/sh
exit 0
EOF
    done

    fake_stub apt-get <<'EOF'
#!/bin/sh
fake-fail-check "DEBIAN_FRONTEND=${DEBIAN_FRONTEND:-}" apt-get "$@" || exit 100
[ "${1:-}" = install ] || exit 0
for package in "$@"; do
    case "$package" in
        docker-ce-rootless-extras) tools=dockerd-rootless-setuptool.sh ;;
        uidmap) tools='newuidmap newgidmap' ;;
        *) continue ;;
    esac
    for tool in $tools; do
        printf '#!/bin/sh\nexit 0\n' > "$FAKE_APT_BIN/$tool"
        chmod 0755 "$FAKE_APT_BIN/$tool"
    done
done
EOF

    fake_stub runuser <<'EOF'
#!/bin/sh
fake-fail-check runuser "$@" || exit 1
[ "$1" = -u ] && [ "$3" = -- ] || { echo "runuser stub: unexpected arguments $*" >&2; exit 2; }
user=$2
shift 3
if [ "$1" = env ]; then
    case " $* " in
        *" docker info "*)
            if [ "${FAKE_DOCKER_ROOTLESS:-1}" = 1 ]; then
                printf '%s\n' '["name=seccomp,profile=builtin","name=rootless","name=cgroupns"]'
            else
                printf '%s\n' '["name=seccomp,profile=builtin","name=cgroupns"]'
            fi
            ;;
    esac
    exit 0
fi
ids=$(awk -F: -v name="$user" '$1 == name { print $3 ":" $4; exit }' "$DESTDIR/etc/passwd")
[ -n "$ids" ] || { echo "runuser: user $user does not exist" >&2; exit 1; }
created=
for argument in "$@"; do
    case "$argument" in
        "$DESTDIR"/*) ;;
        *) continue ;;
    esac
    lexical=$(realpath -s -m -- "$argument")
    resolved=$(realpath -m -- "$argument")
    if [ "$lexical" != "$resolved" ]; then
        probe=$resolved
        while [ ! -e "$probe" ] && [ "$probe" != / ]; do probe=$(dirname "$probe"); done
        if [ "$(fake-owner "$probe")" != "$ids" ]; then
            printf '%s: Permission denied (%s is not owned by %s)\n' "$argument" "$probe" "$user" >&2
            exit 1
        fi
    fi
    if [ ! -e "$argument" ] && [ ! -L "$argument" ]; then created="$created
$argument"; fi
done
"$@"
status=$?
case "$1" in
    mkdir|install) ;;
    *) exit "$status" ;;
esac
printf '%s\n' "$created" | while IFS= read -r path; do
    [ -n "$path" ] && [ -e "$path" ] && [ ! -L "$path" ] || continue
    setfattr -n user.fake_owner -v "$ids" "$path"
done
exit "$status"
EOF

    fake_stub fake-swap-check <<'EOF'
#!/bin/sh
[ -n "${FAKE_SWAP:-}" ] || exit 0
when=${FAKE_SWAP%%|*}
rest=${FAKE_SWAP#*|}
path=${rest%%|*}
target=${rest#*|}
marker="$DESTDIR/../.fake-swap-done.$(printf '%s' "$path" | cksum | cut -d' ' -f1)"
[ ! -e "$marker" ] || exit 0
case "$*" in
    $when) ;;
    *) exit 0 ;;
esac
[ -e "$path" ] || [ -L "$path" ] || exit 0
/bin/rm -rf "$path"
/bin/ln -s "$target" "$path"
: > "$marker"
EOF

    for tool in install mkdir; do
        fake_stub "$tool" <<EOF
#!/bin/sh
/usr/bin/$tool "\$@" || exit \$?
fake-swap-check $tool "\$@"
EOF
    done

    fake_stub systemctl <<'EOF'
#!/bin/sh
fake-fail-check systemctl "$@" || exit 1
umask 022
units="$DESTDIR/etc/systemd/system"
marks="$DESTDIR/etc/systemd/system/.enabled"
case "$1" in
    is-active)
        case "$2" in
            user@*.service)
                uid=${2#user@}
                [ ! -d "$DESTDIR/run/user/${uid%.service}" ] || exit 0
                ;;
        esac
        for active in ${FAKE_ACTIVE_UNITS:-}; do
            [ "$active" != "$2" ] || exit 0
        done
        exit 3
        ;;
    is-enabled)
        [ -e "$marks/$2" ] && exit 0
        exit 1
        ;;
    start|stop)
        case "$2" in
            user@*.service)
                uid=${2#user@}
                uid=${uid%.service}
                if [ "$1" = start ]; then
                    mkdir -p "$DESTDIR/run/user/$uid"
                else
                    rm -rf "$DESTDIR/run/user/$uid"
                fi
                ;;
        esac
        ;;
    enable|disable)
        action=$1
        shift
        [ "${1:-}" != --now ] || shift
        for unit in "$@"; do
            if [ "$action" = enable ]; then
                [ -f "$units/$unit" ] || { echo "Failed to enable unit: Unit file $unit does not exist." >&2; exit 1; }
                mkdir -p "$marks"
                : > "$marks/$unit"
                alias=$(sed -n 's/^Alias=//p' "$units/$unit")
                [ -z "$alias" ] || [ -e "$units/$alias" ] || [ -L "$units/$alias" ] || ln -s "$unit" "$units/$alias"
            else
                rm -f "$marks/$unit"
                if [ -f "$units/$unit" ]; then
                    alias=$(sed -n 's/^Alias=//p' "$units/$unit")
                    [ -z "$alias" ] || [ ! -L "$units/$alias" ] || rm -f "$units/$alias"
                fi
                rmdir "$marks" 2>/dev/null || true
            fi
        done
        ;;
esac
exit 0
EOF
}

fake_system_path() {
    farm=$1
    shift
    mkdir -p "$farm"
    for directory in /usr/bin /bin /usr/sbin /sbin; do
        for tool in "$directory"/*; do
            name=${tool##*/}
            [ ! -e "$farm/$name" ] && [ ! -L "$farm/$name" ] || continue
            case " $* " in
                *" $name "*) continue ;;
            esac
            ln -s "$tool" "$farm/$name"
        done
    done
}

fake_package() {
    package=$1
    channel=${2:-production}
    enabled=${3:-true}
    job_image=${4:-}
    repo=$REPO_ROOT
    rm -rf "$package"
    mkdir -p "$package/packaging"
    cp "$repo/config.example.yaml" "$package/config.example.yaml"
    cp "$repo/packaging/install.sh" "$package/packaging/install.sh"
    cp "$repo/packaging/update-trust.json" "$package/packaging/update-trust.json"
    cp -R "$repo/packaging/systemd" "$repo/packaging/tmpfiles" "$package/packaging/"
    sh "$repo/packaging/scripts/render-updater-config.sh" "$repo/packaging/updater.yaml.tmpl" \
        "$channel" "$enabled" https://updates.meltora.dev > "$package/packaging/updater.yaml"
    chmod 0644 "$package/packaging/updater.yaml"
    if [ -n "$job_image" ]; then
        printf '%s\n' "$job_image" > "$package/packaging/job-image.txt"
        chmod 0644 "$package/packaging/job-image.txt"
    fi
}

fake_host_root() {
    root=$1
    mkdir -p "$root/etc" "$root/usr/bin" "$root/var/lib" "$root/var/log" "$root/opt" "$root/run/user" "$root/var/lib/systemd/linger"
    printf '%s\n' 'root:x:0:0:root:/root:/bin/sh' > "$root/etc/passwd"
    printf '%s\n' 'root:x:0:' > "$root/etc/group"
}

fake_owner_of() {
    getfattr --absolute-names -n user.fake_owner --only-values "$1" 2>/dev/null || printf '%s' 0:0
}

fake_chown() {
    DESTDIR=$1 "$FAKE_BIN/chown" "$2" "$3"
}

fake_snapshot() {
    (
        cd "$1" || exit 1
        find . -print | LC_ALL=C sort | while IFS= read -r entry; do
            if [ -L "$entry" ]; then
                printf 'L %s -> %s\n' "$entry" "$(readlink "$entry")"
            elif [ -f "$entry" ]; then
                printf 'F %s %s %s %s\n' "$entry" "$(/usr/bin/stat -c %a "$entry")" "$(fake_owner_of "$entry")" "$(cksum < "$entry")"
            else
                printf 'D %s %s %s\n' "$entry" "$(/usr/bin/stat -c %a "$entry")" "$(fake_owner_of "$entry")"
            fi
        done
    )
}
