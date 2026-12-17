package runner

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLoadHTTP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, `{"id":"remote","args":["--profile","remote"]}`)
	}))
	defer server.Close()
	jobs, err := Load(context.Background(), server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 {
		t.Fatalf("got %d jobs", len(jobs))
	}
	if jobs[0].ID != "remote" || len(jobs[0].Args) != 2 {
		t.Fatalf("unexpected job: %+v", jobs[0])
	}
}
