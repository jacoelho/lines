"""Package the Lines gallery and the saved Pele drawings for offline review."""

import argparse
import base64
import hashlib
import html
import json
import re
from pathlib import Path
from xml.etree import ElementTree

HERE = Path(__file__).parent


def drawing(data, renderer):
    raw = base64.b64decode(data, validate=True)
    svg = ElementTree.fromstring(raw)
    x, y, width, height = map(float, svg.attrib["viewBox"].split())
    if x or y or not (0 < width < 1e6 and 0 < height < 1e6):
        raise ValueError(f"Unexpected viewBox for {renderer}: {svg.attrib['viewBox']}")
    return dict(renderer=renderer, width=width, height=height,
                sha256=hashlib.sha256(raw).hexdigest(), data=data)


def pairs(gallery):
    lines = dict(re.findall(r'<section id="([^"]+)">(.*?)</section>', gallery, re.S))
    rows = (HERE / "pele" / "sources.sha256").read_text().splitlines()
    drawn = {name: digest for digest, name in map(str.split, rows)}
    for row in (HERE / "observations.txt").read_text().splitlines():
        kind, title, simple, complex_note = row.split("|")
        for level, note in (("simple", simple), ("complex", complex_note)):
            case = f"{kind}-{level}"
            section = lines[case]
            source = html.unescape(section.split("<summary>Mermaid text</summary><pre>")[1].split("</pre>")[0])
            example = (HERE / "examples" / f"{case}.mmd").read_bytes()
            if source.strip() != example.decode().strip():
                raise ValueError(f"The gallery has another Mermaid source for {case}")
            if drawn.pop(f"{case}.mmd", None) != hashlib.sha256(example).hexdigest():
                raise ValueError(f"The Pele drawing of {case} has another Mermaid source")
            data, = re.findall(r'<figcaption>SVG</figcaption><img src="[^"]*base64,([^"]+)"', section)
            pele = base64.b64encode((HERE / "pele" / f"{case}.svg").read_bytes()).decode()
            yield dict(id=case, title=title, kind=kind, level=level, source=source, note=note,
                       drawings=[drawing(html.unescape(data), "Lines"), drawing(pele, "Pele")])
    if drawn:
        raise ValueError(f"No observations for {sorted(drawn)}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--gallery", type=Path, default=Path("bin/visual-review.html"))
    parser.add_argument("--output", type=Path, default=Path("bin/lines-vs-pele.html"))
    args = parser.parse_args()
    cases = list(pairs(args.gallery.read_text()))
    page = (HERE / "review.html").read_text()
    page = page.replace("/* review.js */", (HERE / "review.js").read_text())
    page = page.replace("/* cases */", json.dumps(cases).replace("<", r"\u003c"))
    args.output.write_text(page)
    print(f"{len(cases)} pairs in {args.output}")


if __name__ == "__main__":
    main()
