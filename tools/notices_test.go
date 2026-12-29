package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/netplay"
)

// Every package in the network program has its licence in the file that goes into the packages.
func TestNoticesOfNetworkProgram(t *testing.T) {
	worklet := filepath.Join("..", "netplay", "worklet")
	notices, err := os.ReadFile(filepath.Join(worklet, "THIRD_PARTY_LICENSES"))
	if err != nil {
		t.Fatal(err)
	}
	extra, err := os.ReadFile(filepath.Join(worklet, "EXTRA_LICENSES"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(notices, extra) {
		t.Error("the licences of EXTRA_LICENSES are missing: run npm run pack")
	}
	for _, file := range []string{
		filepath.Join(worklet, "stars-net.bundle"),
		filepath.Join("..", "mobile", "android", "app", "src", "main", "assets", "stars-net.bundle"),
	} {
		bundle, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		lines := bytes.SplitN(bundle, []byte("\n"), 3) // a length, a header, the files
		var header struct{ Files map[string]any }
		if err := json.Unmarshal(lines[1], &header); err != nil {
			t.Fatal(err)
		}
		found := 0
		for name := range header.Files {
			m := regexp.MustCompile(`.*node_modules/((?:@[^/]+/)?[^/]+)/`).FindStringSubmatch(name)
			if m == nil {
				continue
			}
			found++
			if !bytes.Contains(notices, []byte("=\n"+m[1]+" ")) {
				t.Errorf("%s: no licence of %s", file, m[1])
			}
		}
		if found == 0 {
			t.Error("no packages in", file)
		}
	}
}

// What is linked into Bare and Bare Kit is named with its text. Another version of Bare stops tools/fetch_bare.go.
func TestNoticesOfBare(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "netplay", "worklet", "bare-runtime-pin.json"))
	if err != nil {
		t.Fatal(err)
	}
	bare, err := netplay.ParseBare(b, "linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	all, err := licenses(filepath.Join("..", "netplay", "worklet"), bare.Version, true)
	if err != nil {
		t.Fatal(err)
	}
	for part, text := range map[string]string{
		"libsodium 05de1ce":       "Frank Denis",
		"streamx 2.28.0 (MIT)":    "Mathias Buus",
		"teex 1.0.1 (MIT)":        "Mathias Buus",
		"fast-fifo 1.3.2 (MIT)":   "Mathias Buus",
		"V8 14.8.178.31, LICENSE": "the V8 project authors",
		"third_party/glibc":       "GNU LESSER GENERAL PUBLIC LICENSE",
		"Abseil":                  "Apache License",
		"ICU":                     "UNICODE LICENSE V3",
		"dragonbox":               "Apache License",
		"fast_float":              "The fast_float authors",
		"simdutf":                 "The simdutf authors",
		"Perfetto":                "The Android Open Source Project",
		"LLVM libc++ ":            "LLVM Exceptions",
		"LLVM libc++abi":          "LLVM Exceptions",
		"libuv 1.52.1, LICENSE":   "libuv project contributors",
		"BoringSSL":               "Apache License",
	} {
		found := false
		for _, section := range bytes.Split(all, []byte("\n"+strings.Repeat("=", 72)+"\n")) {
			title, rest, _ := bytes.Cut(section, []byte("\n"))
			found = found || bytes.Contains(title, []byte(part)) && bytes.Contains(rest, []byte(text))
		}
		if !found {
			t.Errorf("%s has no text with %q", part, text)
		}
	}
}
