# Release notes

`docker-net-dhcp` is the successor of [`devplayer0/docker-net-dhcp`][predecessor],
which has not been updated since 2021 and does not build on current
Docker hosts. The 1.x line kept that plugin running on modern Docker and
added the macvlan mode; since 2.0 the plugin runs its own DHCP engine.
The notes below go back to the first release of this project.

[predecessor]: https://github.com/devplayer0/docker-net-dhcp

## v2.8.1

The plugin image requires `busybox`, `busybox-binsh` and `ssl_client` at
1.37.0-r32 or newer, which fixes CVE-2026-140044. The plugin binary is
built with Go 1.27.5, which fixes six CVEs in the Go standard library.
The host directory of the plugin's state can be set with
`docker plugin set`.

### Upgrade notes

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0. The one manifest change since v2.8.0
is that the `/var/lib/net-dhcp` mount is named `state` and its source can
be set. Its host path is unchanged, and Docker 26.1.5 reports the same
privilege list for both manifests, so `docker plugin upgrade` from v2.8.0
asks for nothing new.

<!-- manifest-delta: begin baseline=v2.8.0 -->

| field | v2.8.0 | v2.8.1 | prompted |
| --- | --- | --- | --- |
| `linux.capabilities` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | no change |
| `network.type` | `host` | `host` | no change |
| `ipchost` | `false` | `false` | no change |
| `pidhost` | `true` | `true` | no change |
| `mounts` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | no change |
| `propagatedmount` | `(absent)` | `(absent)` | no change |
| `linux.devices` | `(absent)` | `(absent)` | no change |
| `linux.allowalldevices` | `false` | `false` | no change |
| `env` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `DHCPV6_ABSENCE_MEMORY`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `DHCPV6_ABSENCE_MEMORY`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | no change |

<!-- manifest-delta: end -->

**The state directory.** The default stays `/var/lib/net-dhcp`, and a
host that keeps it needs no action. On a host where that directory can
disappear, for example one that resets `/var/lib` on an OS update:

- The directory must exist before Docker starts, whether it is the
  default or one you set. Docker does not create it. An enabled plugin
  whose directory is missing when Docker starts can crash `dockerd` on
  every start (#660). With a moved directory missing, `dockerd` 29.10.2
  crashed at each start until it reached its start limit and stayed down,
  on a daemon restart and on a host reboot. Putting the directory back
  and restarting Docker recovered it.
- To use another directory, first stop the containers on the plugin's
  networks and remove those networks: Docker refuses to disable a plugin
  while a network uses it. Then disable the plugin, create the directory,
  copy all of `/var/lib/net-dhcp` into it (`cp -a`), run
  `docker plugin set <plugin> state.source=/path`, enable the plugin,
  create the networks again and then the containers.
- The copy keeps the audit ledger (`audit_log`) and the secret of
  `ipv6_iid=stable-privacy`. It does not carry addresses over: a network
  created again has a new id, and lease records and tombstones are filed
  under the old one. A container can come back with another address, and
  without `--mac-address` with another MAC. Stable-privacy addresses
  change too, because the network id is one of their inputs.
- A new install starts from the default: append `state.source=/path` to
  `docker plugin install`.
- Leave `STATE_DIR` at its default. `state.source` moves the host side of
  the mount.
- `docker plugin upgrade` puts the source back to `/var/lib/net-dhcp`, so
  set it again before you enable the plugin. After an upgrade
  `docker plugin inspect` can still list your path under
  `.Settings.Mounts`; `.Config.Mounts` shows the path that is mounted
  (measured on Docker 26.1.5, and on 29.10.2 with an upgrade to the same
  version).
- The setting was tested on Docker 26.1.5, in CI on 29.10.1, and on
  29.10.2, where a restart of the Docker daemon and a host reboot both
  kept the plugin enabled on the moved directory.

See Moving the state directory in `docs/reference.md`.

### Fixed

- The host directory of the plugin's state could not be changed, because
  Docker accepts a setting only on a named, settable mount. The
  `/var/lib/net-dhcp` mount is now named `state` and its source can be
  set (#1484, PR #1490).
- The plugin binary is built with Go 1.27.5 (v2.8.0: 1.27.4), which fixes
  CVE-2026-97044, CVE-2026-97048, CVE-2026-97049, CVE-2026-97050,
  CVE-2026-97053 (HIGH) and CVE-2026-97047 (MEDIUM) in the Go standard
  library. The image scan reports all six in a binary built with 1.27.4
  (#1488, PR #1489).
- The plugin image requires `busybox`, `busybox-binsh` and `ssl_client`
  at 1.37.0-r32 or newer (a floor, not an exact pin, so an Alpine index
  update cannot break the build). The v2.8.0 image carried all three at
  1.37.0-r31 from its `alpine:3.24.4` base, which the image scan reports
  as CVE-2026-140044 (HIGH); the newest `alpine:3.24` tag still ships
  r31, so a base bump does not clear it (#1475, PR #1476).

### CI

- A release tag, rc or final, is refused while a HIGH or CRITICAL
  code-scanning alert is open (#1479, PR #1480).
- Workflow runs are kept for 30 days (was 7), so merged pull requests
  keep their CI run longer (#1488, PR #1489).
- The Tested against page of the docs site carries the rows of the lab run
  on v2.8.1-rc2, Windows included. The README, the docs index and the
  roadmap list v2.8.1 as released.

## v2.8.0

An IPAM-mode restart now keeps the container's address on a DHCP server
that files leases by hardware address: the plugin hands the previous
lease back with a DHCPRELEASE and asks for the same address under the
new MAC. Behind a DHCP relay the IPv4 client renews at T1 again. The
`ipam_rebind_moved` counter reports a restart the server answered with
another address, and the `ipv6_token` driver option fixes the low 64
bits of a container's SLAAC addresses (dhcp-golib v1.6.0).

### Upgrade notes

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0. The manifest is the same as v2.7.0's,
so `docker plugin upgrade` from v2.7.0 asks for nothing new.

| field | v2.7.0 | v2.8.0 | prompted |
| --- | --- | --- | --- |
| `linux.capabilities` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | no change |
| `network.type` | `host` | `host` | no change |
| `ipchost` | `false` | `false` | no change |
| `pidhost` | `true` | `true` | no change |
| `mounts` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | no change |
| `propagatedmount` | `(absent)` | `(absent)` | no change |
| `linux.devices` | `(absent)` | `(absent)` | no change |
| `linux.allowalldevices` | `false` | `false` | no change |
| `env` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `DHCPV6_ABSENCE_MEMORY`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `DHCPV6_ABSENCE_MEMORY`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | no change |

| What changed | What it does to you |
| --- | --- |
| An IPAM-mode restart that reclaims a stopped container's lease sends one DHCPRELEASE for the previous lease, waits two seconds, then asks for the same address under an identifier derived from the new MAC (#1416) | `docker restart` of such a container takes two seconds longer. The DHCP server logs a RELEASE at the restart, and `releases_sent` counts it, on a network with `release_lease=never` too |
| A server that files leases by hardware address (dnsmasq with `--dhcp-ignore-clid`, BusyBox udhcpd, a consumer router) gives the restarted container its address back (#1416) | Before, such a server handed the new MAC another address. A server that files by client identifier gives the released address to the new identifier the same way |
| The hand-over is skipped when the release could be lost (#1416): the server, or the gateway to a relayed one, does not answer an ARP probe within one second; or the server answers from an address the plugin's host holds. It is also skipped on a network with `client_id`, in `ipvlan`, and for a container started with `--mac-address` | The plugin asks under the previous client identifier, with no release and no wait, as before v2.8.0. Only a server that files by client identifier gives the same address then |
| `release_lease=never` sends no DHCPRELEASE at the stop, with one exception: the IPAM-mode hand-over above (#1416) | A rule that blocks outbound DHCP releases on a `never` network sees one at a restart. The reference states the exception beside the option |
| The new `ipam_rebind_moved` counter, in `/health` and the metrics endpoint, counts a restart that claimed a stopped container's lease and was given another address (#1416) | It does not affect `healthy`. A restart with `--ip` is not counted |
| Behind a DHCP relay the IPv4 client sends the unicast RENEW at T1; it renewed only by the broadcast REBIND at T2 (#1419, dhcp-golib v1.5.2) | Less broadcast load on the relay and more margin before a short lease expires. A DHCP server on the same link is unaffected. A relay that is not a router does not forward the frame, and the lease renews at T2 as before |

### New

- In IPAM mode a restarted container keeps its address on a server that
  files leases by hardware address: the plugin releases the previous
  lease, waits two seconds and asks for the same address under the new
  MAC's own identifier. The cases where it does not are in the table
  above. `ipam_rebind_moved` counts a restart the server answered with
  another address (#1416, PR #1423). See Restart stability in
  `docs/reference.md`.
- The per-endpoint driver option `ipv6_token` fixes the low 64 bits of
  every SLAAC address a container forms, written like `ip token set`
  (`--network name=lan-dhcp,driver-opt=ipv6_token=::53`, or
  `driver_opts` in Compose). The address is the advertised prefix plus
  the token, known before the container starts, and it survives
  `docker restart`, a new MAC and a plugin restart. It takes precedence
  over the network's `ipv6_iid`. The container does not start, with an
  error that names the value, on a token with upper bits set, zero or
  an RFC 5453 reserved identifier; on a network with `ipv6_mode=off` or
  `dhcp`, or in IPAM mode; and when another container on the network
  holds the same token. The link-local address keeps its MAC-derived
  identifier. Not available on `ipvlan` (#1456, PR #1468). See the
  `ipv6_token` row in `docs/reference.md`.

### Fixed

- Behind a DHCP relay the IPv4 client never sent the unicast RENEW at T1
  and renewed only by the broadcast REBIND at T2. The library transport
  refused a unicast to a server it had heard nothing from, and a relayed
  reply names the server in option 54 but arrives from the relay.
  dhcp-golib v1.5.2 sends the frame to the relay's hardware address with
  the server as IP destination (RFC 2131 section 4.4.5); the plugin pins
  it (#1419, PR #1420).
- The reference said `register_dns` pairs with the option-12 hostname
  hint. With `register_dns` on, the DHCPv4 client sends option 81 in
  place of option 12 on every DISCOVER and REQUEST (RFC 4702 section
  3.1), so a router that registers names only from option 12 shows the
  container with no name. The `register_dns` row and the Dynamic-DNS
  registration section now say so and advise leaving the option off on
  such a router; nothing changes in use (#1426, PR #1427).
- The plugin image is built with Go 1.27.4 (v2.7.0: 1.27.3), which fixes
  the standard-library `net/http` advisory GO-2026-6859, a crash of an
  HTTP/1 server. The plugin serves its API and its metrics endpoint
  through that server (#1440, PR #1441).
- The plugin image pins `zlib` 1.4-r0. The image scan reported
  CVE-2026-4738 against the 1.3.2-r1 that the `alpine:3.24.3` base
  ships (#1438, PR #1443). The base is `alpine:3.24.4` since
  v2.8.0-rc3 and ships the same 1.3.2-r1, so the pin stays (PR #1453).
- The plugin pins dhcp-golib v1.6.0 (was v1.5.2), which adds the fixed
  SLAAC identifier the `ipv6_token` option uses; EUI-64 and
  stable-privacy behave as before (#1456, PR #1468).
- The plugin binary carries `github.com/moby/moby/api` v1.57.0 (was
  v1.56.1), `github.com/moby/moby/client` v0.6.3 (was v0.6.2),
  `golang.org/x/sys` v0.50.0 (was v0.49.0) and OpenTelemetry v1.47.0
  (indirect, was v1.45.0); the image builds on `alpine:3.24.4` (was
  3.24.3) and a new `golang:1.27.4-alpine` digest. The manifest and the
  plugin's behaviour are unchanged (PR #1454, PR #1453, PR #1448).
- The plugin image requires `libssl3` and `libcrypto3` at 3.5.9-r2 or
  newer (a floor, not an exact pin, so an Alpine index update cannot
  break the build); the base image's 3.5.9-r0 is refused. The image
  scan reported five OpenSSL advisories (CVE-2026-107496, CVE-2026-95691,
  CVE-2026-95692, CVE-2026-88822, CVE-2026-88823) against the 3.5.9-r0
  that the `alpine:3.24.4` base ships. The plugin does not link OpenSSL
  (#1464, PR #1465, PR #1473).

### CI

- The IPAM restart integration test reads the release and the new lease
  from the server's own log and lease file, on a server that files by
  client identifier, on one that files by MAC (`--dhcp-ignore-clid`),
  both in their own namespace, and on a server in the plugin's namespace,
  where it expects no release (#1416, PR #1423).
- The docs site has a Tested against page: one row per real-server lab
  cell with the plugin version, the lab version, the date, the verdict
  counts and a link to the results page. The README and the testing
  guide link to it, and the release runbook runs each rc through the lab
  before the final tag (#1433, PR #1434). The page carries the rows of the
  lab run on v2.8.0-rc4. Its one FAIL in the OpenWrt row, scenario C3 on
  `bridge`, passed in five of five repeats, and no cause in the plugin was
  found. The README, the docs index and the roadmap list v2.8.0 as released.
- The release workflow's step that publishes the Hub alias copies the
  manifest and its referrers again before each failed signature re-read.
  In the v2.8.0-rc2 run the copy ran 7 s after signing and left out the
  signature bundle, which the source registry listed only later, so the
  six re-reads all failed. A re-copy that fails now says the alias is
  already published (#1446, PR #1447).
- The Hub alias step reads the signature up to 12 times, 60 s apart
  (11 min), where it read six times, 10 s apart. On v2.8.0-rc3 the alias
  held the signature bundle and its referrers listing stayed empty for
  about 4.5 min. Both build jobs allow 30 min (was 20) (#1459, PR #1460).
- The recorded engine request fixtures are re-recorded on Docker 29.10.1,
  the engine the integration lane runs (the fixtures were recorded on
  29.9.0). No recorded request body changed (#644, PR #1466).
- Bumps of the CI actions (`actions/setup-go` 7.1.0,
  `actions/dependency-review-action` 5.0.1, `ossf/scorecard-action`
  2.6.0, `github/codeql-action` 4.39.5, `sigstore/cosign-installer`
  4.1.4, which installs Cosign 3.1.5, and `anchore/sbom-action`
  download-syft 0.24.4), of the docs site's `mkdocs-material` (9.8.2)
  and of the CI runner image's `debian:trixie-slim` digest (PR #1455,
  PR #1452, PR #1461, PR #1462, PR #1463).

## v2.7.0

A container can carry its own DHCP client identifier with the
`client_id` driver option, which lets ipvlan containers keep their
address across `docker restart` and a recreate. The error for a macvlan
or ipvlan child the kernel refuses with EBUSY now names the children the
plugin holds on that parent. A SLAAC address no longer leaves the
kernel's own prefix route behind after the router withdraws its prefix.
The plugin image drops five apk pins that Alpine 3.24.3 makes redundant.

### Upgrade notes

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0. The manifest is the same as v2.6.1's,
so `docker plugin upgrade` from v2.6.1 asks for nothing new.

| field | v2.6.1 | v2.7.0 | prompted |
| --- | --- | --- | --- |
| `linux.capabilities` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | no change |
| `network.type` | `host` | `host` | no change |
| `ipchost` | `false` | `false` | no change |
| `pidhost` | `true` | `true` | no change |
| `mounts` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | no change |
| `propagatedmount` | `(absent)` | `(absent)` | no change |
| `linux.devices` | `(absent)` | `(absent)` | no change |
| `linux.allowalldevices` | `false` | `false` | no change |
| `env` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `DHCPV6_ABSENCE_MEMORY`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `DHCPV6_ABSENCE_MEMORY`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | no change |

| What changed | What it does to you |
| --- | --- |
| On an ipvlan network that sets `client_id`, a second container is refused when it is created, with an error naming the container that holds the id (#219) | Before, the second container took a lease and then failed with "address already in use". A compose file that relied on a network `client_id` for several ipvlan containers needs the `client_id` driver option on each container instead |
| On a bridge or macvlan network that sets `client_id`, a second container logs a warning naming the other container and still starts (#219) | Nothing is refused. A log alert on the warning text is the only effect |
| In every mode, a second container whose effective `client_id` equals a live one's is refused when either of the two set it with the driver option (#219) | A container cannot take over the id of another container on the same network, or of a network-wide `client_id` that another container sends |
| An ipvlan IPv4 DHCPRELEASE (`release_lease`) carries the parent link's MAC as `chaddr`, the MAC the request carried, in place of a synthetic key (#219) | ISC dhcpd, which answered the old release "(not found)", can match it. Kea and dnsmasq matched by client id and are unchanged. IPv6 releases are unchanged |
| The macvlan and ipvlan EBUSY error from the kernel gains a second sentence about the children the plugin holds on the parent (#1372) | A check that matches the whole old text needs updating. The other-kind, unreadable-table and passthru messages are unchanged |
| An address formed from a Router Advertisement (`ipv6_mode=slaac`, or `auto` after its fallback) is installed without the kernel's prefix route; the prefix is on-link only through the route the plugin installs from the advertisement's on-link flag (#1412) | On a network with `skip_routes=true`, a SLAAC prefix is no longer on-link: traffic to other hosts in that prefix goes through the router, where before the kernel's own route reached them directly. A network without `skip_routes` sees the same routes, minus the kernel route that stayed up to two hours after the router gave the prefix a valid lifetime of 0. Addresses granted by a DHCPv6 server are unchanged |

### New

- A `client_id` driver option sets DHCP option 61 for one container:
  `docker run --network name=lan-dhcp,driver-opt=client_id=web`, or
  `driver_opts: {client_id: web}` under the network in a Compose service.
  It works in bridge, macvlan and ipvlan and takes precedence over the
  network's `client_id` and over the derived default. The value is sent
  as RFC 2132 opaque bytes (type `0x00`), at most 254 octets, like the
  network option. It is what ipvlan containers need to keep an address:
  ipvlan containers share one MAC, so a server tells them apart only by
  the identity the plugin derived, which changes with every
  `docker restart`. With the option the container sends the same value
  after `docker restart` and after `docker rm` and `docker run`, so a
  server that files leases by client identifier gives it the same
  address, and a reservation on the value holds. A second live endpoint
  on the same network with the same value is refused at
  CreateEndpoint, before any DHCP packet; the claim is released when
  the container goes and is restored from the lease records when the
  plugin restarts. The option needs a network created with
  `--ipam-driver null` and is refused on a network that uses this plugin
  as IPAM driver, where the address is leased before the endpoint
  exists. Every replica of a Compose service
  gets the same `driver_opts`, so a service with a fixed `client_id`
  runs one replica (#219, PR #1404).
- When the kernel refuses a macvlan or ipvlan child with EBUSY and the
  host's link table shows no child of the other kind on the parent, the
  error and a Warn log line now list what the plugin holds on that
  parent: its macvlan and ipvlan endpoints, which sit in container
  namespaces the host's link table cannot see; endpoints between Leave
  and DeleteEndpoint, whose child can still sit in the dying sandbox;
  and host-namespace children of an endpoint the plugin still knows.
  Each entry shows the endpoint, network, kind, container and age, or
  "recovered by the plugin restart" for a manager rebuilt after a
  restart. The list is sorted and capped at five, then "and N more", and
  the line counts the other children on the parent, with how many carry
  an endpoint tag the plugin no longer holds. A holder the plugin has no
  endpoint for, in another driver's namespace or a leaked one, reads as
  "holds no child". The path makes no Docker daemon call (#1372, PR
  #1405).

### Fixed

- A shared network `client_id` on ipvlan, where the second container
  took the first one's lease and then failed with "address already in
  use", is refused at CreateEndpoint (#219, PR #1404).
- An ipvlan DHCPRELEASE carried the record's synthetic hardware address,
  which ISC dhcpd did not match (#219, PR #1404).
- After a Router Advertisement gave a SLAAC prefix a valid lifetime of
  0, the plugin removed its own on-link route but the kernel's prefix
  route for the address stayed, for up to two hours (the address is kept
  under RFC 4862 section 5.5.3 e). An address formed from an
  advertisement is now installed with `IFA_F_NOPREFIXROUTE`, so the
  prefix is on-link only through the plugin's route. An address
  installed with finite lifetimes by an earlier version keeps its kernel
  route until its old expiry after a plugin restart. When a re-formed
  address shares the prefix with the Docker engine's address and that one
  is removed, the kernel route can stay; that needs a duplicate
  interface identifier and is not handled (#1412, PR #1413).

### CI

- The plugin image no longer pins `libcrypto3`, `libssl3`, `zlib`,
  `musl` and `musl-utils`. The base `alpine:3.24.3` ships the versions
  the pins named (OpenSSL 3.5.9-r0, zlib 1.3.2-r1, musl 1.2.6-r3), the
  built image reports the same versions, and the image scan finds no
  vulnerability. The `iproute2` pin stays. The comments in the APK pin
  drift and Trivy workflows describe what the workflows do (#1406, PR
  #1407).
- An integration test runs the `client_id` option on the ipvlan fixture:
  the server files the lease under the option's value, the address is
  the same after `docker restart` and after a recreate, a second value
  gets a second address, and a duplicate is refused naming its holder
  (#219). A second one makes a macvlan container start fail on a parent
  occupied by an ipvlan container, and the error must name the
  occupant's endpoint and network (#1372).
- The README, the docs index and the testing guide name the servers,
  hosts and results of the latest real-server lab run, and the README
  names the APIPA fallback and the monitoring surfaces. The reference
  says when a restarted container keeps its address (a server that files
  leases by client identifier, or a container started with
  `--mac-address`) and when a tombstone matches without a hostname
  (#1417, PR #1418, PR #1421).

## v2.6.1

An `ipv6_mode=auto` endpoint that fell back to the advertised prefix
gets that prefix's lifetimes at once and stops soliciting the silent
DHCPv6 server. The plugin image is built with Go 1.27.3 for a
`crypto/x509` advisory and runs on Alpine 3.24.3 with musl 1.2.6-r3 for
CVE-2026-107891. The reference now names when the plugin removes
an IPv6 address, and each release run reads the Docker Hub descriptions
back.

### Upgrade notes

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0. The manifest is the same as v2.6.0's,
so `docker plugin upgrade` from v2.6.0 asks for nothing new.

| field | v2.6.0 | v2.6.1 | prompted |
| --- | --- | --- | --- |
| `linux.capabilities` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | no change |
| `network.type` | `host` | `host` | no change |
| `ipchost` | `false` | `false` | no change |
| `pidhost` | `true` | `true` | no change |
| `mounts` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | no change |
| `propagatedmount` | `(absent)` | `(absent)` | no change |
| `linux.devices` | `(absent)` | `(absent)` | no change |
| `linux.allowalldevices` | `false` | `false` | no change |
| `env` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `DHCPV6_ABSENCE_MEMORY`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `DHCPV6_ABSENCE_MEMORY`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | no change |

### Fixed

- On an `ipv6_mode=auto` network whose DHCPv6 server does not answer, an
  endpoint that fell back to the advertised prefix kept its address with
  infinite lifetimes (`valid_lft forever preferred_lft forever`) until
  its long-running client fell back a second time, and that client
  solicited the silent server again on the next Router Advertisement
  with the managed flag set. The client now resumes the formed address
  in `slaac` mode, sends no Solicit, and installs the advertised
  lifetimes once duplicate address detection confirms the address. An
  endpoint holding a DHCPv6 lease and `ipv6_auto_strict` keep their
  behaviour (#1369).
- The reference and the `ipv6_addresses_withdrawn` help text said an
  address whose prefix the router stopped advertising is removed. The
  plugin does not remove an address for that alone (RFC 4861 section
  6.3.4), and the text now names what does: a formed address goes when
  its valid lifetime runs out (RFC 4862 section 5.5.4); a Prefix
  Information option with a valid lifetime of 0 cuts the remaining
  lifetime to two hours when more than two hours are left and is
  otherwise ignored (RFC 4862 section 5.5.3 e); a DHCPv6 address goes
  when a Reply names it with a valid lifetime of 0 or when its valid
  lifetime runs out (RFC 9915 section 18.2.10.1). Nothing changes in use
  (#1368).
- The reference said a Rapid Commit lease takes two messages. A DHCPv6
  server also logs one Confirm and its Reply when the container starts,
  with or without `rapid_commit`: the long-running client takes over the
  lease granted at container creation (RFC 8415 section 18.2.12). A
  binding that holds a delegated prefix (`ipv6_pd`) resumes with a
  Rebind. The `rapid_commit` row and the Rapid Commit row now say so;
  nothing changes in use (#1371).
- The plugin image is built with Go 1.27.3 (v2.6.0: 1.27.2), which fixes
  the standard-library `crypto/x509` advisory GO-2026-6809 (#1383).
- The plugin image pins `musl` and `musl-utils` 1.2.6-r3. The image
  scan reported CVE-2026-107891 against the 1.2.6-r2 that the v2.6.0
  base shipped (#1395, PR #1396). The image runs on `alpine:3.24.3`
  (v2.6.0: 3.24.2) (PR #1397).
- The Docker Hub descriptions of `net-dhcp` and its `docker-net-dhcp`
  alias were not updated by the release runs since v1.7.0: Docker Hub
  refused each write and the run reported the step as passed. A new
  release job reads both descriptions back after the sync and fails when
  either differs from the tagged README or the short description; a run
  without Docker Hub credentials records them as not verified (#1324).

### CI

- A unit test pins that the plugin installs the delegated-prefix route
  as `unreachable` with `proto dhcp`, which it already did. iproute2's
  `ip -6 route` shows the protocol; BusyBox `ip`, as in Alpine images,
  prints no protocol for any route (#1370).
- The Go version keys under `.github/workflows`, the plugin image's
  builder, the Go download in the runner image and the default in the
  integration installer move to 1.27.3, and the coverage floor files
  name go1.27.3 with no floor moved. `go.mod` stays at `go 1.27.0`, and
  the runner image's seeded builder stays at `golang:1.26-alpine`
  (#1383).
- `SECURITY.md` and the docs index state that the 1.x line is end of
  life: v1.9.0 was its last release, and security fixes go to the latest
  2.x release only (#1381).
- The repository page shows a Sponsor button, and the README has a
  support line with the same link (#1376).
- The first screen of the README and the docs index states the problem
  the plugin solves and that every release is run against real DHCP
  servers in the lab (#1324).
- The testing guide reports the v2.6.0-rc2 lab run and its limits, where
  it still reported the v2.5.0 run as the latest (#1388).
- The README, the docs index and the internals page name the integration
  lane's engine as 29.9.2, read from the lane's engine drift check; they
  said 29.9.0 (#1388).
- The weekly APK pin drift check (`scripts/check-apk-pins.sh --strict`)
  was red on its 2026-10-25 run. It read text after the `apk add` pin
  list as pins and compared each pin with the version installed in the
  base image, not the newest version the package index offers. It now
  reads only the pins, orders versions with apk's own comparison, and
  fails when a pin is behind the index or not in it (#1398, PR #1399).
- Dependency bumps: the `golang:1.27.3-alpine` builder digest and the CI
  runner image's `debian:trixie-slim` digest (PR #1397);
  `github/codeql-action` 4.39.1, `actions/setup-python` 7.1.0 and
  `ossf/scorecard-action` 2.5.0 (PR #1394); `certifi` 2026.10.19 for the
  docs site build (PR #1392).

## v2.6.0

A network created with `--ipv4=false` runs no DHCPv4, and an IPAM-mode
network takes a typed IPv6 `--subnet` as its IPv6 pool, with `--ip6` as
the address hint to the DHCPv6 server. `release_lease` hands an IPv4
lease back from a parent that has no IPv4 address, and the plugin image
is built with Go 1.27.2. Nine defects found by the pre-release bug hunt
and the first real-server lab run against rc1 are fixed before the final.

### Upgrade notes

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0. The manifest is the same as v2.5.0's,
so `docker plugin upgrade` from v2.5.0 asks for nothing new.

| field | v2.5.0 | v2.6.0 | prompted |
| --- | --- | --- | --- |
| `linux.capabilities` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | no change |
| `network.type` | `host` | `host` | no change |
| `ipchost` | `false` | `false` | no change |
| `pidhost` | `true` | `true` | no change |
| `mounts` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | no change |
| `propagatedmount` | `(absent)` | `(absent)` | no change |
| `linux.devices` | `(absent)` | `(absent)` | no change |
| `linux.allowalldevices` | `false` | `false` | no change |
| `env` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `DHCPV6_ABSENCE_MEMORY`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `DHCPV6_ABSENCE_MEMORY`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | no change |

| What changed | What it does to you |
| --- | --- |
| A network created with `docker network create --ipv4=false` (Docker 28 or later) runs no DHCPv4 (#1135) | Its containers get no IPv4 address, no IPv4 default route and no `docker_gwbridge` link, where the plugin ran DHCPv4 on such a network before. `--ipv4=false` with `ipv6_mode=off`, `--ip` on such a network, and the flag written as a `-o` option are refused |
| `lease_state` in the `/Plugin.Health` `endpoints` entries takes the new value `ipv4_off`, with an empty `address`, for an endpoint of a `--ipv4=false` network (#1135) | A dashboard or alert that expects only `bound`, `acquiring` or `link_local` needs updating |
| An IPv4 release with `release_lease` from a parent that has no IPv4 address is sent and counts in `releases_sent`, where it counted in `release_failures` (#1288) | An alert on `release_failures` for such a parent goes quiet. A relayed server whose lease names no gateway, or a gateway that does not answer, still counts there |
| A network with an IPv6 pool stores its options at state schema v3; every other network stays at v2 or v1 (#1132) | Going back to v2.5.0 or earlier, the plugin refuses such a network's stored options and leaves the file as found. Other networks load as before |
| `conflict_check=wait` is refused at `docker network create` on `mode=ipvlan`, and an ipvlan network that sets no `conflict_check` runs `async` (#1347) | A compose file that writes `conflict_check=wait` on an ipvlan network fails at create and needs `async` or `off`. An existing ipvlan network that stored `wait` keeps running it until recreated |
| Docker's `--ipv6` on an `--ipam-driver null` network with no `-o ipv6` or `-o ipv6_mode` now enables DHCPv6 (#1343) | Such a network's containers get an IPv6 address where they got none. `--ipv6` beside `-o ipv6_mode=off` is refused at create as contradictory; beside `link_local_fallback` or `ipv6_iid=stable-privacy` it is refused naming `ipv6_mode=dhcp` |
| On an engine below Docker 28, a host IPv6 route whose next hop is link-local is left out of Join (#1344) | Containers on such an engine no longer fail to start when the host learned routes from a Router Advertisement; they lack those routes until the engine is 28 or later |
| `release_lease=on_stop` releases the address of an endpoint whose DHCP client never started, at `docker stop` (#1342) | `releases_sent` counts these; before, the lease stayed held on the server until it expired |
| On macvlan and ipvlan, a missing `-o parent=<link>.<id>` is refused with a line naming `-o parent=<link> -o vlan=<id>` (#1345) | The message text changed; a check that matched the old text needs updating |

### New

- A network created with `docker network create --ipv4=false` on Docker 28
  or later now runs no DHCPv4. The plugin reads the engine's flag at create
  and stores it with the network's options, so a container start and a
  plugin restart see it without asking the engine. Its containers get only
  their DHCPv6 or SLAAC address, with no IPv4 address, no IPv4 default
  route and no second link on `docker_gwbridge`: Join tells Docker not to
  attach one when the network has no IPv6 gateway either. The
  `validate_dhcp` probe is skipped with a warning, and no option 108 is
  sent. `/Plugin.Health` shows `lease_state` `ipv4_off` with an empty
  `address`. Refused at `docker network create`, each naming the remedy:
  `--ipv4=false` with `ipv6_mode=off`, and the flag written as a `-o`
  option (`ipv4`, `ipv4_off` or `com.docker.network.enable_ipv4`). `--ip`
  on such a network is refused when a container starts or connects. `mode=ipvlan`
  still needs `ipv6_mode=dhcp` (#1135).
- On a network with this plugin as IPAM driver, `--ipv6` works with a
  typed IPv6 `--subnet` (a /126 or shorter) and `-o ipv6_mode=dhcp`. The
  prefix becomes the network's IPv6 pool, so Docker, `docker inspect` and
  Compose know each container's IPv6 address. The DHCPv6 server picks the
  address in a short exchange when Docker asks for it, and `--ip6` goes to
  the server as the address hint. A reply naming another address than
  `--ip6`, or one outside the typed subnet, is refused and released, the
  message names both addresses, and the container does not start. A
  silent or exhausted server fails the start inside the plugin's time
  budget. A container restart keeps the address and the DUID, a plugin
  restart keeps the address, and `release_lease` sends one Release per
  family. Refused at
  `docker network create`, naming the subnet or the option: a /127 or
  /128, `::/0`, a multicast or IPv4-mapped prefix, an IPv6 pool with an
  `ipv6_mode` other than `dhcp`, and an IPv6 pool with no IPv4 pool from
  this driver beside it. `--ip6` with `ipv6_temporary=true` and two
  containers with one `--mac-address` are refused when a container starts
  or connects. `--ipv6` with no IPv6 `--subnet` stays refused (#1132).

### Fixed

- `release_lease` (`on_stop` and `on_remove`) now hands an IPv4 lease back
  when the parent interface has no IPv4 address, the usual shape of a
  dedicated macvlan or ipvlan parent. Before, the DHCPRELEASE was skipped
  and counted in `release_failures`, so the lease stayed held on the DHCP
  server until it expired. The release goes out from the leased address
  to the DHCP server, or to the lease's gateway when the server sits
  behind a relay. An IPv6 Release still needs a link-local address on the
  parent, and a plugin-made bridge or `vlan` sub-interface still refuses
  `release_lease` at create (#1288).
- A `dh-*` host link left on a macvlan or ipvlan parent by a `CreateEndpoint`
  that outlived the daemon's timeout is removed again: at the cancelled
  create itself, at `DeleteNetwork`, by the stale-network sweep and at
  plugin start, when no known endpoint owns it. Such a link blocked every
  ipvlan child on that parent until reboot (#1339).
- The "arrived with no body" refusal names what happened: the daemon re-sent
  a call whose body it had already spent, after a transport failure on the
  first attempt (the daemon log line `Unable to connect to plugin: ... retrying`)
  or the timeout of a plugin enabled with `docker plugin enable --timeout`.
  It said the plugin call timeout had expired at a 30s default; `docker
  plugin install` and a daemon restart set no call timeout, and the docs
  say so now (#1340).
- An `--ipv4=false` network created under v2.5.0 has no stored IPv4 flag.
  The plugin now reads the engine's flag once for such a network and stores
  it, so the upgraded network stops running DHCPv4. When that network
  enables no other address family, it keeps DHCPv4 on and logs one warning
  naming the recreate step (#1341).
- `release_lease=on_stop` hands the address back at `docker stop` for an
  endpoint whose persistent DHCP client failed to start, from the lease
  records, both families. Before, `Leave` found no client and nothing was
  released (#1342).
- Docker's `--ipv6` on an `--ipam-driver null` network, with neither
  `-o ipv6` nor `-o ipv6_mode` written, now behaves as `-o ipv6=true` and
  is stored with the network's options. It was accepted and gave
  containers no IPv6 at all, because the engine disables IPv6 on a link it
  has no address for. `--ipv6` beside `-o ipv6_mode=off` is refused as
  contradictory (#1343).
- On an engine below Docker 28, a host IPv6 route with a link-local next
  hop (as systemd-networkd and NetworkManager install from a Router
  Advertisement) is left out of Join, with one Info line per route. Those
  engines looked the next hop up before the link was up and failed the
  container start (#1344).
- `-o parent=eth0.100` for a VLAN sub-interface that does not exist is
  refused with a line naming `-o parent=eth0 -o vlan=100`, the spelling
  this plugin takes where Docker's own drivers create the sub-interface
  (#1345).
- `release_lease=on_remove` in bridge mode sends its DHCPRELEASE beside a
  DHCP client running on the host for that bridge. The release socket
  shares the client port the way systemd-networkd, dhclient and
  NetworkManager hold it, and a failed send now logs its error in the
  `send_failed` warning. A host client that holds the DHCPv6 port 546
  without sharing still makes the IPv6 Release fail, with the reason in
  the log (#1346, dhcp-golib v1.5.1).
- `conflict_check=wait` on `mode=ipvlan` is refused at `docker network
  create`: an ipvlan child does not receive the ARP replies to its own
  probes (RFC 5227 section 2.1.1), so the pre-bind probe could never find a
  conflict and only cost its window. An absent `conflict_check` on ipvlan
  resolves to `async`, whose post-bind listener does detect a late squatter
  (#1347).
- The plugin ships dhcp-golib v1.5.1 (v2.5.0: v1.4.4). The library's
  link-release path, added in v1.5.0, is what carries the #1288 release
  from a parent with no IPv4 address (#1307). v1.5.1 lets the release
  socket share the DHCP client port with a host client, which is what
  carries the #1346 bridge release.
- The plugin image is built with Go 1.27.2 (v2.5.0: 1.27.1), which fixes
  four standard-library `net/http` advisories (GO-2026-6611, GO-2026-6612,
  GO-2026-6613, GO-2026-6617) (#1291).
- The plugin writes the `disable_ipv6` sysctl of the links it creates (a
  `vlan` sub-interface, a plugin-made bridge, a macvlan or ipvlan child)
  through a directory handle rooted at the sysctl directory, so a link
  name can never reach a file outside it. Link names were already
  validated, and nothing changes in use (#1289).
- The `rapid_commit` row of the reference said Kea answers Rapid Commit
  for both families. Kea answers it for DHCPv6 only, with `rapid-commit`
  set on the subnet; its DHCPv4 server does not implement RFC 4039, so on
  a Kea DHCPv4 segment the exchange stays at four messages (#1293).

### Lab run

The release candidate v2.6.0-rc2 ran once through the real-server lab
(claymore666/docker-net-dhcp-lab, the development branch after v0.2.0;
results page in its pull request #90): Kea, ISC dhcpd, dnsmasq, udhcpd,
Pi-hole, OpenWrt and a Kea relay as servers, Kea HA and ISC failover
pairs, hosts on Debian 13, Ubuntu 24.04 and Debian 11 with Docker 20.10,
each cell upgrading from v2.5.0. Thirteen of fourteen cells wrote
verdicts; the MikroTik CHR image did not build, a lab error. 3761 rows:
1683 PASS, 1384 not applicable, 401 FAIL, 293 BLOCKED. A second pass
reran the 35 rows that had timed out under load: 31 passed, two stayed
FAIL, two did not run. The D3, D4 and F rows that were missing on rc1 are
present.

Plugin findings, each with an issue: an address of a prefix the router
stopped advertising stays on the link (#1368, as on rc1); `ipv6_mode=auto`
installs the SLAAC address with infinite lifetimes (#1369); the
delegated-prefix route carries no `proto dhcp` (#1370); the DHCPv6 client
sends a Confirm after a rapid-commit Reply (#1371). 151 FAIL rows in three
cells are `device or resource busy` on the parent interface, each cluster
starting after a shape change on that parent; one cell is a lab error and
the other two could not be attributed from the evidence (#1372 asks the
error to name the children the plugin knows on the parent). The remaining
FAIL and BLOCKED rows are lab errors with issues on the lab repository: a
relay VM without `sysctl`, OpenWrt's `ping` without root, Pi-hole's image
pull and restart limit, an ISC failover judge that requires the renewal to
reach the granting partner, and one dnsmasq shape whose network recreate
failed.

### CI

- The four integration lanes share one preflight (runner image and tool
  check, engine drift check, orphan cleanup) and one suite runner. The
  coverage lane now checks the runner image too, and the failure suite
  runs once the job reaches the suite step (#733).
- Each coverage floor file names the Go toolchain its floors were measured
  on, the ratchet asks for a re-baseline when a run's toolchain differs,
  and the floors are re-measured on Go 1.27.2 (#1301).
- Every Go pin in the workflows and the runner image is 1.27.2, and the
  staticcheck job builds staticcheck against `golang.org/x/tools` v0.51.0,
  which reads Go 1.27.2's export data (#1291).
- The recorded engine request fixtures are re-recorded on Docker 29.9.0,
  which asks the plugin whether a network needs a gateway address before
  `CreateNetwork` (#1298).
- The README and the testing guide describe the real-server lab, which runs
  each release against Kea, ISC dhcpd and dnsmasq, and record the v2.5.0
  run (#1295).
- The client-id integration test looks for the override in the lease's
  client-id field only, where it also matched the container name in the
  hostname field (#1272).
- A unit test pins that a DHCPv4 NAK on a dual-stack endpoint keeps the
  delegated IPv6 prefix route and a DHCPv6 NAK removes only that route
  (#1283).
- The two open code-scanning alerts are closed: the staticcheck step builds
  the pinned binary from its shim module instead of an unversioned
  `go install`, and the runtime image pins `zlib` 1.3.2-r1 beside the
  moved OpenSSL pins (#1353).
- Dependency bumps: `github.com/docker/go-connections` 0.8.2,
  `github.com/moby/moby/client` 0.6.2, `golang.org/x/sys` 0.49.0; the CI
  runner image's `debian:trixie-slim` digest; `actions/upload-artifact`
  7.0.2 and `github/codeql-action` 4.38.3 (#1334, #1335, #1336).

## v2.5.0

A network can ask the DHCPv6 server for a delegated prefix (`ipv6_pd`),
the client logs DHCPv6 vendor option 17, and the plugin talks to the
engine through the moby client in place of the frozen `docker/docker`
module. The rest is fixes to lease release, the child link before it
moves into the container, dual-stack DNS, and the option values
`docker network create` accepts.

### Upgrade notes

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0. The manifest is the same as v2.4.0's,
so `docker plugin upgrade` from v2.4.0 asks for nothing new.

| field | v2.4.0 | v2.5.0 | prompted |
| --- | --- | --- | --- |
| `linux.capabilities` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | no change |
| `network.type` | `host` | `host` | no change |
| `ipchost` | `false` | `false` | no change |
| `pidhost` | `true` | `true` | no change |
| `mounts` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | no change |
| `propagatedmount` | `(absent)` | `(absent)` | no change |
| `linux.devices` | `(absent)` | `(absent)` | no change |
| `linux.allowalldevices` | `false` | `false` | no change |
| `env` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `DHCPV6_ABSENCE_MEMORY`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `DHCPV6_ABSENCE_MEMORY`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | no change |

| What changed | What it does to you |
| --- | --- |
| `api_version` on `/Plugin.Health` reports the API version the plugin negotiated with the engine, up to 1.56 on Docker 29.x where it read 1.51 (#178) | A dashboard or alert that compares it with `1.51` needs updating |
| The plugin's User-Agent toward the engine is `moby-client/<version> <os>/<arch>` (#178) | A socket proxy that allows requests by user agent must allow it |
| `docker network create` refuses five option values that failed every container: a `gateway` that is not a bare unicast IPv4 address (loopback and broadcast are refused too), a `vendor_class` over 255 octets, a `client_id` over 254, a negative `lease_timeout`, and an `mtu` below 1280 with IPv6 on (#1240) | A create command with one of them now fails and names the option. Networks created earlier keep loading |
| The per-endpoint `ip` driver option matches its key in any letter case, and an empty value counts as not set (#1245) | A container connected with `--driver-opt IP=<address>` or Compose `IP:` gets that address where it got a DHCP lease before. Two spellings with different values are refused |
| A macvlan or ipvlan child, and the container end of a bridge-mode veth, has IPv6 switched off until it moves into the container, on a network without IPv6 (#1247) | The host no longer takes a SLAAC address and a default route through a link that is about to leave it |
| With `propagate_dns` on a dual-stack network, `/etc/resolv.conf` carries both families' resolvers and search domains, IPv4 first (#1250) | The file no longer holds only the family that wrote last |
| `release_lease=on_remove` releases ipvlan leases and the leases of containers adopted after a plugin restart, and the start-up drop of a network removed while the plugin was down releases them too (#1249, #1251) | Leases that stayed held on the DHCP server until they expired are now handed back. The drop also removes the network's VLAN sub-interface or plugin-made bridge |
| An attach that Docker refuses after the plugin's Join counts in the new `join_aborted_link_withdrawn` and no longer in `join_start_failures` (#1236) | `healthy` no longer turns false for it |

### New

- `ipv6_pd=<length>` asks the DHCPv6 server for a delegated prefix of that
  length (IA_PD, RFC 8415) beside the address. The plugin installs one
  `unreachable <prefix> proto dhcp` route per delegated prefix in the
  container, so router software there can route longer prefixes out of it;
  the prefix is never put on the link or handed to Docker. A lost or
  refused lease and a disconnect withdraw the route; a plugin restart keeps
  it. The option is refused at create with `ipv6_mode=off` or `slaac`, on
  ipvlan, and outside 1 to 128. `/Plugin.Health` shows `delegated_prefixes`
  and `prefix_overlap` per endpoint and counts `ipv6_prefix_routes_installed`,
  `ipv6_prefix_routes_withdrawn` and `ipv6_prefix_overlaps`. A DHCPv6
  Release built from the lease record names the delegated prefixes and the
  `ipv6_temporary` address beside the stable one (#214).
- The "DHCP options received" log line carries DHCPv6 option 17
  (vendor-specific information) as `vendor_17`, one `enterprise:hex` entry
  per instance, as `vendor_43` and `vendor_125` do for DHCPv4. A value of
  these three over 256 bytes is logged as its first 256 bytes and its
  length (#1203).
- Compaction of the lease record file `lease-records.jsonl` also drops a
  live record's superseded renewal lines, so a container that renews for
  weeks no longer grows the file by one line per renewal (#1192).
- The plugin and its test suite talk to the engine through
  `moby/moby/client` and `moby/moby/api`, and `docker/docker` is no longer
  a dependency, so the advisories accepted for it are gone. Supported
  engines are unchanged, Docker Engine 20.10 and later; `api_version` and
  the User-Agent change as in the table above (#178).
- The driver reference has a Versioning section that says what the
  release number covers (driver options, per-mode behaviour, plugin
  settings, `STATE_DIR` files, `/Plugin.Health` fields, image tags, the
  minimum engine) and which change moves which part of it, binding from
  v2.5.0 (#674).

### Fixed

- With `propagate_mtu=true`, a container link whose MTU a DHCP server or
  router had lowered kept the lowered value after the server stopped
  sending one, and every renewal logged an application that changed
  nothing. The plugin compared the supplied MTU with a copy of the link it
  read when the container started, which its own change never updated. It
  now reads the link's MTU from the kernel, so a withdrawn value puts back
  the MTU the link had before the plugin first changed it (#1238).
- With `release_lease=on_remove`, the deferred release no longer hands
  back an address a running container holds. Each held address is checked
  again just before its release goes out, not once per pass; a container
  that restarted onto a held record keeps it out of the release; and a
  network removal running beside the periodic pass releases each address
  once, not twice (#1237).
- An IPv6 route a router advertises (RFC 4191 Route Information) is now
  added again at the next advertisement when adding it failed, and removed
  again when removing it failed; before, one failed write left the
  container wrong until it restarted. A route Join installed, or one on
  the container's link when the plugin restarted, is now removed when the
  router stops advertising it. Host routes Join copied into the container
  stay, and nothing is removed before a router has been heard (#1239).
- `docker network create` now refuses, naming the option, five values that
  were accepted and then failed every container: a `gateway` that is not a
  bare unicast IPv4 address (`192.168.0.1/24`, `fe80::1`, `0.0.0.0`), a
  `vendor_class` over 255 octets, a `client_id` over 254, a negative
  `lease_timeout`, and an `mtu` below 1280 with IPv6 on (`ipv6_mode=dhcp`,
  `slaac`, `auto` or `ipv6=true`). Networks created earlier keep loading
  as before (#1240).
- `release_lease=on_remove` now hands the lease back when an ipvlan
  container is removed, and when a container the plugin adopted after a
  restart is removed, a macvlan `passthru` one or one whose inspect failed
  among them. Before, these leases stayed held on the DHCP server until
  they expired, and every ipvlan container recreate took a new one (#1249).
- A network removed while the plugin was down no longer leaves its VLAN
  sub-interface, its plugin-made bridge or its `release_lease=on_remove`
  leases behind; the plugin cleans them up when it next starts, and keeps
  a link another network still uses (#1251).
- `docker run --ip <address>` no longer stays refused with "held by another
  endpoint" after a container on an IPAM network was removed while the
  plugin was disabled or down. At start-up the plugin gives such a record
  up once Docker runs no container with its MAC, and the `--ip` request
  reaches the DHCP server at once. The server may still refuse the address
  while the old lease is live there: with `release_lease=on_remove` the
  plugin hands that lease back about a minute after start-up, under the
  default the server keeps it until it expires. A reservation whose lease
  record cannot be written now fails before any address is requested, so
  no lease is left without a record (#1246).
- With `propagate_dns` on a dual-stack network, the container's
  `/etc/resolv.conf` now keeps both the IPv4 and the IPv6 resolvers and
  search domains. Before, each DHCPv4 or IPv6 update overwrote the file
  with its own family only, which on musl images could leave the container
  with no working resolver until the next DHCPv4 renewal (#1250).
- On a dual-stack network with a `dhcp_servers` allow-list,
  `dhcp_server_policy_timeouts` no longer stays at zero while the IPv4
  client times out: starting the IPv6 client cleared the IPv4 client's
  restriction flag, so those timeouts counted in `dhcp_timeouts` only.
  IPv6 timeouts still never count there (#1241).
- A macvlan or ipvlan child, and the container end of a bridge-mode veth
  pair, no longer take a router advertisement in the host namespace
  between `CreateEndpoint` and the move into the container. With IPv6
  forwarding off and `accept_ra=1` the host got a SLAAC address and a
  default route through a link about to leave. The same holds for the
  IPAM reservation link and the `validate_dhcp` probe link. IPv6 is
  switched off on the link before it comes up; networks with IPv6 enabled
  are unchanged, since their DHCPv6 exchange runs on that link (#1247).
- A container on two ipvlan networks whose links share a MAC, such as two
  networks on one parent or one on the parent and one on its `vlan=N`
  sub-interface, now runs each network's DHCP client on that network's
  link. Before, the second network's client could run on the first
  network's link, so its renewals left on the wrong segment and its
  address, routes and MTU landed on the wrong interface. The same holds
  for a macvlan `passthru` link, which also wears its parent's MAC (#1243).
- A per-endpoint `ip` driver option written in another letter case, such
  as `docker network connect --driver-opt IP=<address>` or `IP:` under
  Compose `driver_opts:`, was ignored and the container got an address
  from DHCP with no message. The key now matches in any case, and two
  spellings with different values are refused. An empty `ip` value, as
  Compose sends for `ip: "${IP}"` with `IP` unset, counts as not set and
  the container gets a DHCP lease instead of failing to start (#1245).
- A container whose attach Docker refuses after the plugin's `Join`, such
  as a second network in a subnet the container already routes, no longer
  counts as `join_start_failures` and no longer turns `healthy` false.
  Docker moves the container's link back out of the sandbox, and the
  plugin counts that attach in the new `join_aborted_link_withdrawn`,
  which does not affect `healthy` (#1236).
- A restarting container whose endpoint creation fails once, for example
  on a DHCP timeout, keeps its MAC address and IP address on the retry.
  Before, the failed attempt used up the record of the old ones, so the
  retry got new ones (#657).
- When an endpoint creation fails and removing the link it made also
  fails, the plugin logs a warning naming the link and `ip link del`:
  the bridge-mode veth, the macvlan or ipvlan child, and the macvlan link
  of a reservation. Before, the link stayed on the host with no trace in
  the log (#657).
- A bridge-mode `docker network create` that failed after the plugin had
  put the parent NIC back into its own bridge no longer leaves the NIC a
  port of that bridge. The plugin releases it again, unless another call
  has relied on the port in the meantime. A bridge whose lookup failed
  right after the plugin added it no longer stays behind and refuses the
  next create (#1242).
- `host_ifname` needs Linux 6.2 or later, and now says so. On an older
  kernel, such as Debian 12 or Unraid 6.12 (both 6.1), the kernel refuses
  to rename the up host-side link with `EBUSY`, every link keeps its
  generated name and `host_ifname_failures` rises; the reference names the
  minimum and the plugin log names the reason. The `conflict_check` row no
  longer says `validate_dhcp`'s probe address is released at once: its
  lease is left to expire (#1248).
- The reference matches the code on six points: on ipvlan no
  per-container reservation survives a restart without `client_id`
  (use `--ip` or macvlan); DHCPv6 Reconfigure is counted in
  `reconfigures_accepted` and `reconfigures_refused`; `ipv6_pd` sends no
  IA_PD on the `ipv6_mode=auto` SLAAC fallback; `dhcp_timeouts` counts a
  running client's lost lease only; `client_stop_failures` no longer
  says that nothing sends a DHCPRELEASE (`release_lease` does); and `tombstone_write_failures` counts write failures,
  not read failures (#1252).
- The plugin pins dhcp-golib v1.4.4, which carries three fixes. A DHCPv4
  client that the server keeps refusing (a DHCPNAK, a lease of zero
  seconds, a renewal that runs out) no longer sends a new DHCPDISCOVER at
  the server's reply rate: from the second restart in a row it waits 4 s,
  8 s, up to 64 s. A DHCPv6 lease whose T1 and T2 are infinite arms no
  renewal, and one whose T1 and T2 are zero is timed from the addresses
  still preferred, so a deprecated address beside a live one no longer
  leaves the lease with no timer and loses the address at the valid
  lifetime. A DHCPv6 Release now reaches the server after the link was
  deleted and recreated under the same name, where it failed with
  `bind: no such device`
  ([dhcp-golib#77](https://github.com/claymore666/dhcp-golib/issues/77),
  [dhcp-golib#78](https://github.com/claymore666/dhcp-golib/issues/78),
  [dhcp-golib#74](https://github.com/claymore666/dhcp-golib/issues/74)).
- With `ipv6_iid=stable-privacy`, a container no longer keeps the IPv6
  address the kernel derives from its MAC. A router advertisement that
  reached the container link before the plugin turned off address
  autoconfiguration on it let the kernel form that address, and turning
  autoconfiguration off afterwards does not remove it, so the container
  carried it for its full valid lifetime beside the stable one. The plugin
  now removes it right after that write, in either form the kernel uses
  (on ipvlan the identifier carries the link's device id instead of
  `ff:fe`); a removal that fails counts in
  `router_advert_guard_failures` (#1268).

### CI

- The release workflow's production-shape gate waits up to 3900 s for the
  tagged commit's engine-matrix run, where 1800 s timed out on the
  v2.4.0-rc1 tag behind the same commit's `main` run (#1205).
- The release workflow's arm64 install proofs no longer wait on the amd64
  build, and the release runbook describes the workflow as it runs (#799).
- The four integration lanes share one plugin install, one teardown and
  one runner-image check (#746).
- A push run skips its suites as a duplicate only when an earlier run of
  the same tree ran its suites and they passed, and the run-verdict tier
  is cut back to the coverage-run check (#747).
- A capability-matrix workflow installs the plugin once with every
  capability and once without each, and compares the results with the
  table the reference now carries under the privileges section (#690).
- A removed or renamed metric, `/Plugin.Health` key or audit-log kind
  fails CI unless the unreleased release notes name it (#856).
- A pseudo-version pin of `dhcp-golib` may reach `dev` only from the
  library's `dev` or `main`, and never reaches `main` or a tag (#1228).
- Gate scripts share one library for the files they judge, their refusal
  and their locale (#744); four gate pairs are merged (#745); every gate
  states when it can be removed, and a quarterly job lists them (#749);
  the release-job independence gate counts any job that uploads image
  bytes as a publisher (#798); a Go doc comment that opens with another
  test's name fails the lane (#861).
- A daily job compares the runner pool's facts file with the registered
  runners (#886).
- The issue labeller keeps its rule pass only, the starter-task workflow
  is a release-runbook step now, and `GOVERNANCE.md` freezes the process
  tier until there is a second maintainer or a first outside contributor
  (#748).
- The DHCPv4 Kea test fixture runs under the packaged AppArmor profile
  and names the denial when Kea does not start (#680).
- The `resolv.conf` tear test classifies a read cut at an older, shorter
  length and logs any torn read it sees (#1215).
- A rerun after a cancelled matrix cell replaces the earlier attempt's
  artifact, and the capability cell's package install times out after six
  minutes (#1266).
- Integration tests drive the `gateway`, `force_create` and
  `ignore_conflicts` options, none of which had one (#1255).
- Unit tests drive the IPv4 and IPv6 clients of one endpoint manager
  through set-up, events, the shared `resolv.conf` merge and teardown, and
  a v6 set-up that fails after the v4 client ran (#1279).

## v2.4.0

The client reads and sends more DHCP options: Rapid Commit on both address
families, User Class, FORCERENEW, the Microsoft classless routes, the
vendor-specific options and the router's PREF64 prefix. IPv6 gains
temporary addresses and RFC 7217 stable SLAAC identifiers, and a network
with no DHCPv6 server is remembered for ten minutes. The rest is fixes to
the attach path, the lease record and the IPv6 route install on engines
below 28.

### Upgrade notes

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0. This release changes the manifest's
`env` list only, by one setting, and the daemon does not prompt on it.

| field | v2.3.1 | v2.4.0 | prompted |
| --- | --- | --- | --- |
| `linux.capabilities` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | no change |
| `network.type` | `host` | `host` | no change |
| `ipchost` | `false` | `false` | no change |
| `pidhost` | `true` | `true` | no change |
| `mounts` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | no change |
| `propagatedmount` | `(absent)` | `(absent)` | no change |
| `linux.devices` | `(absent)` | `(absent)` | no change |
| `linux.allowalldevices` | `false` | `false` | no change |
| `env` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `DHCPV6_ABSENCE_MEMORY`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | no: a setting is not a privilege |

| What changed | What it does to you |
| --- | --- |
| On a network with IPv6 on, every interface that appears in the container afterwards starts with `accept_ra=0` and `autoconf=0`, where Docker Engine 28 or later creates the sandbox before Join and the daemon's sandbox mounts reach the plugin (`sandbox_netns_propagation` 1) (#1145, PR #1146) | The kernel's own Router Advertisement processing no longer races the engine's IPv6 gateway install at Join. A per-interface `--sysctl` on another link wins on that link. On Docker Engine 26 and 27 the sandbox does not exist at Join yet, so nothing is written, counted or warned and the race stays open there; on engine 28 or later a failed write is counted in `router_advert_guard_failures` and warned with `step=sandbox_default` ([`reference.md`](docs/reference.md)) |
| An `ipv6_mode=auto` network remembers a silent DHCPv6 server for `DHCPV6_ABSENCE_MEMORY`, ten minutes by default (#1038, PR #1160) | A second endpoint within the window forms its address from the advertised prefix without soliciting. `0` turns the memory off; a granted DHCPv6 address, removing the network or a plugin restart clears it |
| Every DHCPv4 DISCOVER and REQUEST carries option 145 (#1119, PR #1164) | A server that sends FORCERENEW can now renew a lease with an authenticated message; any other FORCERENEW is refused and counted |
| A server that sends option 249 and no option 121 gets its routes installed (#1030, PR #1164) | The container has routes it did not have before, the default route among them |
| The lease record file is compacted on the sweep (#1182, PR #1194) | A container pinned to a MAC that comes back after its lease ran out no longer names its old address in its request |
| A network on an existing bridge logs the host firewall verdict at create, and again when its first lease attempt runs out of time (#1116, PR #1136) | At create a `warning` line names the bridge and the documented `FORWARD` rule when the host would drop the DHCP frames; at the deadline the verdict is appended to the failed request's error line. Nothing is refused |

### New

- `ipv6_iid=stable-privacy` forms a SLAAC address's interface identifier per
  RFC 7217 from a secret kept in `STATE_DIR`, so the address does not show the
  MAC and survives a restart; `eui64` stays the default. Losing the secret
  file changes every such address at its next formation (#1032, PR #1200).
- The NAT64 prefix a router advertises (PREF64, RFC 8781) is logged as
  `nat64` on each lease event that carries it and shown per endpoint as
  `nat64_prefixes` on `/Plugin.Health`; nothing is installed in the
  container (#1028, PR #1162).
- The "DHCP options received" log line carries the DHCPv4 vendor-specific
  options, hex-encoded and never interpreted: option 43 as `vendor_43` and
  option 125 as `vendor_125`, one `enterprise:hex` entry per enterprise
  (#1034, PR #1164).
- The DHCPv4 client tells the server on every DISCOVER and REQUEST that it can
  authenticate a FORCERENEW (option 145). An authenticated FORCERENEW renews
  the lease and any other is refused. Each endpoint's FORCERENEW and DHCPv6
  Reconfigure counts are logged when they move and served as six health
  counters, `forcerenews_renewed`, `forcerenews_already_renewing`,
  `forcerenews_refused`, `forcerenews_ack_refused`, `reconfigures_accepted` and
  `reconfigures_refused`, none of them `healthy`-affecting (#1119, PRs #1164, #1171).
- On a DHCPv6 network the "DHCP options received" log line carries the
  server's timezone options, 41 as `posix_tz` and 42 as `tzdb_tz`, and its
  NTP servers, option 56, as `ntp`: every instance in the order it arrived,
  an address as text or a server name as the name. One malformed instance
  leaves `ntp` out and logs a warning once per server and offer (#1033,
  #859, PR #1201).
- A DHCP server that sends the Microsoft classless static routes, option
  249, and no option 121 now gets its routes installed in the container,
  and the default route among them replaces option 3's router as 121's
  does. When both options arrive 121 wins (#1030, PRs #1159, #1164).

- `user_class=` sends the DHCPv4 User Class option 77 (RFC 3004) with the
  given value in every DISCOVER and REQUEST, for servers that give each
  class its own policy (#1120, PR #1139).
- `rapid_commit=true` puts option 80 (RFC 4039) in every DHCPv4 DISCOVER and
  option 14 (RFC 8415) in every DHCPv6 Solicit. A server that supports it
  answers with the ACK or the Reply and the lease takes two messages; one
  that does not answers OFFER or Advertise and the exchange continues
  unchanged (#1031, PR #1143; #926, PR #1151).
- `ipv6_temporary=true` asks the DHCPv6 server for a temporary address (an
  IA_TA) in every Solicit and Request, beside the stable one. Docker is
  told only the stable address; the temporary one is on `/Plugin.Health` as
  `ipv6_temporary_address` (#927, PR #1153).
- `DHCPV6_ABSENCE_MEMORY` (default `10m`) sets how long an `ipv6_mode=auto`
  network remembers that its DHCPv6 server stayed silent, and
  `dhcpv6_absence_remembered` counts the endpoints that skipped the wait
  (#1038, PR #1160).
- The plugin pins `dhcp-golib` v1.2.0, v1.3.0 and v1.4.0, which carry the
  library half of the options above (#1137, PR #1138; #1157, PR #1159;
  #1177, PR #1178).

### Fixed

- Two `docker network create` commands started at the same moment on one
  parent or one bridge no longer both succeed where the second would have
  been refused had the first finished. The plugin now counts a network
  whose creation is still running, or whose record it has saved and Docker
  does not list yet, as a sibling, with the same refusal message (#1187, PR #1199).
- On an engine below 28.0 a container with IPv6 no longer fails to start
  now and then with "failed to set IPv6 gateway" and a link-local
  gateway route that "could not be found". On those engines the plugin
  installs the IPv6 default route and the advertised routes via a
  link-local next hop itself, when the first lease or advertisement
  arrives, instead of handing them to the engine in Join (#1149, PR #1161).
- The lease record of a removed network no longer stays held for the
  life of the plugin, re-read every 15 seconds. Once its restart window
  has run out and Docker answers that the network no longer exists, the
  record is closed and nothing is sent; one line at `info` names the
  network and how many records were closed (#1158, PR #1163).
- A network removed while the plugin was not running (a stopped or
  removed plugin, then `docker network rm`) no longer keeps its subnet
  refused for later `docker network create` calls with "network <id>
  already holds pool <subnet>". At start, a saved network that Docker
  answers is gone has its saved file, pool binding and held records
  removed; a slow or unreachable daemon leaves everything as it is. One
  line at `info` names each network, and `stale_networks_dropped` on
  `/Plugin.Health` counts them (#1174, PR #1175).
- A container whose network setup fails, or that is created and removed
  without ever starting, no longer leaves a pending hint behind for the
  life of the plugin. `pending_hints` on `/Plugin.Health` returns to zero
  after either (#1183, PR #1190).
- The log-once set behind the plugin's read-only Docker API log no longer
  grows with every inspected container. Container and network ids in a
  request path count as one call shape; the debug log still writes one
  line per distinct path (#1184, PR #1190).
- The lease record file `lease-records.jsonl` in `STATE_DIR` no longer
  grows by about 5 KB per container lifecycle for the life of the host.
  The plugin compacts it on its sweep once it reaches 256 KiB and twice
  its size after the last compaction, dropping closed records and held
  records whose restart window has run out and whose server lease has
  expired. The cost: a container pinned to a MAC that comes back after
  its lease ran out no longer names its old address in its request
  (DHCP option 50), so it keeps that address only if the server keeps
  it for that client on its own (#1182, PR #1194).
- With `propagate_dns`, a container's `/etc/resolv.conf` is no longer
  emptied for a moment on every renewal. The plugin now leaves the file
  alone when the DHCP-supplied resolvers have not changed, which is
  almost every renewal, and otherwise overwrites it in place without
  truncating it first, so a lookup running at that instant no longer
  finds an empty file and falls back to 127.0.0.1 (#1188, PR #1198).
- On a host where the daemon's sandbox mounts do reach the plugin, an
  attach that polled the sandbox key in the moment between Docker
  creating the empty key file and mounting the namespace over it no
  longer ends the key route and no longer counts
  `sandbox_key_not_a_namespace`. The plugin waits up to two poll
  intervals for the file to become the namespace. A host where it stays an
  empty file still falls back to the container PID route, after that
  short wait. Writing the IPv6 sandbox defaults at Join waits the same
  way and no longer counts a failure for a placeholder that becomes the
  namespace in time (#1185, PR #1197).
- With `audit_log=true` the `container` field of the audit log `leases.jsonl` no
  longer stays empty, or shows Docker's `ep-` placeholder, for the rest of
  an endpoint's life when the first lookup ran before the container
  existed or while the daemon was slow. A lookup that finds no container
  yet, only the placeholder, or fails is repeated on the next entry, and
  the real container ID is looked up once (#1189, PR #1195).
- After a Docker restart or at boot, the plugin opens its socket within the
  time the daemon allows, also on a slow host. Docker enables the plugin
  before it answers its own API and disables a plugin whose socket is
  still missing after about 10 seconds. When the plugin cannot reach the
  daemon at startup, recovery and the second engine check now run after
  the socket opens, where before the plugin waited about 7 seconds on the
  daemon first (#1176, PR #1179).
- The reference no longer says the IPv6 defaults write in `Join` takes on
  every Docker Engine 28+ host: it takes only where the daemon's sandbox
  mounts reach the plugin (`sandbox_netns_propagation` 1), and is otherwise
  skipped, counted and warned (#1165, PR #1166).
- A container that is still starting when the attach budget runs out is
  no longer counted as one that went away. On engines 26 and 27 the
  sandbox key does not exist until after the plugin's Join returns, so a
  slow start looked like a vanished container, logged at Info, with no
  renewal client and `healthy` still true. The plugin now asks the
  daemon before counting a vanish: only "no such container", exited or
  dead counts; a running container, an error or no answer is a start
  failure (`join_start_failures`) (#1186, PR #1196).
- A macvlan `passthru` network changed its parent's MAC: a passthru child
  shares the parent's MAC, so the random MAC the plugin pinned onto the child
  landed on the parent. The pin now takes the parent's MAC for passthru
  (#1147, PR #1150).
- The docs say what the plugin never asks for: IPv6-Only Preferred
  (option 108) is never requested, and a guard keeps it so (#1027,
  PR #1152). The docs call the project the successor of
  `devplayer0/docker-net-dhcp`, and not a fork, in the README, the release
  notes preamble, the governance document, the badge answers and the Docker
  Hub text (PRs #1131, #1133). The systemd-networkd bridge recipe
  says what happens on a cloud image, where cloud-init's own `.network`
  file for the NIC wins (PR #1122).

### CI

- The SLAAC absence-memory integration test no longer fails now and then on
  a slow runner. Its timing check derives its floor from the 6 s fallback
  window less the measured spread of the two attaches, instead of assuming
  the worst case of the Solicit delay; the Solicit count and the counters
  stay the proof that the second endpoint did not solicit (#1172, PR #1181).
- The integration lane's lease-file reader no longer calls a lease released
  because the DHCP server was in the middle of rewriting its lease file. An
  empty file is read again for up to half a second before the address
  counts as released; a line that is really gone is still reported within
  about 40 ms (#1173, PR #1191).
- The integration suite's test binary on the arm64 lane no longer reads the
  Docker daemon's whole log into memory, which killed it twice with the
  log at over 840 MB. It now reads the log in small pieces, prints its own
  memory use as `integration memory:` at exit, and the arm64 lane fails the
  suite when that use passes 256 MB. The runner image also cuts the daemon
  log to its last megabyte once it passes 160 MB (#1180, PR #1193).
- The integration cleanup step also drops the plugin's state records of
  networks the engine no longer has, so a killed run cannot refuse the
  next run's IPAM networks (#1165, PR #1166; the plugin-side fix is #1174, PR #1175).
- The bridge-mode firewall test no longer fails on a host where
  `br_netfilter` is not loaded; the hosted lane loads it and reads
  `bridge-nf-call-iptables` back (#1148, PR #1150).
- The DHCPv4 and DHCPv6 four-message integration tests assert the exchange's
  property and no longer fail on a repeated DISCOVER (#1154, PRs #1155,
  #1156).
- The integration harness bounds every plugin log read and takes its marks
  from `Stat` (#1168, PR #1169), and confirms an absent lease line before it
  calls a lease released (#1167, PR #1170).
- The engine-matrix option loop reads the option catalogue from its own
  descriptor and counts what ran; before, it stopped after `macvlan_mode`
  and 29 of 37 catalogue entries were never driven (#1141, PR #1142).
- The coverage lane had no floor per function for `pkg/plugin`; it now
  reports one, as a table in the summary and as an artifact (#1117,
  PR #1134).

### Deferred

- DHCPv6 prefix delegation (IA_PD), designed first (#214): moved to v2.5.0.
  Only its Kea DHCPv6 test fixture, the DHCPv6 server of the integration
  lane, is in this release (PR #1144).
- The plugin's logging of DHCPv6 option 17 (vendor-specific information), the
  v6 half of #1034: left the v2.4.0 milestone for v2.5.0 (#1203). The library
  half is in the v1.4.0 pin (#1177) and the DHCPv4 half, options 43 and 125,
  is in this release (PR #1164).

## v2.3.1

A container with IPv6 starts when a host route and an advertised route
name the same destination, an endpoint with no IPv6 address no longer
crashes the plugin in Join, and a network created with `ipv6_mode` alone
gets its IPv6 default route. In IPAM mode a container with a fixed MAC
takes back its own kept identity, and with `require_mac=true` no
container takes another's. The docs gain an architecture page with a
diagram, and a picture of the real-server lab.

### Upgrade notes

Required on every host before `docker plugin install`, unchanged since v1.5.0:

```bash
sudo mkdir -p /var/lib/net-dhcp
```

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0, so the manifest-delta table in the v2.0.0
section below is still the list the daemon shows you.

| What changed | What it does to you |
| --- | --- |
| A container whose lease names no gateway, on a network without `-o gateway=`, gets the default gateway of the bridge or parent NIC | IPv4. Before this release such a container had no default route: the fallback was in the code but never ran, because the route library reports a default route as `0.0.0.0/0`, never as an empty destination. The lease's router option and the `gateway` option still win (#1125). |
| Join returns each destination once | A host route, an option 121 route and an advertised route to one destination gave the engine the same route twice, and the container failed to start with `file exists`. The first route to a destination is kept, in the order host table, option 121, router advertisement (#1125). |
| An endpoint with no IPv6 address gets no IPv6 host routes | The engine turns IPv6 off on such a link, so any IPv6 route failed the start. Before this release the plugin crashed in Join instead (#1125). |
| `-o ipv6_mode=<mode>` without `-o ipv6=true` gets the advertised IPv6 default route and prefixes at start | The last place that read the raw `ipv6` flag now reads the mode too, so both spellings answer the same (#1125). |
| `dhcp_routes_applied` counts a route that was then dropped as a duplicate | The counter counts the option 121 and advertised routes as offered, before Join removes duplicates. The reference row says so (#1125). |
| In IPAM mode a kept identity leased under the requesting MAC goes to that request | A container started with `--mac-address` inside the one-minute window after its stop takes back its own client id and address, however many other identities are kept. It is not counted in `ipam_rebind_ambiguous` (#1118). |
| On a `require_mac=true` IPAM network a container claims only the identity kept under its own MAC and client id | Any other container gets a fresh identity and address. A container with a Docker-generated MAC on a plain network is unchanged: a single kept identity goes to the next request, two or more are ambiguous (#1118). |

### New

- [`docs/architecture.md`](docs/architecture.md) draws the plugin's parts and
  what passes between them, and [`docs/testing.md`](docs/testing.md) gains
  a "Real-server lab" section with a picture of the lab and its v0.1.0
  result over three DHCP servers, two Docker hosts and five network shapes
  ([docker-net-dhcp-lab](https://github.com/claymore666/docker-net-dhcp-lab))
  (#1126).
- The plugin image builds on `alpine:3.24.2` and the current
  `golang:1.27.1-alpine` digest (PR #1123). The CodeQL actions move to v4
  (PR #1124).

### Fixed

- Join collected routes from the host table, from DHCP option 121 and from
  the router advertisement, and each source removed duplicates only within
  itself. A route to the same destination from two sources reached the
  engine twice and the container did not start. Join now keeps the first
  route to each destination, compared as a masked prefix, after every
  source has added its routes (#1125).
- With IPv6 enabled and no IPv6 address on the endpoint, a stateless
  segment or `ipv6_mode=dhcp` with no offer, the host route copy read the
  missing address and the plugin crashed in Join. Join now copies no IPv6
  host route in that case, because the engine rejects every IPv6 route on
  such a link (#1125, measured in #821).
- A network created with `ipv6_mode` and without `ipv6=true` started its
  containers without the advertised IPv6 default route. Join checked the
  raw `ipv6` flag, the one place left that did not read the mode (#1125,
  #817).
- The IPv4 fallback to the host's default gateway tested for a route with
  an empty destination, a shape the route library never returns, so it
  never ran. It now recognises `0.0.0.0/0`; a host `::/0` is still never
  copied (#1125).
- In IPAM mode the one-minute hand-over of a stopped container's identity
  ignored the requesting MAC, so a container with a fixed MAC could take a
  neighbour's kept identity, or lose its own to a neighbour, and with two
  kept identities a pinned container was counted ambiguous. The MAC now
  decides where it can; on a `require_mac=true` network it always does.
  The IPv6 half follows the chosen IPv4 record, and a kept identity a
  running endpoint still holds is still not offered (#1118, #1047).
- [`docs/reference.md`](docs/reference.md): the `gateway` row says the
  bridge or parent NIC's default route supplies the gateway when neither
  the option nor the lease names one, and the `dhcp_routes_applied` row
  says a duplicate is counted; the IPAM restart-stability rule gains its
  two MAC exceptions (#1125, #1118). [`docs/internals.md`](docs/internals.md)
  no longer says the bridge is never a managed one, which #903 made
  untrue in v2.3.0 (#1126).

## v2.3.0

New network options take over host plumbing an operator did by hand: a
tagged VLAN off the parent, a bridge the plugin makes from a spare NIC,
the macvlan and ipvlan kernel modes, the link MTU, a required MAC, and a
link-local address while no DHCP server answers. A network that names
this plugin as its IPAM driver now takes IPv6, and `register_dns` sends
the container name over DHCPv6 so the server registers the AAAA record.

### Upgrade notes

Required on every host before `docker plugin install`, unchanged since v1.5.0:

```bash
sudo mkdir -p /var/lib/net-dhcp
```

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0, so the manifest-delta table in the v2.0.0
section below is still the list the daemon shows you.

| What changed | What it does to you |
| --- | --- |
| New network options: `vlan`, `macvlan_mode`, `ipvlan_mode`, `mtu`, `require_mac`, `link_local_fallback`, and `parent` with `force_create` in bridge mode | A network that sets none of them is built as on v2.2.3. Unset, `macvlan_mode` builds `bridge` and `ipvlan_mode` builds `l2`, the modes v2.2.3 built (#902, #903, #904, #905, #1036, #1037). |
| `-o parent=` is accepted in bridge mode | v2.2.3 refused it at `docker network create`. It now names the spare NIC the plugin makes the bridge from (#903). |
| `-o ipv6=true` and `-o ipv6_mode=` are accepted on a network that names this plugin as its IPAM driver | v2.2.3 refused them at `docker network create`. With them the container takes its IPv6 address when its endpoint is created, and `docker inspect` shows it. A network is given these options at create, so an existing IPAM network stays IPv4 only (#960). |
| `--ipv6` on such a network is still refused, with a new message | The message says to drop `--ipv6` and set `-o ipv6=true` or `-o ipv6_mode=<mode>`, because the plugin allocates no IPv6 pool. The refusal of an IPv6 pool names the same two options. A script that matches the old text of either no longer matches (#960). |
| A `docker restart` in the IPAM shape keeps the DHCPv6 identity | DUID, IAID and address come back with the IPv4 address, in the same window, although Docker gives the endpoint a new MAC. Two containers on one network restarted together each come back under a new identity. A SLAAC address follows the new MAC unless `--mac-address` pins it (#960). |
| `register_dns=true` sends the container name over DHCPv6, in the Client FQDN option (option 39, RFC 4704) | The DHCPv6 server registers the AAAA record beside the A record, and its lease table names the container. Without `register_dns` no name goes out on DHCPv6, as on v2.2.3. `ipv6_mode=slaac` registers no AAAA, and the plugin logs that (#1029). |
| An ipvlan network of this plugin is refused on a parent that an ipvlan network in another mode uses | The kernel keeps one ipvlan mode per parent, and a child in another mode switches every child on it. `docker network create` now refuses, naming the other network, for example one of Docker's own `ipvlan` driver in `l3` or `l3s` (#905). |
| The refusal of `mode=ipvlan` with this plugin as IPAM driver gives a new reason | Still refused at `docker network create`. The message now says that Docker sets a MAC on each container's link at start and an ipvlan link refuses every MAC change. `--ipam-driver null` is still the way out (#949, PR #1102). |
| `/Plugin.Health` and `/metrics` gain `link_local_endpoints`, and an endpoint's `lease_state` can read `link_local` | Only on a `link_local_fallback=true` network. A monitor that alerts on an unknown `lease_state` sees a new value (#904). |
| The `/metrics` HELP text of `hostnames_applied_late` changed | It says the late naming path runs only without `register_dns`. The metric's name and what it counts are unchanged (#1029). |
| New log lines | The server's answer to the Client FQDN option (#1029); a vlan sub-interface created, kept or removed (#902); a bridge the plugin made created, kept or removed, and the `force_create=true` firewall result at warning level (#903); a container started on a link-local address (#904); a `require_mac` refusal in the IPAM shape (#1036); a line starting `Refusing stored network options:` for a stored option the plugin does not build (#902, #903, #905). |

### New

- `-o vlan=<id>` puts a macvlan or ipvlan network on the 802.1Q
  sub-interface `<parent>.<id>`. The plugin creates the sub-interface
  when it is missing, marks it, and removes it with the last network on
  it. See [VLAN sub-interfaces](docs/reference.md#vlan-sub-interfaces-vlan)
  (#902).
- `-o parent=<nic>` in bridge mode makes the bridge named by `bridge`
  from a spare NIC that carries no address, and removes it with the last
  network on it. The create is refused where the host firewall is
  expected to drop bridged frames, and `-o force_create=true` creates it
  anyway with a warning. See
  [A bridge the plugin makes](docs/reference.md#a-bridge-the-plugin-makes-parent)
  (#903).
- `-o link_local_fallback=true` starts a container on an IPv4 link-local
  address (RFC 3927) with no gateway when no DHCPv4 lease arrives in
  time, and moves it to a lease when one does. Bridge and macvlan, IPv4
  only. See
  [Link-local fallback](docs/reference.md#link-local-fallback-link_local_fallback)
  (#904).
- `-o macvlan_mode=` takes `bridge`, `vepa`, `private` or `passthru`, and
  `-o ipvlan_mode=` takes `l2`. `l3` and `l3s` are refused, since such a
  child sends no DHCP broadcast. See
  [macvlan and ipvlan sub-modes](docs/reference.md#macvlan-and-ipvlan-sub-modes)
  (#905).
- `-o mtu=<n>` sets the MTU of every container link the network creates.
  When set, DHCP option 26 and the Router Advertisement MTU are not
  applied (#1037).
- `-o require_mac=true` refuses a container started without
  `--mac-address` or Compose `mac_address`, so a reservation keyed on the
  MAC always matches. Bridge and macvlan (#1036).
- A network that names this plugin as its IPAM driver takes IPv6 with
  `-o ipv6=true` or `-o ipv6_mode=<mode>`, with a lease record per
  family and the DHCPv6 identity kept across `docker restart` (#960).
- `register_dns` covers IPv6: the DHCPv6 client sends the Client FQDN
  option with the container's hostname (#1029).
- [`docs/testing.md`](docs/testing.md) says what is tested, where it
  runs, and what each result proves (#1096).
- The first screen of the README says what the plugin does, how to use
  it and why (#1108).
- The CodeQL code-scanning result is a required check on both
  protected branches (#1045).

### Fixed

- The refusal of `mode=ipvlan` with this plugin as IPAM driver said that
  ipvlan children share the parent's MAC. The cause is the MAC Docker
  sets on the link at start, which an ipvlan link refuses (#949).
- The `validate_dhcp` row in [`docs/reference.md`](docs/reference.md)
  said an ipvlan probe shows the parent's MAC at the server. The probe
  sends a random client hardware address in every mode; on ipvlan only
  the frames carry the parent's MAC (#905).
- The integration lanes that run the whole main suite in one process gave
  it 80 minutes, which the grown suite outran on the coverage lane. Each
  lane's limit is now sized on its own measured runs (#1112).

### Deferred

- #949, ipvlan with this plugin as IPAM driver, was planned for this
  release and moved to the backlog. Docker sets the MAC it generates for
  the IPAM driver on the container's link at start, and an ipvlan link
  refuses every MAC change, so the feature waits on a change in Docker's
  engine. ipvlan networks keep `--ipam-driver null`.

## v2.2.3

A container whose first DHCP lease lands before Docker installs its gateway
starts again. On engines that install the gateway after the attach, seen
on the engine matrix's 20.10 and 23 cells, the plugin could add the same
default route first, and `docker run` then failed
with `failed to set gateway while updating gateway: file exists`.

A renew onto another address in the same subnet keeps the new address on a
host with the kernel's default `promote_secondaries=0`. IPv6 is prepared on
the container link's current name after Docker renames it. The persistent
DHCP client binds on a link Docker sets up late, and a router advertisement
after Join installs its on-link prefixes.

### Upgrade notes

Required on every host before `docker plugin install`, unchanged since v1.5.0:

```bash
sudo mkdir -p /var/lib/net-dhcp
```

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0, so the manifest-delta table in the v2.0.0
section below is still the list the daemon shows you.

| What changed | What it does to you |
| --- | --- |
| The first lease leaves a missing default route to the engine | A container attached by Join starts when its first lease arrives before the engine installs the gateway. The plugin adds a missing default route again once it has seen one on the link, or at the next renew. Seen on the engine matrix's 20.10 and 23 cells (#1084). |
| The plugin log line `dhcp renew adding default route` now reads `Adding the default route the lease names` | A log filter on the old text no longer matches. The line is logged on the same event as before (#1084). |
| A first IPv6 lease that has seen no router keeps the default route | Before this release such a lease deleted the route the engine had installed for the Join gateway and counted `ipv6_router_withdrawn`. Only a router advertisement withdraws the route now (#1084). |
| A renew onto another address in the same subnet keeps the new address | On a host with `promote_secondaries=0`, the kernel default, the container ended with no IPv4 address. The plugin now reads the addresses back after the old one is deleted and puts back the new address and the routes the kernel took with it. Hosts with `promote_secondaries=1` and renews into another subnet were not affected (#1081). |
| `last_event` and `last_event_at` in an endpoint entry of `/Plugin.Health` show IPv4 events only | On a dual-stack endpoint an IPv6 event could stand beside the IPv4 lease. A `bound` entry now always names the event that bound it (#1044). |
| `dhcpv6_auto_fallbacks` moves once per endpoint | The counter moved once per client run, so one endpoint on an `ipv6_mode=auto` segment with a silent DHCPv6 server could count more than once. The warning is still logged on every run (#1016). |
| `ipv6_addresses_withdrawn` counts an address the kernel had already expired | The withdrawal met `EADDRNOTAVAIL` and logged a warning with no count and no `withdrawn` row in `leases.jsonl`. It now counts and writes the row (#1016). |
| `skip_routes=true` keeps advertised IPv6 routes out after Join too | Every IPv6 lease or router advertisement after Join put the advertised routes into the container anyway. The route reconcile now honours the option (#1016). |

### New

- The engine matrix derives its option steps from
  [`docs/reference.md`](docs/reference.md) and runs each on every engine
  line, observed outside the plugin, with a control. An option it does not
  drive is listed with the reason. `scripts/check-engine-matrix-options.sh`
  refuses a documented option with no line and a line for an undocumented
  one, and `scripts/check-workflow-tee-pipefail.sh` refuses a workflow
  step that pipes into `tee` without pipefail (#1015).
- Integration tests drive `release_lease` removal and restart paths
  against the DHCP server, the IPv6 main prefix, strict `auto`,
  advertised DNS and routes, expiry and renumbering with a router
  advertisement sender in the harness, and the create-time refusals and
  the DHCPv6 status-code line through Docker. The gate self-test runner
  fails when a self-test changes a tracked file (#1016).
- Go comments state an outside fact or a decision. A block of two or more
  lines names an issue, a pull request or an RFC, and no block runs past
  ten lines. `scripts/check-comment-budget.sh` checks each pull request,
  and a pull request marked `Comments-only: yes` must show that no Go
  token changed. The Go sources were swept to the rule (#1056).
- Workflow gates count a script or a command only where a step runs it. A
  mention in an `echo`, a comment, a step name or an `if:` value no longer
  counts (#883).
- The integration shard partitioner refuses, naming the file and line, a
  test that no shard would run (#866).
- `scripts/check-release-notes-symbols.sh` refuses a working tree that
  differs from the commit it names in its verdict (#888).
- The coverage presence check waits up to 240 minutes for a coverage run
  that is queued or running, and 75 minutes only for a run that never
  appears. A completed run with no jobs fails (#1042).
- The release step that publishes the Docker Hub alias reads its signature
  up to 6 times, 10 seconds apart, before it fails (#1043).
- The audit-log integration test reads the container's name off a `bound`
  or `renew` row, since the name can reach the client after the first
  lease (PR #1058). The arm64 watchdog test feeds its own ticks
  (PR #1061).
- The hosted test job clears the AppArmor restriction on unprivileged
  user namespaces, so the unit tests that run in their own network
  namespace can create links there (PR #1091).
- The DHCP library moves to `dhcp-golib` v1.1.0, whose raw socket keeps
  reading after a link that was down comes up
  ([dhcp-golib#23](https://github.com/claymore666/dhcp-golib/issues/23)).
  The library can now send a DHCPv6 name, and the plugin still sends none
  until #1029 (PR #1092).

### Fixed

- The first IPv4 lease, the first IPv6 lease and a router advertisement
  could each add a default route the engine was about to install, and the
  engine's own add then failed and the container did not start. A manager
  built by Join now leaves a missing default route to the engine, per
  family, until it sees a default route on the link or the next renew. A
  manager rebuilt after a plugin restart had no Join and behaves as before
  (#1084).
- A renew onto another address in the same subnet added the new address
  and deleted the old one. With `promote_secondaries=0` the kernel deletes
  every secondary address in the subnet with the primary, and with no IPv4
  address left it drops the link's routes. The order is kept, and the
  plugin now restores the new address, the default route and the
  option 121 routes when the kernel took them. If that restore fails, the
  old address and its routes go back and the renew reports the error
  (#1081).
- [`docs/reference.md`](docs/reference.md) and
  [`docs/bridge-mode.md`](docs/bridge-mode.md) stated, without a
  measurement, what `--ip` without `--subnet` does on a network that names
  this plugin as its IPAM driver, and what `--ipv6` and `--ip6` do with
  the null IPAM driver. They now state what was measured on engines 26.1.4
  and 29.8.1, that the engine matrix records the `--ip` boundary per
  engine, and that `--ip6` has no effect with the null IPAM driver today
  (#960). Use `ipv6_mode` on every engine (#1015).
- IPv6 preparation built the `disable_ipv6` and router advertisement guard
  paths from the name the container link had when the plugin located it.
  Docker renames the link in the same window, and on a hit IPv6 stayed off
  and `ipv6_link_enable_failures` counted the failure. The paths are now built from
  the name the link has at that instant, resolved from its index, as the
  DHCP client open does since v2.2.2. IPv4 was not affected (#1065).
- An endpoint entry in `/Plugin.Health` could read `bound` with the lease
  times and the server present and `last_event` empty. The entry now
  renders the lease fields and the event from one record, and the live
  client can only demote it to `acquiring` (#1044).
- `dhcpv6_auto_fallbacks` counted client runs, not endpoints. It now moves
  on an endpoint's first fallback, and a recreated endpoint counts again
  (#1016).
- `skip_routes=true` held only at Join for IPv6 routes. It now holds for
  every later lease and advertisement event (#1016).
- An IPv6 address the kernel had already expired was not counted as
  withdrawn. The plugin installs the valid lifetime floored to whole
  seconds, so the kernel removes the address before the lease's deadline.
  `EADDRNOTAVAIL` now counts as withdrawn (#1016).
- A router advertisement that arrived after Join did not install its
  on-link prefix routes. They were read only when Join built its answer,
  so a DHCPv6 lease that completed before the first advertisement left
  them out of the container, while the advertised routes and the default
  route were installed. A later advertisement now adds them. An
  advertisement that leaves a prefix out keeps its route, and the route
  goes when an advertisement gives the prefix a Valid Lifetime of 0, as
  [`docs/reference.md`](docs/reference.md) describes. `skip_routes=true`
  keeps them out, as it does the other advertised routes. Present since
  v2.2.0 (#1088).
- The persistent DHCP client could open on the container link before
  Docker set the link up. Its first read failed with `network is down`,
  the DHCP library stopped reading, and the client kept sending requests
  the server acknowledged without reading one answer. The plugin then
  logged `Persistent client stopped before it ever held the lease`. The
  plugin now waits up to 30 seconds for the link to be up before the IPv4
  and IPv6 clients open. A link that never comes up leaves the container
  running without a renewal client, counted in `join_start_failures`.
  The DHCP library pin moves to dhcp-golib v1.1.0, which keeps its reader
  alive across that error
  ([dhcp-golib#23](https://github.com/claymore666/dhcp-golib/issues/23)).
  Likely present since v2.2.2, where the client opens the link by its
  index (#1050): the failures start the day that change merged, and no
  log shows the first read error (#1089).

## v2.2.2

A container that is restarted while the plugin is down gets its own address
back again. An address the plugin had re-bound to the restarting container
could be left held by a record no container owned, and it stayed held for the
life of the lease journal: the restart lost the address, a second lease was
burned in its place, and `--ip` on that address and a container pinned to a
fixed hardware address were both refused.

Containers attaching on Docker Engine 29.8.1 get their renewal client again.

### Upgrade notes

Required on every host before `docker plugin install`, unchanged since v1.5.0:

```bash
sudo mkdir -p /var/lib/net-dhcp
```

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0, so the manifest-delta table in the v2.0.0
section below is still the list the daemon shows you.

| What changed | What it does to you |
| --- | --- |
| An address the plugin re-bound to a restarting container is handed back when the attachment does not complete | The 60 second restart window now survives a failed container start, a plugin that ends mid-exchange and a DHCP server that does not answer. Before this, the address was held by a record with no container behind it until the journal was replaced. Applies to networks that name this plugin as their IPAM driver (#1047). |
| A plugin start gives back the IPAM records of containers the engine no longer attaches | The check runs once per network at start-up, only for records an earlier plugin process wrote last and only for hardware addresses the engine does not list on that network. A running container's record is left alone, and a network whose endpoint list cannot be read is left untouched. `/health` counts what was handed back in `ipam_stranded_records` (#1047). |
| An address whose lease has expired while the container was down is closed instead of being offered to the retry | The plugin does not offer a restarting container an address the server is free to have given to someone else. The container gets a new lease, as it does today when no window is open (#1047). |
| An address the DHCP server answered with that the network cannot use is not offered to the next container | An answer outside the network's subnet, or one that is not the address `--ip` asked for, is refused as before, and the record it arrived on is now closed. Before this it could be left as the one address the next container on that network asked for, under the first container's identity, and be refused in the same way (#1047). |
| A restarted container's renewals carry the same DHCP client identifier its address was claimed with | The address request and every renewal after it now send the identifier stored with the endpoint's lease record. Before this the renewals derived one from the hardware address Docker had just minted: the server refused the address it had granted seconds earlier, the container took a different one, and `docker inspect` still reported the first. Consequence worth noting: a `client_id` changed on a network while a container is stopped applies to addresses taken after the change, not to that container's next start (#1047). |
| A container that already restarted under v2.2.1 can take one new address on its first start after the upgrade | Its lease record holds the identifier the address was first claimed with, while the address in the record is the one the server gave its later hardware address after refusing that claim. The request made on the first start after the upgrade asks for that address under the stored identifier, the server does not have it filed there, and the container is given another address, which it then keeps. It happens once, and it ends an address that moved on every restart under v2.2.1. A container that never restarted, and every container created after the upgrade, is unaffected (#1047). |

### New

- [`README.md`](README.md) and the documentation home open with a jump
  list, one line per section, with the
  [`docs/reference.md`](docs/reference.md) driver reference and the
  [`docs/roadmap.md`](docs/roadmap.md) roadmap linked from it. The
  Documentation section moves above the argument for the plugin on both
  pages, and on the site the Images and releases section moves with it,
  so the install and the pointers to the manual come first. The
  restructure rewrites no sentence (#1039). One sentence on both pages
  does read differently in this release: the engine the integration suite
  runs on is 29.8.1, and it said 29.8.0.
- [`docs/roadmap.md`](docs/roadmap.md) opens with a table of the open
  milestones, then the issues on each of them, then a diagram of the
  release line. The five themes and the refusals are tables of subject,
  state and anchor issue, with the reasoning folded under them, and the
  paragraphs describing released milestones and the 1.x history are
  gone: the driver reference is the authority on what exists and these
  notes are the record of what each tag changed, which the page now
  says. The diagram is drawn by a script the documentation site fetches
  from a content delivery network; a reader who cannot reach it sees the
  diagram's source text and the caption below it, which names the same
  releases in prose (#1040).
- `pkg/plugin` has a package overview on pkg.go.dev. The page carried a
  symbol list and no prose (#1040).

### Fixed

- The persistent DHCP client failed to open on Docker Engine 29.8.1, with
  `open a DHCP client on dh-<id>: runtime: interface "dh-<id>": route ip+net:
  no such network interface`, and the endpoint held the address it had just
  been given with nothing to renew it. The engine moves the container-side
  link into the sandbox namespace and renames it, and the name was resolved a
  second time, inside that namespace, after the plugin had read it. The link
  now travels to the open as its index, which a rename does not change: the
  open resolves the name the link has at that instant, checks that the name
  it opened belongs to that link, and opens again where it does not. A link
  that is gone fails once with the kernel's reason for it, whether its old
  name was free or had been taken by another link, and a link whose name
  never settles ends as an error and not as a client on somebody else's
  link. The IPv4 and IPv6 clients open through the same path. Earlier
  engines were exposed to the same window and were reached less often, and
  the same change covers them (#1050).
- On Docker Engine 29.8.1, a bridge network created with
  `-o host_ifname=container_name` left every host-side link with the
  generated `dh-<id>` name, counted `host_ifname_failures` for each one and
  logged `The container's name has no characters an interface name may
  carry`. The daemon had answered with the name: that engine lets the plugin
  enter the sandbox namespace through its netns key, which is the route that
  reads the container after the attach instead of before it, and the rename
  was given a copy of the name taken before that read. It now reads the name
  the same lookup answered with, the way the container's hostname already
  did. Networks with `-o host_ifname=hostname`, and the option left off, were
  not affected (#1051).
- Renaming a host-side link takes two kernel calls, and between them nothing
  on the host answered to the `dh-<id>` name this plugin derives from the
  endpoint ID: the kernel refuses an altname equal to a link's current name,
  so the old name can only be put back after the rename has freed it.
  Teardown reads a miss of that name as a teardown that already happened, so
  a delete landing in that window left the veth on the bridge, and
  `docker network inspect --verbose` reported the endpoint as having no host
  veth. The plugin's own lookups now wait for a rename in flight instead of
  reading through it (#1051).
- `go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp`, an
  indirect dependency, moves to 1.45.0, out of the version range the
  repository's Dependabot alert names for it, and the modules it requires
  move with it. `github.com/sirupsen/logrus` moves to 1.10.2 and
  `golang.org/x/sys` to 0.48.0. The plugin is built with Go 1.27.1
  (#1046).

## v2.2.1

A network that names this plugin as its IPAM driver can now be created on a
Docker Engine below 28, where every such `docker network create` failed
allocating the gateway. The engine matrix now creates the networks
`docs/reference.md` documents, on every engine line, which is what had been
missing for that defect to be visible here. The release page also carries the
build provenance as a downloadable asset.

### Upgrade notes

Required on every host before `docker plugin install`, unchanged since v1.5.0:

```bash
sudo mkdir -p /var/lib/net-dhcp
```

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0, so the manifest-delta table in the v2.0.0
section below is still the list the daemon shows you.

| What changed | What it does to you |
| --- | --- |
| `docker network create --ipam-driver <plugin>` succeeds on a Docker Engine below 28 | The create failed in every earlier 2.x release, with and without `--subnet`, ending in `failed to allocate gateway (): IpamDriver.RequestAddress`. Nothing to configure. Engine 28 and later never sent that request and is unchanged (#1012). |
| On an engine below 28, such a network records the pool's network address as its gateway | `docker network inspect` shows it in the gateway field, and `Gateway 0.0.0.0` on a network created without `--subnet`. It is not a host address (RFC 1122 section 3.2.1.3), so no DHCP server hands it to a container, and no container is given it. Engine 28 and later asks for no gateway and the field stays empty, as before (#1012). |
| On an engine below 28, a `/31` or a `/32` pool in that shape is refused at `docker network create` | Both addresses of a `/31` are host addresses (RFC 3021 section 2.1) and a `/32` has only its one, so there is no address to record as the gateway that the DHCP server could not also lease to a container. The message names the two ways through: pass `--gateway`, or use a shorter prefix. Engine 28 and later creates those networks with neither (#1012). |
| The release page carries two more assets, `provenance.intoto.jsonl` and `provenance-arm64.intoto.jsonl` | The build provenance was already produced and signed, and lived only in GitHub's attestation store, where it is found by a digest you already hold. The same bundle is now downloadable and is read from disk by `gh attestation verify --bundle`, which needs no GitHub credentials and makes no call to the attestation store. It is not an offline command: `gh` still refreshes Sigstore's trusted root over the network. [`docs/verifying-releases.md`](docs/verifying-releases.md) has the command. Nothing about the images, their signatures or the SBOMs changes (#1011). |
| `--ipam-opt parent=` and `--ipam-opt bridge=` written together are refused at `docker network create` | A create naming both keys fails. A pool names one interface, and the pool is requested before the network's own `-o` options reach the driver, so the message names both spellings against the modes that own them, `-o bridge=` on a bridge network and `-o parent=` on a macvlan or ipvlan one, and you keep the one your mode owns. Before this release the second key was accepted and dropped and the pool identity was built from the first alone, so two networks differing only in that key derived one identity (#1010). |

### New

- The build provenance is attached to each release as
  `provenance.intoto.jsonl` and `provenance-arm64.intoto.jsonl`. The published
  file is a copy of the bundle the release run already signed under this
  repository's keyless identity, so no new signing identity and no new secret
  is involved, and the publishing step verifies every subject in the bundle
  against the published file with the same `gh attestation verify --bundle`
  command [`docs/verifying-releases.md`](docs/verifying-releases.md) gives
  users, where that page also states what the flag does and does not avoid
  (#1011, PR #1018).
- Four native Go fuzz targets with seed corpora on the parsers this
  repository still owns: `FuzzBuildResolvConf`, `FuzzDeriveHostIfname`,
  `FuzzIdentity6RoundTrip` and `FuzzIPAMPoolIDRoundTrip`. Each asserts what
  the code must produce and not only that it does not panic, and the seeds
  carry the shapes of #689, #703 and #704 and run as ordinary tests. The fuzz
  step named two targets that had been deleted with the 1.x lease parsers,
  and `go test -fuzz` over a package with no matching target prints PASS and
  exits 0, so the step had one possible verdict; a name that resolves to no
  target is now refused (#1010, PR #1020).
- A release tag cannot publish its images until the documented network
  shapes have been created on the engine line the deployment runs. The
  engine matrix already measured every line on each tag push, and the
  release workflow now reads the row recorded for that tag's own commit
  and refuses to publish unless it passed. A row that is missing, still
  running past the wait, or reporting that the rig never got far enough
  to ask about the plugin refuses the release as a failing row does,
  because an absence of evidence is not a pass. The matrix also asserts
  now that each network it creates can be disconnected and removed
  (#1014).

### Fixed

- A DHCP-supplied `/etc/resolv.conf` value carrying whitespace was written
  out whole and read back as more than one entry. A search-list entry of
  `a.test b.test` rendered as `search a.test b.test`, two search domains
  where the lease carried one. Such a value is now dropped, with the reason
  and the value in the plugin log, the way a value carrying a control
  character already was. The filter that ran before this one rejects every
  character below `0x20`, and the space is `0x20` itself (#689, #704,
  PR #1020).
- `docker network create -d <plugin> --ipam-driver <plugin>` failed on every
  Docker Engine below 28, with and without `--subnet`, with `failed to
  allocate gateway ()`, carrying the IPAM driver's refusal of a request on a
  pool nothing is bound to. Engine 28 asks the network driver whether the
  network needs a gateway address of its own and this plugin answers no;
  earlier engines have no such call and request a gateway from the IPAM
  driver at create time, with no
  address in the request, on a pool `CreateNetwork` has not bound yet. That
  request now gets the pool's network address, and every other request on an
  unbound pool is refused as before (#1012, PR #1019).
- The engine matrix created every network with `--ipam-driver null`, so the
  documented `--ipam-driver <plugin>` shape had run on no engine since it was
  published, and the defect above was invisible there. The matrix now derives
  the networks it drives from the `docker network create` blocks in
  [`docs/reference.md`](docs/reference.md), one network with a container and
  an address read back per distinct shape, and a documented
  block it cannot turn into a network fails the row.
  `scripts/check-engine-matrix-shapes.sh` runs that derivation on every pull
  request, where the matrix lane does not run (#1013, PR #1019).
- Three code-scanning alerts (94, 122 and 123) on
  `.github/workflows/integration.yml`, all
  `actions/cache-poisoning/poisonable-step`. The workflow's
  `workflow_dispatch` ref input let a dispatch check out one tree and run the
  workflow file from
  another, in a job that can write the default branch's Actions cache. The
  input is gone and every checkout in the workflow takes the ref the workflow
  file came from. `gh workflow run integration.yml --ref <branch-or-tag>`
  replaces it; a bare commit SHA is no longer dispatchable (#1009, PR #1017).
- `go.opentelemetry.io/otel`, an indirect dependency, moves to 1.44.0 for
  GO-2026-5158 (CVE-2026-41178, GHSA-5wrp-cwcj-q835), a baggage header length
  defect. The OTLP trace exporter stays at 1.43.0 (#1011, PR #1018).

## v2.2.0

A network now says where its IPv6 address comes from: `ipv6_mode`
takes `off` (the default), `dhcp`, `slaac` and `auto`, `-o ipv6=true`
is the short spelling of `dhcp`, and on a mode that forms its own
address a segment with a router and no DHCPv6 server at all is now a
segment containers get IPv6 on. The plugin reads the router's
advertisement itself and puts the default route, the routes and the
MTU into the container, and its resolvers too on a `propagate_dns`
network, so a change on the segment reaches a running container
without a restart. Two smaller network options arrive beside them,
`release_lease=on_remove` and, in bridge mode, `host_ifname`, and
`/Plugin.Health` and `/metrics` gain the counters for all of it.

### Upgrade notes

Required on every host before `docker plugin install`, unchanged since v1.5.0:

```bash
sudo mkdir -p /var/lib/net-dhcp
```

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0, so the manifest-delta table in the v2.0.0
section below is still the list the daemon shows you.

| What changed | What it does to you |
| --- | --- |
| `ipv6_mode` is a new network option, default `off` | Nothing, until a network sets it. An existing network, with or without `ipv6=true`, behaves as it did in v2.1.1. |
| `ipv6=true` is now `ipv6_mode=dhcp` | Nothing. It is the same behaviour under a name that has three siblings. |
| `ipv6=true` with `ipv6_mode=off`, and `ipv6=false` written out beside a mode that switches IPv6 on, are refused at `docker network create` | A create naming either pair fails with the reason in the message. State it once: `ipv6_mode` alone switches IPv6 on. |
| `ipv6_mode=slaac` and `ipv6_mode=auto` are refused in `mode=ipvlan` | Use `ipv6_mode=dhcp` there, which gives each endpoint its own DUID. An ipvlan L2 slave inherits the parent link's MAC, an address formed from an advertisement is derived from that MAC (RFC 4291 appendix A), and RFC 4862 gives a node with a fixed interface identifier no second try after duplicate address detection fails, so every container on such a network would form one address and the second one onwards would sit in a conflict it cannot recover from. Giving each container its own identifier is a DHCP-client change and not a plugin one. |
| `ipv6_main_prefix` is a new network option, with no default | Nothing, until a network sets it. On a link advertising more than one prefix it picks which address `docker inspect` shows; the container holds every address either way. It is accepted only where `ipv6_mode` forms addresses. |
| On `ipv6_mode=slaac` and `ipv6_mode=auto`, a segment with no router advertisement at all now fails the endpoint | Those modes take the address from the advertisement, so nothing else can provide one. On `ipv6_mode=dhcp` and `ipv6_mode=off` the endpoint still starts and still logs a warning, unchanged. `dhcpv6_no_router_advert` counts both. |
| `ipv6_auto_strict` is a new network option, default `false` | Nothing, until an `ipv6_mode=auto` network sets it. It decides what `auto` does when the router advertises DHCPv6 and no server answers. |
| Nine counters are new on `/Plugin.Health` and `/metrics` | `dhcpv6_refused`, `dhcpv6_no_server`, `dhcpv6_slaac_no_prefix`, `dhcpv6_slaac_no_address`, `dhcpv6_auto_fallbacks`, `ipv6_slaac_addresses`, `ipv6_addresses_withdrawn`, `ipv6_slaac_prefixes_ignored` and `ipv6_main_prefix_unmatched`. None of them flips `healthy`. |
| A DHCPv6 endpoint that fails because the server refused it logs a different sentence | The message names the status code the server sent, such as NoAddrsAvail for an exhausted pool or NotOnLink for an address outside the range it serves (RFC 9915 section 21.13's registry, not a name in this repository). The ending where nothing answered keeps the sentence it had. |
| `dhcp_servers` and `dhcp_deny_servers` are unchanged | They are DHCPv4-only and keep applying in every `ipv6_mode`. |
| An option written with no value is read as unset | `-o lease_timeout=`, and `driver_opts: {lease_timeout: "${VAR}"}` with `VAR` unset, now take the default instead of failing the create with `invalid duration`. Every other option already behaved this way. |
| `release_lease=on_remove` is accepted at `docker network create` | A create naming it succeeds. In v2.1.1 it was refused. Nothing changes for a network that does not set it. |
| `on_remove` holds an endpoint's addresses for 60 seconds after `docker stop`, then hands back whatever nothing has claimed | An address is free about a minute after the stop instead of at the stop (`on_stop`) or at the server's lease expiry (`never`, the default). A container that restarts inside that minute keeps its address and its MAC. |
| `docker network rm` on an `on_remove` network hands back the addresses it still holds | The removal does not wait for those deadlines. On `never` and `on_stop` nothing changes. |
| `releases_reclaimed` is a new counter on `/Plugin.Health` and `/metrics`, split `_v4` and `_v6` | Addresses a running container is using again when the window ends, so nothing was sent. It is narrower than "nothing was sent": an address stopped a second time and an acquisition in flight also send nothing and are not counted. Zero on `never` and `on_stop`. It does not flip `healthy`. |
| Eleven counters now carry a `family` label on `/metrics`, not ten | One new series pair, `net_dhcp_releases_reclaimed_total` with `family="ipv4"` and `family="ipv6"`. Existing series are unchanged. |
| A container start no longer waits for the Docker daemon to answer before its DHCP client starts | Nothing to configure. An endpoint reaches its address sooner on a busy host, and the container's name reaches the DHCP server a moment after the lease instead of before it. A network with `register_dns` keeps the old order. |
| `host_ifname` is a new bridge-mode network option, default off | Nothing, until a network sets it. Host-side links keep the `dh-<12 hex>` name every earlier release gave them. |
| A `host_ifname` network names its host-side links after their containers | `ip link` and `brctl show` read like the compose file. The generated `dh-` name stays on the link as an altname, so anything that looks that name up still finds it, including teardown and restart recovery. A name over 15 characters is truncated to its first 9 plus the endpoint's first 5 hex, and a name already in use on the host leaves that link with its generated name. |
| `host_ifname` is refused at `docker network create` in `mode=macvlan` and `mode=ipvlan` | A create naming it there fails with the reason in the message. Those modes move the link into the container and leave nothing on the host to name. |
| Three more counters are new on `/Plugin.Health` and `/metrics` | `host_ifnames_applied`, `host_ifname_conflicts` and `host_ifname_failures`. None of them flips `healthy`. |
| Three counters for the container's name are new on `/Plugin.Health` and `/metrics` | `hostnames_applied_late`, `hostname_lookup_failures` and `hostname_apply_failures`: the name reached a client that was already leasing, the daemon never answered, or the client would not take it. The first narrows the other two without deciding them: their zeros are also what a host reads when its containers were started without `--hostname`, and the plugin log tells those apart. The endpoint keeps its lease in all three, so none of them flips `healthy`. |
| Six counters for IPv6 router discovery are new on `/Plugin.Health` and `/metrics` | `router_solicits_sent`, `router_adverts_seen`, `router_adverts_refused`, `router_advert_options_ignored`, `router_table_entries_dropped` and `router_table_entries_evicted`. They say whether anything advertised on the link at all and whether what advertised was readable, which an IPv6 container that came up with no gateway, no MTU and no resolver used to leave nothing behind to look at. Read the sightings against the solicitations: zero on both is a client that never asked, which is not the same as a link whose routers are silent. All six stay at zero on a host with no IPv6 endpoint, and none of them flips `healthy`. |
| Docker still shows one IPv6 address per endpoint | A container on a link advertising two prefixes holds both addresses, and `docker inspect` shows the one `ipv6_main_prefix` names or the first advertised. libnetwork has no way to change an endpoint's address after `CreateEndpoint`, so this is the engine's shape and not a setting. |
| The container's IPv6 default route comes from the plugin, not its kernel | `ip -6 route show default` inside a container on an `ipv6=true` network shows one route via an `fe80::` address, as before. It is now installed by Docker from the plugin's Join answer, so it appears with the endpoint and not a moment later. |
| The container's link is set to `accept_ra=0` and `autoconf=0` | The container's kernel installs nothing from an advertisement and forms no SLAAC address. A container that was relying on a kernel-formed SLAAC address loses it. **On `ipv6_mode=slaac` and `ipv6_mode=auto` the plugin forms that address itself and installs it with the advertised lifetimes ([#818](https://github.com/claymore666/docker-net-dhcp/issues/818)), so the container holds a global address and takes its IPv6 default route from the plugin.** Where the plugin has no address either, which is `ipv6=true` and `ipv6_mode=dhcp` on a segment that hands out none, the container is left with a link-local address, no global IPv6 address and no IPv6 default route: the daemon disables IPv6 on a container link that carries no IPv6 address and the kernel then refuses every IPv6 route on it, so an answer carrying one fails the whole endpoint instead of degrading. |
| Routes the router advertises reach the container | An RFC 4191 Route Information option becomes a route via the router, and a prefix advertised as on-link becomes an on-link route. `skip_routes=true` opts out, as it does for the IPv4 option-121 routes. The default route is not governed by it. |
| The advertised MTU is applied to the container's link | It was applied by the container's kernel before, to IPv6 only. It is now applied to the link, which bounds IPv4 as well. `propagate_mtu` does not govern it: an option defaulting to false would have taken the advertised MTU away from every existing IPv6 network. Where both families supply an MTU the link takes the smaller of the two. The MTU refusal range is unchanged. |
| RDNSS and DNSSL reach `/etc/resolv.conf` on a `propagate_dns=true` network | DHCPv6's own DNS options still win where a server supplies both (RFC 8106 section 5.3.1). A resolver at a link-local address is written with its interface as an RFC 4007 scope zone, `nameserver fe80::1%eth0`; musl, the C library in Alpine images, does not parse that form. |
| A `dhcp` segment that offers no DHCPv6 address gets no IPv6 route | On `ipv6=true` and `ipv6_mode=dhcp` the DHCPv6 server is the only source of an address, and with no address the plugin cannot pass its gateway or routes on: the daemon disables IPv6 on a container link carrying no IPv6 address and the kernel then refuses every IPv6 route on it, so an endpoint answer carrying one fails the container outright instead of degrading. The container keeps its IPv4, its link-local address and the stateless DHCPv6 configuration. **On `ipv6_mode=slaac` and `ipv6_mode=auto` this row does not apply.** The plugin forms the address from the advertisement and installs it ([#818](https://github.com/claymore666/docker-net-dhcp/issues/818)), and the IPv6 default route arrives beside it. |
| A change on the segment is applied to a running container | A router that renumbers itself, changes its MTU, changes the routes it offers or changes the resolvers a `propagate_dns` network passes on moves the container with it, with no restart. |
| A router that withdraws itself takes the container's default route with it | RFC 4861 reads a Router Lifetime of 0 as "no longer to be used as a default router". The container is left with no IPv6 default route, which is correct, and not one pointing at a router that is gone. The new `ipv6_router_withdrawn` counter records it. Resolvers are kept where the container has them: RFC 8106 section 6.1 says the DNS options need not be dropped when the router lifetime expires, and a network without `propagate_dns` never had them to drop. |
| New health counter `ipv6_router_withdrawn` | Counts container IPv6 default routes removed because the router withdrew itself. Counts routes removed, not advertisements received. Not `healthy`-affecting. |
| A managed segment that also advertises its prefix as autonomous gives one address, not several | Such a container used to hold the DHCPv6 lease, an address its kernel formed from the prefix, and privacy addresses where the image enabled them; an outbound connection picked among them per RFC 6724 and need not have picked the leased one. `autoconf=0` leaves the lease alone, so what `docker inspect` reports is what the container uses. A workload that depended on a kernel-formed address on such a segment loses it. |
| `router_advert_guard_failures` counts one more thing | The guard now also removes routes the container's kernel installed from an advertisement before the guard ran. A failure there is counted beside the sysctl failures, so the bound per IPv6 endpoint goes from six steps to seven. |
| A DHCPv6 server can start a renewal itself | Since v2.1.1's DHCP library pin, and stated here because that release did not say so. The plugin's DHCPv6 client announces RFC 9915 section 21.20's Reconfigure Accept option in its Solicit, Request and Information-request, and answers a Reconfigure that is authenticated with that server's reconfigure key (section 20.4) with the Renew, Rebind or Information-request the message names. The new configuration reaches the container on the path a renewal with new parameters already used. An unauthenticated Reconfigure, a wrong key and a replayed one are discarded. **Nothing counts any of this**: the DHCP library records it in its journal and exports no number, so `/Plugin.Health` and `/metrics` show neither an accepted nor a discarded Reconfigure, and the counters are still open on [#925](https://github.com/claymore666/docker-net-dhcp/issues/925). Two bounds: an endpoint that resumed its lease after a plugin restart holds no key and discards every Reconfigure, falling back on its own T1, until it accepts a Reply carrying a new key. The client records one from any Reply it accepts that carries it, a renewal's Reply included, and section 20.4.2 leaves the server the choice of which exchange it sends the key in; and an Information-request a server asks for on a managed segment is counted as `dhcpv6_config_only`, the same as a stateless answer. |

### New

- `host_ifname`, a bridge-mode network option that names the host-side
  interface after the container instead of after the endpoint, so `ip link`
  and `brctl show` read like the compose file. `container_name` uses the name
  `docker ps` prints, `hostname` uses the container's hostname. Off by
  default, which is the `dh-<12 hex>` name every earlier release used, and
  refused at `docker network create` in `macvlan` and `ipvlan`, where the link
  is moved into the container and leaves nothing on the host to name. The old
  name stays on the link as an altname, so `docker network inspect`, teardown
  and restart recovery are unchanged. A name over 15 characters is truncated
  to its first 9 plus the endpoint's first 5 hex; a name already in use on the
  host leaves the link with its generated name. `docs/reference.md` states the
  rule (#978).
- `host_ifnames_applied`, `host_ifname_conflicts` and `host_ifname_failures`
  on `/Plugin.Health` and `/metrics`: the link took the container's name, the
  name was already on this host, or the rename was refused for another reason.
  The endpoint keeps its lease and its generated link name in all three, so
  none of them affects `healthy` (#978).
- `ipv6_mode`, a per-network option with values `off` (default),
  `dhcp`, `slaac` and `auto`. `dhcp` is what `ipv6=true` has always
  meant. `slaac` takes the address from a router advertisement's
  autonomous prefix and sends no Solicit. `auto` reads the
  advertisement's managed-address flag and does what it says (RFC 4861
  section 4.2). The option switches IPv6 on by itself, so a network
  states its IPv6 configuration once, and the value reaches the DHCPv6
  client on every path that starts one, including the one the plugin
  starts again after a restart (#817).
- `ipv6_auto_strict`, a per-network option, default `false`. In
  `ipv6_mode=auto` on a link whose router advertises DHCPv6 and whose
  server stays silent, the default forms an address from the advertised
  prefix after half the router-discovery window, counts it in
  `dhcpv6_auto_fallbacks` and logs a line naming the fallback.
  `ipv6_auto_strict=true` fails the endpoint instead, which is what a
  segment wants when the DHCPv6 address is the one its firewall rules
  name (#817).
- `dhcpv6_refused`, `dhcpv6_no_server` and `dhcpv6_slaac_no_prefix`,
  three counters for three endings that used to be one. A server that
  answers and refuses the client carries a Status Code option (RFC 9915
  section 21.13) and the plugin now reports the code's name in the log
  line and counts it apart from a server that never answered. A router
  that advertises and offers no prefix an address can be formed from
  (RFC 4862 section 5.5.3) is its own row again (#816).
- `dhcpv6_auto_fallbacks`, the number of endpoints whose address was
  formed from an advertised prefix because `ipv6_mode=auto` fell back.
  It counts addresses that formed, never fallbacks attempted (#817).
- **An `ipv6_mode=slaac` or `ipv6_mode=auto` endpoint gets its address
  on the container's link.** One address per advertised autonomous
  prefix (RFC 4862 section 5.5.3), up to eight, each with the preferred
  and valid lifetimes the advertisement carried and each refreshed by
  later advertisements. `ip -6 addr show` inside the container is where
  an operator reads them. A network whose segment has a router and no
  DHCPv6 server leases IPv4 from DHCP and forms IPv6 from the
  advertisement alone (#818, #808).
- **Lifetimes are the router's.** An address whose preferred lifetime
  ends is left on the link and marked deprecated, which is
  `preferred_lft 0` in `ip -6 addr` and means the container keeps using
  it for connections it already has and stops opening new ones with it
  (RFC 4862 section 5.5.4). An address whose valid lifetime ends, or
  whose prefix the router stops advertising, is removed from the link.
  A renumbering is therefore one address arriving and one leaving,
  and not a container that collects prefixes (#819).
- `ipv6_main_prefix`, a per-network option naming which prefix's
  address Docker is told about. `CreateEndpoint` returns one
  `AddressIPv6` and the engine has no way to change it afterwards, so
  on a link advertising a unique-local and a global prefix the default
  is whichever the router lists first. A prefix no address falls inside
  falls back to that default, counts `ipv6_main_prefix_unmatched` once
  for the endpoint and logs both prefixes; the endpoint is not failed,
  because the container's addresses are right and only the reported one
  is not the one asked for (#819).
- `ipv6_slaac_addresses`, `ipv6_addresses_withdrawn` and
  `ipv6_slaac_prefixes_ignored`: addresses installed on container
  links, addresses removed from them, and advertised prefixes no
  address was formed from. With `audit_log=true` the ledger gains a
  `withdrawn` kind and a `source` field, which reads `slaac` on a row
  for an address that came from an advertisement and is absent on every
  row a DHCP lease writes (#818, #819).
- `dhcpv6_slaac_no_address`, the ending where a router advertised and
  no address formed inside the acquisition budget: another node holds
  the address this endpoint's prefix and MAC form, and RFC 4862 section
  5.4.5 gives a fixed interface identifier no second try after
  duplicate address detection fails; or the advertisement arrived too
  late for detection to finish. It is kept apart from
  `dhcpv6_no_server`, which needs a DHCPv6 exchange that
  `ipv6_mode=slaac` never has (#818).
- `release_lease=on_remove`, the third value of the per-network option
  (#984). The endpoint is torn down exactly as under `never`, tombstone
  and all, and the addresses are handed back when the restart window
  runs out and nothing has claimed them. The window is the tombstone
  TTL, 60 seconds, which is the same value that decides how long a
  stopped container keeps its MAC, so there is no second option to set
  and the two cannot disagree. The sweep that sends runs every 15
  seconds and waits 5 seconds past the deadline, so the wall clock from
  `docker stop` to the datagram is 65 to 80 seconds. One attempt is made
  and the record is closed either way; a failed attempt leaves the
  address to expire, which is what `never` does with every address.
  What counts as a claim is the address, not the MAC: a container pinned
  to a MAC that comes back on a different address does not hold the old
  one, and the old one goes back.
- The deadline lives in the durable lease record, so a plugin that
  restarts inside the window still releases at the right moment, and
  `docker network rm` hands back the network's still-held addresses at
  once instead of leaving them for deadlines on a network that no longer
  exists (#984).
- In IPAM mode, `on_remove` reaches the address reserved for an endpoint
  Docker never created. That address was retained and never released on
  every value before this one, which is the escape the v2.1.1 notes
  state; it is now handed back at the end of the same window, after the
  retry it was retained for has had its chance (#984).
- `releases_reclaimed`, stored per family and summed for the unsuffixed
  series: held addresses a running container is using again when the
  window ends, so the record was closed and nothing went on the wire.
  With `releases_sent` climbing and this flat, nothing is restarting
  inside the window; with this climbing, the window is doing what it
  exists for. Two other outcomes also send nothing and are not counted
  here, an address stopped a second time and an acquisition in flight
  under the same endpoint key, so the two counters do not add up to the
  number of windows that ended (#984).
- `hostnames_applied_late`, `hostname_lookup_failures` and
  `hostname_apply_failures` on `/Plugin.Health` and `/metrics`: the name
  reached the running client, the daemon never answered, or the client would
  not take it. The first is the one that says the other two are zero because
  nothing went wrong and not because nothing happened. The endpoint keeps
  its lease in all three cases, so none of them affects `healthy` (#961).
- `router_solicits_sent`, `router_adverts_seen`,
  `router_adverts_refused`, `router_advert_options_ignored`,
  `router_table_entries_dropped` and `router_table_entries_evicted` on
  `/Plugin.Health` and `/metrics`: the solicitations the plugin's DHCPv6
  clients sent from container links, the advertisements that decoded and
  reached them, frames whose ICMPv6 type said advertisement and which
  would not decode, options refused by their own standard while the rest
  of the frame was read, entries a full router or route list refused,
  and entries a full resolver or search list threw out to take an
  arrival. The last two are opposite rules: a refusal keeps what was
  heard first, an eviction keeps what expires last, and either above
  zero means the client's table caps are in force. The refusals of
  whole frames are apart from the sightings
  because their difference is the diagnostic: a link with no router and
  a link whose router sends something this client refuses read the same
  in one total, and one of the two is a router to find while the other
  is a router to fix. The bound is what reached the client, so a frame
  the kernel or the socket filter dropped first is in none of the six.
  None of them affects `healthy` (#814).

### Fixed

- An option written with no value failed the create instead of taking
  the default. `-o lease_timeout=`, and `driver_opts: {lease_timeout:
  "${VAR}"}` in Compose with `VAR` unset, ended `docker network create`
  with `invalid duration`, while every other option already read an
  empty value as leaving the option out. An empty value is now an unset
  option for every option on the network, `lease_timeout` included
  ([#989](https://github.com/claymore666/docker-net-dhcp/pull/989)).
- A container waited for the Docker daemon before its DHCP client
  started. The attach now starts the persistent client first and asks
  the daemon for the container's name afterwards, then hands that name
  to the running client, which renews early to carry it. Before, the
  client was not started until the daemon had answered, and the daemon
  does not answer questions about a container while it is still starting
  it, so an endpoint could be without an address for the length of a
  `docker run`. A name that arrives late, or not at all, no longer holds
  up the lease. A container **restart** still asks the daemon first:
  Docker drives a restart as a detach and a re-attach with no endpoint
  creation between them, so the plugin rebuilds the endpoint before the
  attach begins (#961).
- A network with `register_dns` keeps the old order. Its name goes in
  the DHCP FQDN option, which is built when the client is constructed
  and cannot be set afterwards, so that network still waits for the name
  before it leases (#961).

### Deferred to v2.3.0

- IPv6 on a network that names this plugin as its IPAM driver. That
  shape serves IPv4 only: Docker's `--ipv6`, `-o ipv6=true` and
  `-o ipv6_mode=` with any mode but `off` are refused at `docker network
  create` there, with the reason in the message, and `--ipam-driver
  null` is unchanged and supported in every mode. The IPAM endpoint path
  runs no DHCPv6 exchange at all, and the identity a v6 client would
  fall back to on it is derived from an endpoint MAC that Docker
  regenerates at every restart, so the work is a v6 record on that path
  and an identity that survives one (#960).

## v2.1.1

A network can now ask for its DHCP leases back. `release_lease=on_stop`
sends a DHCPRELEASE for IPv4 and a Release for IPv6 when an endpoint
leaves its sandbox, which is every `docker stop`, every `docker rm` of a
running container and every `docker network disconnect`. The default is
`never`, which is the v1.9.0 behaviour and what every existing network
reads as. The Go module path also gains its `/v2` suffix, without which
every 2.x tag was unpublished.

### Upgrade notes

Required on every host before `docker plugin install`, unchanged since v1.5.0:

```bash
sudo mkdir -p /var/lib/net-dhcp
```

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0, so the manifest-delta table in the v2.0.0
section below is still the list the daemon shows you.

| What changed | What it does to you |
| --- | --- |
| `release_lease` is a new network option, default `never` | Nothing, until a network sets it. An existing network, and any network created without the option, behaves as it did in v2.1.0. |
| `release_lease=on_stop` releases at `Leave`, per family | The address returns to the server's pool at `docker stop`, and the container's next start is a fresh acquisition that may land on a different address. |
| An endpoint on an `on_stop` network gets no tombstone | That endpoint does not keep its MAC across a restart. The two are the same rule: nothing may hand on an address the server has taken back. |
| `release_lease=on_remove` is refused at `docker network create` | A create naming it fails with the reason in the message. Use `never` or `on_stop`. It is accepted in v2.2.0. |
| Four counters are new on `/Plugin.Health` and `/metrics` | `releases_sent` and `release_failures`, each split `_v4` and `_v6`. `release_failures` is worth investigating and does not flip `healthy`. |
| The plugin is on Docker Hub under a second name | Install from `claymore666/docker-net-dhcp` or from `claymore666/net-dhcp`; both are the same digest. Nothing already installed changes, and GHCR is unaffected. |
| The Go module path is `github.com/claymore666/docker-net-dhcp/v2` | Nothing for an image user. `go get`, `go install` and pkg.go.dev resolve this repository's 2.x releases instead of v1.9.0. |

### New

- `release_lease`, a per-network option with values `never` (default) and
  `on_stop`. The release is built from the endpoint's own durable lease
  record and sent from the host's address on the parent interface, so it
  needs no running DHCP client: a container that stops before the
  persistent client has attached still hands its address back. Both
  families release, IPv4 by `ciaddr` (RFC 2131 section 3.1(6)) and IPv6
  after taking the address off the link (RFC 9915 section 18.2.7). A
  record whose address went back is closed and not kept resumable. Both
  the network driver and the parent-attached modes send it (#962, PR
  #966).
  **One path is not covered by either value in this release.** In
  IPAM mode, an address reserved for an endpoint whose `CreateEndpoint`
  then failed is retained and not released: retaining it is what lets
  a restart policy's next attempt claim the same address back instead of
  burning a second lease on the server, and a reservation with no
  endpoint reaches no `Leave`, which is the only path `on_stop`
  releases from. No DHCPRELEASE goes on the wire for it and the address
  is left to expire, exactly as any other host on the segment leaves
  one. `release_lease=on_remove` covers it in v2.2.0, by releasing from
  the retained record instead of from `Leave` (#984).
- `releases_sent` and `release_failures`, each stored per family and
  summed for the unsuffixed series. A release that put no message on the
  wire counts as a failure and names its reason in the plugin log; the
  address is then left to expire, which is what a `never` network does on
  every teardown (#962, PR #966).
- The DHCP library moves to its first tagged version, `dhcp-golib`
  v1.0.0, carrying the release-by-record support the option is built on
  (#962, PR #966).
- The release publishes the plugin to Docker Hub under a second name,
  `claymore666/docker-net-dhcp`, beside `claymore666/net-dhcp`. The
  signed manifest is copied into it, so the two Hub names carry one
  digest and one signature and a `cosign verify` against either is the
  same check. v2.0.0 and v2.1.0 were copied by hand; v2.1.1 is the
  first release the workflow publishes (#972, PR #982).

### Fixed

- `go.mod` declared `github.com/claymore666/docker-net-dhcp` with no
  `/v2`, so proxy.golang.org refused `v2.0.0-rc1`, `v2.0.0-rc2`,
  `v2.0.0-rc3`, `v2.0.0`, `v2.1.0-rc1` and `v2.1.0` with *module path
  must match major version*. `go get` and `go install` on the old path
  resolved v1.9.0. The module, its imports, the `-ldflags`
  build-identity target in the Makefile and the Dockerfile, and the
  coverage baseline now spell the `/v2` path.
  Those six tags stay unpublished: they carry cosign signatures and SLSA
  provenance for the commits they name, and a published tag is not
  moved. This release is the earliest version the module ecosystem can
  serve (#979, PR #981).
- Six GitHub Actions used by the release, CodeQL, Scorecard, Trivy and
  issue-labeller workflows move to their current pinned commits
  (PR #975).

### Deferred to v2.2.0

- `release_lease=on_remove`. Docker deletes an endpoint when its
  container stops, not when it is removed, so the value needs a timed
  release instead of a third call site. It is refused at `docker network
  create` in this release, with the reason in the message. It ships in
  v2.2.0, timed off the deadline already written into each lease record
  (#984).

## v2.1.0

The plugin now serves a DHCP IPAM driver beside its network driver, so a pinned
address works on a DHCP network and `docker network inspect` reports a populated
IPAM block. It also publishes which Docker Engine it runs on and refuses to
start below the measured minimum. The attach path reaches the container's
network namespace before it makes any Docker call.

Everything below is a change against v2.0.0.

### Upgrade notes

Required on every host before `docker plugin install`, unchanged since v1.5.0:

```bash
sudo mkdir -p /var/lib/net-dhcp
```

**The privilege prompt does not change.** No field `docker plugin upgrade`
prompts on has moved since v2.0.0, so the manifest-delta table in the v2.0.0
section below is still the list the daemon shows you. The manifest declares one
new interface type, `docker.ipamdriver/1.0`, which is what lets a network name
this plugin as its IPAM driver. The daemon does not prompt on it.

| what changed | what it does to you |
| --- | --- |
| An IPAM driver is served beside the network driver | `docker run --ip`, `docker network connect --ip` and Compose `ipv4_address` work on a network created with `--ipam-driver` naming this plugin, with or without `--subnet` |
| `--ipam-driver null` is unchanged | Existing networks keep working, their state files are byte-identical, and a v2.0 build still reads them |
| `ipvlan` is refused at `docker network create` in IPAM mode | Create ipvlan networks with `--ipam-driver null` (#949) |
| `-o ipv6=true` is refused at `docker network create` in IPAM mode | The IPAM endpoint path runs no DHCPv6 exchange (#960) |
| Two endpoints pinned to one `--mac-address` are refused at the second | A server files its lease per hardware address, so both endpoints would otherwise hold one address |
| The supported engine range is published and enforced | Docker Engine 20.10 or newer, measured; the plugin refuses to start below it |
| New Health and `/metrics` readings | `renewals_unanswered` with its `_v4` and `_v6` halves, `join_attach_completed`, `join_attach_under_1s`, `join_attach_1s_to_budget`, `join_attach_ms_max`, `sandbox_netns_propagation`, `sandbox_netns_init_mounts`, `engine_version`, `api_version`, `ifname_unsupported` |
| The lease-record lock refusal names its cause | A held lock and a filesystem without working locks read differently and have different remedies |

### New

- A DHCP IPAM driver beside the network driver. PoolID is address space plus
  masked prefix plus a fixed-order `--ipam-opt` suffix, so `docker network
  create` and the daemon-start replay derive one identity, and the binding
  lives in the network's state file at schema 2. An ACK for an address other
  than the one asked for fails the run, because libnetwork adopts whatever the
  driver returns (#110, PR #956).
- The supported Docker Engine range is measured and published. 20.10.24,
  23.0.6, 24.0.9, 25.0.5, 26.1.4, 27.5.1, 28.5.2 and 29.8.0 each pass the whole
  baseline in bridge, macvlan and ipvlan, and a weekly matrix re-measures it.
  Health and `/metrics` report `engine_version` and `api_version`, and
  `ifname_unsupported` counts the attaches where the engine ignored a requested
  interface name (#670, PR #954).
- `renewals_unanswered`, with its `_v4` and `_v6` halves: renewal requests the
  server did not answer while the client is still running and the lease is
  still held. On a 24-hour lease it moves about 7.5 hours before
  `dhcp_timeouts` does. Not healthy-affecting and not a check (#940, PR #948).
- The attach path is measurable. One `Attach completed` line per attach at
  `debug` with its phase breakdown, the four `join_attach_*` counters, and the
  `sandbox_netns_propagation` and `sandbox_netns_init_mounts` gauges that say
  which namespace route this host takes (#403, #417, PR #957).

### Fixed

- The attach made two Docker calls before it opened the container's network
  namespace. The attach runs in a goroutine `Join` does not wait for, and the
  daemon is inside `ContainerStart` for that same container while it runs, so
  every one of those calls could block for the length of a container start. The
  namespace and the link no longer need the daemon; one `ContainerInspect`
  follows, for the hostname (#417, PR #959).
- The lease-record lock refusal used one text for every errno. A held lock is
  cleared by disabling the tag that holds it and a mount without working locks
  is not cleared by disabling anything, so the message now reads the errno and
  names the action (#950, PR #953).
- The 2.0 suite ran red in three families on a stock GitHub-hosted runner while
  the same tree was green on the project's own pool (#942, PR #955).
- No required check built the documentation site, so a pull request could break
  the nav or a strict-mode link and stay green (#889, PR #951).
- A gate self-test took its temporary directory from `mktemp -d` without
  checking it, and `cd ""` succeeds, so a full filesystem made the self-test
  build its fixture in the checkout (#963, PR #964).
- The CI runner's root mount was private, so the nested daemon's per-sandbox
  mounts did not reach a plugin and every attach on the pool fell back to the
  container PID route (#417, PR #958).
- The documentation review against this milestone, page by page. The roadmap
  names every issue on each milestone, the pages printing engine 29.7.2 print
  the measured 29.8.0, and the count of counters carrying a `family` label
  reads eight where the text said seven (PR #967).
- Three further documentation corrections: the 2.0 line has run on a production
  host (PR #945), Dependabot targets `dev` (PR #946), and the roadmap no longer
  puts #218 on this milestone (PR #965).

### Deferred to v2.2.0

- IPv6 in IPAM mode: no v6 exchange, no v6 record, and a DUID that changes at
  every restart (#960).
- An attach that makes no Docker call at all. One `ContainerInspect` stays,
  because the DHCP client takes the hostname when it is constructed (#961).
- A network option to send DHCPRELEASE on remove or on stop (#962).
- IPv6 work on the v2.2.0 milestone, beyond the IPAM item above. Where a
  segment advertises managed DHCPv6 and the exchange yields no address, one
  verdict and one message cover both an offer that never arrived and a server
  refusal (#816); a segment advertising no managed DHCPv6 is not a failure and
  has had its own counter and message since v1.9.0. The gateway, DNS, MTU and
  routes are not taken from the advertisement (#821), and the advertisement is
  not parsed into a first-class event (#814): the plugin reads its three flags
  and nothing else. SLAAC is not something the plugin acquires (#818, #808),
  and there is no `ipv6_mode` option to choose between it and DHCPv6 (#817).
  Address lifetimes, withdrawal and renumbering (#819) and a server-initiated
  Reconfigure (#925) are not handled.

Two items these notes name carry no milestone: ipvlan in IPAM mode (#949), and
the opt-in deterministic MAC, which waits on moby/moby#52871 (#218).

## v2.0.0

Pre-releases of this version: `v2.0.0-rc1` (2026-09-05, IPv4 only),
`v2.0.0-rc2` (2026-09-09) and `v2.0.0-rc3` (2026-09-11).

Version 2.0 replaces the external DHCP client with a library written for this
plugin, `github.com/claymore666/dhcp-golib`, which handles IPv4 and IPv6. That
client was involved in a large share of the bugs closed on the 1.x line. The
plugin saw it only through its hook environment, so parts of the exchange
could not be observed or tested from inside the plugin. The library carries
its own tests, many of them driving a real DHCP server. The plugin's
integration suite runs against real DHCP servers on amd64 in CI and on arm64
hardware at each release candidate, covering address conflicts, plugin and
daemon restarts, and lease recovery. The 2.0 line has run in CI, and the
second release candidate ran on a production host from 2026-09-09 through a
lease renewal.

The plugin performs the DHCP exchange itself, through the Go library
`github.com/claymore666/dhcp-golib` v0.1.0, instead of driving an external
client process. The image contains no DHCP client and the plugin execs
nothing. Both families go through that library: `ipv6=true` works as it did
on 1.9.0, with the differences under **DHCPv6** below.

Everything below is a change against v1.9.0.

### Upgrade notes

Required on every host before `docker plugin install`, unchanged since v1.5.0:

```bash
sudo mkdir -p /var/lib/net-dhcp
```

The upgrade re-prompts for privileges, and you must approve it. The
plugin manifest now requests a fourth Linux capability, `CAP_NET_RAW`,
alongside `CAP_NET_ADMIN`, `CAP_SYS_ADMIN` and `CAP_SYS_PTRACE`. It is
requested because the plugin now opens the packet socket that carries the
DHCP exchange, which the external client used to open for it. `docker plugin
upgrade` shows the new list and waits; an unattended upgrade that does not
pass `--grant-all-permissions` stops there.

The capability the plugin can exercise does not change. Docker composes a
plugin's requested capabilities *additively* over the OCI default set, and
`CAP_NET_RAW` is already in that default set, so the effective capability set
of the plugin process is the same seventeen it was before. What changed is
the manifest, and therefore the prompt: the request is now honest about a
power the process already had. See `SECURITY.md`.

**The manifest delta against v1.9.0, field by field.** `docker plugin
upgrade` prompts on the *privilege* fields only, so the two halves of this
table are read differently: the first is what the prompt shows you, the
second is not prompted at all.

Every cell below is the full set for that field, not a description of how
it changed. `scripts/check-manifest-delta-table.sh` derived both columns
at release, the left from `v1.9.0:config.json` in git and the right from
the v2.0.0 manifest; it now checks the newest section's table instead. The
`prompted` column is not derived: which fields the daemon prompts on is a
property of Docker, not of this manifest.

| field | v1.9.0 | v2.0.0 | prompted |
| --- | --- | --- | --- |
| `linux.capabilities` | `CAP_NET_ADMIN`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_SYS_ADMIN`, `CAP_SYS_PTRACE` | **yes** |
| `network.type` | `host` | `host` | no change |
| `ipchost` | `false` | `false` | **yes**, when true |
| `pidhost` | `true` | `true` | no change |
| `mounts` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | `/var/run/docker.sock:bind`, `/var/lib/net-dhcp:rbind,rw`, `/var/run/docker:rbind,ro` | source only |
| `propagatedmount` | `(absent)` | `(absent)` | no change |
| `linux.devices` | `(absent)` | `(absent)` | no change |
| `linux.allowalldevices` | `false` | `false` | **yes**, when true |
| `env` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `STATE_DIR`, `OUTAGE_TICK`, `OUTAGE_GRACE`, `METRICS_ADDR` | `LOG_LEVEL`, `AWAIT_TIMEOUT`, `STATE_DIR`, `METRICS_ADDR`, `DOCKER_HOST` | no: a setting is not a privilege |

Read the `env` row against **Removed plugin settings** below: the delta
is one added and two removed, not one added. `OUTAGE_TICK` and
`OUTAGE_GRACE` are gone from the manifest, so `docker plugin set
OUTAGE_TICK=…` is refused by the daemon rather than accepted and ignored.

Nothing was dropped, and the measurement says why. 2.0 asks first
for the sandbox key the daemon publishes, so that a host where that works
can attach without the container's PID at all. Whether it works for an
attach depends on the host: the plugin's read-only `/var/run/docker` is a
bind mount taken when the plugin starts, so it receives the per-sandbox
namespace mounts the daemon makes afterwards only where the daemon's own
mount is linked to it. Where it is, the key route carries the attach. Where
it is private, the key is refused and `/proc/<pid>/ns/net` carries the attach
exactly as before. Recovery after a plugin restart takes the key route on
either host, because the sandbox is then older than the plugin process.
`pidhost` and `CAP_SYS_PTRACE` therefore stay, and would have
stayed regardless, because `resolv.conf` propagation enters the container's
*mount* namespace by PID and a mount namespace has no sandbox key.
`sandbox_key_entries`, `sandbox_key_entry_failures` and
`sandbox_pid_fallbacks` report which route your host is using, and
`sandbox_key_absent`, `sandbox_key_not_permitted`,
`sandbox_key_not_a_namespace`, `sandbox_key_wrong_ns_type` and
`sandbox_key_unavailable` say which
refusal it was, and the arms sum to `sandbox_key_entry_failures`. Where the
key route is refused the arm that rises is `sandbox_key_not_a_namespace`,
once per attach, and that is the expected state there: nothing is degraded,
the log line that accompanies it is at `debug`, and no action is indicated. A rise in
`sandbox_key_not_permitted` is the one to look at. It means the daemon
publishes sandbox keys somewhere this plugin does not accept, which a
non-default `--exec-root` does. It means a key that exists and was
refused: an endpoint no key was published for at all has its own arm,
`sandbox_key_absent`, so a rise in one is never the other.

**Removed plugin settings.**

| setting | why |
| --- | --- |
| `OUTAGE_TICK` | The outage watchdog it paced is gone. The DHCP client holds the lease and reports a failed attempt itself, so there is no cadence to tune |
| `OUTAGE_GRACE` | Same. It was the settling time the watchdog added on top of the lease lifetime |

Both are removed from `config.json`, so `docker plugin set OUTAGE_TICK=…` is
refused by the daemon rather than accepted and ignored.

**Removed health counters and `/metrics` series.** Each is removed from
`/Plugin.Health` and from `/metrics`. A JSON consumer reading a removed key
gets zero, not an error.

| counter | why |
| --- | --- |
| `lease_time_clamped` | Counted a lease lifetime clamped to a 24h watchdog deadline. Option 51's `0xFFFFFFFF` is now carried as an infinite lease rather than as 4294967295 seconds, so there is no overflow to clamp and no watchdog to clamp it for |
| `directives_refused` | Counted values dropped before being written into a generated client config file. No config file is generated |
| `mount_prep_failures` | Counted failed steps of a per-client private mount-namespace setup. There is no per-client state directory, so there is no mount to prepare |
| `address_conflict_probes` | Counted verdicts reached by the plugin's own datagram probe on the parent link. That probe is deleted; RFC 5227 runs inside the DHCP client now, and `acd_probes_sent` is what says whether the address was checked |
| `conflict_probe_failures` | Counted probes that could not reach a verdict, almost always because the parent carried no address on the leased subnet. An RFC 5227 probe does not need one, so the condition no longer exists. `acd_arp_send_failures` is the nearest thing that remains, and it means something narrower: the socket refused the send |
| `conflict_probe_stale_routes` | Counted temporary `/32` routes reclaimed from a probe cut short. The probe installed no routes at all now, so there is nothing to leak or reclaim |
| `conflict_probe_stale_addrs` | Counted borrowed link-local source addresses reclaimed from the parent NIC, for the same probe. Nothing is borrowed and nothing is left behind |

`address_conflicts` is split by family. The health document gains
`address_conflicts_v4` and `address_conflicts_v6`, and `address_conflicts`
becomes the sum of the two. On `/metrics` the unlabelled
`net_dhcp_address_conflicts_total` sample is gone: that series now carries
`family="ipv4"` and `family="ipv6"`, so a query naming it without a label
selects two samples where it selected one. The v4 half is RFC 5227 ARP and
`conflict_check` governs it. The v6 half is the container kernel's
Duplicate Address Detection (RFC 4862 §5.4), declined under RFC 9915
§18.2.8; no `acd_*` counter moves for it, and `conflict_check=off` does not
reach it. A DHCPv6 conflict on a running container is counted there and
logged with the RFC 4862 citation.

**DHCPv6.** `-o ipv6=true` does what it did on v1.9.0: every container on
the network gets a DHCPv6 lease alongside its DHCPv4 one, reported as
`GlobalIPv6Address`, renewed on its own timers, requested back after a
restart, and counted in the `*_v6` counters. It runs through the same
library as IPv4, with no external client process.
`docs/reference.md` has the full behaviour, including the segments that offer no DHCPv6
address; what follows is only what changed against v1.9.0.

| change | effect |
| --- | --- |
| DHCPv6 identity on **ipvlan** | **Each endpoint now has its own DUID**, minted from the endpoint id as a DUID-UUID (RFC 9915 §11.5). v1.9.0 derived the DUID from the MAC, and an ipvlan L2 slave inherits the parent's MAC, so every container on such a network presented one identity to the server. Bridge and macvlan are unchanged: still DUID-LL over the endpoint's own MAC (§11.4), byte for byte what 1.x sent |
| DHCPv6 identity storage | The DUID and IAID are **stored with the endpoint** rather than recomputed, so a plugin restart, container restart or upgrade presents the same client. Server-side reservations keyed on DUID stick across all three |
| Duplicate-address detection | **Runs in the client**, and the leased address is installed with the kernel's own check switched off (`nodad`). RFC 9915 §18.2.10.1 requires the client to do it; doing it twice cost the container a window in which the address was unusable, and took the address out of service outright on a link that echoes the probe back (RFC 7527 §4.1) |
| A duplicate on the segment | The client **declines the address and asks for another** (RFC 9915 §18.2.8), instead of installing an address the container cannot use. If the declined address was the one the endpoint asked for by preference, and a restarting container asks for the address it had, the second ask **drops the preference**, because a server that honours it (§18.2.1) hands back the address that was just declined and the endpoint never gets past it |
| How long a v6 acquisition may take | The v6 half has **its own budget**, derived from the protocol's own schedule: up to 13s of router discovery (RFC 4861 §6.3.7) plus the four-transmission Solicit schedule (RFC 9915 §18.2.1), 21.7s in all. On a dual-stack endpoint it also has **whatever is left of the 30 seconds the Docker daemon waits for the plugin to answer**, because the DHCPv4 half runs first and has already spent part of it. v1.9.0 spent `lease_timeout` on it, whose v4-derived 34s default outlives the daemon's wait, so a network with no DHCPv6 on it failed the container start rather than reporting the absence |
| A segment that offers SLAAC only | **Concluded as soon as the router says so.** An advertisement with neither the M nor the O flag set (RFC 4861 §4.2) says there is no DHCPv6 to wait for, so the v6 half ends in about a second instead of running the budget out. The endpoint comes up with its v4 lease and whatever address SLAAC gave it |
| The v6 resolver after a plugin restart | A resumed v6 lease **keeps the DNS servers and search list** it was granted (RFC 3646). The Reply to a Confirm carries a status and nothing else (RFC 9915 §18.2.13), so the answer comes from the stored record; on v1.9.0 a restart left the container without its v6 resolver until the next renewal |
| Endpoint recovery on **ipvlan** | Now works. An ipvlan L2 slave inherits the parent's MAC and cannot be given one of its own, so Docker reports no MAC for the endpoint and recovery refused every one of them on the empty string. The parent's address is read and inherited explicitly instead |
| Lease records on **ipvlan** | Keyed on the **endpoint**, not on the MAC, for IPv4 as well as IPv6. Every ipvlan endpoint on a network presents the same parent MAC, so one key covered all of them and a restarting container could resume, and install, a neighbour's address |
| `--ip6` / `Interface.AddressIPv6` on an endpoint | Still ignored, as on 1.x. A hint on the wire is not a promise, and nothing here would make one |
| `docker network create --ipv6` | Unchanged: Docker's own flag does not work with the null IPAM driver, and never did |

**Upgrading a network that already has `ipv6=true`: nothing to do.** The
stored record means the same thing here and endpoints on it get DHCPv6
leases as before. **On an ipvlan network each container gets new addresses
once**: a new IPv6 address because of the DUID change above, and a new
IPv4 address too, because its stored lease records are not found under the
per-endpoint key that replaces the shared parent MAC. Both stick from then
on; re-key any server-side v6 reservation on the new DUID. Bridge and
macvlan endpoints keep their addresses.

**Changed on the wire.** Each line names the v1.9.0 behaviour and 2.0's.

| behaviour | v1.9.0 | v2.0.0 |
| --- | --- | --- |
| Parameter request list (option 55) | The 16 codes 1, 2, 3, 6, 12, 15, 26, 28, 42, 66, 67, 100, 101, 119, 121, 252, asked for by name in the external client's config; the order it put them in was that client's business | The same 16 codes minus **12** (the host name is sent, not requested back) plus **33** (static routes), and the plugin controls the order: **121 first**, which RFC 3442 requires of a client that implements it |
| Legacy static routes (option 33) | Not requested and not honoured | Requested, and used when option 121 is absent or does not decode. Option 121 supersedes it when both arrive |
| Broadcast flag in the DHCP header | Set for **ipvlan only** | Set for **every mode**. The plugin's socket is a raw packet socket on an interface with no address yet, which is the condition RFC 2131 defines the flag for; clearing it works against servers that ignore the flag and hangs against servers that honour it |
| Initial-DISCOVER delay (RFC 2131 §4.4.1) | Whatever the external client did; not set or observed by the plugin | **None**, explicitly. The 1–10 second random delay is a rule for a fleet of hosts booting together; a container start is one client asking for one address. The library defaults to applying it and the plugin disables it, on both the acquisition and the renewal client |
| Retransmission schedule | The external client's; not set or observed by the plugin | RFC 2131 §4.1's worked example, set by the plugin: intervals of 4s, 8s, 16s, 32s to a 64s ceiling, ±1s of jitter on each, armed as each packet goes out, so retransmissions land at ~4s, ~12s, ~28s and ~60s after the first DISCOVER, and the fourth is followed by a restart of the exchange. The default `lease_timeout` funds one retransmission. It now also has to cover RFC 5227's probe window **and one conflict found inside it**, which is a DHCPDECLINE, RFC 2131 §3.1(5)'s mandatory ten-second restart delay, and a second acquisition, so it is **34s** where v1.9.0 had 10s. The value is derived from the two schedules |
| `dhcp_servers` / `dhcp_deny_servers` matching | Matched the **packet's source address**, so the lists did not work behind a DHCP relay (#111) | Matches the **server identifier (option 54)**, so the lists work behind a relay. Deny wins over allow; an allow list refuses a message that carries no server identifier at all; a deny list alone permits one |
| First-attempt budget floor for the `dhcp_servers` ladder | 3s per attempt, sized for a process spawn | Unchanged at 3s. The attempt no longer spawns a process, but the floor is a policy choice pinned by tests, not a measurement of the old cost |
| DHCPRELEASE | Never sent (v1.9.0, #800) | Never sent. Unchanged |

**Address conflict detection runs on every network, including the ones
you already have.** `conflict_check` defaults to `wait`, and a network
created before the option existed reads as `wait`. What that costs, and how
to opt out at create time, is under **RFC 5227 address conflict detection**
below.

Two more, both visible at upgrade time:

- **One binary per release.** The image built only `net-dhcp` and
  `dhcp-handler`; the handler was the hook the external client called back
  into, and it is gone. From this release the checksum list in
  `docs/verifying-releases.md` has one entry per platform, not two.
- **`/etc/resolv.conf` and the link MTU are still applied by the plugin**,
  over netlink and a `setns` into the container's mount namespace, exactly as
  before. Nothing about `propagate_dns`, `propagate_mtu`, `skip_routes`,
  `register_dns` or `audit_log` changes for an operator.

### New

**RFC 5227 address conflict detection (`conflict_check`).** The plugin
checks whether the address its DHCP server just leased is already in use on
the segment, and this is the release where that check
becomes real rather than best-effort. It is run by the DHCP client, as
RFC 5227 Address Conflict Detection, from inside the container's own
network namespace. The plugin no longer runs it from the parent link.

Two holes in the v1.6.0 probe close with it. The old check could only
look at the address a **new** endpoint was about to be handed, so a
conflict that started after the container was up was never seen; RFC 5227
§2.4 listens for the whole life of the lease. And the old check needed
the parent to carry an address on the leased subnet, because a host
answers an ordinary ARP request only if it can route a reply back to the
sender; a §2.1.1 Probe carries an all-zero sender address, which Linux
answers for any local target without consulting a route, so a bare parent
is no longer blind. A conflict now also produces a `DHCPDECLINE` (RFC
2131 §3.1(5)) and a fresh DISCOVER, which means **your DHCP server's log
is evidence**. It never was before.

It costs seconds, and `-o conflict_check=<mode>` says who pays them.

| mode | `docker run` | on a conflict |
| --- | --- | --- |
| `wait` (default) | Waits for §2.1 to clear the address: **4.0s best, 5.5s mean, 7.0s worst**, on top of the DHCP exchange | The container never comes up on the contested address. The client declines it and asks for another |
| `async` | Returns at the DHCPACK, with no added wait | The address of a **running** container changes, about **11s** after the conflict appears (MEASURED; ten of those are RFC 2131 §3.1(5)'s mandatory wait after the DHCPDECLINE, during which the container still holds the contested address). Connections on the old address are already broken for both hosts; `docker inspect` does not update (watch `lease_changed`) |
| `off` | Returns at the DHCPACK | Nothing inside the client detects it. No ARP is sent; `address_conflicts_v4` and `acd_conflicts_detected` move only for a conflict reported to the client from outside it, which nothing in the plugin does today, and `acd_probes_sent` stays where it was |

Any other value is refused at `docker network create`, with the three
names in the message. Networks created before this option existed read as
`wait`, so **an upgrade adds up to seven seconds to `docker run` on every
existing network**. Set `-o conflict_check=async` at create time if that
matters more than starting clean. The default `lease_timeout` grows with
it, from 10s to **34s**; see its entry in `docs/reference.md` for what
that buys and what it costs on a segment with no DHCP server.

`wait` is a rule about **acquiring** an address, not about keeping one.
Two paths deliberately do not wait:

- **A container joining a network it already has a lease on** (the
  resumed-lease path) runs the check in `async` even where the network
  says `wait`. Nothing is skipped: the same probes, the same §2.4
  listener and the same DHCPDECLINE. The address the container
  already holds is not held back while they run. Holding it back would
  add the probe window to every restart of every container, to re-check
  an address the previous run already cleared.
- **`-o validate_dhcp=true`'s preflight probe at `docker network
  create`** runs `off`. It is asking whether a DHCP server answers on
  this parent; the address it is offered is released immediately and
  never configured, so there is nothing for RFC 5227 to protect and no
  reason to spend the window inside an 8s budget.

`ignore_conflicts` is untouched and is not related: it is about another
Docker network on **this host** already owning the bridge you named,
before any lease exists.

Four counters are added, on `/Plugin.Health` and `/metrics`:
`acd_probes_sent` (read it before believing `address_conflicts_v4` is zero),
`acd_announcements_sent`, `acd_conflicts_detected` and
`acd_arp_send_failures`. `address_conflicts` keeps its name and keeps
flipping `healthy`. It is now the sum of `address_conflicts_v4` and
`address_conflicts_v6`, and the v4 half is fed by the DHCP client instead
of by the plugin's probe.

The health document says what is wrong, when it started, and where.
`/Plugin.Health` keeps every field it had. `healthy` is unchanged, with the same
latch, the same counters behind it and the same meaning, so a dashboard
that reads it needs no edit.

Beside it there is now a `status` of `pass`, `warn` or `fail` and a `checks`
object, in the shape of the IETF health-check draft
(`draft-inadarei-api-health-check`). **What to poll:** `status` answers "is
anything wrong", `checks` names which counter says so, and each check carries
a `time`, the moment that counter last moved, which answers "is it still
happening". That last question had no answer before: the flags latch, so a
fault an hour ago and a fault in progress produced the same document.
`fail` is exactly the set of counters that flips `healthy`, and the two are
never allowed to disagree; `warn` is the set the reference table tells you to
watch without calling it a fault, and it never touches `healthy`. Everything
else stays informational and is not a check.

The document also gains an `endpoints` array, one entry per attached
container, with its address, lease state, T1/T2/expiry as absolute times, the
server that granted the lease, the last lifecycle event and its time, the
`conflict_check` mode and where RFC 5227 has got to. It also gains
`version`, `commit` and `library`, which say exactly which binary answered. The same three are
labels on a new `net_dhcp_build_info` series with the value 1. A build made
outside the release pipeline reports `dev` and the commit it was built from.

Two deliberate departures from the draft, both stated in `docs/reference.md`:
the endpoint answers HTTP 200 for every status, because a latched flag would
otherwise make the socket look down for the life of the process, and the media
type stays `application/json`.

**`DOCKER_HOST`.** Empty by default, which keeps the mounted socket and
the behaviour every earlier release had. Point it at a read-only Docker API
proxy, a plain TCP endpoint on the host's loopback that the plugin reaches
through host networking, and the plugin loses nothing: it issues only `GET`
and `HEAD`, refuses anything else before sending it, and counts each refusal
as `docker_api_non_get_refusals`. The allowed paths, a worked example, and
why a proxy on its own unix socket is *not* reachable are in `SECURITY.md`.

### Fixed

IPv6 parity with v1.9.0 (#911) is listed under **DHCPv6** above; what an
operator sees there is the capability returning. Three repairs inside it are
defects of their own:

- DHCPv6 identity was derived from the MAC. An ipvlan L2 slave inherits the
  parent's MAC, so every container on such a network presented the same
  identity to the server and a reservation could not name one of them
  (#895).
- A fresh container and a restarted one took different DHCPv6 paths on the
  same network, so which client the server saw depended on the path (#820).
- A DHCPv6 conflict on a running container was counted in the same cell as
  an RFC 5227 ARP conflict and logged with the ARP citation, which points an
  operator at the wrong protocol. It is now the `address_conflicts_v6` half,
  with the RFC 4862 and RFC 9915 citations (#911).

The 2.0 chassis:

- Every netlink dump call site treated `ErrDumpInterrupted` as fatal. The
  kernel restarts a dump when a link is added or removed anywhere on the
  host and returns that sentinel together with a usable result, so an
  unrelated interface change could fail an endpoint operation (#802).
- The conflict-probe census compared two populations, one counted in the
  running process and one counted over every bind, so it could report that
  the ARP probe had never run for a lease a restarted plugin recovered
  (#881).
- Nothing established that a displaced DHCP client stops holding the
  interface. The client is a goroutine since 2.0, so the container's
  `AF_PACKET` sockets are read from inside its network namespace, and the
  interface carries exactly one DHCPv4 client after a displacement (#682).
- State files an older plugin left behind kept their old mode. `0600` is
  applied when the plugin writes a file and an upgrade writes nothing, so a
  `tombstones.json` from before v1.8.0 stayed `0644` for as long as the host
  ran, while the docs said the upgrade had tightened it. The plugin now
  sweeps `STATE_DIR` once at startup. It only removes access and never
  grants it, so a file an operator narrowed stays at least as narrow
  (#804).

Documentation:

- `README.md` and `docs/index.md` had no Requirements section, so the engine
  the suite runs on, the interface and API version the manifest declares,
  the state directory, the architectures and the privilege set were
  undocumented or buried. The minimum engine version is still not stated,
  because it has never been measured (#670), and the section says so (#672).

### Deferred to v2.1.0

- A standalone DHCP IPAM driver, so `docker inspect` reports the address the
  container holds after a lease change (#110).
- An opt-in deterministic MAC, for a stable lease across recreates (#218).

### Deferred to v2.2.0

- The rest of IPv6. An acquisition still reports a lease timeout where no
  exchange was possible (#816). The gateway, DNS, MTU and routes are not
  taken from the advertisement (#821), and the advertisement is not parsed
  into a first-class event (#814). SLAAC is not something the plugin
  acquires (#818, #808), there is no `ipv6_mode` option to choose between
  them (#817), and address lifetimes, withdrawal and renumbering (#819) and
  prefix delegation (#214) are later still.
- A server-initiated Reconfigure is not accepted (#925).
- Two DHCPv6 protocol options carry no milestone yet: Rapid Commit (#926)
  and temporary addresses (#927).

### Deferred to v2.3.0

- Host plumbing the plugin does not do: a bridge it creates and owns
  (#903), VLAN sub-interfaces off the parent (#902), macvlan and ipvlan
  sub-mode options (#905), and a link-local fallback when no DHCP server
  answers (#904).

## v1.9.0

IPv6 works on stateless, SLAAC-only and managed segments. The plugin no longer
sends DHCPRELEASE on any path. Every place the plugin refuses operator input is
now counted.

### Upgrade notes

Required on every host before `docker plugin install`, unchanged since v1.5.0:

```bash
sudo mkdir -p /var/lib/net-dhcp
```

**Behaviour changes.** These take effect on upgrade.

| change | effect |
| --- | --- |
| A container's address on stop, restart or removal | **Held until the lease expires.** No DHCPRELEASE is sent on any path, and the orphaned-lease sweep is gone (#800) |
| Log line for a client signalled before it ever bound | Was `Persistent client stopped before it ever held the lease; reclaiming it`. Now ends `the one-shot's lease is left to expire on the server`. Log alerts matching the old wording stop matching (#800) |
| `ipv6=true` on a segment offering no DHCPv6 address | **Containers start.** Endpoints on a stateless segment (RA "other configuration" flag only) or a SLAAC-only segment previously failed: no DHCPv6 address exists there by definition, the acquisition always timed out, and the timeout was fatal. The endpoint is now created without a v6 lease. The discriminator is the advertised managed-address flag, not how long the plugin waited — a segment advertising managed-address whose server then goes quiet is still a fatal error (#868) |
| Router Advertisements inside the container | **Processed by the container's kernel.** (Superseded in v2.2.0: the plugin reads them and the container's kernel is at `accept_ra=0`.) `dhcpcd` set `accept_ra=0` and `autoconf=0` on the interface it manages, and re-did it on every carrier acquisition, so no router discovery ran. DHCPv6 carries no router option, so the IPv6 default route lapsed and the address stopped being refreshed while on-link traffic kept working. The DHCPv6 client now runs with `accept_ra=2`, `autoconf=1` and `keep_addr_on_down=1` (#875) |
| A segment advertising a prefix with the A flag **and** running stateful DHCPv6 | **More than one global IPv6 address per container**: the DHCPv6 lease, plus one the kernel forms from the prefix, plus privacy addresses where the image's kernel enables them. (Superseded in v2.2.0: `autoconf=0` leaves such a container with the lease alone, which is the address `docker inspect` reports.) An outbound connection that does not bind explicitly selects its source per RFC 6724, which need not be the leased address `docker inspect` reports; a firewall, ACL or allowlist keyed on the leased address can see traffic from another. Mitigation: advertise the prefix with A=0, or bind explicitly (#875) |
| Stateless DHCPv6 replies | **Applied, not dropped.** A segment advertising "other configuration available" answers an information request with options and no address; those replies were discarded at two points. With `propagate_dns`, option 23 nameservers and option 24 search domain now reach the container (#815) |
| The `search` line in `resolv.conf` on a DHCPv6 lease | **Written.** The v6 branch mapped nameservers and not the search list, so a DHCPv6-only lease produced no `search` line. It now comes from option 24 (#815) |
| How a DHCP outage is first noticed | **The DHCP client reports it.** Dropping the `release` directive changed the event `dhcpcd` fires on a lapsed lease from `RELEASE` to `EXPIRE`, which the plugin counts. `dhcp_timeouts` rises at the lease deadline instead of one watchdog grace later, and the log carries a lease-failure record where it previously carried only a watchdog line. `dhcp_timeouts` is otherwise unchanged — same name, same labels. The deadline watchdog stays as the backstop; whether it still earns its place is #855 (#800) |

No setting controls release behaviour. A lease expires on the DHCP server's
schedule, and that schedule is the operator's to set there.

**Breaking for metrics scrapers and health checks.** Changes across the
`/metrics` surface, `/Plugin.Health` and the audit ledger:

| surface | before | after |
| --- | --- | --- |
| `/metrics` counter | `net_dhcp_lease_release_failures_total` (carrying `family="ipv4"` / `family="ipv6"`) | `net_dhcp_client_stop_failures_total`, same labels — same event, accurate name: a renewal client that did not shut down cleanly. It never meant a lease went unreleased, and now cannot |
| `/metrics` counter | `net_dhcp_orphaned_leases_released_total`, `net_dhcp_orphaned_lease_release_failures_total` | **Removed.** Nothing releases, so neither has a subject |
| `/Plugin.Health` keys | `lease_release_failures`, `lease_release_failures_v4`, `lease_release_failures_v6` | `client_stop_failures`, `client_stop_failures_v4`, `client_stop_failures_v6` |
| `/Plugin.Health` keys | `orphaned_leases_released`, `orphaned_lease_release_failures` | **Removed** |
| `leases.jsonl` kinds | `release`, `release_failed` | `stopped`, `stop_failed` |

Update dashboards and alerts before upgrading. A JSON consumer reading a
`/Plugin.Health` key that has been removed receives zero, not an error, so a
`jq`-over-the-socket check of the kind in `docs/reference.md` keeps reporting
healthy over a key that no longer exists.

### New

**IPv6 on the segment you actually have** (#868, #815, #875). Four changes, in
the order a container meets them:

- A DHCPv6 acquisition that produces nothing is no longer read as a failure by
  default. The discriminator is the router advertisement's managed-address
  flag, so "this segment has no DHCPv6 addresses" and "this segment has DHCPv6
  and the server went quiet" are two observations rather than two readings of
  one timeout (#868).
- The engine writes `disable_ipv6=1` on a sandbox interface whose endpoint has
  no IPv6 address — reachable only once the previous point stopped refusing
  those endpoints. Nothing IPv6 can arrive on such a link, so the plugin
  enables IPv6 on it before starting a DHCPv6 client (#868).
- Address-less DHCPv6 configuration replies become an event the plugin
  consumes instead of being dropped at two separate points (#815).
- The container's kernel is put in charge of router discovery and kept there
  for the life of the client, rather than only until `dhcpcd`'s next carrier
  event (#875).

`docs/reference.md` carries the full semantics, including the two bounds this
release does **not** close: after a carrier flap a container waits for the
router's next unsolicited advertisement before it regains a default route, and
an address the container's own kernel forms is not a stable identifier.

**Seven new health counters**, all also on `/metrics` with the `net_dhcp_`
prefix:

| counter | counts | from |
| --- | --- | --- |
| `dhcpv6_config_only` | stateless information replies received | #815 |
| `dhcpv6_not_offered` | endpoints started on a segment offering no DHCPv6 address | #868 |
| `dhcpv6_no_router_advert` | no advertisement arrived inside the budget | #868 |
| `router_advert_guard_failures` | steps of the advertisement guard that failed | #875 |
| `ipv6_link_enable_failures` | failures enabling IPv6 on the sandbox link | #868 |
| `directives_refused` | `dhcpcd` directives dropped because the value carried a control character — a `hostname`, `vendor_class` or `client_id` that never reached the server | #780 |
| `mount_prep_failures` | steps of a DHCP client's private mount-namespace preparation that failed | #780 |

None of the seven affects `healthy`; the five that do are unchanged. The
counted unit differs between them, and `docs/reference.md` states the unit per
counter.

### Fixed

IPv6 (#868, #815, #875) — listed under **New** above; the change an operator
sees is a capability rather than a repair.

Lease handling:

- The plugin sent DHCPRELEASE on stop, restart and removal, and swept for
  orphaned leases to release those too. A `docker stop` released an address
  that the `docker start` seconds later was about to ask for again, and the
  server was free to have given it away in between. Nothing releases now
  (#800).

Operator input the plugin refuses (#780) — each refusal is correct and each was
silent:

- A `dhcpcd` directive whose value carries a control character is dropped
  rather than written, because `dhcpcd.conf` has no quoting and the value would
  become a second directive. The lease is obtained without it and the plugin
  reports `healthy`.
- Steps of a DHCP client's mount-namespace preparation can fail without
  stopping the client. Two containers whose interface has the same name then
  collide on `dhcpcd`'s control socket, and the second client becomes a no-op
  that never renews.

CI gates that reported success over something they could not see:

- `staticcheck` never looked at the integration-tagged files, and reported a
  defect that was not there (#871).
- A required check named `test` ran a large set of gates that are not tests, so
  a gate failure and a test failure were one signal (#829).
- Two gates judged a narrower set than their own headers claimed (#832); the
  health-contract gate could not see a negated property (#826); the
  test-weakening gate could not see CI's own gate self-tests (#828); the
  label-taxonomy gate's queries had never executed under test (#840, #715).
- Nothing enforced action SHA-pinning, so a tag could have shipped (#831). The
  only barrier to fork code on the self-hosted runners was a web-UI toggle
  (#830).
- The install-verify set is now derived from the publish set, so a new registry
  cannot ship unverified (#833).
- The retention purge could delete an open pull request head's only evidence
  (#874, #837).
- The dispatch-pending ledger's framing left schedule-only workflows out of its
  domain (#846). A runner-image dispatch from any branch could repoint the CI
  pool's `:latest` (#812). The issue-reference gate was unsatisfiable for
  Dependabot, failing a required check on every dependency bump (#809).

Tests and harness:

- The `interface_name` acceptance test had never run and could not have passed
  (#841). The coverage baseline's cleanup arm had no observer, and its
  non-vacuity guard caught zero rather than incompleteness (#789, #791). The
  wiring gate's presence check stopped one level short of the wrapper (#790). A
  denied Kea reported only that it never became ready (#869).
- The integration gate ran over its design budget on a stale shard-balance
  table; the main suite is now five shards (#877).

Documentation:

- Two networks on one subnet cannot both attach, and nothing said so (#847).
  The starter-task promise in the README and its badge was false (#851). The
  `interface_name` upstream blocker was stale — the engine change is merged and
  waiting on a release (#822).

Base image: `libssl3` and `libcrypto3` pinned to 3.5.8-r0, clearing ten
OpenSSL advisories reported against the published image. The plugin does not
link OpenSSL, so no plugin code path was affected.

Dependencies: Go 1.27.0, `logrus` 1.10.1, and a GitHub Actions group bump.

### Deferred to v1.10.0

- The rest of IPv6. An acquisition still reports a lease timeout where no
  exchange was possible (#816). Fresh and restarted containers take different
  DHCPv6 paths on the same network (#820). The gateway, DNS, MTU and routes are
  not taken from the advertisement (#821). SLAAC is not something the plugin
  acquires (#818). Address lifetimes, withdrawal and renumbering (#819) and
  prefix delegation (#214) are later still.
- Sweeping `STATE_DIR` at startup, so an upgrade tightens the state files it
  finds rather than only the ones it writes (#804).
- The harness treats a netlink dump interruption as fatal, and two product
  sites share the hazard (#802).
- Whether the outage watchdog still earns its place now that `dhcpcd` reports a
  lapse directly (#855).
- What each `config.json` capability buys (#690), and whether a restricted
  socket proxy would serve the three read-only Docker API calls the plugin
  makes (#691). Both were listed under v1.8.0's "Deferred to v1.9.0" and
  neither was done.

## v1.8.0

A hardening release. Two external reviews of the code (#457/#699 security,
#726 lifecycle) plus a review of the CI gates (#732); all defects they found
are fixed here. New: per-network DHCP server selection, a Prometheus
`/metrics` endpoint, and durable plugin state.

### Upgrade notes

Required on every host before `docker plugin install`, unchanged since v1.5.0:

```bash
sudo mkdir -p /var/lib/net-dhcp
```

**Behaviour changes.** These take effect on upgrade:

| change | effect |
| --- | --- |
| Container hostname with a control character | dropped instead of written to `dhcpcd.conf`; the lease still proceeds |
| DHCP option 15, plus four other server-chosen string options | filtered, and truncated at the first space, before reaching `resolv.conf` |
| Plugin socket | `chmod`ed to `0600`; the plugin refuses to start if that fails |
| Attach whose container PID no longer belongs to that container | fails instead of proceeding |
| `propagate_mtu` with an option-26 MTU outside `[576, 65535]` | refused; the container link keeps its MTU |
| Option-51 lease lifetime longer than a year | 24h substituted **for the outage watchdog only**, counted as `lease_time_clamped`. Ordinary long leases are left as granted |
| Option-3 gateway that does not parse | dropped instead of applied (v1.7.1 installed `default dev ethX scope link`) |
| DHCP client left behind by a killed plugin | found and killed at startup, before recovery starts its replacement |
| State files and `leases.jsonl` under `/var/lib/net-dhcp` | created `0600`; reading them as a non-root user now needs `sudo`. **A file that already exists keeps its old mode until the plugin next writes it** — see below |

Reference digests differ from v1.7.1. Two `pkg/plugin` refactors are intended
to be behaviour-identical and are covered by the existing suite plus new unit
tests.

**Upgrading from v1.7.1 or older: tighten the existing state files by hand.**
`0600` is applied when the plugin *writes* a file, so an upgrade does not
retroactively tighten what it finds. `tombstones.json` in particular is only
rewritten when a tombstone is laid or consumed, which on a stable host can be
a long time — it was observed still at `0644` after a production upgrade to
v1.8.0. Once, per host:

```bash
sudo chmod 0600 /var/lib/net-dhcp/*.json /var/lib/net-dhcp/leases.jsonl
```

Making the plugin do this itself at startup is #804.

### New

**Per-network DHCP server selection** (#111, #669). Two network options, not
interchangeable:

- `dhcp_servers` — an *ordering*. Each server is tried in turn, restricted to
  that server; the first lease offered wins.
- `dhcp_deny_servers` — a *permission*. Never lease from these; everything
  else may answer.

Set both and the denial wins. The list is exhaustive: if none of the named
servers answers, the endpoint fails rather than accepting another server —
counted as `dhcp_server_policy_exhausted`, distinct from a DHCP timeout.
`dhcp_server_tier_fallbacks` counts a preferred server going quiet. The
preference ladder divides the existing `lease_timeout` budget, so `docker run`
does not get slower; raise `lease_timeout` to give each server more time.
Both options are **DHCPv4 only** (a v6 entry is rejected at
`docker network create`) and are **not supported behind a DHCP relay**.

**Prometheus `/metrics`** (#212, #651). Served on the plugin socket
unconditionally, rendered from the same snapshot as `/Plugin.Health`. Since
Prometheus cannot scrape a UNIX socket, an optional TCP listener:

```bash
docker plugin disable <plugin>
docker plugin set <plugin> METRICS_ADDR=127.0.0.1:9099
docker plugin enable <plugin>
```

Off by default. The plugin runs with `CAP_NET_ADMIN`, `CAP_SYS_ADMIN` and
`CAP_SYS_PTRACE` on host networking, so bind loopback or a management
interface, never `0.0.0.0`. The listener serves `/metrics` and nothing else — any other path is a
404, and no request can stop the plugin. A `METRICS_ADDR` that cannot be
bound (bad syntax, port in use) fails plugin **startup**, so you find out
at boot instead of from an empty dashboard.

Six counters carry a `family` label. Each has `_v4` and `_v6` fields in
`/Plugin.Health` and the unsuffixed counter is their sum, so the JSON total
will not equal the `family="ipv4"` series. `net_dhcp_build_info` carries
`instance_id`, so a restart appears as a new series rather than a silent
counter rewind. Per-endpoint and per-network labels are deliberately absent
(unbounded cardinality).

**Durable state** (#708, #724). Files under `/var/lib/net-dhcp` are now
fsynced, so they survive a power cut and not just a plugin kill. The
per-network options file carries a schema version, and a corrupt
`tombstones.json` is kept rather than discarded.

**New health counters**, including the v4 halves of the six `family`-labelled
counters, which were previously derived by subtraction (#730).

### Fixed

Security review (#457, indexed by #699):

- A container hostname reached the generated `dhcpcd.conf` unvalidated;
  a newline produced additional directives, letting one container present
  another's identity (#692, #694).
- Values from the DHCP server were validated for type but not range, and
  had no counters (#689, #700–#704, #762, #353).
- A container PID resolved through Docker was used after the check without
  being pinned to the task it was checked against (#688, #695).
- The plugin socket's root-only property was inherited from umask rather
  than enforced (#687, #705–#707, #709, #710).
- State files under `/var/lib/net-dhcp` were created `0644` on a host bind
  mount (#708).

Lifecycle review (#726) — ten faults; six (#720, #721, #722, #724, #727,
#728) are verified present in v1.7.1 and predate this cycle:

- A failed start could release a live container's address (#720).
- Address stability was lost on the first plugin restart: `rememberEndpoint`
  had both call sites on the `CreateEndpoint` path, so recovery recorded
  nothing and `DeleteEndpoint` laid no tombstone (#721).
- DHCP clients outlived a SIGKILLed plugin and could not be found afterwards,
  so recovery started a second client per endpoint with the same DUID and
  IAID (#722).
- Interface names were validated on the create path but not where they are
  used, and every endpoint handler re-reads the stored options (#727).
- An unparseable option 3 became an on-link default route (#728).
- A descriptor leak on the DNS-propagation hot path (#729).
- The v4 counter share was derived as `total - v6`; subtracting two
  independently updated counters can read below the previous scrape, which
  Prometheus treats as a reset (#730).
- Two counters had no observer at all (#731).
- Plus #723, #724.

Other:

- An ordinary `docker network rm` could increment `recovery_failed`, one of
  the counters that flips `healthy` to `false` (#648).
- Two DHCP clients could end up renewing one lease when a `Join` displaced a
  manager the recovery walk had already claimed (#679).
- Unit tests asserted against request structs written by hand rather than
  what the daemon actually sends (#644, #646).

CI gate review (#732): gates reporting success over input they had never
read. The coverage ratchet accepted a missing, empty or comments-only
baseline and now refuses a verdict at zero comparisons (#734, #735); four
gates judged a subject set they never fully read (#743); three matched
something narrower than their own header, one of them a required check whose
waiver matched the gate's own failure text (#758).

Internal: the tombstone store and the six phases of lease renewal are now
separable units with their own tests (#643); the arm64 lane runs a standing
self-hosted runner that registers once and reconnects on boot (#632).

### Deferred to v1.9.0

- #690 and #691 — what each `config.json` capability buys, and whether a
  restricted socket proxy would serve the three read-only Docker API calls
  the plugin makes. Both came out of the security review; neither is a defect.
- Two structural observations recorded in #726: the release invariant is
  decided at five sites in prose rather than by one predicate (#720), and a
  growing set of invariants is held by shell gates rather than by types.

### With thanks to

- **[@Dev9269](https://github.com/Dev9269)** — replacement text for
  `docs/internals.md`, describing the `interface_name` gate as the capability
  probe it is ([#675](https://github.com/claymore666/docker-net-dhcp/pull/675),
  on [#673](https://github.com/claymore666/docker-net-dhcp/issues/673)).


## v1.7.1

A documentation release. **No plugin change** — nothing in this release
touches the plugin source, its Dockerfile, or its dependencies, so the
reference digests in [Verifying
releases](https://claymore666.github.io/docker-net-dhcp/latest/verifying-releases/)
are unchanged from v1.7.0: the same source builds the same bytes, and
the release workflow checks that claim against the binaries it just
built. Upgrade if you want the tag to match the documentation you are
reading; there is no functional reason to.

### The arm64 instructions were incomplete

v1.7.0 introduced per-architecture tags (`:vX.Y.Z-arm64`), and the pages
carrying the `docker plugin install` line said so. Three places did not:

- **The mode guides.** *Bridge mode* and *macvlan / ipvlan modes* carry
  copy-pasteable `docker network create` commands and a Compose
  `driver:` — and never mentioned arm64. Both are linked from the quick
  starts for the one-time host setup, so a reader reaches them directly
  and copies a driver reference naming a plugin their host does not
  have. A network stores that exact string, so it fails at create time
  with nothing pointing at the tag.
- **The install-failure recovery.** The recovery for the most common
  install failure — the missing state directory — named the bare tag on
  every page, including the three that were otherwise correct.
- **The explanatory comments** carried a version number that the
  release tooling could not see or update, so they would have gone
  stale on this release with nothing reporting it. They now state the
  rule without a version.

If you run arm64: the `-arm64` tag replaces the bare one in **every**
snippet that names the image, not only the install line.

### `/Plugin.Health` documented the wrong healthy contract

The `healthy` field's own row in the driver reference listed three
counters that flip it to `false`. There are four — `address_conflicts`
has been one since v1.6.0, and the table's healthy-affecting column and
the At a glance summary both said so. Only the row an operator reads
first was wrong.

If you alert on `healthy`, nothing about your alerting changes: the
plugin's behaviour was always the documented four. What changes is that
the page now agrees with itself, and a CI gate fails if the two ever
part company again.

### Also

- The roadmap reported both upstream Docker Engine pull requests as
  awaiting review. The `interface_name` pass-through that Compose
  `interface_name` support depends on has since been **approved** and is
  milestoned for engine **29.8.0**.
- A duplicated sentence in *Verifying releases*, left over from the
  arm64 digest block.

## v1.7.0

The release that ships arm64, and closes the last of the lease-leak
cases from v1.6.0.

### The v1.5.0 precondition still applies

```bash
sudo mkdir -p /var/lib/net-dhcp
```

Unchanged since v1.5.0, and still required on every host before
`docker plugin install`. Docker does not create a missing bind source,
and skipping it leaves the plugin installed but disabled with an error
that does not say why. See the v1.5.0 notes below for recovery.

### arm64 is published

Every release now ships a native `linux/arm64` build alongside amd64.
The architecture is in the **tag**, because a Docker plugin cannot be
installed from a multi-architecture manifest list:

```bash
# amd64 (unchanged)
docker plugin install ghcr.io/claymore666/docker-net-dhcp:v1.7.0
# arm64
docker plugin install ghcr.io/claymore666/docker-net-dhcp:v1.7.0-arm64
```

`:latest-arm64` tracks the newest release the way `:latest` does. Both
architectures are signed, attested and carry SBOMs identically; the
arm64 artifacts are the `-arm64`-suffixed files on the release. The
suite is run natively on arm64 hardware for every release candidate —
not under emulation, which cannot run the DHCP client at all. 32-bit
ARM is not built.

### Two more lease leaks closed

v1.6.0 fixed the renewal client that was stopped before it ever bound.
Two neighbours of that case remained:

- **The client was killed by the stop signal before it bound.** The
  plugin read the exit status first, classified it as a failed release,
  skipped the reclaim, and answered the `docker` teardown with an error
  — for a shutdown in which nothing had actually failed. It is now
  judged by whether the client ever held the lease, which is the only
  thing that decides what is owed.
- **The IPv6 half of a dual-stack endpoint.** The v6 client had none of
  the v4 machinery: a never-bound v6 client was written to the audit
  ledger as *released*, and its address was leaked until the server
  expired it. Both families are now reclaimed, each with its own
  identity, and the ledger records only what the server actually saw —
  verified against the DHCP server's log, not against the plugin's
  counters. New health counter: `lease_release_failures_v6`, joining
  the per-family split of its neighbours.

### Also

- Two address-conflict probes running at the same time on a parent
  without an address of its own could unpick each other's temporary
  source address mid-probe (a kernel rule about secondary addresses,
  active in fresh network namespaces). Each probe's borrowed address is
  now standalone. A probe route that is *already* gone at cleanup is no
  longer logged as a failure to remove it — only a genuine failure is.
- Release verification: `docs/verifying-releases.md` covers the arm64
  artifacts, and the reference binary digests for both architectures
  are recorded there per release.

### CI and process (no user-visible change)

The hosted portability lane runs again on stock Ubuntu (it had been red
for two weeks on a missing DHCP server); merge bursts can no longer
leave a commit on `dev` with no integration verdict; the test harness
gives macvlan and ipvlan separate parent NICs and names the two lanes'
build directories in exactly one place; a queue-watchdog cancel that is
refused is retried and explained; and a `workflow_dispatch` against a
ref that is not this repository's is rejected before it can reach a
privileged runner.

## v1.6.0

The release that makes the plugin notice when something is wrong. Three
classes of silent failure — an address already in use, a lease nobody
hands back, and the plugin refusing its own operations — now report
themselves instead of looking healthy.

### The v1.5.0 precondition still applies

```bash
sudo mkdir -p /var/lib/net-dhcp
```

Unchanged since v1.5.0, and still required on every host before
`docker plugin install`. Docker does not create a missing bind source,
and skipping it leaves the plugin installed but disabled with an error
that does not say why. See the v1.5.0 notes below for recovery.

### An address that is already in use is now reported

The plugin accepted a lease for an address another device was already
holding, and nothing said so. The container started, `docker inspect`
showed an address, and every counter stayed at zero — because from the
DHCP server's point of view the lease was issued normally.

This was found in production, not in CI.

After each IPv4 lease the plugin now resolves the address on the parent
link and compares the answering MAC with the endpoint's. A reply from a
different MAC is a conflict: `address_conflicts` increments and
`healthy` goes false. The usual cause is a **statically configured**
host inside the DHCP pool range — it never asks the server for anything,
so the server cannot know the address is taken. Fix it at the server.

Two supporting counters exist because a detector that silently stops
running looks exactly like a clean segment:

- `address_conflict_probes` — probes that reached a verdict. Read this
  **before** believing `address_conflicts` is 0.
- `conflict_probe_failures` — probes that could not reach one. The
  common cause is a parent with no address on the leased subnet, which
  leaves the probe unable to get a reply back. Give the parent an
  on-subnet address and detection starts working.

**Known limit, by construction:** it cannot see another container on the
*same host* sharing the parent NIC. macvlan isolates a parent from its
own children, and that isolation is what lets the check tell a squatter
from your own endpoint.

### Leases are handed back instead of leaking

Two cases held an address upstream with nobody responsible for it: the
renewal client never started because the container was already gone, and
the renewal client started but was stopped before it ever bound. In
both, `dhcpcd` had nothing to release, exited cleanly, and the audit
ledger recorded a release the server never saw.

Both now hand the address back properly, and the ledger records what
actually happened. Short-lived containers (`docker run --rm`, a failed
start, a compose `up` that exits) no longer strand a lease until expiry.

### ipvlan networks work where they previously refused

- `validate_dhcp=true` on an ipvlan network built a **macvlan** probe
  link. A parent NIC cannot carry both kinds, so the probe was refused
  whenever an ipvlan container was already running on that NIC —
  `validate_dhcp` failing for a reason that had nothing to do with DHCP.
  The probe is now the same kind as the network's endpoints.
- The plugin's own operations on one parent — endpoint creation, the
  preflight probe, the lease reclaim — could refuse each other the same
  way. They now queue per parent instead, visible as `parent_link_waits`.

One mode per parent remains a kernel constraint; this is only about the
plugin no longer inflicting that error on itself.

### Also

- A conflict probe interrupted by a plugin stop left a route behind,
  and every later probe for that address failed until something removed
  it — so that address silently stopped being checked. The probe now
  reclaims the leftover (`conflict_probe_stale_routes`).
- The plugin can now see the sandbox network namespaces it was already
  trying to read, so "the container is gone" is reported as that rather
  than as a generic failure. New diagnostic: `sandbox_netns_visible`.
  Doing so adds one **read-only** bind mount of `/var/run/docker`, which
  `docker plugin install` lists among the permissions it asks you to
  grant. It is the parent of the namespace directory rather than the
  directory itself, because Docker does not create that directory until
  the first container starts — mounting it directly made the install
  fail on a host that had never run one.

### Architecture

Published images remain **linux/amd64**. Docker plugins cannot be
installed from a multi-architecture manifest list, so arm64 needs a tag
of its own; that is tracked in
[#507](https://github.com/claymore666/docker-net-dhcp/issues/507).

### With thanks to

- **[@snowyukitty](https://github.com/snowyukitty)** — taught the
  issue-state reconciler to read issue references from a pull request's
  **body**, not only its title, so a PR that names its issue only in the
  description is no longer invisible to it
  ([#553](https://github.com/claymore666/docker-net-dhcp/pull/553)).
- **[@sdjnmxd](https://github.com/sdjnmxd)** — reported that published
  manifest lists are uninstallable as Docker plugins, which is why arm64
  needs per-arch tags rather than a second platform on the same tag
  ([#507](https://github.com/claymore666/docker-net-dhcp/issues/507)).

## v1.5.0

The release that stops a plugin upgrade from erasing what the plugin
knows about your containers — and the one release you cannot install
without running a command first.

### ⚠️ Breaking — run this before you install or upgrade

```bash
sudo mkdir -p /var/lib/net-dhcp
```

v1.5.0 is the first release whose plugin manifest **bind-mounts
`STATE_DIR` from the host**. That is what makes plugin state survive an
upgrade, and it introduces a precondition earlier versions did not
have: **the directory must exist before the plugin is installed.**
Docker does not create a missing bind source. It is also a new
privilege at the interactive grant prompt — the manifest now requests
two bind mounts rather than one.

**If you skip it**, `docker plugin install` pulls the plugin, fails to
start it, and exits non-zero:

```text
Error response from daemon: failed to create task for container: ...
error mounting "/var/lib/net-dhcp" to rootfs at "/var/lib/net-dhcp":
bind mount source stat: no such file or directory
```

Nothing on disk is lost or corrupted, but you are left in a state the
error does not explain, and **the obvious next move does not work**:

| what you try | what Docker says |
|---|---|
| re-run the same `docker plugin install` | `plugin ... already exists` — no mention of the mount |
| `docker network create -d ...` | `plugin ... found but disabled` — no mention of why |

The install leaves the plugin **present but disabled**, so a second
install refuses before it ever re-attempts the mount. Recover with:

```bash
sudo mkdir -p /var/lib/net-dhcp
docker plugin enable ghcr.io/claymore666/docker-net-dhcp:v1.5.0
```

This bites hardest on the documented upgrade path, where the previous
version has already been removed by the time the new one is installed:
until you run those two lines the host has no working DHCP driver, with
networks removed and containers stopped. Every sequence above was
executed against Docker 26.1.5 rather than reasoned about (#494).

Two further consequences worth stating plainly:

- **Durability starts here.** An upgrade *onto* v1.5.0 still begins
  from nothing, because the old state was never on the host to carry
  across. The benefit applies to upgrades *after* this one.
- **Repointing `STATE_DIR` opts out.** A path other than the mounted
  one is inside the rootfs again, and is wiped by the next upgrade
  exactly as before.

### What changes for you

**You can read the plugin's log without digging into the plugin.**
Every line now also goes to the plugin's stdout, which dockerd captures
into the daemon log on the host:

```bash
sudo journalctl -u docker --since "2 hours ago" | grep net-dhcp
```

Until now the only copy lived in the plugin's own rootfs, which
`docker plugin rm` destroys — so the history disappeared at precisely
the moment an upgrade went wrong and you wanted to read it (#420).

**From your next upgrade on, the plugin stops forgetting your
containers.** Its record of which MAC and IP belonged to which endpoint
now lives on the host at `/var/lib/net-dhcp` rather than inside the
plugin. In practice: a container that comes back after an upgrade can
be handed the address it had, and `audit_log=true` produces one
continuous ledger instead of one that silently restarts at every
install. (Starting with the upgrade *after* this one — see the caveats
above.)

**Two new health counters** on `/Plugin.Health`:
`restart_link_up_waited` and `restart_link_up_timeouts`. v1.4.0 fixed a
`docker restart` that failed outright on macvlan and ipvlan by waiting
for the interface to come up, but gave you no way to see whether that
wait was happening on your host or how often it ran out of patience.
Now `curl` the plugin socket and look (#422).

**The macvlan / ipvlan quick start in the docs actually works.** The
`docker network create` line it published could not have worked as
written — anyone who copy-pasted it got an error rather than a network.
Fixed, and CI now rejects a broken driver string in the documentation
instead of publishing it (#460).

**Published artifacts name the right project.** The Go module path
still said `devplayer0`, so the binaries, the SBOM and the provenance
attestation all attributed themselves upstream. If you scan
dependencies or verify provenance, what you get back now matches the
repository you pulled from (#464).

**You can rebuild a release yourself and check it matches ours.** The
binaries reproduce byte-for-byte from the tag; the procedure is in
[Verifying releases](https://github.com/claymore666/docker-net-dhcp/blob/main/docs/verifying-releases.md#rebuilding-the-binaries-yourself),
and CI fails if reproducibility breaks. Every source file also carries
an SPDX licence and copyright header now (#456, #454).

**The documentation stopped sending you to empty paths.** Several
troubleshooting recipes read plugin state from inside the plugin
rootfs — which this release makes empty, because the data moved to the
host. A wrong path that returns nothing is indistinguishable from a
feature that does nothing, so those recipes read as broken features
(#489, #494).

### What does not change

No driver options added, removed or renamed. No change to how addresses
are requested, renewed or released, in any of the three modes. Existing
networks keep working against the tag they were created with. Apart
from the new state-directory mount, the plugin asks for exactly the
privileges it asked for in v1.4.0.

### The part you cannot see

About two thirds of this release went into the test suite and CI, with
no effect on the running plugin at all. What it buys you is indirect
but not nothing: the suite now runs a DHCP server whose lease timers it
controls, and checks the lease that **server** recorded rather than the
counter the plugin reports about itself.

That distinction is why it was worth doing. Every one of the six
defects v1.4.0 fixed was found by removing a timing crutch from a test,
and several of them — including a `docker restart` that failed on every
macvlan container — sat behind health counters reading green while the
feature did nothing. A plugin's own opinion of its health is not
evidence. Fewer defects of that shape should reach you.

## v1.4.0

A correctness release that started out as a speed release.

The work item was cutting the integration suite's wall clock. What it
found was that the suite was slow in places where the slowness was
load-bearing: every timing crutch removed turned out to be padding that
had been holding up behaviour the plugin did not actually have. Six
defects came out of it, one of them a `docker restart` that fails
outright on macvlan and is present in shipped releases including v1.3.5.

If you run macvlan or ipvlan, **upgrade for #408**. The two
address-collision defects (#408, #402) cannot occur in bridge mode — a
bridge port is not a macvlan child, so the kernel refusal behind them
has nothing to refuse. #406 is mode-independent and affects bridge
deployments equally.

No new driver options. No manifest changes. Existing networks keep
working unchanged. **One upgrade note:** the IPv4 client-id fix (#371)
changes what bridge and macvlan containers present as their DHCP
identity. On a server that keys reservations on MAC — the common case —
nothing moves. On a server that keys on option 61, each existing
container is seen as new once. Details in that entry below.

What changed:

- **`docker restart` could fail outright on macvlan** (#408). Restart
  re-applies the previous endpoint's MAC — that is what makes an IP
  survive a restart — while the previous endpoint's link can still
  exist on the parent. The kernel refuses to bring up a macvlan child
  whose MAC is already live on the parent, including the parent's own
  address, and the restart fails with `address already in use`. The
  plugin now waits for the departing link to release the address
  instead of failing on the first attempt.

  **Operator-visible consequence:** this is the fix most likely to
  matter to you. It presented as an intermittent `docker restart`
  failure with no obvious cause, more likely the faster the container
  stops — so a well-behaved container that handles `SIGTERM` promptly
  was *more* exposed than a sloppy one, which is why it survived so
  long.

- **A lease left behind by a fast restart was never released** (#370,
  #402). The reclaim path built a temporary link carrying the same MAC
  as the endpoint's live link and hit the same kernel refusal, so the
  release never ran: the address stayed leased until the server expired
  it, and the container came back on a different IP. Fixed for macvlan,
  and then again one step further in for ipvlan, where slaves share the
  parent MAC and the kernel enforces uniqueness by address instead.

- **An IPv4 address now survives a container restart on its own merits**
  (#371). IPv6 always survived one and IPv4 did not, and the asymmetry
  was the identity rather than the protocol: the v6 DUID/IAID is derived
  from the MAC, which the tombstone preserves, while the v4 option-61
  client-id was derived from Docker's endpoint ID, which Docker mints
  fresh on every restart. A returning container presented an identity
  the server had never seen, so its old address looked like somebody
  else's. It worked at all only because of the `DHCPRELEASE` sent on
  shutdown — which #370 showed is not dependable, and which can never be
  sent on `SIGKILL`, OOM, or power loss. Bridge and macvlan now use a
  MAC-derived client-id.

  ipvlan is deliberately excluded: L2 slaves inherit the parent's MAC by
  kernel design, so a MAC-derived id would be identical for every
  container on the network and they would all claim one lease. ipvlan
  keeps the endpoint-derived id and its restart fragility; #219 owns
  that case. An operator `client_id` override still wins in every mode.

  **Operator-visible consequence — read this before upgrading.** The
  client-id a container presents changes, so on bridge and macvlan a
  container may be seen as a new client once, on its first restart after
  the upgrade. Whether it actually moves depends on what your server
  keys on:

  - **Keys on MAC** (the common case, and how most home routers do
    reservations) — nothing changes. The MAC is preserved as before.
  - **Keys on option 61** — the container is unrecognised once and takes
    a new address. One-time, per container.

  ipvlan is unaffected, since its client-id is unchanged. If anything in
  your setup points at a container by address rather than by name, plan
  for it to move once on an option-61-keyed server.

- **A container that exits mid-attach is no longer counted as a plugin
  fault** (#373, #376, #383). Three separate paths counted an ordinary
  short-lived container, or a daemon that had not finished starting, as
  a failure and latched `healthy` false — enough to page an operator
  over a normal container exit. Benign cases now have their own
  counters, `join_aborted_container_gone` and
  `recovery_aborted_container_gone`, which deliberately do not affect
  `healthy`.

- **A Join no longer waits out its whole budget on a container that has
  already been removed** (#401). The attach path retried the daemon's
  "no such container" answer until the deadline, then reported a
  timeout — turning a container that had simply gone into something
  indistinguishable from a slow daemon.

- **Containers could be left with no renewal client when the daemon was
  busy** (#406). The attach asks Docker about the container it is
  attaching to — while Docker is still inside that container's start
  and does not answer. The Docker client's own 2-second timeout turned
  each request into a fast failure, five of which consumed the whole
  10-second attach budget, and the attach was abandoned. The container
  kept its address and nothing renewed the lease, so the address was
  eventually lost while the container was still running. Three to six
  containers per integration run.

  Two things were wrong and both are fixed. An attach cancelled because
  its own endpoint was leaving was counted as a fault — nothing is left
  without a renewal client when nothing is left — and now has its own
  counter, `join_aborted_endpoint_left`. And `AWAIT_TIMEOUT` no longer
  bounds the part of an attach spent waiting for the daemon: that is a
  statement about how long the plugin's own work may take, not about how
  long its caller may keep it waiting.

  **Operator-visible consequence:** new counter `join_attach_slow`
  reports attaches that needed the extra time. Not a fault — they
  succeeded — and a rising count means the daemon is holding containers
  longer, not that the plugin is degrading. `Leave` cancels an attach in
  progress, so a container going away during the wait does not delay its
  own teardown.

- **A run-wide floor on the health surface** (#377, #385). Per-test
  assertions only catch a fault that falls inside some test's own
  bracket. A run-wide floor catches one that no test bracketed,
  including faults raised during fixture setup, and says what it saw
  rather than printing an unqualified "clean". A counter the plugin
  never sent is no longer treated as a zero.

  The reason this is in a release note rather than left as an internal
  test detail: the counters reset when the plugin process does, and the
  suite restarts it, so the floor was judging the last ~12% of a run and
  reporting the other 88% as clean. Runs were passing with several
  containers left unrenewed. The verdict is now taken from the plugin's
  log, which spans the whole run, and a run with any such failure goes
  red. If you rely on `healthy` for alerting, note the same limitation
  applies on a real host: it is cumulative since the plugin started, not
  a statement about right now.

- **CI wall clock, which is where this began:** the integration gate on
  `dev` went from ~20 minutes to ~13, measured across the runs either
  side of the change (#367, #375, #390). The two
  integration suites run as concurrent jobs, the privileged
  concurrency group is scoped per ref so unrelated PRs stop queueing
  behind each other, and test containers get an init PID 1 so teardown
  stops burning `docker stop`'s full 10-second grace on every
  container.

- **Process:** a PR checklist item now asks explicitly whether an
  existing test was weakened to make the change pass (#413, #414). The
  opt-out helper removed in this cycle had been concealing #402 and
  #408 for months behind an accurate comment describing exactly what it
  did — which is the argument for a check that fails rather than prose
  that decays.

## v1.3.5

A patch release whose headline is an observability defect: a DHCP
server outage was **invisible** on a bound endpoint. `dhcp_timeouts`
never moved, so the one counter meant to expose a dead DHCP server
stayed at zero for the entire outage. Also adds persistent host-bridge
setup guidance, which the bridge-mode walkthrough had been missing
since the fork began. No new driver options, no manifest changes;
existing networks keep working unchanged.

What changed:

- **A DHCP server outage never reached `dhcp_timeouts`** (#353). The
  outage watchdog only counted while a client was in its "acquiring"
  state, and nothing ever put a *bound* client back into it. The
  premise was that `dhcpcd` fires a lease-loss hook when a lease
  lapses; under `--noconfigure`, which this plugin always uses, it
  does not — a lapsed lease is reported as `RELEASE`, which is
  indistinguishable from the one a graceful stop emits and therefore
  cannot be counted as a failure. So for every endpoint that had
  successfully bound, a server outage produced no counter movement and
  no log line, for as long as it lasted. Detection is now derived
  rather than awaited: each bind and renew records the lease lifetime
  the server granted, and the watchdog reports an outage once
  `lease + grace` has passed with nothing heard.

  **Operator-visible consequence:** detection is not immediate, and
  cannot be. A valid lease means a working address, so an outage is
  only provable once that lease would have run out — on a 24-hour
  lease, up to ~24 hours. A client that never binds at all is still
  reported within `OUTAGE_GRACE`. If you alert on `dhcp_timeouts`,
  it now moves where it previously never would; alerts calibrated
  against the old (silent) behaviour will start firing correctly.

- **New settings `OUTAGE_TICK` and `OUTAGE_GRACE`** (#278), defaulting
  to `30s` and `25s` — the watchdog's re-check period and the settling
  time added on top of the lease before an outage is called. Most
  deployments should leave them alone. `OUTAGE_GRACE` must stay above
  the time a healthy client needs to acquire its first lease; below
  that, ordinary container start-up is reported as an outage. The
  plugin logs a warning at startup whenever either is overridden.

- **Shutdown and attach races closed** (#338, #324). Paths that #330
  left as heuristics are now deterministic, and a new
  `displaced_stops` counter records attaches that found a manager
  already registered for the same endpoint and stopped it — a few are
  normal after a plugin restart; a steady climb alongside
  `recovered_ok` means a container is in a restart loop.

- **Bridge mode: the host bridge now has persistent setup guidance**
  (#352). The walkthrough gave only imperative `ip link` commands, so
  the bridge was lost on the next reboot — and the failure presents
  confusingly, because `docker network create` still succeeds and only
  container attach breaks. There are now complete stanzas for
  ifupdown, netplan, systemd-networkd and NetworkManager, a prominent
  warning that the host's own address moves to the bridge (applying it
  over SSH with the NIC still configured drops the connection and does
  not give it back), firewall-rule persistence, and why STP must stay
  off — with STP on, every container `veth` waits out two forwarding
  delays before it forwards, which breaks the container's DHCP while
  leaving the host's own lease untouched. Three of the four recipes are
  verified end-to-end through a real reboot by
  `scripts/verify-bridge-boot.sh`; the NetworkManager one is
  documented as unusable on Ubuntu, where netplan owns ethernet.

Also in this release: the failure-injection suite now proves the
failure it injects rather than passing on a technicality (#278), and
the documentation was restructured by audience with an at-a-glance
option index (#345, #344, #343).

## v1.3.4

A patch release fixing three lease-lifecycle defects, one of which
broke DHCP renewal outright whenever two containers shared an
interface name — the ordinary case for anything using the default
`eth0`. No new options, no manifest changes; existing networks keep
working unchanged.

What changed:

- **Lease events could be lost between the client and the plugin**
  (#332). The one-shot `dhcpcd` reports each lease over a FIFO. The
  goroutine that reaped the exited client closed that FIFO
  immediately, racing the goroutine still reading a `bound` event
  sitting in the kernel pipe buffer. Under CPU load — a multi-service
  `docker compose up` is the realistic trigger — the event was lost
  about 4% of the time per acquisition (0% on an idle host), and the
  container failed to start with `dhcpcd did not output a lease` even
  though the server had granted one. The FIFO now has a dedicated
  keep-alive writer: the reaper closes only the writer, and the reader
  drains to a natural EOF, so the event cannot be dropped.
- **`lease_timeout` is now a retry budget** (#332). Transient
  acquisition failures are retried within it (500 ms plus jitter
  between attempts) instead of aborting the container start on the
  first one. Permanent failures — a missing interface, a malformed
  option — still fail immediately rather than burning the whole
  budget, and the error chain is preserved, so the existing 502
  mapping, probe diagnostics, and stderr tails are unchanged. Reaching
  the timeout now means the exchange genuinely never succeeded.
- **Two containers on the same interface name broke each other's
  renewals** (#332). `dhcpcd` keys both its state directory *and* its
  runtime directory (pidfile, control socket) by interface name, with
  no runtime override for either. The plugin isolated only the state
  directory, so with two containers both on `eth0` the second client
  found the first's control socket, forwarded its arguments to that
  process and exited 0 — silently, with status 0 — without ever
  running a client of its own. Its lease was then never renewed and
  never released, while the first client reloaded the wrong
  configuration. Both directories are now shadowed by a private
  `tmpfs` in each client's own mount namespace. A new integration test
  runs two containers past their renewal deadline and asserts each
  gets its own ACKs; it fails on the pre-fix code.
- **Concurrency and shutdown audit** (#332). Also fixed in the same
  pass: two drain races where a `Start`/`Stop` error path closed the
  netns and netlink handles while an event consumer was still live;
  a failed start's late cleanup that could evict a newer healthy
  manager from the registry (removal is now identity-checked); a
  displaced manager left running when `Join` arrived over a recovered
  endpoint; `Plugin.Close` now closes the HTTP server before draining
  managers, so a `Join` arriving during shutdown cannot leak an
  unstopped client; bridge-mode `DeleteEndpoint` tolerates an
  already-vanished veth, matching macvlan; `interface not found` exits
  are treated as terminal instead of retried; and `Finish` without a
  preceding `Start` no longer panics.
- **Goroutine and file-descriptor leak per DHCP client** (#332). The
  logrus writer pipes wired to the client's stdout and stderr were
  never closed, leaking two goroutines and a pipe pair per run. The
  `SIGHUP` log-reopen path also swapped the logger's output without
  logrus's mutex — a data race that could close the writer under an
  active write; it uses `SetOutput` now.
- Documentation: `docs/internals.md` now describes both directories
  the private mount namespace shadows and why the runtime one matters,
  and the `lease_timeout` entries in the reference and macvlan/ipvlan
  docs describe the retry semantics. The contribution requirements in
  the README now state the project's authorship rule, which has been a
  required CI check since #335/#336 but was documented nowhere (#335).
- CI and dependencies: the `govulncheck` gate now rejects an
  inconclusive scan instead of passing on a verdict-less report, and
  the stale `GO-2026-5746` allowlist entry is dropped now that it is
  no longer reported (#333); dependency bumps for the Go toolchain
  image, `golang.org/x/sys`, and eight pinned GitHub Actions (#326,
  #327, #331).

Thanks to **@jridgewell** for reporting the `dhcpcd did not output a
lease` failures (#325) and for the initial retry patch — the retry
behaviour above is that idea, reworked to keep permanent failures
fast and the error chain intact.

## v1.3.3

A patch release fixing a bug as old as the fork: containers running as
a **non-root user** never got a working renewal client.

What changed:

- **Persistent DHCP client now starts for non-root containers** (#317).
  The client enters the container's network namespace via
  `/proc/<pid>/ns/net`, which the kernel guards with a ptrace check:
  the opener must share the container's uid or hold `CAP_SYS_PTRACE`.
  The plugin manifest granted neither for non-root containers, so any
  service with a Dockerfile `USER` (or compose `user:`) kept its
  initial lease but was silently never renewed and never released —
  addresses leaked server-side on every recreate, and per-endpoint
  `ip=` requests for a previous address were declined while its stale
  lease lived. The manifest now requests `CAP_SYS_PTRACE`; **the fix
  takes effect on plugin (re-)install** (a `docker plugin upgrade` or
  the remove-and-recreate flow — see the Upgrade section of the
  reference).
- **New `join_start_failures` health counter** (#317). A persistent-
  client start failure at attach time now flips `/Plugin.Health` to
  unhealthy instead of hiding in the plugin's log file. The underlying
  await errors also carry their real cause now (the EACCES above
  spent weeks disguised as `context deadline exceeded`).
- Housekeeping: the Go Report Card badge is gone — goreportcard.com is
  end-of-life; staticcheck/gofmt remain required CI gates (#318).

## v1.3.2

A CI-only patch release: the plugin's runtime code is identical to
v1.3.1 — no functional changes, no new options, no manifest changes.
Published so the version tag, docs pins, and CI behaviour stay in
lockstep.

What changed:

- **The integration suite skips runs that add no signal** (#311, #312).
  Two event shapes previously held the serialized privileged CI slot
  for ~22 minutes each without exercising anything: PRs whose diff
  touches nothing but `*.md`, and post-merge pushes whose source tree
  is byte-identical to a tree that already passed the suite (the PR's
  own pre-merge run). An in-job gate now detects both and exits in
  seconds — the required check still reports, so nothing gets stuck
  waiting on a workflow that never triggers. The gate fails open: any
  API error or ambiguity runs the full suite. Any code, script,
  workflow, or Dockerfile change is unaffected and always runs
  everything.

## v1.3.1

A patch release: one bug fix in the `validate_dhcp` pre-flight probe,
plus test-pipeline hardening. No new features, no manifest changes, no
new options.

What changed:

- **`validate_dhcp` no longer misreports live DHCP servers as
  unreachable on slow hosts** (#307). The probe's time budget assumed
  sub-second client startup; on slower or virtualized hosts (SBCs, NAS
  boxes, nested Docker), dhcpcd startup plus one lost-and-retransmitted
  DISCOVER could exceed it, failing `docker network create -o
  validate_dhcp=true` against a perfectly working server. The budget is
  now sized for that worst case (5s → 8s). Successful probes are
  unaffected (they return as soon as the lease lands, typically 1–2s);
  only the genuine-failure path reports ~3s later. The error message now
  reads `no DHCP OFFER on <parent> within 8s`.
- **CI: privileged integration and coverage jobs are serialized**
  (#296). Parallel runs on the shared runner host stretched
  DHCP-timing-sensitive tests past their budgets; a shared concurrency
  group restores one-at-a-time execution.
- **Coverage floors reconciled and ratcheted** (#303, #305). Two
  per-package coverage floors were stale carry-overs from the pre-dhcpcd
  client (one 25 points below what the suite delivers), leaving room for
  silent regressions; floors now match measured reality. New unit tests
  cover the state-persistence failure paths (temp-file creation and
  atomic-rename errors), raising and re-pinning the plugin package
  floor.
- **CI workflow audit** (#207). All workflows reconfirmed as earning
  their keep; a stale comment misdescribing the coverage workflow's
  fork-trigger security posture was corrected.

## v1.3.0

A feature release that builds new DHCP capabilities on the dhcpcd client
shipped in v1.2.0: opt-in dynamic-DNS registration, classless static
routes, and more captured DHCP options.
The plugin manifest is unchanged; all new behaviour is opt-in except the
classless-routes default (see the compatibility note below).

What changed:

- **Opt-in dynamic-DNS registration** (#261). New `-o register_dns=true`
  sends the DHCP FQDN option (81 on v4 / 39 on v6) built from the container
  hostname, asking the server to register forward (A/AAAA) + reverse (PTR)
  DNS. Best-effort and advisory — many consumer routers ignore option 81 —
  and off by default, since DDNS registration is a network-policy decision.
- **Classless static routes** (#260). DHCPv4 option 121 (RFC 3442, plus the
  legacy option 33 and MS option 249 encodings) is now honored: routes the
  server pushes are programmed into the container at `Join`. `-o
  skip_routes=true` suppresses them along with parent route-copying.
- **More captured DHCP options** (#262). The observe-only log line now also
  surfaces WPAD (option 252) and timezone (options 100/101 and legacy
  option 2), alongside the existing NTP / TFTP / boot-file fields.
- **Supply chain**: the image `:latest` tag is now a crane retag of the
  signed version digest rather than a separate unsigned rebuild (#267), so
  `:latest` and the matching `vX.Y.Z` share one signed digest. The docs
  toolchain in the Pages workflow is hash-pinned (#268).
- **Project**: the internal DHCP packages were renamed off their busybox
  origins (`pkg/udhcpc` → `pkg/dhcp`, `cmd/udhcpc-handler` →
  `cmd/dhcp-handler`, #245), and the integration suite gained a per-test
  timing summary plus several runtime cuts (#253, #254, #255, #276).

Operator-visible compatibility: classless static routes (option 121) are
honored **by default** (`skip_routes` defaults to `false`). If your DHCP
server pushes option-121 routes, containers will pick them up after the
upgrade where previously they were ignored; set `-o skip_routes=true` to
keep the old behaviour. The other new feature (`register_dns`) is off by
default — no action is required to upgrade from v1.2.x.

## v1.2.0

A DHCP-client modernization release. The plugin's DHCP client changes
from BusyBox `udhcpc`/`udhcpc6` to **`dhcpcd`**, run observe-only
(`--noconfigure`) so the plugin keeps sole ownership of interface
configuration. This unblocks DHCPv6 feature parity and adds per-family
observability. **Driver options and the plugin manifest are unchanged**;
bridge / macvlan / ipvlan UX is identical to v1.1.x.

What changed:

- **dhcpcd replaces busybox udhcpc/udhcpc6** (#152). The DHCPv6 IA is now
  unified across the one-shot acquisition and the persistent client (both
  present an identical DUID-LL + IAID derived from the endpoint's stable
  MAC), so the **Docker-visible IPv6 address is renewed** instead of being
  acquired once and left to expire.
- **Requested/preferred IPv6 address** (#213): a recorded or
  `--ip6` / `AddressIPv6`-requested address is surfaced to the DHCPv6
  client as an IA_NA preferred-address hint, and carried across restarts
  in the tombstone — the v6 counterpart of the existing v4 behaviour.
- **Per-family health counters** (#212): `lease_changed_v6`,
  `leases_obtained_v6`, `leases_renewed_v6`, `dhcp_timeouts_v6`,
  `naks_received_v6` on `/Plugin.Health`. The un-suffixed counters remain
  v4+v6 totals, so the v4 share is the aggregate minus its `*_v6`.
- **ipvlan DHCP broadcast** (#243): the broadcast flag is now actually
  emitted for ipvlan-L2 initial acquisition (where slaves share the parent
  MAC). The dhcpcd port had declared the option but dropped it — a
  regression vs v1.1.x, fixed before release.
- **Robustness**: dhcpcd's interface-setup sysctl writes now succeed on
  hosts where the plugin's `/proc/sys` is read-only (#247), and network
  IDs are validated before they reach state-file paths (#232,
  path-injection hardening).
- **Project**: a versioned documentation site (#133), governance /
  code-of-conduct / security-assurance docs (#216), a Trivy rootfs CVE
  scan and an opt-in hosted CI cross-check lane (#143, #238), and an
  automated release version-pin bump with a consistency gate (#251).

Operator-visible compatibility: the v4 client-id is still sent with the
type-0 ("opaque") prefix the busybox path used, so existing DHCP server
reservations keyed on it keep matching after the upgrade. No action is
required to upgrade from v1.1.x.

## v1.1.1

A compliance and project-hygiene release. **There are no functional
plugin changes** — bridge / macvlan / ipvlan behaviour, every driver
option, and the on-disk and `/Plugin.Health` surfaces are identical to
v1.1.0; the published image is functionally the same (a new digest, as
expected for a new tag). What changed:

- **OpenSSF Best Practices passing badge** earned and added to the
  README ([project 13229](https://www.bestpractices.dev/projects/13229)).
- **OpenSSF Scorecard Branch-Protection** is now evaluable: the Scorecard
  workflow is given a read-only, single-repo token so the check can read
  branch-protection settings (it previously scored as inconclusive). With
  this and the badge, all three previously-open Scorecard checks resolve.
- **Contributing documentation**: a `Contributing` section in the README
  covering how to report issues, the pull-request flow and required CI
  checks, the coding standard, and the tests-with-changes policy.
- **Issue and pull-request templates**: structured bug-report and
  feature-request forms (with a private security-advisory link) and a PR
  checklist.
- Maintainer-facing: the release runbook now documents post-release
  branch cleanup, and the repository auto-deletes merged PR branches.

## v1.1.0

A security, supply-chain, and toolchain-maintenance release. **There are
no functional plugin changes** — bridge / macvlan / ipvlan behaviour,
every driver option, and the on-disk and `/Plugin.Health` surfaces are
identical to v1.0.0. A network created against v1.0.0 behaves exactly the
same on v1.1.0; what changed is how the artifacts are built, signed, and
verified, and the security posture of the CI that produces them. This
release takes the project's OpenSSF Scorecard to a clean sheet.

### Supply chain & release integrity

- **Signed images** — published plugin images are now signed with cosign
  (keyless / Sigstore) by digest, on both GHCR and Docker Hub (#173).
- **Build provenance** — SLSA build-provenance attestations for the image
  and for every release artifact, verifiable with `gh attestation verify`
  (#173).
- **SBOM** — an SBOM in both SPDX and CycloneDX formats is generated over
  the plugin rootfs and attached to each release (#174).
- **Signed checksums & tags** — the release `checksums.txt` manifest is
  cosign-signed so a single signature covers every attached artifact, and
  release tags are now GPG/SSH-signed (#163, #175).
- Each GitHub Release now carries copy-pasteable verification commands
  under *Verifying the signed artifacts*; the README has a short-form
  [Verifying releases](README.md#verifying-releases) section.

### CI security hardening

- **CodeQL** advanced setup analysing Go (the primary language, previously
  unscanned) and the Actions workflows, wired in as a required check
  (#170).
- **Dependency Review** action blocks PRs that introduce high-severity
  vulnerable dependencies at review time (#171).
- **GitHub security toggles** — Dependabot security updates, secret-scanning
  push protection, and private vulnerability reporting are enabled; the
  Dependabot and CodeQL checks are required on `dev`/`main` (#172).
- **Native fuzzing** — Go fuzz targets over the untrusted DHCP-response
  parsers (the env-var event path and the handler-pipe JSON decoder) run
  time-boxed on every PR and satisfy Scorecard's Fuzzing check (#162).
- **Scorecard to 10** — all GitHub Actions and container images are
  SHA-pinned, workflow tokens are scoped to least privilege, and the
  remaining OSV advisories were triaged (unreachable client-library
  findings dismissed with rationale; migration off the frozen
  `github.com/docker/docker` module tracked separately) (#159, #160,
  #161).

### Toolchain & CI fixes

- **Go 1.26.4** across the runner image, `go.mod`, the plugin Dockerfile,
  and all workflow toolchains; actionlint bumped to v1.7.12 (#177).
- **Runner image honors `HTTP(S)_PROXY`** for the nested plugin docker
  build behind a forced-egress proxy (#181).
- **`check-apk-pins.sh` false positive fixed** — `apk policy` emits
  candidate versions with a trailing colon, which the drift check now
  strips before comparing, so current pins are no longer flagged as
  drifted; a table-driven self-test guards the regression (#169).
- **actionlint determinism** — shellcheck is pinned in the actionlint job
  so a hosted-image bump can't silently redden unrelated PRs; the SC1003
  false-positive in the cosign block was resolved (#183).
- Earlier in the cycle, the nested-dockerd `plugin disable/enable`
  failure on the ephemeral CI runner (cgroup.kill `EOPNOTSUPP`) and the
  Scorecard badge were addressed (#158, #176).

## v1.0.0

The 1.0 milestone: the fork's quality infrastructure is now mechanical
(coverage ratchet, failure-injection suite, option-docs drift gate,
dependency automation, supply-chain scanning), runtime failure
behaviour is asserted rather than assumed, DHCPv6 gets its first test
coverage — which immediately found and fixed real bugs — and the
audit/observability surface grew. No breaking changes; bridge-mode
defaults and all existing options are unchanged.

### New features

- **`audit_log=true` driver option (#109)** — append-only lease ledger
  (`STATE_DIR/leases.jsonl`, one JSON object per line: timestamp, kind
  `bound`/`renew`/`release`/`release_failed`, network, endpoint,
  container, hostname, IP, MAC). Answers "which IP did this container
  hold last Tuesday?" without DHCP-server-log archaeology. Rotated at
  16 MB / 30 days, one rotated generation kept (≤ ~32 MB). Off by
  default (privacy: container↔IP correlation on disk). Append failures
  bump the new `ledger_write_failures` health counter and never affect
  lease handling.
- **`interface_name` support, plugin side (#125)** — the
  `com.docker.network.endpoint.ifname` endpoint option (Compose
  `services.*.networks.*.interface_name`, engine 28+) is validated and
  honored: the plugin returns the requested name as `DstName` in its
  Join response; kernel-invalid names fail the attach with a clear
  error. **Engine limitation:** moby's remote-driver layer currently
  discards both the option (in Join) and the returned name, so the
  rename does not yet take effect for *plugin* drivers on any engine —
  built-in drivers only. The plugin side activates automatically once
  the upstream pass-through ships; acceptance tests are probe-gated
  and self-activating.
- **`naks_received` health counter (#128)** — a DHCPNAK was previously
  a log line only; now it's an operator-visible counter. Climbing
  alongside `lease_changed` means containers are being re-addressed
  mid-life.

### Fixes (all found by this release's new test coverage)

- **`ipv6=true` was non-functional in v0.9.0** (#103): the
  option-request flags added in v0.9.0 (`-O mtu` …) are a v4-only
  vocabulary; udhcpc6 treats unknown option names as a hard startup
  error, so every DHCPv6 exchange exited immediately. Option requests
  are now family-specific.
- **systemd-udevd MAC rewrites broke DHCP identity** (#103/#128): on
  hosts with `MACAddressPolicy=persistent` (the Debian default), udev
  replaced a freshly created macvlan child's randomly-assigned MAC
  moments after creation — so the initial DHCP exchange ran from a
  MAC the container never uses (MAC-keyed server reservations could
  not match the first lease) and the DHCPv6 one-shot poisoned the
  server's neighbor cache, blackholing the container's v6 client for
  ~45 s. The plugin now pins the child's MAC at creation
  (administratively-set MACs are exempt from the udev policy), as the
  bridge path always did for its veths.
- **A changed lease was never applied to the container link** (#128):
  `renew()` updated counters, DNS/MTU, and routes, but not the
  address itself. After a NAK re-acquisition or a server-side
  renumbering, the container kept answering on the old (possibly
  reassigned) address, and the default-route replacement failed with
  "network is unreachable", black-holing the endpoint. v4 re-binds
  now apply the new address (then routes); the v6 arm is deliberately
  deferred to the IA unification (#152).
- **Test-harness exec output demux** (#130): `docker exec` streams are
  multiplexed; raw reads embedded frame headers in line-anchored
  parsing and caused a ~11% golden-path flake.

### DHCPv6 (#103)

- First v6 coverage in the integration suite: dual-stack dnsmasq
  fixtures (ULA prefixes, RA enabled), golden paths for macvlan and
  bridge wiring, DNS6 propagation default-off, failure-only
  wire-capture diagnostics (tcpdump + neighbor tables) that
  root-caused the udev bug above.
- Audit finding (premise correction): busybox udhcpc6's DUID is a
  **DUID-LL derived from the interface MAC** — stable across
  restarts, so v6 reservations stick wherever MACs are stable (which
  the plugin guarantees via the new MAC pin + tombstones). No
  STATE_DIR DUID store needed. New docs section covers the exact
  create incantation, RA-delegated gateways, the ipvlan shared-DUID
  caveat, and the no-static-v6 boundary.
- **Known boundary:** the initial-lease and renewal clients negotiate
  separate identity associations, so the v6 address Docker reports is
  not yet the one being renewed. Documented in the DHCPv6 section;
  unification tracked in #152 with three suite tests skipped-with-
  reference until then.

### Failure-injection test suite (#128)

Three `TestFailure_*` scenarios against per-test ephemeral DHCP
servers assert *intended* degraded-mode behaviour: server loss during
renewal (address retained, Healthy, self-recovery on server return),
lease refusal on renewal via server renumbering (unattended
re-acquisition; stale-`docker inspect` as the documented #104
divergence), and full lease expiry (deliberate retention, endpoint
stays reachable). Split behind `make integration-test-failure` so
main-suite feedback speed is unchanged. The udhcpc handler now
validates v4 lease env (malformed input skips the event instead of
failing mid-renewal), and every udhcpc lifecycle event's counter
semantics are pinned in unit tests.

### CI / process / supply chain (#127, #132, #144–#148)

- actionlint + govulncheck (allowlisted findings carry justification
  + review date) + weekly cron + Dependabot (grouped, weekly) +
  CodeQL + OpenSSF Scorecard (published results, README badge) +
  SECURITY.md with private-advisory reporting.
- **Coverage ratchet**: per-package floors enforced on every release
  PR; the baseline only moves up.
- **verify-install**: every release run installs the just-published
  plugin from GHCR on a clean runner and asserts it enables.
- **Pre-release rc tags**: `vX.Y.Z-rcN` runs the full publish chain
  without touching `:latest` — every release is preceded by a
  zero-impact dry-run.
- **Driver reference manual** (`docs/reference.md`) — every option,
  setting, health field, and a troubleshooting table; CI fails if a
  parsed option key is missing from it.
- `integration` is a required PR check; the suite is
  containerized-runner-ready (supervisor-agnostic daemon restart,
  #145) with timeout budgets sized from slow-hardware measurements
  (#146) plus the failure suite.
- Release workflow `GITHUB_TOKEN` narrowed to job-scoped permissions.

### Operator-visible compatibility notes

- `/Plugin.Health` gains `naks_received` and `ledger_write_failures`
  (neither affects `healthy`).
- macvlan children now carry an administratively-set MAC (same value
  the kernel assigned; pinned against udev rewrites). If you run
  custom `.link` rules keyed on `addr_assign_type`, note the change.
- v4 re-binds that change the lease now re-address the container link
  (previously the link silently kept the stale address).
- The shipped binary is built with the current Go 1.25.x toolchain,
  curing four stdlib CVEs that affected the v0.9.0 build; two
  moby-daemon-side advisories remain allowlisted with justification
  (no fixed release exists) — see `.github/vuln-allowlist.txt`.

## v0.9.0

DHCP-helper polish: option propagation, parent-attached parity,
truthfulness counter, DHCP-wire health metrics, configurable
client-id and vendor class, NTP / search-list / TFTP capture,
pre-flight DHCP probe. Tier 1 (#100, #101, #102, #104) plus
T2-2 (#105), T2-3 (#106), T2-4 (#107) and T2-5 (#108) closed.

### New driver-opts (opt-in, default off for backwards compatibility)

- **`propagate_dns=true`** (#100) — write DHCP option 6 / 23 (DNS
  server list) into the container's `/etc/resolv.conf` on every
  bound/renew. Implemented via setns into the container's mount
  namespace; survives until Docker rewrites the file (typically on
  `docker network connect/disconnect`). Off by default because
  flipping it on changes name-resolution behaviour for every
  container on the network.
- **`propagate_mtu=true`** (#101) — apply DHCP option 26 (Interface
  MTU) to the container link via `LinkSetMTU` on bound/renew. Off
  by default because some networks advertise non-standard MTUs for
  reasons unrelated to host capability; opt-in keeps the behaviour
  change visible.
- **`client_id=<string>`** (#106) — overrides the endpoint-derived
  DHCP option 61 (Client Identifier) for every endpoint on this
  network. Bytes go on the wire prefixed with type byte `0x00`
  (RFC 2132 opaque). Default empty leaves the per-endpoint stable
  id in place, which is what makes per-container reservations
  work upstream — operators only set this when class-based DHCP
  policy demands a known client-id.
- **`vendor_class=<string>`** (#106) — overrides the default
  DHCP option 60 (Vendor Class Identifier) value of
  `docker-net-dhcp`. Lets DHCP servers using class-based policy
  (Cisco / Aruba / etc.) differentiate net-dhcp containers from
  other clients on the same LAN, e.g. to issue a different gateway
  or option set to containers tagged with a known vendor string.
  Default empty falls back to the historical `docker-net-dhcp`
  string. v6 unaffected — udhcpc6 doesn't accept the option.
- **`validate_dhcp=true`** (#108) — pre-flight DHCP probe at
  `docker network create` time. Creates a temporary macvlan child
  on the parent NIC with a random locally-administered MAC, runs
  one-shot udhcpc with a 5-second budget, and rejects the network
  with `no DHCP OFFER on <parent> within 5s` if no server answers.
  Catches misconfigurations (parent isolated, firewall blocking
  UDP/67-68, broken VLAN) at create time rather than the first
  `docker run`. macvlan / ipvlan modes only — bridge mode rejects
  the opt with a clear error. Cost: one transient lease in the
  upstream pool per probe (busybox udhcpc has no DISCOVER-only
  mode); the lease times out naturally.

### Additional captured DHCP options (#105)

`udhcpc-handler` now captures four more options on every bind /
renew event and surfaces them via the plugin log at info level
(only when at least one is non-empty, so plain LANs see no extra
noise):

- **Option 42 (NTP servers)** — captured into `Info.NTPServers`.
  Not auto-applied to the container; workloads needing NTP
  consume the value via plugin logs or future tooling.
- **Option 119 (DNS Search List)** — captured into
  `Info.SearchList`. When `propagate_dns=true`, the plugin emits
  every entry on the container's `search` line in
  `/etc/resolv.conf`. RFC 3397 precedence: option 119 supersedes
  option 15 (`Domain`) when both are present; option 15 is the
  fallback otherwise.
- **Option 66 (TFTP server name)** — captured into
  `Info.TFTPServer`. Surfaced via plugin log; not auto-applied.
- **Option 67 (Boot file name)** — captured into `Info.BootFile`.
  Surfaced via plugin log; not auto-applied.

The udhcpc command line now requests `mtu`, `search`, `tftp`,
and `bootfile` explicitly via `-O`. Busybox already requests
`ntpsrv` (option 42) by default. RFC-conformant servers only
return options the client asked for; this block is always-on but
free when the server doesn't supply them.

### Behaviour change (default flipped — see compatibility note)

- **Static-route copy in macvlan/ipvlan** (#102) — pre-v0.9.0,
  parent-attached modes never inherited host-side routes from the
  parent NIC; only bridge mode did. v0.9.0 extends the bridge-mode
  behaviour to macvlan and ipvlan for parity. The existing
  `-o skip_routes=true` opts out for users who depended on the
  no-copy behaviour.

### Observability

- **`lease_changed` counter** (#104) — new field on the
  `Plugin.Health` JSON. Bumps when a DHCP renewal returns a
  different IP than the manager last recorded. Docker's
  `NetworkSettings.IPAddress` view does NOT update on lease change
  (libnetwork has no in-place endpoint-IP swap RPC); this counter
  is the operator-facing signal that a stale-inspect window has
  opened. A deeper fix (forced container restart on lease change,
  or out-of-band docker-socket update) is deferred — see #104 for
  the design discussion.
- **DHCP-wire counters** (#107) — four new fields on
  `Plugin.Health`: `leases_obtained`, `leases_renewed`,
  `dhcp_timeouts`, `lease_release_failures`. Bumped from the
  persistent client's event loop (`bound`, `renew`, `leasefail`)
  and from `dhcpManager.Stop`'s `client.Finish` failure branch.
  Operators alerting on DHCP-side regression no longer have to
  scrape dnsmasq logs server-side or run the plugin at trace
  level. Naming intentionally drops the Prometheus `_total`
  suffix to stay consistent with the existing `Plugin.Health`
  fields (`recovered_ok`, `tombstone_write_failures`, etc.).

### Compatibility note

The macvlan/ipvlan static-route default flipped from "don't copy"
to "copy" in v0.9.0. If your existing macvlan setups had
operator-added routes on the parent NIC that you specifically did
NOT want inside containers, add `-o skip_routes=true` to the
network's create options. The bridge-mode default is unchanged
(it's always copied; v0.9.0 just extends the same behaviour to the
other modes).

### Coverage

Combined unit + integration coverage harvested by the manual
`Coverage` workflow on the dev branch:

| package | merged |
|---------|--------|
| `pkg/util` | 87.7% |
| `pkg/plugin` | 82.4% |
| `pkg/udhcpc` | 81.3% |
| `cmd/net-dhcp` | 75.0% |
| `cmd/udhcpc-handler` | 50.0% |
| **overall** | **76.5%** |

`pkg/plugin` moved from 68.9% (v0.8.0) → 82.4% — the new T1 / T2
features each shipped with their own integration tests, plus the
`BuildEvent` extraction in pkg/udhcpc and the extensive T2-3
vendor-class / client-id round-trip tests filled previously-
uncovered branches. First time the combined number is published.

## v0.8.0

Code-review fix sweep + automated release pipeline. No new features —
the change set is hardening + tooling. 23 issues closed (the 22
findings from the 2026-05-05 review pass plus the doc audit).

### Compatibility note

`IsDHCPPlugin` now matches only `devplayer0/docker-net-dhcp:*` and
`claymore666/docker-net-dhcp:*` (W-6, #74). The previous catch-all
let any image whose name ended in `docker-net-dhcp:<tag>` claim a
shared bridge — including third-party images that aren't actually
this plugin. Forks publishing under another namespace need to add
their namespace to `driverRegexp` in `pkg/plugin/plugin.go` to keep
cross-detect working on the same host. No effect for installations
using the upstream image or this fork's image.

### Robustness

- **Recovery counter** (W-2, #70) — `/Plugin.Health.recovery_failed`
  now reflects synchronous failures (`NetworkInspect`, `netOptions`,
  endpoint-prelude) in addition to the per-endpoint Start failures
  it already counted. Operators paging on `recovery_failed > 0`
  used to miss those classes.
- **Per-network recovery timeout** (W-7, #75) — recovery's per-iter
  Docker calls now use a 3s timeout each instead of sharing the
  whole 30s recoveryBudget; one stuck `NetworkInspect` no longer
  starves later networks.
- **Clean shutdown exit code** (W-3, #71) — `cmd/net-dhcp/main.go`
  filters `http.ErrServerClosed`, so plugin SIGTERM exits 0 instead
  of 1 with a spurious ERROR log line.
- **GetIP race + busy loop** (W-5, #73) — the events-collector
  goroutine in `udhcpc.GetIP` now hands the final lease back over
  a buffered channel (proper happens-before instead of a fragile
  defer-close ordering), and the loop honours channel close
  via `range` instead of busy-spinning on zero-value receives
  after the scanner exits.
- **udhcpc Finish on already-exited child** (I-3, #79) — `Finish`
  now treats `os.ErrProcessDone` on `Signal` as success and lets
  `Wait` reap, so a self-exited udhcpc doesn't leave a zombie.
- **Defensive prefix derivation** (I-2, #78) — `vethPairNames` and
  `subLinkName` no longer panic on short EndpointIDs; they match
  `shortID`'s pattern. Production EndpointIDs are 64 hex so this
  is unreachable today, but recovery on malformed daemon
  responses is now safe.
- **Close hygiene** (W-4 / I-1, #72 / #77) — `nsHandle` and netns
  Close errors land at Debug instead of being silently ignored.

### Logging and ergonomics

- **JSONErrResponse log levels** (I-12, #88) — 5xx logs at Error,
  4xx logs at Warn, others at Info. Caller-supplied bad input no
  longer drowns real failures at ERROR.
- **deconfig handler** (I-9 / I-8, #85 / #84) — the multi-line
  commented-out deconfig block in `dhcpManager.setupClient` is
  replaced by a one-paragraph rationale for why deconfig is
  intentionally not handled (would wipe Join's copied static
  routes). Git history preserves the original code.
- **Tombstone prune-on-write** (I-10, #86) — `consumeTombstone`
  skips the rewrite when the prune produced no change and no
  consume happened. Saves an fsync per CreateEndpoint on quiet
  networks.
- **Plugin.Close shutdown leak boundary** (W-8, #76) — documented.
  The WaitGroup watcher goroutine's leak on timeout is acceptable
  for process-exit only; a "do not copy this pattern into
  long-lived callers" banner now sits next to the code.

### Toolchain

- `go.mod` directive bumped 1.25.0 → 1.25.9 (W-1, #69). Drops
  `govulncheck` affecting count from 18 → 2 (the remaining two
  are upstream docker SDK vulns with no fix yet).

### Test surface

- Unit-test pin for `decodeOpts(nil)` behaviour (I-11, #87).
- Bridge integration fixture polls UDP/67 instead of sleeping 200ms
  (I-4, #80).
- `EnsureImage` decodes the pull stream and surfaces errors instead
  of silently swallowing partial pulls (I-6, #82).
- Misc style fixes — `bytes.Compare` over string-converted `net.IP`
  (I-5, #81), `DHCPClient.Start` doc comment on netns thread-locking
  (I-7, #83).

### CI

- **Coverage** (#90 / I-14) — the manual `Coverage` workflow now runs
  unit tests with binary-coverage instrumentation and merges them
  with the integration counters in the workflow summary, plus an
  HTML artefact for the merged profile. The integration-only output
  remains for back-compat.
- **APK pin drift** (#89 / I-13) — new weekly workflow (and ad-hoc
  `scripts/check-apk-pins.sh`) compares the Dockerfile's pinned
  `busybox-extras` and `iproute2` versions against the latest in
  the alpine package index. Reports drift in the workflow log so
  bumps land on the maintainer's desk without anyone having to
  remember to look.
- **Release pipeline** (#93) — new `release.yml` publishes to GHCR
  (always) and Docker Hub (gated on secrets) on `vX.Y.Z` tag push.
  Tagging stays a manual decision; the workflow only fires on a
  tag that already exists.

### Documentation

- `docs/parent-attached-modes.md` updated to current code state
  (#91): tombstone TTL is 60s (was documented as 10s, stale since
  v0.6.1); `/Plugin.Health` payload now lists all seven fields
  with semantics; new sections for DHCP identity (option 12 / 60
  / 61, the latter previously misdocumented as ipvlan-only) and
  plugin-restart recovery; env-var reference table covering
  `LOG_LEVEL`, `AWAIT_TIMEOUT`, `STATE_DIR` (the second was
  shipping since v0.4.x but never documented).
- `README.md` gains an Attachment-modes summary with a pointer to
  the parent-attached doc; the bridge-mode walkthrough is retitled
  so a reader knows it's mode-specific; debugging section mentions
  `/Plugin.Health` and the env-var knobs.

## v0.7.0

Live integration test harness running on every PR via a self-hosted
runner with the outside-collaborator approval gate enabled. The
plugin now has automated end-to-end coverage of the surface that
`go test` couldn't reach before — `CreateEndpoint`, `Join`, `Leave`,
`recoverEndpoints`, `dhcpManager.{Start,Stop}`, parent-attached link
wiring, the udhcpc client wrapper.

### What's exercised

Twelve active tests, suite-wall-clock ~3:30 on the runner:

- **Lifecycle** — full create→run→inspect→leave→delete in macvlan,
  bridge, and ipvlan-L2 modes. The ipvlan path required two
  plumbing fixes (closes #62): `udhcpc -B` so DISCOVER asks for a
  broadcast OFFER (ipvlan slaves share the parent MAC and have no
  way to demux a unicast OFFER addressed to that shared MAC), and
  not echoing the link's MAC back in `CreateEndpointResponse` (the
  kernel rejects any MAC change on ipvlan slaves with EOPNOTSUPP,
  even setting to the current value, so libnetwork must leave the
  link alone). Both behaviours are gated on `mode == ipvlan` and
  don't affect macvlan or bridge.
- **Tombstone** — `docker restart <ctr>` preserves MAC + IP via the
  v0.5.x stability mechanism.
- **Recovery: plugin recycle** — `docker plugin disable -f` +
  `enable` while a container is attached; `Plugin.Health.recovered_ok`
  ticks past zero and the container's IP/MAC survive.
- **Recovery: daemon restart** — `systemctl restart docker` with a
  `--restart=always` container; the daemon comes back, the container
  comes back, the IP/MAC are preserved (empirically via the tombstone
  path, since graceful shutdown ran `Leave`).
- **Concurrency** — four containers attached simultaneously each get
  a distinct lease; doubles as a deadlock smoke test against
  per-network-lock regressions.
- **Error paths** — option-validation rejections (invalid mode,
  missing parent, wrong-mode options, IPAM not null) plus
  netlink-state ones (parent down, parent is a bridge, malformed
  driver-opt ip).

### Architecture

A single shared `Fixture` covers both the parent-attached path
(`dh-itest-host` veth + dnsmasq on `192.168.99/24`) and the
bridge-mode path (`dh-itest-br2` Linux bridge + a second dnsmasq on
`192.168.100/24`). Distinct subnets keep the two DHCP servers from
racing. The bridge fixture handles the two known landmines that broke
earlier attempts: STP `forward_delay` defaulting to 15s (set to 0)
and Docker's default-DROP `FORWARD` policy combined with
`br_netfilter` causing bridged DHCP to be silently dropped (mitigated
with two narrow `iptables ACCEPT` rules scoped to the bridge
interface, removed in teardown).

### CI

`.github/workflows/integration.yml` runs the suite on a self-hosted
runner. Outside-collaborator approval is required for any PR from a
non-collaborator account, so external PRs can't get free root on the
runner host. The Go toolchain is pre-installed via
`test/integration/install-go-runner.sh` to skip `actions/setup-go`
and shave ~30s off every run.

### Coverage

Unit-test coverage is unchanged at the bundle level (`pkg/util` 64%,
`pkg/udhcpc` 34%, `pkg/plugin` 29%). The integration suite isn't
reflected in those numbers because the plugin runs as a separate
docker-installed process. Wiring up Go 1.20+ binary-coverage
instrumentation through the plugin image, with a host `GOCOVERDIR`
mount and an end-of-run `go tool covdata percent`, is tracked as the
first item of v0.8.0.

## v0.6.0

Bundle of code-review-driven fixes plus a unit-test coverage bump
(20.2% → 30.7%). Smoke-tested end-to-end on a live integration host:
golden path, multi-container, `docker inspect` truthfulness, LAN
reachability (gateway, peer, internet), `/Plugin.Health`, daemon
restart no-hang.

### Concurrency hazards eliminated (W-1, W-5, W-11)

- `recoverEndpoints` now runs synchronously inside `NewPlugin` before
  the listener accepts traffic, so a libnetwork RPC arriving during
  recovery can't race with the in-progress map writes (W-1).
- `dhcpManager.lastIP` / `lastIPv6` are now under a per-manager
  `ipMu`; the udhcpc-renew goroutine and Leave's reader were
  previously coordinating only via channel-drain, which the race
  detector couldn't always verify (W-5).
- New `TestTombstones_ConcurrentAddDoesNotLose` regression-tests the
  `tombstoneMu`-serialised read-modify-write path (W-11).

### Lifecycle stability (W-2, #44)

- `addTombstone` save failures now bump a
  `tombstoneWriteFailures` atomic counter, exposed on
  `/Plugin.Health.tombstone_write_failures` and folded into the
  top-level `healthy` boolean. Operators can detect a degraded
  restart-stability window (disk full, EROFS) instead of finding out
  on the next container restart (W-2).
- `DeleteNetwork` now runs `Stop()` on every DHCP manager attached to
  the disappearing network, fixing the recovery-then-network-removed
  leak where managers stayed in `persistentDHCP` forever (#44).

### Operational ergonomics (N-3, N-7, #30)

- `cmd/net-dhcp/main.go` reopens the log file on `SIGHUP` so
  `logrotate`-style external rotation works without restarting the
  plugin (N-3).
- `log.Fatal` calls replaced with a `fatalCleanup` helper that closes
  the log file before `os.Exit(1)`, preventing torn final writes
  during emergency exits (N-7).
- `Listen` does a best-effort `os.Remove(bindSock)` before
  `net.Listen` to clear stale socket files left over from unclean
  shutdowns (#30).

### HTTP error mapping widened (N-9)

`ErrToStatus` now returns:

- `502 Bad Gateway` for `ErrNoLease` (upstream DHCP server didn't
  respond — not our fault, not the caller's).
- `503 Service Unavailable` for `ErrNoContainer` / `ErrNoSandbox`
  (Docker is in a transient teardown/up state — retry later).
- `409 Conflict` for `ErrNoHint` / `ErrNotVEth` (stage state
  mismatch — request arrived in the wrong order).

Libnetwork lumps all 5xx the same so this is purely a clarity win for
direct API consumers, logs, and dashboards.

### API hygiene (N-8)

`util.ParseJSONBody` renamed to `ParseJSONOrErrorResponse`. The verbose
name makes the response-writing side-effect impossible to overlook —
a future caller writing `if err := ParseJSONBody(&req, w, r); err
!= nil { JSONErrResponse(w, err, ...); return }` would have
double-written headers; the new name doesn't read as a pure parse, so
callers reach for the right pattern.

### Dockerfile hardening (N-11, I-1, I-2, I-10)

- Alpine base pinned to `3.20.3` by digest
  (`sha256:d9e853e87e55…`), not the moving `:latest` or `:3.20` tag
  (I-1).
- `apk add` packages pinned by version: `busybox-extras=1.36.1-r31`,
  `iproute2=6.9.0-r0` (N-11).
- `CAP_SYS_PTRACE` removed from `config.json` — the plugin enters
  container netnses via `/proc/<pid>/ns/net` symlink resolution
  through `setns(2)`, which only needs `CAP_SYS_ADMIN`. The smoke
  test confirmed the plugin still works without the cap (I-2).
- `govulncheck` findings GO-2026-4887 / GO-2026-4883 documented as
  not reachable from client-only `docker.Client` usage (I-10). The
  justification is now kept in `.github/vuln-allowlist.txt`.

### Code-review polish

- INFO logs no longer leak MAC/IP at every endpoint event; that
  information is now emitted at DEBUG. INFO retains the
  `network`/`endpoint` (shortened) identifiers operators actually
  need to correlate (I-3).
- `dhcpClientReapTimeout` / `dhcpClientFinishTimeout` /
  `recoveryBudget` now have named constants instead of bare
  `5 * time.Second` literals scattered through the manager code
  (I-6).
- `StaticRoute.RouteType` integer literals (`0` / `1`) replaced with
  `RouteTypeNextHop` / `RouteTypeOnLink` constants from
  `pkg/plugin/endpoints.go` (I-8).
- `docs/parent-attached-modes.md` documents the Compose `external:
  true; name: <network>` merge gotcha that silently drops the network
  attachment when a base + override file declare the same network
  with the second one omitting `external: true` (#45).

### Test coverage 20.2% → 30.7%

Three rounds of unit-test additions:

- `pkg/util` 10.3% → 63.8% (`JSONResponse`, `JSONErrResponse`,
  `ParseJSONOrErrorResponse`, `AwaitCondition`, `WriteAccessLog`).
- `pkg/plugin` 20.1% → 28.7% (HTTP wrappers, `decodeOpts` edge
  cases, tombstone failure paths, `shortID` / `newChildLink`
  invariants, `updateJoinHint` read-modify-write, `dhcpManager`
  helpers, `parentAttachedEndpointOperInfo`, `newDHCPManager`
  constructor invariants).
- `pkg/udhcpc` 27.9% → 33.7% (RequestedIP carve-outs, vendor-id
  v4-only, binary selection, handler-script default/override, v6
  hostname FQDN encoding, always-on `-f`/`-i` flags).

The remaining ~70% is integration code (`CreateEndpoint`, `Join`,
`Leave`, `recoverEndpoints`, `dhcpManager.{Start,Stop}`,
parent-attached link wiring, `udhcpc.{Start,Finish,Wait,GetIP}`) that
needs a real netns + parent NIC + DHCP server. Tracked under #56 for
v0.7.0.

### Known limitation (fixed in v0.6.1)

Tombstone TTL was 10s, shorter than typical `systemctl restart
docker` window (15–30s). MAC/IP could change across daemon restart
even with `--restart=always`. v0.6.1 bumps the TTL to 60s. The
`docker restart <ctr>` contract was always covered.

## v0.5.3

Hotfix for a CPU-burning busy loop and a process-leak in the
persistent-DHCP path. Operators on v0.5.0 – v0.5.2 should upgrade.

Two of the three issues below are heritage upstream bugs that
nobody noticed because nobody is running upstream on a current
Docker. The CPU-burning one was introduced in this fork as an
incomplete fix to a different goroutine leak; v0.5.3 closes the
loop.

### Closed udhcpc event channel turned the consumer into a CPU spinner (fork-introduced)

Regression introduced in this fork's commit `d23ba50` ("Buffer
udhcpc and dhcpManager channels to prevent goroutine leaks", in
v0.5.0). Upstream's scanner goroutine in `udhcpc.Start` does not
close the events channel and uses a blocking unbuffered send, so
when udhcpc dies the consumer in `dhcpManager.setupClient` blocks
forever on `<-events` — a quiet goroutine leak (lease renewal
silently stops, no CPU burn). `d23ba50` correctly added a buffered
channel and `defer close(events)` to address that leak, but didn't
update the consumer's `case event := <-events` to handle the
close. After the close, every iteration of the consumer's `select`
took the now-always-ready `<-events` branch and got a zero-value
`Event{}`; the switch matched no case, the loop iterated, and the
goroutine pegged a CPU thread forever — silently, with no log
output. Observed in the field as ~70 % of one host core sustained
for 1 d 14 h with seven hot Go runtime threads.

The consumer now uses the comma-ok form, logs the unexpected close,
reaps the udhcpc child via `client.Wait` (see below), and posts to
`errChan` so a concurrent `Stop` doesn't deadlock waiting on a
goroutine that's already gone. Net effect: the v0.5.0 leak fix is
preserved, and the consumer no longer spins.

### Zombie udhcpc child when the process exited unexpectedly (upstream)

Pre-existing in upstream. `cmd.Wait` was only ever called from
`Finish`, which assumes `Stop` drives teardown. When udhcpc died on
its own, nobody called `Wait`, so the kernel kept the child as a
zombie until plugin shutdown. `udhcpc.Finish` is now split into a
signal phase plus a new `Wait(ctx)` method, and the consumer calls
`Wait` from the events-closed branch above to reap.

### `Await*` helper goroutines leaked on context cancel (upstream)

Pre-existing in upstream, byte-identical. `util.AwaitCondition`,
`AwaitNetNS`, `AwaitLinkByIndex`, and `AwaitContainerInspect` ran
their poll in a side goroutine that didn't observe `ctx`: when the
outer `select` returned via `<-ctx.Done()`, the poller kept calling
its expensive operation (Docker `NetworkInspect`,
`netns.GetFromPath`, `LinkByIndex`, `ContainerInspect`) every
100 ms forever, and blocked permanently on the unbuffered result
channel. Each leaked poller meant ~10 syscalls/s, accumulating
across plugin restarts and per-endpoint recovery attempts. All four
helpers are now synchronous loops with `select` on `ctx.Done()`
between iterations.

## v0.5.2

Quick-wins cleanup pass on warning-level findings from the v0.5.0
code review. No new features; ten issues closed at low risk.

### Lease release on plugin shutdown (W-10)

`Plugin.Close` now stops every persistent DHCP client before
returning, in parallel with a 5-second total ceiling. This is what
v0.5.0's "send DHCPRELEASE on stop" contract was supposed to deliver
at the per-endpoint level — but plugin upgrade / `docker plugin
disable` previously bypassed it entirely, killing udhcpc children
with no chance to release. Result was orphaned leases on the
upstream DHCP server after every upgrade.

### Other fixes

- `parseExplicitV4` and `parseDriverOptIP` now reject `0.0.0.0` /
  unspecified IPv4 addresses — `udhcpc -r 0.0.0.0` is a malformed
  REQUEST hint (W-8).
- `Leave` refreshes the endpoint fingerprint from `manager.LastIP*`
  *unconditionally*, so a wedged-udhcpc shutdown still produces a
  tombstone with the latest known lease instead of stale
  initial-DISCOVER values (W-4).
- `dhcpManager.Stop`'s deferred `nsHandle.Close` / `netHandle.Close`
  now guard against zero values, so a Start that failed before
  AwaitNetNS no longer emits noisy EBADF on Stop (W-7).
- `consumeTombstone` drops *all* matching tombstones when the match
  is ambiguous, so the next consume isn't poisoned by the same
  ambiguity for the rest of the TTL window (W-3).
- `udhcpc.GetIP` no longer mutates the caller's `opts.Once` (I-7).

### Hygiene

- Makefile `PLUGIN_NAME` defaults to this fork's registry instead of
  the upstream one this fork can't push to (N-12).
- `cmd/net-dhcp/main.go` `AWAIT_TIMEOUT` default changed from 5s to
  10s to match `config.json` (N-4).
- `.dockerignore` excludes `.git/`, `.github/`, `docs/`, `scripts/`,
  `*.md` — saves ~8MB of context per build (N-5).

### Tests

- `TestParseExplicitV4` / `TestParseDriverOptIP` cover unspecified
  addresses (`0.0.0.0`, `0.0.0.0/0`, `0.0.0.0/24`).
- `TestTombstones_AmbiguousMatchesDropped` pins the W-3 fix.

Phase D smoke on the integration host walked through D2 (LAN
IP), plugin disable/enable (lease persisted across the bounce),
teardown.

## v0.5.1

Critical-bug cleanup pass driven by a full code-review of the v0.5.0
codebase. No new features; six classes of latent bug closed.

### Identity swap during sequential `compose restart` (C-5)

Tombstones in v0.5.0 were keyed only by NetworkID. A `docker compose
restart` of N containers on the same network could let container B
inherit container A's MAC during the brief 10s TTL window where A's
tombstone was fresh and B's was not yet written.

Fixed by extending the tombstone with the container's hostname (which
survives `docker restart`) and narrowing `consumeTombstone` to match
on NetworkID + Hostname when both sides know it. v0.5.0 tombstones
without a hostname still match — the new rule is "when both sides
know the hostname they must agree." Verified live on the
integration host with a two-container sequential restart: each
container kept its own MAC, no swap.

### Recovery failures are now visible to operators (C-4)

`/Plugin.Health` gained two counters: `recovered_ok` and
`recovery_failed`. `healthy` flips to `false` when at least one
plugin-restart recovery fails — previously the only signal was a
single warn-level log line that scrolled away. The failure mode
mattered: a recovery failure means the container kept running but
without a lease-renewal client, so its IP would silently disappear
at lease expiry.

### nil-pointer panic in udhcpc-handler on malformed IPv6 (N-1)

`cmd/udhcpc-handler/main.go` would log a `net.ParseCIDR` error and
then dereference the (nil) result on the next line, panicking. A
handler panic means the corresponding `bound`/`renew` event is never
delivered to the persistent client; the lease silently ages out.
Fixed with an early return on parse error and an empty-string guard.

### Goroutine and udhcpc child leaks on lifecycle edges (C-1, C-2, W-9)

Three buffer fixes that together close three goroutine/process leak
classes:

- `udhcpc.Start` now writes events to a buffered channel (cap 16)
  with non-blocking send, so a final event line emitted by udhcpc
  between SIGTERM and exit can no longer deadlock the scanner
  goroutine.
- `udhcpc.Finish`'s `cmd.Wait` channel is buffered (cap 1), so
  context-cancel doesn't leave the Wait goroutine blocked on a send.
- `dhcpManager.setupClient`'s errChan is buffered (cap 1), so a
  partial Start (v4 OK, v6 fails) doesn't leave the v4 goroutine
  blocked on the final Finish-error send.

### Defensive ID truncation (C-3)

A `shortID(id)` helper replaces ~15 sites that did `id[:12]` for
log fields. A malformed Docker response with an empty/short ID
would have crashed the plugin during recovery, taking down lease
renewal for every healthy endpoint too. Two interface-name
construction sites still slice (they rely on Docker's 64-char
EndpointID contract for IFNAMSIZ fitting).

### Tests

Two new tests pinning the C-5 fix:

- `TestTombstones_HostnameNarrowsMatch` — two tombstones, two
  hostnames; each consume returns only its own.
- `TestTombstones_EmptyHostnameMatchesAny` — v0.5.0 tombstone
  without hostname is still consumable by a v0.5.1 binary.

Phase D walkthrough re-run on the integration host: D2,
restart-stability, C-5 sequential-restart, D6 distinct-leases, C-4
health counters, D9 plugin disable/enable recovery, D7
release-on-stop — all green.

## v0.5.0

This release focuses on lifecycle correctness — keeping the DHCP
identity (MAC, lease, hostname) of a container stable across the
events that previously broke it: container restart, plugin restart,
and the initial DISCOVER timing window.

### Restart stability via tombstones

Docker 26.x reacts to `docker restart` by destroying the endpoint
and creating a fresh one with a new EndpointID, so any state keyed
on the endpoint can't bridge the two halves. The new mechanism:

- `DeleteEndpoint` writes a tombstone `{NetworkID, MAC, IPv4,
  deletedAt}` to `<stateDir>/tombstones.json`.
- The next `CreateEndpoint` on the same NetworkID within
  `tombstoneTTL` (10s) inherits the MAC and passes the IPv4 to
  `udhcpc` as `-r ADDR` on the initial DISCOVER, iff exactly one
  fresh tombstone matches.
- Concurrent restarts of multiple containers on the same network
  within the TTL fall back to fresh MACs — the "exactly one" rule
  prevents accidentally swapping identities between containers.

The IP carried in the tombstone is the **most recent** lease the
persistent client saw, not the initial-DISCOVER one. `dhcpManager`
now updates `LastIP`/`LastIPv6` on every `bound` and `renew` event
(previously only logged), and `Leave` refreshes the endpoint
fingerprint from `manager.LastIP` after `Stop` drains the event
goroutine. With a server that honors option 50 (Requested IP),
this makes IPs stable across restart. Servers that don't honor it
(notably Fritz.Box without a UI-side reservation) still rotate IPs
from the pool, but the **MAC** stays stable — which is the
prerequisite for setting a static reservation that does pin the IP.

Why this matters: consumer DHCP servers like Fritz.Box key
reservations on MAC. A fresh MAC every restart pollutes the lease
table and fragments the address pool. With a stable MAC, one-time
UI-side reservation pins the IP for good.

### Plugin-restart lease recovery

`docker plugin disable && enable`, plugin upgrade, or a plugin
crash previously left containers running without a renewal client,
so when the lease expired the IP went away. The plugin now walks
Docker's networks at startup, finds existing endpoints on
plugin-served networks, and rebuilds an in-memory `dhcpManager`
for each — passing `udhcpc -r LAST_IP` so the upstream ACKs the
lease the container is already using.

### Container-restart path fix

For Docker versions that issue Leave→Join on the same EndpointID
(older flows), `Join` now detects the missing `joinHint` and
synthesises an equivalent `CreateEndpoint` to rebuild the link.
On Docker 26.x the daemon takes a different path
(Delete→Create with new ID), where the tombstone mechanism above
takes over.

### Hostname + DHCP option 61 client-id

The initial DISCOVER now carries the container's hostname (option
12) when libnetwork has bound the container to the endpoint by the
time we look (best-effort, 2s poll; the persistent renewal client
fills it in regardless). The persistent client always carries the
hostname.

A stable client-id (option 61) derived from the first 8 bytes of
the EndpointID is also sent. This lets ipvlan deployments — where
all children share the parent MAC — be distinguished on the
upstream DHCP server, and lets reservations key on client-id
instead of MAC where the operator prefers.

### `/Plugin.Health` endpoint

A non-libnetwork endpoint at `/Plugin.Health` returns
`{healthy, uptime_seconds, active_endpoints, pending_hints}`.
Same socket as the libnetwork RPC, JSON body — anything that can
talk to the plugin can poll it for liveness/state.

### Phase D verification on a real LAN

Walked through the Phase D checklist on a Docker 26.1 host with a
Fritz.Box DHCP server: container gets LAN IP, two containers get
distinct leases, lease released on stop, forced renewal succeeds
without container restart, daemon-restart-with-plugin-enabled
completes in ~3 seconds with no hang and the plugin functional
immediately.

## v0.4.1

- **Critical fix:** added `sync.Mutex` to the `Plugin` struct guarding
  the `joinHints` and `persistentDHCP` maps, which were being mutated
  from concurrent `CreateEndpoint` / `Join` / `Leave` HTTP handlers
  without synchronisation. The race detector reproduced a concurrent
  map read+write that crashes the plugin under realistic load
  (multi-service compose-up, daemon-restart restoration sweep). This
  is the C-1 finding from the internal code review; inherited from
  upstream and present in every fork in the survey.
- **Race-time fix:** `Join` now registers the `dhcpManager` *before*
  spawning the goroutine that calls `Start`, so a fast `Leave` doesn't
  silently lose the lease-renewal client. `dhcpManager.Stop` blocks
  until `Start` has finished and short-circuits if `Start` failed.
- **Test suite:** added ~750 LOC of tests across `pkg/plugin` and
  `pkg/util`. CI on push/PR runs `go build`, `go vet`, `gofmt -l`,
  `staticcheck`, and `go test -race`.
- **Lint sweep:** all static-analysis findings from the internal code
  review (`go vet`, `staticcheck`, `gofmt`, the actionable subset of
  `errcheck`) cleared.
- Atomic write for persisted network options (temp + rename) instead
  of best-effort `os.WriteFile`.
- `JSONResponse` encodes to a buffer first so encoding failures
  produce a clean HTTP 500 instead of a half-flushed body and a
  no-op second `WriteHeader`.
- Dropped the broken upstream `.github/workflows/build.yaml` and
  `release.yaml`; replaced with a minimal `test.yaml` that runs the
  test suite on push/PR. The plugin image continues to be built and
  pushed manually via `make push`.
- Renamed `pkg/plugin/macvlan.go` to `pkg/plugin/parent_attached.go`
  to reflect that the file owns both macvlan and ipvlan paths.

## v0.4.0

- New `mode=ipvlan` attachment mode (L2 submode), as a third value
  for the existing `mode` driver option. Useful when the upstream
  switch or hypervisor refuses to bridge multiple MACs from one port
  (sticky-MAC port security, hostile vSwitches, some Wi-Fi APs).
  ipvlan children share the parent's MAC and differentiate by IP.
- ipvlan rejects custom MACs (kernel design); macvlan continues to
  accept `--mac-address`.
- `docs/macvlan.md` renamed to `docs/parent-attached-modes.md` since
  it now covers both modes.
- Internal: macvlan-specific helper names rebranded as
  `parent-attached` to reflect the shared lifecycle.

## v0.3.0

- Persist per-network options to disk so per-endpoint handlers don't
  call back into the docker API on the hot path. Fixes the upstream
  daemon-restart deadlock. **Configurable** via `STATE_DIR` env var
  (default `/var/lib/net-dhcp`).
- New `gateway` driver option to override the IPv4 gateway returned
  by DHCP (useful for VPN-egress / split-horizon LANs).
- 2-second timeout on all docker client requests as a safety net for
  any path that still talks to the docker socket.
- `driverRegexp` now matches any registry namespace, so the
  bridge-conflict scan keeps working under forks published under a
  name other than `ghcr.io/devplayer0`.

## v0.2.0

- New `mode=macvlan` attachment mode (see below).
- Modernized toolchain and dependency tree (see below).

## Changes vs. upstream

### Macvlan attachment mode (new)

A new driver option `mode` selects between the existing bridge attachment
and a new macvlan attachment:

```bash
docker network create \
    --driver=<this-plugin> \
    --ipam-driver=null \
    -o mode=macvlan \
    -o parent=ens18 \
    lan-dhcp
```

In `mode=macvlan` the plugin creates a macvlan child on the named
parent NIC (submode `bridge`, so children on the same parent can talk to
each other), runs `dhcpcd` on it to acquire a lease from the LAN's DHCP
server, and hands the link to libnetwork. Docker moves the link into the
container's network namespace; a persistent `dhcpcd` keeps the lease
alive for the life of the endpoint and sends `DHCPRELEASE` on container
stop so the upstream server doesn't accumulate stale leases.

The host's NIC configuration is never modified. There is no host bridge
requirement, no per-container compose plumbing, no sidecar, no `cap_add`.
Adding a container to the network is `networks: [<name>]` and nothing
else.

See [`docs/parent-attached-modes.md`](docs/parent-attached-modes.md) for the full how-to.

### Bridge mode

Bridge mode is unchanged. Networks created without `-o mode` (or with
`-o mode=bridge`) behave exactly as they did upstream.

### Toolchain and dependency modernization

The upstream plugin pinned Go 1.16, Docker SDK v20.10.7, and Alpine 3.14
— old enough that the build no longer works on current hosts and recent
Docker daemons hung at startup with the plugin enabled. This fork bumps:

- Go 1.16 → 1.25
- Alpine 3.14 → current (`alpine` / `golang:1.25-alpine`)
- `github.com/docker/docker` v20.10.7 → v28.4.0
- `github.com/vishvananda/netlink` → v1.3.0
- `github.com/vishvananda/netns` → v0.0.4
- `github.com/sirupsen/logrus` → v1.9.3
- `github.com/gorilla/handlers` → v1.5.2
- `github.com/mitchellh/mapstructure` → v1.5.0
- `golang.org/x/sys` → v0.42.0

Code changes for v28's package split:

- `api/types.NetworkListOptions` / `NetworkInspectOptions` →
  `api/types/network.ListOptions` / `InspectOptions`
- `api/types.ContainerJSON` → `api/types/container.InspectResponse`
- `client.NewClient(host, version, http, headers)` (removed) →
  `client.NewClientWithOpts(WithHost(...), WithAPIVersionNegotiation())`

The `iproute2` package is now installed in the runtime rootfs so the
plugin image has working `ip` for diagnostic shells.

## Installation

Build and push the plugin image to a registry you control:

```bash
make PLUGIN_NAME=<your-registry>/docker-net-dhcp PLUGIN_TAG=latest push
```

Then on each host:

```bash
docker plugin install <your-registry>/docker-net-dhcp:latest
```

The plugin requests the following privileges (same as upstream):

- network: `host`
- host pid namespace: `true`
- mount: `/var/run/docker.sock`
- capabilities: `CAP_NET_ADMIN`, `CAP_SYS_ADMIN`

## Backward compatibility

- Networks created by upstream `devplayer0/docker-net-dhcp` continue to
  work — bridge mode is the default and the option schema is a strict
  superset of upstream's.
- The driver name (`net-dhcp`) and Docker plugin manifest are unchanged.
- The bridge-conflict scan recognizes plugin instances by image name
  (`*/docker-net-dhcp:*`), so it works regardless of which registry
  namespace the plugin was published under — including the upstream
  `ghcr.io/devplayer0` and any fork. Upstream's regex was pinned to
  the upstream namespace; this fork loosened it.

## Credits

This fork stands on the shoulders of work that originated elsewhere.
With thanks to:

- **[@devplayer0](https://github.com/devplayer0)** — author of the
  original plugin. Everything in `bridge` mode is their design.
- **[@aczwink](https://github.com/aczwink)** — independently
  diagnosed the daemon-restart deadlock and shipped the
  persist-options-to-disk fix in
  [aczwink/docker-net-dhcp@c060b9c9](https://github.com/aczwink/docker-net-dhcp/commit/c060b9c9).
  This fork's persistence implementation is inspired by that approach,
  with state moved to a dedicated state directory and a graceful
  fallback to the docker API for networks that pre-date the change.
- **[@asheliahut](https://github.com/asheliahut)** — proposed the
  Docker client request timeout in upstream PR
  [#34](https://github.com/devplayer0/docker-net-dhcp/pull/34).
- **[@Vigilans](https://github.com/Vigilans)** — proposed the
  `gateway` override option in upstream PR
  [#32](https://github.com/devplayer0/docker-net-dhcp/pull/32).
- **[@relet](https://github.com/relet)** — proposed the
  package-bump-and-API-version-removal modernization in upstream PR
  [#43](https://github.com/devplayer0/docker-net-dhcp/pull/43); the
  spirit of that PR is reflected in this fork's Phase A modernization.
- **[@LANCommander](https://github.com/LANCommander)** — independently
  built both macvlan and ipvlan support side-by-side in
  [LANCommander/docker-net-dhcp](https://github.com/LANCommander/docker-net-dhcp).
  This fork's ipvlan addition (v0.4.0) is inspired by their approach;
  the macvlan implementation here predates and differs in its UX
  (separate `parent` option) and link rediscovery (MAC-based) but
  arrives at the same place semantically.
- The dependabot bumps that have been waiting on review in upstream
  (#35–#38) — superseded by the broader Phase A bump here.

## Security advisory assessment

`govulncheck` reports two vulnerabilities in `github.com/docker/docker`:

| ID | Description | Status |
|---|---|---|
| [GO-2026-4887](https://pkg.go.dev/vuln/GO-2026-4887) | Moby AuthZ plugin bypass on oversized request bodies | **Not applicable** |
| [GO-2026-4883](https://pkg.go.dev/vuln/GO-2026-4883) | Moby off-by-one in plugin privilege validation | **Not applicable** |

Both vulnerabilities live in **Moby daemon** (server-side authz/privilege)
code, not in the client SDK we consume. Our usage of
`github.com/docker/docker` is exclusively the `client` package
(`NewClientWithOpts`, `NetworkInspect`, `NetworkList`,
`ContainerInspect`); the vulnerable code paths are in `daemon.*`, which
this codebase neither imports nor links. `govulncheck` flags any module
with a vuln conservatively without distinguishing client vs. daemon.

If you point `govulncheck` at a future build of this plugin and see
these IDs, the assessment above still holds unless the call graph
changes to include `daemon.*`. New vulnerabilities reported in
`docker/docker/client` should be re-evaluated.

## Known limitations

- The DHCP exchange uses `dhcpcd` (one process per family), run
  observe-only (`--noconfigure`) so the plugin keeps sole ownership of
  interface configuration. Features outside what dhcpcd performs in that
  mode (e.g. RFC 3315 reconfigure handling) are not surfaced.
- One DHCP-served network per container. Joining additional bridges
  works but may interact in surprising ways with the routing rules
  installed by the persistent client.
- The persistent client tracks the renewed IP (`LastIP` is updated on
  every `bound`/`renew` event since v0.5.0), but **does not yet
  reconfigure the in-container address** if the upstream hands out a
  different IP at renewal. The lease must be sticky enough to survive
  a renewal cycle. The renewed IP is at least surfaced to the
  next restart's tombstone, so it isn't lost.
- IPv6 lease tracking lands in tombstones (so the data flows through
  CreateEndpoint/Leave/DeleteEndpoint), and as of v1.2.0 the recorded
  address is surfaced to the DHCPv6 client as an IA_NA preferred-address
  hint (the dhcpcd migration, #152, replaced busybox `udhcpc6`, which had
  no `-r` equivalent for v6). A `--ip6` / `AddressIPv6` request is honored
  the same way. The server is still free to assign a different address;
  with a stable MAC and reservation-keyed server that is typically the
  same one.
- Concurrent `docker restart` of multiple containers on the same
  DHCP network within ~10 seconds falls back to fresh MACs (the
  tombstone mechanism requires exactly one match to avoid swapping
  identities). Sequential restarts — the typical case — are
  stable.
