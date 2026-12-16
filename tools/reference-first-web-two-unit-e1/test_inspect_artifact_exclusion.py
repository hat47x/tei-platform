"""Negative/positive tests for inspect_artifact_exclusion.py (Issue #1182).

Go fixtures are REAL binaries built from tiny modules named `tei`, so the
`go tool nm` path is exercised end to end. Expected forbidden names are
hard-coded here on purpose: removing an entry from the inspector's table must
turn these tests red.
"""
import importlib.util
import io
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

sys.dont_write_bytecode = True
NAME = "inspect_artifact_exclusion"
SOURCE = Path(__file__).with_name(NAME + ".py")
spec = importlib.util.spec_from_file_location(NAME, SOURCE)
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)

GO = os.environ.get("TEI_GO") or shutil.which("go")
ENV = dict(os.environ, GOENV="off", GOWORK="off", GOFLAGS="", GOTOOLCHAIN="local",
           CGO_ENABLED="0")
if os.environ.get("TEI_GO"):
    ENV["GOROOT"] = str(Path(os.environ["TEI_GO"]).resolve().parents[1])

DRIVER = "package driver\n\n//go:noinline\nfunc Run() string { return \"driver\" }\n"


def pkg_source(name):
    # noinline keeps a named symbol of the package in the linked binary.
    return ("package %s\n\n//go:noinline\nfunc Run() string { return \"%s\" }\n"
            % (name, name))


def main_source(imports, use):
    body = "".join('\t"%s"\n' % i for i in imports)
    return 'package main\n\nimport (\n%s)\n\nfunc main() {\n%s}\n' % (body, use)


class ApiBinaryTests(unittest.TestCase):
    """Builds real Go executables. `go tool nm` is part of what is tested."""

    @classmethod
    def setUpClass(cls):
        if not GO:
            raise unittest.SkipTest("go toolchain not found (set TEI_GO)")
        cls.tmp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.tmp.cleanup)

    def build(self, name, files, ldflags=None):
        root = Path(self.tmp.name) / name
        root.mkdir()
        (root / "go.mod").write_text("module tei\n\ngo 1.21\n", encoding="utf-8")
        files = dict(files)
        files.setdefault("internal/driver/driver.go", DRIVER)
        for rel, text in files.items():
            path = root / rel
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text, encoding="utf-8", newline="\n")
        exe = root / ("fixture.exe" if os.name == "nt" else "fixture")
        cmd = [GO, "build", "-trimpath"]
        if ldflags:
            cmd += ["-ldflags=" + ldflags]
        cmd += ["-o", str(exe), "./cmd/app"]
        done = subprocess.run(cmd, cwd=root, env=ENV, capture_output=True, timeout=300)
        self.assertEqual(done.returncode, 0, done.stderr.decode("utf-8", "replace"))
        return str(exe)

    def inspect(self, exe, profile="json-api"):
        return module.inspect_api(exe, profile, GO)

    def clean_files(self, extra_imports=(), extra_use="", extra=None):
        imports = ["fmt", "tei/internal/driver"] + list(extra_imports)
        files = {"cmd/app/main.go": main_source(
            imports, "\tfmt.Println(driver.Run())\n" + extra_use)}
        files.update(extra or {})
        return files

    def test_clean_binary_passes_with_symbol_count(self):
        result = self.inspect(self.build("clean", self.clean_files()))
        self.assertTrue(result["passed"], result["failures"])
        self.assertEqual(result["forbiddenHitCount"], 0)
        self.assertGreater(result["symbolsInspected"], 500)
        self.assertEqual(result["knownIntrusionPackageCount"], 0)

    def test_html_template_is_rejected(self):
        files = self.clean_files(
            ["html/template"],
            '\ttemplate.Must(template.New("x").Parse("{{.}}")).Execute(nil, 1)\n')
        result = self.inspect(self.build("html", files))
        self.assertFalse(result["passed"])
        self.assertIn("html/template", result["forbiddenHits"])
        self.assertIn("text/template", result["forbiddenHits"])

    def test_studio_host_package_is_rejected(self):
        files = self.clean_files(
            ["tei/internal/studiohost"], "\tfmt.Println(studiohost.Run())\n",
            {"internal/studiohost/s.go": pkg_source("studiohost")})
        result = self.inspect(self.build("studio", files))
        self.assertFalse(result["passed"])
        self.assertIn("tei/internal/studiohost", result["forbiddenHits"])

    def test_test_framework_is_rejected(self):
        files = self.clean_files(["testing"], "\tfmt.Println(testing.Short())\n")
        result = self.inspect(self.build("testing", files))
        self.assertFalse(result["passed"])
        self.assertIn("testing", result["forbiddenHits"])

    def test_presentation_entry_symbol_is_rejected(self):
        main = main_source(["fmt", "tei/internal/driver"],
                           "\tfmt.Println(driver.Run(), handleCustomSubmit())\n")
        main += "\n//go:noinline\nfunc handleCustomSubmit() string { return \"x\" }\n"
        result = self.inspect(self.build("symbol", {"cmd/app/main.go": main}))
        self.assertFalse(result["passed"])
        self.assertIn("main.presentation-symbols", result["forbiddenHits"])

    def workspace_files(self):
        return self.clean_files(
            ["tei/internal/workspace"], "\tfmt.Println(workspace.Run())\n",
            {"internal/workspace/w.go": pkg_source("workspace")})

    def test_known_intrusion_is_allowlisted_and_counted_in_json_api(self):
        result = self.inspect(self.build("known", self.workspace_files()))
        self.assertTrue(result["passed"], result["failures"])
        self.assertEqual(result["knownIntrusionPackageCount"], 1)
        self.assertIn("tei/internal/workspace", result["knownIntrusionAllowlisted"])

    def test_known_intrusion_is_forbidden_in_frozen_world_profile(self):
        exe = self.build("known-frozen", self.workspace_files())
        result = self.inspect(exe, "frozen-world")
        self.assertFalse(result["passed"])
        self.assertIn("frozen-world:tei/internal/workspace", result["forbiddenHits"])

    def test_new_unlisted_tei_package_is_a_new_deviation(self):
        files = self.clean_files(
            ["tei/internal/brandnew"], "\tfmt.Println(brandnew.Run())\n",
            {"internal/brandnew/b.go": pkg_source("brandnew")})
        result = self.inspect(self.build("newpkg", files))
        self.assertFalse(result["passed"])
        self.assertIn("tei/internal/brandnew", result["unexpectedTeiPackages"])

    def test_stripped_binary_fails_closed(self):
        exe = self.build("stripped", self.clean_files(), ldflags="-s -w")
        # `go tool nm` itself refuses a stripped image; that must not read as PASS.
        with self.assertRaises(SystemExit):
            self.inspect(exe)
        self.assertFalse(module.analyze_symbols([])["passed"])

    def test_cli_exit_status_and_receipt(self):
        browser = Path(self.tmp.name) / "cli-browser"
        browser.mkdir()
        (browser / "index.html").write_text("<p>ok</p>", encoding="utf-8")
        good = self.build("cli-good", self.clean_files())
        bad = self.build("cli-bad", self.clean_files(
            ["testing"], "\tfmt.Println(testing.Short())\n"))
        out = Path(self.tmp.name) / "receipt.json"
        script = str(SOURCE)

        def run(api):
            return subprocess.run(
                [sys.executable, "-I", script, "--api", api, "--browser", str(browser),
                 "--go", GO, "--out", str(out)],
                env=ENV, capture_output=True, text=True, timeout=300)

        done = run(good)
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        import json
        receipt = json.loads(out.read_text(encoding="utf-8"))
        self.assertTrue(receipt["passed"])
        self.assertGreater(receipt["api"]["symbolsInspected"], 0)
        self.assertEqual(receipt["api"]["forbiddenHitCount"], 0)
        self.assertEqual(run(bad).returncode, 1)


class SymbolMatcherTests(unittest.TestCase):
    """Every expected forbidden name is listed here independently of the table."""

    BASE = ["main.main", "tei/internal/driver.Run"]

    def analyze(self, extra):
        return module.analyze_symbols(self.BASE + extra)

    def test_each_expected_forbidden_name_is_detected(self):
        samples = {
            "html/template": "html/template.(*Template).Execute",
            "text/template": "text/template/parse.Parse",
            "tei/internal/studiohost": "tei/internal/studiohost.Run",
            "tei/internal/desktophost": "tei/internal/desktophost.Run",
            "tei/internal/workbench": "tei/internal/workbench/database.Open",
            "tei/internal/xeadsource": "tei/internal/xeadsource.Classify",
            "tei/internal/scenariotest": "tei/internal/scenariotest.Run",
            "tei/internal/sourceacceptance": "tei/internal/sourceacceptance.Verify",
            "tei/cmd": "tei/cmd/tei.run",
            "testing": "testing.(*common).Fail",
            "net/http/httptest": "net/http/httptest.NewServer",
            "go/parser": "go/parser.ParseFile",
            "go/types": "go/types.(*Checker).Files",
            "go/build": "go/build.Import",
            "main.presentation-symbols": "main.(*webTargetServer).handleCustomSubmit-fm",
        }
        for ident, symbol in samples.items():
            with self.subTest(ident=ident):
                result = self.analyze([symbol])
                self.assertIn(ident, result["forbiddenHits"])
                self.assertFalse(result["passed"])

    def test_similar_looking_names_are_not_false_positives(self):
        for symbol in ("example.com/html/template.X", "internal/testing.X",
                       "tei/internal/studiohosting.X", "net/http.(*Server).Serve"):
            with self.subTest(symbol=symbol):
                self.assertNotIn("forbidden", " ".join(self.analyze([symbol])["failures"]))

    def test_every_known_intrusion_package_is_allowlisted_in_json_api(self):
        for pkg in ("tei/internal/workspace", "tei/internal/syntax",
                    "tei/internal/sourceindex", "tei/internal/plugin/implementation",
                    "tei/core/subject", "tei/internal/subject",
                    "tei/internal/deployment/executor", "tei/internal/stdlib",
                    "tei/internal/validation"):
            with self.subTest(pkg=pkg):
                result = self.analyze([pkg + ".Load"])
                self.assertTrue(result["passed"], result["failures"])
                self.assertIn(pkg, result["knownIntrusionAllowlisted"])
                frozen = module.analyze_symbols(self.BASE + [pkg + ".Load"], "frozen-world")
                self.assertFalse(frozen["passed"])

    def test_eq_and_hash_prefixed_names_match(self):
        for ident, symbol in (
                ("html/template", "type:.eq.html/template.state"),
                ("tei/internal/studiohost", "type:.eq.tei/internal/studiohost.X"),
                ("text/template", "type:.hash.text/template.Template"),
                ("main.presentation-symbols", "type:.eq.main.handleIndex")):
            with self.subTest(symbol=symbol):
                self.assertIn(ident, self.analyze([symbol])["forbiddenHits"])

    def test_functioncontext_type_only_linkage_is_counted_not_executed(self):
        # postgresquery.Runner links the postgresquery Go package; that package
        # declares other acquisition methods whose *types* refer to functioncontext.
        # The Web read does not exercise those methods, so this is a narrow
        # type-only exception, not another blanket runtime/authoring allowance.
        pkg = "tei/internal/functioncontext"
        for symbol in ("type:.eq." + pkg + ".AcquisitionObservation",
                       "type:.hash." + pkg + ".ConnectionObservation"):
            with self.subTest(symbol=symbol):
                report = self.analyze([symbol])
                self.assertTrue(report["passed"], report["failures"])
                self.assertEqual(report["knownIntrusionAllowlisted"][pkg], 1)
                self.assertNotIn(pkg, report["runtimePackagesObserved"])
                frozen = module.analyze_symbols(self.BASE + [symbol], "frozen-world")
                self.assertFalse(frozen["passed"])
        for symbol in (pkg + ".From", pkg + ".Observe",
                       "type:.eq." + pkg + "/extra.T"):
            with self.subTest(symbol=symbol):
                report = self.analyze([symbol])
                self.assertIn(pkg if "/extra" not in symbol else pkg + "/extra",
                              report["unexpectedTeiPackages"])
                self.assertFalse(report["passed"])

    def test_type_only_runtime_packages_are_expected_but_new_ones_are_not(self):
        for pkg in ("tei/internal/query", "tei/internal/semantic", "tei/internal/resource",
                    "tei/internal/environment", "tei/internal/application",
                    "tei/internal/database/physical"):
            with self.subTest(pkg=pkg):
                result = self.analyze(["type:.eq." + pkg + ".T"])
                self.assertTrue(result["passed"], result["failures"])
        result = self.analyze(["type:.eq.tei/internal/brandnew.T"])
        self.assertIn("tei/internal/brandnew", result["unexpectedTeiPackages"])

    def test_query_construction_and_typed_rule_reader_remain_runtime_only(self):
        # Query construction and the typed Rule reader are runtime packages.
        # Function Context has a narrower type-only linkage rule, tested below.
        for pkg in ("tei/internal/database/sqlgen",
                    "tei/internal/driver/validationread"):
            with self.subTest(pkg=pkg):
                for profile in ("json-api", "frozen-world"):
                    result = module.analyze_symbols(
                        self.BASE + [pkg + ".Run"], profile)
                    self.assertTrue(result["passed"], result["failures"])
                    self.assertIn(pkg, result["runtimePackagesObserved"])
                    self.assertNotIn(pkg, result["knownIntrusionAllowlisted"])
        # These names are exact, not a prefix-based waiver for new
        # executors, authoring code, or arbitrary linked dependencies.
        for pkg in ("tei/internal/database/sqlgen/external",
                    "tei/internal/driver/validationread/unknown",
                    "tei/internal/functioncontext/unknown"):
            result = self.analyze([pkg + ".Run"])
            self.assertIn(pkg, result["unexpectedTeiPackages"])
            self.assertFalse(result["passed"])
        forbidden = self.analyze(["go/parser.ParseFile"])
        self.assertIn("go/parser", forbidden["forbiddenHits"])
        self.assertFalse(forbidden["passed"])

    def test_empty_symbol_list_fails_as_no_symbols(self):
        result = module.analyze_symbols([])
        self.assertFalse(result["passed"])
        self.assertTrue(any("no symbols" in f for f in result["failures"]))

    def test_required_runtime_symbols_are_checked_individually(self):
        no_driver = module.analyze_symbols(["main.main", "runtime.x"])
        self.assertIn("required runtime symbol missing: tei/internal/driver",
                      no_driver["failures"])
        no_main = module.analyze_symbols(["tei/internal/driver.Run"])
        self.assertIn("required runtime symbol missing: main.main", no_main["failures"])
        self.assertEqual(module.analyze_symbols(self.BASE)["failures"], [])

    def test_nm_line_parsing(self):
        text = ("  4a0000 T main.main\n"
                "         U runtime.x\n"
                "  4a0010 R go:string.\"a b\"\n")
        self.assertEqual(module.parse_nm(text),
                         ["main.main", "runtime.x", "go:string.\"a b\""])


class BrowserScanTests(unittest.TestCase):
    def setUp(self):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        self.root = Path(d.name)

    def write(self, rel, data):
        path = self.root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data if isinstance(data, bytes) else data.encode("utf-8"))

    def clean(self):
        self.write("index.html", '<form id="json-command" method="post" action="/scenario/submit">'
                                 '<input name="credential" type="password"></form>')
        self.write("browser-command.js",
                   'fetch("/scenario/submit",{credentials:"omit"}); // no secrets\n')

    def test_clean_assets_pass_and_are_counted(self):
        self.clean()
        result = module.scan_browser(str(self.root))
        self.assertTrue(result["passed"], result["failures"])
        self.assertEqual(result["filesScanned"], 2)
        self.assertEqual(result["hitCount"], 0)
        self.assertGreater(result["bytesScanned"], 0)

    def leak(self, rel, payload, expect):
        self.clean()
        existing = (self.root / rel).read_bytes() if (self.root / rel).exists() else b""
        self.write(rel, existing + payload)
        result = module.scan_browser(str(self.root))
        self.assertFalse(result["passed"], payload)
        self.assertIn(expect, result["hits"], payload)

    def test_synthetic_credentials_in_html_and_js(self):
        self.leak("index.html", b'<!-- editor-secret -->', "synthetic-credential")
        self.leak("browser-command.js", b'const p="viewer-secret";', "synthetic-credential")
        self.leak("browser-command.js", b'"wrong-secret"', "synthetic-credential")
        self.leak("index.html", b'reference/legacy-auth/users.json', "synthetic-credential")

    def test_secret_shapes(self):
        self.leak("browser-command.js", b"-----BEGIN RSA PRIVATE KEY-----", "private-key-block")
        self.leak("browser-command.js", b"AKIAABCDEFGHIJKLMNOP", "cloud-access-key")

    def test_dsn_forms(self):
        self.leak("browser-command.js", b'"postgres://u:p@db/x"', "dsn")
        self.leak("browser-command.js", b'"POSTGRESQL://h/x"', "dsn")
        self.leak("index.html", b"host=db sslmode=disable", "dsn-keyword")
        self.leak("index.html", b"user=a password=hunter2", "dsn-keyword")

    def test_server_only_import_names(self):
        for payload in (b"tei/internal/workspace", b"github.com/jackc/pgx/v5",
                        b"database/sql", b"workspace.Load", b"driver.NewResolver"):
            self.leak("browser-command.js", payload, "server-only-import")
        for payload in (b'import pg from "pg";', b'require("child_process")',
                        b"import('node:fs')"):
            self.leak("browser-command.js", payload, "server-only-js-module")

    def test_source_map_reference_and_file(self):
        self.leak("browser-command.js", b"\n//# sourceMappingURL=a.js.map\n",
                  "source-map-reference")
        self.leak("browser-command.js", b"\n//# sourceURL=webpack://x\n",
                  "source-map-reference")
        self.clean()
        self.write("browser-command.js.map", b'{"version":3}')
        result = module.scan_browser(str(self.root))
        self.assertIn("source-map-file", result["hits"])
        self.assertFalse(result["passed"])

    def test_secret_in_an_unexpected_extra_file_is_found(self):
        self.leak("assets/deep/app.bundle.txt", b"editor-secret", "synthetic-credential")

    def test_executable_or_wasm_inside_browser_unit(self):
        for magic in (b"\x7fELF\x02\x01", b"\x00asm\x01\x00"):
            self.clean()
            self.write("module.bin", magic + b"rest")
            self.assertIn("native-executable", module.scan_browser(str(self.root))["hits"])

    def test_hidden_file_is_scanned(self):
        self.leak(".x.js", b"editor-secret", "synthetic-credential")

    def test_secret_after_a_large_prefix_is_found(self):
        self.clean()
        self.write("big.js", b"a" * (3 << 20) + b"viewer-secret")
        result = module.scan_browser(str(self.root))
        self.assertIn("synthetic-credential", result["hits"])
        self.assertGreater(result["bytesScanned"], 3 << 20)

    def can_symlink(self, directory):
        probe = self.root.parent / ("probe-link-%d" % os.getpid())
        try:
            os.symlink(str(self.root), str(probe), target_is_directory=directory)
        except (OSError, NotImplementedError):
            return False
        os.unlink(str(probe))
        return True

    def test_directory_symlink_is_reported_not_silently_skipped(self):
        if not self.can_symlink(True):
            self.skipTest("cannot create symlinks here (Windows needs privilege)")
        self.clean()
        outside = tempfile.TemporaryDirectory()
        self.addCleanup(outside.cleanup)
        Path(outside.name, "a.js").write_text("editor-secret", encoding="utf-8")
        os.symlink(outside.name, str(self.root / "ext"), target_is_directory=True)
        result = module.scan_browser(str(self.root))
        self.assertFalse(result["passed"])
        self.assertEqual(result["hits"].get("symlink"), ["ext/"])

    def test_file_symlink_is_reported(self):
        if not self.can_symlink(False):
            self.skipTest("cannot create symlinks here (Windows needs privilege)")
        self.clean()
        outside = tempfile.TemporaryDirectory()
        self.addCleanup(outside.cleanup)
        target = Path(outside.name, "a.js")
        target.write_text("editor-secret", encoding="utf-8")
        os.symlink(str(target), str(self.root / "linked.js"))
        result = module.scan_browser(str(self.root))
        self.assertFalse(result["passed"])
        self.assertEqual(result["hits"].get("symlink"), ["linked.js"])

    def test_missing_index_fails(self):
        self.write("browser-command.js", "x")
        self.assertFalse(module.scan_browser(str(self.root))["passed"])


class EffectiveAllowanceTests(unittest.TestCase):
    """#6963 C3: what the judge accepts per profile x package x symbol kind.

    Each case edits the tables the way a PR would and compares the measured
    allowance with the reviewed snapshot (effective_allowance.json)."""

    def setUp(self):
        # SOURCE is its own base here; the live rename declaration (old not in
        # its own allowance) would be reported stale, so these tests run without it.
        patcher = mock.patch.object(module, "PACKAGE_RENAMES", {})
        patcher.start()
        self.addCleanup(patcher.stop)

    def edited(self, **tables):
        with mock.patch.multiple(module, **tables):
            return module.compare_allowance(module.load_allowance(), module.effective_allowance())

    def test_current_tables_do_not_widen_the_reviewed_snapshot(self):
        self.assertEqual(module.table_problems(), [])
        diff = module.compare_allowance(module.load_allowance(), module.effective_allowance())
        self.assertEqual(diff["widened"], [],
                         "the tables widen the allowance: rerun with --write-allowance and review the diff")
        if diff["narrowed"]:
            # shortcut: narrowing passes with a stale (wider) snapshot; refresh it with --write-allowance.
            print("allowance narrowed (snapshot not yet refreshed): %s" % diff["narrowed"])

    def test_moving_a_package_between_tables_widens_although_the_union_is_unchanged(self):
        pkg = "tei/internal/workspace"
        known = tuple(p for p in module.KNOWN_INTRUSION if p != pkg)
        diff = self.edited(KNOWN_INTRUSION=known, RUNTIME_EXPECTED=module.RUNTIME_EXPECTED + (pkg,))
        self.assertEqual(diff["widened"], ["frozen-world %s code" % pkg,
                                           "frozen-world %s type-descriptor" % pkg])
        self.assertEqual(diff["narrowed"], [])

    def test_a_new_type_only_exception_widens(self):
        pkg = "tei/internal/newleaf"
        diff = self.edited(TYPE_ONLY_LINKAGE=module.TYPE_ONLY_LINKAGE + (pkg,))
        self.assertEqual(diff["widened"], ["json-api %s type-descriptor" % pkg])

    def test_removing_or_narrowing_only_narrows(self):
        pkg = "tei/internal/settingsop"
        runtime = tuple(p for p in module.RUNTIME_EXPECTED if p != pkg)
        diff = self.edited(RUNTIME_EXPECTED=runtime)
        self.assertEqual(diff["widened"], [])
        self.assertEqual(diff["narrowed"], ["frozen-world %s code" % pkg, "frozen-world %s type-descriptor" % pkg,
                                            "json-api %s code" % pkg, "json-api %s type-descriptor" % pkg])
        moved = self.edited(RUNTIME_EXPECTED=runtime, TYPE_ONLY_LINKAGE=module.TYPE_ONLY_LINKAGE + (pkg,))
        self.assertEqual(moved["widened"], [])

    def test_refreshed_snapshot_cannot_replace_the_base_policy(self):
        pkg = "tei/internal/workspace"
        known = tuple(p for p in module.KNOWN_INTRUSION if p != pkg)
        with tempfile.TemporaryDirectory() as directory, mock.patch.multiple(
                module, KNOWN_INTRUSION=known, RUNTIME_EXPECTED=module.RUNTIME_EXPECTED + (pkg,)):
            snapshot = Path(directory) / "effective_allowance.json"
            self.assertEqual(module.main(["--write-allowance", str(snapshot)]), 0)
            self.assertEqual(module.compare_allowance(module.load_allowance(snapshot),
                                                      module.effective_allowance())["widened"], [])
            with mock.patch("sys.stdout", new_callable=io.StringIO) as output:
                self.assertEqual(module.main(["--compare-to-policy", str(SOURCE)]), 1)
            self.assertIn("frozen-world %s code" % pkg, output.getvalue())

    def test_fixed_base_policy_allows_narrowing(self):
        pkg = "tei/internal/settingsop"
        runtime = tuple(p for p in module.RUNTIME_EXPECTED if p != pkg)
        with mock.patch.object(module, "RUNTIME_EXPECTED", runtime), \
                mock.patch("sys.stdout", new_callable=io.StringIO) as output:
            self.assertEqual(module.main(["--compare-to-policy", str(SOURCE)]), 0)
        self.assertIn("json-api %s code" % pkg, output.getvalue())

    def test_duplicates_and_overlaps_are_reported(self):
        with mock.patch.multiple(module, RUNTIME_EXPECTED=module.RUNTIME_EXPECTED + ("tei/internal/driver",),
                                 TYPE_ONLY_LINKAGE=module.TYPE_ONLY_LINKAGE + ("tei/internal/workspace",)):
            self.assertEqual(module.table_problems(), [
                "RUNTIME_EXPECTED lists tei/internal/driver more than once",
                "tei/internal/workspace is in both KNOWN_INTRUSION and TYPE_ONLY_LINKAGE",
            ])


class RenameExceptionTests(unittest.TestCase):
    def test_only_the_8532_exception_is_declared(self):
        self.assertEqual(module.PACKAGE_RENAMES, {
            "tei/internal/security/decidedbinding": "tei/internal/security/identitylink",
        })


class PackageRenameTests(unittest.TestCase):
    """Reviewed renames (PACKAGE_RENAMES) must not launder a widening."""

    OLD, NEW = "tei/a/old", "tei/a/new"
    BOTH = ["code", "type-descriptor"]

    def base(self, **extra):
        return {"json-api": {self.OLD: self.BOTH}, "frozen-world": {self.OLD: ["code"]}, **extra}

    def cands(self, new_json=None, new_frozen=None, keep_old=False):
        json_api = {self.NEW: new_json or self.BOTH}
        frozen = {self.NEW: new_frozen or ["code"]}
        if keep_old:
            json_api[self.OLD] = self.BOTH
        return {"json-api": json_api, "frozen-world": frozen}

    def diff(self, before, after, renames, base_renames=None):
        return module.compare_allowance(before, after, renames, base_renames)

    def test_undeclared_rename_is_a_widening(self):
        d = self.diff(self.base(), self.cands(), {})
        self.assertEqual(len(d["widened"]), 3)
        self.assertEqual(d["renamed"], [])

    def test_declared_exact_rename_is_accepted(self):
        d = self.diff(self.base(), self.cands(), {self.NEW: self.OLD})
        self.assertEqual((d["widened"], d["narrowed"], d["stale"]), ([], [], []))
        self.assertEqual(d["renamed"], ["%s <- %s" % (self.NEW, self.OLD)])

    def test_rename_adding_a_kind_is_rejected(self):
        d = self.diff(self.base(), self.cands(new_frozen=["code", "type-descriptor"]), {self.NEW: self.OLD})
        self.assertTrue(d["widened"])
        self.assertEqual(d["renamed"], [])

    def test_rename_adding_a_profile_is_rejected(self):
        after = self.cands()
        after["other"] = {self.NEW: ["code"]}
        d = self.diff(self.base(), after, {self.NEW: self.OLD})
        self.assertTrue(d["widened"])
        self.assertEqual(d["renamed"], [])

    def test_old_still_allowed_in_candidate_is_rejected(self):
        d = self.diff(self.base(), self.cands(keep_old=True), {self.NEW: self.OLD})
        self.assertTrue(d["widened"])
        self.assertEqual(d["renamed"], [])

    def test_new_already_allowed_in_base_is_rejected(self):
        before = self.base()
        before["json-api"][self.NEW] = ["code"]
        d = self.diff(before, self.cands(), {self.NEW: self.OLD})
        self.assertTrue(d["widened"])
        self.assertEqual(d["renamed"], [])

    def test_two_news_for_one_old_are_rejected(self):
        after = self.cands()
        after["json-api"]["tei/a/new2"] = self.BOTH
        after["frozen-world"]["tei/a/new2"] = ["code"]
        d = self.diff(self.base(), after, {self.NEW: self.OLD, "tei/a/new2": self.OLD})
        self.assertEqual(d["renamed"], [])
        self.assertEqual(len(d["widened"]), 6)

    def test_declaration_without_old_in_base_is_stale(self):
        d = self.diff({"json-api": {}}, {"json-api": {self.NEW: ["code"]}}, {self.NEW: self.OLD})
        self.assertEqual(d["stale"], ["%s <- %s" % (self.NEW, self.OLD)])
        self.assertTrue(d["widened"])

    def tree(self, directory, old_files=(), new_files=("a.go",), old="internal/security/old",
             new="internal/security/new"):
        for rel, names in ((old, old_files), (new, new_files)):
            os.makedirs(os.path.join(directory, rel), exist_ok=True)
            for name in names:
                Path(directory, rel, name).write_text("package x\n")

    def main_rename(self, directory, renamed, pkg, renames):
        runtime = tuple(p for p in module.RUNTIME_EXPECTED if p != pkg)
        with mock.patch.multiple(module, RUNTIME_EXPECTED=runtime + (renamed,), PACKAGE_RENAMES=renames), \
                mock.patch("sys.stdout", new_callable=io.StringIO) as out:
            code = module.main(["--compare-to-policy", str(SOURCE), "--repo-root", directory])
        return code, out.getvalue()

    SETTING = "tei/internal/settingsop"

    def test_main_accepts_a_rename_and_rejects_a_widening(self):
        renamed = "tei/internal/settingsop2"
        with tempfile.TemporaryDirectory() as d:
            self.tree(d, old="internal/settingsop", new="internal/settingsop2")
            code, out = self.main_rename(d, renamed, self.SETTING, {renamed: self.SETTING})
            self.assertEqual(code, 0)
            self.assertIn(renamed + " <- " + self.SETTING, out)
            self.assertEqual(self.main_rename(d, renamed, self.SETTING, {})[0], 1)

    def test_main_rejects_a_swap_to_a_new_path_without_moving_files(self):
        # The one-line dict swap: the old directory still holds its code and
        # the new one does not exist.
        renamed = "tei/internal/evil/dbdriver"
        pkg = "tei/internal/settingtype"
        with tempfile.TemporaryDirectory() as d:
            self.tree(d, old_files=("a.go",), new_files=(), old="internal/settingtype",
                      new="internal/evil/dbdriver")
            code, out = self.main_rename(d, renamed, pkg, {renamed: pkg})
        self.assertEqual(code, 1)
        self.assertIn("still has non-test .go files", out)
        self.assertIn("new package has no non-test .go files", out)
        self.assertIn("same parent directory", out)

    def test_tree_checks_each_fail_alone(self):
        new, old = "tei/internal/security/new", "tei/internal/security/old"
        with tempfile.TemporaryDirectory() as d:
            self.tree(d, old_files=("a.go",))
            self.assertEqual(len(module.rename_tree_problems({new: old}, d)), 1)
            self.assertIn("old package still", module.rename_tree_problems({new: old}, d)[0])
        with tempfile.TemporaryDirectory() as d:
            self.tree(d, new_files=("a_test.go",))  # test files do not count
            self.assertIn("new package has no", module.rename_tree_problems({new: old}, d)[0])
        with tempfile.TemporaryDirectory() as d:
            self.tree(d, old="internal/a/old", new="internal/b/new")
            problems = module.rename_tree_problems({"tei/internal/b/new": "tei/internal/a/old"}, d)
            self.assertEqual(len(problems), 1)
            self.assertIn("same parent directory", problems[0])
        with tempfile.TemporaryDirectory() as d:
            self.tree(d)
            self.assertEqual(module.rename_tree_problems({new: old}, d), [])

    def test_main_fails_on_a_new_stale_declaration(self):
        # A declaration that is new relative to the base and whose old is not
        # allowed in the base must be removed.
        with mock.patch.object(module, "PACKAGE_RENAMES", {"tei/internal/x": "tei/internal/not-allowed"}), \
                mock.patch("sys.stdout", new_callable=io.StringIO) as out:
            self.assertEqual(module.main(["--compare-to-policy", str(SOURCE)]), 1)
        self.assertIn("not-allowed", out.getvalue())

    def test_inherited_declaration_does_not_fail_an_unrelated_candidate(self):
        d = self.diff({"json-api": {}}, {"json-api": {}}, {self.NEW: self.OLD}, {self.NEW: self.OLD})
        self.assertEqual((d["stale"], d["widened"]), ([], []))
        self.assertEqual(d["staleInherited"], ["%s <- %s" % (self.NEW, self.OLD)])
        with tempfile.TemporaryDirectory() as directory:
            base = Path(directory, "base.py")
            base.write_text(SOURCE.read_text(encoding="utf-8") + "\nPACKAGE_RENAMES = {'tei/internal/x': 'tei/internal/gone'}\n",
                            encoding="utf-8")
            with mock.patch.object(module, "PACKAGE_RENAMES", {"tei/internal/x": "tei/internal/gone"}), \
                    mock.patch("sys.stdout", new_callable=io.StringIO) as out:
                self.assertEqual(module.main(["--compare-to-policy", str(base)]), 0)
            self.assertIn("staleInherited", out.getvalue())


if __name__ == "__main__":
    unittest.main()
