"""Package the Lines gallery and a saved Lines/Pele comparison for offline review."""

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


def pairs(gallery, reference):
    lines = dict(re.findall(r'<section id="([^"]+)">(.*?)</section>', gallery, re.S))
    observations = {}
    for row in (HERE / "observations.txt").read_text().splitlines():
        key, simple, complex_note = row.split("|")
        observations[key] = [simple, complex_note]
    seen = set()
    for key, title, body in re.findall(r'<h2 id="([\w-]+)">([^<]+)</h2>(.*?)</section>', reference, re.S):
        images = re.findall(r'base64,([^"]+)', body)
        sources = re.findall(r'<pre>(.*?)</pre>', body, re.S)
        if key in seen or len(images) != 4 or len(sources) != 2:
            raise ValueError(f"Expected two distinct pairs for {key}")
        seen.add(key)
        for i, level in enumerate(("simple", "complex")):
            case = f"{key}-{level}"
            section = lines[case]
            source = html.unescape(section.split("<summary>Mermaid text</summary><pre>")[1].split("</pre>")[0])
            if source.strip() != html.unescape(sources[i]).strip():
                raise ValueError(f"Mermaid source differs for {case}")
            data, = re.findall(r'<figcaption>SVG</figcaption><img src="[^"]*base64,([^"]+)"', section)
            yield dict(id=case, title=html.unescape(title), kind=key, level=level, source=source,
                       note=observations[key][i],
                       drawings=[drawing(html.unescape(data), "Lines"), drawing(images[2*i+1], "Pele")])
    if seen != observations.keys():
        raise ValueError(f"Diagram types differ: {seen ^ observations.keys()}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--gallery", type=Path, default=Path("bin/visual-review.html"))
    parser.add_argument("--reference", type=Path, default=Path("../lines-pele-comparison/index.html"))
    parser.add_argument("--output", type=Path, default=Path("bin/lines-vs-pele.html"))
    args = parser.parse_args()
    reference = args.reference.read_text()
    if "pele-go v0.2.0" not in reference:
        raise ValueError("Expected the saved pele-go v0.2.0 reference")
    cases = list(pairs(args.gallery.read_text(), reference))
    page = (HERE / "review.html").read_text()
    page = page.replace("/* review.js */", (HERE / "review.js").read_text())
    page = page.replace("/* cases */", json.dumps(cases).replace("<", r"\u003c"))
    args.output.write_text(page)
    print(f"{len(cases)} pairs in {args.output}")


if __name__ == "__main__":
    main()
