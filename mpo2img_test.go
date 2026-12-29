package mpo_test

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/donatj/mpo"
)

func TestMPO2ImgImageFormat(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "mpo2img")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, "./cmd/mpo2img")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build mpo2img: %v\n%s", err, output)
	}

	var input bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	if err := mpo.EncodeAll(&input, &mpo.MPO{Image: []image.Image{img, img}}, nil); err != nil {
		t.Fatal(err)
	}
	inputPath := filepath.Join(dir, "input.mpo")
	if err := os.WriteFile(inputPath, input.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		args   []string
		file   string
		format string
	}{
		{name: "default jpeg", file: "output.jpg", format: "jpeg"},
		{name: "explicit jpeg", args: []string{"-image-format", "jpg"}, file: "output.jpg", format: "jpeg"},
		{name: "default png filename", args: []string{"-image-format", "png"}, file: "output.png", format: "png"},
		{name: "explicit filename", args: []string{"-image-format", "png", "-outfile", "custom.jpg"}, file: "custom.jpg", format: "png"},
		{name: "png standard output", args: []string{"-image-format", "png", "-outfile", "-"}, format: "png"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			workdir := t.TempDir()
			args := append(append([]string{}, tc.args...), inputPath)
			cmd := exec.Command(binary, args...)
			cmd.Dir = workdir
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			output, err := cmd.Output()
			if err != nil {
				t.Fatalf("mpo2img: %v\n%s", err, stderr.String())
			}
			if tc.file != "" {
				if len(output) != 0 {
					t.Fatalf("unexpected standard output: %d bytes", len(output))
				}
				output, err = os.ReadFile(filepath.Join(workdir, tc.file))
				if err != nil {
					t.Fatal(err)
				}
			} else {
				entries, err := os.ReadDir(workdir)
				if err != nil || len(entries) != 0 {
					t.Fatalf("unexpected output files: %v, %v", entries, err)
				}
			}
			decoded, format, err := image.Decode(bytes.NewReader(output))
			if err != nil {
				t.Fatalf("decode output: %v", err)
			}
			if format != tc.format || decoded.Bounds() != image.Rect(0, 0, 8, 4) {
				t.Errorf("output format and bounds = %s %v, want %s (0,0)-(8,4)", format, decoded.Bounds(), tc.format)
			}
		})
	}

	t.Run("jpeg quality", func(t *testing.T) {
		encode := func(args ...string) []byte {
			t.Helper()
			args = append(args, "-outfile", "-", inputPath)
			cmd := exec.Command(binary, args...)
			output, err := cmd.Output()
			if err != nil {
				t.Fatalf("mpo2img: %v", err)
			}
			return output
		}
		if !bytes.Equal(encode(), encode("-quality", "75")) {
			t.Error("default JPEG quality differs from quality 75")
		}
		if bytes.Equal(encode("-quality", "25"), encode("-quality", "90")) {
			t.Error("JPEG output did not change with quality")
		}
		if !bytes.Equal(encode("-image-format", "png", "-quality", "25"), encode("-image-format", "png", "-quality", "90")) {
			t.Error("JPEG quality changed PNG output")
		}
	})

	t.Run("unknown format", func(t *testing.T) {
		workdir := t.TempDir()
		cmd := exec.Command(binary, "-image-format", "gif", inputPath)
		cmd.Dir = workdir
		output, err := cmd.CombinedOutput()
		if err == nil || !bytes.Contains(output, []byte("Unknown image format: gif")) {
			t.Fatalf("expected format error, got %v: %s", err, output)
		}
		entries, err := os.ReadDir(workdir)
		if err != nil || len(entries) != 0 {
			t.Fatalf("unexpected output files: %v, %v", entries, err)
		}
	})

	t.Run("empty explicit filename", func(t *testing.T) {
		cmd := exec.Command(binary, "-image-format", "png", "-outfile", "", inputPath)
		cmd.Dir = t.TempDir()
		output, err := cmd.CombinedOutput()
		if err == nil || !bytes.Contains(output, []byte("Error creating output file:")) {
			t.Fatalf("expected output file error, got %v: %s", err, output)
		}
	})
}
