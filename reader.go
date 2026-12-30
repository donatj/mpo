// Copyright 2015-2025 Jesse G. Donat.
//
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE.md file.

// Package mpo provides simple read and write support for
// Multi‑Picture Object (MPO) files, a format that stores two or more JPEG
// frames in a single byte stream, and is used in some 3D cameras.
//
// The package is designed to be simple and easy to use, with a focus on
// extracting and writing the JPEG frames. It does not attempt to
// implement the full specification of the MPO format, but rather provides
// a basic set of functions to work with the most common use cases.
//
// The package offers:
//
//   - DecodeAll  – extract every JPEG frame present in an MPO.
//   - ExtractAll – extract the original JPEG data for every frame.
//   - EncodeAll  – write an MPO from a slice of image.Image.
//   - ConvertToStereo and ConvertToStereoReverse – merge all frames side by side.
//   - ConvertToAnaglyph – create red/cyan or similar anaglyphs.
//
// EncodeAll marks the first frame as representative. It assigns the undefined
// MP type to every frame because no relationship between images is specified.
// DecodeAll returns every JPEG it finds.
//
// # Nintendo 3DS Support
//
// DecodeAll optionally parses Nintendo 3DS-specific metadata from APP2/NINT
// segments when present. This metadata is stored in the MPO.Nintendo field
// and can be accessed using the HasNintendoMetadata() method. The raw bytes
// are preserved for custom parsing of Nintendo-specific stereoscopic parameters.
//
// Specification references:
//
//   - CIPA DC‑X007:2012 – Multi‑Picture Format (MPF)
//     https://www.cipa.jp/std/documents/e/DC-007-2012_E.pdf
//   - ISO/IEC 10918‑1 – JPEG Baseline coding and marker layout.
//   - JFIF 1.02 – APP0/JFIF segment details.
//   - Nintendo 3DS MPO Format – https://3dbrew.org/wiki/MPO
//
// Offsets in the MP Image List are measured relative to the TIFF endian
// marker inside the APP2/MPF segment, as required by DC‑X007 §5.2.3.3.
// The code relies only on the Go standard library and is safe for pure‑Go
// builds.
package mpo

import (
	"bufio"
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"os"
)

// ErrNoImages indicates that no images were found in the specified file.
var ErrNoImages = errors.New("no images found in mpo image")

// NintendoMetadata contains Nintendo 3DS-specific metadata from APP2/NINT segments.
// This is optional metadata that may be present in MPO files created by Nintendo 3DS cameras.
//
// Nintendo 3DS cameras embed proprietary stereoscopic metadata in APP2 segments with
// the "NINT" identifier. This metadata can include parallax settings, camera calibration
// data, and 3D effect parameters.
//
// Reference: https://3dbrew.org/wiki/MPO
type NintendoMetadata struct {
	// Raw contains the raw bytes of the NINT segment data (after the "NINT" identifier)
	Raw []byte
}

// HasNintendoMetadata returns true if the MPO contains Nintendo 3DS-specific metadata.
func (m *MPO) HasNintendoMetadata() bool {
	return m.Nintendo != nil && len(m.Nintendo.Raw) > 0
}

// MPO represents the likely multiple images stored in a MPO file.
type MPO struct {
	Image []image.Image
	// Nintendo contains optional Nintendo 3DS-specific metadata, if present in the file.
	Nintendo *NintendoMetadata
}

// JPEGFrame provides access to the original JPEG data of one frame.
type JPEGFrame interface {
	io.Reader
	io.ReaderAt
	io.Seeker
	Size() int64
}

const (
	mpojpgMKR  = 0xFF
	mpojpgSOI  = 0xD8 // Start of Image
	mpojpgEOI  = 0xD9 // End of Image
	mpojpgAPP2 = 0xE2 // APP2 marker
)

// sequentialFile hides ReaderAt for non-regular files. An *os.File implements
// ReaderAt even when it refers to a pipe or terminal, where ReadAt fails.
// Hiding it lets jpegSections read and buffer the input sequentially.
func sequentialFile(r io.Reader) io.Reader {
	f, ok := r.(*os.File)
	if !ok {
		return r
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		return struct{ io.Reader }{r}
	}
	return r
}

// jpegSections finds the JPEG frames in an MPO image.
func jpegSections(rr io.Reader, nintendo **NintendoMetadata) ([]*io.SectionReader, error) {
	rr = sequentialFile(rr)
	var rAt io.ReaderAt
	if ra, ok := rr.(io.ReaderAt); ok {
		rAt = ra
	} else {
		// fallback: buffer entire data (for readers that lack ReaderAt)
		buf, err := io.ReadAll(rr)
		if err != nil {
			return nil, err
		}
		rAt = bytes.NewReader(buf)
	}

	r := io.NewSectionReader(rAt, 0, 1<<63-1)

	input := bufio.NewReader(r)
	sections := make([]*io.SectionReader, 0)
	var offset, start int64
	inFrame := false

	readByte := func() (byte, error) {
		b, err := input.ReadByte()
		if err == nil {
			offset++
		}
		return b, err
	}

	for {
		b, err := readByte()
		if err == io.EOF {
			if inFrame {
				return nil, io.ErrUnexpectedEOF
			}
			return sections, nil
		}
		if err != nil {
			return nil, err
		}
		if b != mpojpgMKR {
			continue
		}

		// JPEG markers may contain repeated 0xff fill bytes.
		var marker byte
		for {
			marker, err = readByte()
			if err == io.EOF && inFrame {
				return nil, io.ErrUnexpectedEOF
			}
			if err == io.EOF {
				return sections, nil
			}
			if err != nil {
				return nil, err
			}
			if marker != mpojpgMKR {
				break
			}
		}

		if !inFrame {
			if marker == mpojpgSOI {
				start = offset - 2
				inFrame = true
			}
			continue
		}

		switch {
		case marker == 0x00, marker == 0x01, marker >= 0xd0 && marker <= 0xd7:
			// Stuffed 0xff bytes, TEM, and restart markers have no length.
			continue
		case marker == mpojpgSOI:
			return nil, jpeg.FormatError("unexpected start of image")
		case marker == mpojpgEOI:
			sections = append(sections, io.NewSectionReader(r, start, offset-start))
			inFrame = false
		default:
			// Skip marker payloads so metadata bytes cannot be mistaken for markers.
			var lengthBytes [2]byte
			n, err := io.ReadFull(input, lengthBytes[:])
			offset += int64(n)
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				return nil, io.ErrUnexpectedEOF
			}
			if err != nil {
				return nil, err
			}
			length := int64(lengthBytes[0])<<8 | int64(lengthBytes[1])
			if length < 2 {
				return nil, jpeg.FormatError("invalid marker length")
			}
			if marker == mpojpgAPP2 && nintendo != nil && *nintendo == nil {
				payload := make([]byte, length-2)
				n, err := io.ReadFull(input, payload)
				offset += int64(n)
				if err == io.EOF || err == io.ErrUnexpectedEOF {
					return nil, io.ErrUnexpectedEOF
				}
				if err != nil {
					return nil, err
				}
				if len(payload) >= 4 && string(payload[:4]) == "NINT" {
					*nintendo = &NintendoMetadata{Raw: payload[4:]}
				}
				continue
			}
			nSkipped, err := io.CopyN(io.Discard, input, length-2)
			offset += nSkipped
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				return nil, io.ErrUnexpectedEOF
			}
			if err != nil {
				return nil, err
			}
		}
	}
}

// ExtractAll returns a reader for the original JPEG data of each frame.
// ExtractAll buffers input that lacks io.ReaderAt and non-regular *os.File
// inputs. Other inputs must remain available and unchanged while the returned
// frames are in use.
func ExtractAll(r io.Reader) ([]JPEGFrame, error) {
	sections, err := jpegSections(r, nil)
	if err != nil {
		return nil, err
	}

	images := make([]JPEGFrame, 0, len(sections))
	for _, section := range sections {
		images = append(images, section)
	}
	return images, nil
}

// DecodeAll reads an MPO image from r and returns the sequential frames
func DecodeAll(rr io.Reader) (*MPO, error) {
	var nintendo *NintendoMetadata
	sections, err := jpegSections(rr, &nintendo)
	if err != nil {
		return nil, err
	}

	m := &MPO{
		Image:    make([]image.Image, 0),
		Nintendo: nintendo,
	}

	for _, s := range sections {
		img, err := jpeg.Decode(s)
		if err != nil {
			return nil, err
		}

		m.Image = append(m.Image, img)
	}

	return m, nil
}

// Decode reads a MPO image from r and returns it as an image.Image.
func Decode(r io.Reader) (image.Image, error) {
	all, err := DecodeAll(r)
	if err != nil {
		return nil, err
	}

	if len(all.Image) < 1 {
		return nil, ErrNoImages
	}

	return all.Image[0], nil
}

// DecodeConfig returns the color model and dimensions of an MPO image without
// decoding the entire image.
//
// TODO Optimize this - possibly just falling back to jpeg.DecodeConfig
func DecodeConfig(r io.Reader) (image.Config, error) {
	all, err := DecodeAll(r)
	if err != nil {
		return image.Config{}, err
	}

	if len(all.Image) < 1 {
		return image.Config{}, ErrNoImages
	}

	return image.Config{
		ColorModel: all.Image[0].ColorModel(),
		Width:      all.Image[0].Bounds().Max.X,
		Height:     all.Image[0].Bounds().Max.Y,
	}, nil
}

func init() {
	// \xff\xd8\xff clashes with jpeg but hopefully shouldn't cause issues
	image.RegisterFormat("mpo", "\xff\xd8\xff", Decode, DecodeConfig)
}
