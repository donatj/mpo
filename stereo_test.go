package mpo_test

import (
	"image"
	"image/color"
	"testing"

	"github.com/donatj/mpo"
)

func TestConvertToStereo(t *testing.T) {
	// Two 1×1 images: left=red, right=blue
	img1 := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img1.Set(0, 0, color.RGBA{255, 0, 0, 255})
	img2 := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img2.Set(0, 0, color.RGBA{0, 0, 255, 255})

	m := &mpo.MPO{Image: []image.Image{img1, img2}}
	stereo := m.ConvertToStereo()
	b := stereo.Bounds()
	if dx, dy := b.Dx(), b.Dy(); dx != 2 || dy != 1 {
		t.Fatalf("stereo bounds = %dx%d, want 2x1", dx, dy)
	}

	if c := stereo.At(0, 0); c != img1.At(0, 0) {
		t.Errorf("pixel 0,0 = %v, want %v", c, img1.At(0, 0))
	}
	if c := stereo.At(1, 0); c != img2.At(0, 0) {
		t.Errorf("pixel 1,0 = %v, want %v", c, img2.At(0, 0))
	}
}

func TestConvertToStereoReverse(t *testing.T) {
	colors := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}}
	images := make([]image.Image, len(colors))
	for i, c := range colors {
		img := image.NewRGBA(image.Rect(0, 0, i+1, 1))
		for x := 0; x <= i; x++ {
			img.Set(x, 0, c)
		}
		images[i] = img
	}

	m := &mpo.MPO{Image: images}
	stereo := m.ConvertToStereoReverse()
	if got, want := stereo.Bounds(), image.Rect(0, 0, 6, 1); got != want {
		t.Fatalf("bounds = %v, want %v", got, want)
	}
	for x, want := range []color.RGBA{colors[2], colors[2], colors[2], colors[1], colors[1], colors[0]} {
		if got := stereo.At(x, 0); got != want {
			t.Errorf("pixel %d,0 = %v, want %v", x, got, want)
		}
	}
	for i, want := range colors {
		if got := m.Image[i].At(0, 0); got != want {
			t.Errorf("source image %d = %v, want %v", i, got, want)
		}
	}
}

func TestConvertToStereoNonzeroBounds(t *testing.T) {
	red := color.RGBA{255, 0, 0, 255}
	green := color.RGBA{0, 255, 0, 255}
	blue := color.RGBA{0, 0, 255, 255}
	yellow := color.RGBA{255, 255, 0, 255}
	clear := color.RGBA{}

	left := image.NewRGBA(image.Rect(0, 0, 10, 10)).SubImage(image.Rect(5, 7, 7, 8)).(*image.RGBA)
	left.Set(5, 7, red)
	left.Set(6, 7, green)
	right := image.NewRGBA(image.Rect(-4, -3, -3, -1))
	right.Set(-4, -3, blue)
	right.Set(-4, -2, yellow)
	m := &mpo.MPO{Image: []image.Image{left, right}}

	tests := []struct {
		name    string
		convert func() image.Image
		want    [2][3]color.RGBA
	}{
		{"stereo", m.ConvertToStereo, [2][3]color.RGBA{{red, green, blue}, {clear, clear, yellow}}},
		{"stereo-reverse", m.ConvertToStereoReverse, [2][3]color.RGBA{{blue, red, green}, {yellow, clear, clear}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.convert()
			if bounds := got.Bounds(); bounds != image.Rect(0, 0, 3, 2) {
				t.Fatalf("bounds = %v, want (0,0)-(3,2)", bounds)
			}
			for y, row := range tc.want {
				for x, want := range row {
					if pixel := got.At(x, y); pixel != want {
						t.Errorf("pixel %d,%d = %v, want %v", x, y, pixel, want)
					}
				}
			}
		})
	}
}

func TestConvertToAnaglyph_UnsupportedCount(t *testing.T) {
	// Only one frame => error
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	m := &mpo.MPO{Image: []image.Image{img}}
	_, err := m.ConvertToAnaglyph(mpo.RedCyan)
	if err == nil {
		t.Fatal("expected error for single-image anaglyph, got nil")
	}
}

func TestConvertToAnaglyph_RedGreen(t *testing.T) {
	black := color.RGBA{0, 0, 0, 255}
	white := color.RGBA{255, 255, 255, 255}
	tests := []struct {
		name        string
		left, right color.RGBA
		redGreen    color.RGBA
		greenRed    color.RGBA
	}{
		{"black", black, black, black, black},
		{"left white", white, black, color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}},
		{"right white", black, white, color.RGBA{0, 255, 0, 255}, color.RGBA{255, 0, 0, 255}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			left := image.NewRGBA(image.Rect(0, 0, 1, 1))
			left.Set(0, 0, tc.left)
			right := image.NewRGBA(image.Rect(0, 0, 1, 1))
			right.Set(0, 0, tc.right)
			m := &mpo.MPO{Image: []image.Image{left, right}}

			for _, format := range []struct {
				name    string
				convert func() (image.Image, error)
				want    color.RGBA
			}{
				{"red-green", func() (image.Image, error) { return m.ConvertToAnaglyph(mpo.RedGreen) }, tc.redGreen},
				{"green-red", func() (image.Image, error) { return m.ConvertToAnaglyph(mpo.GreenRed) }, tc.greenRed},
			} {
				t.Run(format.name, func(t *testing.T) {
					got, err := format.convert()
					if err != nil {
						t.Fatal(err)
					}
					if pixel := color.RGBAModel.Convert(got.At(0, 0)); pixel != format.want {
						t.Errorf("pixel = %v, want %v", pixel, format.want)
					}
				})
			}
		})
	}
}

func TestConvertToAnaglyph_LuminanceCoefficients(t *testing.T) {
	tests := []struct {
		name  string
		left  color.RGBA
		coeff float32
	}{
		{
			name:  "red channel weight",
			left:  color.RGBA{255, 0, 0, 255},
			coeff: .299,
		},
		{
			name:  "blue channel weight",
			left:  color.RGBA{0, 0, 255, 255},
			coeff: .114,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			left := image.NewRGBA(image.Rect(0, 0, 1, 1))
			left.Set(0, 0, tc.left)

			right := image.NewRGBA(image.Rect(0, 0, 1, 1))
			right.Set(0, 0, color.RGBA{0, 0, 0, 255})

			m := &mpo.MPO{Image: []image.Image{left, right}}
			anaglyph, err := m.ConvertToAnaglyph(mpo.RedCyan)
			if err != nil {
				t.Fatalf("ConvertToAnaglyph failed: %v", err)
			}

			// Convert the 16-bit luminance value through RGBA's 8-bit storage path.
			rawLuminance := uint16(float32(65535) * tc.coeff)
			expectedR8 := uint16(uint8(rawLuminance >> 8))
			expectedR := expectedR8<<8 | expectedR8

			got := color.RGBA64Model.Convert(anaglyph.At(0, 0)).(color.RGBA64)
			if got.R != expectedR {
				t.Fatalf("left luminance red channel = %d, want %d", got.R, expectedR)
			}

			// Also validate the right-eye luminance path (rgs) via CyanRed.
			m = &mpo.MPO{Image: []image.Image{right, left}}
			anaglyph, err = m.ConvertToAnaglyph(mpo.CyanRed)
			if err != nil {
				t.Fatalf("ConvertToAnaglyph (CyanRed) failed: %v", err)
			}
			got = color.RGBA64Model.Convert(anaglyph.At(0, 0)).(color.RGBA64)
			if got.R != expectedR {
				t.Fatalf("right luminance red channel = %d, want %d", got.R, expectedR)
			}
		})
	}
}
