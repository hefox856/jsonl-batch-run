package runner

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestDecodeJobs(t *testing.T) {
	input := `{"id":"a","args":["--profile","a"],"env":{"PROFILE":"a"}}
{"id":"b","stdin":"hello"}
`
	jobs, err := decodeJobs(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 2 {
		t.Fatalf("got %d jobs", len(jobs))
	}
	if jobs[0].ID != "a" || len(jobs[0].Args) != 2 || jobs[0].Env["PROFILE"] != "a" {
		t.Fatalf("unexpected first job: %+v", jobs[0])
	}
	if jobs[1].Stdin != "hello" {
		t.Fatalf("unexpected stdin: %q", jobs[1].Stdin)
	}
}

func TestRunPreservesOrder(t *testing.T) {
	command := []string{os.Args[0], "-test.run=TestHelperProcess", "--"}
	jobs := []Job{
		{ID: "first", Args: []string{"one"}, Env: map[string]string{"GO_WANT_HELPER_PROCESS": "1", "PROFILE": "first"}},
		{ID: "second", Args: []string{"two"}, Env: map[string]string{"GO_WANT_HELPER_PROCESS": "1", "PROFILE": "second"}},
	}
	results := Run(context.Background(), jobs, Options{Command: command, Concurrency: 2})
	if len(results) != 2 {
		t.Fatalf("got %d results", len(results))
	}
	for i, result := range results {
		if result.Index != i || result.ID != jobs[i].ID {
			t.Fatalf("result %d out of order: %+v", i, result)
		}
		if result.ExitCode != 0 {
			t.Fatalf("job %s failed: %+v", jobs[i].ID, result)
		}
		if !strings.Contains(result.Stdout, jobs[i].Env["PROFILE"]) {
			t.Fatalf("missing profile in %q", result.Stdout)
		}
		if !strings.Contains(result.Stdout, jobs[i].Args[0]) {
			t.Fatalf("missing arg in %q", result.Stdout)
		}
	}
}

func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	fmt.Println(os.Getenv("PROFILE"))
	fmt.Println(strings.Join(os.Args[1:], " "))
	os.Exit(0)
}
