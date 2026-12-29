package netplay

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// NewPear makes the transport from a folder that tools/fetch_bare.go filled. When the program bare is not in it, it is
// taken from the folder programs.
func NewPear(dir, programs string) *Pear {
	return &Pear{launch: func() (*pearProgram, error) { return launchBare(dir, programs) }}
}

const networkProgram = "stars-net.bundle"

// LacksBare says whether the program bare is all that is missing for NewPear.
func LacksBare(dir, programs string) bool {
	_, err := os.Stat(filepath.Join(dir, networkProgram))
	return err == nil && findBare(dir, programs) == ""
}

// findBare is the first program bare of some folders, "" for none.
func findBare(dirs ...string) string {
	name := "bare"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	for _, dir := range dirs {
		if s, err := os.Stat(filepath.Join(dir, name)); err == nil && s.Mode().IsRegular() {
			return filepath.Join(dir, name)
		}
	}
	return ""
}

// PearDir is the folder "bare" next to the program that runs.
func PearDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "bare"
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return filepath.Join(filepath.Dir(exe), "bare")
}

// launchBare starts the bare program with the network program of dir.
func launchBare(dir, programs string) (*pearProgram, error) {
	program, bundle := findBare(dir, programs), filepath.Join(dir, networkProgram)
	if _, err := os.Stat(bundle); err != nil || program == "" {
		return nil, ErrNotInstalled
	}
	cmd := exec.Command(program, bundle)
	hideWindow(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &pearProgram{in: in, out: out, kill: func() { cmd.Process.Kill() }, wait: cmd.Wait}, nil
}
