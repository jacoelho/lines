# Annotating the comparison

Open `bin/lines-vs-pele.html` in a browser. Everything needed to review the drawings is inside the file.

1. Select a drawing. Click a line or a point, drag a rectangle, or leave the selection empty to review the whole drawing. Use **Clear mark** to keep the text and remove the selection.
2. Choose a category, enter a comment or indicate which renderer you prefer. **Excellent** marks the drawing on screen, independently of the preference.
3. Choose **Save note**. Select an existing note to highlight its mark, update it or delete it. **New** starts another note.
4. Close the viewer and use **Annotated only** to review your work. **Export JSON** downloads all saved feedback, regardless of filters. Share that file for the next round of changes.

Browser storage is specific to the browser profile and may depend on the file location. Private browsing, clearing site data or moving the gallery can remove access to saved notes. Export before doing any of these. Comments and source text are included in the export. Nothing is uploaded.

## Rebuild

From the repository root, run

```sh
mkdir -p bin
go run docs/gallery/gallery.go -examples docs/gallery/review/examples -output bin/visual-review.html
python3 docs/gallery/review/build.py
```

The builder takes the current Lines SVGs from the generated gallery and the Pele SVGs from `pele/`, which pele-go v0.2.0 drew from the Mermaid text in `examples/`. When you change an example, draw its Pele SVG again and update its checksum in `pele/sources.sha256`. The builder stops when they differ. Review the manual observations in `observations.txt` when changing the images. Each row contains the diagram type, its title, the simple note and the complex note separated by vertical bars.

## Feedback format

`lines-feedback.json` contains a `lines-review/1` object with an array of notes. Each includes the case ID, Mermaid source, selected renderer, SHA-256 of both SVGs, viewBox, selection, category, comment, optional preference, excellent flag and last update time. A note is displayed only when the source and both SVGs still match. Earlier notes remain in the export.

Coordinates are SVG units from the top left. A null target refers to the whole drawing. A point has x and y. A rectangle adds width and height. A connection also includes its element ID where available and the zero-based path index in the selected SVG. These IDs can differ between renderers. On diagrams without selectable strokes, mark a point or drag a rectangle. Feedback is review data and does not automatically change renderer weights.

## Verify

After rebuilding, run the browser check with a local Chrome or Chromium executable. It uses a temporary profile and a copy of the gallery, leaving your annotations alone.

```sh
python3 docs/gallery/review/check.py "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
```
