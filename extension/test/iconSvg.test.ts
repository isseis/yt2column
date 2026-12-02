import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
import { describe, it } from "node:test";

import { JSDOM } from "jsdom";

import { contrast } from "./helpers/contrast.ts";
import { extensionDir } from "./helpers/paths.ts";

const SVG_NS = "http://www.w3.org/2000/svg";

const ALLOWED_ATTRIBUTES_BY_TAG: Readonly<Record<string, ReadonlySet<string>>> =
  {
    svg: new Set(["xmlns", "viewBox", "width", "height"]),
    rect: new Set([
      "id",
      "x",
      "y",
      "width",
      "height",
      "rx",
      "fill",
      "stroke",
      "stroke-width",
    ]),
    circle: new Set(["id", "cx", "cy", "r", "fill"]),
    polygon: new Set(["id", "points", "fill", "stroke", "stroke-width"]),
  };

/** Element drawing order from backmost (outline) to frontmost. */
const EXPECTED_ORDER = [
  "ground",
  "video-circle",
  "play",
  "arrow-stem",
  "arrow-foot",
  "arrow-head",
  "page",
  "heading",
  "line-1",
  "line-2",
  "line-3",
] as const;

type ElementId = (typeof EXPECTED_ORDER)[number];

interface Point {
  readonly x: number;
  readonly y: number;
}

interface InnerRectSpec {
  readonly tag: "rect";
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
  readonly rx: number;
}

interface InnerCircleSpec {
  readonly tag: "circle";
  readonly cx: number;
  readonly cy: number;
  readonly r: number;
}

interface InnerPolygonSpec {
  readonly tag: "polygon";
  readonly points: readonly Point[];
}

type InnerSpec = InnerRectSpec | InnerCircleSpec | InnerPolygonSpec;

/** Shared geometry of the ten inner motif elements from the agreed prototype. */
const INNER_SPECS: Readonly<Record<Exclude<ElementId, "ground">, InnerSpec>> = {
  "video-circle": { tag: "circle", cx: 40, cy: 40, r: 19 },
  play: {
    tag: "polygon",
    points: [
      { x: 35.5, y: 31 },
      { x: 50, y: 40 },
      { x: 35.5, y: 49 },
    ],
  },
  "arrow-stem": { tag: "rect", x: 33, y: 64, width: 6.5, height: 22, rx: 3 },
  "arrow-foot": {
    tag: "rect",
    x: 33,
    y: 79.5,
    width: 20,
    height: 6.5,
    rx: 3,
  },
  "arrow-head": {
    tag: "polygon",
    points: [
      { x: 48, y: 73 },
      { x: 60, y: 82.75 },
      { x: 48, y: 92.5 },
    ],
  },
  page: { tag: "rect", x: 64, y: 42, width: 44, height: 64, rx: 7 },
  heading: { tag: "rect", x: 71, y: 52, width: 30, height: 9, rx: 2.5 },
  "line-1": { tag: "rect", x: 71, y: 67, width: 30, height: 6.5, rx: 2 },
  "line-2": { tag: "rect", x: 71, y: 79, width: 30, height: 6.5, rx: 2 },
  "line-3": { tag: "rect", x: 71, y: 91, width: 20, height: 6.5, rx: 2 },
};

/** Octagon prototype vertices before uniform scaling and translation. */
const DEV_PROTOTYPE_VERTICES: readonly Point[] = [
  { x: 36, y: 8 },
  { x: 92, y: 8 },
  { x: 120, y: 36 },
  { x: 120, y: 92 },
  { x: 92, y: 120 },
  { x: 36, y: 120 },
  { x: 8, y: 92 },
  { x: 8, y: 36 },
];

/** Default light and dark toolbar background colours of Chrome and Brave. */
const TOOLBAR_BACKGROUNDS: readonly {
  readonly name: string;
  readonly colour: string;
}[] = [
  { name: "Chrome/Brave light", colour: "#FFFFFF" },
  { name: "Chrome dark", colour: "#3C3C3C" },
  { name: "Brave dark", colour: "#39393B" },
  { name: "Chrome dark (kChromeDarkNeutrals26)", colour: "#363840" },
];

/** Internal element pairs that must each reach 3:1 non-text contrast. */
const INTERNAL_CONTRAST_PAIRS: readonly (readonly [ElementId, ElementId])[] = [
  ["video-circle", "ground"],
  ["arrow-stem", "ground"],
  ["arrow-foot", "ground"],
  ["arrow-head", "ground"],
  ["play", "video-circle"],
  ["page", "ground"],
  ["heading", "page"],
  ["line-1", "page"],
  ["line-2", "page"],
  ["line-3", "page"],
];

interface VariantSpec {
  readonly name: "release" | "dev";
  readonly file: string;
  readonly groundTag: "rect" | "polygon";
  readonly strokeColour: string;
  readonly fills: Readonly<Record<ElementId, string>>;
}

const VARIANTS: readonly VariantSpec[] = [
  {
    name: "release",
    file: path.join(extensionDir, "icons", "release.svg"),
    groundTag: "rect",
    strokeColour: "#4285F4",
    fills: {
      ground: "#1A5FC8",
      "video-circle": "#BFDBFE",
      play: "#15499E",
      "arrow-stem": "#BFDBFE",
      "arrow-foot": "#BFDBFE",
      "arrow-head": "#BFDBFE",
      page: "#FFFFFF",
      heading: "#1A5FC8",
      "line-1": "#1E3A63",
      "line-2": "#1E3A63",
      "line-3": "#1E3A63",
    },
  },
  {
    name: "dev",
    file: path.join(extensionDir, "icons", "dev.svg"),
    groundTag: "polygon",
    strokeColour: "#D4700A",
    fills: {
      ground: "#B45309",
      "video-circle": "#FDE68A",
      play: "#92400E",
      "arrow-stem": "#FDE68A",
      "arrow-foot": "#FDE68A",
      "arrow-head": "#FDE68A",
      page: "#FFFFFF",
      heading: "#B45309",
      "line-1": "#78350F",
      "line-2": "#78350F",
      "line-3": "#78350F",
    },
  },
];

const NUMERIC_RE = /^-?\d+(?:\.\d+)?$/;

/** SVG 1.1 whitespace (SP, HTAB, CR, LF); excludes U+00A0 and other JS \s characters. */
const SVG_WSP_TRIM_RE = /^[ \t\r\n]+|[ \t\r\n]+$/g;
const SVG_WSP_SPLIT_RE = /[ \t\r\n]+/;

/** Reads a required finite decimal number attribute, rejecting any non-numeric text. */
function readNumberAttr(element: Element, name: string): number {
  const raw = element.getAttribute(name);
  assert.ok(raw !== null, `${element.id || element.tagName} missing ${name}`);
  assert.match(raw, NUMERIC_RE, `${element.id || element.tagName} ${name}`);
  const value = Number(raw);
  assert.ok(Number.isFinite(value), `${element.id || element.tagName} ${name}`);
  return value;
}

/** Parses an SVG points attribute ("x1,y1 x2,y2 ...") into coordinate pairs. */
function parsePoints(raw: string, label: string): Point[] {
  const trimmed = raw.replace(SVG_WSP_TRIM_RE, "");
  assert.ok(trimmed !== "", `${label} empty points`);
  const tokens = trimmed.split(SVG_WSP_SPLIT_RE);
  return tokens.map((token) => {
    const parts = token.split(",");
    assert.equal(parts.length, 2, `${label} point "${token}"`);
    const [xs, ys] = parts;
    assert.ok(xs !== undefined && ys !== undefined);
    assert.match(xs, NUMERIC_RE, `${label} point x "${xs}"`);
    assert.match(ys, NUMERIC_RE, `${label} point y "${ys}"`);
    return { x: Number(xs), y: Number(ys) };
  });
}

/** Returns the bounding-box corner points of every inner motif element. */
function innerMotifCorners(): readonly {
  readonly id: Exclude<ElementId, "ground">;
  readonly corners: readonly Point[];
}[] {
  return (
    Object.entries(INNER_SPECS) as [Exclude<ElementId, "ground">, InnerSpec][]
  ).map(([id, spec]) => {
    switch (spec.tag) {
      case "circle":
        return {
          id,
          corners: [
            { x: spec.cx - spec.r, y: spec.cy - spec.r },
            { x: spec.cx + spec.r, y: spec.cy - spec.r },
            { x: spec.cx + spec.r, y: spec.cy + spec.r },
            { x: spec.cx - spec.r, y: spec.cy + spec.r },
          ],
        };
      case "rect":
        return {
          id,
          corners: [
            { x: spec.x, y: spec.y },
            { x: spec.x + spec.width, y: spec.y },
            { x: spec.x + spec.width, y: spec.y + spec.height },
            { x: spec.x, y: spec.y + spec.height },
          ],
        };
      case "polygon":
        return { id, corners: spec.points };
    }
  });
}

const VIEW_BOX = { minX: 0, minY: 0, width: 128, height: 128 } as const;

/** Parses an SVG file with jsdom's XML parser and returns its document and root <svg> element. */
function parseSvg(filePath: string): {
  readonly doc: Document;
  readonly root: Element;
} {
  const text = readFileSync(filePath, "utf8");
  // jsdom throws a SyntaxError on malformed XML (it returns no <parsererror>
  // document), so a parse error fails the test by that throw.
  const dom = new JSDOM(text, { contentType: "image/svg+xml" });
  const doc = dom.window.document;
  const root = doc.documentElement;
  assert.ok(root !== null, `empty SVG ${filePath}`);
  assert.equal(root.tagName, "svg", `root element in ${filePath}`);
  assert.equal(root.namespaceURI, SVG_NS, `SVG namespace in ${filePath}`);
  return { doc, root };
}

/**
 * Computes the outer miter corner of a clockwise convex polygon vertex in
 * y-down SVG coordinates for a stroke of half-width `half`.
 */
function outerMiterPoint(
  prev: Point,
  curr: Point,
  next: Point,
  half: number,
): Point {
  const dx1 = curr.x - prev.x;
  const dy1 = curr.y - prev.y;
  const len1 = Math.hypot(dx1, dy1);
  assert.ok(len1 > 0, "zero-length polygon edge");
  const n1x = dy1 / len1;
  const n1y = -dx1 / len1;

  const dx2 = next.x - curr.x;
  const dy2 = next.y - curr.y;
  const len2 = Math.hypot(dx2, dy2);
  assert.ok(len2 > 0, "zero-length polygon edge");
  const n2x = dy2 / len2;
  const n2y = -dx2 / len2;

  const denom = 1 + n1x * n2x + n1y * n2y;
  assert.ok(denom > 1e-9, "degenerate polygon corner");
  return {
    x: curr.x + (half * (n1x + n2x)) / denom,
    y: curr.y + (half * (n1y + n2y)) / denom,
  };
}

for (const variant of VARIANTS) {
  describe(`source SVG (${variant.name})`, () => {
    const { doc, root } = parseSvg(variant.file);

    /** Returns direct child elements keyed by their id attribute. */
    function elementMap(): Map<ElementId, Element> {
      const map = new Map<ElementId, Element>();
      for (const child of root.children) {
        const id = child.getAttribute("id");
        if (id !== null) {
          map.set(id as ElementId, child);
        }
      }
      return map;
    }

    it("uses only the allowed SVG elements, attributes, and clean node structure", () => {
      // Document level must contain only the root <svg> (no processing instructions or doctypes).
      assert.equal(doc.childNodes.length, 1, "unexpected document-level nodes");
      assert.equal(doc.childNodes[0], root);

      // Every node directly under <svg> must be an element or whitespace text.
      for (const node of root.childNodes) {
        if (node.nodeType === 1) {
          continue;
        }
        assert.equal(
          node.nodeType,
          3,
          `unexpected node type ${String(node.nodeType)} inside <svg>`,
        );
        assert.equal(
          (node.textContent ?? "").trim(),
          "",
          "non-whitespace text inside <svg>",
        );
      }

      const allElements = [root, ...root.querySelectorAll("*")];
      for (const element of allElements) {
        const allowedAttrs = ALLOWED_ATTRIBUTES_BY_TAG[element.tagName];
        assert.ok(
          allowedAttrs !== undefined,
          `disallowed tag <${element.tagName}>`,
        );
        assert.equal(
          element.namespaceURI,
          SVG_NS,
          `non-SVG namespace on <${element.tagName}>`,
        );
        for (const attr of element.attributes) {
          assert.ok(
            allowedAttrs.has(attr.name),
            `disallowed attribute "${attr.name}" on <${element.tagName}>`,
          );
        }
      }

      // Shape elements must be leaf nodes with no nested elements or text.
      for (const child of root.children) {
        assert.equal(
          child.childNodes.length,
          0,
          `<${child.tagName} id="${child.getAttribute("id") ?? ""}"> must be empty`,
        );
      }
    });

    it("draws the 11 elements in the required back-to-front order", () => {
      const ids = [...root.children].map((el) => el.getAttribute("id"));
      assert.deepEqual(ids, [...EXPECTED_ORDER]);
    });

    it("scales and translates the prototype outline cleanly within the viewBox", () => {
      assert.equal(root.getAttribute("viewBox"), "0 0 128 128");
      assert.equal(root.getAttribute("width"), "128");
      assert.equal(root.getAttribute("height"), "128");
      const vb = VIEW_BOX;

      const elements = elementMap();
      const ground = elements.get("ground");
      assert.ok(ground !== undefined);
      assert.equal(ground.tagName, variant.groundTag);

      const strokeWidth = readNumberAttr(ground, "stroke-width");
      // At 16x16, 1 pixel equals viewBox.width / 16 (8 units at 128).
      assert.ok(
        strokeWidth >= vb.width / 16,
        `stroke-width ${String(strokeWidth)} is below 1px at 16x16`,
      );
      const half = strokeWidth / 2;

      if (variant.groundTag === "rect") {
        const x = readNumberAttr(ground, "x");
        const y = readNumberAttr(ground, "y");
        const width = readNumberAttr(ground, "width");
        const height = readNumberAttr(ground, "height");
        const rx = readNumberAttr(ground, "rx");

        assert.ok(width > 0 && height > 0, "ground rect dimensions");
        assert.equal(width, height, "ground rect must remain square");
        // Prototype outline is 112x112 with rx=24; ratio must stay 24/112.
        assert.ok(
          Math.abs(rx / width - 24 / 112) < 1e-5,
          `rx/width ratio ${String(rx / width)} drifts from 24/112`,
        );
        assert.ok(x - half >= vb.minX - 1e-6, "left stroke outside viewBox");
        assert.ok(y - half >= vb.minY - 1e-6, "top stroke outside viewBox");
        assert.ok(
          x + width + half <= vb.minX + vb.width + 1e-6,
          "right stroke outside viewBox",
        );
        assert.ok(
          y + height + half <= vb.minY + vb.height + 1e-6,
          "bottom stroke outside viewBox",
        );
        for (const { id, corners } of innerMotifCorners()) {
          for (const pt of corners) {
            assert.ok(
              pt.x >= x && pt.x <= x + width && pt.y >= y && pt.y <= y + height,
              `${id} point (${String(pt.x)}, ${String(pt.y)}) lies outside ground rect`,
            );
          }
        }
      } else {
        const pointsRaw = ground.getAttribute("points");
        assert.ok(pointsRaw !== null, "ground polygon missing points");
        const points = parsePoints(pointsRaw, "ground");
        assert.equal(points.length, DEV_PROTOTYPE_VERTICES.length);

        const p0 = points[0];
        const p1 = points[1];
        const ref0 = DEV_PROTOTYPE_VERTICES[0];
        const ref1 = DEV_PROTOTYPE_VERTICES[1];
        assert.ok(
          p0 !== undefined &&
            p1 !== undefined &&
            ref0 !== undefined &&
            ref1 !== undefined,
        );
        const scale = (p1.x - p0.x) / (ref1.x - ref0.x);
        assert.ok(scale > 0, `invalid scale ${String(scale)}`);
        const dx = p0.x - ref0.x * scale;
        const dy = p0.y - ref0.y * scale;

        for (let i = 0; i < points.length; i++) {
          const actual = points[i];
          const ref = DEV_PROTOTYPE_VERTICES[i];
          assert.ok(actual !== undefined && ref !== undefined);
          assert.ok(
            Math.abs(actual.x - (ref.x * scale + dx)) < 1e-4,
            `vertex ${String(i)} x mismatch`,
          );
          assert.ok(
            Math.abs(actual.y - (ref.y * scale + dy)) < 1e-4,
            `vertex ${String(i)} y mismatch`,
          );
        }

        // Every mitered outer corner of the stroked octagon must stay inside viewBox.
        for (let i = 0; i < points.length; i++) {
          const prev = points[(i + points.length - 1) % points.length];
          const curr = points[i];
          const next = points[(i + 1) % points.length];
          assert.ok(
            prev !== undefined && curr !== undefined && next !== undefined,
          );
          const outer = outerMiterPoint(prev, curr, next, half);
          assert.ok(
            outer.x >= vb.minX - 1e-6 &&
              outer.x <= vb.minX + vb.width + 1e-6 &&
              outer.y >= vb.minY - 1e-6 &&
              outer.y <= vb.minY + vb.height + 1e-6,
            `stroked corner ${String(i)} (${outer.x.toFixed(3)}, ${outer.y.toFixed(3)}) outside viewBox`,
          );
        }

        // Every inner motif corner must lie inside the clockwise convex ground octagon.
        for (const { id, corners } of innerMotifCorners()) {
          for (const pt of corners) {
            for (let i = 0; i < points.length; i++) {
              const curr = points[i];
              const next = points[(i + 1) % points.length];
              assert.ok(curr !== undefined && next !== undefined);
              const cross =
                (next.x - curr.x) * (pt.y - curr.y) -
                (next.y - curr.y) * (pt.x - curr.x);
              assert.ok(
                cross >= -1e-6,
                `${id} point (${String(pt.x)}, ${String(pt.y)}) lies outside ground polygon edge ${String(i)}`,
              );
            }
          }
        }
      }
    });

    it("keeps every inner motif element at its exact prototype geometry", () => {
      const elements = elementMap();
      for (const [id, spec] of Object.entries(INNER_SPECS) as [
        Exclude<ElementId, "ground">,
        InnerSpec,
      ][]) {
        const element = elements.get(id);
        assert.ok(element !== undefined, `missing ${id}`);
        assert.equal(element.tagName, spec.tag, `${id} tag`);

        switch (spec.tag) {
          case "circle":
            assert.equal(readNumberAttr(element, "cx"), spec.cx, `${id} cx`);
            assert.equal(readNumberAttr(element, "cy"), spec.cy, `${id} cy`);
            assert.equal(readNumberAttr(element, "r"), spec.r, `${id} r`);
            break;
          case "rect":
            assert.equal(readNumberAttr(element, "x"), spec.x, `${id} x`);
            assert.equal(readNumberAttr(element, "y"), spec.y, `${id} y`);
            assert.equal(
              readNumberAttr(element, "width"),
              spec.width,
              `${id} width`,
            );
            assert.equal(
              readNumberAttr(element, "height"),
              spec.height,
              `${id} height`,
            );
            assert.equal(readNumberAttr(element, "rx"), spec.rx, `${id} rx`);
            break;
          case "polygon": {
            const raw = element.getAttribute("points");
            assert.ok(raw !== null, `${id} missing points`);
            assert.deepEqual(parsePoints(raw, id), spec.points, `${id} points`);
            break;
          }
        }
      }
    });

    it("uses only the variant palette fills and applies the outline stroke only to ground", () => {
      const elements = elementMap();

      for (const id of EXPECTED_ORDER) {
        const element = elements.get(id);
        assert.ok(element !== undefined);
        assert.equal(
          element.getAttribute("fill"),
          variant.fills[id],
          `${id} fill`,
        );

        const stroke = element.getAttribute("stroke");
        const strokeWidth = element.getAttribute("stroke-width");
        if (id === "ground") {
          assert.equal(stroke, variant.strokeColour, "ground stroke");
          assert.ok(strokeWidth !== null, "ground stroke-width");
        } else {
          assert.equal(stroke, null, `${id} must not have stroke`);
          assert.equal(strokeWidth, null, `${id} must not have stroke-width`);
        }
      }
    });

    it("meets 3:1 outline contrast against every light and dark toolbar background", () => {
      const elements = elementMap();
      const ground = elements.get("ground");
      assert.ok(ground !== undefined);
      const boundaryColour =
        ground.getAttribute("stroke") ?? ground.getAttribute("fill");
      assert.ok(boundaryColour !== null, "ground boundary colour");

      for (const bg of TOOLBAR_BACKGROUNDS) {
        const ratio = contrast(boundaryColour, bg.colour);
        assert.ok(
          ratio >= 3,
          `${variant.name} boundary ${boundaryColour} on ${bg.name} (${bg.colour}): ${ratio.toFixed(2)}:1 < 3:1`,
        );
      }
    });

    it("meets 3:1 contrast for every internal element pair", () => {
      const elements = elementMap();
      for (const [fgId, bgId] of INTERNAL_CONTRAST_PAIRS) {
        const fg = elements.get(fgId)?.getAttribute("fill");
        const bg = elements.get(bgId)?.getAttribute("fill");
        assert.ok(fg !== undefined && fg !== null, `${fgId} fill`);
        assert.ok(bg !== undefined && bg !== null, `${bgId} fill`);
        const ratio = contrast(fg, bg);
        assert.ok(
          ratio >= 3,
          `${variant.name} ${fgId} (${fg}) on ${bgId} (${bg}): ${ratio.toFixed(2)}:1 < 3:1`,
        );
      }
    });
  });
}
