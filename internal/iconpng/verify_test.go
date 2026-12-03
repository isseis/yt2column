package iconpng

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"testing"
)

// onlyGround returns a size x size picture that is transparent everywhere
// except the one ground pixel, so a check other than the one a test targets
// has nothing to reject.
func onlyGround(size int, ground [3]uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	x, y := groundPixel(size)
	img.SetNRGBA(x, y, color.NRGBA{ground[0], ground[1], ground[2], 255})
	return img
}

// TestVerifyRenderingEachCheckAlone gives every rejection an input that no
// other check rejects, so removing the targeted check makes the row pass.
func TestVerifyRenderingEachCheckAlone(t *testing.T) {
	ground := groundFor("release")
	for _, size := range []int{16, 32, 48, 128} {
		if err := verifyRendering(encode(t, onlyGround(size, ground)), size, ground); err != nil {
			t.Fatalf("size %d: the baseline picture is rejected: %v", size, err)
		}
	}
	t.Run("wrong dimensions", func(t *testing.T) {
		// 17x17 with the corners and the ground pixel of a 16x16 picture right.
		img := image.NewNRGBA(image.Rect(0, 0, 17, 17))
		x, y := groundPixel(16)
		img.SetNRGBA(x, y, color.NRGBA{ground[0], ground[1], ground[2], 255})
		if err := verifyRendering(encode(t, img), 16, ground); !errors.Is(err, errCheck) {
			t.Errorf("err = %v, want errCheck", err)
		}
	})
	// A non-square picture with one side right: each side is checked alone.
	for name, wh := range map[string][2]int{"wrong width": {17, 16}, "wrong height": {16, 17}} {
		t.Run(name, func(t *testing.T) {
			img := image.NewNRGBA(image.Rect(0, 0, wh[0], wh[1]))
			x, y := groundPixel(16)
			img.SetNRGBA(x, y, color.NRGBA{ground[0], ground[1], ground[2], 255})
			if err := verifyRendering(encode(t, img), 16, ground); !errors.Is(err, errCheck) {
				t.Errorf("err = %v, want errCheck", err)
			}
		})
	}
	// The ground pixel has the right colour and is not opaque.
	for _, alpha := range []uint8{0, 254} {
		t.Run(fmt.Sprintf("ground alpha %d", alpha), func(t *testing.T) {
			img := onlyGround(16, ground)
			x, y := groundPixel(16)
			img.SetNRGBA(x, y, color.NRGBA{ground[0], ground[1], ground[2], alpha})
			if err := verifyRendering(encode(t, img), 16, ground); !errors.Is(err, errCheck) {
				t.Errorf("err = %v, want errCheck", err)
			}
		})
	}
	// One opaque pixel at the inner edge of each padding band of the 128x128
	// picture (away from the corners), so only that side's test rejects it.
	for name, p := range map[string][2]int{"top": {64, 15}, "bottom": {64, 112}, "left": {15, 64}, "right": {112, 64}} {
		t.Run("opaque padding "+name, func(t *testing.T) {
			img := onlyGround(128, ground)
			img.SetNRGBA(p[0], p[1], color.NRGBA{1, 2, 3, 255})
			if err := verifyRendering(encode(t, img), 128, ground); !errors.Is(err, errCheck) {
				t.Errorf("err = %v, want errCheck", err)
			}
		})
	}
	t.Run("no alpha channel", func(t *testing.T) {
		// A paletted picture has transparent corners and the right ground
		// pixel, but not an NRGBA pixel format.
		palette := color.Palette{color.NRGBA{}, color.NRGBA{ground[0], ground[1], ground[2], 255}}
		img := image.NewPaletted(image.Rect(0, 0, 16, 16), palette)
		x, y := groundPixel(16)
		img.SetColorIndex(x, y, 1)
		if err := verifyRendering(encode(t, img), 16, ground); !errors.Is(err, errCheck) {
			t.Errorf("err = %v, want errCheck", err)
		}
	})
	// At 128x128 a corner is also in the padding band, so only the smaller
	// sizes tell the corner check apart.
	for _, size := range []int{16, 32, 48} {
		last := size - 1
		for _, p := range [][2]int{{0, 0}, {last, 0}, {0, last}, {last, last}} {
			t.Run(fmt.Sprintf("opaque corner %d %v", size, p), func(t *testing.T) {
				img := onlyGround(size, ground)
				img.SetNRGBA(p[0], p[1], color.NRGBA{1, 2, 3, 255})
				if err := verifyRendering(encode(t, img), size, ground); !errors.Is(err, errCheck) {
					t.Errorf("err = %v, want errCheck", err)
				}
			})
		}
	}
}

// TestVerifyRenderingRejectsSixteenBit gives a 16-bit RGBA picture that is
// right in every other way: the 8-bit alpha checks cannot read it.
func TestVerifyRenderingRejectsSixteenBit(t *testing.T) {
	ground := groundFor("release")
	img := image.NewNRGBA64(image.Rect(0, 0, 16, 16))
	x, y := groundPixel(16)
	img.SetNRGBA64(x, y, color.NRGBA64{uint16(ground[0]) * 257, uint16(ground[1]) * 257, uint16(ground[2]) * 257, 0xffff})
	if err := verifyRendering(encode(t, img), 16, ground); !errors.Is(err, errCheck) {
		t.Errorf("err = %v, want errCheck", err)
	}
}

// TestVerifyRenderingRejectsBytesAfterZlib appends bytes to the last IDAT
// chunk after the zlib stream ends (with the length and CRC right): the file
// is well-formed to image/png, which stops reading at the end of the stream.
func TestVerifyRenderingRejectsBytesAfterZlib(t *testing.T) {
	ground := groundFor("release")
	good := encode(t, onlyGround(16, ground))
	if err := verifyRendering(good, 16, ground); err != nil {
		t.Fatalf("the baseline picture is rejected: %v", err)
	}
	const iend = 12
	head, tail := good[:len(good)-iend], good[len(good)-iend:]
	// The last chunk before IEND is the only IDAT of a small picture.
	pos := len(pngSignature)
	var start int
	for pos < len(head) {
		n := int(binary.BigEndian.Uint32(head[pos : pos+4]))
		if string(head[pos+4:pos+8]) == "IDAT" {
			start = pos
		}
		pos += 8 + n + 4
	}
	n := int(binary.BigEndian.Uint32(head[start : start+4]))
	payload := append(append([]byte{}, head[start+8:start+8+n]...), "TRAILING"...)
	chunk := make([]byte, 8+len(payload)+4)
	binary.BigEndian.PutUint32(chunk[:4], uint32(len(payload))) //nolint:gosec // a small test size
	copy(chunk[4:8], "IDAT")
	copy(chunk[8:], payload)
	binary.BigEndian.PutUint32(chunk[8+len(payload):], crc32.ChecksumIEEE(chunk[4:8+len(payload)]))
	bad := append(append(append([]byte{}, head[:start]...), chunk...), tail...)
	if err := verifyRendering(bad, 16, ground); !errors.Is(err, errCheck) {
		t.Errorf("err = %v, want errCheck", err)
	}
}

// withChunkBeforeIEND inserts an ancillary chunk of n zero bytes before the
// IEND chunk of a PNG, keeping it a well-formed file that ends at IEND.
func withChunkBeforeIEND(data []byte, n int) []byte {
	const iend = 12
	chunk := make([]byte, 8+n+4)
	binary.BigEndian.PutUint32(chunk[:4], uint32(n)) //nolint:gosec // n is a small test size
	copy(chunk[4:8], "tEXt")
	binary.BigEndian.PutUint32(chunk[8+n:], crc32.ChecksumIEEE(chunk[4:8+n]))
	out := append([]byte{}, data[:len(data)-iend]...)
	out = append(out, chunk...)
	return append(out, data[len(data)-iend:]...)
}

// TestRunRejectsOversizedScreenshot gives a file that ends exactly at IEND and
// is otherwise valid but larger than the raw picture: only the size limit
// rejects it.
func TestRunRejectsOversizedScreenshot(t *testing.T) {
	r := newRepo(t)
	f := &fakeRunner{render: func(_ int, l launch) ([]byte, error) {
		good := encode(t, goodPNG(l.size, groundFor(l.variant)))
		return withChunkBeforeIEND(good, l.size*l.size*rawBytesPerPixel+sizeMargin), nil
	}}
	if err := r.run(t.Context(), f, nil); !errors.Is(err, ErrRender) {
		t.Fatalf("err = %v, want ErrRender", err)
	}
	// The same file below the limit passes, so the rejection is the size's.
	ok := &fakeRunner{render: func(_ int, l launch) ([]byte, error) {
		return withChunkBeforeIEND(encode(t, goodPNG(l.size, groundFor(l.variant))), 16), nil
	}}
	if err := newRepo(t).run(t.Context(), ok, nil); err != nil {
		t.Fatalf("a small extra chunk is rejected: %v", err)
	}
}

// TestCheckZlibEndBoundsTheExpansion gives a stream that is well-formed and
// ends at its last byte but decompresses to far more than any icon.
func TestCheckZlibEndBoundsTheExpansion(t *testing.T) {
	compress := func(n int) []byte {
		var b bytes.Buffer
		w := zlib.NewWriter(&b)
		if _, err := w.Write(make([]byte, n)); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	if err := checkZlibEnd(compress(1024)); err != nil {
		t.Fatalf("a small stream is rejected: %v", err)
	}
	const maxRaw = paddedSize*(paddedSize*rawBytesPerPixel+1) + sizeMargin
	if err := checkZlibEnd(compress(maxRaw)); err != nil {
		t.Errorf("a stream at the limit is rejected: %v", err)
	}
	// One byte over: the stream still ends at its last byte, so only the
	// expansion limit rejects it.
	if err := checkZlibEnd(compress(maxRaw + 1)); !errors.Is(err, errCheck) {
		t.Errorf("err = %v, want errCheck for a stream one byte over the limit", err)
	}
	if err := checkZlibEnd(compress(8 << 20)); !errors.Is(err, errCheck) {
		t.Errorf("err = %v, want errCheck for a stream that expands to 8 MiB", err)
	}
}
