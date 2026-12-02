package iconpng

import (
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
