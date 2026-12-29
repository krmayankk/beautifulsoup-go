// Command ours answers questions about HTML with this project's code, so that
// its answers can be compared with those of the Python originals.
//
// It reads one JSON request per line and writes one JSON answer per line, in
// the same order. A request that makes no sense is answered with
// {"error":"..."}.
//
//	{"op":"tokenize","input":"<p>","state":"Data state","last":null}
//	{"tokens":[["StartTag","p",{}]]}
//
//	{"op":"tree","input":"<p>","fragment":"div","scripting":false}
//	{"tree":"| <p>\n"}
//
// The other requests are about the library. They have the method names of
// Beautiful Soup, and results are written as Python's str writes them. "at" is
// the first tag with that name, or null for the whole page.
//
//	{"op":"find","parser":"html.parser","markup":"<p>x","at":null,"method":"find_all","name":"p","limit":2}
//	{"result":["<p>x</p>"]}
//
//	{"op":"walk","parser":"html.parser","markup":"<p>x","at":"p","method":"children"}
//	{"result":["x"]}
//
//	{"op":"edit","parser":"html.parser","markup":"<p>x","at":"p","method":"append","arg":{"tag":"b"}}
//	{"result":"<p>x<b></b></p>"}
//
// The page can also be bytes, as "markup_hex". The result of "encode" is
// hexadecimal too.
//
//	{"op":"print","parser":"html.parser","markup_hex":"3c703ec3a9","at":"p","method":"decode","formatter":"html"}
//	{"encoding":"utf-8","result":"<p>&eacute;</p>"}
//
// "select" answers with what a CSS selector finds, or with the error "selector"
// if the selector is not valid.
//
//	{"op":"select","parser":"html.parser","markup":"<p>x<p>y","at":null,"selector":"p","limit":1}
//	{"result":["<p>x</p>"]}
//
// "time" answers with how many milliseconds it takes to "read", "select" from or
// "print" a page. It is the median of at least "runs" times and "ms" milliseconds.
//
//	{"op":"time","parser":"html.parser","markup":"<p>x","work":"select","selector":"p","runs":5,"ms":100}
//	{"ms":0.0012}
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// ops holds the function that answers each kind of request. It gets the whole
// request and returns a streamer or something that encoding/json can write.
var ops = map[string]func(request []byte) (any, error){
	"tokenize": tokenize,
	"tree":     tree,
	"find":     find,
	"walk":     walk,
	"edit":     edit,
	"print":    print,
	"select":   selectCSS,
	"time":     measure,
}

func main() {
	if err := serve(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "ours:", err)
		os.Exit(1)
	}
}

func serve(r io.Reader, w io.Writer) error {
	in := bufio.NewReaderSize(r, 1<<16)
	out := bufio.NewWriter(w)
	for {
		line, err := in.ReadBytes('\n')
		if len(line) > 0 {
			if err := write(out, answer(line)); err != nil {
				return err
			}
			out.WriteByte('\n') // Flush reports any error
		}
		if in.Buffered() == 0 || err != nil {
			if err := out.Flush(); err != nil {
				return err
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// streamer is an answer that can be too long to build in memory.
type streamer interface {
	writeJSON(w io.Writer) error
}

func write(w io.Writer, answer any) error {
	if s, ok := answer.(streamer); ok {
		return s.writeJSON(w)
	}
	b, err := json.Marshal(answer)
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

func answer(line []byte) any {
	var request struct {
		Op string `json:"op"`
	}
	if err := json.Unmarshal(line, &request); err != nil {
		return failure(err)
	}
	op, ok := ops[request.Op]
	if !ok {
		return failure(fmt.Errorf("unknown op %q", request.Op))
	}
	result, err := op(line)
	if err != nil {
		return failure(err)
	}
	return result
}

func failure(err error) any { return map[string]string{"error": err.Error()} }
