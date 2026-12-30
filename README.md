# MPO Encoder/Decoder Library

[![CI](https://github.com/donatj/mpo/actions/workflows/ci.yml/badge.svg)](https://github.com/donatj/mpo/actions/workflows/ci.yml)
[![GoDoc](https://godoc.org/github.com/donatj/mpo?status.svg)](https://godoc.org/github.com/donatj/mpo)
[![awesome-go](https://img.shielded.dev/s?title=listed%20on&text=awesome-go&color=blue)](https://github.com/avelino/awesome-go)

Simple Go JPEG MPO (Multi Picture Object) Decoder and Encoder - Library and CLI Tools

The library and CLI can:

- **Decode** an MPO into individual JPEG frames.
- **Encode** multiple JPEG frames into an MPO.
- **Convert** an MPO to a stereoscopic (side-by-side) JPEG.
- **Create** anaglyph images (red–cyan, cyan–red, red–green, green–red, green–magenta, magenta–green).
- **Parse** Nintendo 3DS-specific metadata (optional).

A Web UI for converting MPO to JPEG is available at:

https://donatstudios.com/MPO-to-JPEG-Stereo

## Install CLI Tools

Binaries are available for Darwin (macOS), Linux and Windows on the release page:

https://github.com/donatj/mpo/releases

### From Source

```bash
go install github.com/donatj/mpo/cmd/mpo2img@latest
go install github.com/donatj/mpo/cmd/img2mpo@latest
go install github.com/donatj/mpo/cmd/mpoextract@latest
```

## CLI Usage

### mpoextract

Extract the original JPEG frames from one or more MPO files:

```bash
mpoextract input.mpo another.mpo
```

The command writes `output.1.jpg`, `output.2.jpg`, and so on in the current directory. Frames are numbered in input order. It does not overwrite existing files unless `-force` is set.

Use `-` as an input filename to read from standard input.
Each `-` reads a redirected regular file from the beginning. A pipe is consumed on the first read.

Use `mpoextract -format tar input.mpo` to write the images to `output.tar` instead.
Use `mpoextract -format tar- input.mpo` to write the tar archive to standard output.

### mpo2img

Convert an MPO file to a stereoscopic or anaglyph image in JPEG or PNG format.

```
$ mpo2img -help
Usage: mpo2img <mpofile>

Convert a Multi-Picture Object (MPO) file to an image.

Use - to read from standard input.

  -format string
        Output format [stereo|stereo-reverse|red-cyan|cyan-red|red-green|green-red|green-magenta|magenta-green] (default "stereo")
  -help
        Displays this text
  -image-format string
        Image format [jpg|png] (default "jpg")
  -outfile string
        Output filename (- for standard output; default output.<image-format>)
  -quality int
        JPEG quality [1-100] (ignored for PNG) (default 90)
```

### img2mpo

encode multiple images into an MPO file.

```
$ img2mpo -help
Usage: img2mpo <imagefile> [<imagefile> ...]

Convert one or more images to a Multi-Picture Object (MPO) file.

Supported image formats: JPEG, PNG, GIF, BMP, TIFF, WebP

Use - to read an image from standard input.

  -help
        Displays this text
  -outfile string
        Output filename (- for standard output) (default "output.mpo")
  -quality int
        JPEG quality [0-100] (default 90)
```

Standard input is read sequentially and may be read ahead. Repeating `-` can fail once the input is consumed.

## Library Features

### Nintendo 3DS Support

The library can optionally parse and preserve Nintendo 3DS-specific metadata found in MPO files created by Nintendo 3DS cameras. This metadata is stored in APP2 segments with the "NINT" identifier and may contain stereoscopic parameters, camera calibration data, and 3D effect settings.

When using the library:

```go
mpo, err := mpo.DecodeAll(reader)
if err != nil {
    // handle error
}

// Check if Nintendo metadata is present
if mpo.HasNintendoMetadata() {
    // Access raw Nintendo metadata bytes
    nintendoData := mpo.Nintendo.Raw
    // Process Nintendo-specific data as needed
}
```

For more information about the Nintendo 3DS MPO format, see: https://3dbrew.org/wiki/MPO

## WIP

Todo:

- Optimization
- Add more control over stereo/anaglyph
