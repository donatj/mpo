package mpo_test

import (
	"archive/tar"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/donatj/mpo"
)

func extractionFixture(t *testing.T) []byte {
	t.Helper()
	var images []image.Image
	for _, c := range []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}} {
		img := image.NewRGBA(image.Rect(0, 0, 16, 16))
		draw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
		images = append(images, img)
	}
	var data bytes.Buffer
	if err := mpo.EncodeAll(&data, &mpo.MPO{Image: images}, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func checkExtractedImages(t *testing.T, source []byte, images [][]byte) {
	t.Helper()
	if len(images) != 3 {
		t.Fatalf("got %d images, want 3", len(images))
	}
	if !bytes.Equal(bytes.Join(images, nil), source) {
		t.Error("extracted JPEG data differs from the MPO frames")
	}
	for i, data := range images {
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("image %d: %v", i+1, err)
		}
		r, g, b, _ := img.At(8, 8).RGBA()
		channels := []uint32{r, g, b}
		if channels[i] < 50000 || channels[(i+1)%3] > 10000 || channels[(i+2)%3] > 10000 {
			t.Errorf("image %d has unexpected color: %v", i+1, channels)
		}
	}
}

func TestExtractAll(t *testing.T) {
	source := extractionFixture(t)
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
			var images [][]byte
			for i, frame := range frames {
				if _, err := frame.Seek(1, io.SeekStart); err != nil {
					t.Fatalf("frame %d seek: %v", i+1, err)
				}
				var marker [2]byte
				if _, err := frame.ReadAt(marker[:], 0); err != nil || marker != [2]byte{0xff, 0xd8} {
					t.Fatalf("frame %d read at: %x, %v", i+1, marker, err)
				}
				if pos, err := frame.Seek(0, io.SeekCurrent); err != nil || pos != 1 {
					t.Fatalf("frame %d position after ReadAt: %d, %v", i+1, pos, err)
				}
				if _, err := frame.Seek(0, io.SeekStart); err != nil {
					t.Fatalf("frame %d rewind: %v", i+1, err)
				}
				data, err := io.ReadAll(frame)
				if err != nil || int64(len(data)) != frame.Size() {
					t.Fatalf("frame %d read: %d bytes, size %d, %v", i+1, len(data), frame.Size(), err)
				}
				images = append(images, data)
			}
			checkExtractedImages(t, source, images)
		})
	}
}

func TestReadFromPipe(t *testing.T) {
	source := extractionFixture(t)
	for _, method := range []string{"extract", "decode"} {
		t.Run(method, func(t *testing.T) {
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			written := make(chan error, 1)
			go func() {
				_, err := writer.Write(source)
				closeErr := writer.Close()
				if err == nil {
					err = closeErr
				}
				written <- err
			}()

			if method == "extract" {
				frames, err := mpo.ExtractAll(reader)
				if err != nil {
					t.Fatal(err)
				}
				if err := reader.Close(); err != nil {
					t.Fatal(err)
				}
				var images [][]byte
				for _, frame := range frames {
					data, err := io.ReadAll(frame)
					if err != nil {
						t.Fatal(err)
					}
					images = append(images, data)
				}
				checkExtractedImages(t, source, images)
			} else {
				images, err := mpo.DecodeAll(reader)
				if err != nil || len(images.Image) != 3 {
					t.Fatalf("decode pipe: %v, %v", images, err)
				}
			}
			if err := <-written; err != nil {
				t.Fatalf("write pipe: %v", err)
			}
		})
	}
}

func TestMPOExtractCommand(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "mpoextract")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, "./cmd/mpoextract")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build mpoextract: %v\n%s", err, output)
	}

	source := extractionFixture(t)
	input := filepath.Join(dir, "input.mpo")
	if err := os.WriteFile(input, source, 0600); err != nil {
		t.Fatal(err)
	}
	var second bytes.Buffer
	secondImage := image.NewRGBA(image.Rect(0, 0, 8, 8))
	draw.Draw(secondImage, secondImage.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	if err := mpo.EncodeAll(&second, &mpo.MPO{Image: []image.Image{secondImage}}, nil); err != nil {
		t.Fatal(err)
	}
	secondInput := filepath.Join(dir, "second.mpo")
	if err := os.WriteFile(secondInput, second.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ format, mode string }{
		{"sequential-jpg", "files"}, {"sequential-jpg", "stdin first"}, {"sequential-jpg", "stdin last"},
		{"tar", "files"}, {"tar", "stdin first"}, {"tar", "stdin last"},
		{"tar-", "files"}, {"tar-", "stdin first"}, {"tar-", "stdin last"},
	} {
		format, mode := tc.format, tc.mode
		t.Run("multiple inputs "+format+" "+mode, func(t *testing.T) {
			workdir := t.TempDir()
			inputs := []string{input, secondInput}
			if mode == "stdin first" {
				inputs[0] = "-"
			} else if mode == "stdin last" {
				inputs[1] = "-"
			}
			cmd := exec.Command(binary, "-format", format, inputs[0], inputs[1])
			if mode == "stdin first" {
				cmd.Stdin = bytes.NewReader(source)
			} else if mode == "stdin last" {
				cmd.Stdin = bytes.NewReader(second.Bytes())
			}
			cmd.Dir = workdir
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			output, err := cmd.Output()
			if err != nil {
				t.Fatalf("mpoextract: %v\n%s", err, stderr.String())
			}

			var images [][]byte
			if format == "tar" || format == "tar-" {
				if format == "tar" {
					if len(output) != 0 {
						t.Fatalf("unexpected standard output: %d bytes", len(output))
					}
					output, err = os.ReadFile(filepath.Join(workdir, "output.tar"))
					if err != nil {
						t.Fatal(err)
					}
				} else {
					entries, err := os.ReadDir(workdir)
					if err != nil || len(entries) != 0 {
						t.Fatalf("unexpected output files: %v, %v", entries, err)
					}
				}
				archive := tar.NewReader(bytes.NewReader(output))
				for i := 1; i <= 4; i++ {
					header, err := archive.Next()
					if err != nil {
						t.Fatalf("read entry %d: %v", i, err)
					}
					if want := fmt.Sprintf("output.%d.jpg", i); header.Name != want {
						t.Errorf("entry name = %q, want %q", header.Name, want)
					}
					data, err := io.ReadAll(archive)
					if err != nil {
						t.Fatal(err)
					}
					images = append(images, data)
				}
				if _, err := archive.Next(); err != io.EOF {
					t.Fatalf("expected end of archive, got %v", err)
				}
			} else {
				if len(output) != 0 {
					t.Fatalf("unexpected standard output: %d bytes", len(output))
				}
				for i := 1; i <= 4; i++ {
					data, err := os.ReadFile(filepath.Join(workdir, fmt.Sprintf("output.%d.jpg", i)))
					if err != nil {
						t.Fatal(err)
					}
					images = append(images, data)
				}
			}
			want := append(bytes.Clone(source), second.Bytes()...)
			if got := bytes.Join(images, nil); !bytes.Equal(got, want) {
				t.Error("frames do not match the input files in order")
			}
		})
	}

	for _, kind := range []string{"pipe", "file"} {
		t.Run("repeated standard input "+kind, func(t *testing.T) {
			cmd := exec.Command(binary, "-format", "tar-", "-", "-")
			cmd.Dir = t.TempDir()
			if kind == "pipe" {
				cmd.Stdin = bytes.NewReader(source)
			} else {
				f, err := os.Open(input)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				cmd.Stdin = f
			}
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()
			count := 3
			if kind == "pipe" {
				if err == nil || !bytes.Contains(stderr.Bytes(), []byte("no images found in -")) {
					t.Fatalf("expected exhausted input error, got %v: %s", err, stderr.String())
				}
			} else {
				if err != nil {
					t.Fatalf("expected regular file to be read twice, got %v: %s", err, stderr.String())
				}
				count = 6
			}
			archive := tar.NewReader(bytes.NewReader(stdout.Bytes()))
			var images [][]byte
			for i := 0; i < count; i++ {
				header, err := archive.Next()
				if err != nil {
					t.Fatalf("read entry %d: %v", i+1, err)
				}
				if want := fmt.Sprintf("output.%d.jpg", i+1); header.Name != want {
					t.Errorf("entry name = %q, want %q", header.Name, want)
				}
				data, err := io.ReadAll(archive)
				if err != nil {
					t.Fatal(err)
				}
				images = append(images, data)
			}
			if _, err := archive.Next(); err != io.EOF {
				t.Fatalf("expected end of archive, got %v", err)
			}
			checkExtractedImages(t, source, images[:3])
			if kind == "file" {
				checkExtractedImages(t, source, images[3:])
			}
		})
	}

	t.Run("tar closes after a later input fails", func(t *testing.T) {
		workdir := t.TempDir()
		missing := filepath.Join(dir, "missing.mpo")
		cmd := exec.Command(binary, "-format", "tar", input, missing)
		cmd.Dir = workdir
		if output, err := cmd.CombinedOutput(); err == nil || !bytes.Contains(output, []byte("missing.mpo")) {
			t.Fatalf("expected input error, got %v: %s", err, output)
		}
		f, err := os.Open(filepath.Join(workdir, "output.tar"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		archive := tar.NewReader(f)
		for i := 0; i < 3; i++ {
			if _, err := archive.Next(); err != nil {
				t.Fatalf("read entry %d: %v", i+1, err)
			}
		}
		if _, err := archive.Next(); err != io.EOF {
			t.Fatalf("expected end of archive, got %v", err)
		}
		data, err := os.ReadFile(filepath.Join(workdir, "output.tar"))
		if err != nil || len(data) < 1024 || !bytes.Equal(data[len(data)-1024:], make([]byte, 1024)) {
			t.Fatalf("archive was not finalized: %v", err)
		}
	})

	t.Run("tar standard output keeps errors separate", func(t *testing.T) {
		workdir := t.TempDir()
		missing := filepath.Join(dir, "missing.mpo")
		cmd := exec.Command(binary, "-format", "tar-", input, missing)
		cmd.Dir = workdir
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err == nil || !bytes.Contains(stderr.Bytes(), []byte("missing.mpo")) {
			t.Fatalf("expected input error, got %v: %s", err, stderr.String())
		}
		archive := tar.NewReader(bytes.NewReader(stdout.Bytes()))
		var images [][]byte
		for i := 0; i < 3; i++ {
			if _, err := archive.Next(); err != nil {
				t.Fatalf("read entry %d: %v", i+1, err)
			}
			data, err := io.ReadAll(archive)
			if err != nil {
				t.Fatal(err)
			}
			images = append(images, data)
		}
		if _, err := archive.Next(); err != io.EOF {
			t.Fatalf("expected end of archive, got %v", err)
		}
		checkExtractedImages(t, source, images)
		entries, err := os.ReadDir(workdir)
		if err != nil || len(entries) != 0 {
			t.Fatalf("unexpected output files: %v, %v", entries, err)
		}
	})

	for _, tc := range []struct {
		name string
		args []string
	}{
		{"default format", nil},
		{"sequential-jpg format", []string{"-format", "sequential-jpg"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workdir := t.TempDir()
			args := append(append([]string{}, tc.args...), input)
			cmd := exec.Command(binary, args...)
			cmd.Dir = workdir
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("mpoextract: %v\n%s", err, output)
			}
			var images [][]byte
			for i := 1; i <= 3; i++ {
				data, err := os.ReadFile(filepath.Join(workdir, fmt.Sprintf("output.%d.jpg", i)))
				if err != nil {
					t.Fatal(err)
				}
				images = append(images, data)
			}
			checkExtractedImages(t, source, images)
		})
	}

	t.Run("tar contains all frames", func(t *testing.T) {
		workdir := t.TempDir()
		cmd := exec.Command(binary, "-format", "tar", input)
		cmd.Dir = workdir
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("mpoextract: %v\n%s", err, output)
		}
		f, err := os.Open(filepath.Join(workdir, "output.tar"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		archive := tar.NewReader(f)
		var images [][]byte
		for i := 1; i <= 3; i++ {
			header, err := archive.Next()
			if err != nil {
				t.Fatalf("read entry %d: %v", i, err)
			}
			if want := fmt.Sprintf("output.%d.jpg", i); header.Name != want {
				t.Errorf("entry name = %q, want %q", header.Name, want)
			}
			data, err := io.ReadAll(archive)
			if err != nil {
				t.Fatal(err)
			}
			images = append(images, data)
		}
		if _, err := archive.Next(); err != io.EOF {
			t.Fatalf("expected end of archive, got %v", err)
		}
		checkExtractedImages(t, source, images)
		entries, err := os.ReadDir(workdir)
		if err != nil || len(entries) != 1 || entries[0].Name() != "output.tar" {
			t.Fatalf("unexpected output files: %v, %v", entries, err)
		}
	})

	t.Run("does not overwrite", func(t *testing.T) {
		workdir := t.TempDir()
		path := filepath.Join(workdir, "output.1.jpg")
		if err := os.WriteFile(path, []byte("existing"), 0600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(binary, input)
		cmd.Dir = workdir
		if err := cmd.Run(); err == nil {
			t.Fatal("expected an error for an existing output file")
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != "existing" {
			t.Fatalf("existing output changed: %q, %v", got, err)
		}
	})

	t.Run("does not overwrite tar", func(t *testing.T) {
		workdir := t.TempDir()
		path := filepath.Join(workdir, "output.tar")
		if err := os.WriteFile(path, []byte("existing"), 0600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(binary, "-format", "tar", input)
		cmd.Dir = workdir
		if err := cmd.Run(); err == nil {
			t.Fatal("expected an error for an existing archive")
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != "existing" {
			t.Fatalf("existing archive changed: %q, %v", got, err)
		}
	})

	for _, format := range []string{"sequential-jpg", "tar", "tar-"} {
		t.Run("force "+format, func(t *testing.T) {
			workdir := t.TempDir()
			name := "output.tar"
			if format == "sequential-jpg" {
				name = "output.1.jpg"
			}
			path := filepath.Join(workdir, name)
			original := bytes.Repeat([]byte("existing"), 8192)
			if err := os.WriteFile(path, original, 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(binary, "-force", "-format", format, input)
			cmd.Dir = workdir
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			output, err := cmd.Output()
			if err != nil {
				t.Fatalf("mpoextract: %v\n%s", err, stderr.String())
			}

			var images [][]byte
			if format == "sequential-jpg" {
				for i := 1; i <= 3; i++ {
					data, err := os.ReadFile(filepath.Join(workdir, fmt.Sprintf("output.%d.jpg", i)))
					if err != nil {
						t.Fatal(err)
					}
					images = append(images, data)
				}
			} else {
				if format == "tar" {
					output, err = os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					if len(output) >= len(original) {
						t.Fatal("archive was not truncated")
					}
				} else {
					got, err := os.ReadFile(path)
					if err != nil || !bytes.Equal(got, original) {
						t.Fatalf("standard output changed existing archive: %v", err)
					}
				}
				archive := tar.NewReader(bytes.NewReader(output))
				for i := 1; i <= 3; i++ {
					header, err := archive.Next()
					if err != nil {
						t.Fatalf("read entry %d: %v", i, err)
					}
					if want := fmt.Sprintf("output.%d.jpg", i); header.Name != want {
						t.Errorf("entry name = %q, want %q", header.Name, want)
					}
					data, err := io.ReadAll(archive)
					if err != nil {
						t.Fatal(err)
					}
					images = append(images, data)
				}
				if _, err := archive.Next(); err != io.EOF {
					t.Fatalf("expected end of archive, got %v", err)
				}
			}
			checkExtractedImages(t, source, images)
		})
	}

	t.Run("unknown format", func(t *testing.T) {
		workdir := t.TempDir()
		cmd := exec.Command(binary, "-format", "zip", input)
		cmd.Dir = workdir
		output, err := cmd.CombinedOutput()
		if err == nil || !bytes.Contains(output, []byte("Unknown format: zip")) {
			t.Fatalf("expected format error, got %v: %s", err, output)
		}
		entries, err := os.ReadDir(workdir)
		if err != nil || len(entries) != 0 {
			t.Fatalf("unexpected output files: %v, %v", entries, err)
		}
	})

	t.Run("no images", func(t *testing.T) {
		workdir := t.TempDir()
		empty := filepath.Join(dir, "empty.mpo")
		if err := os.WriteFile(empty, nil, 0600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(binary, empty)
		cmd.Dir = workdir
		output, err := cmd.CombinedOutput()
		if err == nil || !bytes.Contains(output, []byte("no images found")) {
			t.Fatalf("expected no images error, got %v: %s", err, output)
		}
		entries, err := os.ReadDir(workdir)
		if err != nil || len(entries) != 0 {
			t.Fatalf("unexpected output files: %v, %v", entries, err)
		}
	})
}
