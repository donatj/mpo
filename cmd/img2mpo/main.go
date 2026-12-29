package main

import (
	"flag"
	"fmt"
	"image"
	"io"
	"os"

	"github.com/donatj/mpo"

	_ "image/gif"
	"image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

var (
	output  = flag.String("outfile", "output.mpo", "Output filename (- for standard output)")
	quality = flag.Int("quality", 90, "JPEG quality [0-100]")
)

func init() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s <imagefile> [<imagefile> ...]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Convert one or more images to a Multi-Picture Object (MPO) file.\n\n")
		fmt.Fprintf(os.Stderr, "Supported image formats: JPEG, PNG, GIF, BMP, TIFF, WebP\n\n")
		fmt.Fprintf(os.Stderr, "Use - to read an image from standard input.\n\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	if flag.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "Error: At least one image file is required - ideally two.")
		flag.Usage()
		os.Exit(2)
	}
}

func main() {
	images := make([]image.Image, 0, flag.NArg())
	for _, arg := range flag.Args() {
		var input io.Reader = os.Stdin
		if arg == "-" {
			// Match MPO input. Redirected files start at zero. Pipes are read sequentially.
			if info, err := os.Stdin.Stat(); err == nil && info.Mode().IsRegular() {
				input = io.NewSectionReader(os.Stdin, 0, 1<<63-1)
			}
		} else {
			f, err := os.Open(arg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error opening %s: %v\n", arg, err)
				os.Exit(1)
			}
			defer f.Close()
			input = f
		}

		img, _, err := image.Decode(input)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error decoding %s: %v\n", arg, err)
			os.Exit(1)
		}

		images = append(images, img)
	}

	if len(images) == 0 {
		fmt.Fprintln(os.Stderr, "No images to encode")
		os.Exit(1)
	}

	f := os.Stdout
	if *output != "-" {
		var err error
		f, err = os.Create(*output)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error creating output file: %v\n", err)
			os.Exit(1)
		}
	}

	err := mpo.EncodeAll(f, &mpo.MPO{Image: images}, &jpeg.Options{Quality: *quality})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding MPO: %v\n", err)
		os.Exit(1)
	}
	if *output != "-" {
		if err := f.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "Error closing output file: %v\n", err)
			os.Exit(1)
		}
	}
}
