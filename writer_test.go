// writer_test.go
package mpo_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"github.com/donatj/mpo"
)

func TestEncodeAll_NoImages(t *testing.T) {
	var buf bytes.Buffer
	err := mpo.EncodeAll(&buf, &mpo.MPO{Image: nil}, nil)
	if err == nil {
		t.Fatal("expected error when encoding zero images, got nil")
	}
}

func TestEncodeAllMPIndex(t *testing.T) {
	for _, count := range []int{1, 2, 3} {
		t.Run(fmt.Sprintf("%d images", count), func(t *testing.T) {
			images := make([]image.Image, count)
			for i := range images {
				images[i] = image.NewRGBA(image.Rect(0, 0, 10+i, 10))
			}
			var buf bytes.Buffer
			if err := mpo.EncodeAll(&buf, &mpo.MPO{Image: images}, nil); err != nil {
				t.Fatal(err)
			}
			data := buf.Bytes()
			marker := bytes.Index(data, []byte{'M', 'P', 'F', 0})
			if marker < 0 {
				t.Fatal("MPF segment not found")
			}
			tiff := data[marker+4:]
			if len(tiff) < 8 || string(tiff[:2]) != "II" {
				t.Fatal("invalid TIFF header")
			}
			ifd := int(binary.LittleEndian.Uint32(tiff[4:8]))
			if ifd > len(tiff)-2 {
				t.Fatal("invalid index offset")
			}
			fields := int(binary.LittleEndian.Uint16(tiff[ifd:]))
			var entries int
			for i := 0; i < fields; i++ {
				pos := ifd + 2 + i*12
				if pos > len(tiff)-12 {
					t.Fatal("invalid index field")
				}
				if binary.LittleEndian.Uint16(tiff[pos:]) == 0xb002 {
					entries = int(binary.LittleEndian.Uint32(tiff[pos+8:]))
				}
			}
			if entries == 0 || entries > len(tiff)-count*16 {
				t.Fatal("invalid MP entry list")
			}
			for i := range images {
				entry := tiff[entries+i*16:]
				attribute := binary.LittleEndian.Uint32(entry[:4])
				var wantAttribute uint32
				if i == 0 {
					wantAttribute = 0x20000000 // Representative image, undefined MP type.
				}
				if attribute != wantAttribute {
					t.Fatalf("image %d attribute = %#08x, want %#08x", i+1, attribute, wantAttribute)
				}
				size := int(binary.LittleEndian.Uint32(entry[4:8]))
				start := 0
				if i > 0 {
					start = marker + 4 + int(binary.LittleEndian.Uint32(entry[8:12]))
				}
				end := len(data)
				if i+1 < count {
					next := tiff[entries+(i+1)*16:]
					end = marker + 4 + int(binary.LittleEndian.Uint32(next[8:12]))
				}
				if size != end-start {
					t.Fatalf("image %d indexed size = %d, want %d", i+1, size, end-start)
				}
				if start < 0 || end > len(data) || start > end {
					t.Fatalf("image %d has invalid bounds %d:%d", i+1, start, end)
				}
				decoded, err := jpeg.Decode(bytes.NewReader(data[start:end]))
				if err != nil || decoded.Bounds().Dx() != 10+i {
					t.Fatalf("decode indexed image %d: %v", i+1, err)
				}
			}
		})
	}
}

func TestEncodeAll_RoundTrip(t *testing.T) {
	// Create two distinct 10×10 images
	img1 := image.NewRGBA(image.Rect(0, 0, 10, 10))
	img2 := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for x := range 10 {
		for y := range 10 {
			img1.Set(x, y, color.RGBA{255, 0, 0, 255})
			img2.Set(x, y, color.RGBA{0, 255, 0, 255})
		}
	}

	m := &mpo.MPO{Image: []image.Image{img1, img2}}
	var buf bytes.Buffer
	if err := mpo.EncodeAll(&buf, m, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("EncodeAll failed: %v", err)
	}

	// DecodeAll should return two frames
	decoded, err := mpo.DecodeAll(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("DecodeAll failed: %v", err)
	}
	if got := len(decoded.Image); got != 2 {
		t.Fatalf("expected 2 images, got %d", got)
	}

	// DecodeConfig should report correct dimensions
	cfg, err := mpo.DecodeConfig(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("DecodeConfig failed: %v", err)
	}
	if cfg.Width != 10 || cfg.Height != 10 {
		t.Fatalf("unexpected dimensions: got %dx%d, want 10x10", cfg.Width, cfg.Height)
	}
}
