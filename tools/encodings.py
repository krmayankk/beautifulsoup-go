"""Writes internal/charset/tables.go: the tables of text encodings and their
names, taken from the codecs of Python and from the package webencodings.

Run it in the folder of the project, with Python 3.13:

    python3 -I tools/encodings.py originals/webencodings-0.6.1-py3-none-any.whl
"""

import codecs
import re
import runpy
import subprocess
import sys
import tempfile
import unicodedata
import zipfile
from encodings.aliases import aliases
from html.entities import html5, name2codepoint

OUTPUT = "internal/charset/tables.go"

# Every encoding of Python that turns one byte into one character.
SINGLE = """cp037 cp1006 cp1026 cp1125 cp1140 cp1250 cp1251 cp1252 cp1253 cp1254
cp1255 cp1256 cp1257 cp1258 cp273 cp424 cp437 cp500 cp720 cp737 cp775 cp850 cp852
cp855 cp856 cp857 cp858 cp860 cp861 cp862 cp863 cp864 cp865 cp866 cp869 cp874 cp875
hp_roman8 iso8859_1 iso8859_2 iso8859_3 iso8859_4 iso8859_5 iso8859_6 iso8859_7
iso8859_8 iso8859_9 iso8859_10 iso8859_11 iso8859_13 iso8859_14 iso8859_15 iso8859_16
koi8_r koi8_t koi8_u kz1048 mac_arabic mac_croatian mac_cyrillic mac_farsi mac_greek
mac_iceland mac_latin2 mac_roman mac_romanian mac_turkish palmos ptcp154 tis_620
ascii""".split()

# Encodings for Chinese, Japanese and Korean. One character is up to three bytes
# in a table. The four bytes of gb18030 are in ranges.
MULTI = "big5 big5hkscs cp932 cp949 cp950 euc_jp euc_kr gb2312 gbk gb18030 shift_jis".split()

# Encodings that need no table. The Go code has functions for them.
OTHER = """utf_8 utf_8_sig utf_16 utf_16_le utf_16_be utf_32 utf_32_le utf_32_be
latin_1 iso2022_jp punycode unicode_escape raw_unicode_escape""".split()

NONE = "\ufffd"  # stands for bytes that mean nothing
CHARACTERS = [chr(n) for n in range(0x110000) if not 0xD800 <= n < 0xE000]


def decode(data, name):
    try:
        return data.decode(name)
    except UnicodeDecodeError:
        return None


def encode(text, name):
    try:
        return text.encode(name)
    except UnicodeEncodeError:
        return None


def writable(name):
    """Returns the characters that can be written, and some that cannot."""
    for i in range(0, len(CHARACTERS), 1024):
        some = CHARACTERS[i : i + 1024]
        if "".join(some).encode(name, "ignore"):
            yield from some


def quote(text):
    """Returns a Go string. Only what is safe to look at is written as it is."""
    out = []
    for c in text:
        n = ord(c)
        if c in '"\\':
            out.append("\\" + c)
        elif 0x20 <= n < 0x7F or (
            n > 0x7F
            and unicodedata.category(c)[0] in "LNPS"
            and unicodedata.bidirectional(c) in ("L", "ON", "EN", "ET")
        ):
            out.append(c)
        elif n < 0x10000:
            out.append("\\u%04x" % n)
        else:
            out.append("\\U%08x" % n)
    return '"%s"' % "".join(out)


def exceptions(name, reverse):
    """Returns the characters that are not written as they are read."""
    lines = []
    for c in writable(name):
        got, usual = encode(c, name), reverse.get(c)
        if name == "gb18030" and got and len(got) == 4:
            assert usual is None
            continue
        if name == "euc_kr" and got and len(got) == 8:
            assert usual is None
            continue
        if got != usual:
            code = int.from_bytes(got, "big") if got else 0
            assert got is None or code, (name, c)
            lines.append("{0x%x, 0x%x}" % (ord(c), code))
    return lines


def write_exceptions(out, lines):
    if lines:
        out.append("\t\tdifferent: []pair{%s}," % ", ".join(lines))


def single(out):
    out.append("var singleTables = map[string]*singleTable{")
    for name in SINGLE:
        chars = "".join(decode(bytes([b]), name) or NONE for b in range(256))
        assert len(chars) == 256
        reverse = {}
        for b, c in enumerate(chars):
            if c != NONE:
                reverse[c] = bytes([b])
        shown = chars
        if chars[:128] == "".join(map(chr, range(128))):
            shown = chars[128:]
        out.append('\t"%s": {' % name)
        out.append("\t\tchars: %s," % quote(shown))
        write_exceptions(out, exceptions(name, reverse))
        out.append("\t},")
    out.append("}\n")


def multi(out):
    rows_seen = {}
    tables = []
    for name in MULTI:
        rows, pairs, reverse = [], [], {}

        def row(lead):
            texts = [decode(lead + bytes([b]), name) for b in range(256)]
            if not lead:
                texts[:128] = [None] * 128
            known = [b for b in range(256) if texts[b]]
            if not known:
                return
            chars = []
            for b in range(known[0], known[-1] + 1):
                code = lead + bytes([b])
                text = texts[b] or NONE
                if len(text) > 1:
                    pairs.append("{0x%s, %s}" % (code.hex(), quote(text)))
                    text = NONE
                elif text != NONE:
                    reverse.setdefault(text, code)
                chars.append(text)
            chars = "".join(chars)
            label = rows_seen.setdefault(chars, "row%d" % len(rows_seen))
            rows.append("{0x%x, 0x%02x, %s}" % (int.from_bytes(lead, "big"), known[0], label))

        row(b"")
        for lead in range(128, 256):
            if decode(bytes([lead]), name) is None:
                row(bytes([lead]))
        if name == "euc_jp":
            for second in range(128, 256):
                row(bytes([0x8F, second]))
        for c in range(128):
            assert decode(bytes([c]), name) == chr(c)
            reverse[chr(c)] = bytes([c])
        tables.append('\t"%s": {' % name)
        tables.append("\t\trows: []row{%s}," % ", ".join(rows))
        if pairs:
            tables.append("\t\tpairs: []textCode{%s}," % ", ".join(pairs))
        write_exceptions(tables, exceptions(name, reverse))
        tables.append("\t},")
    out.append("var multiTables = map[string]*multiTable{")
    out += tables
    out.append("}\n")
    out.append("const (")
    for chars, label in rows_seen.items():
        out.append("\t%s = %s" % (label, quote(chars)))
    out.append(")\n")


def linear(code):
    a, b, c, d = code
    return (((a - 0x81) * 10 + b - 0x30) * 126 + c - 0x81) * 10 + d - 0x30


def four_bytes(out):
    ranges = []
    for c in CHARACTERS:
        code = c.encode("gb18030")
        if len(code) != 4:
            continue
        assert code.decode("gb18030") == c
        n, char = linear(code), ord(c)
        last = ranges[-1] if ranges else None
        if last and last[0] + last[2] == n and last[1] + last[2] == char:
            last[2] += 1
        else:
            ranges.append([n, char, 1])
    ranges.sort()
    out.append("// gb18030Ranges are the characters that have four bytes in gb18030.")
    out.append("var gb18030Ranges = []codeRange{")
    for r in ranges:
        out.append("\t{%d, 0x%x, %d}," % tuple(r))
    out.append("}\n")


def jamo(out):
    out.append("// These are the last bytes of the parts of a Korean syllable that has eight")
    out.append("// bytes in euc_kr.")
    out.append("const (")
    base = 0xAC00
    for label, position, step, count in (("First", 3, 588, 19), ("Middle", 5, 28, 21), ("Last", 7, 1, 28)):
        found = []
        for i in range(count):
            for c in range(base, base + 11172):
                n = c - base
                part = {588: n // 588, 28: n // 28 % 21, 1: n % 28}[step]
                code = chr(c).encode("euc_kr")
                if part == i and len(code) == 8:
                    found.append(code[position])
                    break
            else:
                raise ValueError("no syllable for %s %d" % (label, i))
        out.append('\tjamo%s = "%s"' % (label, "".join("\\x%02x" % b for b in found)))
    out.append(")\n")


def names(out, wheel):
    known = set(SINGLE + MULTI + OTHER)
    out.append("// aliases are the other names that Python knows for an encoding.")
    out.append("var aliases = map[string]string{")
    for alias, name in sorted(aliases.items()):
        if name in known:
            out.append('\t"%s": "%s",' % (alias, name))
    out.append("}\n")

    with tempfile.TemporaryDirectory() as folder, zipfile.ZipFile(wheel) as z:
        labels = runpy.run_path(z.extract("webencodings/labels.py", folder))["LABELS"]
        source = z.read("webencodings/__init__.py").decode()
    python_names = dict(re.findall(r"^    '([\w-]+)': '([\w-]+)',$", source, re.M))
    assert python_names["shift_jis"] == "cp932"
    out.append("// webLabels are the names that a web page may use, with the name that the")
    out.append("// Encoding standard gives to the encoding.")
    out.append("var webLabels = map[string]string{")
    for label, name in sorted(labels.items()):
        out.append('\t"%s": "%s",' % (label, name))
    out.append("}\n")
    out.append("// webCodecs has the encodings of Python for the names of the Encoding")
    out.append("// standard, if they are not the same.")
    out.append("var webCodecs = map[string]string{")
    for name, python in sorted(python_names.items()):
        out.append('\t"%s": "%s",' % (name, python))
    out.append("}\n")
    for name in set(labels.values()) - {"replacement", "x-user-defined"}:
        name = codecs.lookup(python_names.get(name, name)).name.replace("-", "_")
        assert aliases.get(name, name) in known, name


def main():
    out = [
        "// Code generated by tools/encodings.py with Python %d.%d. DO NOT EDIT.\n"
        % sys.version_info[:2],
        "package charset\n",
    ]
    names(out, sys.argv[1])
    single(out)
    multi(out)
    four_bytes(out)
    jamo(out)
    old = [n for n, code in sorted(name2codepoint.items()) if html5[n + ";"] == chr(code)]
    assert set(name2codepoint) - set(old) == {"lang", "rang"}
    out.append("// oldEntityNames are the names for characters that HTML 4 already had, except")
    out.append("// lang and rang, which mean something else now.")
    out.append("const oldEntityNames = `%s`" % re.sub(
        r"(.{1,90}) ", r"\1\n", " ".join(old) + " ").rstrip())
    with open(OUTPUT, "w", encoding="utf-8") as f:
        f.write("\n".join(out) + "\n")
    subprocess.run(["gofmt", "-w", OUTPUT], check=True)


main()
