package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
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
	if err := fetch(dir, "test-x64", out); err == nil || !strings.Contains(err.Error(), "SHA-256") {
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
		if err := write(filepath.Join(dir, name), []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "out")
	fails := func(host, says string) {
		t.Helper()
		if err := fetch(dir, host, out); err == nil || !strings.Contains(err.Error(), says) {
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
	if err := fetch(dir, "test-x64", out); err != nil {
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
	if err := fetch(dir, "test-x64", filepath.Join(out, "bare")); err == nil {
		t.Error("a file was filled like a folder")
	}
	if err := os.Mkdir(filepath.Join(dir, "taken.new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := write(filepath.Join(dir, "taken"), nil); err == nil {
		t.Error("a file was written over a folder")
	}
	archive = npmPackage(t, nil)
	put("bare-runtime-pin.json", fmt.Sprintf(`{"hosts":{"test-x64":{"upstreamUrl":%q,"upstreamSha256":"%x"}}}`, srv.URL, sha256.Sum256(archive)))
	fails("test-x64", "no bare program")
}

func TestBadPackages(t *testing.T) {
	good := npmPackage(t, map[string]string{"package/bin/bare.exe": strings.Repeat("program", 1000)})
	if files, err := unpack(good); err != nil || len(files["bare.exe"]) != 7000 {
		t.Errorf("a package for Windows: %v", err)
	}
	noise := make([]byte, 20_000) // does not get smaller
	rand.Read(noise)
	big := npmPackage(t, map[string]string{"package/bin/bare": string(noise)})
	var noTar bytes.Buffer
	z := gzip.NewWriter(&noTar)
	z.Write(noise)
	z.Close()
	for name, archive := range map[string][]byte{
		"no archive": []byte("text"),
		"no tar":     noTar.Bytes(),
		"half":       big[:len(big)/2],
		"cut off":    good[:len(good)-20],
		"no program": npmPackage(t, map[string]string{"package/LICENSE": "licence"}),
	} {
		if files, err := unpack(archive); err == nil {
			t.Errorf("%s: %d files", name, len(files))
		}
	}
}

func TestDownloadErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cut" {
			w.Header().Set("Content-Length", "100")
			w.Write([]byte("short"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	for _, url := range []string{srv.URL + "/none", srv.URL + "/cut", "http://127.0.0.1:0/"} {
		if _, err := download(url, ""); err == nil || strings.Contains(err.Error(), "SHA-256") {
			t.Errorf("%s: %v", url, err)
		}
	}
}

func TestThisHost(t *testing.T) {
	system := map[string]string{"windows": "win32"}[runtime.GOOS]
	if system == "" {
		system = runtime.GOOS
	}
	arch := map[string]string{"amd64": "x64"}[runtime.GOARCH]
	if arch == "" {
		arch = runtime.GOARCH
	}
	if got := thisHost(); got != system+"-"+arch {
		t.Errorf("%s, want %s-%s", got, system, arch)
	}
}
