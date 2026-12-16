"""Bundle the Go runtime and engine for offline use."""
import base64
import html
from pathlib import Path
import sys

go = Path(sys.argv[1])
runtime = go / "lib/wasm/wasm_exec.js"
if not runtime.exists():
    runtime = go / "misc/wasm/wasm_exec.js"
page = Path("playground/index.html").read_text()
def uri(path, mime="image/svg+xml"):
    return "data:" + mime + ";base64," + base64.b64encode(Path(path).read_bytes()).decode()

tokens = Path("design/tokens.css").read_text()
for font in Path("design/fonts").glob("*.woff"):
    tokens = tokens.replace("fonts/" + font.name, uri(font, "font/woff"))

for key, data in {
    "TOKENS": tokens,
    "LOGO": uri("docs/assets/relgate.svg"),
    "ALLOW": uri("design/icons/allow.svg"),
    "DENY": uri("design/icons/deny.svg"),
    "SCRIPT": Path("playground/app.js").read_text(),
    "FONT_LICENSE": html.escape(Path("design/fonts/LICENSE").read_text()),
    "RUNTIME": runtime.read_text(),
    "GO_LICENSE": (go / "LICENSE" if (go / "LICENSE").exists() else Path("playground/GO-LICENSE")).read_text(),
    "LICENSE": Path("LICENSE").read_text(),
    "WASM": base64.b64encode(Path("build/relgate.wasm").read_bytes()).decode(),
    "POLICY": Path("examples/typed.rg").read_text(),
    "TUPLES": Path("examples/docs.tuples").read_text(),
}.items():
    page = page.replace("@@" + key + "@@", data)
Path("build/playground.html").write_text(page)
