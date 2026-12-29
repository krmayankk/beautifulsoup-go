package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// json runs the program and reads the JSON that it prints.
func (p program) json(ctx context.Context, v any) error {
	out, err := p.output(ctx, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(out, v)
}

// engineResult says for every case whether html5lib passes. The keys are the
// file and the number of the case in it, such as "test1.test/0".
type engineResult struct {
	Tokenizer map[string]bool
	Tree      map[string]bool
}

// libraryTest is one test of Beautiful Soup, or one variant of a test with
// parameters.
type libraryTest struct {
	File    string // such as "test_tree.py"
	Name    string // such as "TestFind::test_find_tag"
	Outcome string // "passed", "failed" or "skipped"
	Reason  string // why it was skipped
}

// goResults are the results of `go test`.
type goResults struct {
	passed map[string]bool // for every test that has finished
	known  map[string]string
}

// testPackages have the tests that the report counts: Beautiful Soup's in the
// library, and html5lib's in the engine. The others would only cost time, mostly
// for building the web client of the command when Go's build cache is empty.
var testPackages = []string{".", "./engine"}

// goTest runs the tests that the report counts. It is no error if tests fail.
// `go vet` is left to whoever changes the code, because it finds no failing tests.
func goTest(ctx context.Context) (goResults, error) {
	out, err := program{"go", "test", "-vet=off", "-count=1", "-json"}.with(testPackages...).output(ctx, nil)
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		return goResults{}, err
	}
	results, parseErr := readGoTest(out)
	if parseErr != nil {
		return results, parseErr
	}
	if len(results.passed) == 0 {
		return results, fmt.Errorf("go test ran no tests: %v", err)
	}
	return results, nil
}

func readGoTest(out []byte) (goResults, error) {
	r := goResults{map[string]bool{}, map[string]string{}}
	lines := bufio.NewScanner(bytes.NewReader(out))
	lines.Buffer(nil, 1<<26)
	for lines.Scan() {
		if !bytes.HasPrefix(lines.Bytes(), []byte("{")) {
			continue
		}
		var e struct{ Action, Test, Output string }
		if err := json.Unmarshal(lines.Bytes(), &e); err != nil {
			return r, err
		}
		switch e.Action {
		case "build-output":
			return r, fmt.Errorf("the tests do not compile: %s", e.Output)
		case "pass", "fail", "skip":
			if e.Test != "" {
				r.passed[e.Test] = e.Action == "pass"
			}
		case "output":
			// The engine's tests log this for a case in known-failures.txt.
			// `go test` is content with it, but it is no pass.
			if _, reason, ok := strings.Cut(e.Output, "known failure: "); ok {
				r.known[e.Test] = strings.TrimSpace(reason)
			}
		}
	}
	return r, lines.Err()
}

// passes says whether a test has run and passed.
func (r goResults) passes(test string) bool {
	return r.passed[test] && r.known[test] == ""
}

// variants returns the results of a test of Beautiful Soup, which has count
// variants. A test without parameters counts as one variant.
func (r goResults) variants(t libraryTest, count int) (passed int) {
	name := "Test_" + strings.TrimSuffix(strings.TrimPrefix(t.File, "test_"), ".py") + "/" + strings.Replace(t.Name, "::", "/", 1)
	if count == 1 && r.passes(name) {
		return 1
	}
	for i := range count {
		if r.passes(name + "/" + strconv.Itoa(i)) {
			passed++
		}
	}
	return passed
}

// readTable reads a file with a name, a tab and a reason in each line.
func readTable(file string) (map[string]string, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	table := map[string]string{}
	for line := range strings.Lines(string(b)) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, reason, _ := strings.Cut(line, "\t")
		if strings.TrimSpace(reason) == "" {
			return nil, fmt.Errorf("%s: no reason for %s", file, name)
		}
		if table[name] != "" {
			return nil, fmt.Errorf("%s: %s is there twice", file, name)
		}
		table[name] = reason
	}
	return table, nil
}

// readLeftOut returns the tests that were not translated and why. The keys are a
// file such as "test_tree.py" and the name of the test.
func readLeftOut(folder string) (map[string]map[string]string, error) {
	files, err := filepath.Glob(folder + "/*.tsv")
	if err != nil {
		return nil, err
	}
	leftOut := map[string]map[string]string{}
	for _, file := range files {
		table, err := readTable(file)
		if err != nil {
			return nil, err
		}
		leftOut[strings.TrimSuffix(filepath.Base(file), ".tsv")+".py"] = table
	}
	return leftOut, nil
}
