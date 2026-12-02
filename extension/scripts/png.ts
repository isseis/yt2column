import { crc32, inflateSync } from "node:zlib";

/** PNG 8-byte file signature (ISO/IEC 15948 section 5.2). */
const PNG_SIGNATURE = new Uint8Array([
  0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
]);

/** Maximum 31-bit unsigned integer permitted by PNG for lengths and dimensions. */
const MAX_PNG_UINT31 = 0x7fffffff;

/** Adam7 interlace pass parameters: [x0, dx, y0, dy] (ISO/IEC 15948 section 8.2). */
const ADAM7_PASSES: readonly (readonly [number, number, number, number])[] = [
  [0, 8, 0, 8],
  [4, 8, 0, 8],
  [0, 4, 4, 8],
  [2, 4, 0, 4],
  [0, 2, 2, 4],
  [1, 2, 0, 2],
  [0, 1, 1, 2],
];

/** A PNG's dimensions, read after the whole file passed the checks. */
export interface PngSize {
  readonly width: number;
  readonly height: number;
}

/** Why a file is not a PNG this check accepts; reason is for the message. */
export class PngFormatError extends Error {
  readonly reason: string;

  constructor(reason: string) {
    super(reason);
    this.name = "PngFormatError";
    this.reason = reason;
  }
}

/** Returns samples per pixel for a valid (colorType, bitDepth) pair, or throws PngFormatError. */
function samplesPerPixel(colorType: number, bitDepth: number): number {
  switch (colorType) {
    case 0:
      if (
        bitDepth === 1 ||
        bitDepth === 2 ||
        bitDepth === 4 ||
        bitDepth === 8 ||
        bitDepth === 16
      ) {
        return 1;
      }
      break;
    case 2:
      if (bitDepth === 8 || bitDepth === 16) {
        return 3;
      }
      break;
    case 3:
      if (
        bitDepth === 1 ||
        bitDepth === 2 ||
        bitDepth === 4 ||
        bitDepth === 8
      ) {
        return 1;
      }
      break;
    case 4:
      if (bitDepth === 8 || bitDepth === 16) {
        return 2;
      }
      break;
    case 6:
      if (bitDepth === 8 || bitDepth === 16) {
        return 4;
      }
      break;
    default:
      throw new PngFormatError(`invalid colour type ${String(colorType)}`);
  }
  throw new PngFormatError(
    `invalid bit depth ${String(bitDepth)} for colour type ${String(colorType)}`,
  );
}

/** Reads a 4-byte ASCII-letter chunk type, rejecting any non-letter byte. */
function readChunkType(bytes: Uint8Array, offset: number): string {
  let type = "";
  for (let i = 0; i < 4; i++) {
    const code = bytes[offset + i];
    if (
      code === undefined ||
      !((code >= 0x41 && code <= 0x5a) || (code >= 0x61 && code <= 0x7a))
    ) {
      throw new PngFormatError("invalid chunk type");
    }
    type += String.fromCharCode(code);
  }
  return type;
}

interface PassLayout {
  readonly rows: number;
  readonly rowBytes: bigint;
}

/**
 * Computes the non-empty scanline pass layouts for a PNG header.
 * Contract: each returned pass has rows >= 1 and exact byte stride
 * 1 + ceil(passWidth * bitsPerPixel / 8) computed without floating-point loss.
 */
function buildPassLayouts(
  width: number,
  height: number,
  bitsPerPixel: number,
  interlace: number,
): { readonly passes: readonly PassLayout[]; readonly totalBytes: bigint } {
  const bpp = BigInt(bitsPerPixel);
  const passes: PassLayout[] = [];
  let totalBytes = 0n;

  const addPass = (passWidth: number, passHeight: number): void => {
    if (passWidth <= 0 || passHeight <= 0) {
      return;
    }
    const rowBytes = 1n + (BigInt(passWidth) * bpp + 7n) / 8n;
    passes.push({ rows: passHeight, rowBytes });
    totalBytes += rowBytes * BigInt(passHeight);
  };

  switch (interlace) {
    case 0:
      addPass(width, height);
      break;
    case 1:
      for (const [x0, dx, y0, dy] of ADAM7_PASSES) {
        const passWidth =
          width > x0 ? Math.floor((width - x0 + dx - 1) / dx) : 0;
        const passHeight =
          height > y0 ? Math.floor((height - y0 + dy - 1) / dy) : 0;
        addPass(passWidth, passHeight);
      }
      break;
    default:
      throw new PngFormatError(`invalid interlace method ${String(interlace)}`);
  }

  return { passes, totalBytes };
}

/** Concatenates one or more IDAT payload slices into a single Uint8Array. */
function concatChunks(chunks: readonly Uint8Array[]): Uint8Array {
  if (chunks.length === 1 && chunks[0] !== undefined) {
    return chunks[0];
  }
  let total = 0;
  for (const chunk of chunks) {
    total += chunk.length;
  }
  const combined = new Uint8Array(total);
  let offset = 0;
  for (const chunk of chunks) {
    combined.set(chunk, offset);
    offset += chunk.length;
  }
  return combined;
}

interface InflateInfoResult {
  readonly buffer: unknown;
  readonly engine: unknown;
}

/**
 * Decompresses a zlib stream and returns the output together with the exact
 * input byte count consumed. @types/node omits the { info: true } return
 * overload on inflateSync, so the returned shape is validated at run time.
 */
function inflateWithInfo(data: Uint8Array): {
  readonly buffer: Uint8Array;
  readonly bytesConsumed: number;
} {
  let raw: unknown;
  try {
    raw = inflateSync(data, { info: true });
  } catch (err) {
    const detail = err instanceof Error ? err.message : String(err);
    throw new PngFormatError(`invalid IDAT zlib stream: ${detail}`);
  }
  if (
    typeof raw !== "object" ||
    raw === null ||
    !("buffer" in raw) ||
    !("engine" in raw)
  ) {
    throw new Error(
      "inflateSync({ info: true }) did not return { buffer, engine }",
    );
  }
  const { buffer, engine } = raw as InflateInfoResult;
  if (
    !(buffer instanceof Uint8Array) ||
    typeof engine !== "object" ||
    engine === null ||
    !("bytesWritten" in engine) ||
    typeof engine.bytesWritten !== "number"
  ) {
    throw new Error(
      "inflateSync({ info: true }) returned unexpected field types",
    );
  }
  return { buffer, bytesConsumed: engine.bytesWritten };
}

/**
 * Checks bytes as a whole PNG and returns its size; throws PngFormatError otherwise.
 * Contract: rejects any signature, chunk length/CRC, header, palette, zlib
 * framing (including trailing bytes), scanline length, or filter-type violation.
 */
export function readPngSize(bytes: Uint8Array): PngSize {
  if (bytes.length < PNG_SIGNATURE.length) {
    throw new PngFormatError("missing PNG signature");
  }
  for (let i = 0; i < PNG_SIGNATURE.length; i++) {
    if (bytes[i] !== PNG_SIGNATURE[i]) {
      throw new PngFormatError("missing PNG signature");
    }
  }

  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  let offset = PNG_SIGNATURE.length;
  let chunkIndex = 0;

  let width = 0;
  let height = 0;
  let bitDepth = 0;
  let colorType = 0;
  let interlace = 0;
  let bitsPerPixel = 0;

  let seenPlte = false;
  let seenIdat = false;
  let idatEnded = false;
  let seenIend = false;
  const idatChunks: Uint8Array[] = [];

  while (offset < bytes.length) {
    if (offset + 12 > bytes.length) {
      throw new PngFormatError("truncated chunk header");
    }
    const length = view.getUint32(offset, false);
    if (length > MAX_PNG_UINT31) {
      throw new PngFormatError(`chunk length ${String(length)} exceeds limit`);
    }
    if (length > bytes.length - offset - 12) {
      throw new PngFormatError("chunk runs past end of file");
    }
    const type = readChunkType(bytes, offset + 4);
    const dataStart = offset + 8;
    const dataEnd = dataStart + length;
    const expectedCrc = view.getUint32(dataEnd, false);
    const actualCrc = crc32(bytes.subarray(offset + 4, dataEnd));
    if (actualCrc !== expectedCrc) {
      throw new PngFormatError(`CRC mismatch in ${type} chunk`);
    }

    if (chunkIndex === 0) {
      if (type !== "IHDR" || length !== 13) {
        throw new PngFormatError("first chunk must be a 13-byte IHDR");
      }
      width = view.getUint32(dataStart, false);
      height = view.getUint32(dataStart + 4, false);
      if (
        width < 1 ||
        height < 1 ||
        width > MAX_PNG_UINT31 ||
        height > MAX_PNG_UINT31
      ) {
        throw new PngFormatError(
          `invalid dimensions ${String(width)}x${String(height)}`,
        );
      }
      const rawBitDepth = bytes[dataStart + 8];
      const rawColorType = bytes[dataStart + 9];
      const compression = bytes[dataStart + 10];
      const filterMethod = bytes[dataStart + 11];
      const rawInterlace = bytes[dataStart + 12];
      if (
        rawBitDepth === undefined ||
        rawColorType === undefined ||
        compression === undefined ||
        filterMethod === undefined ||
        rawInterlace === undefined
      ) {
        throw new PngFormatError("truncated IHDR chunk");
      }
      bitDepth = rawBitDepth;
      colorType = rawColorType;
      interlace = rawInterlace;
      const samples = samplesPerPixel(colorType, bitDepth);
      bitsPerPixel = samples * bitDepth;
      if (compression !== 0) {
        throw new PngFormatError(
          `invalid compression method ${String(compression)}`,
        );
      }
      if (filterMethod !== 0) {
        throw new PngFormatError(
          `invalid filter method ${String(filterMethod)}`,
        );
      }
      if (interlace !== 0 && interlace !== 1) {
        throw new PngFormatError(
          `invalid interlace method ${String(interlace)}`,
        );
      }
    } else if (type === "IHDR") {
      throw new PngFormatError("duplicate IHDR chunk");
    } else if (type === "PLTE") {
      if (seenPlte) {
        throw new PngFormatError("duplicate PLTE chunk");
      }
      if (seenIdat) {
        throw new PngFormatError("PLTE chunk after IDAT");
      }
      if (colorType === 0 || colorType === 4) {
        throw new PngFormatError(
          `PLTE chunk is not allowed for colour type ${String(colorType)}`,
        );
      }
      const maxPlteBytes = colorType === 3 ? 3 * (1 << bitDepth) : 768;
      if (length < 3 || length > maxPlteBytes || length % 3 !== 0) {
        throw new PngFormatError(`invalid PLTE length ${String(length)}`);
      }
      seenPlte = true;
    } else if (type === "IDAT") {
      if (idatEnded) {
        throw new PngFormatError("IDAT chunks must be consecutive");
      }
      if (colorType === 3 && !seenPlte) {
        throw new PngFormatError("palette PNG is missing PLTE before IDAT");
      }
      seenIdat = true;
      idatChunks.push(bytes.subarray(dataStart, dataEnd));
    } else if (type === "IEND") {
      if (length !== 0) {
        throw new PngFormatError(
          `IEND chunk has non-zero length ${String(length)}`,
        );
      }
      offset = dataEnd + 4;
      if (offset !== bytes.length) {
        throw new PngFormatError(
          `${String(bytes.length - offset)} trailing bytes after IEND`,
        );
      }
      seenIend = true;
      break;
    } else if (seenIdat) {
      idatEnded = true;
    }

    offset = dataEnd + 4;
    chunkIndex += 1;
  }

  if (!seenIend) {
    throw new PngFormatError("missing IEND chunk");
  }
  if (idatChunks.length === 0) {
    throw new PngFormatError("missing IDAT chunk");
  }

  const idatBytes = concatChunks(idatChunks);
  const { buffer: inflated, bytesConsumed } = inflateWithInfo(idatBytes);
  if (bytesConsumed !== idatBytes.length) {
    throw new PngFormatError(
      `${String(idatBytes.length - bytesConsumed)} trailing bytes after zlib stream`,
    );
  }

  const { passes, totalBytes } = buildPassLayouts(
    width,
    height,
    bitsPerPixel,
    interlace,
  );
  if (BigInt(inflated.length) !== totalBytes) {
    throw new PngFormatError(
      `decompressed image data is ${String(inflated.length)} bytes, want ${totalBytes.toString()}`,
    );
  }

  let pos = 0;
  for (const pass of passes) {
    const stride = Number(pass.rowBytes);
    for (let row = 0; row < pass.rows; row++) {
      const filterType = inflated[pos];
      if (filterType === undefined || filterType > 4) {
        throw new PngFormatError(
          `invalid scanline filter type ${String(filterType)}`,
        );
      }
      pos += stride;
    }
  }

  return { width, height };
}
