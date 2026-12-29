package mpo_test

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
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
		stdin  string
	}{
		{name: "default jpeg", file: "output.jpg", format: "jpeg"},
		{name: "explicit jpeg", args: []string{"-image-format", "jpg"}, file: "output.jpg", format: "jpeg"},
		{name: "default png filename", args: []string{"-image-format", "png"}, file: "output.png", format: "png"},
		{name: "empty filename", args: []string{"-image-format", "png", "-outfile", ""}, file: "output.png", format: "png"},
		{name: "explicit filename", args: []string{"-image-format", "png", "-outfile", "custom.jpg"}, file: "custom.jpg", format: "png"},
		{name: "png standard output", args: []string{"-image-format", "png", "-outfile", "-"}, format: "png"},
		{name: "piped input", file: "output.jpg", format: "jpeg", stdin: "pipe"},
		{name: "piped input and output", args: []string{"-image-format", "png", "-outfile", "-"}, format: "png", stdin: "pipe"},
		{name: "redirected input", args: []string{"-image-format", "png", "-outfile", "-"}, format: "png", stdin: "file"},
		{name: "redirected input with offset", args: []string{"-image-format", "png", "-outfile", "-"}, format: "png", stdin: "file-offset"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			workdir := t.TempDir()
			arg := inputPath
			if tc.stdin != "" {
				arg = "-"
			}
			args := append(append([]string{}, tc.args...), arg)
			cmd := exec.Command(binary, args...)
			cmd.Dir = workdir
			if tc.stdin == "pipe" {
				cmd.Stdin = bytes.NewReader(input.Bytes())
			} else if tc.stdin == "file" || tc.stdin == "file-offset" {
				f, err := os.Open(inputPath)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if tc.stdin == "file-offset" {
					if _, err := f.Seek(5, io.SeekStart); err != nil {
						t.Fatal(err)
					}
				}
				cmd.Stdin = f
			}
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
		if !bytes.Equal(encode(), encode("-quality", "90")) {
			t.Error("default JPEG quality differs from quality 90")
		}
		if bytes.Equal(encode("-quality", "25"), encode("-quality", "90")) {
			t.Error("JPEG output did not change with quality")
		}
		if !bytes.Equal(encode("-image-format", "png", "-quality", "25"), encode("-image-format", "png", "-quality", "90")) {
			t.Error("JPEG quality changed PNG output")
		}
	})

	for _, format := range []string{"jpg", "png"} {
		t.Run("overwrite "+format, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "output."+format)
			old := bytes.Repeat([]byte("old data"), 8192)
			if err := os.WriteFile(path, old, 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(binary, "-image-format", format, "-outfile", path, inputPath)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("mpo2img: %v\n%s", err, output)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			cmd = exec.Command(binary, "-image-format", format, "-outfile", "-", inputPath)
			want, err := cmd.Output()
			if err != nil {
				t.Fatalf("mpo2img to standard output: %v", err)
			}
			if len(want) >= len(old) {
				t.Fatal("test input is not larger than the new output")
			}
			if !bytes.Equal(got, want) {
				t.Errorf("overwritten file differs from fresh output: got %d bytes, want %d", len(got), len(want))
			}
		})
	}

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

}
