// Command compare runs the Python originals and this project for real and writes
// COMPARISON.md: the tests that each of them passes, every difference in their
// answers, and how fast they are.
//
//	go run ./compare
//
// It must be started in the folder of the project and needs go, and python3 with
// pytest. The originals come from the folder originals. They are unpacked to a
// temporary folder, so nothing gets installed.
//
// The questions are in cases.json. Both sides get the same ones: the original
// through original.py and this project through the command in the folder ours.
// Each difference needs a reason in differences.tsv, or this command fails.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync"
)

const (
	reportFile      = "COMPARISON.md"
	testData        = "testdata/html5lib-tests"
	casesFile       = "compare/cases.json"
	differencesFile = "compare/differences.tsv"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "compare:", err)
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	if _, err := os.Stat("compare/original.py"); err != nil {
		return errors.New("start this in the folder of the project: go run ./compare")
	}
	temp, err := os.MkdirTemp("", "soup-compare-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)

	var r report
	if r.leftOut, err = readLeftOut("leftout"); err != nil {
		return err
	}
	cases, err := readCases(casesFile)
	if err != nil {
		return err
	}
	reasons, err := readTable(differencesFile)
	if err != nil {
		return err
	}
	fmt.Println("Unpacking the originals")
	folder := filepath.Join(temp, "originals")
	if err := unpackAll("originals", folder); err != nil {
		return err
	}
	theirs := program{"python3", "-I", "compare/original.py", folder}
	ours := program{filepath.Join(temp, "ours")}

	fmt.Println("Running the tests of both")
	err = together(
		func() error { return theirs.with("engine", testData).json(ctx, &r.engine) },
		func() error { return theirs.with("tests").json(ctx, &r.library) },
		func() error { return theirs.with("versions").json(ctx, &r.versions) },
		func() (err error) { r.ours, err = goTest(ctx); return err },
		func() error {
			_, err := program{"go", "build", "-o", ours[0], "./compare/ours"}.output(ctx, nil)
			return err
		},
	)
	if err != nil {
		return err
	}
	if err := r.checkLeftOut(); err != nil {
		return err
	}

	fmt.Println("Asking both the same questions")
	if r.answers, err = compareAnswers(ctx, cases, reasons, theirs.with("answers"), ours); err != nil {
		return err
	}
	// Nothing else may run now.
	fmt.Println("Measuring the speed of both")
	if r.speed, err = compareSpeed(ctx, theirs.with("answers"), ours); err != nil {
		return err
	}

	if err := os.WriteFile(reportFile, []byte(r.markdown()), 0o644); err != nil {
		return err
	}
	fmt.Print("Wrote ", reportFile, "\n\n", r.summary())
	return r.problem()
}

// together runs all functions at the same time.
func together(functions ...func() error) error {
	errs := make([]error, len(functions))
	var wg sync.WaitGroup
	for i, f := range functions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = f()
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}

// program is a command with its arguments.
type program []string

func (p program) with(args ...string) program {
	return append(p[:len(p):len(p)], args...)
}

// output runs the program and returns what it prints.
func (p program) output(ctx context.Context, input []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, p[0], p[1:]...)
	var stderr bytes.Buffer
	cmd.Stdin, cmd.Stderr = bytes.NewReader(input), &stderr
	out, err := cmd.Output()
	if err != nil {
		message := stderr.Bytes()
		err = fmt.Errorf("%s: %w\n%s", cmd, err, message[max(0, len(message)-2000):])
	}
	return out, err
}
