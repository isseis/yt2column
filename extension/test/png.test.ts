import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { crc32, deflateSync } from "node:zlib";

import { PngFormatError, readPngSize } from "../scripts/png.ts";

const PNG_SIGNATURE = new Uint8Array([
  0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
]);

const ADAM7_PASSES: readonly (readonly [number, number, number, number])[] = [
  [0, 8, 0, 8],
  [4, 8, 0, 8],
  [0, 4, 4, 8],
  [2, 4, 0, 4],
  [0, 2, 2, 4],
  [1, 2, 0, 2],
  [0, 1, 1, 2],
];

/** Builds a PNG chunk with a valid big-endian length, 4-byte type, data, and CRC-32. */
function makeChunk(type: string, data: Uint8Array = new Uint8Array()): Buffer {
  const typeBytes = Buffer.from(type, "ascii");
  const out = Buffer.alloc(12 + data.length);
  out.writeUInt32BE(data.length, 0);
  typeBytes.copy(out, 4);
  Buffer.from(data.buffer, data.byteOffset, data.byteLength).copy(out, 8);
  const crc = crc32(out.subarray(4, 8 + data.length));
  out.writeUInt32BE(crc >>> 0, 8 + data.length);
  return out;
}

interface IhdrFields {
  readonly width: number;
  readonly height: number;
  readonly bitDepth: number;
  readonly colorType: number;
  readonly compression?: number;
  readonly filter?: number;
  readonly interlace?: number;
}

/** Builds a 13-byte IHDR payload. */
function makeIhdrData(fields: IhdrFields): Buffer {
  const buf = Buffer.alloc(13);
  buf.writeUInt32BE(fields.width, 0);
  buf.writeUInt32BE(fields.height, 4);
  buf[8] = fields.bitDepth;
  buf[9] = fields.colorType;
  buf[10] = fields.compression ?? 0;
  buf[11] = fields.filter ?? 0;
  buf[12] = fields.interlace ?? 0;
  return buf;
}

/** Returns the number of samples per pixel for a valid colour type. */
function channelCount(colorType: number): number {
  switch (colorType) {
    case 0:
    case 3:
      return 1;
    case 2:
      return 3;
    case 4:
      return 2;
    case 6:
      return 4;
    default:
      throw new Error(`unexpected colour type ${String(colorType)}`);
  }
}

/** Builds uncompressed scanlines for an image, optionally cycling filter types 0..4. */
function makeRawImage(
  fields: IhdrFields,
  filterForRow: (rowIndex: number) => number = () => 0,
): Buffer {
  const bpp = channelCount(fields.colorType) * fields.bitDepth;
  const rows: Buffer[] = [];
  let rowIndex = 0;

  const appendPass = (w: number, h: number): void => {
    if (w <= 0 || h <= 0) {
      return;
    }
    const payloadBytes = Math.ceil((w * bpp) / 8);
    for (let r = 0; r < h; r++) {
      const row = Buffer.alloc(1 + payloadBytes);
      row[0] = filterForRow(rowIndex);
      rowIndex += 1;
      rows.push(row);
    }
  };

  if ((fields.interlace ?? 0) === 1) {
    for (const [x0, dx, y0, dy] of ADAM7_PASSES) {
      const pw =
        fields.width > x0 ? Math.floor((fields.width - x0 + dx - 1) / dx) : 0;
      const ph =
        fields.height > y0 ? Math.floor((fields.height - y0 + dy - 1) / dy) : 0;
      appendPass(pw, ph);
    }
  } else {
    appendPass(fields.width, fields.height);
  }

  return Buffer.concat(rows);
}

/** Assembles a complete valid PNG for the given header fields and optional extra chunks. */
function buildPng(
  fields: IhdrFields,
  options?: {
    readonly raw?: Buffer;
    readonly idatData?: Uint8Array;
    readonly splitIdatAt?: number;
    readonly includePlte?: boolean;
    readonly extraBeforeIdat?: readonly Buffer[];
    readonly filterForRow?: (rowIndex: number) => number;
  },
): Buffer {
  const chunks: Buffer[] = [makeChunk("IHDR", makeIhdrData(fields))];
  if (options?.extraBeforeIdat !== undefined) {
    chunks.push(...options.extraBeforeIdat);
  }
  if (options?.includePlte ?? fields.colorType === 3) {
    chunks.push(
      makeChunk("PLTE", Buffer.from([0x1a, 0x5f, 0xc8, 0xff, 0xff, 0xff])),
    );
  }
  const idat =
    options?.idatData ??
    deflateSync(options?.raw ?? makeRawImage(fields, options?.filterForRow));
  if (options?.splitIdatAt !== undefined) {
    chunks.push(makeChunk("IDAT", idat.subarray(0, options.splitIdatAt)));
    chunks.push(makeChunk("IDAT", idat.subarray(options.splitIdatAt)));
  } else {
    chunks.push(makeChunk("IDAT", idat));
  }
  chunks.push(makeChunk("IEND"));
  return Buffer.concat([PNG_SIGNATURE, ...chunks]);
}

function isPngFormatError(err: unknown): err is PngFormatError {
  return err instanceof PngFormatError;
}

describe("readPngSize", () => {
  const validCases: readonly {
    readonly name: string;
    readonly fields: IhdrFields;
    readonly png: () => Uint8Array;
  }[] = [
    {
      name: "non-interlaced 8-bit RGBA with alpha",
      fields: { width: 16, height: 16, bitDepth: 8, colorType: 6 },
      png: () => buildPng({ width: 16, height: 16, bitDepth: 8, colorType: 6 }),
    },
    {
      name: "16-bit RGBA with all five scanline filter types",
      fields: { width: 7, height: 5, bitDepth: 16, colorType: 6 },
      png: () =>
        buildPng(
          { width: 7, height: 5, bitDepth: 16, colorType: 6 },
          { filterForRow: (row) => row % 5 },
        ),
    },
    {
      name: "sub-byte 1-bit greyscale with non-multiple-of-8 width",
      fields: { width: 5, height: 3, bitDepth: 1, colorType: 0 },
      png: () => buildPng({ width: 5, height: 3, bitDepth: 1, colorType: 0 }),
    },
    {
      name: "sub-byte 2-bit palette PNG with PLTE before IDAT",
      fields: { width: 5, height: 4, bitDepth: 2, colorType: 3 },
      png: () => buildPng({ width: 5, height: 4, bitDepth: 2, colorType: 3 }),
    },
    {
      name: "greyscale with alpha and ancillary tEXt chunk",
      fields: { width: 4, height: 4, bitDepth: 8, colorType: 4 },
      png: () =>
        buildPng(
          { width: 4, height: 4, bitDepth: 8, colorType: 4 },
          {
            extraBeforeIdat: [makeChunk("tEXt", Buffer.from("k\0v", "ascii"))],
          },
        ),
    },
    {
      name: "split consecutive IDAT chunks",
      fields: { width: 8, height: 8, bitDepth: 8, colorType: 2 },
      png: () =>
        buildPng(
          { width: 8, height: 8, bitDepth: 8, colorType: 2 },
          { splitIdatAt: 4 },
        ),
    },
    {
      name: "RGBA PNG with optional suggested PLTE before IDAT",
      fields: { width: 4, height: 4, bitDepth: 8, colorType: 6 },
      png: () =>
        buildPng(
          { width: 4, height: 4, bitDepth: 8, colorType: 6 },
          { includePlte: true },
        ),
    },
    {
      name: "Adam7 interlaced 16x16 RGBA",
      fields: {
        width: 16,
        height: 16,
        bitDepth: 8,
        colorType: 6,
        interlace: 1,
      },
      png: () =>
        buildPng(
          { width: 16, height: 16, bitDepth: 8, colorType: 6, interlace: 1 },
          { filterForRow: (row) => row % 5 },
        ),
    },
    {
      name: "Adam7 interlaced 5x3 (empty pass 3) at 1-bit depth",
      fields: { width: 5, height: 3, bitDepth: 1, colorType: 0, interlace: 1 },
      png: () =>
        buildPng({
          width: 5,
          height: 3,
          bitDepth: 1,
          colorType: 0,
          interlace: 1,
        }),
    },
    {
      name: "Adam7 interlaced 1x1 (passes 2..7 empty)",
      fields: { width: 1, height: 1, bitDepth: 8, colorType: 6, interlace: 1 },
      png: () =>
        buildPng({
          width: 1,
          height: 1,
          bitDepth: 8,
          colorType: 6,
          interlace: 1,
        }),
    },
    {
      name: "subarray view with non-zero byteOffset",
      fields: { width: 3, height: 2, bitDepth: 8, colorType: 6 },
      png: () => {
        const inner = buildPng({
          width: 3,
          height: 2,
          bitDepth: 8,
          colorType: 6,
        });
        const padded = Buffer.concat([Buffer.from([0xaa, 0xbb, 0xcc]), inner]);
        return padded.subarray(3);
      },
    },
  ];

  for (const tc of validCases) {
    it(`accepts ${tc.name}`, () => {
      assert.deepEqual(readPngSize(tc.png()), {
        width: tc.fields.width,
        height: tc.fields.height,
      });
    });
  }

  const baseFields: IhdrFields = {
    width: 4,
    height: 4,
    bitDepth: 8,
    colorType: 6,
  };

  const invalidCases: readonly {
    readonly name: string;
    readonly png: () => Uint8Array;
    /**
     * Optional reason check used only when a unit test cannot construct a
     * multi-GiB fixture that would bypass downstream bounds checks.
     */
    readonly reasonPattern?: RegExp;
  }[] = [
    {
      name: "empty buffer",
      png: () => new Uint8Array(),
    },
    {
      name: "wrong PNG signature",
      png: () => {
        const buf = buildPng(baseFields);
        buf[0] = 0x00;
        return buf;
      },
    },
    {
      name: "CRC mismatch",
      png: () => {
        const buf = buildPng(baseFields);
        // Flip a bit in IHDR's CRC (bytes 8+8+13 .. 8+8+13+4).
        buf[8 + 8 + 13] = (buf[8 + 8 + 13] ?? 0) ^ 0x01;
        return buf;
      },
    },
    {
      name: "truncated chunk header",
      png: () => Buffer.concat([PNG_SIGNATURE, Buffer.from([0, 0, 0, 1])]),
    },
    {
      name: "chunk length extending past end of file",
      png: () => {
        const buf = buildPng(baseFields);
        // Overwrite IHDR length (offset 8) with a length larger than the file.
        buf.writeUInt32BE(buf.length + 10, 8);
        return buf;
      },
    },
    {
      name: "chunk length exceeding 31-bit PNG limit",
      png: () => {
        const buf = buildPng(baseFields);
        buf.writeUInt32BE(0x80000000, 8);
        return buf;
      },
      // A 2 GiB buffer cannot be allocated in a unit test, so matching reason
      // distinguishes the 31-bit limit guard from the EOF bounds check.
      reasonPattern: /exceeds limit/,
    },
    {
      name: "non-ASCII-letter chunk type",
      png: () => {
        // Place "1234" (bit 5 of 0x31 is 1, ancillary-shaped) inside an
        // otherwise valid PNG so only the ASCII-letter check rejects it.
        const badType = Buffer.from([0x31, 0x32, 0x33, 0x34]);
        const chunk = Buffer.alloc(12);
        chunk.writeUInt32BE(0, 0);
        badType.copy(chunk, 4);
        chunk.writeUInt32BE(crc32(badType) >>> 0, 8);
        return buildPng(baseFields, { extraBeforeIdat: [chunk] });
      },
    },
    {
      name: "unknown critical chunk",
      png: () => buildPng(baseFields, { extraBeforeIdat: [makeChunk("ABCD")] }),
    },
    {
      name: "IHDR not first chunk",
      png: () =>
        Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("tEXt", Buffer.from("k\0v", "ascii")),
          makeChunk("IHDR", makeIhdrData(baseFields)),
          makeChunk("IDAT", deflateSync(makeRawImage(baseFields))),
          makeChunk("IEND"),
        ]),
    },
    {
      name: "IHDR with wrong length",
      png: () =>
        Buffer.concat([
          PNG_SIGNATURE,
          makeChunk(
            "IHDR",
            Buffer.concat([makeIhdrData(baseFields), Buffer.from([0x00])]),
          ),
          makeChunk("IDAT", deflateSync(makeRawImage(baseFields))),
          makeChunk("IEND"),
        ]),
    },
    {
      name: "duplicate IHDR chunk",
      png: () =>
        Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("IHDR", makeIhdrData(baseFields)),
          makeChunk("IHDR", makeIhdrData(baseFields)),
          makeChunk("IDAT", deflateSync(makeRawImage(baseFields))),
          makeChunk("IEND"),
        ]),
    },
    {
      name: "trailing bytes after IEND",
      png: () => Buffer.concat([buildPng(baseFields), Buffer.from([0x00])]),
    },
    {
      name: "non-zero-length IEND chunk",
      png: () =>
        Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("IHDR", makeIhdrData(baseFields)),
          makeChunk("IDAT", deflateSync(makeRawImage(baseFields))),
          makeChunk("IEND", Buffer.from([0x00])),
        ]),
    },
    {
      name: "missing IEND chunk",
      png: () =>
        Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("IHDR", makeIhdrData(baseFields)),
          makeChunk("IDAT", deflateSync(makeRawImage(baseFields))),
        ]),
    },
    {
      name: "zero width in IHDR",
      png: () =>
        Buffer.concat([
          PNG_SIGNATURE,
          makeChunk(
            "IHDR",
            makeIhdrData({ ...baseFields, width: 0, height: 4 }),
          ),
          makeChunk("IDAT", deflateSync(Buffer.alloc(0))),
          makeChunk("IEND"),
        ]),
    },
    {
      name: "zero height in IHDR",
      png: () =>
        Buffer.concat([
          PNG_SIGNATURE,
          makeChunk(
            "IHDR",
            makeIhdrData({ ...baseFields, width: 4, height: 0 }),
          ),
          makeChunk("IDAT", deflateSync(Buffer.alloc(0))),
          makeChunk("IEND"),
        ]),
    },
    {
      name: "width exceeding 31-bit PNG limit",
      png: () =>
        Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("IHDR", makeIhdrData({ ...baseFields, width: 0x80000000 })),
          makeChunk("IDAT", deflateSync(Buffer.alloc(0))),
          makeChunk("IEND"),
        ]),
      // A multi-GiB image cannot be allocated in a unit test, so matching
      // reason distinguishes the 31-bit dimension guard from scanline length.
      reasonPattern: /invalid dimensions/,
    },
    {
      name: "height exceeding 31-bit PNG limit",
      png: () =>
        Buffer.concat([
          PNG_SIGNATURE,
          makeChunk(
            "IHDR",
            makeIhdrData({ ...baseFields, height: 0x80000000 }),
          ),
          makeChunk("IDAT", deflateSync(Buffer.alloc(0))),
          makeChunk("IEND"),
        ]),
      // Same rationale as the width 31-bit limit case above.
      reasonPattern: /invalid dimensions/,
    },
    {
      name: "invalid colour type",
      png: () =>
        Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("IHDR", makeIhdrData({ ...baseFields, colorType: 1 })),
          makeChunk("IDAT", deflateSync(Buffer.alloc(1))),
          makeChunk("IEND"),
        ]),
    },
    {
      name: "invalid bit depth for RGBA colour type",
      png: () =>
        Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("IHDR", makeIhdrData({ ...baseFields, bitDepth: 4 })),
          // 4x4 at 4*4=16 bpp -> 4 rows of (1 filter + 8 data) = 36 bytes, so
          // only samplesPerPixel rejects this PNG.
          makeChunk("IDAT", deflateSync(Buffer.alloc(36))),
          makeChunk("IEND"),
        ]),
    },
    {
      name: "invalid bit depth 16 for palette colour type",
      png: () =>
        Buffer.concat([
          PNG_SIGNATURE,
          makeChunk(
            "IHDR",
            makeIhdrData({ ...baseFields, colorType: 3, bitDepth: 16 }),
          ),
          makeChunk("PLTE", Buffer.from([0, 0, 0])),
          // 4x4 at 1*16=16 bpp -> 4 rows of (1 filter + 8 data) = 36 bytes, so
          // only samplesPerPixel rejects this PNG.
          makeChunk("IDAT", deflateSync(Buffer.alloc(36))),
          makeChunk("IEND"),
        ]),
    },
    {
      name: "non-zero compression method",
      png: () =>
        buildPng(
          { ...baseFields, compression: 1 },
          { raw: makeRawImage(baseFields) },
        ),
    },
    {
      name: "non-zero filter method",
      png: () =>
        buildPng(
          { ...baseFields, filter: 1 },
          { raw: makeRawImage(baseFields) },
        ),
    },
    {
      name: "invalid interlace method",
      png: () =>
        buildPng(
          { ...baseFields, interlace: 2 },
          { raw: makeRawImage(baseFields) },
        ),
    },
    {
      name: "missing IDAT chunk",
      png: () =>
        Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("IHDR", makeIhdrData(baseFields)),
          makeChunk("IEND"),
        ]),
    },
    {
      name: "non-consecutive IDAT chunks",
      png: () => {
        const compressed = deflateSync(makeRawImage(baseFields));
        return Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("IHDR", makeIhdrData(baseFields)),
          makeChunk("IDAT", compressed.subarray(0, 4)),
          makeChunk("tEXt", Buffer.from("k\0v", "ascii")),
          makeChunk("IDAT", compressed.subarray(4)),
          makeChunk("IEND"),
        ]);
      },
    },
    {
      name: "undecompressable IDAT bytes",
      png: () =>
        buildPng(baseFields, {
          idatData: Buffer.from([0x01, 0x02, 0x03, 0x04]),
        }),
    },
    {
      name: "truncated zlib stream in IDAT",
      png: () => {
        const compressed = deflateSync(makeRawImage(baseFields));
        return buildPng(baseFields, {
          idatData: compressed.subarray(0, compressed.length - 1),
        });
      },
    },
    {
      name: "trailing garbage byte after zlib stream in IDAT",
      png: () => {
        const compressed = deflateSync(makeRawImage(baseFields));
        return buildPng(baseFields, {
          idatData: Buffer.concat([compressed, Buffer.from([0x00])]),
        });
      },
    },
    {
      name: "second concatenated zlib stream in IDAT",
      png: () => {
        const compressed = deflateSync(makeRawImage(baseFields));
        return buildPng(baseFields, {
          idatData: Buffer.concat([compressed, deflateSync(Buffer.alloc(0))]),
        });
      },
    },
    {
      name: "empty decompressed image data",
      png: () => buildPng(baseFields, { raw: Buffer.alloc(0) }),
    },
    {
      name: "decompressed image data one byte short",
      png: () => {
        const raw = makeRawImage(baseFields);
        return buildPng(baseFields, { raw: raw.subarray(0, raw.length - 1) });
      },
    },
    {
      name: "decompressed image data one byte long",
      png: () => {
        const raw = makeRawImage(baseFields);
        return buildPng(baseFields, {
          raw: Buffer.concat([raw, Buffer.from([0x00])]),
        });
      },
    },
    {
      name: "Adam7 interlaced image data length mismatch",
      png: () => {
        const fields: IhdrFields = {
          width: 5,
          height: 3,
          bitDepth: 8,
          colorType: 6,
          interlace: 1,
        };
        // Non-interlaced raw length differs from Adam7 length (more filter bytes).
        return buildPng(fields, {
          raw: makeRawImage({ ...fields, interlace: 0 }),
        });
      },
    },
    {
      name: "invalid scanline filter type 5 on non-interlaced image",
      png: () =>
        buildPng(baseFields, { filterForRow: (row) => (row === 2 ? 5 : 0) }),
    },
    {
      name: "invalid scanline filter type on a later Adam7 pass",
      png: () =>
        buildPng(
          { width: 8, height: 8, bitDepth: 8, colorType: 6, interlace: 1 },
          { filterForRow: (row) => (row === 10 ? 7 : 0) },
        ),
    },
    {
      name: "palette PNG missing PLTE chunk",
      png: () =>
        buildPng(
          { width: 4, height: 4, bitDepth: 8, colorType: 3 },
          { includePlte: false },
        ),
    },
    {
      name: "truecolour PNG with PLTE after IDAT",
      png: () => {
        const fields: IhdrFields = {
          width: 4,
          height: 4,
          bitDepth: 8,
          colorType: 2,
        };
        return Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("IHDR", makeIhdrData(fields)),
          makeChunk("IDAT", deflateSync(makeRawImage(fields))),
          makeChunk("PLTE", Buffer.from([0, 0, 0])),
          makeChunk("IEND"),
        ]);
      },
    },
    {
      name: "duplicate PLTE chunk",
      png: () => {
        const fields: IhdrFields = {
          width: 4,
          height: 4,
          bitDepth: 8,
          colorType: 3,
        };
        return Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("IHDR", makeIhdrData(fields)),
          makeChunk("PLTE", Buffer.from([0, 0, 0])),
          makeChunk("PLTE", Buffer.from([0, 0, 0])),
          makeChunk("IDAT", deflateSync(makeRawImage(fields))),
          makeChunk("IEND"),
        ]);
      },
    },
    {
      name: "zero-length PLTE chunk",
      png: () => {
        const fields: IhdrFields = {
          width: 4,
          height: 4,
          bitDepth: 8,
          colorType: 3,
        };
        return Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("IHDR", makeIhdrData(fields)),
          makeChunk("PLTE", Buffer.alloc(0)),
          makeChunk("IDAT", deflateSync(makeRawImage(fields))),
          makeChunk("IEND"),
        ]);
      },
    },
    {
      name: "PLTE length not divisible by 3",
      png: () => {
        const fields: IhdrFields = {
          width: 4,
          height: 4,
          bitDepth: 8,
          colorType: 3,
        };
        return Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("IHDR", makeIhdrData(fields)),
          makeChunk("PLTE", Buffer.from([0, 0, 0, 0])),
          makeChunk("IDAT", deflateSync(makeRawImage(fields))),
          makeChunk("IEND"),
        ]);
      },
    },
    {
      name: "PLTE exceeding 768 bytes on truecolour PNG",
      png: () => {
        const fields: IhdrFields = {
          width: 4,
          height: 4,
          bitDepth: 8,
          colorType: 2,
        };
        return Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("IHDR", makeIhdrData(fields)),
          makeChunk("PLTE", Buffer.alloc(771)),
          makeChunk("IDAT", deflateSync(makeRawImage(fields))),
          makeChunk("IEND"),
        ]);
      },
    },
    {
      name: "PLTE exceeding 2^bitDepth entries for 1-bit palette PNG",
      png: () => {
        const fields: IhdrFields = {
          width: 4,
          height: 4,
          bitDepth: 1,
          colorType: 3,
        };
        return Buffer.concat([
          PNG_SIGNATURE,
          makeChunk("IHDR", makeIhdrData(fields)),
          makeChunk("PLTE", Buffer.alloc(9)),
          makeChunk("IDAT", deflateSync(makeRawImage(fields))),
          makeChunk("IEND"),
        ]);
      },
    },
    {
      name: "PLTE present in greyscale PNG",
      png: () =>
        buildPng(
          { width: 4, height: 4, bitDepth: 8, colorType: 0 },
          { includePlte: true },
        ),
    },
    {
      name: "PLTE present in greyscale with alpha PNG",
      png: () =>
        buildPng(
          { width: 4, height: 4, bitDepth: 8, colorType: 4 },
          { includePlte: true },
        ),
    },
  ];

  for (const tc of invalidCases) {
    it(`rejects ${tc.name}`, () => {
      assert.throws(
        () => readPngSize(tc.png()),
        (err: unknown) => {
          if (!isPngFormatError(err)) {
            return false;
          }
          if (tc.reasonPattern !== undefined) {
            return tc.reasonPattern.test(err.reason);
          }
          return true;
        },
      );
    });
  }
});
