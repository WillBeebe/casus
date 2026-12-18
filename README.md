> [!IMPORTANT]
> **Archived.** This repository is archived and no longer receives new development.
> The five-project conformance harness (`cooperate.py` and `cooperation.yml`) has been rescued into **[catena/conformance](https://github.com/WillBeebe/catena/tree/main/conformance)**, and the build-reproduction tools (`testis`, `forma`, `tessera`) have been consolidated into **[catena-kit/speculum](https://github.com/WillBeebe/catena-kit/tree/main/speculum)**.
> Historical Go module pins (`github.com/WillBeebe/casus`), fixtures, and source remain preserved read-only for reproducibility.

<p align="center">
  <img src="site/logo.svg" width="72" height="72" alt="Casus" />
</p>

<h1 align="center">Casus</h1>

<p align="center">
  <strong>Break the delivery on purpose.</strong><br />
  Exercise a missing witness, a disagreement and an interrupted delivery with the real tools, and check each recovery against the expected outcome.
</p>

<p align="center">
  <a href="site/agents.md">Agent Brief</a> ·
  <a href="#start-small">Start Small</a> ·
  <a href="#run-the-five-project-exercise">Five-Project Exercise</a> ·
  <a href="https://catena.fyi">Catena</a>
</p>

What happens if a witness never replies, the two builders disagree, or a connection drops halfway through a delivery? Casus exercises those failures and checks the recovery. It exercises two Tier 1 tools, Testis and Portus, alongside the experiments Tessera and Forma. See the [infrastructure for cooperation roadmap](https://github.com/WillBeebe/nexum/blob/main/docs/ECOSYSTEM_ROADMAP.md).

## Start small

```sh
go run ./cmd/casus demo
go test -race ./...
```

This standalone demo uses a temporary file, a simulated worker and public fixture keys. It tests the checker without needing another checkout.

## Run the five-project exercise

Use Go 1.26 or later, Python 3.11 or later, and a Linux or macOS host. Start with sibling checkouts of [Testis](https://github.com/WillBeebe/testis) (includes Tessera and Forma), [Portus](https://github.com/WillBeebe/portus) and Casus. The [cooperation workflow](.github/workflows/cooperation.yml) records the tested companion revisions. Review those projects before running local code.

From the parent directory, run the following commands. Go may need to download dependencies on the first build.

```bash
set -eu
out=$(mktemp -d)
go -C testis build -o "$out/" ./cmd/tessera ./cmd/forma ./cmd/testis
for project in portus casus; do
  (cd "$project" && go build -o "$out/$project" "./cmd/$project")
done
python3 casus/scripts/cooperate.py --bin-dir "$out" \
  --source testis/forma/examples/digest/main.go --reports "$out/reports"
```

The [exercise](scripts/cooperate.py) starts real processes from the supplied tools directory. It uses temporary keys, local files and two fresh build caches. The output binary is never executed. A full run can take several minutes.

| Test | What must happen |
| --- | --- |
| Tessera pairing | Pin a different public identity for each role. |
| Forma recipe | Reject an edited source file before creating an output. Build the reviewed source twice. |
| Missing witness | Testis returns `unavailable` while the owner has the only signed reply. |
| Disagreement | Sign a different result under a separate request. Testis reports `signed_mismatch` and identifies the first different byte. |
| Replay | Testis refuses that signed reply under the original request. |
| Portus interruption | Stop after one third of the artifact. Resume in another process without publishing a partial file. |
| Duplicate delivery | Refuse a second delivery and preserve the completed file. |
| Final check | Testis verifies both signatures and both files. Casus checks that the drill met its expectations. |

A successful run leaves five `agent-report/v1` JSON files. To see them together, build [Legatus](https://github.com/WillBeebe/legatus) from a sixth sibling checkout.

```bash
(cd legatus && go build -o "$out/legatus" ./cmd/legatus)
"$out/legatus" render -strict -dir "$out/reports" -out "$out/dashboard.html"
```

## What the result means

A zero script exit means the **whole drill** passed. A failed run may leave partial reports. Choose a new output directory for a retry. Temporary private keys, files, signed requests and replies are discarded at the end of the exercise. The reports summarize observations and cannot replace those original proofs.

The local exercise has one administrator. In CI a separate runner builds the same program and checks its recipe and artifact digests. Both runners share one administrative domain. Testing independent ownership still requires separate operators who approve their own inputs and retain their own trusted identity pins. Use the [Testis operator guide](https://github.com/WillBeebe/testis#run-a-reproduction) for that handoff.

## Check an observation file

Use `go run ./cmd/casus check --observations FILE` to check an existing `casus/observations/v1` record. The script prints one such record on success. The checker also accepts the `result.observations` object from a Casus report. The accepted fields and their types are defined in [casus.go](casus.go). The checker refuses missing, repeated, unknown or malformed fields. It cannot authenticate the observer.

The compiled CLI exits 0 on a passing record, or 1 for a failed check or invalid input. See the JSON status for `ok`, `attention` or `error`.

## Website

The static site for Casus lives in [site/](site/) and has no dependencies. Check it with `python3 site/build.py --check`, or run `python3 site/build.py` and serve `site/dist`. To deploy, set the Vercel root directory to `site`.
