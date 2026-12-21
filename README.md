# scwpod

A terminal dashboard for your [Scaleway](https://www.scaleway.com) organization:
virtual machines (Instances), serverless containers, managed databases, storage, IAM users and spending, across all
projects and regions. Runs on Linux and in Termux on Android.

> Unofficial project, not affiliated with or endorsed by Scaleway.

![Overview: status, CPU, memory, requests and metrics/logs links of containers and databases across all projects](docs/scwpod_01.png)

## Status

Early scaffold. Working today:

| Tab | Data |
|---|---|
| Overview | Live dashboard (auto-refresh on by default): Instance, container and database health, then one table per resource type with current values (last-hour charts in the detail view). Instances: CPU, memory, disk I/O, network. Containers: CPU, memory, instances, requests/s, 5xx error rate, p95 latency. Databases: CPU, memory, disk, connections (and % of max), replication lag, WAL, transactions/queries per second, cache hit ratio |
| Projects | Per project: instances, containers, containers not ready, databases, month-to-date spend |
| Instances | Virtual machines (Instances) in all zones: type, status, image, public and private IP, CPU, memory, disk I/O and network; volumes and charts in the detail view. The header counts running and stopped ones |
| Containers | Serverless Containers in all regions: status, scaling, resources, endpoint |
| Databases | Managed Databases (RDB): engine, node type, status, HA, disk, endpoint |
| Storage | One table per kind that exists: Object Storage buckets (region, endpoint), Container Registry namespaces (access, images, size), Block Storage and Instance local volumes (type, size, attached Instance), File Storage (size, mounts). The header sums count and size per kind |
| Users | IAM users: type, status, MFA, last login |
| Billing | This month: consumption, discounts, tax, total and month-end forecast vs last month. Invoice history (12 months) with totals, monthly average and year to date. Spend by category. Detailed consumption lines below |

Switch between all projects and a single project with `p` / `P`.

## Install

Download binary from the github release; or:

```sh
go install github.com/pvanek/scwpod/cmd/scwpod@latest
```

In Termux: `pkg install golang`, then the same command.

## Credentials

scwpod reads the same configuration as the [`scw` CLI](https://github.com/scaleway/scaleway-cli):
`~/.config/scw/config.yaml` and the `SCW_*` environment variables (environment wins).
Pick a profile with `scwpod --profile NAME`.

Required: `access_key`, `secret_key`, `default_organization_id`.

Recommended: create a dedicated IAM application for scwpod with an API key, and
give it a policy scoped to the organization that grants only **read-only**
permission sets for Serverless Containers, Relational Databases, IAM, Billing,
Observability, Object Storage, Container Registry, Block Storage, Instances and
File Storage. A tab whose permission is missing shows the error and the rest
keep working.

scwpod changes nothing unless you ask: `R` in a detail restarts a container
(redeploy), a database or an Instance (reboot), after a y/n confirmation.
Restarting needs `ContainersFullAccess`, `RelationalDatabasesFullAccess` or
`InstancesFullAccess` (or `AllProductsFullAccess`) in the resource's project.
scwpod reads the key's IAM policies (including those of its groups) and greys
out the restart button where the permission is missing; if it cannot read IAM
(no `IAMReadOnly`), the button stays enabled and the API decides.

Object Storage buckets are listed over the S3 protocol with the same API key,
once per project and region, by appending `@<project ID>` to the access key;
the key needs Object Storage read access in every project. S3 does not report
bucket sizes, so the Storage tab shows none for buckets.

## Metrics

Container and database metrics come from
[Cockpit](https://www.scaleway.com/en/docs/cockpit/), which needs a Cockpit
token per project and region. When one is missing, the Overview tab says so;
press `T` to create read-only metrics tokens named `scwpod-read-metrics`.
Creating them needs permission to manage Cockpit tokens. The secrets are
stored in `~/.config/scwpod/cockpit-tokens.json` (mode 0600). You can also put
existing tokens there yourself:

```json
{ "<project-id>/fr-par": "<cockpit token secret>" }
```

Database CPU, memory and disk are computed from the documented
`rdb_instance_<engine>_node_*` metrics, connections from
`pg_stat_database_numbackends` (PostgreSQL) or
`mysql_global_status_threads_connected` (MySQL). Connection usage,
replication lag, WAL, transactions and cache hit ratio are shown when Cockpit
provides the underlying metrics. Container metrics are picked from the
`serverless_container_*` names Cockpit reports; the error rate needs a status
code label on the request counter and the latency a duration histogram.

Instance metrics come from the Scaleway monitoring agent installed in the
VM (`instance_server_*` in Cockpit); Instances without it show none. CPU is
`instance_server_cpu_seconds_total` against `instance_server_vcpu_count`,
memory `instance_server_memory_available` against `_memory_total`, and disk
I/O the read and write rates of `instance_server_io_{read,write}_bytes_total`
and network the received and sent rates of `instance_server_net_{rx,tx}_bytes_total`.
The agent reports no file system usage, so there is no disk usage. The names
are matched loosely, so `scwpod metrics` shows the Instance queries built
for your account.

Containers and databases link to their Cockpit Grafana dashboards: in the
Overview tables the name and the Metrics column open the metrics dashboard and
the Logs column the logs (the columns show from 100 columns wide). Details
show both full URLs, so terminals that detect plain URLs can open them (a URL
wrapped onto several lines is detected only in parts, though) and any terminal
can copy them. The links are clickable in terminals that
support OSC 8 hyperlinks (in Konsole enable *Edit Current Profile → Mouse →
Allow escape sequences for links*); `m` and `l` open them with
`termux-open-url`, `xdg-open` or `open`. Container dashboards are filtered by Cockpit's name for
the container, learned from the `serverless_container_info` metric, so they
need a Cockpit token; database logs open in Grafana Explore.

Containers show whether they are actually running (`running ×N`) or scaled
to zero (`idle`). This comes from the `serverless_container_instance_info`
series in Cockpit; scwpod never calls the containers themselves, so it does
not wake them up. Metric columns no resource reports (e.g. latency when there
is no histogram) are hidden.

On narrow screens the Overview drops the last metric columns; the detail
view (`enter`) always lists every metric. To see the available metrics, the
labels of a sample series and the exact queries scwpod runs:

```sh
scwpod metrics
```

To run your own read-only PromQL query in every project and region:

```sh
scwpod query 'avg by (resource_name) (serverless_container_cpu_usage_ratio)'
```

## Keys

| Key | Action |
|---|---|
| `F1` / `?` | show all keys |
| `←` `→` / `tab` / `0`–`7` | switch tab |
| `p` / `P` | next / previous project |
| `↑` `↓` | move in table (crosses into the next table on the Overview) / scroll detail |
| `enter` | open detail of the selected row |
| `esc` / `←` | back from detail |
| `R` | restart the container or database, or reboot the Instance, shown in the detail (asks y/n; greyed out without permission or in a state that cannot restart) |
| `r` | refresh everything |
| `a` | toggle auto-refresh of the current tab (Overview, Projects, Instances, Containers, Databases: every 1 min; Storage, Users, Billing: every 5 min). On by default only for Overview |
| `T` | create missing Cockpit tokens (Overview) |
| `m` / `l` | open the selected container's or database's Cockpit Grafana metrics dashboard / logs in the browser (Overview, Containers, Databases, details) |
| `q` | quit |

## Architecture

```
cmd/scwpod          entry point, flags
internal/config     scw profile + env loading
internal/core       UI-agnostic service over scaleway-sdk-go, plain domain types
internal/tui        Bubble Tea front end
internal/platform   OS workarounds (DNS on Android)
```

`core` never imports UI code and does not expose SDK types, so it can later be
wrapped by a `gomobile` facade for Android and iOS apps. All data is fetched
organization-wide once and filtered by project on the client.

## Roadmap

- [ ] Object Storage buckets and sizes
- [ ] IAM applications and API keys
- [ ] Budgets and credits on the Billing tab
- [ ] Release binaries (Linux amd64/arm64, Android arm64), termux-packages
- [ ] Mobile apps over a gomobile facade of `core`

## Development

```sh
make            # build for this machine into bin/
make test       # go vet + tests
make help       # list all targets
```

Cross-compiled, static binaries go to `dist/`:

| Target | Output |
|---|---|
| `make linux` | `scwpod-linux-amd64`, `scwpod-linux-arm64` |
| `make termux` | `scwpod-termux-arm64` (Android) |
| `make windows` | `scwpod-windows-amd64.exe`, `scwpod-windows-arm64.exe` |
| `make osx` | `scwpod-macos-amd64`, `scwpod-macos-arm64` |
| `make dist` | all of the above plus `SHA256SUMS` |

The version comes from `git describe`, so tag releases (`git tag v0.1.0`).

### Releasing

Pushing a version tag runs `.github/workflows/release.yml`: tests, `make dist`
and a GitHub Release with every binary and `SHA256SUMS` attached.

```sh
git tag v0.1.0
git push origin v0.1.0
```

Tags with a suffix (`v0.2.0-rc1`) are published as pre-releases.

On GitLab, `.gitlab-ci.yml` does the same: every pipeline tests and keeps the
cross-compiled binaries as job artifacts for a week, and a `v*` tag uploads
them to the project's Generic Package Registry and creates a GitLab Release
linking to them. The release job needs GitLab 18 or newer; on older
instances use the `registry.gitlab.com/gitlab-org/release-cli:latest` image.

From a GitHub release in Termux:

```sh
curl -LO https://github.com/pvanek/scwpod/releases/latest/download/scwpod-termux-arm64
chmod +x scwpod-termux-arm64 && mv scwpod-termux-arm64 $PREFIX/bin/scwpod
```

## License

MIT
