package mpo

import (
	"image"
	"image/draw"
	"slices"
)

// ConvertToStereo combines all images side by side in their original order.
func (m *MPO) ConvertToStereo() image.Image {
	return convertToStereo(m.Image)
}

// ConvertToStereoReverse combines all images side by side in reverse order.
func (m *MPO) ConvertToStereoReverse() image.Image {
	images := slices.Clone(m.Image)
	slices.Reverse(images)
	return convertToStereo(images)
}

func convertToStereo(images []image.Image) image.Image {
	mx := 0
	my := 0
	for _, i := range images {
		mx += i.Bounds().Max.X
		if i.Bounds().Max.Y > my {
			my = i.Bounds().Max.Y
		}
	}

	img := image.NewRGBA(image.Rect(0, 0, mx, my))

	dx := 0
	for _, i := range images {
		b := i.Bounds()
		b = b.Add(image.Point{dx, 0})

		draw.Draw(img, b, i, image.Point{0, 0}, draw.Src)

		dx += i.Bounds().Max.X
	}

	return img
}
