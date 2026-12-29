package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// The answers in testdata/python-answers.jsonl were given by Beautiful Soup itself, see
// tools/match.py. So this test does not depend on how its tests were translated.
func TestSameAnswersAsPython(t *testing.T) {
	f, err := os.Open("../../testdata/python-answers.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	questions := 0
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<24)
	for lines.Scan() {
		var page map[string]json.RawMessage
		if err := json.Unmarshal(lines.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		var asked []map[string]json.RawMessage
		if err := json.Unmarshal(page["asked"], &asked); err != nil {
			t.Fatal(err)
		}
		delete(page, "asked")
		for _, q := range asked {
			questions++
			want := `{"result":` + string(q["want"]) + `}`
			if string(q["want"]) == "null" { // Python refuses the selector
				want = `{"error":"selector"}`
			}
			delete(q, "want")
			short, _ := json.Marshal(q)
			for k, v := range page {
				q[k] = v
			}
			request, _ := json.Marshal(q)
			var out bytes.Buffer
			if err := write(&out, answer(request)); err != nil {
				t.Fatal(err)
			}
			got := out.Bytes()
			var a, b map[string]any
			if json.Unmarshal(got, &a) != nil || json.Unmarshal([]byte(want), &b) != nil {
				t.Fatalf("not JSON: %s", got)
			}
			delete(a, "encoding")
			if !reflect.DeepEqual(a, b) {
				t.Errorf("%s on %.200s\n got %.300s\nwant %.300s", short, page["markup"], got, want)
			}
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	if questions < 1800 {
		t.Errorf("only %d questions", questions)
	}
}
