// Bun benchmark server; see velo_server.velo for the routes.
const port = Number(process.env.PORT || 18082);

const server = Bun.serve({
  port,
  development: false,
  fetch(req) {
    const url = new URL(req.url);
    const p = url.pathname;
    if (req.method === "GET" && p === "/") {
      return new Response("hello", { headers: { "content-type": "text/plain; charset=utf-8" } });
    }
    if (req.method === "GET" && p === "/json") {
      return new Response('{"message":"hello","ok":true}', { headers: { "content-type": "application/json" } });
    }
    if (req.method === "GET" && p.startsWith("/users/")) {
      const id = decodeURIComponent(p.slice("/users/".length));
      return new Response(JSON.stringify({ id }), { headers: { "content-type": "application/json" } });
    }
    if (req.method === "POST" && p === "/echo") {
      return req.text().then((body) => new Response(body, { headers: { "content-type": "text/plain; charset=utf-8" } }));
    }
    return new Response("not found", { status: 404, headers: { "content-type": "text/plain; charset=utf-8" } });
  },
});
console.log(`bun listening on ${server.port}`);
