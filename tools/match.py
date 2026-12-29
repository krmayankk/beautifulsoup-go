"""Asks the Python originals and this project the same questions and compares the answers.

    python3 -I tools/match.py record          writes testdata/python-answers.jsonl
    python3 -I tools/match.py live URL...     compares both on websites

"record" runs Beautiful Soup's own tests, unchanged, and keeps the pages they read and
the searches they make on a whole page, if a question can hold them. It adds rare CSS
selectors on small pages. It writes down what Python answers, and compare/ours has a Go
test that wants the same answers. It needs pytest.
"""

import contextlib
import glob
import json
import os
import subprocess
import sys
import tempfile
import urllib.request
import warnings
import zipfile
import tarfile

ROOT = os.path.dirname(os.path.dirname(os.path.realpath(__file__)))
FOLDER = tempfile.TemporaryDirectory()
F = FOLDER.name
for archive in glob.glob(ROOT + "/originals/*"):
    if archive.endswith(".whl"):
        zipfile.ZipFile(archive).extractall(F)
    else:
        tarfile.open(archive).extractall(F, filter="data")
SOURCE = glob.glob(F + "/beautifulsoup4-*")[0]
sys.path[:0] = [SOURCE, glob.glob(F + "/html5lib-python-*")[0], F]
sys.dont_write_bytecode = True

import bs4
import soupsieve

# The two versions are known to differ on newer HTML rules, see COMPARISON.md.
SELECTORS_ON_SITES = ["a[href]", "h1, h2, h3", "div > a", "p:first-child", "li:nth-child(2n+1)", "img[alt]", '[class*="nav"]',
    "ul li a:not([class])", "div:has(> p)", 'a[href^="http"]', "table td", "meta[name]", "script", "p + p", "span ~ a",
    "body :is(h2,h3) a", "input, button", "[id]", "a:last-of-type", "div:empty"]

# Small pages, and selectors that are rare, odd or wrong.
PAGES = ['''<html lang="en"><head><meta http-equiv="content-language" content="fr"></head><body><p lang="de-DE">a</p><p lang="de-Latn-DE-1996">b</p><p lang="">c</p><p lang="EN-us">d<i>e</i></p><p>f</p><div lang="fr-Latn-FR"><b>g</b></div><p xml:lang="es">h</p></body></html>''',
'''<html><head><meta http-equiv="content-language" content="fr-CA"></head><body><p>a</p><p lang="zh-Hant">b</p></body></html>''',
'''<form id=f><input type=number min=1 max=5 value=3 id=a><input type=number min=1 max=5 value=9 id=b><input type=number min=1 id=c><input type=number value=x min=2 id=d><input type=date min=2020-01-01 max=2020-12-31 value=2020-02-30 id=e><input type=date min=2020-01-01 value=2019-01-01 id=g><input type=month min=2020-05 value=2020-04 id=h><input type=week min=2020-W05 max=2020-W53 value=2021-W01 id=i><input type=week value=2019-W53 min=2020-W01 id=i2><input type=time min=22:00 max=06:00 value=23:30 id=j><input type=time min=22:00 max=06:00 value=12:00 id=k><input type=datetime-local min=2020-01-01T10:00 value=2020-01-01T09:59 id=l><input type=range min=-1.5 max=2 value=-1.6 id=m><input type=time value=25:00 min=1:00 id=n><input type=time min=22:00 max=06:00 value=06:00 id=o><input type=number min=5 max=1 value=3 id=p></form>''',
'''<form><input type=radio name=r><input type=radio name=r><input type=radio name=s checked><input type=radio name=s><input type=checkbox checked id=c><input type=checkbox indeterminate id=d><progress></progress><progress value=1></progress><select><option>1<option selected>2</select><button>x</button><input type=submit><fieldset disabled><legend><input id=l></legend><input id=m><button></button></fieldset><input required><textarea readonly placeholder=q></textarea><input placeholder=z value=""><input placeholder=z value=v><p contenteditable>e</p><input type=image disabled></form><form><input type=submit><button type=submit></form><input type=radio name=r><a href=x>l</a><details open></details>''',
'''<div dir=rtl><p>a</p><p dir=auto>\u05d0b</p><p dir=auto>1 x \u05d0</p><bdi>\u0627</bdi><bdi>k</bdi><input type=text dir=auto value="\u05d0"><textarea dir=auto>\u0627 a</textarea><input type=tel><span dir=ltr><i>q</i></span></div><p dir=bogus>z</p><div dir=auto><script>\u05d0</script>abc</div>''',
'''<ul><li class="A b">1<li class=a>2<li ID=X>3<li data-x="a b-c">4</ul><p></p><p> </p><p><!--c--></p><p>t</p><svg viewBox="0"><g/><linearGradient id=q></linearGradient></svg><dl><dt>x<dd>y</dl><a\u00e9 title="q&quot;r">u</a\u00e9>''']
# A | stands for a space inside of a selector.
RARE = ''':lang(en) :lang(de) :lang('de-DE') :lang('*-DE') :lang('*-Latn') :lang(fr) :lang('') :lang(es) :lang(de,fr) p:lang(en-US) :not(:lang(en)) :lang('de-*-DE') :lang(zh) :lang('*') :lang(EN) b:lang(fr-FR) :lang('fr-CA')
:in-range :out-of-range input:not(:in-range) input:not(:out-of-range) :default :indeterminate :checked :disabled :enabled :required :optional :read-only :read-write :placeholder-shown :link :any-link :dir(rtl) :dir(ltr) input:dir(rtl) p:not(:dir(ltr)) :empty :root :only-child :only-of-type :is() :is(,p) :is(p,) :where() :not() :is(p,,b) :has() :has(>p) :has(+p,~a) :nth-child(2|of|p) :nth-last-child(-n+2) :nth-child(even|of|.a) :nth-of-type(3n-1) :nth-last-of-type(1) [class="a"|i] [class=A|s] [class~=b] [class^=""] [class*=""] [data-x$="-c"] [data-x|=a] [type=TEXT] [id=x] #X #x .A .a |p *|p svg|g lineargradient linearGradient [viewbox] :contains(1) :-soup-contains("t") :-soup-contains-own(1,2) \\70 a\\e9 a\u00e9 :nope p::before p{ > ,p p, p>>b :nth-child() :lang() [a [a=] li:nth-child(-2) :defined :scope>* html>body p:first-of-type *:last-child:not(p) p+p~p :not(p,li) :not(:has(*)) :paused :hover :focus :target :visited :host :current(p) :past'''.split()


def rare():
    for page in PAGES:
        for parser in ("html5lib", "html.parser"):
            for s in RARE:
                selector = s.replace("|of|", " of ").replace('"|i', '" i').replace("=A|s", "=A s")
                yield {"op": "select", "parser": parser, "selector": selector, "markup": page}


def recorded():
    import pytest

    seen, read = {}, {}

    def keep(q):
        seen.setdefault(json.dumps(q, sort_keys=True), q)

    begin = bs4.BeautifulSoup.__init__

    def init(self, markup="", features=None, *a, **k):
        begin(self, markup, features, *a, **k)
        parser = getattr(self.builder, "NAME", None)
        plain = (not a or len(a) == 1 and isinstance(a[0], type)) and all(
            v is None or name == "builder" and isinstance(v, type) for name, v in k.items())
        if parser in ("html5lib", "html.parser") and plain and isinstance(markup, (str, bytes)):
            m = {"markup": markup} if isinstance(markup, str) else {"markup_hex": markup.hex()}
            read[id(self)] = self, parser, m
            keep({"op": "print", "parser": parser, "method": "decode", **m})

    def watch(name, question):
        method = getattr(bs4.Tag, name)

        def run(self, *a, **k):
            found = method(self, *a, **k)
            _, parser, m = read.get(id(self), (None, None, {}))
            q = question(a, k) if "markup" in m else None
            if q and str(bs4.BeautifulSoup(m["markup"], parser)) == str(self):  # not changed since
                keep({**q, "parser": parser, **m})
            return found

        setattr(bs4.Tag, name, run)

    def select(a, k):
        if len(a) == 1 and not k and isinstance(a[0], str):
            return {"op": "select", "selector": a[0]}

    def find_all(a, k):
        if len(a) > 1 or set(k) - {"string", "id", "limit"} or not all(isinstance(x, (str, int)) for x in [*a, *k.values()]):
            return None
        q = {"op": "find", "method": "find_all"}
        if a:
            q["name"] = a[0]
        if "id" in k:
            q["attrs"] = {"id": k["id"]}
        return q | {key: k[key] for key in ("string", "limit") if key in k}

    bs4.BeautifulSoup.__init__ = init
    watch("select", select)
    watch("find_all", find_all)
    with contextlib.redirect_stdout(sys.stderr):
        pytest.main(["-q", "--no-header", "--tb=no", "-p", "no:cacheprovider", SOURCE + "/bs4/tests"])
    bs4.BeautifulSoup.__init__ = begin
    return list(seen.values())


def ask(questions):
    """Gives Python's answers, as compare/ours writes them."""
    warnings.simplefilter("ignore")
    last = page = None
    for q in questions:
        markup = q["markup"] if "markup" in q else bytes.fromhex(q["markup_hex"])
        if last != (markup, q["parser"]):
            last = markup, q["parser"]
            page = bs4.BeautifulSoup(*last)
        try:
            if q["op"] == "print":
                yield getattr(page, q["method"])()
            elif q["op"] == "select":
                yield [str(x) for x in page.select(q["selector"])]
            else:
                yield [str(x) for x in page.find_all(**{k: q[k] for k in ("name", "string", "limit", "attrs") if k in q})]
        except (soupsieve.SelectorSyntaxError, NotImplementedError):
            yield None


def record():
    pages = {}
    questions = recorded() + list(rare())
    for q, want in zip(questions, ask(questions)):
        page = {k: q.pop(k) for k in ("parser", "markup", "markup_hex") if k in q}
        pages.setdefault(json.dumps(page), []).append({**q, "want": want})
    with open(ROOT + "/testdata/python-answers.jsonl", "w") as f:
        for page, asked in pages.items():
            f.write(json.dumps({**json.loads(page), "asked": asked}) + "\n")
    print(len(questions), "answers written")


def live(addresses):
    ours = F + "/ours"
    subprocess.run(["go", "build", "-o", ours, "./compare/ours"], cwd=ROOT, check=True)
    for address in addresses:
        request = urllib.request.Request(address, headers={"User-Agent": "Mozilla/5.0"})
        try:
            raw = urllib.request.urlopen(request, timeout=20).read()
        except OSError as e:
            print(address, "could not be read:", e)
            continue
        try:
            page = {"markup": raw.decode().replace("\r\n", "\n")}
        except UnicodeDecodeError:
            page = {"markup_hex": raw.hex()}
        questions = [{"parser": parser, **page, **q} for parser in ("html5lib", "html.parser") for q in
            [{"op": "print", "method": m} for m in ("decode", "prettify")]
            + [{"op": "select", "selector": s} for s in SELECTORS_ON_SITES]
            + [{"op": "find", "method": "find_all", "name": n} for n in ("a", "p", "li", "title")]]
        lines = "".join(json.dumps(q) + "\n" for q in questions)
        answers = subprocess.run([ours], input=lines, capture_output=True, text=True, check=True).stdout.splitlines()
        same = sum(json.loads(a).get("result") == want for a, want in zip(answers, ask(questions), strict=True))
        print(address, same, "of", len(questions), "the same", flush=True)


if sys.argv[1:] == ["record"]:
    record()
elif sys.argv[1:2] == ["live"] and sys.argv[2:]:
    live(sys.argv[2:])
else:
    sys.exit(__doc__)
