# Try Casus locally

Exercise a missing witness, a disagreement and an interrupted delivery with the real tools, and check each recovery against the expected outcome.

- Source: https://github.com/WillBeebe/casus
- Collection: https://catena.fyi (Catena, infrastructure for verifiable multi-agent cooperation)

## Start small

The standalone demo uses a temporary file, a simulated worker and public fixture keys. It needs no other checkout.

```sh
git clone https://github.com/WillBeebe/casus.git
cd casus
go run ./cmd/casus demo
```

## Build the tools

From the parent directory of sibling checkouts of Testis, Portus and Casus, build the five commands. Review those projects before running local code.

This step needs Testis and Portus cloned beside Casus. Run it from their parent directory: https://github.com/WillBeebe/casus#run-the-five-project-exercise

```sh
set -eu
out=$(mktemp -d)
go -C testis build -o "$out/" ./cmd/tessera ./cmd/forma ./cmd/testis
for project in portus casus; do
  (cd "$project" && go build -o "$out/$project" "./cmd/$project")
done
```

## Run the exercise

The exercise starts real processes from the tools directory. A full run can take several minutes and leaves five reports.

```sh
python3 casus/scripts/cooperate.py --bin-dir "$out" \
  --source testis/forma/examples/digest/main.go --reports "$out/reports"
```

## Limits

The exercise starts real processes from the supplied tools directory. Review the companion projects before running local code.
