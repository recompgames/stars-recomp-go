package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
