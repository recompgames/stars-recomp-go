package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/netplay"
)

func TestFetchRejectsWrongChecksum(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("other bytes")) }))
	defer srv.Close()
	dir := t.TempDir()
	pin := fmt.Sprintf(`{"bareRuntimeVersion":"1","hosts":{"test-x64":{"upstreamUrl":%q,"upstreamSha256":%q}}}`,
		srv.URL, strings.Repeat("0", 64))
	if err := os.WriteFile(filepath.Join(dir, "bare-runtime-pin.json"), []byte(pin), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	if err := fetch(dir, "test-x64", out, true); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("fetch = %v, want an error about the SHA-256", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("the folder exists after a refused download: %v", err)
	}
}

// npmPackage is an archive like those of the bare runtime.
func npmPackage(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	a := tar.NewWriter(z)
	for name, text := range files {
		if err := a.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(text))}); err != nil {
			t.Fatal(err)
		}
		a.Write([]byte(text))
	}
	a.Close()
	z.Close()
	return b.Bytes()
}

func TestFetchFillsFolder(t *testing.T) {
	archive := npmPackage(t, map[string]string{"package/bin/bare": "program", "package/LICENSE": "licence", "package/index.js": "not wanted"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(archive) }))
	defer srv.Close()
	dir := filepath.Join(t.TempDir(), "worklet")
	put := func(name, text string) {
		t.Helper()
		if err := netplay.WriteProgram(filepath.Join(dir, name), []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "out")
	fails := func(host, says string) {
		t.Helper()
		if err := fetch(dir, host, out, true); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("fetch = %v, want an error about %q", err, says)
		}
	}
	fails("test-x64", "bare-runtime-pin.json")
	put("bare-runtime-pin.json", "no JSON")
	fails("test-x64", "invalid character")
	put("bare-runtime-pin.json", fmt.Sprintf(`{"bareRuntimeVersion":"1","hosts":{"test-x64":{"upstreamUrl":%q,"upstreamSha256":"%x"}}}`, srv.URL, sha256.Sum256(archive)))
	fails("other-x64", "no bare runtime is pinned for other-x64")
	fails("test-x64", "stars-net.bundle")
	put("stars-net.bundle", "bundle")
	fails("test-x64", "THIRD_PARTY_LICENSES")
	put("THIRD_PARTY_LICENSES", "licences")
	fails("test-x64", "bare.txt")
	put("../licenses/bare.txt", "Bare 10 has other parts")
	fails("test-x64", "bare.txt is not for bare 1:")
	put("../licenses/bare.txt", "Bare 1 has parts")
	fails("test-x64", "engine.txt")
	put("../licenses/engine.txt", "engine")
	put("../licenses/Apache-2.0.txt", "Apache")
	fails("test-x64", "no native addons for test-x64")
	put("prebuilds/test-x64/sodium-native.bare", "addon")
	folder := filepath.Join(dir, "prebuilds", "test-x64", "folder.bare")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	fails("test-x64", "folder.bare")
	if err := os.Rename(folder, folder+".old"); err != nil {
		t.Fatal(err)
	}
	if err := fetch(dir, "test-x64", out, true); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	filepath.WalkDir(out, func(name string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			text, _ := os.ReadFile(name)
			name, _ = filepath.Rel(out, name)
			got[filepath.ToSlash(name)] = string(text)
		}
		return err
	})
	want := map[string]string{"bare": "program", "LICENSE": "licence", "stars-net.bundle": "bundle", "THIRD_PARTY_LICENSES": "licences\nBare 1 has parts\nengine\nApache\n",
		"node_modules/sodium-native/prebuilds/test-x64/sodium-native.bare": "addon"}
	if !maps.Equal(got, want) {
		t.Errorf("the folder has %v, want %v", got, want)
	}
	if err := fetch(dir, "test-x64", filepath.Join(out, "bare"), true); err == nil {
		t.Error("a file was filled like a folder")
	}
	os.RemoveAll(out)
	if err := fetch(dir, "test-x64", out, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "bare")); !os.IsNotExist(err) {
		t.Error("the program is in the folder of a package")
	}
	if text, err := os.ReadFile(filepath.Join(out, "THIRD_PARTY_LICENSES")); err != nil || string(text) != "licences\n" {
		t.Errorf("the licences without the program are %q, %v", text, err)
	}
	archive = npmPackage(t, nil)
	put("bare-runtime-pin.json", fmt.Sprintf(`{"hosts":{"test-x64":{"upstreamUrl":%q,"upstreamSha256":"%x"}}}`, srv.URL, sha256.Sum256(archive)))
	fails("test-x64", "no bare program")
}
