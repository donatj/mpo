package mpo_test

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/donatj/mpo"
)

func TestImg2MPOStandardInput(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "img2mpo")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, "./cmd/img2mpo")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build img2mpo: %v\n%s", err, output)
	}

	var inputs [][]byte
	var paths []string
	for i, c := range []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}} {
		img := image.NewRGBA(image.Rect(0, 0, 16, 16))
		draw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, buf.Bytes())
		path := filepath.Join(dir, string(rune('a'+i))+".png")
		if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}

	for _, kind := range []string{"pipe", "file"} {
		t.Run("mixed inputs "+kind, func(t *testing.T) {
			cmd := exec.Command(binary, "-outfile", "-", paths[0], "-", paths[2])
			cmd.Dir = t.TempDir()
			if kind == "pipe" {
				cmd.Stdin = bytes.NewReader(inputs[1])
			} else {
				f, err := os.Open(paths[1])
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				cmd.Stdin = f
			}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			output, err := cmd.Output()
			if err != nil {
				t.Fatalf("img2mpo: %v\n%s", err, stderr.String())
			}
			m, err := mpo.DecodeAll(bytes.NewReader(output))
			if err != nil || len(m.Image) != 3 {
				t.Fatalf("decode output: %v, %v", m, err)
			}
			for i, img := range m.Image {
				r, g, b, _ := img.At(8, 8).RGBA()
				channels := []uint32{r, g, b}
				if channels[i] < 50000 || channels[(i+1)%3] > 10000 || channels[(i+2)%3] > 10000 {
					t.Errorf("image %d has unexpected color: %v", i+1, channels)
				}
			}
		})

		t.Run("repeated standard input "+kind, func(t *testing.T) {
			cmd := exec.Command(binary, "-outfile", "-", "-", "-")
			cmd.Dir = t.TempDir()
			if kind == "pipe" {
				cmd.Stdin = bytes.NewReader(inputs[1])
			} else {
				f, err := os.Open(paths[1])
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				cmd.Stdin = f
			}
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			output, err := cmd.Output()
			if err == nil || !bytes.Contains(stderr.Bytes(), []byte("Error decoding -")) || len(output) != 0 {
				t.Fatalf("expected exhausted input error, got %v: %s", err, stderr.String())
			}
		})
	}

	t.Run("redirected input starts at current position", func(t *testing.T) {
		path := filepath.Join(dir, "prefixed.png")
		prefix := []byte("prefix")
		data := append(bytes.Clone(prefix), inputs[1]...)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.Seek(int64(len(prefix)), io.SeekStart); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(binary, "-outfile", "-", "-")
		cmd.Dir = t.TempDir()
		cmd.Stdin = f
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		output, err := cmd.Output()
		if err != nil {
			t.Fatalf("img2mpo: %v\n%s", err, stderr.String())
		}
		m, err := mpo.DecodeAll(bytes.NewReader(output))
		if err != nil || len(m.Image) != 1 {
			t.Fatalf("decode output: %v, %v", m, err)
		}
	})

	t.Run("standard input with default output", func(t *testing.T) {
		workdir := t.TempDir()
		cmd := exec.Command(binary, "-")
		cmd.Dir = workdir
		cmd.Stdin = bytes.NewReader(inputs[0])
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("img2mpo: %v\n%s", err, output)
		}
		f, err := os.Open(filepath.Join(workdir, "output.mpo"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		m, err := mpo.DecodeAll(f)
		if err != nil || len(m.Image) != 1 {
			t.Fatalf("decode output: %v, %v", m, err)
		}
	})
}
