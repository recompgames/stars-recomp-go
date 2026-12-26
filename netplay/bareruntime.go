package netplay

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
)

//go:embed worklet/bare-runtime-pin.json
var barePins []byte

const maxBareDownload = 256 << 20

// BareRuntime is the pinned npm package of the program bare for one system. The packages of the game do not contain that
// program, because code under the LGPL is linked into it: the player gets it from its own project.
type BareRuntime struct{ Version, URL, SHA256 string }

// ParseBare takes the package for host out of the text of a bare-runtime-pin.json.
func ParseBare(pins []byte, host string) (BareRuntime, error) {
	var p struct {
		Version string `json:"bareRuntimeVersion"`
		Hosts   map[string]struct {
			URL    string `json:"upstreamUrl"`
			SHA256 string `json:"upstreamSha256"`
		} `json:"hosts"`
	}
	if err := json.Unmarshal(pins, &p); err != nil {
		return BareRuntime{}, err
	}
	h, ok := p.Hosts[host]
	if !ok {
		return BareRuntime{}, fmt.Errorf("no bare runtime is pinned for %s: no internet play there", host)
	}
	return BareRuntime{p.Version, h.URL, h.SHA256}, nil
}

// BareHere is the package for the running system.
func BareHere() (BareRuntime, error) { return ParseBare(barePins, BareHost()) }

// BareHost is the running system in the names of Bare.
func BareHost() string {
	system, arch := runtime.GOOS, runtime.GOARCH
	if system == "windows" {
		system = "win32"
	}
	if arch == "amd64" {
		arch = "x64"
	}
	return system + "-" + arch
}

// Fetch downloads the package, compares it with the pin, and answers the program and its licence by name.
func (b BareRuntime) Fetch(ctx context.Context) (map[string][]byte, error) {
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, b.URL, nil)
	if err != nil {
		return nil, err
	}
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", b.URL, r.Status)
	}
	archive, err := io.ReadAll(io.LimitReader(r.Body, maxBareDownload))
	if err != nil {
		return nil, err
	}
	if got := sha256.Sum256(archive); hex.EncodeToString(got[:]) != b.SHA256 {
		return nil, fmt.Errorf("%s: SHA-256 is %x, the pin says %s", b.URL, got, b.SHA256)
	}
	return unpackBare(archive)
}

// Install puts what Fetch answers into a folder.
func (b BareRuntime) Install(ctx context.Context, dir string) error {
	files, err := b.Fetch(ctx)
	if err != nil {
		return err
	}
	for name, data := range files {
		if err := WriteProgram(filepath.Join(dir, name), data); err != nil {
			return err
		}
	}
	return nil
}

func unpackBare(archive []byte) (map[string][]byte, error) {
	wanted := map[string]string{
		"package/bin/bare":     "bare",
		"package/bin/bare.exe": "bare.exe",
		"package/LICENSE":      "LICENSE",
		"package/NOTICE":       "NOTICE",
	}
	z, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for t := tar.NewReader(z); ; {
		h, err := t.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if name, ok := wanted[h.Name]; ok && h.Typeflag == tar.TypeReg {
			if files[name], err = io.ReadAll(t); err != nil {
				return nil, err
			}
		}
	}
	if files["bare"] == nil && files["bare.exe"] == nil {
		return nil, errors.New("the package has no bare program")
	}
	return files, nil
}

// WriteProgram replaces a file by a new one; macOS remembers the signature of a
// program that is changed in place and then refuses to run it.
func WriteProgram(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(name+".new", data, 0o755); err != nil {
		return err
	}
	return os.Rename(name+".new", name)
}
