package main

import (
	"archive/tar"
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/donatj/mpo"
)

func TestFramesClosesInputs(t *testing.T) {
	dir := t.TempDir()
	var paths []string
	for _, name := range []string{"first.mpo", "second.mpo"} {
		path := filepath.Join(dir, name)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := jpeg.Encode(f, image.NewRGBA(image.Rect(0, 0, 1, 1)), nil); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	paths = append(paths, filepath.Join(dir, "missing.mpo"))

	var first, second mpo.JPEGFrame
	for frame, err := range frames(paths) {
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			if frame.name != "output.1.jpg" {
				t.Fatalf("first frame name = %q", frame.name)
			}
			first = frame.data
			var marker [2]byte
			if _, err := first.ReadAt(marker[:], 0); err != nil {
				t.Fatalf("reading current frame: %v", err)
			}
			continue
		}
		if _, err := first.Read(make([]byte, 1)); !errors.Is(err, os.ErrClosed) {
			t.Fatalf("first input should be closed, got %v", err)
		}
		if frame.name != "output.2.jpg" {
			t.Fatalf("second frame name = %q", frame.name)
		}
		second = frame.data
		break
	}
	if first == nil || second == nil {
		t.Fatal("expected frames from both input files")
	}
	if _, err := second.Read(make([]byte, 1)); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("second input should be closed after break, got %v", err)
	}
}

func TestWritersAcceptFrameIterator(t *testing.T) {
	for _, format := range []string{"sequential-jpg", "tar"} {
		t.Run(format, func(t *testing.T) {
			t.Chdir(t.TempDir())
			wantErr := errors.New("input error")
			images := func(yield func(outputFrame, error) bool) {
				if yield(outputFrame{name: "custom.jpg", data: bytes.NewReader([]byte("frame data"))}, nil) {
					yield(outputFrame{}, wantErr)
				}
			}
			var err error
			if format == "tar" {
				err = writeTar(images, false, false)
			} else {
				err = writeSequential(images, false)
			}
			if !errors.Is(err, wantErr) {
				t.Fatalf("expected input error, got %v", err)
			}

			var data []byte
			if format == "tar" {
				f, err := os.Open("output.tar")
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				archive := tar.NewReader(f)
				header, err := archive.Next()
				if err != nil || header.Name != "custom.jpg" {
					t.Fatalf("read archive entry: %v, %v", header, err)
				}
				data, err = io.ReadAll(archive)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				data, err = os.ReadFile("custom.jpg")
				if err != nil {
					t.Fatal(err)
				}
			}
			if string(data) != "frame data" {
				t.Fatalf("output = %q, want frame data", data)
			}
		})
	}
}
