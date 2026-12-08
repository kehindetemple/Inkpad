#!/usr/bin/env python3
"""Regenerates internal/data/*.gz from SCOWL (wamerican, wbritish) and the
SymSpell frequency lists (pip download symspellpy).  usage: gendata.py <symspellpy dir>"""
import gzip, sys, re, collections
ss = sys.argv[1]
freq = {}
for l in open(f"{ss}/frequency_dictionary_en_82_765.txt", encoding="utf-8-sig"):
    w, n = l.split()
    freq[w] = int(n)
lower, proper = set(), {}
for f in ("american-english", "british-english"):
    for w in open(f"/usr/share/dict/{f}", encoding="utf-8"):
        w = w.strip()
        if not re.fullmatch(r"[A-Za-z]+(?:'[a-z]+)?", w): continue
        if w == w.lower(): lower.add(w)
        else: proper[w.lower()] = w
def f(w):
    if w in freq: return freq[w]
    base = w.split("'")[0]
    return max(1000, freq.get(base, 0) // 50) if "'" in w else 1000
rows = [f"{w}\t{f(w)}" for w in sorted(lower)]
rows += [f"{p}\t{f(k)}" for k, p in sorted(proper.items()) if k not in lower]
def put(name, text):
    with open(f"internal/data/{name}", "wb") as out:
        out.write(gzip.compress(text.encode(), 9, mtime=0))
put("words.txt.gz", "\n".join(rows))
big = collections.defaultdict(list)
for l in open(f"{ss}/frequency_bigramdictionary_en_243_342.txt", encoding="utf-8-sig"):
    a, b, n = l.split()
    a, b = a.lower(), b.lower()
    if (a in lower or a in proper) and (b in lower or b in proper):
        big[a].append((int(n), b))
out = []
for a, v in sorted(big.items()):
    v.sort(reverse=True)
    out.append(a + "\t" + " ".join(f"{b}:{n}" for n, b in v[:400]))
put("bigrams.txt.gz", "\n".join(out))
print(len(rows), "words;", len(out), "bigram heads")
