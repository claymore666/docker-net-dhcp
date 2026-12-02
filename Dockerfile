# syntax=docker/dockerfile:1
# The syntax directive enables BuildKit's RUN --mount=type=cache below.
# Docker >= 23 (the runner is 26.1.5) defaults to BuildKit; the Makefile
# also exports DOCKER_BUILDKIT=1 so the classic builder can never be
# picked up and choke on the mount flags.

# The tag names the patch release and the digest pins it. Both, because
# the digest is what Docker enforces and the tag is what a reader — or
# scripts/check-go-pins.sh — can compare against the other Go pins in
# this tree. A `1.26-alpine` tag hid go1.26.5 here through v1.5.0 (#525).
FROM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS builder

# COVER_FLAGS is empty for the production build and `-cover -coverpkg=./...`
# for the instrumented build used by the coverage workflow. Keeping the
# instrumentation behind a build arg means the production image is byte-
# identical to the unparameterized build — no risk of accidentally shipping
# a cover-instrumented binary.
ARG COVER_FLAGS=

# Build identity, threaded into the binary through -ldflags and read back
# out of /Plugin.Health and net_dhcp_build_info. The defaults are the
# words the health document must show when nothing was passed -- never an
# empty string, because an empty label reads as "nothing is wrong" rather
# than "this build does not know". release.yml passes the tag; the
# Makefile passes the short revision; the integration harness passes the
# SHA it builds.
#
# The library version is deliberately NOT an argument: it is a property
# of the tree being built (the module pin in go.mod), so a caller cannot
# get it wrong and a stale image cannot claim a library it does not
# carry.
ARG VERSION=dev
ARG COMMIT=unknown

WORKDIR /usr/local/src/docker-net-dhcp
COPY go.* ./
# Persist the module cache across builds: unchanged go.* means no
# re-download, and the modules survive even when the build layer is
# invalidated by a code change (#255).
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY cmd/ ./cmd/
COPY pkg/ ./pkg/
# The COPY above invalidates this layer on every code change, so go build
# re-runs each PR — but the mounted build cache makes it INCREMENTAL:
# only the packages that actually changed recompile, the rest are reused.
# Go's build cache is keyed on source + flags, so the production and
# -cover builds never reuse each other's objects (no stale-digest hazard).
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    mkdir bin/ && \
    LIBRARY="$(go list -m -f '{{.Version}}' github.com/claymore666/dhcp-golib 2>/dev/null || echo unknown)" && \
    go build $COVER_FLAGS \
      -ldflags "-X github.com/claymore666/docker-net-dhcp/v2/pkg/buildinfo.Version=${VERSION} -X github.com/claymore666/docker-net-dhcp/v2/pkg/buildinfo.Commit=${COMMIT} -X github.com/claymore666/docker-net-dhcp/v2/pkg/buildinfo.Library=${LIBRARY}" \
      -o bin/ ./cmd/...


FROM alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf

# THE IMAGE CONTAINS NO DHCP CLIENT, AND THAT IS AN ASSERTION, NOT A
# SIDE EFFECT. 2.0 performs the whole exchange in the plugin process
# through the in-house library, so there is no dhcpcd, no hook script
# and no helper the plugin shells out to: `grep -rn exec.Command pkg/
# cmd/` matches nothing.
#
# The absence is asserted positively below because the test that used to
# guarantee this list has had its domain emptied. It derived the
# binaries pkg/dhcp execs and compared them against the `test -x`
# operands in both directions; with no exec sites left, the derived set
# is empty and every hand-written operand would be an error while
# asserting nothing at all. An empty universal is satisfied by emptying
# its domain, so the guarantee is restated as something emptying cannot
# satisfy: no DHCP client is installed, and none can be resolved from
# PATH.
#
# Exact pins rather than `apk upgrade`: a version that has been
# superseded fails the build loudly instead of drifting silently between
# builds of the same Dockerfile.
#
# zlib is pinned because the base digest ships 1.3.2-r1, which the
# scanner reports as CVE-2026-4738, fixed in 1.4-r0 (#1438). Drop the
# pin when the base digest ships zlib 1.4-r0 or later.
#
# libssl3 and libcrypto3 carry a floor, not an exact pin: the base digest
# ships 3.5.9-r0, which the scanner reports, and 3.5.9-r2 fixes it
# (#1464). Alpine removed 3.5.9-r1 and then 3.5.9-r2 from the index
# within two days, and each exact pin broke every image build. The
# floor takes whatever fixed build the index holds and still refuses r0.
# The quotes are needed: unquoted, the shell reads `>` as a redirect.
# Drop the floors when the base digest ships 3.5.9-r2 or later.
#
# busybox, busybox-binsh and ssl_client (one source package, all in the
# base) are floored at 1.37.0-r32 for the same reason: the base digest
# ships r31, which the scanner reports as CVE-2026-140044 (#1475). The
# newest alpine:3.24 tag still ships r31, so the floor is the fix.
# Drop the floors when the base digest ships 1.37.0-r32 or later.
#
# NO SECOND DHCP CLIENT (2.0). 1.x shipped dhcpcd and drove it as a child
# process; 2.0 leases in-process through the library, so a client that
# could also lease on the same link is an unmanaged second speaker for
# the same address -- two clients, one binding, and the loser is
# whichever the server answered second.
#
# THE CHECK IS FOR AN *INSTALLED* CLIENT, and that distinction is not a
# nicety. MEASURED against this base digest: `udhcpc` and `udhcpc6` are
# symlinks to /bin/busybox and are present in EVERY Alpine image --
# BusyBox provides them as applets and they cannot be removed without
# removing the shell this line runs in. A refusal that named them
# without that distinction was unsatisfiable: it could only ever fail,
# which is a check with one possible verdict just as much as one that
# can only pass.
#
# So an applet is skipped, and the trailing test is the CALIBRATION that
# keeps the skip honest: it requires busybox's udhcpc to be there. If it
# ever is not, the skip branch has never been taken, the loop cannot be
# said to tell an installed client from an applet, and the build stops
# rather than passing on a premise nobody re-derived.
#
# The other half of the guarantee is not expressible here. The applet IS
# in the image, so what has to be true is that nothing ever RUNS it, and
# that is a property of the source: pkg/dhcp/no_exec_test.go requires
# that no non-test file in this repository imports os/exec.
RUN mkdir -p /run/docker/plugins /var/lib/net-dhcp && \
    apk add --no-cache \
        'busybox>=1.37.0-r32' \
        'busybox-binsh>=1.37.0-r32' \
        iproute2=7.0.0-r0 \
        'libcrypto3>=3.5.9-r2' \
        'libssl3>=3.5.9-r2' \
        'ssl_client>=1.37.0-r32' \
        zlib=1.4-r0 && \
    for c in dhcpcd udhcpc udhcpc6 dhclient dhcpcd6; do \
        p="$(command -v "$c" 2>/dev/null || true)"; \
        [ -n "$p" ] || continue; \
        [ "$(readlink -f "$p")" = /bin/busybox ] && continue; \
        echo "A DHCP client ($c) is INSTALLED in the image at $p. 2.0 leases in-process; anything that can also lease is a second, unmanaged client on the same link." >&2; \
        exit 1; \
    done && \
    if [ "$(readlink -f "$(command -v udhcpc 2>/dev/null || echo /nonexistent)")" != /bin/busybox ]; then \
        echo "The busybox udhcpc applet is not where this check expects it. The loop above skips busybox applets, so with none present it has never taken that branch and cannot be said to distinguish an installed client from an applet. Re-derive it against this base image." >&2; \
        exit 1; \
    fi

COPY --from=builder /usr/local/src/docker-net-dhcp/bin/net-dhcp /usr/sbin/

# The plugin binary is the only thing this image runs, so it is the only
# thing asserted. The dhcp-handler assertion that stood here went with
# the handler: there is no hook script, because there is no child
# process to hook.
RUN test -x /usr/sbin/net-dhcp

ENTRYPOINT ["/usr/sbin/net-dhcp"]
