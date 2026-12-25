package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func picture(t *testing.T, data []byte, size int) image.Image {
	t.Helper()
	m, err := png.Decode(bytes.NewReader(data))
	if err != nil || m.Bounds().Dx() != size || m.Bounds().Dy() != size {
		t.Fatalf("no picture of %d pixels: %v", size, err)
	}
	return m
}

func TestIcons(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new")
	if err := run([]string{dir}); err != nil {
		t.Fatal(err)
	}
	read := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	m := picture(t, read("stars.png"), 256)
	for at, want := range map[image.Point]color.NRGBA{{0, 0}: {}, {128, 128}: stars[0].color, {128, 8}: background, {197, 66}: stars[1].color} {
		if got := m.At(at.X, at.Y); got != want {
			t.Errorf("%v: %v, want %v", at, got, want)
		}
	}
	b := read("stars.ico")
	for n, size := range []int{16, 32, 48, 256} {
		e := b[6+16*n:]
		length, offset := binary.LittleEndian.Uint32(e[8:]), binary.LittleEndian.Uint32(e[12:])
		if e[0] != byte(size) {
			t.Errorf("picture %d says size %d", n, e[0])
		}
		picture(t, b[offset:offset+length], size)
	}
	b = read("stars.icns")
	if string(b[:4]) != "icns" || int(binary.BigEndian.Uint32(b[4:])) != len(b) {
		t.Errorf("head %x of %d bytes", b[:8], len(b))
	}
	size := 128
	for b = b[8:]; len(b) != 0; size *= 2 {
		length := binary.BigEndian.Uint32(b[4:])
		picture(t, b[8:length], size)
		b = b[length:]
	}
	if size != 2048 {
		t.Errorf("the last picture has %d pixels", size/2)
	}
}

func TestIconErrors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	taken := t.TempDir()
	for _, name := range []string{"stars.png", "stars.ico", "stars.icns"} {
		if err := os.Mkdir(filepath.Join(taken, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{nil, {file}, {taken}} {
		if err := run(args); err == nil {
			t.Errorf("%d arguments: no error", len(args))
		}
	}
}
