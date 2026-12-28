function check(ok,msg) { if (!ok) throw Error(msg) }
function click(id) { $(id).click() }
function pointer(action,x,y) {
  const p = new DOMPoint(x,y).matrixTransform(canvas.getScreenCTM())
  const target = document.elementFromPoint(p.x,p.y)
  target.dispatchEvent(new PointerEvent("pointer"+action,{bubbles:true,isPrimary:true,pointerId:1,clientX:p.x,clientY:p.y}))
}
function point(x,y) { pointer("down",x,y); pointer("up",x,y) }
function openExample(name,i=0) { cards.find(c=>c.item.id===name).buttons[i].click() }
function leave() { window.confirm=()=>true; click("close") }
function firstVisit() {
  openExample("flowchart-simple")
  point(100,80)
  check(selection?.id==="A->B","Lines connection")
  $("comment").value="More space <b>please</b>"
  $("preference").value="Pele"
  click("save")
  click("other")
  point(102,76)
  check(selection?.id==="L_A_B_0","Pele connection")
  click("clear")
  click("excellent")
  click("save")
  click("zoom")
  pointer("down",155,120)
  pointer("move",50,21)
  pointer("up",50,21)
  check(Math.abs(selection.width-105)<0.2 && Math.abs(selection.y-21)<0.2,"box position")
  click("save")
  click("zoom")
  check($("marks").querySelector("rect").getAttribute("x")>49,"zoomed rectangle")
  $("entries").lastChild.click()
  $("comment").value="updated"
  click("save")
  leave()
  click("reviewed")
  check(cards.filter(c=>!c.article.hidden).length===1,"filter")
  sessionStorage.setItem("phase","reload")
  location.reload()
}
async function afterReload() {
  check(records.size===3,"persistence")
  openExample("flowchart-simple")
  $("entries").firstChild.click()
  check($("comment").value==="More space <b>please</b>" && !$("entries").querySelector("b"),"restored comment as text")
  check($("draft").querySelector("path"),"highlighted saved line")
  check($("preference").value==="Pele","preference")
  const oldWidth=canvas.clientWidth
  dialog.style.width="80vw"
  sizeCanvas()
  check(canvas.clientWidth < oldWidth,"resize")
  const centre=$("draft").querySelector("circle").getBoundingClientRect()
  check(document.elementFromPoint(centre.x+centre.width/2,centre.y+centre.height/2).connection?.id==="A->B","resize alignment")
  click("other")
  Array.from($("entries").children).find(b=>b.textContent.includes("updated")).click()
  check($("comment").value==="updated","edit")
  window.confirm=()=>true
  click("remove")
  check(records.size===2,"delete")
  leave()
  openExample("class-simple")
  point(70,55)
  check(selection.type==="point","class divider")
  leave()
  for (const i of [0,1]) {
    openExample("sankey-simple",i)
    point(90,90)
    check(selection.id==="Coal->Power","Sankey ribbon "+i)
    leave()
  }
  openExample("ishikawa-simple",1)
  check($("targets").children.length>=3,"Ishikawa bones")
  leave()
  openExample("flowchart-simple")
  Storage.prototype.setItem=()=>{throw Error("Storage disabled")}
  $("comment").value="Only in this tab"
  click("save")
  check($("entries").textContent.includes("Unsaved"),"storage warning")
  const exit=new Event("beforeunload",{cancelable:true})
  window.dispatchEvent(exit)
  check(exit.defaultPrevented,"unsaved unload")
  let blob
  URL.createObjectURL=value=>{blob=value;return "blob:test"}
  HTMLAnchorElement.prototype.click=()=>{}
  click("export")
  const payload=JSON.parse(await blob.text())
  check(payload.notes.length===3 && payload.notes.some(n=>n.comment==="Only in this tab"),"export unsaved")
  check(payload.notes.some(n=>n.excellent && n.renderer==="Pele"),"excellent")
  check(payload.notes.every(n=>n.source && n.renders.Lines.length===64 && n.renders.Pele.length===64),"provenance")
  leave()
  pair.drawings[0].sha256="new version"
  refresh()
  check($("stats").textContent.includes("3 on other versions"),"version isolation")
  document.body.dataset.test="PASS"
}
function failTest(e) { document.body.dataset.test="FAIL "+e }
window.onerror=failTest
window.onunhandledrejection=e=>failTest(e.reason)
canvas.setPointerCapture=()=>{}
if(sessionStorage.getItem("phase")==="reload") afterReload()
else firstVisit()
