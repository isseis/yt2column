import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import {
  type Dirent,
  chmodSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  renameSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { afterEach, describe, it } from "node:test";

import {
  devIconSources,
  iconFile,
  iconSizes,
} from "../scripts/build-variant.ts";
import { extensionDir } from "./helpers/paths.ts";

/** The source SVGs, relative to the extension directory. */
const sourceSvgs: readonly string[] = ["icons/release.svg", "icons/dev.svg"];

/** The record's own path, relative to the extension directory. */
const recordPath = "icons/SHA256SUMS";

/** The directories that may hold icon files, relative to the extension directory. */
const iconDirs: readonly string[] = ["icons", "static/icons"];

/**
 * Every .svg or .png (any letter case) under root/dir, as paths from root.
 * Fails closed like the icon tool: a symbolic link, or a directory that
 * cannot be read, is added to problems instead of being passed over. Only a
 * missing top-level directory is skipped.
 */
function listIconFiles(
  root: string,
  dir: string,
  problems: string[],
  top = true,
): string[] {
  let entries: Dirent[];
  try {
    if (lstatSync(path.join(root, dir)).isSymbolicLink()) {
      problems.push(`${dir}: is a symbolic link`);
      return [];
    }
    entries = readdirSync(path.join(root, dir), { withFileTypes: true });
  } catch (error) {
    if (top && (error as NodeJS.ErrnoException).code === "ENOENT") {
      return [];
    }
    problems.push(`${dir}: cannot be read`);
    return [];
  }
  return entries.flatMap((entry) => {
    const relative = `${dir}/${entry.name}`;
    if (entry.isSymbolicLink()) {
      problems.push(`${relative}: is a symbolic link`);
      return [];
    }
    if (entry.isDirectory()) {
      return listIconFiles(root, relative, problems, false);
    }
    return /\.(svg|png)$/i.test(entry.name) ? [relative] : [];
  });
}

const lineForm = /^([0-9a-f]{64}) {2}(\S.*)$/;

/**
 * Every problem the record has against the tree under root: a line of the
 * wrong form, a repeated path, an unrecorded .svg or .png in an icon
 * directory, a recorded file that is missing, and a hash that differs.
 */
function recordProblems(root: string, record: string): string[] {
  const problems: string[] = [];
  const hashes = new Map<string, string>();
  if (record !== "" && !record.endsWith("\n")) {
    problems.push("the record does not end with a newline");
  }
  const lines = record === "" ? [] : record.replace(/\n$/, "").split("\n");
  const paths: string[] = [];
  for (const line of lines) {
    const match = lineForm.exec(line);
    if (match === null) {
      problems.push(`malformed line: ${JSON.stringify(line)}`);
      continue;
    }
    const [, hash, file] = match as unknown as [string, string, string];
    if (hashes.has(file)) {
      problems.push(`${file}: recorded more than once`);
      continue;
    }
    hashes.set(file, hash);
    paths.push(file);
  }
  const sorted = [...paths].sort((a, b) =>
    Buffer.from(a).compare(Buffer.from(b)),
  );
  if (sorted.some((file, index) => file !== paths[index])) {
    problems.push("the lines are not sorted by path bytes");
  }
  for (const dir of iconDirs) {
    for (const relative of listIconFiles(root, dir, problems)) {
      if (!hashes.has(relative)) {
        problems.push(`${relative}: not in the record`);
      }
    }
  }
  for (const [file, hash] of hashes) {
    let bytes: Buffer;
    try {
      bytes = readFileSync(path.join(root, file));
    } catch {
      problems.push(`${file}: missing`);
      continue;
    }
    const actual = createHash("sha256").update(bytes).digest("hex");
    if (actual !== hash) {
      problems.push(`${file}: hash differs from the record`);
    }
  }
  return problems;
}

/** The recorded paths, which must equal the declared icon files. */
function expectedRecordPaths(): string[] {
  return [
    ...sourceSvgs,
    ...iconSizes.map((size) => `static/${iconFile(size)}`),
    ...devIconSources(),
  ].sort();
}

describe("icon hash record", () => {
  const record = readFileSync(path.join(extensionDir, recordPath), "utf8");

  it("matches the files in the work tree", () => {
    assert.deepEqual(recordProblems(extensionDir, record), []);
  });

  it("records exactly the declared icon files and the two source SVGs", () => {
    const recorded = record
      .replace(/\n$/, "")
      .split("\n")
      .map((line) => lineForm.exec(line)?.[2] ?? line)
      .sort();
    assert.deepEqual(recorded, expectedRecordPaths());
  });
});

// The plan asks for the record check itself to be shown failing on a broken
// record, a missing file, and an unrecorded file, so these cases exercise the
// checker on temporary trees.
describe("recordProblems", () => {
  const temps: string[] = [];
  afterEach(() => {
    for (const dir of temps.splice(0)) rmSync(dir, { recursive: true });
  });

  /** A tree with every recorded file, and the record that matches it. */
  function makeTree(): { root: string; record: string } {
    const root = mkdtempSync(path.join(tmpdir(), "icon-record-"));
    temps.push(root);
    const lines: string[] = [];
    for (const file of expectedRecordPaths()) {
      const target = path.join(root, file);
      mkdirSync(path.dirname(target), { recursive: true });
      const bytes = Buffer.from(`content of ${file}`);
      writeFileSync(target, bytes);
      lines.push(
        `${createHash("sha256").update(bytes).digest("hex")}  ${file}`,
      );
    }
    return { root, record: `${lines.join("\n")}\n` };
  }

  it("accepts a tree that matches its record", () => {
    const { root, record: text } = makeTree();
    assert.deepEqual(recordProblems(root, text), []);
  });

  it("reports a malformed line", () => {
    const { root, record: text } = makeTree();
    const problems = recordProblems(root, `${text}not a record line\n`);
    assert.ok(problems.some((p) => p.startsWith("malformed line")));
  });

  it("reports a repeated path", () => {
    const { root, record: text } = makeTree();
    const first = text.split("\n")[0] ?? "";
    const problems = recordProblems(root, `${first}\n${text}`);
    assert.ok(problems.some((p) => p.endsWith("recorded more than once")));
  });

  it("reports a recorded file that is missing", () => {
    const { root, record: text } = makeTree();
    rmSync(path.join(root, "icons/dev/icon-16.png"));
    assert.ok(
      recordProblems(root, text).includes("icons/dev/icon-16.png: missing"),
    );
  });

  it("reports a hash that differs from the file", () => {
    const { root, record: text } = makeTree();
    writeFileSync(path.join(root, "static/icons/icon-32.png"), "changed");
    assert.ok(
      recordProblems(root, text).includes(
        "static/icons/icon-32.png: hash differs from the record",
      ),
    );
  });

  it("reports an unrecorded .png and .svg in an icon directory", () => {
    const { root, record: text } = makeTree();
    writeFileSync(path.join(root, "static/icons/stray.png"), "x");
    writeFileSync(path.join(root, "icons/stray.svg"), "x");
    mkdirSync(path.join(root, "static/icons/old"));
    writeFileSync(path.join(root, "static/icons/old/icon-16.PNG"), "x");
    const problems = recordProblems(root, text);
    assert.ok(problems.includes("static/icons/stray.png: not in the record"));
    assert.ok(problems.includes("icons/stray.svg: not in the record"));
    assert.ok(
      problems.includes("static/icons/old/icon-16.PNG: not in the record"),
    );
  });

  it("reports a symbolic link in an icon directory", () => {
    const { root, record: text } = makeTree();
    mkdirSync(path.join(root, "static/icons/real"));
    symlinkSync("real", path.join(root, "static/icons/link"));
    const problems = recordProblems(root, text);
    assert.ok(problems.includes("static/icons/link: is a symbolic link"));
  });

  it("reports a record whose recorded directory is a symbolic link", () => {
    const { root, record: text } = makeTree();
    renameSync(path.join(root, "icons/dev"), path.join(root, "icons/real"));
    symlinkSync("real", path.join(root, "icons/dev"));
    assert.ok(
      recordProblems(root, text).includes("icons/dev: is a symbolic link"),
    );
  });

  it("reports a scanned top-level directory that is a symbolic link", () => {
    const { root, record: text } = makeTree();
    renameSync(
      path.join(root, "static/icons"),
      path.join(root, "static/real-icons"),
    );
    symlinkSync("real-icons", path.join(root, "static/icons"));
    assert.ok(
      recordProblems(root, text).includes("static/icons: is a symbolic link"),
    );
  });

  it("reports an icon directory that cannot be read", (t) => {
    if (process.getuid?.() === 0) {
      t.skip("a superuser can read any directory");
      return;
    }
    const { root, record: text } = makeTree();
    const locked = path.join(root, "icons/locked");
    mkdirSync(locked);
    writeFileSync(path.join(locked, "stray.png"), "x");
    chmodSync(locked, 0o000);
    try {
      const problems = recordProblems(root, text);
      assert.ok(
        problems.some((p) => p.startsWith("icons/locked: cannot be read")),
        problems.join("\n"),
      );
    } finally {
      chmodSync(locked, 0o700);
    }
  });

  it("reports a record whose lines are out of order", () => {
    const { root, record: text } = makeTree();
    const lines = text.replace(/\n$/, "").split("\n").reverse();
    const problems = recordProblems(root, `${lines.join("\n")}\n`);
    assert.ok(problems.includes("the lines are not sorted by path bytes"));
  });
});
