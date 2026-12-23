package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

//go:embed index.html
var page []byte
var stages = []string{"inspect", "repair", "verify", "handover"}

type State struct {
	RecoveryTest, Resumed bool

	Project, ID, Status, Engine, Error, Started, Ended string
	Done                                               []string
	Report                                             Report
}

var guard sync.Mutex
var state State
var repo, dir string
var stop context.CancelFunc

func saveState() {
	b, _ := json.Marshal(state)
	if err := write(filepath.Join(dir, "state.json"), b); err != nil {
		log.Println(err)
	}
}
func view() State {
	v := state
	v.Done = nil
	if v.ID == "" {
		return v
	}
	for _, s := range stages {
		if r, err := load(dir, s); err == nil {
			v.Report = r
			v.Done = append(v.Done, s)
		}
	}
	return v
}
func event(msg string) {
	f, err := os.OpenFile(filepath.Join(dir, "events.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err == nil {
		defer f.Close()
		json.NewEncoder(f).Encode(map[string]string{"time": time.Now().UTC().Format(time.RFC3339Nano), "event": msg})
	}
}
func begin(resume, crash bool) (context.Context, error) {
	guard.Lock()
	defer guard.Unlock()
	if state.Status == "Running" {
		return nil, fmt.Errorf("a run is already active")
	}
	if resume {
		if state.Status != "Interrupted" && state.Status != "Failed" {
			return nil, fmt.Errorf("no interrupted run")
		}
		_, saved := load(dir, "inspect")
		state.Resumed = saved == nil
		event("resume requested")
	} else {
		id := time.Now().UTC().Format("20060102T150405.000000000")
		folder := filepath.Join("runs", id)
		if err := copyTree(repo, filepath.Join(folder, "source")); err != nil {
			return nil, err
		}
		dir = folder
		state = State{RecoveryTest: crash, ID: id, Project: filepath.Base(repo), Started: time.Now().UTC().Format(time.RFC3339Nano), Engine: "Go"}
		if _, err := os.Stat("node_modules/@future-agi/omega-core/package.json"); err == nil {
			if _, err = exec.LookPath("node"); err == nil {
				state.Engine = "Omega"
			}
		}
		if err := write("runs/latest", []byte(id)); err != nil {
			return nil, err
		}
		event("snapshot created")
		if crash {
			event("recovery test requested")
		}
	}
	state.Status = "Running"
	state.Error = ""
	state.Ended = ""
	saveState()
	ctx, cancel := context.WithCancel(context.Background())
	stop = cancel
	return ctx, nil
}
func workflow(ctx context.Context) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if state.Engine == "Omega" {
		cmd := exec.CommandContext(ctx, "node", "omega.mjs", exe, dir)
		supervise(cmd)
		if state.RecoveryTest && !state.Resumed {
			cmd.Env = append(os.Environ(), "NIGHTPROOF_INTERRUPT=1")
		}
		out, err := cmd.CombinedOutput()
		if state.RecoveryTest && !state.Resumed && err != nil {
			if _, e := os.Stat(filepath.Join(dir, "interrupted")); e == nil {
				return err
			}
		}
		if err != nil {
			if len(out) > 1300 {
				out = out[len(out)-1300:]
			}
			return fmt.Errorf("Omega: %v %s", err, out)
		}
		return nil
	}
	for _, s := range stages {
		if _, err := load(dir, s); err == nil {
			continue
		}
		event("started " + s)
		stageCmd := exec.CommandContext(ctx, exe, "-stage", s, "-dir", dir)
		supervise(stageCmd)
		out, err := stageCmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%v %s", err, out)
		}
		event("checkpoint " + s)
		if state.RecoveryTest && !state.Resumed && s == "inspect" {
			if err := write(filepath.Join(dir, "interrupted"), []byte("controlled stop")); err != nil {
				return err
			}
			return fmt.Errorf("stopped at inspection checkpoint")
		}
	}
	return nil
}
func run(ctx context.Context) error {
	err := workflow(ctx)
	guard.Lock()
	defer guard.Unlock()
	state.Ended = time.Now().UTC().Format(time.RFC3339Nano)
	_, interrupted := os.Stat(filepath.Join(dir, "interrupted"))
	if ctx.Err() != nil || (err != nil && !state.Resumed && interrupted == nil) {
		state.Status = "Interrupted"
	} else if err != nil {
		state.Status = "Failed"
		state.Error = err.Error()
	} else {
		state.Status = "Complete"
	}
	stop()
	stop = nil
	saveState()
	event(state.Status)
	if state.Status == "Complete" {
		v := view()
		log.Print(v.Report.Summary)
		event(v.Report.Summary)
	}
	return err
}
func recoverRun() {
	raw, err := os.ReadFile("runs/latest")
	if err != nil || !filepath.IsLocal(string(raw)) {
		return
	}
	dir = filepath.Join("runs", string(raw))
	b, err := os.ReadFile(filepath.Join(dir, "state.json"))
	var v State
	if err == nil && json.Unmarshal(b, &v) == nil && v.Project == filepath.Base(repo) {
		state = v
		if state.Status == "Running" {
			state.Status = "Interrupted"
			saveState()
		}
	}
}
func isPrivateHost(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}

func handle(w http.ResponseWriter, q *http.Request) {
	host, _, _ := net.SplitHostPort(q.Host)
	if host != "localhost" && host != "127.0.0.1" && !isPrivateHost(host) {
		http.Error(w, "local only", 403)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if q.Method == "POST" {
		if q.Header.Get("Origin") != "http://"+q.Host || q.Header.Get("X-NightProof") != "1" {
			http.Error(w, "invalid origin", 403)
			return
		}
		switch q.URL.Path {
		case "/stop":
			guard.Lock()
			if stop != nil {
				stop()
			}
			guard.Unlock()
		case "/run", "/resume", "/crash-test":
			ctx, err := begin(q.URL.Path == "/resume", q.URL.Path == "/crash-test")
			if err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
			go func() { _ = run(ctx) }()
		default:
			http.NotFound(w, q)
			return
		}
		w.WriteHeader(202)
		return
	}
	guard.Lock()
	defer guard.Unlock()
	switch q.URL.Path {
	case "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	case "/state":
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(view())
	case "/patch", "/log":
		name := "README.patch"
		if q.URL.Path == "/log" {
			name = "events.jsonl"
		}
		if state.ID == "" {
			http.NotFound(w, q)
			return
		}
		w.Header().Set("Content-Disposition", "attachment; filename="+name)
		http.ServeFile(w, q, filepath.Join(dir, name))
	default:
		http.NotFound(w, q)
	}
}
func main() {
	stageName := flag.String("stage", "", "internal workflow stage")
	flag.StringVar(&dir, "dir", "", "workflow directory")
	flag.StringVar(&repo, "repo", "sample", "trusted local Go project")
	crash := flag.Bool("crash-test", false, "interrupt workflow after the first checkpoint")
	once := flag.Bool("once", false, "run once and exit")
	resume := flag.Bool("resume", false, "resume interrupted workflow and exit")
	watch := flag.Duration("watch", 0, "repeat for this duration")
	noBrowser := flag.Bool("no-browser", false, "do not launch browser")
	flag.Parse()
	if *stageName != "" {
		r, err := load(dir, *stageName)
		if err != nil {
			r, err = stage(dir, *stageName)
		}
		if err != nil {
			log.Fatal(err)
		}
		json.NewEncoder(os.Stdout).Encode(map[string]any{"stage": *stageName, "commands": len(r.Checks), "summary": r.Summary})
		return
	}
	repo, _ = filepath.Abs(repo)
	if _, err := os.Stat(filepath.Join(repo, "README.md")); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll("runs", 0700); err != nil {
		log.Fatal(err)
	}
	cache, _ := filepath.Abs("runs/go-cache")
	if os.Getenv("GOCACHE") != "" {
		cache = os.Getenv("GOCACHE")
	}
	os.Setenv("NP_CACHE", cache)
	state = State{Status: "Ready", Project: filepath.Base(repo)}
	recoverRun()
	if *watch > 0 {
		logPath := filepath.Join("runs", "watch-"+time.Now().UTC().Format("20060102T150405Z")+".log")
		f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		log.SetOutput(io.MultiWriter(os.Stdout, f))
		log.SetFlags(log.LstdFlags | log.LUTC)
		log.Print("Watch started for ", *watch)
	}
	if *once || *crash || *resume || *watch > 0 {
		end := time.Now().Add(*watch)
		for {
			ctx, err := begin(*resume, *crash)
			if err != nil {
				log.Fatal(err)
			}
			log.Printf("Run %s using %s", state.ID, state.Engine)
			if err = run(ctx); err != nil {
				if *crash && state.Status == "Interrupted" {
					fmt.Println("Interrupted after inspection. Use -resume.")
					return
				}
				log.Fatal(err)
			}
			if *resume || time.Now().After(end) {
				log.Print("Finished")
				return
			}
			time.Sleep(min(time.Minute*10, time.Until(end)))
		}
	}
	bindHost := "127.0.0.1"
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		bindHost = "0.0.0.0"
	}
	l, err := net.Listen("tcp4", net.JoinHostPort(bindHost, "0"))
	if err != nil {
		log.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	url := "http://127.0.0.1:" + fmt.Sprint(port)
	if bindHost == "0.0.0.0" {
		url = "http://localhost:" + fmt.Sprint(port)
	}
	fmt.Println("NightProof  " + url)
	if !*noBrowser {
		tool := "xdg-open"
		args := []string{url}
		if runtime.GOOS == "darwin" {
			tool = "open"
		} else if runtime.GOOS == "windows" {
			tool = "rundll32.exe"
			args = []string{"url.dll,FileProtocolHandler", url}
		} else if os.Getenv("WSL_DISTRO_NAME") != "" {
			tool = "explorer.exe"
		}
		cmd := exec.Command(tool, args...)
		if cmd.Start() == nil {
			go cmd.Wait()
		}
	}
	srv := http.Server{Handler: http.HandlerFunc(handle), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.Serve(l))
}
