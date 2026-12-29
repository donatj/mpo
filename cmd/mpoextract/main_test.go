package main

import (
	"errors"
	"image"
	"image/jpeg"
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
			first = frame
			var marker [2]byte
			if _, err := first.ReadAt(marker[:], 0); err != nil {
				t.Fatalf("reading current frame: %v", err)
			}
			continue
		}
		if _, err := first.Read(make([]byte, 1)); !errors.Is(err, os.ErrClosed) {
			t.Fatalf("first input should be closed, got %v", err)
		}
		second = frame
		break
	}
	if first == nil || second == nil {
		t.Fatal("expected frames from both input files")
	}
	if _, err := second.Read(make([]byte, 1)); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("second input should be closed after break, got %v", err)
	}
}
