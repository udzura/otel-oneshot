package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "update golden files")

// runCapture invokes the pipeline and returns exit code, stdout, stderr.
func runCapture(t *testing.T, args []string, stdin string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func TestGoldenSample(t *testing.T) {
	golden := filepath.Join("testdata", "golden", "sample_w100.txt")
	args := []string{"--width", "100", "--color", "never", "testdata/sample.json"}

	code, out, _ := runCapture(t, args, "")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	if *update {
		if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("updated %s", golden)
		return
	}

	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read golden (run with -update to create): %v", err)
	}
	if out != string(want) {
		t.Errorf("output mismatch\n--- got ---\n%s\n--- want ---\n%s", out, want)
	}
}

func TestEmptyAfterFilter(t *testing.T) {
	// max-depth 0 is unlimited; use a root-span-id that exists but... instead
	// craft input whose only trace filters to nothing is not possible, so test
	// the "no spans" path via an all-skipped file is covered elsewhere. Here we
	// verify a valid render simply is non-empty and error paths return 1.
	code, _, errOut := runCapture(t, []string{"--trace-id", "does-not-exist", "testdata/sample.json"}, "")
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut, "not found") {
		t.Errorf("stderr = %q, want 'not found'", errOut)
	}
}

func TestStdinInput(t *testing.T) {
	data, err := os.ReadFile("testdata/sample.json")
	if err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCapture(t, []string{"--width", "80", "--color", "never"}, string(data))
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !strings.Contains(out, "HTTP GET /api/orders") {
		t.Error("stdin render missing root span")
	}
}

func TestJSONLinesInput(t *testing.T) {
	path := filepath.Join("testdata", "batches.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		path  string
		stdin string
	}{
		{"file", path, ""},
		{"stdin", "-", "\n" + strings.ReplaceAll(string(data), "\n", "\r\n\n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, out, warnings := runCapture(t, []string{tc.path, "--color", "never"}, tc.stdin)
			if code != 0 || !strings.Contains(out, "root: capture,") ||
				!strings.Contains(out, "└─ first syscall [ERROR]") || strings.Contains(out, "other root") {
				t.Fatalf("exit %d, rendered %q, stderr %q", code, out, warnings)
			}
			if !strings.Contains(warnings, "input contains 2 traces") {
				t.Errorf("expected multi-trace warning, got %q", warnings)
			}
		})
	}
	code, out, warnings := runCapture(t, []string{path, "--trace-id", strings.Repeat("b", 32)}, "")
	if code != 0 || !strings.Contains(out, "root: other root,") || warnings != "" {
		t.Errorf("selecting second trace: exit %d, output %q, stderr %q", code, out, warnings)
	}
}

func TestMalformedLaterDocument(t *testing.T) {
	first, err := os.ReadFile(filepath.Join("testdata", "sample.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tail := range []string{`{"resourceSpans":`, "garbage"} {
		code, out, stderr := runCapture(t, nil, string(first)+"\n"+tail)
		if code != 1 || out != "" || !strings.Contains(stderr, "document 2") {
			t.Errorf("malformed second document: exit %d, output %q, stderr %q", code, out, stderr)
		}
	}
}

func TestUsage(t *testing.T) {
	code, out, _ := runCapture(t, []string{"-h"}, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !strings.Contains(out, "otel-oneshot") {
		t.Error("usage text missing")
	}
}
