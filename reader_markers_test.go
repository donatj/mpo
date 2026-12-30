package mpo_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"testing"

	"github.com/donatj/mpo"
)

func markerTestJPEG(t *testing.T, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, c)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtractAllSkipsJPEGMetadata(t *testing.T) {
	first := markerTestJPEG(t, color.RGBA{255, 0, 0, 255})
	second := markerTestJPEG(t, color.RGBA{0, 0, 255, 255})

	// A JPEG metadata payload can contain arbitrary bytes, including markers.
	metadata := []byte{0xff, 0xe1, 0, 10, 'x', 0xff, 0xd9, 0xff, 0xd8, 0xff, 0, 'y'}
	first = append(append(bytes.Clone(first[:2]), metadata...), first[2:]...)
	source := append(bytes.Clone(first), second...)

	for _, tc := range []struct {
		name string
		r    io.Reader
	}{
		{"reader at", bytes.NewReader(source)},
		{"reader only", struct{ io.Reader }{bytes.NewReader(source)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			frames, err := mpo.ExtractAll(tc.r)
			if err != nil {
				t.Fatal(err)
			}
			if len(frames) != 2 {
				t.Fatalf("got %d frames, want 2", len(frames))
			}
			for i, want := range [][]byte{first, second} {
				got, err := io.ReadAll(frames[i])
				if err != nil || !bytes.Equal(got, want) {
					t.Fatalf("frame %d differs from input: %v", i+1, err)
				}
			}
		})
	}

	decoded, err := mpo.DecodeAll(bytes.NewReader(source))
	if err != nil || len(decoded.Image) != 2 {
		t.Fatalf("decode frames: %v, %v", decoded, err)
	}
}

func TestExtractAllEntropyMarkers(t *testing.T) {
	// Two scan headers exercise multi-scan marker handling. The scan data
	// includes a stuffed 0xff, restart markers, and repeated marker fill bytes.
	frame := []byte{
		0xff, 0xd8,
		0xff, 0xda, 0, 2, 0x12, 0xff, 0, 0xd9, 0xff, 0xd0,
		0xff, 0xff, 0xd1, 0xff, 0xda, 0, 2, 0x34, 0xff, 0, 0xd8,
		0xff, 0xff, 0xd9,
	}
	frames, err := mpo.ExtractAll(bytes.NewReader(frame))
	if err != nil || len(frames) != 1 {
		t.Fatalf("extract frame: %v, %v", frames, err)
	}
	got, err := io.ReadAll(frames[0])
	if err != nil || !bytes.Equal(got, frame) {
		t.Fatalf("frame differs from input: %v", err)
	}
}

func TestExtractAllProgressiveJPEG(t *testing.T) {
	// An 8x8 progressive JPEG with multiple scans, generated with:
	// magick -size 8x8 gradient:red-blue -interlace Plane -quality 85 jpeg:progressive.jpg
	const encoded = `
/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAAUDBAQEAwUEBAQFBQUGBwwIBwcHBw8LCwkMEQ8SEhEP
ERETFhwXExQaFRERGCEYGh0dHx8fExciJCIeJBweHx7/2wBDAQUFBQcGBw4ICA4eFBEUHh4eHh4e
Hh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh4eHh7/wgARCAAIAAgDASIA
AhEBAxEB/8QAFQABAQAAAAAAAAAAAAAAAAAAAAb/xAAVAQEBAAAAAAAAAAAAAAAAAAAFBv/aAAwD
AQACEAMQAAABgxfo/wD/xAAVEAEBAAAAAAAAAAAAAAAAAAAAE//aAAgBAQABBQK7/8QAFxEAAwEA
AAAAAAAAAAAAAAAAAAQVUv/aAAgBAwEBPwG+7o//xAAXEQADAQAAAAAAAAAAAAAAAAAABBZS/9oA
CAECAQE/AZxDB//EABQQAQAAAAAAAAAAAAAAAAAAAAD/2gAIAQEABj8Cf//EABUQAQEAAAAAAAAA
AAAAAAAAAABx/9oACAEBAAE/Ibf/2gAMAwEAAgADAAAAEAP/xAAWEQADAAAAAAAAAAAAAAAAAAAA
8PH/2gAIAQMBAT8QfT//xAAXEQADAQAAAAAAAAAAAAAAAAAAEdHw/9oACAECAQE/ENlD/8QAFhAA
AwAAAAAAAAAAAAAAAAAAABHw/9oACAEBAAE/ELZ//9k=
`
	progressive, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	second := markerTestJPEG(t, color.RGBA{0, 255, 0, 255})
	source := append(bytes.Clone(progressive), second...)
	frames, err := mpo.ExtractAll(bytes.NewReader(source))
	if err != nil || len(frames) != 2 {
		t.Fatalf("extract frames: %v, %v", frames, err)
	}
	for i, want := range [][]byte{progressive, second} {
		got, err := io.ReadAll(frames[i])
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("frame %d differs from input: %v", i+1, err)
		}
	}
	decoded, err := mpo.DecodeAll(bytes.NewReader(source))
	if err != nil || len(decoded.Image) != 2 {
		t.Fatalf("decode frames: %v, %v", decoded, err)
	}
}

func TestExtractAllIncompleteJPEG(t *testing.T) {
	complete := markerTestJPEG(t, color.RGBA{255, 0, 0, 255})
	for _, tc := range []struct {
		name    string
		partial []byte
	}{
		{"missing end marker", complete[:len(complete)-2]},
		{"marker prefix", []byte{0xff, 0xd8, 0xff}},
		{"segment length", []byte{0xff, 0xd8, 0xff, 0xe1, 0}},
		{"segment payload", []byte{0xff, 0xd8, 0xff, 0xe1, 0, 8, 1, 2}},
		{"scan data", []byte{0xff, 0xd8, 0xff, 0xda, 0, 2, 1, 0xff, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := append(bytes.Clone(complete), tc.partial...)
			if _, err := mpo.ExtractAll(bytes.NewReader(source)); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("ExtractAll error = %v, want unexpected EOF", err)
			}
			if _, err := mpo.DecodeAll(bytes.NewReader(source)); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("DecodeAll error = %v, want unexpected EOF", err)
			}
		})
	}
}
