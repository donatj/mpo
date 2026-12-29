package main

import (
	"archive/tar"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/donatj/mpo"
)

func main() {
	format := flag.String("format", "sequential-jpg", "Output format [sequential-jpg|tar]")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options] <mpofile>\n\n", os.Args[0])
		fmt.Fprintln(os.Stderr, "Extract JPEG images from an MPO file.")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "Error: Exactly one MPO file is required.")
		flag.Usage()
		os.Exit(2)
	}
	if *format != "sequential-jpg" && *format != "tar" {
		fmt.Fprintf(os.Stderr, "Error: Unknown format: %s\n", *format)
		os.Exit(1)
	}

	input, err := os.Open(flag.Arg(0))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening %s: %v\n", flag.Arg(0), err)
		os.Exit(1)
	}
	defer input.Close()

	images, err := mpo.ExtractAll(input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading %s: %v\n", flag.Arg(0), err)
		os.Exit(1)
	}
	if len(images) == 0 {
		fmt.Fprintln(os.Stderr, "Error: No images found in MPO file.")
		os.Exit(1)
	}

	switch *format {
	case "sequential-jpg":
		err = writeSequential(images)
	case "tar":
		err = writeTar(images)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error %v\n", err)
		os.Exit(1)
	}
}

func copyFrame(w io.Writer, image mpo.JPEGFrame) error {
	written, err := io.Copy(w, image)
	if err == nil && written != image.Size() {
		return io.ErrUnexpectedEOF
	}
	return err
}

func writeSequential(images []mpo.JPEGFrame) error {
	for i, image := range images {
		name := fmt.Sprintf("output.%d.jpg", i+1)
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
		if err != nil {
			return fmt.Errorf("creating %s: %w", name, err)
		}
		err = copyFrame(f, image)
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

func writeTar(images []mpo.JPEGFrame) error {
	const name = "output.tar"
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
	if err != nil {
		return fmt.Errorf("creating %s: %w", name, err)
	}

	tw := tar.NewWriter(f)
	for i, image := range images {
		entry := fmt.Sprintf("output.%d.jpg", i+1)
		err = tw.WriteHeader(&tar.Header{Name: entry, Mode: 0644, Size: image.Size()})
		if err == nil {
			err = copyFrame(tw, image)
		}
		if err != nil {
			err = fmt.Errorf("extracting %s to %s: %w", entry, name, err)
			break
		}
	}
	if closeErr := tw.Close(); err == nil && closeErr != nil {
		err = fmt.Errorf("finishing %s: %w", name, closeErr)
	}
	if closeErr := f.Close(); err == nil && closeErr != nil {
		err = fmt.Errorf("closing %s: %w", name, closeErr)
	}
	return err
}
