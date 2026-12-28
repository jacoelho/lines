"use strict"
const $ = id => document.getElementById(id)
const cases = JSON.parse($("cases").textContent)
const dialog = document.querySelector("dialog")
const canvas = $("canvas")
const prefix = "lines.review.v1."
const records = new Map()
const pending = new Set()
let unexported = false
const cards = []
const storageError = "Browser storage unavailable. Export JSON before closing to keep this session’s notes."
let warning = ""
let pair, drawing, editing, selection, drag, dirty = false, fit = true

function element(tag, parent, text, cls) {
  const node = document.createElement(tag)
  if (cls) node.className = cls
  if (text) node.textContent = text
  parent.append(node)
  return node
}

function svg(tag, parent, attributes) {
  const node = document.createElementNS(canvas.namespaceURI, tag)
  for (const [key, value] of Object.entries(attributes)) node.setAttribute(key, value)
  parent.append(node)
  return node
}

function stamp(item) {
  return item.drawings.map(d => d.sha256).join(".")
}

function readNotes() {
  try {
    for (let i = 0; i < localStorage.length; i++) {
      const key = localStorage.key(i)
      if (!key?.startsWith(prefix)) continue
      try {
        const note = JSON.parse(localStorage.getItem(key))
        if (!note?.id || key !== prefix + note.id || !note.renders || typeof note.comment !== "string")
          throw new Error("Invalid note")
        records.set(note.id, note)
      } catch {
        warning = "Some stored notes could not be read. They were left untouched."
      }
    }
  } catch {
    warning = storageError
  }
}

function persist(id, note) {
  try {
    if (note) localStorage.setItem(prefix + id, JSON.stringify(note))
    else localStorage.removeItem(prefix + id)
    pending.delete(id)
    if (!pending.size && warning === storageError) warning = ""
  } catch {
    if (!note && !pending.has(id)) {
      $("warning").textContent = "The browser could not delete this note. It is still saved."
      return false
    }
    if (!note && pending.has(id) && !confirm("Cannot access browser storage. Remove the temporary note from this tab? A previously saved version may remain.")) return false
    if (note) pending.add(id)
    else pending.delete(id)
    unexported = pending.size > 0
    warning = storageError
  }
  if (note) records.set(id, note)
  else records.delete(id)
  refresh()
  return true
}

function matching(item, image) {
  return [...records.values()].filter(n => n.case === item.id && n.renderer === image.renderer &&
    n.source === item.source && n.renders.Lines + "." + n.renders.Pele === stamp(item))
}

function build() {
  const sections = new Map()
  for (const item of cases) {
    if (!sections.has(item.kind)) {
      $("kind").add(new Option(item.title, item.kind))
      const section = element("section", $("gallery"))
      sections.set(item.kind, section)
      element("h2", section, item.title).id = item.kind
    }
    const section = sections.get(item.kind)
    const article = element("article", section)
    element("h3", article, item.level)
    element("p", article, item.note, "muted")
    const wide = item.drawings.some(d => d.width / d.height > 2)
    const grid = element("div", article, "", wide ? "pair wide" : "pair")
    const buttons = item.drawings.map(image => {
      const figure = element("figure", grid)
      const caption = element("figcaption", figure, "", "row")
      element("strong", caption, image.renderer)
      element("small", caption, image.width + " × " + image.height, "grow")
      const button = element("button", caption)
      const preview = element("button", figure, "", "preview")
      const img = element("img", preview)
      img.loading = "lazy"
      img.alt = item.title + " · " + item.level + " · " + image.renderer
      img.src = "data:image/svg+xml;base64," + image.data
      button.onclick = preview.onclick = () => {
        pair = item
        fit = true
        dialog.showModal()
        show(image)
      }
      return button
    })
    const details = element("details", article)
    element("summary", details, "Mermaid source")
    element("pre", details, item.source)
    cards.push({item, article, section, buttons})
  }
}

function refresh() {
  let attached = 0, visible = 0
  document.body.classList.toggle("stack", $("stack").checked)
  for (const {section} of cards) section.hidden = true
  for (const {item, article, section, buttons} of cards) {
    let count = 0
    buttons.forEach((button, i) => {
      const notes = matching(item, item.drawings[i])
      count += notes.length
      button.textContent = (notes.some(n => n.excellent) ? "★ " : "") +
        (notes.length ? notes.length + (notes.length === 1 ? " note" : " notes") : "Annotate")
    })
    attached += count
    article.hidden = ($("kind").value && $("kind").value !== item.kind) ||
      ($("level").value && $("level").value !== item.level) || ($("reviewed").checked && !count)
    if (!article.hidden) {
      section.hidden = false
      visible++
    }
  }
  $("empty").hidden = visible !== 0
  $("stats").textContent = visible + " of " + cases.length + " pairs · Lines working tree and saved pele-go v0.2.0 · " +
    (records.size - pending.size) + " saved notes" + (pending.size ? " · " + pending.size + " unsaved in this tab" : "") + (attached < records.size ? " · " + (records.size - attached) + " on other versions, included in export" : "")
  $("export").disabled = records.size === 0
  $("alert").textContent = $("warning").textContent = warning
}

function sizeCanvas() {
  if (!dialog.open) return
  const port = $("viewport")
  const scale = fit ? Math.min((port.clientWidth - 32) / drawing.width, (port.clientHeight - 32) / drawing.height) : 1
  canvas.style.width = drawing.width * scale + "px"
  canvas.style.height = drawing.height * scale + "px"
  $("zoom").textContent = fit ? "Full size" : "Fit"
}

function show(image) {
  drawing = image
  $("heading").textContent = pair.title + " · " + pair.level + " · " + image.renderer
  $("other").textContent = "Show " + pair.drawings.find(d => d !== image).renderer
  canvas.setAttribute("viewBox", [0, 0, image.width, image.height].join(" "))
  $("picture").setAttribute("href", "data:image/svg+xml;base64," + image.data)
  $("picture").setAttribute("width", image.width)
  $("picture").setAttribute("height", image.height)
  canvas.classList.remove("pan")
  $("mode").setAttribute("aria-pressed", "true")
  sizeCanvas()
  $("viewport").scrollTo(0, 0)
  document.querySelector("aside").scrollTop = 0
  targets()
  edit(null)
}

// Only copy path geometry. The original drawing stays isolated in an image.
function targets() {
  $("targets").replaceChildren()
  const text = new TextDecoder().decode(Uint8Array.from(atob(drawing.data), c => c.charCodeAt(0)))
  const doc = new DOMParser().parseFromString(text, "image/svg+xml")
  doc.querySelectorAll("path").forEach((path, index) => {
    const id = path.closest("[data-id]")?.getAttribute("data-id")
    const d = path.getAttribute("d")
    if (!d || path.closest("defs, .pele-marker")) return
    const ribbon = pair.kind === "sankey"
    if (drawing.renderer === "Pele") {
      if (!path.closest(".pele-edge, .pele-edges, .pele-sankey-link, .pele-ishikawa-bones, .pele-ishikawa-spine, .pele-tree-guides")) return
    } else {
      const track = !id && ["railroad", "treeview"].includes(pair.kind)
      const spine = pair.kind === "ishikawa" && id === "spine"
      if (!id?.includes("->") && !track && !spine) return
      if (!ribbon && path.getAttribute("fill") !== "none") return
    }
    if (!ribbon && /[zZ]\s*$/.test(d)) return
    const transforms = []
    for (let node = path; node && node.nodeType === 1; node = node.parentElement) {
      if (node.hasAttribute("transform")) transforms.unshift(node.getAttribute("transform"))
    }
    const hit = svg("path", $("targets"), {d, transform: transforms.join(" ")})
    if (ribbon) hit.classList.add("ribbon")
    hit.connection = {id: id || null, pathIndex: index}
  })
}

function mark(parent, target, colour) {
  if (!target) return
  const attrs = {stroke: colour, "stroke-width": 2.5, "vector-effect": "non-scaling-stroke", fill: colour, "fill-opacity": .11}
  if (target.type === "rectangle") {
    svg("rect", parent, {...attrs, x: target.x, y: target.y, width: target.width, height: target.height})
  } else {
    if (target.type === "connection") {
      const path = [...$("targets").children].find(p => p.connection.pathIndex === target.pathIndex)
      if (path) svg("path", parent, {...attrs, d: path.getAttribute("d"), transform: path.getAttribute("transform"),
        "stroke-width": 5, "stroke-opacity": .65, fill: path.classList.contains("ribbon") ? colour : "none"})
    }
    svg("circle", parent, {...attrs, cx: target.x, cy: target.y, r: 7 / canvas.getScreenCTM().a})
  }
}

function redraw() {
  $("marks").replaceChildren()
  for (const n of matching(pair, drawing)) {
    if (n.id !== editing) mark($("marks"), n.target, n.excellent ? "#008768" : "#c85604")
  }
  $("draft").replaceChildren()
  mark($("draft"), selection, "#9c30cb")
  $("selection").textContent = !selection ? "Whole drawing" :
    selection.type === "connection" ? "Connection · " + (selection.id || "path " + selection.pathIndex) :
    selection.type === "rectangle" ? "Selected area" : "Selected point"
  $("clear").hidden = !selection
}

function edit(note) {
  editing = note?.id
  selection = note?.target || null
  drag = null
  dirty = false
  $("category").value = note?.category || "General"
  $("comment").value = note?.comment || ""
  $("comment").setCustomValidity("")
  $("preference").value = note?.preference || ""
  $("excellent").checked = !!note?.excellent
  $("action").textContent = note ? "Edit note" : "New note"
  $("save").textContent = note ? "Update" : "Save note"
  $("remove").hidden = !note
  $("entries").replaceChildren()
  const notes = matching(pair, drawing)
  if (!notes.length) element("p", $("entries"), "No notes on this drawing yet.", "muted")
  notes.forEach((n, i) => {
    const button = element("button", $("entries"), (i+1) + ". " + (n.excellent ? "★ " : "") +
      (pending.has(n.id) ? "Unsaved · " : "") + n.category + (n.preference ? " · prefer " + n.preference : "") + (n.comment ? "\n" + n.comment : ""))
    button.setAttribute("aria-pressed", n.id === editing)
    button.onclick = () => {
      if (canLeave()) {
        edit(n)
        document.querySelector("aside").scrollTop = 0
      }
    }
  })
  redraw()
}

function canLeave() {
  return !dirty || confirm("Discard the unsaved changes to this note?")
}

function coordinate(e) {
  const p = new DOMPoint(e.clientX, e.clientY).matrixTransform(canvas.getScreenCTM().inverse())
  return {x: Math.max(0, Math.min(drawing.width, p.x)), y: Math.max(0, Math.min(drawing.height, p.y))}
}

function area(a, b) {
  return {type: "rectangle", x: Math.min(a.x, b.x), y: Math.min(a.y, b.y),
    width: Math.abs(b.x-a.x), height: Math.abs(b.y-a.y)}
}

canvas.onpointerdown = e => {
  if (!e.isPrimary || e.button !== 0 || canvas.classList.contains("pan")) return
  drag = {pointer: e.pointerId, start: coordinate(e), connection: e.target.connection}
  canvas.setPointerCapture(e.pointerId)
}
canvas.onpointermove = e => {
  if (drag?.pointer !== e.pointerId) return
  $("draft").replaceChildren()
  mark($("draft"), area(drag.start, coordinate(e)), "#9c30cb")
}
canvas.onpointercancel = () => { drag = null; redraw() }
canvas.onpointerup = e => {
  if (drag?.pointer !== e.pointerId) return
  const box = area(drag.start, coordinate(e))
  selection = Math.min(box.width, box.height) * canvas.getScreenCTM().a >= 3 ? box :
    {type: drag.connection ? "connection" : "point", ...drag.start, ...drag.connection}
  if (selection.type === "connection" && $("category").value === "General") $("category").value = "Routing"
  drag = null
  dirty = true
  $("comment").setCustomValidity("")
  redraw()
}
$("editor").oninput = () => {dirty = true; $("comment").setCustomValidity("")}
$("editor").onsubmit = e => {
  e.preventDefault()
  const comment = $("comment").value.trim()
  if (!comment && !selection && !$("excellent").checked && !$("preference").value) {
    $("comment").setCustomValidity("Add a comment, select a region, choose a preference or mark excellent.")
    $("comment").reportValidity()
    return
  }
  const id = editing || Array.from(crypto.getRandomValues(new Uint8Array(16)), b => b.toString(16).padStart(2, "0")).join("")
  persist(id, {
    id, case: pair.id, source: pair.source, renderer: drawing.renderer,
    renders: {Lines: pair.drawings[0].sha256, Pele: pair.drawings[1].sha256},
    viewBox: [0, 0, drawing.width, drawing.height], target: selection,
    category: $("category").value, comment, preference: $("preference").value || null,
    excellent: $("excellent").checked, updated: new Date().toISOString()
  })
  edit(null)
}
$("remove").onclick = () => {
  if (confirm("Delete this note?") && persist(editing, null)) edit(null)
}
$("clear").onclick = () => {selection = null; dirty = true; redraw()}
$("reset").onclick = () => {if (canLeave()) edit(null)}
$("other").onclick = () => {if (canLeave()) show(pair.drawings.find(d => d !== drawing))}
$("zoom").onclick = () => {fit = !fit; sizeCanvas(); redraw()}
$("mode").onclick = () => $("mode").setAttribute("aria-pressed", !canvas.classList.toggle("pan"))
$("close").onclick = () => {if (canLeave()) dialog.close()}
dialog.oncancel = e => {if (!canLeave()) e.preventDefault()}
dialog.onclose = () => {dirty = false}
window.addEventListener("beforeunload", e => {if (dirty || (unexported && pending.size)) {e.preventDefault(); e.returnValue = true}})
$("export").onclick = () => {
  const payload = {schema: "lines-review/1", units: "SVG viewBox", reference: "pele-go v0.2.0", notes: [...records.values()]}
  const link = document.createElement("a")
  link.href = URL.createObjectURL(new Blob([JSON.stringify(payload, null, 2)], {type: "application/json"}))
  link.download = "lines-feedback.json"
  link.click()
  unexported = false
  setTimeout(() => URL.revokeObjectURL(link.href), 10000)
}
for (const id of ["level","kind","reviewed","stack"]) $(id).onchange = () => {refresh(); window.scrollTo(0, 0)}
new ResizeObserver(() => {if (dialog.open) {sizeCanvas(); redraw()}}).observe($("viewport"))
readNotes()
build()
refresh()
