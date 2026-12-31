package mpo

import (
	"image"
	"image/draw"
	"iter"
	"slices"
)

// ConvertToStereo combines all images side by side in their original order.
func (m *MPO) ConvertToStereo() image.Image {
	return convertToStereo(slices.All(m.Image))
}

// ConvertToStereoReverse combines all images side by side in reverse order.
func (m *MPO) ConvertToStereoReverse() image.Image {
	return convertToStereo(slices.Backward(m.Image))
}

func convertToStereo(images iter.Seq2[int, image.Image]) image.Image {
	mx := 0
	my := 0
	for _, i := range images {
		b := i.Bounds()
		mx += b.Dx()
		my = max(my, b.Dy())
	}

	img := image.NewRGBA(image.Rect(0, 0, mx, my))

	dx := 0
	for _, i := range images {
		b := i.Bounds()
		dst := image.Rect(dx, 0, dx+b.Dx(), b.Dy())
		draw.Draw(img, dst, i, b.Min, draw.Src)
		dx += b.Dx()
	}

	return img
}
