package main

import (
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"

	"github.com/donatj/mpo"
)

var (
	format      = flag.String("format", "stereo", "Output format [stereo|stereo-reverse|red-cyan|cyan-red|red-green|green-red|green-magenta|magenta-green]")
	imageFormat = flag.String("image-format", "jpg", "Image format [jpg|png]")
	output      = flag.String("outfile", "", "Output filename (- for standard output; default output.<image-format>)")
	quality     = flag.Int("quality", 90, "JPEG quality [1-100] (ignored for PNG)")
)

func init() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s <mpofile>\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Convert a Multi-Picture Object (MPO) file to an image.\n\n")
		fmt.Fprintf(os.Stderr, "Use - to read from standard input.\n\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "Error: Exactly one MPO file is required.")
		flag.Usage()
		os.Exit(2)
	}

	if *imageFormat != "jpg" && *imageFormat != "png" {
		fmt.Fprintf(os.Stderr, "Unknown image format: %s\n", *imageFormat)
		os.Exit(1)
	}

	if *output == "" {
		*output = "output." + *imageFormat
	}
}

func main() {
	r := os.Stdin
	if flag.Arg(0) != "-" {
		var err error
		r, err = os.Open(flag.Arg(0))
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error opening %s: %v\n", flag.Arg(0), err)
			os.Exit(1)
		}
		defer r.Close()
	}

	m, err := mpo.DecodeAll(r)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error decoding %s: %v\n", flag.Arg(0), err)
		os.Exit(1)
	}

	var img image.Image
	switch *format {
	case "stereo":
		img = m.ConvertToStereo()
	case "stereo-reverse":
		img = m.ConvertToStereoReverse()
	case "red-cyan":
		img, err = m.ConvertToAnaglyph(mpo.RedCyan)
	case "cyan-red":
		img, err = m.ConvertToAnaglyph(mpo.CyanRed)
	case "red-green":
		img, err = m.ConvertToAnaglyph(mpo.RedGreen)
	case "green-red":
		img, err = m.ConvertToAnaglyph(mpo.GreenRed)
	case "green-magenta":
		img, err = m.ConvertToAnaglyph(mpo.GreenMagenta)
	case "magenta-green":
		img, err = m.ConvertToAnaglyph(mpo.MagentaGreen)
	default:
		fmt.Fprintf(os.Stderr, "Unknown format: %s\n", *format)
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error converting image: %v\n", err)
		os.Exit(1)
	}

	f := os.Stdout
	if *output != "-" {
		f, err = os.OpenFile(*output, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0666)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error creating output file: %v\n", err)
			os.Exit(1)
		}
	}

	switch *imageFormat {
	case "jpg":
		err = jpeg.Encode(f, img, &jpeg.Options{Quality: *quality})
	case "png":
		err = png.Encode(f, img)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding image: %v\n", err)
		os.Exit(1)
	}
	if *output != "-" {
		if err := f.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "Error closing output file: %v\n", err)
			os.Exit(1)
		}
	}
}
