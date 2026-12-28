"""Use the actual CCBox browser agent to render a local page, without a CDP port."""
import http.server
import json
import secrets
import sys
import threading
import urllib.request
from pathlib import Path

page = b"""<!doctype html><title>CCBox graphics check</title>
<canvas width=64 height=64></canvas><script>
const gl = document.querySelector("canvas").getContext("webgl2");
const result = {agent: navigator.userAgent};
if (gl) {
  const info = gl.getExtension("WEBGL_debug_renderer_info");
  result.renderer = info && gl.getParameter(info.UNMASKED_RENDERER_WEBGL);
  gl.clearColor(0, 1, 0, 1);
  gl.clear(gl.COLOR_BUFFER_BIT);
  const pixel = new Uint8Array(4);
  gl.readPixels(20, 20, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, pixel);
  result.pixel = Array.from(pixel);
  result.error = gl.getError();
}
fetch(location.pathname, {method: "POST", body: JSON.stringify(result)});
</script>"""
route = "/" + secrets.token_hex(16)
received = threading.Event()
result = {}


class Probe(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        if self.path != route:
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header("Content-Type", "text/html")
        self.end_headers()
        self.wfile.write(page)

    def do_POST(self):
        if self.path != route:
            self.send_error(404)
            return
        size = int(self.headers["Content-Length"])
        assert 0 < size < 4096
        result.update(json.loads(self.rfile.read(size)))
        self.send_response(204)
        self.end_headers()
        received.set()


token = json.loads(Path("/etc/claude-cage/browser-control.json").read_text())["token"]
with http.server.ThreadingHTTPServer(("127.0.0.1", 0), Probe) as server:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    url = f"http://127.0.0.1:{server.server_port}{route}"
    request = urllib.request.Request("http://127.0.0.1:18500/new",
        data=json.dumps({"url": url}).encode(),
        headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"})
    with urllib.request.urlopen(request, timeout=25) as response:
        assert response.status == 200
    assert received.wait(45), "Chromium did not render the test page"
    server.shutdown()
print("CCBOX_CHROMIUM", json.dumps(result), flush=True)
assert "Chrome/" in result["agent"]
if sys.argv[1] == "gpu":
    renderer = (result.get("renderer") or "").lower()
    assert "virgl" in renderer and not any(s in renderer for s in ("llvmpipe", "swiftshader", "softpipe"))
    assert result["pixel"] == [0, 255, 0, 255] and result["error"] == 0
print("CCBOX_CHROMIUM_OK")
resize = urllib.request.Request("http://127.0.0.1:18500/resize",
    data=json.dumps({"width": 1280, "height": 800}).encode(),
    headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"})
with urllib.request.urlopen(resize, timeout=20) as response:
    assert response.status == 200 and json.load(response)["ok"]
print("CCBOX_RESIZE_OK")
