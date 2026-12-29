"""Runs the Python originals for the comparison. compare/main.go starts it as

    python3 -I original.py FOLDER engine TESTS   html5lib on html5lib-tests
    python3 -I original.py FOLDER tests          Beautiful Soup's own tests
    python3 -I original.py FOLDER answers        questions, one per line of input
    python3 -I original.py FOLDER versions       what is running here

FOLDER is where the archives in originals/ were unpacked. The answers have the
format of those of compare/ours.
"""

import contextlib
import glob
import json
import os
import re
import statistics
import sys
import time
import warnings

FOLDER = os.path.realpath(sys.argv[1])
SOURCES = [glob.glob(os.path.join(FOLDER, name))[0] for name in ("beautifulsoup4-*", "html5lib-python-*")]
sys.path[:0] = SOURCES + [FOLDER]


def engine(tests):
    """Says for every case whether html5lib passes, judged by its own test code."""
    import xml.etree.ElementTree as ElementTree

    from html5lib import html5parser, treebuilders
    from html5lib.tests import support, tokenizer, tree_construction

    def tokenizes(case):
        for state in case.get("initialStates", ["Data state"]):
            parser = tokenizer.TokenizerTestParser(tokenizer.capitalize(state), case.get("lastStartTag"))
            received = tokenizer.normalizeTokens(parser.parse(case["input"]))
            # tokensMatch changes the tokens it gets.
            expected = json.loads(json.dumps(case["output"]))
            if not tokenizer.tokensMatch(expected, received, False, True):
                return False
        return True

    builder = treebuilders.getTreeBuilder("etree", ElementTree, fullTree=True)

    def builds(case):
        parser = html5parser.HTMLParser(tree=builder)
        scripting = "script-on" in case
        if case["document-fragment"]:
            page = parser.parseFragment(case["data"], case["document-fragment"], scripting=scripting)
        else:
            page = parser.parse(case["data"], scripting=scripting)
        expected = support.convertExpected(case["document"])
        expected = tree_construction.namespaceExpected(r"\1<html \2>", expected)
        return tree_construction.convertTreeDump(parser.tree.testSerializer(page)) == expected

    def passes(check, case):
        try:
            return check(case)
        except Exception:  # html5lib crashes on some cases
            return False

    result = {"tokenizer": {}, "tree": {}}
    for file in sorted(glob.glob(os.path.join(tests, "tokenizer", "*.test"))):
        with open(file, encoding="utf-8") as f:
            cases = json.load(f).get("tests", [])
        for i, case in enumerate(cases):
            if "doubleEscaped" in case:
                case = tokenizer.unescape(case)
            result["tokenizer"][f"{os.path.basename(file)}/{i}"] = passes(tokenizes, case)
    folder = os.path.join(tests, "tree-construction")
    for file in sorted(glob.glob(os.path.join(folder, "**", "*.dat"), recursive=True)):
        name = os.path.relpath(file, folder).replace(os.sep, "/")
        for i, case in enumerate(support.TestData(file, "data")):
            result["tree"][f"{name}/{i}"] = passes(builds, case)
    print(json.dumps(result))


class Recorder:
    """A plugin for pytest that keeps the outcome of every test."""

    def __init__(self):
        self.tests = {}

    def pytest_runtest_logreport(self, report):
        test = self.tests.setdefault(report.nodeid, {"outcome": "passed", "reason": ""})
        if report.failed:
            test["outcome"] = "failed"
        elif report.skipped and test["outcome"] == "passed":
            test["outcome"] = "skipped"
            if isinstance(report.longrepr, tuple):
                test["reason"] = report.longrepr[2].removeprefix("Skipped: ")


def tests():
    import pytest

    recorder = Recorder()
    folder = os.path.join(SOURCES[0], "bs4", "tests")
    with contextlib.redirect_stdout(sys.stderr):
        code = pytest.main(["-q", "-p", "no:cacheprovider", folder], plugins=[recorder])
    if code not in (0, 1):  # 1 means that tests failed
        sys.exit(f"pytest stopped with {code!r}")
    result = []
    for node, test in recorder.tests.items():
        path, cls, name = node.split("[")[0].split("::")
        result.append({"file": os.path.basename(path), "name": f"{cls}::{name}", **test})
    print(json.dumps(result))


def answers():
    warnings.simplefilter("ignore")
    pages = {}

    def read(q):
        key = q["markup"], q["parser"]
        if key not in pages:
            pages[key] = bs4.BeautifulSoup(*key)
        return pages[key]

    def value(x):
        return re.compile(x["re"]) if isinstance(x, dict) else x

    def results(found):
        if found is None:
            found = []
        elif isinstance(found, bs4.element.PageElement):
            found = [found]
        return {"result": [str(x) for x in found]}

    def select(q):
        at = read(q)
        if q.get("at"):
            at = at.find(q["at"])
        try:
            return results(at.select(q["selector"], limit=q.get("limit", 0)))
        except soupsieve.SelectorSyntaxError:
            return {"error": "selector"}

    def find(q):
        at = read(q)
        if q.get("at"):
            at = at.find(q["at"])
        args = {key: value(q[key]) for key in ("name", "string", "limit", "recursive") if key in q}
        if "attrs" in q:
            args["attrs"] = {key: value(x) for key, x in q["attrs"].items()}
        return results(getattr(at, q["method"])(**args))

    def measure(q):
        page = None if q["work"] == "read" else read(q)
        work = {
            "read": lambda: bs4.BeautifulSoup(q["markup"], q["parser"]),
            "select": lambda: page.select(q["selector"]),
            "print": lambda: str(page),
        }[q["work"]]
        # The same rule as in compare/ours/time.go.
        times = []
        while len(times) < q["runs"] or sum(times) * 1000 < q["ms"]:
            start = time.perf_counter()
            work()
            times.append(time.perf_counter() - start)
        return {"ms": statistics.median(times) * 1000}

    ops = {"select": select, "find": find, "time": measure}
    for line in sys.stdin.buffer:
        q = json.loads(line)
        try:
            answer = ops[q["op"]](q)
        except Exception as e:
            answer = {"error": f"{type(e).__name__}: {e}"}
        print(json.dumps(answer))


def versions():
    import platform

    print(json.dumps({
        "python": platform.python_version(),
        "beautifulsoup": bs4.__version__,
        "html5lib": html5lib.__version__,
        "soupsieve": soupsieve.__version__,
    }))


if __name__ == "__main__":
    import bs4
    import html5lib
    import soupsieve

    for module in (bs4, html5lib, soupsieve):
        if not os.path.realpath(module.__file__).startswith(FOLDER + os.sep):
            sys.exit(f"{module.__name__} comes from {module.__file__}, not from originals/")
    {"engine": engine, "tests": tests, "answers": answers, "versions": versions}[sys.argv[2]](*sys.argv[3:])
