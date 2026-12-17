#!/usr/bin/env python3
"""Static exclusion/leak inspection of the two REAL E1 artifacts (Issue #1182).

  python -I inspect_artifact_exclusion.py --api <linux api binary> \
      --browser <browser asset directory> [--profile json-api|frozen-world] \
      [--go go] [--out result.json]

(i)  API binary: every symbol reported by `go tool nm` is checked against a
     FORBIDDEN list (presentation, Studio/Desktop host, authoring/compiler front
     ends, test fixtures). Known, documented intrusion (the design-time
     Workspace loader that README.md states the API executable still contains)
     is kept in a separate ALLOWLIST: it is counted and reported, never silently
     accepted, and a `tei/...` package that is in neither list is a NEW
     deviation and fails. The `frozen-world` profile has an empty allowlist.
(ii) Browser directory: all bytes of every file are scanned for synthetic
     credentials, server-only import names, DSN strings and source map
     references.
(iii) A JSON receipt reports inspected-symbol count, forbidden hits and the
     allowlist count. Exit status is 0 only when everything passes.

This is a diagnostic, byte/symbol level observation. It does NOT prove absence
of arbitrary secrets, absence of reachable code (nm lists linked symbols, not
what is executed), production readiness or Builder/Lock authority.
"""
import argparse
import hashlib
import json
import os
import re
import runpy
import subprocess
import sys

sys.dont_write_bytecode = True

# A package path token must not be preceded by another path character, so that
# `html/template` does not match inside `example.com/html/template`. Go's
# `type:.eq.html/template.state` style prefixes (`.eq.`, `.hash.`) are allowed.
_LB = r"(?:(?<![\w.~/-])|(?<=\.eq\.)|(?<=\.hash\.))"
_END = r"(?=[./)\]*,\s]|$)"


def _pkg(path):
    return re.compile(_LB + re.escape(path) + _END)


# --------------------------------------------------------------------------
# FORBIDDEN: any hit fails, in every profile. (id, matcher, rationale)
# --------------------------------------------------------------------------
FORBIDDEN = (
    ("html/template", _pkg("html/template"),
     "Server-side HTML presentation. tei-api-only-isolation-ci.yml excludes "
     "custom_ui.go/server.go via tei_api_only and checks the 'Custom Submit UI' "
     "marker; #1182 keeps presentation in the Browser unit only."),
    ("text/template", _pkg("text/template"),
     "Template engine behind the presentation path (html/template wraps it); "
     "same rationale as html/template, also covers text/template/parse."),
    ("tei/internal/studiohost", _pkg("tei/internal/studiohost"),
     "Studio host: build/authoring tool, not a runtime unit (#1182 issue text "
     "excludes build-time Editor/Compiler and the Studio Wails Host)."),
    ("tei/internal/desktophost", _pkg("tei/internal/desktophost"),
     "Desktop/Studio host (#1182 non-goal: Desktop implementation)."),
    ("tei/internal/workbench", _pkg("tei/internal/workbench"),
     "Authoring workbench; build-time Editor side (#1182 item 2)."),
    ("tei/internal/xeadsource", _pkg("tei/internal/xeadsource"),
     "Legacy source importer/classifier: build-time Compiler input side."),
    ("tei/internal/scenariotest", _pkg("tei/internal/scenariotest"),
     "Scenario test harness / fixtures; must not ship in a runtime unit."),
    ("tei/internal/sourceacceptance", _pkg("tei/internal/sourceacceptance"),
     "Source Acceptance verification (authority side); not a runtime unit."),
    ("tei/cmd", _pkg("tei/cmd"),
     "TEI CLI / Studio command packages (tei, tei-studio) are tools, not API."),
    ("testing", _pkg("testing"),
     "Go test framework / httptest-style fixtures must not link into a "
     "production unit."),
    ("net/http/httptest", _pkg("net/http/httptest"),
     "Test server fixtures; synthetic-only, never in a runtime unit."),
    ("go/parser", _pkg("go/parser"),
     "Go compiler front end (Compiler is build-time only, #1182 item 2)."),
    ("go/types", _pkg("go/types"),
     "Go compiler type checker (build-time Compiler, #1182 item 2)."),
    ("go/build", _pkg("go/build"),
     "Go build tool library (build-time only)."),
    ("main.presentation-symbols",
     re.compile(_LB + r"main\.(?:\(\*\w+\)\.)?"
                r"(?:handleCustomSubmit|handleIndex|renderCustomSubmit|"
                r"referenceScenarioTemplates)\b"),
     "Presentation entry points present in the tei_order_only (HTML) build and "
     "absent from tei_api_only; observed by diffing the two real binaries and "
     "mirrored by the forbidden-source list in tei-api-only-isolation-ci.yml."),
)

# --------------------------------------------------------------------------
# KNOWN INTRUSION (allowlist, json-api profile only). README.md: "APIバイナリは
# 現段階では設計時Workspace/Driver機構を含みます". These are exactly the tei
# packages in the `go list -deps` closure of the tei_order_only,tei_api_only
# build that are absent from the closure of the tei_frozen_world build (a
# symbol diff of one Go version is not reliable: whether a data-only package
# shows up in nm depends on the Go version, e.g. only as `type:.eq.` symbols).
# --------------------------------------------------------------------------
# Type-only linkage from postgresquery.Runner's Go package. The same
# package also defines optional acquisition-observation functions that use
# functioncontext, but this Web read never calls those functions. Count only
# equality/hash type descriptors as a visible intrusion. Executable functions
# from this package are still unexpected and fail the API boundary check.
TYPE_ONLY_LINKAGE = ("tei/internal/functioncontext",)

KNOWN_INTRUSION = (
    "tei/internal/workspace",
    "tei/internal/syntax",
    "tei/internal/sourceindex",
    "tei/internal/plugin/implementation",
    "tei/core/subject",
    "tei/internal/subject",
    "tei/internal/deployment/executor",
    "tei/internal/stdlib",
    "tei/internal/validation",
)

# Runtime mechanism that #1182 item 3 requires the API to keep (Driver,
# Realization, Authorization, Validation, Legacy Authentication). Anything under
# tei/ that is in neither this set nor KNOWN_INTRUSION is a new deviation.
RUNTIME_EXPECTED = (
    "tei/core/effect",
    "tei/core/generation",
    "tei/core/identity",
    "tei/internal/composition",
    # Data-model packages in BOTH the tei_api_only and tei_frozen_world import
    # closures (`go list -deps`). They can show up only as `type:.eq.<pkg>.T`
    # symbols, so whether they are linked depends on the Go version (seen in CI
    # on Go 1.26, absent in a local Go 1.27 build).
    "tei/internal/application",
    "tei/internal/application/release",
    "tei/internal/releaseplan",
    "tei/internal/database",
    # Relation Query SQL is built at runtime by the PostgreSQL and SQLite
    # executors (internal/driver/queryruntime/*/executor.go ->
    # driver.RelationQuerySQL -> sqlgen). It arrived here in 41de7910a (#4415).
    "tei/internal/database/sqlgen",
    "tei/internal/database/migration",
    "tei/internal/database/persistence",
    "tei/internal/database/physical",
    "tei/internal/database/release",
    "tei/internal/environment",
    "tei/internal/query",
    "tei/internal/resource",
    "tei/internal/semantic",
    "tei/internal/driver",
    # The API-only profile answers the same read the browser profile does,
    # so it links the row reader and the SQL generator those answers need.
    # Both are runtime coverage the json-api profile already claims, not
    # presentation; they are listed here rather than in KNOWN_INTRUSION
    # because they are part of the same read the API must serve. (The SQL
    # generator, tei/internal/database/sqlgen, is listed once, above.)
    "tei/internal/driver/validationread",
    "tei/internal/driver/queryresult",
    "tei/internal/permission",
    "tei/internal/plugin",
    "tei/internal/realization",
    "tei/internal/security/effectcommit/postgres",
    "tei/internal/security/legacyauth",
    "tei/internal/security/legacyauthorization",
    "tei/internal/semantic/capabilityinvoke",
    "tei/internal/semantic/derivationref",
    "tei/internal/semantic/validationeval",
    "tei/reference/web-composition/go-host",
    # web-composition/go-host verifies an identity link itself: it imports
    # tei/internal/security/decidedbinding (the merged identity-link and
    # person-link component, #8532) and .../identitylink/oidclogin, so the
    # API-only build links those and their JWS/claim helpers transitively.
    # Measured on origin/main befd5b209f (before the merge, the first line was
    # tei/internal/security/identitylink): `go list -deps -tags
    # tei_order_only,tei_api_only ./tools/reference-first-web-target` lists
    #   tei/internal/security/decidedbinding
    #   tei/internal/security/identitylink/oidcclaim
    #   tei/internal/security/identitylink/oidcjws
    #   tei/internal/security/identitylink/oidclogin
    # and go-host is already runtime coverage, so its own verification
    # dependencies are runtime too. They are listed here rather than in
    # KNOWN_INTRUSION because they are not build-time or presentation code:
    # the API uses them to verify an identity link.
    # INTERIM (#6963 class b): the artifact should not need tei/internal for
    # this; migration and removal from this list: #7760.
    "tei/internal/security/decidedbinding",
    "tei/internal/security/identitylink/oidcclaim",
    "tei/internal/security/identitylink/oidcjws",
    "tei/internal/security/identitylink/oidclogin",
    # The API-only build also links the startup settings closure: the Target's
    # own startup reads its settings (tools/reference-first-web-target imports
    # tei/internal/settingsenv and tei/internal/settingstartup directly), and
    # the Workspace loader pulls settingsenv/settingsop when it loads.
    # Measured on origin/main 9da7d24d3d: `go list -deps -json -tags
    # tei_order_only,tei_api_only ./tools/reference-first-web-target` shows
    #   tei/tools/reference-first-web-target -> tei/internal/settingsenv
    #   tei/tools/reference-first-web-target -> tei/internal/settingstartup
    #   tei/internal/settingstartup -> tei/internal/settingsenv
    # so settingsenv is a direct runtime import of the API unit, not a stray.
    # INTERIM (#6963 class b): the artifact should not need tei/internal for
    # startup settings; migration and removal from this list: #7761.
    "tei/internal/settingsenv",
    "tei/internal/settingstartup",
    "tei/internal/settingsop",
    # The startup type check reads each resolved environment value as its
    # declared type before the port opens. The Target's own startup calls the
    # reader directly (tools/reference-first-web-target imports
    # tei/internal/settingtype for the check), and the reader is a leaf that
    # imports neither settingsenv nor settingstartup: the dependency direction
    # is the caller passing the reader in. Measured on feat/settings-type-reader
    # c92432382: `go list -deps -json -tags tei_order_only,tei_api_only
    # ./tools/reference-first-web-target` shows
    #   tei/tools/reference-first-web-target -> tei/internal/settingtype
    # so it is a direct runtime import of the API unit, not a stray.
    # INTERIM (#6963 class b): the artifact should not need tei/internal for
    # this; migration and removal from this list: #7761.
    "tei/internal/settingtype",
    # The decision-table evaluator moved out of internal/workspace into this
    # leaf package so the frozen-World build stops linking the Workspace loader
    # (#6871, merged as #7085). internal/driver/validationread imports it, and
    # the API-only profile answers the same read, so it is runtime coverage.
    "tei/internal/decisiontable",
    # The display-text route answers a message in the language the user asked
    # for. The leaf table shape (messagedecl) travels in the startup input, and
    # the resolver (messageresolve) matches the requested tag and substitutes a
    # delegated column's current text. Both are runtime coverage of the API
    # unit: the Target imports messageresolve for the route, and messagedecl is
    # the shape both the loader's projection and the resolver read. Measured on
    # feat/display-text-route f0c3bf8a19: `go list -deps -tags
    # tei_order_only,tei_api_only ./tools/reference-first-web-target` shows
    #   tei/tools/reference-first-web-target -> tei/internal/messageresolve
    #   tei/internal/messageresolve -> tei/internal/messagedecl
    # Neither pulls the Workspace loader or the syntax parser: the frozen-World
    # closure check (tei/internal/(workspace|syntax) absent) still passes.
    "tei/internal/messagedecl",
    "tei/internal/messageresolve",
    "tei/tools/reference-first-web-target/sharedprojection",
)
# Sanity: the binary must really be a linked Go program with the runtime core.
REQUIRED_PRESENT = ("tei/internal/driver",)

PROFILES = ("json-api", "frozen-world")
_TEI_PKG = re.compile(_LB + r"(tei/(?:[\w~-]+/)*[\w~-]+)(?=[.\s/)\]*,]|$)")
_NM_LINE = re.compile(r"^\s*(?:[0-9a-fA-F]+\s+)?[A-Za-z?]\s+(.+?)\s*$")


def parse_nm(text):
    names = []
    for line in text.splitlines():
        match = _NM_LINE.match(line)
        if match:
            names.append(match.group(1))
    return names


def analyze_symbols(names, profile="json-api"):
    if profile not in PROFILES:
        raise ValueError("unknown profile: " + profile)
    forbidden = {}
    intrusion = {}
    runtime = {}
    unexpected = {}
    for name in names:
        for ident, pattern, _why in FORBIDDEN:
            if pattern.search(name):
                hit = forbidden.setdefault(ident, {"count": 0, "examples": []})
                hit["count"] += 1
                if len(hit["examples"]) < 3:
                    hit["examples"].append(name[:200])
        for pkg in set(_TEI_PKG.findall(name)):
            if pkg in TYPE_ONLY_LINKAGE:
                type_only = (name.startswith("type:.eq." + pkg + ".") or
                             name.startswith("type:.hash." + pkg + "."))
                if type_only:
                    intrusion[pkg] = intrusion.get(pkg, 0) + 1
                else:
                    unexpected[pkg] = unexpected.get(pkg, 0) + 1
            elif pkg in KNOWN_INTRUSION:
                intrusion[pkg] = intrusion.get(pkg, 0) + 1
            elif pkg in RUNTIME_EXPECTED:
                runtime[pkg] = runtime.get(pkg, 0) + 1
            elif not any(p.search(pkg) for _i, p, _w in FORBIDDEN):
                unexpected[pkg] = unexpected.get(pkg, 0) + 1
    if profile == "frozen-world":
        # Build-time loader packages are forbidden outright in this profile.
        for pkg, count in intrusion.items():
            forbidden["frozen-world:" + pkg] = {"count": count, "examples": [pkg]}
        intrusion = {}
    missing = [p for p in REQUIRED_PRESENT if p not in runtime]
    if not any(n.startswith("main.main") for n in names):
        missing.append("main.main")
    failures = []
    if not names:
        failures.append("no symbols: stripped or non-Go binary cannot be inspected")
    failures += ["forbidden symbol/package: " + k for k in sorted(forbidden)]
    failures += ["unexpected tei package (not in runtime or allowlist): " + k
                 for k in sorted(unexpected)]
    failures += ["required runtime symbol missing: " + m for m in missing]
    return {
        "profile": profile,
        "symbolsInspected": len(names),
        "forbiddenHitCount": sum(v["count"] for v in forbidden.values()),
        "forbiddenHits": forbidden,
        "knownIntrusionPackageCount": len(intrusion),
        "knownIntrusionSymbolCount": sum(intrusion.values()),
        "knownIntrusionAllowlisted": intrusion,
        "runtimePackagesObserved": sorted(runtime),
        "unexpectedTeiPackages": unexpected,
        "failures": failures,
        "passed": not failures,
    }


# --------------------------------------------------------------------------
# Effective allowance (#6963 C3). The three tables above only matter through
# analyze_symbols, and moving a package between them can widen what is accepted
# while their union stays the same (KNOWN_INTRUSION -> RUNTIME_EXPECTED drops the
# frozen-world rejection; TYPE_ONLY_LINKAGE accepts type descriptors without
# showing up anywhere else). So the allowance is MEASURED by running the judge on
# one synthetic symbol per profile x package x symbol kind, not re-derived from
# the tables. The PR gate compares the candidate with the inspector at the
# exact base revision. effective_allowance.json records the measured allowance
# for review and for tests run without a base revision.
# --------------------------------------------------------------------------
SYMBOL_KINDS = {
    "type-descriptor": "type:.eq.{pkg}.T",
    "code": "{pkg}.Run",
}
ALLOWANCE_PATH = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                              "effective_allowance.json")


def table_problems():
    """Duplicates inside a table and packages listed in two tables."""
    tables = {"KNOWN_INTRUSION": KNOWN_INTRUSION, "RUNTIME_EXPECTED": RUNTIME_EXPECTED,
              "TYPE_ONLY_LINKAGE": TYPE_ONLY_LINKAGE}
    problems = []
    for name, table in sorted(tables.items()):
        for pkg in sorted({p for p in table if table.count(p) > 1}):
            problems.append("%s lists %s more than once" % (name, pkg))
    names = sorted(tables)
    for i, first in enumerate(names):
        for second in names[i + 1:]:
            for pkg in sorted(set(tables[first]) & set(tables[second])):
                problems.append("%s is in both %s and %s" % (pkg, first, second))
    return problems


def allowance_packages(policy):
    return set(policy["KNOWN_INTRUSION"]) | set(policy["RUNTIME_EXPECTED"]) | set(policy["TYPE_ONLY_LINKAGE"])


def effective_allowance(policy=None, packages=None):
    """profile -> {package: [symbol kinds that revision's inspector accepts]}."""
    if policy is None:
        policy = globals()
    if packages is None:
        packages = allowance_packages(policy)
    base = ["main.main"] + [p + ".Run" for p in policy["REQUIRED_PRESENT"]]
    analyze = policy["analyze_symbols"]
    allowance = {}
    for profile in policy["PROFILES"]:
        table = {}
        for pkg in sorted(packages):
            kinds = [kind for kind, probe in sorted(SYMBOL_KINDS.items())
                     if analyze(base + [probe.format(pkg=pkg)], profile)["passed"]]
            if kinds:
                table[pkg] = kinds
        allowance[profile] = table
    return allowance


# Reviewed package renames: {new package: old package}. A pure rename moves the
# same allowance to a new import path, which the entry-wise comparison below
# cannot tell from a widening. A declaration here (a diff in this gate file,
# reviewed like any policy change) is honoured by compare_allowance only when
# the candidate allowance of `new` equals the base allowance of `old` exactly
# and `old` is gone; anything else stays a plain widening.
#
# The declaration is a reviewer-attested assertion, NOT a proof that the code
# moved. The gate only adds mechanical sanity checks against the candidate tree
# (rename_tree_problems): `old` has no non-test .go file, `new` has some, and
# both share the same parent directory. It cannot compare the exported API of
# old and new (old is gone from the candidate and the base revision is not
# readable here), so the reviewer of the diff of this file must confirm what the
# new package contains. The repository has no CODEOWNERS file; no owner-review
# rule is enforced by this gate.
# #8532: the new package also contains the person-binding API (person.go:
# ResolvePerson, ProvisionPerson, RevokePerson, SubjectFromIdentityLink), so the
# allowance widens in substance, not as a pure rename. The owner decided that
# in #8532; the declaration attests that this code is intentionally part of the
# allowed binding package.
#
# Cleanup: after the rename is merged the base allowance no longer holds `old`.
# The inherited entry is then only a warning ("staleInherited"); remove it in a
# later PR. An entry that is new relative to the base policy and whose `old` is
# not in the base allowance fails ("stale").
# One-time exception for #8532, approved by the owner although the ruling on
# #8955 rejects declared moves. Do not add entries: once #8532 is merged, a
# follow-up PR removes this entry together with the rename mechanism.
PACKAGE_RENAMES = {
    "tei/internal/security/decidedbinding": "tei/internal/security/identitylink",  # #8532
}


def _go_files(root, package):
    """Non-test .go files directly in the directory of a `tei/...` package."""
    if not package.startswith("tei/") or ".." in package.split("/"):
        return None
    directory = os.path.join(root, *package[4:].split("/"))
    if not os.path.isdir(directory):
        return []
    return sorted(n for n in os.listdir(directory)
                  if n.endswith(".go") and not n.endswith("_test.go")
                  and os.path.isfile(os.path.join(directory, n)))


def rename_tree_problems(renames, root="."):
    """Sanity checks of declared renames against the candidate tree at root."""
    problems = []
    for new, old in sorted(renames.items()):
        old_files, new_files = _go_files(root, old), _go_files(root, new)
        if old_files is None or new_files is None:
            problems.append("%s <- %s: not a tei/ package path" % (new, old))
            continue
        if old_files:
            problems.append("%s <- %s: old package still has non-test .go files: %s"
                            % (new, old, ", ".join(old_files)))
        if not new_files:
            problems.append("%s <- %s: new package has no non-test .go files" % (new, old))
        if old.rpartition("/")[0] != new.rpartition("/")[0]:
            problems.append("%s <- %s: a rename must stay within the same parent directory" % (new, old))
    return problems


def _consumable_renames(before, after, renames):
    """{new: old} of the declarations that are a pure, one-to-one rename."""
    def packages(allowance):
        return {pkg for table in allowance.values() for pkg in table}
    def view(allowance, pkg):
        return {profile: set(table.get(pkg, ())) for profile, table in allowance.items()}
    before_pkgs, after_pkgs = packages(before), packages(after)
    profiles = set(before) | set(after)
    olds = list(renames.values())
    return {new: old for new, old in sorted(renames.items())
            if olds.count(old) == 1 and new != old
            and old in before_pkgs and old not in after_pkgs and new not in before_pkgs
            and all(view(after, new).get(p, set()) == view(before, old).get(p, set())
                    for p in profiles)}


def compare_allowance(before, after, renames=None, base_renames=None):
    """Lists "profile package kind" entries that after adds or drops.

    Declared renames that satisfy _consumable_renames are removed from both
    sides and reported under "renamed" as "new <- old". A declaration whose old
    package is not in the base allowance is "stale" (failing) when it is new
    relative to base_renames, else "staleInherited" (a warning)."""
    def flat(allowance, skip):
        return {"%s %s %s" % (profile, pkg, kind)
                for profile, table in allowance.items()
                for pkg, kinds in table.items() if pkg not in skip for kind in kinds}
    renames = renames or {}
    base_renames = base_renames or {}
    used = _consumable_renames(before, after, renames)
    old, new = flat(before, set(used.values())), flat(after, set(used))
    base_pkgs = {pkg for table in before.values() for pkg in table}
    return {"widened": sorted(new - old), "narrowed": sorted(old - new),
            "renamed": sorted("%s <- %s" % item for item in used.items()),
            "stale": sorted("%s <- %s" % (n, o) for n, o in renames.items()
                            if o not in base_pkgs and base_renames.get(n) != o),
            "staleInherited": sorted("%s <- %s" % (n, o) for n, o in renames.items()
                                     if o not in base_pkgs and base_renames.get(n) == o)}


def load_allowance(path=ALLOWANCE_PATH):
    with open(path, encoding="utf-8") as handle:
        return json.load(handle)


def sha256_file(path):
    digest = hashlib.sha256()
    size = 0
    with open(path, "rb") as handle:
        for block in iter(lambda: handle.read(1 << 20), b""):
            size += len(block)
            digest.update(block)
    return digest.hexdigest(), size


def run_nm(binary, go="go"):
    try:
        done = subprocess.run([go, "tool", "nm", binary], capture_output=True,
                              timeout=300, check=False)
    except (OSError, subprocess.SubprocessError) as error:
        raise SystemExit("go tool nm could not run: %s" % error)
    if done.returncode != 0:
        raise SystemExit("go tool nm failed: " + done.stderr.decode("utf-8", "replace")[:500])
    return done.stdout.decode("utf-8", "replace")


def inspect_api(binary, profile, go="go"):
    result = analyze_symbols(parse_nm(run_nm(binary, go)), profile)
    sha, size = sha256_file(binary)
    result.update({"path": os.path.basename(binary), "sha256": sha, "bytes": size})
    return result


# --------------------------------------------------------------------------
# Browser asset scan: every byte of every file. (id, bytes regex, rationale)
# --------------------------------------------------------------------------
BROWSER_PATTERNS = (
    ("synthetic-credential",
     re.compile(rb"(?:editor|viewer|wrong)-secret|reference/legacy-auth/"),
     "Synthetic Reference credentials used by smoke_json_api.py and "
     "real_browser_replay.mjs, and their fixture path; build_json_api.sh checks "
     "the same strings in index.html only."),
    ("private-key-block",
     re.compile(rb"-----BEGIN [A-Z ]*PRIVATE KEY-----"),
     "Private key material; Server/Resource secret must never be bundled."),
    ("cloud-access-key",
     re.compile(rb"\bAKIA[0-9A-Z]{16}\b"),
     "Well-known cloud access key id shape."),
    ("dsn",
     re.compile(rb"(?i)\b(?:postgres(?:ql)?|mysql|mariadb|mongodb(?:\+srv)?|redis|"
                rb"oracle|sqlserver)://"),
     "Database/connection DSN: the DB Provider is Server-only (#1182 item 2)."),
    ("dsn-keyword",
     re.compile(rb"(?i)\bsslmode=|\bpassword=[^\s&\"'<>]"),
     "libpq/keyword-form DSN or password parameter."),
    ("server-only-import",
     re.compile(rb"tei/internal/|github\.com/jackc/pgx|modernc\.org/sqlite|"
                rb"go-ora|database/sql|workspace\.Load|driver\.NewResolver|"
                rb"html/template"),
     "Server-only Provider / Workspace loader / Driver names; build_json_api.sh "
     "and migrate_browser.py check a subset of these in index.html only."),
    ("server-only-js-module",
     re.compile(rb"(?:require\(\s*|from\s+|import\s*\(\s*|import\s+)[\"'](?:pg|mysql2?|"
                rb"sqlite3|better-sqlite3|oracledb|(?:node:)?(?:fs|child_process))[\"']"),
     "Server-side Node modules imported by Browser JS."),
    ("source-map-reference",
     re.compile(rb"(?m)sourceMappingURL|^//[#@]\s*sourceURL="),
     "Source map reference exposes build inputs (#1182 item 2 / README forbids)."),
    ("native-executable",
     re.compile(rb"\A(?:\x7fELF|MZ\x90\x00|\x00asm|\xcf\xfa\xed\xfe)", re.S),
     "A compiled executable/WebAssembly module inside the Browser unit."),
)


def scan_browser(root):
    if not os.path.isdir(root):
        raise SystemExit("browser path is not a directory: " + root)
    files = []
    hits = {}
    for base, dirs, names in os.walk(root):
        dirs.sort()
        # os.walk lists a directory symlink in `dirs` but never descends into
        # it, so its target would be neither scanned nor reported.
        for name in dirs:
            if os.path.islink(os.path.join(base, name)):
                link = os.path.relpath(os.path.join(base, name), root).replace(os.sep, "/")
                hits.setdefault("symlink", []).append(link + "/")
        for name in sorted(names):
            files.append(os.path.join(base, name))
    scanned_bytes = 0
    for path in files:
        rel = os.path.relpath(path, root).replace(os.sep, "/")
        if os.path.islink(path):
            hits.setdefault("symlink", []).append(rel)
            continue
        if rel.lower().endswith(".map"):
            hits.setdefault("source-map-file", []).append(rel)
        with open(path, "rb") as handle:
            data = handle.read()
        scanned_bytes += len(data)
        for ident, pattern, _why in BROWSER_PATTERNS:
            if pattern.search(data):
                hits.setdefault(ident, []).append(rel)
    failures = ["browser leak/inclusion: %s in %s" % (k, ", ".join(v))
                for k, v in sorted(hits.items())]
    if "index.html" not in {os.path.relpath(p, root).replace(os.sep, "/") for p in files}:
        failures.append("browser/index.html missing")
    return {
        "filesScanned": len(files),
        "bytesScanned": scanned_bytes,
        "patternsApplied": len(BROWSER_PATTERNS) + 2,
        "hits": hits,
        "hitCount": sum(len(v) for v in hits.values()),
        "failures": failures,
        "passed": not failures,
    }


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    parser.add_argument("--api", help="Linux API executable")
    parser.add_argument("--browser", help="Browser asset directory")
    allowance = parser.add_mutually_exclusive_group()
    allowance.add_argument("--write-allowance", metavar="PATH",
                           help="write the measured effective allowance and exit")
    allowance.add_argument("--compare-to-policy", metavar="PATH",
                           help="fail on widening relative to an inspector from a trusted base checkout")
    parser.add_argument("--repo-root", default=".",
                        help="checked-out candidate tree used to sanity-check renames (default: cwd)")
    parser.add_argument("--profile", choices=PROFILES, default="json-api")
    parser.add_argument("--go", default=os.environ.get("TEI_GO", "go"))
    parser.add_argument("--out", help="write the JSON receipt here too")
    args = parser.parse_args(argv)
    if args.write_allowance or args.compare_to_policy:
        problems = table_problems()
        if problems:
            sys.stderr.write("\n".join(problems) + "\n")
            return 1
    if args.compare_to_policy:
        baseline = runpy.run_path(args.compare_to_policy)
        candidate = globals()
        packages = allowance_packages(baseline) | allowance_packages(candidate)
        diff = compare_allowance(effective_allowance(baseline, packages),
                                 effective_allowance(candidate, packages),
                                 candidate["PACKAGE_RENAMES"], baseline.get("PACKAGE_RENAMES", {}))
        used = {tuple(item.split(" <- ")) for item in diff["renamed"]}
        diff["renameTreeProblems"] = rename_tree_problems(
            {new: old for new, old in used}, args.repo_root)
        print(json.dumps(diff, indent=2))
        return int(bool(diff["widened"] or diff["stale"] or diff["renameTreeProblems"]))
    if args.write_allowance:
        text = json.dumps(effective_allowance(), indent=2, sort_keys=True) + "\n"
        with open(args.write_allowance, "w", encoding="utf-8", newline="\n") as handle:
            handle.write(text)
        return 0
    if not args.api or not args.browser:
        parser.error("--api and --browser are required")
    api = inspect_api(args.api, args.profile, args.go)
    browser = scan_browser(args.browser)
    result = {
        "kind": "diagnostic-artifact-exclusion-static-inspection",
        "api": api,
        "browser": browser,
        "passed": api["passed"] and browser["passed"],
        "notProven": [
            "nm lists linked symbols, not reachable or executed code",
            "browser scan is pattern based; it cannot prove absence of arbitrary secrets",
            "known Workspace/Driver intrusion in the json-api profile is allowlisted, not removed",
            "no Builder/Lock/Acceptance authority and no production readiness",
        ],
    }
    text = json.dumps(result, indent=2, ensure_ascii=False, sort_keys=True) + "\n"
    sys.stdout.write(text)
    if args.out:
        with open(args.out, "w", encoding="utf-8", newline="\n") as handle:
            handle.write(text)
    return 0 if result["passed"] else 1


if __name__ == "__main__":
    sys.exit(main())
