package runner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxLineBytes = 1 << 20
	maxBodyBytes = 32 << 20
)

type Job struct {
	ID    string            `json:"id,omitempty"`
	Args  []string          `json:"args,omitempty"`
	Env   map[string]string `json:"env,omitempty"`
	Stdin string            `json:"stdin,omitempty"`
}

type Result struct {
	Index      int    `json:"index"`
	ID         string `json:"id,omitempty"`
	ExitCode   int    `json:"exit_code"`
	Stdout     string `json:"stdout,omitempty"`
	Stderr     string `json:"stderr,omitempty"`
	Error      string `json:"error,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}

type Options struct {
	Command     []string
	Concurrency int
	Timeout     time.Duration
}

func Run(ctx context.Context, jobs []Job, opts Options) []Result {
	if opts.Concurrency < 1 {
		opts.Concurrency = 1
	}
	results := make([]Result, len(jobs))
	sem := make(chan struct{}, opts.Concurrency)
	var wg sync.WaitGroup
	for i := range jobs {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[index] = Result{Index: index, ID: jobs[index].ID, ExitCode: -1, Error: ctx.Err().Error()}
				return
			}
			results[index] = runOne(ctx, index, jobs[index], opts)
		}(i)
	}
	wg.Wait()
	return results
}

func runOne(ctx context.Context, index int, job Job, opts Options) Result {
	start := time.Now()
	result := Result{Index: index, ID: job.ID}
	if len(opts.Command) == 0 {
		result.ExitCode = -1
		result.Error = "empty command"
		return result
	}
	runCtx := ctx
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	args := append(append([]string{}, opts.Command[1:]...), job.Args...)
	cmd := exec.CommandContext(runCtx, opts.Command[0], args...)
	cmd.Env = mergeEnv(job.Env)
	if job.Stdin != "" {
		cmd.Stdin = strings.NewReader(job.Stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	result.Stdout = stdout.String()
	result.Stderr = stderr.String()
	result.DurationMS = time.Since(start).Milliseconds()
	if err == nil {
		return result
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		result.ExitCode = exitErr.ExitCode()
	} else {
		result.ExitCode = -1
		result.Error = err.Error()
	}
	if runCtx.Err() != nil {
		result.Error = runCtx.Err().Error()
	}
	return result
}

func mergeEnv(extra map[string]string) []string {
	env := make(map[string]string)
	for _, item := range os.Environ() {
		key, value, ok := strings.Cut(item, "=")
		if ok {
			env[key] = value
		}
	}
	for key, value := range extra {
		env[key] = value
	}
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	merged := make([]string, 0, len(keys))
	for _, key := range keys {
		merged = append(merged, key+"="+env[key])
	}
	return merged
}

func Load(ctx context.Context, source string, client *http.Client) ([]Job, error) {
	body, closeBody, err := openSource(ctx, source, client)
	if err != nil {
		return nil, err
	}
	defer closeBody()
	return decodeJobs(body)
}

func openSource(ctx context.Context, source string, client *http.Client) (io.ReadCloser, func(), error) {
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		if client == nil {
			client = http.DefaultClient
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
		if err != nil {
			return nil, nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			return nil, nil, fmt.Errorf("fetch %s: %s", source, resp.Status)
		}
		return io.NopCloser(io.LimitReader(resp.Body, maxBodyBytes)), func() { _ = resp.Body.Close() }, nil
	}
	file, err := os.Open(source)
	if err != nil {
		return nil, nil, err
	}
	return file, func() { _ = file.Close() }, nil
}

func decodeJobs(reader io.Reader) ([]Job, error) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), maxLineBytes)
	var jobs []Job
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}
		var job Job
		decoder := json.NewDecoder(strings.NewReader(text))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&job); err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		jobs = append(jobs, job)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return jobs, nil
}
