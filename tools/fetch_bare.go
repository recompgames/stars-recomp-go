// fetch_bare fills a folder with what internet play needs on one system: the
// pinned bare runtime, downloaded and checked against its SHA-256, and the
// network program with its native addons from netplay/worklet. The app looks for
// that folder under the name "bare" next to its own program. Run it from the
// root of the repository:
//
//	go run ./tools/fetch_bare.go [-host linux-x64] [-out dist/bare] [-without-program]
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/recompgames/stars-recomp-go/netplay"
)

func main() {
	host := flag.String("host", netplay.BareHost(), "system to fetch for, as named in bare-runtime-pin.json")
	out := flag.String("out", filepath.Join("dist", "bare"), "folder to fill")
	worklet := flag.String("worklet", filepath.Join("netplay", "worklet"), "folder of the network program and the pin")
	without := flag.Bool("without-program", false, "leave out the program bare itself, as in the packages: the game offers to download it")
	flag.Parse()
	if err := fetch(*worklet, *host, *out, !*without); err != nil {
		fmt.Fprintln(os.Stderr, "fetch_bare:", err)
		os.Exit(1)
	}
}

func fetch(worklet, host, out string, program bool) error {
	b, err := os.ReadFile(filepath.Join(worklet, "bare-runtime-pin.json"))
	if err != nil {
		return err
	}
	bare, err := netplay.ParseBare(b, host)
	if err != nil {
		return err
	}
	files := map[string][]byte{}
	if program {
		if files, err = bare.Fetch(context.Background()); err != nil {
			return err
		}
	}

	if files["stars-net.bundle"], err = os.ReadFile(filepath.Join(worklet, "stars-net.bundle")); err != nil {
		return err
	}
	if files["THIRD_PARTY_LICENSES"], err = licenses(worklet, bare.Version, program); err != nil {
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
		if err := netplay.WriteProgram(filepath.Join(out, filepath.FromSlash(name)), data); err != nil {
			return err
		}
	}
	fmt.Printf("internet play for %s is in %s (bare %s: %t)\n", host, out, bare.Version, program)
	return nil
}

// licenses puts together the texts for the network program and, with the program bare, for what is linked into that.
func licenses(worklet, version string, program bool) ([]byte, error) {
	names := []string{filepath.Join(worklet, "THIRD_PARTY_LICENSES")}
	if program {
		texts := filepath.Join(filepath.Dir(worklet), "licenses")
		names = append(names, filepath.Join(texts, "bare.txt"), filepath.Join(texts, "engine.txt"), filepath.Join(texts, "Apache-2.0.txt"))
	}
	var all []byte
	for _, name := range names {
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
