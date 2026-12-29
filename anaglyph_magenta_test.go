package mpo_test

import (
	"image"
	"image/color"
	"testing"

	"github.com/donatj/mpo"
)

func TestConvertToAnaglyph_Magenta(t *testing.T) {
	left := image.NewRGBA(image.Rect(0, 0, 1, 1))
	left.Set(0, 0, color.RGBA{255, 0, 60, 255})
	right := image.NewRGBA(image.Rect(0, 0, 1, 1))
	right.Set(0, 0, color.RGBA{40, 80, 120, 255})
	m := &mpo.MPO{Image: []image.Image{left, right}}

	tests := []struct {
		name    string
		convert func() (image.Image, error)
		want    color.RGBA
	}{
		{"green-magenta", func() (image.Image, error) { return m.ConvertToAnaglyph(mpo.GreenMagenta) }, color.RGBA{40, 83, 120, 255}},
		{"magenta-green", func() (image.Image, error) { return m.ConvertToAnaglyph(mpo.MagentaGreen) }, color.RGBA{255, 72, 60, 255}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			img, err := tc.convert()
			if err != nil {
				t.Fatal(err)
			}
			if got := color.RGBAModel.Convert(img.At(0, 0)); got != tc.want {
				t.Errorf("pixel = %v, want %v", got, tc.want)
			}
		})
	}
}
