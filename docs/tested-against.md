# Tested against

The plugin is run against real DHCP servers in a separate repository, the
[docker-net-dhcp lab](https://github.com/claymore666/docker-net-dhcp-lab).
Each row below is one lab cell: a DHCP server installed the way its users
install it, and a Docker host with the plugin, both virtual machines on an
isolated network. The lab runs every scenario (a first lease, a container
restart, a host reboot, the server going away and others) on five network
shapes and judges each against the server's own lease table and a packet
capture, never against what the plugin reports. How the lab works is in
[Real-server lab](testing.md#real-server-lab).

The Fritz.Box row is the exception. It is a real home router with the Docker
host on the home network, run by its own script outside the lab's cells,
with no router login, and its packet captures are not published.

The five shapes are `bridge`, `macvlan` and `ipvlan` (the plugin as the
network driver) and `bridge-ipam` and `macvlan-ipam` (the plugin as the IPAM
driver on a bridge or macvlan network). Every cell below ran all five except
the Fritz.Box, which ran `macvlan` and `macvlan-ipam` only.

## Tested cells

Each row is the newest run that has verdicts for that cell, so the
plugin version differs between rows. The Lab column is the lab release the
evidence is attached to and, in brackets, the lab commit the run used, which
need not be the release tag; `after v0.5.0` is a commit past that tag, with
no lab release of its own yet. A run whose results page is not published
says so in the Results column. Counts are rows: one scenario on one shape
is one row.

| DHCP server | Cell | Docker host | Plugin | Lab | Date | PASS | FAIL | BLOCKED | N/A | Results |
|---|---|---|---|---|---|---|---|---|---|---|
| Kea | `kea` | Debian 13, Docker 29.10.2 | v2.8.1-rc2 | after v0.5.0 (121dfb2) | 2026-12-24 | 223 | 1 | 3 | 113 | not published yet |
| Kea on an Ubuntu host | `host-ubuntu2404` | Ubuntu 24.04, Docker 29.9.2 | v2.7.0-rc2 | v0.4.0 (67c28eb) | 2026-10-30 | 210 | 8 | 4 | 113 | [page](https://github.com/claymore666/docker-net-dhcp-lab/blob/v0.4.0/results/v0.4.0-plugin-v2.7.0-rc2.md), [evidence](https://github.com/claymore666/docker-net-dhcp-lab/releases/download/v0.4.0/lab-v0.4.0-plugin-v2.7.0-rc2-evidence.tar.gz) |
| Kea on a Debian 11 host | `host-debian11-docker2010` | Debian 11, Docker 20.10.24 | v2.8.1-rc2 | after v0.5.0 (121dfb2) | 2026-12-25 | 219 | 5 | 3 | 113 | not published yet |
| Kea behind a relay | `kea-relay` | Debian 13, Docker 29.10.2 | v2.8.1-rc2 | after v0.5.0 (121dfb2) | 2026-12-25 | 150 | 13 | 13 | 164 | not published yet |
| Kea failover pair | `kea-ha` | Debian 13, Docker 29.9.2 | v2.7.0-rc2 | v0.4.0 (67c28eb) | 2026-10-30 | 110 | 102 | 19 | 104 | [page](https://github.com/claymore666/docker-net-dhcp-lab/blob/v0.4.0/results/v0.4.0-plugin-v2.7.0-rc2.md), [evidence](https://github.com/claymore666/docker-net-dhcp-lab/releases/download/v0.4.0/lab-v0.4.0-plugin-v2.7.0-rc2-evidence.tar.gz) |
| ISC dhcpd | `isc-dhcp` | Debian 13, Docker 29.9.2 | v2.7.0-rc1 | v0.4.0 (b9b179a) | 2026-10-30 | 204 | 14 | 4 | 113 | [page](https://github.com/claymore666/docker-net-dhcp-lab/blob/v0.4.0/results/v0.4.0-plugin-v2.7.0-rc1.md), [evidence](https://github.com/claymore666/docker-net-dhcp-lab/releases/download/v0.4.0/lab-v0.4.0-plugin-v2.7.0-rc1-evidence.tar.gz) |
| ISC dhcpd on an Ubuntu host | `host-ubuntu2404-isc-dhcp` | Ubuntu 24.04, Docker 29.9.2 | v2.7.0-rc1 | v0.4.0 (b9b179a) | 2026-10-30 | 190 | 21 | 12 | 112 | [page](https://github.com/claymore666/docker-net-dhcp-lab/blob/v0.4.0/results/v0.4.0-plugin-v2.7.0-rc1.md), [evidence](https://github.com/claymore666/docker-net-dhcp-lab/releases/download/v0.4.0/lab-v0.4.0-plugin-v2.7.0-rc1-evidence.tar.gz) |
| ISC dhcpd failover pair | `isc-failover` | Debian 13, Docker 29.9.2 | v2.7.0-rc1 | v0.4.0 (b9b179a) | 2026-10-30 | 204 | 14 | 8 | 109 | [page](https://github.com/claymore666/docker-net-dhcp-lab/blob/v0.4.0/results/v0.4.0-plugin-v2.7.0-rc1.md), [evidence](https://github.com/claymore666/docker-net-dhcp-lab/releases/download/v0.4.0/lab-v0.4.0-plugin-v2.7.0-rc1-evidence.tar.gz) |
| dnsmasq | `dnsmasq` | Debian 13, Docker 29.10.2 | v2.8.1-rc2 | after v0.5.0 (121dfb2) | 2026-12-25 | 216 | 5 | 6 | 113 | not published yet |
| dnsmasq on an Ubuntu host | `host-ubuntu2404-dnsmasq` | Ubuntu 24.04, Docker 29.10.2 | v2.8.1-rc2 | after v0.5.0 (121dfb2) | 2026-12-25 | 223 | 1 | 3 | 113 | not published yet |
| udhcpd (BusyBox) | `udhcpd` | Debian 13, Docker 29.10.2 | v2.8.1-rc2 | after v0.5.0 (121dfb2) | 2026-12-25 | 109 | 2 | 0 | 229 | not published yet |
| Pi-hole | `pihole` | Debian 13, Docker 29.9.2 | v2.7.0-rc2 | v0.4.0 (67c28eb) | 2026-10-30 | 127 | 3 | 8 | 197 | [page](https://github.com/claymore666/docker-net-dhcp-lab/blob/v0.4.0/results/v0.4.0-plugin-v2.7.0-rc2.md), [evidence](https://github.com/claymore666/docker-net-dhcp-lab/releases/download/v0.4.0/lab-v0.4.0-plugin-v2.7.0-rc2-evidence.tar.gz) |
| OpenWrt | `openwrt` | Debian 13, Docker 29.10.2 | v2.8.1-rc2 | after v0.5.0 (121dfb2) | 2026-12-25 | 153 | 0 | 2 | 185 | not published yet |
| Windows Server 2025 DHCP | `windows` | Debian 13, Docker 29.10.2 | v2.8.1-rc2 | after v0.5.0 (121dfb2) | 2026-12-24 | 139 | 3 | 10 | 188 | not published yet |
| Home Fritz.Box, macvlan and macvlan-ipam only | `fritzbox-home` | Debian 13, Docker 26.1.5 | v2.7.0 | v0.4.0 (2c3e925) | 2026-10-31 | 31 | 3 | 0 | 102 | [page](https://github.com/claymore666/docker-net-dhcp-lab/blob/v0.4.0/results/v0.4.0-plugin-v2.7.0-fritzbox-home.md), [evidence](https://github.com/claymore666/docker-net-dhcp-lab/releases/download/v0.4.0/lab-v0.4.0-plugin-v2.7.0-fritzbox-home-evidence.tar.gz) |

### The v2.8.1-rc2 run

Eight cells ran on plugin v2.8.1-rc2, Windows included, and eight rows
above carry their results.

At times during this run the lab's virtual machines almost stopped, in
several cells at once, the DHCP server machines among them. Why is not
known. 27 container starts did not finish inside such a window. 23 of them
were repeated with one cell running at a time, and all 23 passed. The other
4 were not repeated and are counted as FAIL in the rows above.

The `host-ubuntu2404-dnsmasq` cell was run a second time, on its own, and
its row is the second run. In the first run a DNS lookup on its Docker host
failed during the upgrade scenario (A6, `macvlan`) after that scenario had
removed the plugin. The lab does not put the plugin back, so the 265 rows
after it never ran.

The second run had no such window and 1 FAIL, `macvlan` C1: the server is
down when the container starts. Both starts failed, as expected, but took
23.7 s and 45.3 s, over the lab's limits of 18.5 s and 40.5 s. The row fell
into a period of disk wait on the lab machine. Ten repeats of the scenario
on a newly set up cell all passed. The cause is not proven.

The other seven rows hold 29 FAILs. 18 of them happened in such a window,
some linked to it by their timing only. The other 11 are faults of the lab:

- 9 in `kea-relay`: one scenario shortened the server's lease time to 40 s
  and the lab failed to restore it. From then on the cell ran with 40 s
  leases (120 s where a scenario set that) instead of 3600 s, through the
  `ipvlan`, `bridge-ipam` and `macvlan-ipam` shapes. 78 of the PASS rows
  of that cell ran that way. One `macvlan-ipam` PASS is not among them: it
  is a repeat on a fresh machine with 3600 s leases.
- 2 in `windows`, the container restart (A2) on `bridge-ipam` and
  `macvlan-ipam`: the server kept the address for the restarted container,
  and the lab's check compared the client identifier in a form that Windows
  does not store.

All eight rows hold 40 BLOCKED:

- 17 happened in such a window or just after it, some linked to it by their
  timing only: the lab could not reach, stop, start or reboot a machine in
  time, or, in one metrics scenario, its two counts of the server's answers
  differed.
- 15 are the forced renewal scenario (F8) in `kea`,
  `host-debian11-docker2010`, `kea-relay`, `dnsmasq` and
  `host-ubuntu2404-dnsmasq`: the server handed out no FORCERENEW nonce,
  which the scenario needs.
- 5 in `windows` (C4): the server still listed leases after the lab's reset.
  Reservations stay by design; why a dynamic lease stayed is not known.
- 3 in `windows` (F2b): the server sent no option 108 unasked, so there was
  nothing for the client to ignore.

This page is written by hand from the lab's results pages and is updated at
each release ([release runbook](release-runbook.md), step 9a). The lab's
[results index](https://github.com/claymore666/docker-net-dhcp-lab/blob/v0.5.0/results/README.md)
lists every run, including older plugin versions.

## Reading the counts

- PASS: the check held, and the verdict links its evidence.
- FAIL: the check did not hold. A FAIL is not by itself a finding about the
  plugin: many were caused by the lab or its host. A results page lists its
  FAIL and BLOCKED rows with their cause where one is known; for the run
  without a page, see [The v2.8.1-rc2 run](#the-v281-rc2-run). Read the
  causes before reading a count as a plugin problem.
- BLOCKED: the lab could not reach a known starting state for the scenario,
  for example a Docker host that did not come back from a reboot in time.
  The verdict names the reason.
- N/A: the scenario does not apply to that shape or server, for example a
  fixed-MAC reboot on `ipvlan`, whose containers share the parent's MAC.
  The verdict names the reason.

## Not tested

- No verdicts yet: the MikroTik RouterOS CHR cell (`chr`) has written no
  verdicts in any run. Its base image did not build in the v2.6.0-rc2 run,
  and its guest did not answer the lab in the v2.7.0-rc1 run.
- The Fritz.Box run is one home router with 18 scenarios that do not disturb
  the network: six fixed MAC addresses, no router login, no router setting
  changed, no IPv6, nothing that restarts the Docker host or its engine.
  Every other row of that page is N/A.
- Anything not in the table: other DHCP servers and routers, other router
  models and firmware, Docker hosts other than Debian 11, Debian 13 and
  Ubuntu 24.04, and engine versions other than the ones listed.
- A cell is not re-run for every plugin version, so a row can be behind
  the newest plugin release.
