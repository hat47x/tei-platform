#!/usr/bin/env python3
"""Observe that the next TEI generation uses a changed rule-shape definition (#2831 M3).

The positive-rule shape goemit enforces is the TEI definition in
reference/tei-rule-shape/definition, lowered by goemit into
internal/codegen/goemit/internal/ruleshape (M2). This script shows that a
change to that definition reaches the Rule→Go generator a TEI Stage builds,
with no hand-edited generated code, and that Stage2 does the same with the
Stage1 TEI as its driver.

Every build and every generation is started by a TEI binary through the
existing `tei self-build -child ... -artifact ...` entry, which records the
invoker and the invoked process separately. This script prepares the Stage0
seed, writes the one-word definition change into a scratch worktree, starts
the TEI processes, and compares what they recorded with expectations written
here by hand.

  stage0  external Go seed builds cmd/tei                        -> tei0 (not driven)
  stageN  teiN drives: Go build of cmd/tei                        -> teiN+1
          teiN drives: Go build of ruleshapegen                   -> genN
          teiN drives: Go build of the Rule→Go generator (HEAD)   -> rulegoN-before
          teiN drives: rulegoN-before over both probes            -> receipts before
          scratch worktree at HEAD; the definition change is written there
          teiN drives: genN over the changed definition           -> regenerated ruleshape
          teiN drives: Go build of the Rule→Go generator there    -> rulegoN-after
          teiN drives: rulegoN-after over both probes             -> receipts after
  stage1 uses tei0 as teiN; stage2 uses the tei1 Stage1 built.

The change turns the Relation rule from "not stated" into "stated". The
independent expectation is a swap: before the change a positive rule without a
Relation is generated and one with a Relation is refused by
tei.positive_validation.relation_id_is_not_stated; after it, the reverse.

It claims no Owner acceptance of the change, no Seed Trust and no Runtime
Authority. The change is a scratch edit made by this script, not a Studio save.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import shutil
import subprocess
import sys
from pathlib import Path

SCHEMA = "tei.reference.rule-shape-stage-reentry/v0"
DEFINITION = Path("reference/tei-rule-shape/definition")
DEFINITION_SOURCE = DEFINITION / "semantic/tei/positive-rule-shape.tei.md"
RULESHAPE = Path("internal/codegen/goemit/internal/ruleshape")
RELATION_FILE = RULESHAPE / "relation_id_is_not_stated_presence.go"
RULESHAPEGEN = "./internal/codegen/goemit/internal/ruleshapegen"
RULE_GO = "./tools/reference-rule-go-generator"
PROBES = Path("tools/reference-rule-shape-stage-reentry/probes")
RELATION_RULE = "tei.positive_validation.relation_id_is_not_stated"
CHANGE_FROM = "tei.positive_validation.relation_id is tei.rule_shape.not_stated"
CHANGE_TO = "tei.positive_validation.relation_id is tei.rule_shape.stated"
EXE = ".exe" if os.name == "nt" else ""

# The hand-written expectation, per probe: (outcome, rule the refusal names).
EXPECTED = {
    "before": {"without-relation": ("generated", None), "with-relation": ("refused", RELATION_RULE)},
    "after": {"without-relation": ("refused", RELATION_RULE), "with-relation": ("generated", None)},
}


def digest_bytes(raw: bytes) -> str:
    return "sha256:" + hashlib.sha256(raw).hexdigest()


def digest_file(path: Path) -> str:
    return digest_bytes(path.read_bytes())


def git(root: Path, *args: str) -> str:
    return subprocess.run(["git", "-C", str(root), *args], capture_output=True, text=True,
                          encoding="utf-8", check=True).stdout


def drive(tei: Path, child: Path, child_args: list[str], artifact: Path) -> dict:
    """Start one TEI process and return what it recorded about its child."""
    completed = subprocess.run(
        [str(tei), "self-build", "-child", str(child), "-child-arg", json.dumps(child_args),
         "-artifact", str(artifact)],
        capture_output=True, text=True, encoding="utf-8", check=False,
    )
    if completed.returncode != 0:
        raise RuntimeError(f"{tei.name} self-build did not complete the observation: {completed.stderr.strip()}")
    evidence = json.loads(completed.stdout)
    return {
        "invokerDigest": evidence.get("invokerDigest"),
        "invokedExecutableDigest": evidence.get("invoked", {}).get("executableDigest"),
        "invokedExitCode": evidence.get("invoked", {}).get("exitCode"),
        "artifactDigest": evidence.get("artifactCrossCheckedDigest"),
        "artifactCrossCheckMatched": evidence.get("artifactCrossCheckMatched"),
        "failureCause": evidence.get("failureCause"),
        # What actually sits on disk, read by this script and not by TEI.
        "artifactOnDisk": digest_file(artifact) if artifact.is_file() else None,
    }


def probe_result(receipt_path: Path) -> dict:
    if not receipt_path.is_file():
        return {"outcome": None}
    receipt = json.loads(receipt_path.read_text(encoding="utf-8"))
    named = None
    for d in receipt.get("diagnostics") or []:
        if d.get("code") == "INVALID_RULE_SHAPE":
            message = d.get("message", "")
            start = message.find("(fails ")
            if start >= 0:
                named = message[start + len("(fails "):message.find(")", start)]
    return {"schema": receipt.get("schema"), "outcome": receipt.get("outcome"),
            "refusedBy": named, "diagnosticCodes": [d.get("code") for d in receipt.get("diagnostics") or []]}


def run_stage(tei: Path, go_child: Path, repo: Path, supply: Path, work: Path, head: str,
              regenerate: bool = True) -> dict:
    work.mkdir(parents=True)

    def go_build(package: str, name: str, module: Path) -> tuple[Path, dict]:
        out = work / (name + EXE)
        return out, drive(tei, go_child, [
            "-repo", str(module), "-package", package, "-supply", str(supply),
            "-artifact-out", str(out), "-state", str(work / (name + "-state")),
        ], out)

    def probes(generator: Path, label: str) -> dict:
        results = {}
        for name in ("without-relation", "with-relation"):
            receipt = work / f"{label}-{name}.receipt.json"
            run = drive(tei, generator, ["-input", str(repo / PROBES / f"{name}.json"),
                                         "-artifact-out", str(receipt)], receipt) \
                if generator.is_file() else {"failureCause": "the generator was not built"}
            results[name] = {"run": run, **probe_result(receipt)}
        return results

    tei_out, tei_build = go_build("./cmd/tei", "tei", repo)
    gen, gen_build = go_build(RULESHAPEGEN, "ruleshapegen", repo)
    before_gen, before_build = go_build(RULE_GO, "rule-go-before", repo)
    stage = {
        "invokerPath": str(tei),
        "invokerOnDisk": digest_file(tei),
        "teiBuild": tei_build,
        "teiArtifactPath": str(tei_out),
        "ruleShapeGeneratorBuild": gen_build,
        "ruleGoBeforeBuild": before_build,
        "probesBefore": probes(before_gen, "before"),
    }

    checkout = work / "source"
    git(repo, "worktree", "add", "--detach", str(checkout), head)
    try:
        if git(checkout, "rev-parse", "HEAD").strip() != head:
            raise RuntimeError("scratch checkout revision mismatch")
        source = checkout / DEFINITION_SOURCE
        text = source.read_bytes()
        if text.count(CHANGE_FROM.encode()) != 1:
            raise RuntimeError("the definition does not hold the Relation rule exactly once")
        source.write_bytes(text.replace(CHANGE_FROM.encode(), CHANGE_TO.encode()))
        stage["changedDefinitionDigest"] = digest_file(source)
        manifest = work / "ruleshape-manifest.json"
        if not regenerate:
            # Negative control: the Source changes but nothing regenerates.
            stage["ruleShapeGeneration"] = {"failureCause": "skipped by --skip-regeneration"}
        elif gen.is_file():
            stage["ruleShapeGeneration"] = drive(tei, gen, [
                "-workspace", str(checkout / DEFINITION), "-out", str(checkout / RULESHAPE),
                "-manifest", str(manifest),
            ], manifest)
        else:
            stage["ruleShapeGeneration"] = {"failureCause": "ruleshapegen was not built"}
        stage["ruleShapeManifest"] = json.loads(manifest.read_text(encoding="utf-8")) if manifest.is_file() else None
        stage["changedPaths"] = sorted(git(checkout, "status", "--porcelain", "--untracked-files=all")
                                       .replace("\r", "").split("\n")[:-1])
        regenerated = (checkout / RELATION_FILE).read_text(encoding="utf-8")
        stage["regeneratedRelationDecision"] = {
            "digest": digest_file(checkout / RELATION_FILE),
            "selectsIsPresent": "tei.presence.is-present" in regenerated,
            "returnsPresent": "\treturn present\n" in regenerated,
        }
        after_gen, after_build = go_build(RULE_GO, "rule-go-after", checkout)
        stage["ruleGoAfterBuild"] = after_build
        stage["probesAfter"] = probes(after_gen, "after")
    finally:
        subprocess.run(["git", "-C", str(repo), "worktree", "remove", "--force", str(checkout)],
                       capture_output=True, text=True, encoding="utf-8", check=False)
    return stage


def driven_by(stage: dict, run: dict | None) -> bool:
    return bool(run) and run.get("invokerDigest") == stage["invokerOnDisk"] \
        and run.get("invokedExitCode") == 0 and run.get("artifactCrossCheckMatched") is True \
        and run.get("artifactDigest") is not None and run.get("artifactDigest") == run.get("artifactOnDisk")


def stage_holds(stage: dict) -> dict:
    runs = [stage["teiBuild"], stage["ruleShapeGeneratorBuild"], stage["ruleGoBeforeBuild"],
            stage.get("ruleShapeGeneration"), stage.get("ruleGoAfterBuild")]
    for label in ("probesBefore", "probesAfter"):
        runs += [p["run"] for p in (stage.get(label) or {}).values()]

    def by(label: str, build: str) -> bool:
        built = (stage.get(build) or {}).get("artifactDigest")
        return built is not None and all(
            p["run"].get("invokedExecutableDigest") == built for p in (stage.get(label) or {}).values())

    def matches(label: str, when: str) -> bool:
        got = stage.get(label) or {}
        return set(got) == set(EXPECTED[when]) and all(
            got[name]["outcome"] == outcome and got[name]["refusedBy"] == rule
            for name, (outcome, rule) in EXPECTED[when].items())

    expected_paths = sorted(f" M {p.as_posix()}" for p in (DEFINITION_SOURCE, RELATION_FILE))
    return {
        "everyStepDrivenByThisStageTEI": all(driven_by(stage, run) for run in runs),
        "shapeRegeneratedByThisStageGenerator": (stage.get("ruleShapeGeneration") or {}).get("invokedExecutableDigest")
            == stage["ruleShapeGeneratorBuild"].get("artifactDigest") is not None,
        "probesRunByThisStageGenerators": by("probesBefore", "ruleGoBeforeBuild") and by("probesAfter", "ruleGoAfterBuild"),
        "onlyTheDefinitionAndOneGeneratedFileChanged": stage.get("changedPaths") == expected_paths,
        "regeneratedDecisionIsTheChangedRule": all((stage.get("regeneratedRelationDecision") or {}).get(k) is True
                                                     for k in ("selectsIsPresent", "returnsPresent")),
        "beforeMatchesExpected": matches("probesBefore", "before"),
        "afterMatchesExpected": matches("probesAfter", "after"),
    }


def judge(stage1: dict, stage2: dict, sources_untouched: bool) -> dict:
    one, two = stage_holds(stage1), stage_holds(stage2)
    judgement = {
        "stage1": one,
        "stage2": two,
        "stage1TeiArtifactIsStage2Invoker": stage1["teiBuild"].get("artifactDigest") is not None
            and stage1["teiBuild"].get("artifactDigest") == stage2["invokerOnDisk"],
        "stagesRegeneratedTheSameShape": stage1.get("ruleShapeManifest") is not None
            and stage1.get("ruleShapeManifest") == stage2.get("ruleShapeManifest"),
        "repositorySourcesUntouched": sources_untouched,
    }
    judgement["nextGenerationUsesChangedDefinition"] = (
        all(one.values()) and all(two.values())
        and judgement["stage1TeiArtifactIsStage2Invoker"]
        and judgement["stagesRegeneratedTheSameShape"]
        and sources_untouched
    )
    return judgement


def self_test() -> None:
    """Check the judgement against hand-built records, without any build."""
    def run(invoker: str, executable: str = "sha256:exe", artifact: str = "sha256:a") -> dict:
        return {"invokerDigest": invoker, "invokedExecutableDigest": executable, "invokedExitCode": 0,
                "artifactDigest": artifact, "artifactCrossCheckMatched": True, "artifactOnDisk": artifact}

    def stage(invoker: str, tei_artifact: str) -> dict:
        probes = lambda when, built: {
            name: {"run": run(invoker, built), "outcome": outcome, "refusedBy": rule}
            for name, (outcome, rule) in EXPECTED[when].items()}
        return {
            "invokerOnDisk": invoker,
            "teiBuild": run(invoker, artifact=tei_artifact),
            "ruleShapeGeneratorBuild": run(invoker, artifact="sha256:gen"),
            "ruleGoBeforeBuild": run(invoker, artifact="sha256:before"),
            "ruleShapeGeneration": run(invoker, executable="sha256:gen", artifact="sha256:manifest"),
            "ruleGoAfterBuild": run(invoker, artifact="sha256:after"),
            "probesBefore": probes("before", "sha256:before"),
            "probesAfter": probes("after", "sha256:after"),
            "ruleShapeManifest": {"files": {"x.go": "sha256:x"}},
            "changedPaths": sorted(f" M {p.as_posix()}" for p in (DEFINITION_SOURCE, RELATION_FILE)),
            "regeneratedRelationDecision": {"selectsIsPresent": True, "returnsPresent": True},
        }

    good1, good2 = stage("sha256:tei0", "sha256:tei1"), stage("sha256:tei1", "sha256:tei2")
    assert judge(good1, good2, True)["nextGenerationUsesChangedDefinition"]
    cases = {
        "stage2 driven by another TEI": lambda s1, s2: s2.update(stage("sha256:other", "sha256:tei2")),
        "after unchanged": lambda s1, s2: s2["probesAfter"]["without-relation"].update(outcome="generated", refusedBy=None),
        "refused by another rule": lambda s1, s2: s1["probesBefore"]["with-relation"].update(
            refusedBy="tei.positive_validation.rule_id_is_stated"),
        "another file changed": lambda s1, s2: s1["changedPaths"].append(" M go.mod"),
        "generated by another executable": lambda s1, s2: s2["ruleShapeGeneration"].update(invokedExecutableDigest="sha256:x"),
        "probe run by an old generator": lambda s1, s2: s2["probesAfter"]["with-relation"]["run"].update(
            invokedExecutableDigest="sha256:before"),
        "stages disagree": lambda s1, s2: s2.update(ruleShapeManifest={"files": {}}),
        "decision not changed": lambda s1, s2: s1["regeneratedRelationDecision"].update(returnsPresent=False),
        "artifact not cross-checked": lambda s1, s2: s1["ruleGoAfterBuild"].update(artifactCrossCheckMatched=False),
    }
    for name, spoil in cases.items():
        s1, s2 = json.loads(json.dumps(good1)), json.loads(json.dumps(good2))
        spoil(s1, s2)
        assert not judge(s1, s2, True)["nextGenerationUsesChangedDefinition"], name
    assert not judge(good1, good2, False)["nextGenerationUsesChangedDefinition"], "sources touched"
    print("self-test: ok")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--repo", type=Path)
    parser.add_argument("--supply", type=Path, help="GOPROXY=file supply directory")
    parser.add_argument("--work", type=Path, help="new, empty work directory")
    parser.add_argument("--go", default="go", help="Stage0 seed Go executable")
    parser.add_argument("--self-test", action="store_true")
    parser.add_argument("--skip-regeneration", action="store_true",
                        help="negative control: change the definition but do not regenerate; must be judged false")
    args = parser.parse_args()
    if args.self_test:
        self_test()
        return 0
    if not (args.repo and args.supply and args.work):
        parser.error("--repo, --supply and --work are required")
    repo, supply, work = args.repo.resolve(), args.supply.resolve(), args.work.resolve()
    if work.exists():
        parser.error(f"--work already exists: {work}")
    go = shutil.which(args.go)
    if go is None:
        parser.error(f"Stage0 seed Go executable not found: {args.go}")
    head = git(repo, "rev-parse", "HEAD").strip()
    status_before = git(repo, "status", "--porcelain", "--untracked-files=no")
    definition_before = digest_file(repo / DEFINITION_SOURCE)
    generated_before = {p.name: digest_file(p) for p in sorted((repo / RULESHAPE).glob("*.go"))}

    stage0 = work / "stage0"
    stage0.mkdir(parents=True)

    def seed_build(package: str, name: str) -> Path:
        out = stage0 / (name + EXE)
        subprocess.run([go, "build", "-trimpath", "-o", str(out), package], cwd=repo, check=True,
                       env={**os.environ, "CGO_ENABLED": "0", "GOFLAGS": "", "GOTOOLCHAIN": "local"})
        return out

    tei0 = seed_build("./cmd/tei", "tei")
    go_child = seed_build("./tools/reference-go-build-with-supply", "go-build-with-supply")
    regenerate = not args.skip_regeneration
    stage1 = run_stage(tei0, go_child, repo, supply, work / "stage1", head, regenerate)
    tei1 = Path(stage1["teiArtifactPath"])
    if not tei1.is_file():
        raise RuntimeError(f"stage1 did not produce a TEI binary: {stage1['teiBuild'].get('failureCause')}")
    # The Stage2 driver is the Stage1 artifact itself, at the path Stage1 wrote it.
    stage2 = run_stage(tei1, go_child, repo, supply, work / "stage2", head, regenerate)

    untouched = (
        git(repo, "rev-parse", "HEAD").strip() == head
        and git(repo, "status", "--porcelain", "--untracked-files=no") == status_before
        and digest_file(repo / DEFINITION_SOURCE) == definition_before
        and {p.name: digest_file(p) for p in sorted((repo / RULESHAPE).glob("*.go"))} == generated_before
    )
    result = {
        "schemaVersion": SCHEMA,
        "sources": {
            "repoHead": head,
            "definitionSourceDigest": definition_before,
            "change": {"path": DEFINITION_SOURCE.as_posix(), "from": CHANGE_FROM, "to": CHANGE_TO},
            "probeDigests": {p.name: digest_file(p) for p in sorted((repo / PROBES).glob("*.json"))},
        },
        "stage0": {
            "nature": "external Go seed; not a driven process",
            "goExecutableDigest": digest_file(Path(go)),
            "goVersion": subprocess.run([go, "version"], capture_output=True, text=True, encoding="utf-8").stdout.strip(),
            "teiDigest": digest_file(tei0),
            "goBuildChildDigest": digest_file(go_child),
        },
        "stage1": stage1,
        "stage2": stage2,
        "negativeControl": args.skip_regeneration,
        "judgement": judge(stage1, stage2, untouched),
        "claimBoundary": "one host, one toolchain, one supply; the Go build child is the Stage0 seed's in both "
                         "stages; the definition change is a scratch edit in a same-HEAD worktree, not a Studio "
                         "save or Owner acceptance; no Seed Trust or Runtime Authority is claimed",
    }
    json.dump(result, sys.stdout, indent=2)
    print()
    return 0 if result["judgement"]["nextGenerationUsesChangedDefinition"] else 1


if __name__ == "__main__":
    sys.exit(main())
