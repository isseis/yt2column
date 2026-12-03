package iconpng

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
)

// pngSignature opens every PNG file.
var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// errCheck is the base of every rendering check failure.
var errCheck = errors.New("rendering check failed")

// opaque is the alpha of a fully opaque pixel.
const opaque = 0xff

// groundTolerance is how far each 8-bit channel of the sampled ground pixel
// may be from the expected colour.
const groundTolerance = 3

// groundSample is the viewBox point (of 128x128) that only the outline's
// fill occupies at every size.
const (
	groundX = 76
	groundY = 28
	viewBox = 128
)

// verifyRendering checks Chrome's PNG against what the tool promises to
// write: a PNG chunk list that ends at IEND with nothing after it, the
// expected dimensions, a pixel format with alpha, transparent corners (and
// for 128x128 a transparent outer band), and an opaque sample of the right
// ground colour at the one point only the outline's fill covers.
func verifyRendering(data []byte, size int, ground [3]uint8) error {
	if err := checkChunks(data); err != nil {
		return err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%w: not a decodable PNG: %w", errCheck, err)
	}
	if cfg.Width != size || cfg.Height != size {
		return fmt.Errorf("%w: image is %dx%d, want %dx%d", errCheck, cfg.Width, cfg.Height, size, size)
	}
	// Only the 8-bit format Chrome writes: the checks below read 8-bit alpha.
	if cfg.ColorModel != color.NRGBAModel {
		return fmt.Errorf("%w: pixel format is not 8-bit RGBA with alpha", errCheck)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%w: not a decodable PNG: %w", errCheck, err)
	}
	if err := checkTransparent(img, size); err != nil {
		return err
	}
	return checkGround(img, size, ground)
}

// checkTransparent requires the four corner pixels, and for 128x128 the
// whole padding band, to be fully transparent.
func checkTransparent(img image.Image, size int) error {
	last := size - 1
	for _, p := range [][2]int{{0, 0}, {last, 0}, {0, last}, {last, last}} {
		if a := alphaAt(img, p[0], p[1]); a != 0 {
			return fmt.Errorf("%w: corner pixel (%d,%d) is not transparent (alpha %d)", errCheck, p[0], p[1], a)
		}
	}
	if size != paddedSize {
		return nil
	}
	drawn, offset := layout(size)
	for y := range size {
		for x := range size {
			inBand := x < offset || x >= offset+drawn || y < offset || y >= offset+drawn
			if inBand && alphaAt(img, x, y) != 0 {
				return fmt.Errorf("%w: padding pixel (%d,%d) is not transparent", errCheck, x, y)
			}
		}
	}
	return nil
}

// checkGround requires the one pixel that only the outline's fill covers to
// be opaque and within groundTolerance of the expected colour.
func checkGround(img image.Image, size int, ground [3]uint8) error {
	x, y := groundPixel(size)
	got := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA) //nolint:forcetypeassert // NRGBAModel.Convert returns color.NRGBA
	if got.A != opaque {
		return fmt.Errorf("%w: ground pixel (%d,%d) is not opaque (alpha %d)", errCheck, x, y, got.A)
	}
	for i, want := range ground {
		if diff(channel(got, i), want) > groundTolerance {
			return fmt.Errorf("%w: ground pixel (%d,%d) is #%02X%02X%02X, want #%02X%02X%02X",
				errCheck, x, y, got.R, got.G, got.B, ground[0], ground[1], ground[2])
		}
	}
	return nil
}

// groundPixel maps the viewBox point to the pixel of a picture of the given
// size. The 128x128 icon draws the SVG at 96x96 inside its padding.
func groundPixel(size int) (int, int) {
	drawn, offset := layout(size)
	return offset + groundX*drawn/viewBox, offset + groundY*drawn/viewBox
}

func alphaAt(img image.Image, x, y int) uint8 {
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA).A //nolint:forcetypeassert // NRGBAModel.Convert returns color.NRGBA
}

func channel(c color.NRGBA, i int) uint8 {
	return [3]uint8{c.R, c.G, c.B}[i]
}

func diff(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}

// checkChunks walks the PNG chunk list. image/png stops reading at IEND, so
// bytes after it would pass the decoder; the later dist check rejects them,
// so the tool must not write such a file.
func checkChunks(data []byte) error {
	if !bytes.HasPrefix(data, pngSignature) {
		return fmt.Errorf("%w: missing PNG signature", errCheck)
	}
	rest := data[len(pngSignature):]
	var idat []byte
	for {
		const header, crc = 8, 4
		if len(rest) < header {
			return fmt.Errorf("%w: truncated chunk header", errCheck)
		}
		length := int64(binary.BigEndian.Uint32(rest[:4]))
		kind := string(rest[4:8])
		if int64(len(rest)) < header+length+crc {
			return fmt.Errorf("%w: chunk %q runs past the end of the file", errCheck, kind)
		}
		if kind == "IDAT" {
			idat = append(idat, rest[header:header+length]...)
		}
		rest = rest[header+length+crc:]
		if kind == "IEND" {
			if len(rest) != 0 {
				return fmt.Errorf("%w: %d bytes after IEND", errCheck, len(rest))
			}
			return checkZlibEnd(idat)
		}
	}
}

// checkZlibEnd requires the zlib stream of the joined IDAT data to end at
// the last byte: image/png stops at the end of the stream and ignores what
// follows it inside the IDAT chunks, which the later dist check rejects.
func checkZlibEnd(idat []byte) error {
	r := bytes.NewReader(idat)
	z, err := zlib.NewReader(r)
	if err != nil {
		return fmt.Errorf("%w: image data is not a zlib stream: %w", errCheck, err)
	}
	// No picture of the sizes the tool writes decompresses to more than this
	// (filter bytes and raw pixels of the largest, plus a margin).
	const maxRaw = paddedSize*(paddedSize*rawBytesPerPixel+1) + sizeMargin
	n, err := io.Copy(io.Discard, io.LimitReader(z, maxRaw+1))
	if err != nil {
		return fmt.Errorf("%w: image data does not decompress: %w", errCheck, err)
	}
	if n > maxRaw {
		return fmt.Errorf("%w: image data decompresses to more than %d bytes", errCheck, maxRaw)
	}
	if r.Len() != 0 {
		return fmt.Errorf("%w: %d bytes after the zlib stream in the image data", errCheck, r.Len())
	}
	return nil
}
