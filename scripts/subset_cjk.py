#!/usr/bin/env python3
"""Rebuild only the bundled console glyphs, from a local OFL source font."""
import hashlib
from pathlib import Path
import sys
from fontTools import subset
from fontTools.ttLib import TTFont

ROOT = Path(__file__).resolve().parents[1]
UI = ROOT / "internal/chain/ui"
PIN = "b76b0433203017ca80401b2ee0dd69350349871c4b19d504c34dbdd80541690a"


def repertoire():
    sources = sorted(p for p in UI.iterdir() if p.suffix in (".html", ".js"))
    sources += sorted(p for p in UI.parent.glob("*.go") if not p.name.endswith("_test.go"))
    return sorted({ord(ch) for path in sources for ch in path.read_text(encoding="utf8")
                   if 0x3000 <= ord(ch) <= 0x303F or 0x3400 <= ord(ch) <= 0x9FFF or
                   0xFF01 <= ord(ch) <= 0xFF60})


def main():
    source = Path(sys.argv[1])
    if not source.is_file() or hashlib.sha256(source.read_bytes()).hexdigest() != PIN:
        raise SystemExit("Expected the reviewed Noto Sans CJK 2.004 collection")
    font = TTFont(source, fontNumber=2, recalcTimestamp=False)
    if font["name"].getDebugName(1) != "Noto Sans CJK SC":
        raise SystemExit("Expected simplified Chinese face")
    glyphs = repertoire()
    if set(glyphs) - set(font.getBestCmap()):
        raise SystemExit("Missing requested glyphs")
    opts = subset.Options()
    opts.name_IDs = [0,1,2,3,4,5,6,13,14]
    opts.name_languages = [0x409]
    opts.layout_features = []
    opts.hinting = False
    sub = subset.Subsetter(options=opts)
    sub.populate(unicodes=glyphs)
    sub.subset(font)
    family = "Pathloom Console Han"
    ps = "PathloomConsoleHan-Regular"
    names = {1:family, 2:"Regular", 3:"Pathloom Console Han 1", 4:family+" Regular", 6:ps}
    for record in font["name"].names:
        if record.nameID in names:
            record.string = names[record.nameID].encode(record.getEncoding())
    cff = font["CFF "].cff
    cff.fontNames[0] = ps
    top = cff.topDictIndex[0]
    top.FamilyName, top.FullName = family, family + " Regular"
    if hasattr(top, "FDArray"):
        for i, fd in enumerate(top.FDArray):
            fd.FontName = "PathloomConsoleHan-FD" + str(i)
    dest = UI / "console-han.woff2"
    font.flavor = "woff2"
    font.save(dest)
    rebuilt = TTFont(dest)
    assert set(glyphs).issubset(rebuilt.getBestCmap()) and rebuilt["name"].getDebugName(1) == family
    assert "SIL Open Font License" in rebuilt["name"].getDebugName(13)
    print(len(glyphs), "console codepoints",dest.stat().st_size,"bytes")


if __name__ == "__main__":
    main()
