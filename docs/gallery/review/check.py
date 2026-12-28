"""Exercise the generated offline gallery in a disposable headless Chromium profile."""

import subprocess
import sys
import tempfile
from pathlib import Path

page = Path("bin/lines-vs-pele.html").read_text()
test = Path(__file__).with_name("browser_test.js").read_text()
with tempfile.TemporaryDirectory() as directory:
    root = Path(directory).resolve()
    fixture = root / "test.html"
    fixture.write_text(page.replace("</body>", "<script>" + test + "</script></body>"))
    result = subprocess.run([
        sys.argv[1], "--headless", "--disable-background-networking", "--disable-extensions",
        "--no-first-run", "--no-default-browser-check", "--disable-sync",
        f"--user-data-dir={root / 'profile'}", "--window-size=1440,900", "--virtual-time-budget=3000",
        "--dump-dom", fixture.as_uri(),
    ], capture_output=True, text=True, timeout=30)
    body = result.stdout.partition("<body")[2].partition(">")[0]
    if result.returncode or 'data-test="PASS"' not in body:
        raise SystemExit(f"Review check failed {body[:300]}\n{result.stderr[-500:]}")
    print("PASS: offline annotation, reload, edit, export, hit testing and storage failure")
