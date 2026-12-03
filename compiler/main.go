package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

type compileRequest struct {
	Source         string `json:"source"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

type compileResponse struct {
	Success   bool   `json:"success"`
	PDFBase64 string `json:"pdf_base64,omitempty"`
	Log       string `json:"log"`
	Error     string `json:"error,omitempty"`
}

type compilerServer struct {
	sem            chan struct{}
	defaultTimeout time.Duration
	maxSourceBytes int
	latexBin       string
}

func envInt(key string, fallback int) int {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(val)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func newCompilerServer() *compilerServer {
	maxConcurrent := envInt("MAX_CONCURRENT_COMPILES", 4)
	timeoutSec := envInt("COMPILE_TIMEOUT_SECONDS", 15)
	maxBytes := envInt("MAX_SOURCE_BYTES", 524288)
	bin := os.Getenv("LATEX_BIN")
	if bin == "" {
		bin = "pdflatex"
	}
	return &compilerServer{
		sem:            make(chan struct{}, maxConcurrent),
		defaultTimeout: time.Duration(timeoutSec) * time.Second,
		maxSourceBytes: maxBytes,
		latexBin:       bin,
	}
}

func (s *compilerServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func (s *compilerServer) handleCompile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, int64(s.maxSourceBytes+4096))
	var req compileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, compileResponse{
			Success: false,
			Error:   "invalid compile request payload",
		})
		return
	}

	if len(req.Source) == 0 {
		writeJSON(w, http.StatusBadRequest, compileResponse{
			Success: false,
			Error:   "source cannot be empty",
		})
		return
	}
	if len(req.Source) > s.maxSourceBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, compileResponse{
			Success: false,
			Error:   fmt.Sprintf("source exceeds %d bytes limit", s.maxSourceBytes),
		})
		return
	}

	timeout := s.defaultTimeout
	if req.TimeoutSeconds > 0 && req.TimeoutSeconds <= 30 {
		timeout = time.Duration(req.TimeoutSeconds) * time.Second
	}

	// Acquire worker slot with request context awareness.
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	case <-r.Context().Done():
		writeJSON(w, http.StatusServiceUnavailable, compileResponse{
			Success: false,
			Error:   "compile request cancelled while waiting for worker",
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	resp := s.runCompile(ctx, req.Source)
	writeJSON(w, http.StatusOK, resp)
}

func (s *compilerServer) runCompile(ctx context.Context, source string) compileResponse {
	jobDir, err := os.MkdirTemp("", "openlatex-job-")
	if err != nil {
		return compileResponse{Success: false, Error: "failed to create isolated job directory"}
	}
	defer os.RemoveAll(jobDir)

	texPath := filepath.Join(jobDir, "main.tex")
	if err := os.WriteFile(texPath, []byte(source), 0600); err != nil {
		return compileResponse{Success: false, Error: "failed to write source file"}
	}

	var stdout, stderr bytes.Buffer
	// Use relative paths ("." and "main.tex") with cmd.Dir = jobDir so TeX's
	// paranoid mode (openin_any=p / openout_any=p) allows the job's own files
	// while still blocking absolute paths like \input{/etc/passwd}.
	cmd := exec.Command(
		s.latexBin,
		"-no-shell-escape",
		"-interaction=nonstopmode",
		"-halt-on-error",
		"-output-directory", ".",
		"main.tex",
	)
	cmd.Dir = jobDir
	cmd.Env = []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=" + jobDir,
		"TEXMFVAR=" + jobDir,
		"TEXMFCONFIG=" + jobDir,
		"openout_any=p",
		"openin_any=p",
	}
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	configureProcAttr(cmd)

	if err := cmd.Start(); err != nil {
		return compileResponse{
			Success: false,
			Log:     stdout.String() + stderr.String(),
			Error:   "failed to start LaTeX compiler",
		}
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	var runErr error
	select {
	case runErr = <-done:
	case <-ctx.Done():
		killProcessGroup(cmd)
		<-done
		runErr = ctx.Err()
	}

	logText := readLogFile(filepath.Join(jobDir, "main.log"), stdout.String()+stderr.String())

	if runErr != nil {
		errMsg := "LaTeX compilation failed"
		if errors.Is(runErr, context.DeadlineExceeded) {
			errMsg = "LaTeX compilation timed out"
		}
		return compileResponse{
			Success: false,
			Log:     logText,
			Error:   errMsg,
		}
	}

	pdfBytes, err := os.ReadFile(filepath.Join(jobDir, "main.pdf"))
	if err != nil {
		return compileResponse{
			Success: false,
			Log:     logText,
			Error:   "PDF output was not generated",
		}
	}

	return compileResponse{
		Success:   true,
		PDFBase64: base64.StdEncoding.EncodeToString(pdfBytes),
		Log:       logText,
	}
}

func readLogFile(path, fallback string) string {
	const maxLogBytes = 256 * 1024
	data, err := os.ReadFile(path)
	if err != nil {
		if len(fallback) > maxLogBytes {
			return fallback[:maxLogBytes]
		}
		return fallback
	}
	if len(data) > maxLogBytes {
		return string(data[:maxLogBytes])
	}
	return string(data)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	healthcheck := flag.Bool("healthcheck", false, "run healthcheck against local compiler server")
	flag.Parse()

	port := os.Getenv("COMPILER_PORT")
	if port == "" {
		port = "8081"
	}

	if *healthcheck {
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://127.0.0.1:" + port + "/health")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		os.Exit(0)
	}

	srv := newCompilerServer()
	mux := http.NewServeMux()
	mux.HandleFunc("/health", srv.handleHealth)
	mux.HandleFunc("/compile", srv.handleCompile)

	httpSrv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      40 * time.Second,
	}

	log.Printf("LaTeX compiler service listening on :%s", port)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("compiler server error: %v", err)
	}
}
