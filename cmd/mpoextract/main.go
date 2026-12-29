package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/donatj/mpo"
)

func main() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s <mpofile>\n\n", os.Args[0])
		fmt.Fprintln(os.Stderr, "Extract JPEG images as output.1.jpg, output.2.jpg, and so on.")
	}
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "Error: Exactly one MPO file is required.")
		flag.Usage()
		os.Exit(2)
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

	for i, image := range images {
		name := fmt.Sprintf("output.%d.jpg", i+1)
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error creating %s: %v\n", name, err)
			os.Exit(1)
		}
		written, err := io.Copy(f, image)
		if err == nil && written != image.Size() {
			err = io.ErrUnexpectedEOF
		}
		closeErr := f.Close()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error extracting %s: %v\n", name, err)
			os.Exit(1)
		}
		if closeErr != nil {
			fmt.Fprintf(os.Stderr, "Error closing %s: %v\n", name, closeErr)
			os.Exit(1)
		}
	}
}
