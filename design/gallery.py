"""Build the offline component gallery from local dependencies and preview cards."""
import base64
import html
import json
from pathlib import Path
import re
import subprocess
from xml.etree import ElementTree

root = Path(__file__).resolve().parent
repo = root.parent
go = Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())
components = root / "components"


def encoded(path):
    return base64.b64encode(path.read_bytes()).decode()


def script(source):
    return "<script>" + source.replace("</script", r"<\/script") + "</script>"


def gallery():
    css = (root / "tokens.css").read_text()
    for font in (root / "fonts").glob("*.woff"):
        css = css.replace("fonts/" + font.name, "data:font/woff;base64," + encoded(font))
    yield "<style>" + css + (components / "bundle.css").read_text() + "</style>"
    licenses = [repo / "LICENSE", root / "fonts/LICENSE", repo / "playground/GO-LICENSE"]
    for name in ("react", "react-dom"):
        package = root / "node_modules" / name
        licenses.append(package / "LICENSE")
        yield script((package / "umd" / (name + ".production.min.js")).read_text())

    bundle = (components / "bundle.js").read_text()
    names = re.findall(r'{"name":"(\w+)"}', bundle.splitlines()[0])
    assert len(names) == len(set(names)) == 17
    icons = list((root / "icons").glob("*.svg"))
    art = sorted((root / "assets/Circuit art").glob("*.svg"))
    assert len(icons) == 21 and len(art) == 3
    for asset in icons + art:
        ElementTree.parse(asset)
    yield script(bundle)
    yield script((go / "lib/wasm/wasm_exec.js").read_text())
    policy = (repo / "examples/combined.rg").read_text()
    tuples = (repo / "examples/docs.tuples").read_text()
    yield script("const fixture=" + json.dumps(dict(policy=policy, tuples=tuples)) + ";")
    yield script("const wasm='" + encoded(repo / "build/relgate.wasm") + "';")
    yield script((root / "gallery.js").read_text())
    yield '<div id="catalog">'
    for name in names:
        folder = components / name
        preview = (folder / "preview.html").read_text()
        intro = (folder / "README.md").read_text().split("\n\n")[0]
        yield f'<section id="{name}"><h3>{name}</h3><p>{html.escape(intro)}</p>'
        yield f'<div class="sample" id="sample-{name}"></div></section>'
        js = preview.split("<script>")[1].split("</script>")[0]
        yield script("(()=>{" + js.replace('"root"', f'"sample-{name}"') + "})();")
    yield '</div><section id="art"><h3>Circuit artwork</h3>'
    for asset in art:
        yield f'<img alt="{asset.stem}" src="data:image/svg+xml;base64,{encoded(asset)}">'
    yield '</section><details><summary>Licenses</summary>'
    for path in licenses:
        yield "<pre>" + html.escape(path.read_text()) + "</pre>"
    yield "</details>"


page = (root / "gallery.html").read_text()
(repo / "build/design.html").write_text(page.replace("<!-- gallery -->", "\n".join(gallery())))
