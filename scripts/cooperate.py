#!/usr/bin/env python3
"""Exercise the actual five CLIs using ephemeral keys and fresh local builds."""

import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import tempfile


def digest(path):
    with path.open("rb") as handle:
        return hashlib.file_digest(handle, "sha256").hexdigest()


def require(condition, detail):
    if not condition:
        raise RuntimeError(detail)


def exercise(bins, source, root, reports):
    def run(tool, *args, expect=0, save=False):
        completed = subprocess.run(
            [bins / tool, *map(str, args)], capture_output=True, timeout=300, cwd=root
        )
        if completed.returncode != expect:
            raise RuntimeError(
                f"{tool} {args[0]} returned {completed.returncode}, expected {expect}. "
                f"{completed.stderr.decode(errors='replace')}"
            )
        report = json.loads(completed.stdout)
        status = {0: "ok", 1: "error", 2: "attention", 3: "attention"}[expect]
        require(report["schema"] == "agent-report/v1" and report["project"] == tool
                and report["status"] == status, f"unexpected {tool} report")
        if save:
            with (reports / f"{tool}.json").open("xb") as output:
                output.write(completed.stdout)
        return report["result"], completed.returncode

    # These roles share one administrator in the exercise. Separate owners
    # must confirm both IDs independently when using the tools for real work.
    roles = ("owner", "witness")
    identities = {}
    sources = {}
    artifacts = {}
    replies = {}
    for role in roles:
        directory = root / role
        key, _ = run("tessera", "keygen", "--dir", directory, "--label", role)
        identities[role] = key["public_id"]
        sources[role] = directory / "main.go"
        sources[role].write_bytes(source.read_bytes())
        artifacts[role] = directory / "output"
        replies[role] = directory / "reply.json"
    pair = root / "pair.json"
    pins, _ = run("tessera", "pair",
                  "--owner", root / "owner/public.json", "--owner-id", identities["owner"],
                  "--witness", root / "witness/public.json", "--witness-id", identities["witness"],
                  "--out", pair, save=True)
    require(digest(pair) == pins["pair_sha256"], "stored pair changed")
    recipe = root / "recipe.json"
    run("forma", "plan", "--source", sources["owner"], "--out", recipe)
    request = root / "request.json"

    def common(role, challenge=request):
        return ["--pair", pair, "--pair-sha256", pins["pair_sha256"], "--request", challenge,
                "--source", sources[role], "--recipe", recipe]

    run("testis", "request", *common("owner"), "--key", root / "owner/private.json")
    run("testis", "inspect", *common("witness"))

    altered = root / "edited.go"
    altered.write_bytes(sources["owner"].read_bytes() + b"\n// stale source\n")
    _, bad_input = run("forma", "build", "--source", altered, "--recipe", recipe,
                       "--out", root / "unapproved", expect=1)
    require(not (root / "unapproved").exists(), "changed source produced an output")

    def sign(role, artifact, reply, challenge=request):
        run("testis", "respond", *common(role, challenge), "--role", role,
            "--key", root / role / "private.json", "--artifact", artifact, "--reply", reply)

    def compare(reply, artifact, code, challenge=request, original=replies["owner"]):
        return run("testis", "compare", *common("owner", challenge),
                   "--owner-reply", original, "--owner-file", artifacts["owner"],
                   "--witness-reply", reply, "--witness-file", artifact, expect=code, save=code == 0)[0]

    for role in roles:
        build, _ = run("forma", "build", "--source", sources[role], "--recipe", recipe,
                       "--out", artifacts[role], save=role == "owner")
        require(build["artifact_sha256"] == digest(artifacts[role]), "build digest changed")
        sign(role, artifacts[role], replies[role])
        if role == "owner":
            missing = compare(replies["witness"], artifacts["witness"], 3)

    # Use a separate request for the disagreement drill. Neither signer should
    # attest two different answers to the same request.
    challenge = root / "second-request.json"
    original = root / "second-owner.json"
    run("testis", "request", *common("owner", challenge), "--key", root / "owner/private.json")
    sign("owner", artifacts["owner"], original, challenge)
    other = root / "conflict"
    other.write_bytes(artifacts["witness"].read_bytes() + b"!")
    other_reply = root / "conflict.json"
    sign("witness", other, other_reply, challenge)
    conflict = compare(other_reply, other, 2, challenge, original)
    # A signed answer from that drill cannot be replayed here.
    compare(other_reply, other, 1)
    require(conflict["first_difference"] == artifacts["owner"].stat().st_size,
            "unexpected first different byte")

    approved, _ = run("testis", "verify", *common("owner"), "--role", "witness",
                      "--reply", replies["witness"])
    require(approved["sha256"] == digest(artifacts["owner"]) and
            approved["size"] == artifacts["owner"].stat().st_size, "local approval refused")
    dest = root / "delivered"
    transfer = ["receive", "--source", artifacts["witness"], "--dest", dest,
                "--sha256", approved["sha256"], "--size", approved["size"]]
    limit = approved["size"] // 3
    _, interrupted = run("portus", *transfer, "--max-bytes", limit, expect=2)
    require(not dest.exists(), "incomplete transfer became visible")
    delivered, _ = run("portus", *transfer, save=True)
    require(delivered["resumed_bytes"] == limit, "progress lost between processes")
    before = dest.stat()
    _, duplicate = run("portus", *transfer, expect=1)
    final = compare(replies["witness"], dest, 0)
    observations = {
        "schema": "casus/observations/v1",
        "artifact_bytes": approved["size"],
        "artifact_sha256": approved["sha256"],
        "received_sha256": digest(dest),
        "resumed_bytes": delivered["resumed_bytes"],
        "interruption_exit": interrupted,
        "duplicate_exit": duplicate,
        "duplicate_unchanged": before.st_ino == dest.stat().st_ino
                               and before.st_mtime_ns == dest.stat().st_mtime_ns,
        "bad_input_exit": bad_input,
        "missing_verdict": missing["verdict"],
        "conflict_verdict": conflict["verdict"],
        "final_verdict": final["verdict"],
    }
    checks = root / "observations.json"
    checks.write_text(json.dumps(observations), encoding="utf-8")
    run("casus", "check", "--observations", checks, save=True)
    return observations


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bin-dir", required=True, type=Path, help="directory of five trusted local tools")
    parser.add_argument("--source", required=True, type=Path, help="reviewed, single-file Go program")
    parser.add_argument("--reports", required=True, type=Path, help="fresh directory for five Legatus reports")
    args = parser.parse_args()
    reports = args.reports.resolve()
    reports.mkdir(mode=0o700)
    with tempfile.TemporaryDirectory(prefix="casus-") as tmp:
        observations = exercise(args.bin_dir.resolve(), args.source.resolve(), Path(tmp).resolve(), reports)
    print(json.dumps(observations, indent=2))


if __name__ == "__main__":
    main()
