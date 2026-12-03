import assert from "node:assert/strict";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { spawnSync } from "node:child_process";
import path from "node:path";
import { after, beforeEach, describe, it } from "node:test";

import {
  BuildError,
  build,
  goModulePath,
  goToolchain,
  parseBuildArgs,
  scenarioLdflags,
} from "../scripts/build.ts";
import type { BuildOptions, CommandResult, Runner } from "../scripts/build.ts";
import {
  buildKindSource,
  devManifest,
  iconFile,
  iconSizes,
} from "../scripts/build-variant.ts";
import type { DistExpectation, ScenarioValues } from "../scripts/check-dist.ts";
import { extensionDir as extensionRoot } from "./helpers/paths.ts";

describe("goToolchain", () => {
  it("names the toolchain of go.mod's go line", () => {
    assert.equal(
      goToolchain("module example.com/m\n\ngo 1.26.5\n\nignore ./x\n"),
      "go1.26.5",
    );
  });

  const rejected: { name: string; goMod: string }[] = [
    { name: "a go line without a patch version", goMod: "go 1.26\n" },
    { name: "a release candidate", goMod: "go 1.27rc1\n" },
    { name: "no go line", goMod: "module example.com/m\n" },
    { name: "two go lines", goMod: "go 1.26.5\ngo 1.26.6\n" },
  ];
  for (const { name, goMod } of rejected) {
    it(`stops on ${name}`, () => {
      assert.throws(() => goToolchain(goMod), BuildError);
    });
  }

  // The message is what the user reads to fix go.mod, so its wording is
  // the contract here.
  it("says why a go line without a patch version stops the build", () => {
    assert.throws(() => goToolchain("go 1.26\n"), /no patch version/);
  });

  it("reads the go line, not the toolchain line", () => {
    assert.equal(goToolchain("go 1.26.5\ntoolchain go1.27.1\n"), "go1.26.5");
  });
});

describe("goModulePath", () => {
  it("reads the module line", () => {
    assert.equal(
      goModulePath("module github.com/a/b\n\ngo 1.26.5\n"),
      "github.com/a/b",
    );
  });

  it("rejects go.mod without a module line", () => {
    assert.throws(() => goModulePath("go 1.26.5\n"), BuildError);
  });
});

/** A scenario whose every value differs from make ext-build-dev's defaults. */
const scenario: ScenarioValues = {
  article: "long",
  failure: "api_key_rejected",
  failAt: "shorten",
  delaySeconds: "12",
  settingsCheck: "key_rejected",
};

describe("scenarioLdflags", () => {
  it("sets each linker variable to its own value, once", () => {
    assert.equal(
      scenarioLdflags(scenario),
      "-X main.scenarioArticle=long -X main.scenarioFailure=api_key_rejected -X main.scenarioFailAt=shorten -X main.scenarioDelaySeconds=12 -X main.scenarioSettingsCheck=key_rejected",
    );
  });

  it("passes an empty value through for the module to reject", () => {
    assert.match(
      scenarioLdflags({ ...scenario, article: "" }),
      /-X main\.scenarioArticle= -X/,
    );
  });

  // Each would change what the go command hands the linker.
  for (const value of [
    "long -X main.x=y",
    "'long'",
    '"long"',
    "a\\b",
    "a\tb",
  ]) {
    it(`rejects ${JSON.stringify(value)}`, () => {
      assert.throws(
        () => scenarioLdflags({ ...scenario, failure: value }),
        BuildError,
      );
    });
  }
});

describe("parseBuildArgs", () => {
  const devArgs = [
    "dev",
    "--article",
    "long",
    "--failure",
    "api_key_rejected",
    "--fail-at",
    "shorten",
    "--delay",
    "12",
    "--settings-check",
    "key_rejected",
  ];

  it("reads release with no options", () => {
    assert.deepEqual(parseBuildArgs(["release"]), { kind: "release" });
  });

  it("reads dev with its five options, each to its own value", () => {
    assert.deepEqual(parseBuildArgs(devArgs), { kind: "dev", scenario });
  });

  const rejected: { name: string; argv: string[] }[] = [
    { name: "no kind", argv: [] },
    { name: "an unknown kind", argv: ["prod"] },
    { name: "two kinds", argv: ["release", "dev"] },
    { name: "a scenario for release", argv: ["release", "--delay", "1"] },
    { name: "a missing option", argv: devArgs.slice(0, -2) },
    { name: "a repeated option", argv: [...devArgs, "--delay", "1"] },
    { name: "an unknown option", argv: [...devArgs, "--model", "x"] },
  ];
  for (const { name, argv } of rejected) {
    it(`rejects ${name}`, () => {
      assert.throws(() => parseBuildArgs(argv), BuildError);
    });
  }
});

interface Call {
  readonly command: string;
  readonly args: readonly string[];
  readonly cwd: string;
  readonly env: NodeJS.ProcessEnv;
}

describe("build", () => {
  const dirs: string[] = [];
  let extensionDir = "";
  let repoRoot = "";
  let goroot = "";
  let calls: Call[] = [];
  let checked: DistExpectation[] = [];

  const manifest = JSON.stringify({ name: "__MSG_extName__", key: "k" });
  const releaseIconBytes = (size: number): string =>
    `release icon ${String(size)}`;
  const devIconBytes = (size: number): string =>
    `development icon ${String(size)}`;
  const wasmExec = "// toolchain wasm_exec.js\n";

  beforeEach(() => {
    const root = mkdtempSync(path.join(tmpdir(), "build-"));
    dirs.push(root);
    repoRoot = root;
    extensionDir = path.join(root, "extension");
    goroot = path.join(root, "goroot");
    mkdirSync(path.join(extensionDir, "static"), { recursive: true });
    mkdirSync(path.join(goroot, "lib", "wasm"), { recursive: true });
    writeFileSync(
      path.join(repoRoot, "go.mod"),
      "module example.com/m\n\ngo 1.26.5\n",
    );
    writeFileSync(path.join(extensionDir, "static", "manifest.json"), manifest);
    writeFileSync(
      path.join(extensionDir, "static", "buildKind.js"),
      buildKindSource("release"),
    );
    writeFileSync(path.join(goroot, "lib", "wasm", "wasm_exec.js"), wasmExec);
    // The release icons in static/ and the development icons' sources; the
    // build only copies them, so any distinct bytes will do.
    mkdirSync(path.join(extensionDir, "static", "icons"), { recursive: true });
    mkdirSync(path.join(extensionDir, "icons", "dev"), { recursive: true });
    for (const size of iconSizes) {
      writeFileSync(
        path.join(extensionDir, "static", iconFile(size)),
        releaseIconBytes(size),
      );
      writeFileSync(
        path.join(extensionDir, "icons", "dev", `icon-${String(size)}.png`),
        devIconBytes(size),
      );
    }
    calls = [];
    checked = [];
  });
  after(() => {
    for (const dir of dirs) {
      rmSync(dir, { recursive: true, force: true });
    }
  });

  /** What the fake go env reports, before a test's changes. */
  function goSettings(
    changes: Record<string, string> = {},
  ): Record<string, string> {
    return {
      GOFLAGS: "",
      GOHOSTOS: "linux",
      GOHOSTARCH: "riscv64",
      GOROOT: goroot,
      GOVERSION: "go1.26.5",
      ...changes,
    };
  }

  /**
   * A runner that records each call and answers like the real commands: go
   * run exits with runStatus, go env prints settings as JSON, and the other
   * commands succeed.
   */
  function fakeRunner(
    runStatus = 0,
    settings: Record<string, string> = goSettings(),
  ): Runner {
    return (command, args, options): CommandResult => {
      calls.push({ command, args, cwd: options.cwd, env: options.env });
      if (command === "go" && args[0] === "run") {
        return { status: runStatus, stdout: "", stderr: "not accepted" };
      }
      if (command === "go" && args[0] === "env") {
        return { status: 0, stdout: JSON.stringify(settings), stderr: "" };
      }
      return { status: 0, stdout: "", stderr: "" };
    };
  }

  function options(
    target: BuildOptions["target"],
    overrides: Partial<BuildOptions> = {},
  ): BuildOptions {
    return {
      extensionDir,
      repoRoot,
      target,
      // Values the build must override, so a test sees that it does.
      env: { GOOS: "plan9", GOARCH: "386", GOTOOLCHAIN: "local" },
      run: fakeRunner(),
      check: (_root, expectation) => {
        checked.push(expectation);
        return Promise.resolve([]);
      },
      readBuildInfo: () => Promise.resolve("{}"),
      ...overrides,
    };
  }

  const goCalls = (): Call[] => calls.filter((call) => call.command === "go");

  it("builds the release module with go.mod's toolchain and no -ldflags", async () => {
    await build(options({ kind: "release" }));
    const goBuild = goCalls().find((call) => call.args[0] === "build");
    assert.deepEqual(goBuild?.args, [
      "build",
      "-trimpath",
      "-o",
      path.join(extensionDir, "dist", "yt2column.wasm"),
      "./cmd/yt2column-wasm",
    ]);
    assert.equal(goBuild?.cwd, repoRoot);
    assert.equal(goBuild?.env["GOOS"], "js");
    assert.equal(goBuild?.env["GOARCH"], "wasm");
    // No scenario check for release.
    assert.equal(
      goCalls().some((call) => call.args[0] === "run"),
      false,
    );
  });

  it("gives every go command go.mod's toolchain", async () => {
    await build(options({ kind: "dev", scenario }));
    assert.deepEqual(
      goCalls().map((call) => call.args[0]),
      ["env", "run", "build"],
    );
    for (const call of goCalls()) {
      assert.equal(call.env["GOTOOLCHAIN"], "go1.26.5", call.args.join(" "));
    }
  });

  it("compiles the pages and the Worker into the kind's output directory", async () => {
    await build(options({ kind: "dev", scenario }));
    const tsc = calls.filter((call) => call.command === process.execPath);
    assert.deepEqual(
      tsc.map((call) => call.args.slice(1)),
      [
        ["-p", "tsconfig.build.json", "--outDir", "dist-dev"],
        ["-p", "tsconfig.worker.json", "--outDir", "dist-dev"],
      ],
    );
    for (const call of tsc) {
      assert.equal(call.cwd, extensionDir);
    }
  });

  // The messages asserted below must carry the failing command's stderr or
  // the check's violations: that text is what the user sees.
  it("checks the scenario natively before building, and passes -ldflags once with five -X", async () => {
    await build(options({ kind: "dev", scenario }));
    const [, first, ...rest] = calls;
    assert.equal(first?.command, "go");
    assert.deepEqual(first?.args, [
      "run",
      "-ldflags",
      scenarioLdflags(scenario),
      "./cmd/yt2column-wasm-dev",
    ]);
    // The host go env reports, not an empty value that go env -w could fill.
    assert.equal(first?.env["GOOS"], "linux");
    assert.equal(first?.env["GOARCH"], "riscv64");
    const goBuild = rest.find(
      (call) => call.command === "go" && call.args[0] === "build",
    );
    assert.ok(goBuild !== undefined);
    assert.deepEqual(
      goBuild.args.filter((arg) => arg === "-ldflags"),
      ["-ldflags"],
    );
    const flags = goBuild.args[goBuild.args.indexOf("-ldflags") + 1] ?? "";
    assert.equal(flags, scenarioLdflags(scenario));
    assert.equal(goBuild.args.at(-1), "./cmd/yt2column-wasm-dev");
    assert.equal(goBuild.env["GOOS"], "js");
  });

  it("stops on a rejected scenario before touching dist-dev/", async () => {
    const marker = path.join(extensionDir, "dist-dev", "previous.js");
    mkdirSync(path.dirname(marker), { recursive: true });
    writeFileSync(marker, "");
    await assert.rejects(
      build(options({ kind: "dev", scenario }, { run: fakeRunner(1) })),
      (error) =>
        error instanceof BuildError && /not accepted/.test(error.message),
    );
    assert.ok(existsSync(marker), "dist-dev/ was touched");
    assert.deepEqual(
      calls.map((call) => call.args[0]),
      ["env", "run"],
      "ran more than go env and the scenario check",
    );
    assert.equal(checked.length, 0);
  });

  it("writes the development manifest and build kind module over the copies", async () => {
    await build(options({ kind: "dev", scenario }));
    const out = path.join(extensionDir, "dist-dev");
    assert.equal(
      readFileSync(path.join(out, "manifest.json"), "utf8"),
      devManifest(manifest),
    );
    assert.equal(
      readFileSync(path.join(out, "buildKind.js"), "utf8"),
      buildKindSource("dev"),
    );
  });

  it("writes the development icons over the release icons in a development build", async () => {
    await build(options({ kind: "dev", scenario }));
    for (const size of iconSizes) {
      assert.equal(
        readFileSync(
          path.join(extensionDir, "dist-dev", iconFile(size)),
          "utf8",
        ),
        devIconBytes(size),
      );
    }
  });

  it("keeps the release icons in a release build", async () => {
    await build(options({ kind: "release" }));
    for (const size of iconSizes) {
      assert.equal(
        readFileSync(path.join(extensionDir, "dist", iconFile(size)), "utf8"),
        releaseIconBytes(size),
      );
    }
  });

  it("copies static/ unchanged for release", async () => {
    await build(options({ kind: "release" }));
    const out = path.join(extensionDir, "dist");
    assert.equal(
      readFileSync(path.join(out, "manifest.json"), "utf8"),
      manifest,
    );
    assert.equal(
      readFileSync(path.join(out, "buildKind.js"), "utf8"),
      buildKindSource("release"),
    );
  });

  it("copies wasm_exec.js from the toolchain's GOROOT and checks it against those bytes", async () => {
    await build(options({ kind: "release" }));
    assert.equal(
      readFileSync(path.join(extensionDir, "dist", "wasm_exec.js"), "utf8"),
      wasmExec,
    );
    assert.equal(
      Buffer.from(checked[0]?.toolchainWasmExec ?? []).toString(),
      wasmExec,
    );
  });

  it("empties the output directory before building", async () => {
    const stale = path.join(extensionDir, "dist", "stale.js");
    mkdirSync(path.dirname(stale), { recursive: true });
    writeFileSync(stale, "");
    await build(options({ kind: "release" }));
    assert.equal(existsSync(stale), false);
  });

  it("checks the output with the kind's expectation", async () => {
    await build(options({ kind: "dev", scenario }));
    assert.equal(checked.length, 1);
    const [expectation] = checked;
    assert.deepEqual(expectation?.target, { kind: "dev", scenario });
    assert.equal(expectation?.outDir, "dist-dev");
    assert.equal(expectation?.modulePath, "example.com/m");
    assert.equal(expectation?.goVersion, "go1.26.5");
  });

  it("fails when the check reports a violation", async () => {
    await assert.rejects(
      build(
        options(
          { kind: "release" },
          { check: () => Promise.resolve(["dist/x.js: missing"]) },
        ),
      ),
      (error) =>
        error instanceof BuildError &&
        error.message.includes("dist/x.js: missing"),
    );
  });

  it("fails when a command fails", async () => {
    const run: Runner = (command, args, opts) =>
      command === "go" && args[0] === "build"
        ? { status: 1, stdout: "", stderr: "compile error" }
        : fakeRunner()(command, args, opts);
    await assert.rejects(
      build(options({ kind: "release" }, { run })),
      (error) =>
        error instanceof BuildError && /compile error/.test(error.message),
    );
    assert.equal(checked.length, 0);
  });
  const unreadableSettings: { name: string; result: CommandResult }[] = [
    {
      name: "fails",
      // Settings the build would accept, so only the exit status rejects it.
      result: {
        status: 1,
        stdout: JSON.stringify({
          GOFLAGS: "",
          GOHOSTOS: "linux",
          GOHOSTARCH: "arm64",
          GOROOT: "/goroot",
          GOVERSION: "go1.26.5",
        }),
        stderr: "no go",
      },
    },
    { name: "prints no JSON", result: { status: 0, stdout: "x", stderr: "" } },
    {
      name: "omits a setting",
      result: {
        status: 0,
        // Every setting but GOROOT, with values the build accepts.
        stdout: JSON.stringify({
          GOFLAGS: "",
          GOHOSTOS: "linux",
          GOHOSTARCH: "arm64",
          GOVERSION: "go1.26.5",
        }),
        stderr: "",
      },
    },
  ];
  for (const { name, result } of unreadableSettings) {
    it(`stops when go env ${name}`, async () => {
      const run: Runner = (command, args, opts) =>
        command === "go" && args[0] === "env"
          ? result
          : fakeRunner()(command, args, opts);
      await assert.rejects(
        build(options({ kind: "release" }, { run })),
        BuildError,
      );
      assert.equal(checked.length, 0);
    });
  }

  // go env -w values reach every go command even when the environment
  // variable is empty, so the build refuses them before anything else.
  const refusedSettings: { name: string; changes: Record<string, string> }[] = [
    { name: "GOFLAGS", changes: { GOFLAGS: "-tags=test" } },
    { name: "another Go version", changes: { GOVERSION: "go1.27.1" } },
  ];
  for (const { name, changes } of refusedSettings) {
    it(`stops on ${name} before touching the output`, async () => {
      const marker = path.join(extensionDir, "dist", "previous.js");
      mkdirSync(path.dirname(marker), { recursive: true });
      writeFileSync(marker, "");
      await assert.rejects(
        build(
          options(
            { kind: "release" },
            { run: fakeRunner(0, goSettings(changes)) },
          ),
        ),
        BuildError,
      );
      assert.ok(existsSync(marker));
      assert.deepEqual(
        calls.map((call) => call.args[0]),
        ["env"],
      );
    });
  }
});

describe("the build command", () => {
  const script = path.join(extensionRoot, "scripts", "build.ts");
  // Arguments it rejects before it reads go.mod or runs anything.
  // One row: parseBuildArgs's table covers each rejection; this shows the
  // entry point turns a BuildError into "build: " on stderr and exit 1.
  for (const argv of [["release", "--delay", "1"]]) {
    it(`exits 1 for ${JSON.stringify(argv)}`, () => {
      const result = spawnSync(process.execPath, [script, ...argv], {
        encoding: "utf8",
      });
      assert.equal(result.status, 1, result.stderr);
      assert.match(result.stderr, /^build: /);
    });
  }
});
