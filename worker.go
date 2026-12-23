package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Check struct {
	Line                         int
	Command, Status, Output, Fix string
}
type Report struct {
	Checks                         []Check
	Summary, Mode                  string
	Passed, Failed, Skipped, Fixed int
}

var command = regexp.MustCompile("^go (test|build) ([.]|[.]/[.][.][.]|[.]/[a-zA-Z0-9_-]+(/[a-zA-Z0-9_-]+)*(/[.][.][.])?)$")

func parse(raw string) []Check {
	var checks []Check
	open, allowed := false, false
	for i, l := range strings.Split(raw, "\n") {
		s := strings.TrimSpace(l)
		if strings.HasPrefix(s, "~~~") || strings.HasPrefix(s, strings.Repeat("\x60", 3)) {
			open = !open
			allowed = open && regexp.MustCompile("^(sh|bash|shell|console)?$").MatchString(strings.TrimSpace(s[3:]))
			continue
		}
		if !allowed || s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		c := Check{Line: i + 1, Command: strings.TrimPrefix(s, "$ "), Status: "Skipped", Output: "Outside the supported Go command list."}
		if command.MatchString(c.Command) {
			c.Status = "Pending"
		}
		checks = append(checks, c)
	}
	return checks
}
func copyTree(src, dst string) error {
	var size int64
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "runs" || d.Name() == "node_modules") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0700)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		size += info.Size()
		if size > 40<<20 {
			return errors.New("use a project under 40 MiB")
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(out, b, 0600)
	})
}
func runCheck(src string, c *Check) error {
	if !command.MatchString(c.Command) {
		return errors.New("unsupported command")
	}
	tmp, err := os.MkdirTemp("", "nightproof-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err = copyTree(src, tmp); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	args := strings.Fields(c.Command)[1:]
	if args[0] == "test" {
		args = []string{"test", "-count=1", args[1]}
	}
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = tmp
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + tmp, "GOCACHE=" + os.Getenv("NP_CACHE"), "GOWORK=off", "GOFLAGS=-buildvcs=false", "GOTOOLCHAIN=local", "GOENV=off", "GOPROXY=off", "CGO_ENABLED=0", "GOMAXPROCS=2", "SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + os.TempDir(), "TMP=" + os.TempDir()}
	b, err := cmd.CombinedOutput()
	c.Status = "Passed"
	c.Output = strings.TrimSpace(strings.ReplaceAll(string(b), tmp, "."))
	if err != nil {
		c.Status = "Failed"
		if c.Output == "" {
			c.Output = err.Error()
		}
	} else if c.Output == "" {
		c.Output = "Command completed with exit code 0."
	}
	if len(c.Output) > 1000 {
		c.Output = c.Output[:1000] + "…"
	}
	return nil
}
func load(dir, stage string) (Report, error) {
	var r Report
	b, err := os.ReadFile(filepath.Join(dir, stage+".json"))
	if err == nil {
		err = json.Unmarshal(b, &r)
	}
	return r, err
}
func write(path string, b []byte) error {
	if err := os.WriteFile(path+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
func choose(cmd string, options []string) (string, error) {
	if os.Getenv("NP_TIRION") != "1" {
		if len(options) == 1 {
			return "go build " + options[0], nil
		}
		return "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	worker := exec.CommandContext(ctx, "tirion", "--prompt", "Reply with only the best replacement command for "+cmd+" from the following package paths: "+strings.Join(options, ", ")+". Only return go build ./cmd/NAME. Do not edit files.")
	tmp, err := os.MkdirTemp("", "np-choice")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	worker.Dir = tmp
	answer, err := worker.Output()
	if err != nil {
		return "", fmt.Errorf("Tirion failed: %w", err)
	}
	for _, p := range options {
		if strings.TrimSpace(string(answer)) == "go build "+p {
			return "go build " + p, nil
		}
	}
	return "", nil
}
func propose(src string, r *Report) error {
	dirs, _ := os.ReadDir(filepath.Join(src, "cmd"))
	var options []string
	for _, d := range dirs {
		if d.IsDir() {
			path := "./cmd/" + d.Name()
			if _, err := os.Stat(filepath.Join(src, path, "main.go")); err == nil && command.MatchString("go build "+path) {
				options = append(options, path)
			}
		}
	}
	r.Mode = "Local rules"
	if os.Getenv("NP_TIRION") == "1" {
		r.Mode = "Tirion"
	}
	for i, c := range r.Checks {
		if c.Status != "Failed" || !strings.HasPrefix(c.Command, "go build ./cmd/") {
			continue
		}
		if _, err := os.Stat(filepath.Join(src, strings.TrimPrefix(c.Command, "go build "))); !os.IsNotExist(err) {
			continue
		}
		fix, err := choose(c.Command, options)
		if err != nil {
			return err
		}
		r.Checks[i].Fix = fix
	}
	return nil
}
func handover(dir, src string, r *Report) error {
	raw, err := os.ReadFile(filepath.Join(src, "README.md"))
	if err != nil {
		return err
	}
	lines := strings.Split(string(raw), "\n")
	for _, c := range r.Checks {
		switch c.Status {
		case "Passed":
			r.Passed++
		case "Failed":
			r.Failed++
		case "Skipped":
			r.Skipped++
		case "Verified":
			r.Fixed++
			lines[c.Line-1] = strings.Replace(lines[c.Line-1], c.Command, c.Fix, 1)
		}
	}
	r.Summary = fmt.Sprintf("Passed: %d   ·   Fixes verified: %d   ·   Unresolved: %d   ·   Skipped: %d", r.Passed, r.Fixed, r.Failed, r.Skipped)
	if len(r.Checks) == 0 {
		r.Summary = "No shell commands found in fenced Markdown blocks."
	}
	if r.Fixed == 0 {
		return nil
	}
	tmp, err := os.MkdirTemp("", "np-diff")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, name := range []string{"a", "b"} {
		if err = os.Mkdir(filepath.Join(tmp, name), 0700); err != nil {
			return err
		}
		data := raw
		if name == "b" {
			data = []byte(strings.Join(lines, "\n"))
		}
		if err = os.WriteFile(filepath.Join(tmp, name, "README.md"), data, 0600); err != nil {
			return err
		}
	}
	diff := exec.Command("git", "diff", "--no-index", "--no-prefix", "a/README.md", "b/README.md")
	diff.Dir = tmp
	patch, err := diff.Output()
	if diff.ProcessState == nil || diff.ProcessState.ExitCode() != 1 || len(patch) == 0 {
		return fmt.Errorf("cannot create patch: %v", err)
	}
	return write(filepath.Join(dir, "README.patch"), patch)
}
func stage(dir, name string) (Report, error) {
	src := filepath.Join(dir, "source")
	var r Report
	if name != "inspect" {
		prev := map[string]string{"repair": "inspect", "verify": "repair", "handover": "verify"}[name]
		var err error
		r, err = load(dir, prev)
		if err != nil {
			return r, err
		}
	}
	switch name {
	case "inspect":
		b, err := os.ReadFile(filepath.Join(src, "README.md"))
		if err != nil {
			return r, err
		}
		r.Checks = parse(string(b))
		for i, c := range r.Checks {
			if c.Status == "Pending" {
				if err := runCheck(src, &r.Checks[i]); err != nil {
					return r, err
				}
			}
		}
	case "repair":
		if err := propose(src, &r); err != nil {
			return r, err
		}
	case "verify":
		for i, c := range r.Checks {
			if c.Fix != "" {
				v := Check{Command: c.Fix}
				if err := runCheck(src, &v); err != nil {
					return r, err
				}
				r.Checks[i].Output += "\n\nRetry: " + v.Output
				if v.Status == "Passed" {
					r.Checks[i].Status = "Verified"
				}
			}
		}
	case "handover":
		if err := handover(dir, src, &r); err != nil {
			return r, err
		}
	default:
		return r, errors.New("unknown stage")
	}
	b, err := json.Marshal(r)
	if err != nil {
		return r, err
	}
	return r, write(filepath.Join(dir, name+".json"), b)
}
