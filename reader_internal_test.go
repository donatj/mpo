package mpo

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestSequentialFile(t *testing.T) {
	regular, err := os.Create(filepath.Join(t.TempDir(), "file"))
	if err != nil {
		t.Fatal(err)
	}
	defer regular.Close()
	if got := sequentialFile(regular); got != regular {
		t.Fatal("regular file was wrapped")
	}

	memory := bytes.NewReader(nil)
	if got := sequentialFile(memory); got != memory {
		t.Fatal("non-file reader was wrapped")
	}

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	wrapped := sequentialFile(reader)
	if wrapped == reader {
		t.Fatal("pipe was not wrapped")
	}
	if _, ok := wrapped.(io.ReaderAt); ok {
		t.Fatal("wrapped pipe still implements io.ReaderAt")
	}

	if err := regular.Close(); err != nil {
		t.Fatal(err)
	}
	if got := sequentialFile(regular); got != regular {
		t.Fatal("file was wrapped when Stat failed")
	}
}
