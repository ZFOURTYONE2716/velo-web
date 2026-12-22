// Node benchmark server; see velo_server.velo for the routes.
const http = require("http");
const port = Number(process.env.PORT || 18083);

const server = http.createServer((req, res) => {
  const p = req.url.split("?")[0];
  if (req.method === "GET" && p === "/") {
    res.writeHead(200, { "content-type": "text/plain; charset=utf-8" });
    res.end("hello");
    return;
  }
  if (req.method === "GET" && p === "/json") {
    res.writeHead(200, { "content-type": "application/json" });
    res.end('{"message":"hello","ok":true}');
    return;
  }
  if (req.method === "GET" && p.startsWith("/users/")) {
    const id = decodeURIComponent(p.slice("/users/".length));
    res.writeHead(200, { "content-type": "application/json" });
    res.end(JSON.stringify({ id }));
    return;
  }
  if (req.method === "POST" && p === "/echo") {
    const chunks = [];
    req.on("data", (c) => chunks.push(c));
    req.on("end", () => {
      res.writeHead(200, { "content-type": "text/plain; charset=utf-8" });
      res.end(Buffer.concat(chunks));
    });
    return;
  }
  res.writeHead(404, { "content-type": "text/plain; charset=utf-8" });
  res.end("not found");
});
server.keepAliveTimeout = 10000;
server.listen(port, () => console.log(`node listening on ${port}`));
