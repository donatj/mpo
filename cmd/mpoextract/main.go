package main

import (
	"archive/tar"
	"flag"
	"fmt"
	"io"
	"iter"
	"os"

	"github.com/donatj/mpo"
)

func main() {
	format := flag.String("format", "sequential-jpg", "Output format [sequential-jpg|tar|tar-] (tar- writes to standard output)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options] <mpofile> [<mpofile> ...]\n\n", os.Args[0])
		fmt.Fprintln(os.Stderr, "Extract JPEG images from one or more MPO files.")
		fmt.Fprintln(os.Stderr, "Use - to read from standard input.")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "Error: At least one MPO file is required.")
		flag.Usage()
		os.Exit(2)
	}
	if *format != "sequential-jpg" && *format != "tar" && *format != "tar-" {
		fmt.Fprintf(os.Stderr, "Error: Unknown format: %s\n", *format)
		os.Exit(1)
	}

	inputFrames := frames(flag.Args())
	var err error
	switch *format {
	case "sequential-jpg":
		err = writeSequential(inputFrames)
	case "tar":
		err = writeTar(inputFrames, false)
	case "tar-":
		err = writeTar(inputFrames, true)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

type outputFrame struct {
	name string
	data mpo.JPEGFrame
}

// frames keeps each input open while yielding its frames.
func frames(paths []string) iter.Seq2[outputFrame, error] {
	return func(yield func(outputFrame, error) bool) {
		index := 0
		for _, path := range paths {
			if !yieldFile(path, func(image mpo.JPEGFrame, err error) bool {
				if err != nil {
					return yield(outputFrame{}, err)
				}
				index++
				return yield(outputFrame{name: fmt.Sprintf("output.%d.jpg", index), data: image}, nil)
			}) {
				return
			}
		}
	}
}

func yieldFile(path string, yield func(mpo.JPEGFrame, error) bool) bool {
	var input io.Reader
	if path == "-" {
		// os.Stdin implements io.ReaderAt, but ReadAt fails on pipes and
		// ignores the current position of redirected files. Hide ReaderAt so
		// ExtractAll reads standard input sequentially.
		input = struct{ io.Reader }{os.Stdin}
	} else {
		f, err := os.Open(path)
		if err != nil {
			yield(nil, fmt.Errorf("opening %s: %w", path, err))
			return false
		}
		defer f.Close()
		input = f
	}

	images, err := mpo.ExtractAll(input)
	if err != nil {
		yield(nil, fmt.Errorf("reading %s: %w", path, err))
		return false
	}
	if len(images) == 0 {
		yield(nil, fmt.Errorf("no images found in %s", path))
		return false
	}
	for _, image := range images {
		if !yield(image, nil) {
			return false
		}
	}
	return true
}

func copyFrame(w io.Writer, image mpo.JPEGFrame) error {
	written, err := io.Copy(w, image)
	if err == nil && written != image.Size() {
		return io.ErrUnexpectedEOF
	}
	return err
}

func writeSequential(images iter.Seq2[outputFrame, error]) error {
	for image, err := range images {
		if err != nil {
			return err
		}
		name := image.name
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
		if err != nil {
			return fmt.Errorf("creating %s: %w", name, err)
		}
		err = copyFrame(f, image.data)
		closeErr := f.Close()
		if err != nil {
			return fmt.Errorf("extracting %s: %w", name, err)
		}
		if closeErr != nil {
			return fmt.Errorf("closing %s: %w", name, closeErr)
		}
	}
	return nil
}

func writeTar(images iter.Seq2[outputFrame, error], stdout bool) error {
	name := "output.tar"
	if stdout {
		name = "standard output"
	}
	var f *os.File
	var tw *tar.Writer
	var err error
	for image, frameErr := range images {
		if frameErr != nil {
			err = frameErr
			break
		}
		if tw == nil {
			if stdout {
				f = os.Stdout
			} else {
				f, err = os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
				if err != nil {
					err = fmt.Errorf("creating %s: %w", name, err)
					break
				}
			}
			tw = tar.NewWriter(f)
		}
		entry := image.name
		if err = tw.WriteHeader(&tar.Header{Name: entry, Mode: 0644, Size: image.data.Size()}); err != nil {
			err = fmt.Errorf("extracting %s to %s: %w", entry, name, err)
			break
		}
		if err = copyFrame(tw, image.data); err != nil {
			err = fmt.Errorf("extracting %s to %s: %w", entry, name, err)
			break
		}
	}
	if tw == nil {
		return err
	}
	if closeErr := tw.Close(); err == nil && closeErr != nil {
		err = fmt.Errorf("finishing %s: %w", name, closeErr)
	}
	if !stdout {
		if closeErr := f.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("closing %s: %w", name, closeErr)
		}
	}
	return err
}
