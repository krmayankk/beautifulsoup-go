package main

import (
	"strings"
	"testing"
)

func TestServe(t *testing.T) {
	var in, want strings.Builder
	for _, c := range [][2]string{
		{`{"op":"tokenize","input":"<P b=1 a='&lt;' b=2>x\r\n&amp;<br/>","state":"Data state","last":null}`,
			`{"tokens":[["StartTag","p",{"b":"1","a":"\u003c"}],["Character","x\u000a\u0026"],["StartTag","br",{},true]]}`},
		{`{"op":"tokenize","input":"\ud800<a \udfff=\ud83d\ude00>","state":"Data state","last":null}`,
			`{"tokens":[["Character","\ud800"],["StartTag","a",{"\udfff":"\ud83d\ude00"}]]}`},
		{`{"op":"tokenize","input":"<b></TITLE ><!doctype>","state":"RCDATA state","last":"title"}`,
			`{"tokens":[["Character","\u003cb\u003e"],["EndTag","title"],["DOCTYPE",null,null,null,false]]}`},
		{`{"op":"tokenize","input":"","state":"CDATA section state","last":null}`, `{"tokens":[]}`},
		{`{"op":"tokenize","input":"","state":"No state"}`, `{"error":"unknown state \"No state\""}`},
		{`{"op":"tree","input":"<p>\ud800<!DOCTYPE a>","fragment":null,"scripting":false}`,
			`{"tree":"| <html>\u000a|   <head>\u000a|   <body>\u000a|     <p>\u000a|       \"\ud800\"\u000a"}`},
		{`{"op":"tree","input":"<g/><p>","fragment":"svg path","scripting":false}`,
			`{"tree":"| <svg g>\u000a| <p>\u000a"}`},
		{`{"op":"tree","input":"<noscript><b>","fragment":"div","scripting":true}`,
			`{"tree":"| <noscript>\u000a|   \"<b>\"\u000a"}`},
		{`{"op":"find","parser":"html.parser","markup":"<b>1</b><p class=\"a b\">\ud800<b>","at":null,"method":"find_all","name":["b",{"re":"^p"}],"attrs":{"class":null},"limit":1}`,
			`{"result":["\u003cb\u003e1\u003c/b\u003e"]}`},
		{`{"op":"find","parser":"html5lib","markup":"<p id=1>x<b>y","at":"b","method":"find_parent","attrs":{"id":1}}`,
			`{"result":["\u003cp id=\"1\"\u003ex\u003cb\u003ey\u003c/b\u003e\u003c/p\u003e"]}`},
		{`{"op":"find","parser":"html5lib","markup":"","method":"find","string":true}`, `{"result":[]}`},
		{`{"op":"walk","parser":"html.parser","markup":"<p>\ud800<b> x ","at":"p","method":"descendants"}`,
			`{"result":["\ud800","\u003cb\u003e"," x "]}`},
		{`{"op":"walk","parser":"html.parser","markup":"<p> <b> x ","at":null,"method":"stripped_strings"}`, `{"result":["x"]}`},
		{`{"op":"edit","parser":"html.parser","markup":"<p>1<b>2</b><i>3","at":"b","method":"replace_with","arg":{"move":"i"}}`,
			`{"result":"\u003cp\u003e1\u003ci\u003e3\u003c/i\u003e\u003c/p\u003e"}`},
		{`{"op":"edit","parser":"html.parser","markup":"<p>1","at":"p","method":"insert","index":1,"arg":{"text":"<"}}`,
			`{"result":"\u003cp\u003e1\u0026lt;\u003c/p\u003e"}`},
		{`{"op":"edit","parser":"html.parser","markup":"<p>","at":"b","method":"clear"}`, `{"error":"no tag \"b\""}`},
		{`{"op":"edit","parser":"html.parser","markup":"<p>","at":"p","method":"append"}`, `{"error":"append takes 1 arguments"}`},
		{`{"op":"walk","parser":"lxml","markup":"","method":"children"}`, `{"error":"soup: unknown parser \"lxml\""}`},
		{`{"op":"print","parser":"html.parser","markup":"<p>é &lt; ☃<br>","at":null,"method":"decode","formatter":"html5"}`,
			`{"encoding":null,"result":"\u003cp\u003e\u0026eacute; \u0026lt; \u2603\u003cbr\u003e\u003c/p\u003e"}`},
		{`{"op":"print","parser":"html5lib","markup_hex":"3c6d65746120636861727365743d6b6f69382d723e3c703ef0","at":"p","method":"encode","formatter":"minimal","encoding":"cp1251"}`,
			`{"encoding":"koi8-r","result":"3c703ecf3c2f703e"}`},
		{`{"op":"print","parser":"html.parser","markup_hex":"ff","at":null,"method":"prettify","formatter":"none"}`,
			`{"encoding":"windows-1252","result":"\u00ff\u000a"}`},
		{`{"op":"print","parser":"html.parser","markup":"<p> a <b>b","at":"p","method":"get_text","separator":"|","strip":true}`,
			`{"encoding":null,"result":"a|b"}`},
		{`{"op":"select","parser":"html.parser","markup":"<p>1<b>2</b><b>3</b>","at":"p","selector":":scope > b","limit":1}`,
			`{"result":["\u003cb\u003e2\u003c/b\u003e"]}`},
		{`{"op":"select","parser":"html5lib","markup":"<p>","selector":"p","limit":0}`, `{"result":["\u003cp\u003e\u003c/p\u003e"]}`},
		{`{"op":"select","parser":"html5lib","markup":"<p>","selector":"p >","limit":0}`, `{"error":"selector"}`},
		{`{"op":"time","parser":"html5lib","markup":"<p>","work":"rest"}`, `{"error":"unknown work \"rest\""}`},
		{`{"op":"dance"}`, `{"error":"unknown op \"dance\""}`},
		{`nonsense`, `{"error":"invalid character 'o' in literal null (expecting 'u')"}`},
	} {
		in.WriteString(c[0] + "\n")
		want.WriteString(c[1] + "\n")
	}
	var out strings.Builder
	if err := serve(strings.NewReader(strings.TrimSuffix(in.String(), "\n")), &out); err != nil {
		t.Fatal(err)
	}
	got, wanted := strings.Split(out.String(), "\n"), strings.Split(want.String(), "\n")
	if len(got) != len(wanted) {
		t.Fatalf("got %d lines, want %d:\n%s", len(got), len(wanted), out.String())
	}
	for i := range got {
		if got[i] != wanted[i] {
			t.Errorf("answer %d:\n got %s\nwant %s", i, got[i], wanted[i])
		}
	}
}

func TestMeasure(t *testing.T) {
	for _, work := range []string{"read", "select", "print"} {
		answer, err := measure([]byte(`{"parser":"html5lib","markup":"<p>x","work":"` + work + `","selector":"p","runs":3,"ms":1}`))
		if err != nil {
			t.Fatal(err)
		}
		if ms := answer.(map[string]float64)["ms"]; ms <= 0 || ms > 1000 {
			t.Errorf("%s takes %v ms", work, ms)
		}
	}
}
