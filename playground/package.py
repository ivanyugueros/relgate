"""Bundle the Go runtime and engine for offline use."""
import base64
from pathlib import Path
import sys

go = Path(sys.argv[1])
runtime = go / "lib/wasm/wasm_exec.js"
if not runtime.exists():
    runtime = go / "misc/wasm/wasm_exec.js"
page = Path("playground/index.html").read_text()
for key, data in {
    "RUNTIME": runtime.read_text(),
    "GO_LICENSE": (go / "LICENSE" if (go / "LICENSE").exists() else Path("playground/GO-LICENSE")).read_text(),
    "LICENSE": Path("LICENSE").read_text(),
    "WASM": base64.b64encode(Path("build/relgate.wasm").read_bytes()).decode(),
    "POLICY": Path("examples/typed.rg").read_text(),
    "TUPLES": Path("examples/docs.tuples").read_text(),
}.items():
    page = page.replace("@@" + key + "@@", data)
Path("build/playground.html").write_text(page)
