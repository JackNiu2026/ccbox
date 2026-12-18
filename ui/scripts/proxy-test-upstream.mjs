// Run only in a disposable container without host port mappings. Never forward
// traffic. Each endpoint replies with its own marker inside the CONNECT stream.
import http from "node:http";
for (const [label, port] of [["A", 18101], ["B", 18102]]) {
  let count = 0;
  const server = http.createServer((_req, res) => res.end(String(count)));
  server.on("connect", (_req, socket) => {
    socket.on("error", () => {});
    count++;
    socket.write("HTTP/1.1 200 Connection Established\r\n\r\n");
    socket.once("data", () => socket.end("HTTP/1.1 200 OK\r\nContent-Length: 5\r\nConnection: close\r\n\r\nvia-" + label));
  });
  server.listen(port, "0.0.0.0");
}
