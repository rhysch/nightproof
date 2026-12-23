package main

import (
	"bytes"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommandBoundary(t *testing.T) {
	checks := parse("go build .\n~~~sh\n$ go test ./...\ngo build ./cmd/task\ngo run .\ngo build ../escape\ngo test . && echo no\n~~~")
	if len(checks) != 5 {
		t.Fatal(checks)
	}
	for i, c := range checks {
		if (i < 2) != (c.Status == "Pending") {
			t.Fatal(c)
		}
	}
}
func TestAmbiguity(t *testing.T) {
	t.Setenv("NP_TIRION", "")
	if v, _ := choose("go build ./cmd/old", []string{"./cmd/one", "./cmd/two"}); v != "" {
		t.Fatal(v)
	}
}
func TestRecoveryAndPatch(t *testing.T) {
	t.Setenv("NP_TIRION", "")
	cache := os.Getenv("GOCACHE")
	if cache == "" {
		b, err := exec.Command("go", "env", "GOCACHE").Output()
		if err != nil {
			t.Fatal(err)
		}
		cache = strings.TrimSpace(string(b))
	}
	t.Setenv("NP_CACHE", cache)
	folder := t.TempDir()
	src := filepath.Join(folder, "source")
	if err := copyTree("sample", src); err != nil {
		t.Fatal(err)
	}
	prior, _ := os.ReadFile(filepath.Join(src, "README.md"))
	inspected, err := stage(folder, "inspect")
	if err != nil {
		t.Fatal(err)
	}
	if len(inspected.Checks) != 3 || inspected.Checks[1].Status != "Failed" {
		t.Fatal(inspected)
	}
	for _, s := range []string{"repair", "verify", "handover"} {
		if _, err := stage(folder, s); err != nil {
			t.Fatal(err)
		}
	}
	final, err := load(folder, "handover")
	if err != nil || final.Passed != 1 || final.Fixed != 1 || final.Skipped != 1 || final.Failed != 0 {
		t.Fatalf("%+v %v", final, err)
	}
	after, _ := os.ReadFile(filepath.Join(src, "README.md"))
	if !bytes.Equal(prior, after) {
		t.Fatal("source modified")
	}
	cmd := exec.Command("git", "apply", "--check", filepath.Join(folder, "README.patch"))
	cmd.Dir = src
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, b)
	}
}
func TestOrigin(t *testing.T) {
	q := httptest.NewRequest("POST", "http://localhost:8080/run", nil)
	q.Header.Set("Origin", "https://invalid.example")
	w := httptest.NewRecorder()
	handle(w, q)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
