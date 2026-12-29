package netplay

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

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

func TestBadBarePackages(t *testing.T) {
	good := npmPackage(t, map[string]string{"package/bin/bare.exe": strings.Repeat("program", 1000)})
	if files, err := unpackBare(good); err != nil || len(files["bare.exe"]) != 7000 {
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
		if files, err := unpackBare(archive); err == nil {
			t.Errorf("%s: %d files", name, len(files))
		}
	}
}

func TestBareDownloadErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cut" {
			w.Header().Set("Content-Length", "100")
			w.Write([]byte("short"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	for _, url := range []string{srv.URL + "/none", srv.URL + "/cut", "http://127.0.0.1:0/", ":"} {
		if _, err := (BareRuntime{URL: url}).Fetch(context.Background()); err == nil || strings.Contains(err.Error(), "SHA-256") {
			t.Errorf("%s: %v", url, err)
		}
	}
}

func TestBareHost(t *testing.T) {
	system := map[string]string{"windows": "win32"}[runtime.GOOS]
	if system == "" {
		system = runtime.GOOS
	}
	arch := map[string]string{"amd64": "x64"}[runtime.GOARCH]
	if arch == "" {
		arch = runtime.GOARCH
	}
	if got := BareHost(); got != system+"-"+arch {
		t.Errorf("%s, want %s-%s", got, system, arch)
	}
}

func TestBareIsPinned(t *testing.T) {
	for _, host := range []string{"darwin-arm64", "darwin-x64", "linux-x64", "win32-x64"} {
		b, err := ParseBare(barePins, host)
		if err != nil || b.Version == "" || !strings.HasPrefix(b.URL, "https://registry.npmjs.org/bare-runtime-"+host+"/") || len(b.SHA256) != 64 {
			t.Errorf("%s: %+v, %v", host, b, err)
		}
	}
	if b, err := ParseBare(barePins, "linux-arm64"); err == nil {
		t.Error("linux-arm64:", b)
	}
	if _, err := ParseBare([]byte("no JSON"), "linux-x64"); err == nil {
		t.Error("no JSON was read")
	}
	here, err := BareHere()
	if want, err2 := ParseBare(barePins, BareHost()); here != want || (err == nil) != (err2 == nil) {
		t.Errorf("here: %+v, %v", here, err)
	}
}

func TestInstallBare(t *testing.T) {
	name := "bare"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	archive := npmPackage(t, map[string]string{"package/bin/" + name: "program", "package/LICENSE": "licence"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(archive) }))
	defer srv.Close()
	dir, programs := t.TempDir(), filepath.Join(t.TempDir(), "a", "b")
	if LacksBare(dir, programs) {
		t.Error("bare is not all that is missing")
	}
	if err := WriteProgram(filepath.Join(dir, networkProgram), nil); err != nil {
		t.Fatal(err)
	}
	b := BareRuntime{Version: "1", URL: srv.URL, SHA256: strings.Repeat("0", 64)}
	if err := b.Install(context.Background(), programs); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("a wrong checksum: %v", err)
	}
	if _, err := os.Stat(programs); !os.IsNotExist(err) || !LacksBare(dir, programs) {
		t.Error("a refused download was kept")
	}
	b.SHA256 = fmt.Sprintf("%x", sha256.Sum256(archive))
	if err := b.Install(context.Background(), programs); err != nil || LacksBare(dir, programs) {
		t.Errorf("bare is missing after the download: %v", err)
	}
	if err := b.Install(context.Background(), filepath.Join(programs, name)); err == nil {
		t.Error("a file was filled like a folder")
	}
	if err := os.Mkdir(filepath.Join(dir, "taken.new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteProgram(filepath.Join(dir, "taken"), nil); err == nil {
		t.Error("a file was written over a folder")
	}
}
