package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hefox856/jsonl-batch-run/internal/runner"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	path, command, concurrency, timeout, err := parseArgs(args)
	if err != nil {
		return err
	}
	jobs, err := runner.Load(context.Background(), path, http.DefaultClient)
	if err != nil {
		return err
	}
	results := runner.Run(context.Background(), jobs, runner.Options{
		Command:     command,
		Concurrency: concurrency,
		Timeout:     timeout,
	})
	enc := json.NewEncoder(os.Stdout)
	failed := 0
	for _, result := range results {
		if err := enc.Encode(result); err != nil {
			return err
		}
		if result.ExitCode != 0 {
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d job(s) failed", failed)
	}
	return nil
}

func parseArgs(args []string) (string, []string, int, time.Duration, error) {
	sep := -1
	for i, arg := range args {
		if arg == "--" {
			sep = i
			break
		}
	}
	if sep < 0 {
		return "", nil, 0, 0, errors.New("missing -- before command")
	}
	var path string
	concurrency := 1
	var timeout time.Duration
	for i := 0; i < sep; i++ {
		arg := args[i]
		switch {
		case arg == "--concurrency":
			if i+1 >= sep {
				return "", nil, 0, 0, errors.New("missing concurrency value")
			}
			i++
			value, err := strconv.Atoi(args[i])
			if err != nil || value < 1 {
				return "", nil, 0, 0, errors.New("concurrency must be a positive integer")
			}
			concurrency = value
		case strings.HasPrefix(arg, "--concurrency="):
			value, err := strconv.Atoi(strings.TrimPrefix(arg, "--concurrency="))
			if err != nil || value < 1 {
				return "", nil, 0, 0, errors.New("concurrency must be a positive integer")
			}
			concurrency = value
		case arg == "--timeout":
			if i+1 >= sep {
				return "", nil, 0, 0, errors.New("missing timeout value")
			}
			i++
			value, err := time.ParseDuration(args[i])
			if err != nil || value < 0 {
				return "", nil, 0, 0, errors.New("timeout must be a non-negative duration")
			}
			timeout = value
		case strings.HasPrefix(arg, "--timeout="):
			value, err := time.ParseDuration(strings.TrimPrefix(arg, "--timeout="))
			if err != nil || value < 0 {
				return "", nil, 0, 0, errors.New("timeout must be a non-negative duration")
			}
			timeout = value
		case strings.HasPrefix(arg, "-"):
			return "", nil, 0, 0, fmt.Errorf("unknown flag %s", arg)
		default:
			if path != "" {
				return "", nil, 0, 0, errors.New("expected one JSONL path")
			}
			path = arg
		}
	}
	if path == "" {
		return "", nil, 0, 0, errors.New("missing JSONL path")
	}
	command := args[sep+1:]
	if len(command) == 0 {
		return "", nil, 0, 0, errors.New("missing command")
	}
	return path, command, concurrency, timeout, nil
}
