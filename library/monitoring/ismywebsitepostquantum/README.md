# Is my website post-quantum? CLI

**Check post-quantum TLS posture and compare saved reports**

Query the upstream scoring report, run a check through a local instance, and compare two observations.

## Install

```bash
npx -y @mvanhorn/printing-press-library install ismywebsitepostquantum --cli-only
```

## Build from source

Use the binary in `build/stage/bin/ismywebsitepostquantum-pp-cli` from this directory, or build it from source with Go 1.26.11 or later.

```bash
go build -o ./ismywebsitepostquantum-pp-cli ./cmd/ismywebsitepostquantum-pp-cli
```

The examples below use the binary name on PATH.

## Read a public report

```bash
ismywebsitepostquantum-pp-cli check --domain vercel.com --json
ismywebsitepostquantum-pp-cli check --domain vercel.com --json --select domain,scannedAt,grade,overallScore
```

The public deployment returns recent cached reports without credentials. On a cache miss the CLI exits with code 5 and prints a link to the upstream scan page. After the web scan, you can download the JSON there or retry the CLI. Report availability depends on the hosting region and on whether the probe completed. Read `results.scannedAt` for the time of the observation.

## Check through a local scanner

Run the original project on loopback. This setup was tested with Node 22 and pnpm 10, using the upstream revision below.

```bash
git clone https://github.com/rauchg/ismywebsitepostquantum.git
cd ismywebsitepostquantum
git checkout 53f1d38b17f7b0a13410f3a2403274453f230355
pnpm install --frozen-lockfile --ignore-scripts
pnpm exec next dev --hostname 127.0.0.1 --port 3000
```

In another shell, point the CLI at that process for the command.

```bash
ISMYWEBSITEPOSTQUANTUM_BASE_URL=http://127.0.0.1:3000 \
  ismywebsitepostquantum-pp-cli check --domain example.com --json
```

The local scanner connects to the target on port 443 and can initiate a scan when its cache has no report. It reuses complete results for five minutes. Use the report timestamp to tell two observations apart. The CLI contacts the configured upstream on every invocation.

## Compare two reports

Save the full `check --json` response or use the upstream JSON downloaded from the web. Both files must be from the same domain. Pass the earlier observation first.

```bash
ismywebsitepostquantum-pp-cli check --domain vercel.com --json > before.json
ismywebsitepostquantum-pp-cli check --domain vercel.com --json > after.json
ismywebsitepostquantum-pp-cli diff before.json after.json --json
```

Collect the second report after a new observation is available. The comparison returns the timestamps and changes to score, grade, traffic, certificate status and selected TLS fields. An empty `changes` array means those fields match. Use the full reports to inspect the certificate chain and recommendations. Both files stay local.

## Output

- `check --json` returns the full upstream report in `results` and provenance in `meta`.
- `check --agent` emits a compact response. Use `--select` to request specific fields.
- `diff --json` returns an object with the domain, both observation times and a `changes` array. An omitted side of a change indicates a field was absent.
- `check --dry-run --domain vercel.com` previews the HTTP request.

## License

CLI scaffold and local code are Apache-2.0. The separately installed upstream scanner is MIT-licensed.

## Authentication

The hosted service provides cached reports without credentials. For uncached checks, use the upstream web app or an operator-run local instance.

## Quick Start

```bash
# Request a recent public report.
ismywebsitepostquantum-pp-cli check --domain vercel.com --json

```

## Unique Features

These capabilities aren't available in any other tool for this API.

### Saved reports
- **`diff`** — Compare changes in TLS settings and scores across two saved reports for the same domain.

  _Check changes between observations without making a network request._

  ```bash
  ismywebsitepostquantum-pp-cli diff --json testdata/before.json testdata/after.json
  ```
