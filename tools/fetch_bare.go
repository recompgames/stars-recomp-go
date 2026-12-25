// fetch_bare fills a folder with what internet play needs on one system: the
// pinned bare runtime, downloaded and checked against its SHA-256, and the
// network program with its native addons from netplay/worklet. The app looks for
// that folder under the name "bare" next to its own program. Run it from the
// root of the repository:
//
//	go run ./tools/fetch_bare.go [-host linux-x64] [-out dist/bare]
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const maxDownload = 256 << 20

type pin struct {
	Version string `json:"bareRuntimeVersion"`
	Hosts   map[string]struct {
		URL    string `json:"upstreamUrl"`
		SHA256 string `json:"upstreamSha256"`
	} `json:"hosts"`
}

func main() {
	host := flag.String("host", thisHost(), "system to fetch for, as named in bare-runtime-pin.json")
	out := flag.String("out", filepath.Join("dist", "bare"), "folder to fill")
	worklet := flag.String("worklet", filepath.Join("netplay", "worklet"), "folder of the network program and the pin")
	flag.Parse()
	if err := fetch(*worklet, *host, *out); err != nil {
		fmt.Fprintln(os.Stderr, "fetch_bare:", err)
		os.Exit(1)
	}
}

// thisHost is the running system in the names of Bare.
func thisHost() string {
	system, arch := runtime.GOOS, runtime.GOARCH
	if system == "windows" {
		system = "win32"
	}
	if arch == "amd64" {
		arch = "x64"
	}
	return system + "-" + arch
}

func fetch(worklet, host, out string) error {
	b, err := os.ReadFile(filepath.Join(worklet, "bare-runtime-pin.json"))
	if err != nil {
		return err
	}
	var p pin
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	h, ok := p.Hosts[host]
	if !ok {
		return fmt.Errorf("no bare runtime is pinned for %s: no internet play there", host)
	}
	archive, err := download(h.URL, h.SHA256)
	if err != nil {
		return err
	}
	files, err := unpack(archive)
	if err != nil {
		return err
	}

	if files["stars-net.bundle"], err = os.ReadFile(filepath.Join(worklet, "stars-net.bundle")); err != nil {
		return err
	}
	if files["THIRD_PARTY_LICENSES"], err = licenses(worklet, p.Version); err != nil {
		return err
	}
	addons, err := filepath.Glob(filepath.Join(worklet, "prebuilds", host, "*.bare"))
	if err != nil || len(addons) == 0 {
		return fmt.Errorf("no native addons for %s in %s", host, worklet)
	}
	for _, a := range addons {
		// Where the bundle looks for it.
		name := strings.TrimSuffix(filepath.Base(a), ".bare")
		if files[path.Join("node_modules", name, "prebuilds", host, name+".bare")], err = os.ReadFile(a); err != nil {
			return err
		}
	}
	for name, data := range files {
		if err := write(filepath.Join(out, filepath.FromSlash(name)), data); err != nil {
			return err
		}
	}
	fmt.Printf("bare %s for %s is in %s\n", p.Version, host, out)
	return nil
}

// licenses puts together the texts for the network program and for what is linked into bare.
func licenses(worklet, version string) ([]byte, error) {
	texts := filepath.Join(filepath.Dir(worklet), "licenses")
	var all []byte
	for _, name := range []string{
		filepath.Join(worklet, "THIRD_PARTY_LICENSES"),
		filepath.Join(texts, "bare.txt"), filepath.Join(texts, "engine.txt"), filepath.Join(texts, "Apache-2.0.txt"),
	} {
		b, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		if filepath.Base(name) == "bare.txt" && !bytes.HasPrefix(b, []byte("Bare "+version+" ")) {
			return nil, fmt.Errorf("%s is not for bare %s: list again what that version contains", name, version)
		}
		all = append(append(all, b...), '\n')
	}
	return all, nil
}

func download(url, sum string) ([]byte, error) {
	client := http.Client{Timeout: 10 * time.Minute}
	r, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, r.Status)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, maxDownload))
	if err != nil {
		return nil, err
	}
	if got := sha256.Sum256(b); hex.EncodeToString(got[:]) != sum {
		return nil, fmt.Errorf("%s: SHA-256 is %x, the pin says %s", url, got, sum)
	}
	return b, nil
}

// unpack takes the program and its licence out of the npm package.
func unpack(archive []byte) (map[string][]byte, error) {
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

// write replaces a file by a new one; macOS remembers the signature of a
// program that is changed in place and then refuses to run it.
func write(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(name+".new", data, 0o755); err != nil {
		return err
	}
	return os.Rename(name+".new", name)
}
