# web

Sites and JSON APIs for Velocodex, in pure Velo. `pkg:web` sits on top of
`pkg:http` and adds what a real application needs: route patterns with
parameters, handler callbacks with a request/response context, middleware
hooks, HTML templates with escaping, JSON and form helpers, cookies and
signed cookies, static files, and a concurrent task-per-connection server.

## Installation

```toml
# your project's velo.toml
[dependencies]
web = "github:ZFOURTYONE2716/velo-web"
http = "github:ZFOURTYONE2716/velo-http"
crypto = "github:ZFOURTYONE2716/velo-crypto"
```

With the registry alias: `velocodex add web` (pulls `http` and `crypto` too).
Import the package unaliased; every public name carries the `web_` prefix
(`web_get`, `web_req_path`, `web_res_json`, ...):

```velo
import "pkg:web"
```

## Quick start

```velo
import "pkg:web"

dfn home(ctx: Ptr, user: Ptr) -> Unit:
    var name = web_req_query(ctx, "name")
    if name == "":
        name = "world"
    web_res_html(ctx, 200, "<h1>Hello " + web_escape(name) + "</h1>")
    return

dfn user(ctx: Ptr, user: Ptr) -> Unit:
    var id = web_req_param(ctx, "id")
    web_res_json(ctx, 200, "{\"id\":" + web_json_str(id) + "}")
    return

var app = web_app_new()
[unlock-memory-partial]:
    web_get(app, "/", @addr(home))
    web_get(app, "/users/:id", @addr(user))
web_route_text(app, "GET", "/health", "ok")
web_route_json(app, "GET", "/info", "{\"name\":\"demo\",\"ok\":true}")
web_static(app, "/static", "public")
web_serve(app, 8080)
```

Run it with `velocodex run app.velo` and open `http://127.0.0.1:8080/`.

## Handlers and the context

Velo has no closures or function values, so a handler is a top-level
function passed by address (`@addr(handler)` inside an
`[unlock-memory-partial]:` block) and called through `@call_ptr` with two
pointer arguments:

```velo
dfn handler(ctx: Ptr, user: Ptr) -> Unit:
    ...
    return
```

- `ctx` is the request/response context handle. Read the request with
  `web_req_*`, fill the response with `web_res_*`.
- `user` is the application pointer set with `web_user(app, p)` (null by
  default). Use it for shared state: a counter cell from `web_cell_new`, or
  an `@alloc` buffer; handlers read/write it with `@load_u64`/`@store_u64`
  or the `web_cell_*` helpers.
- A hook has signature `fn(ctx: Ptr, user: Ptr) -> Int`; return `0` to
  continue, nonzero to stop.

A handler that returns without calling any `web_res_*` gets `500 handler
produced no response`; a hook that stops without setting a response gets
`500 middleware produced no response`.

## Routes

Register handlers or data routes on an `App`:

| function | meaning |
|---|---|
| `web_get/post/put/delete/patch(app, pattern, handler)` | method + pattern |
| `web_any(app, pattern, handler)` | any method |
| `web_route(app, method, pattern, handler)` | explicit method (`*` = any) |
| `web_route_text(app, method, pattern, body)` | `text/plain` response |
| `web_route_json(app, method, pattern, body)` | `application/json` response |
| `web_file(app, method, pattern, path)` | serve a file (ETag, Range, 304) |
| `web_static(app, prefix, dir)` | serve a directory under a prefix |
| `web_redirect_route(app, pattern, location)` | 302 redirect |
| `web_use(app, hook)` | middleware hook, runs before routing |

Pattern syntax:

- `/users/:id` captures one non-empty segment as `id` (URL-decoded).
- `/files/*path` captures the rest of the path, slashes included (raw).
- Everything else is matched literally; `/` matches only `/`.
- Matching is scored: static segments beat `:param`, which beats `*wildcard`
  (`/users/new` wins over `/users/:id`). Among static prefixes the longest
  wins. Equal scores use registration order.
- `HEAD` is dispatched like `GET` and the body is dropped while
  `Content-Length` keeps the real length.
- A path that exists under another method answers `405` with an `Allow`
  header; an unknown path answers `404`.

`web_dispatch(app, req)` is pure (no sockets), so routing and handlers can be
tested without opening a port.

## Request helpers

| function | returns |
|---|---|
| `web_req_method(ctx)` | `"GET"`, `"POST"`, ... |
| `web_req_target(ctx)` | raw request target (`/x?y=1`) |
| `web_req_path(ctx)` | path without query |
| `web_req_query(ctx, name)` | decoded query parameter |
| `web_req_query_all(ctx)` | `Params` of all query parameters |
| `web_req_param(ctx, name)` | captured `:name` / `*name` route parameter |
| `web_req_header(ctx, name)` | header value (case-insensitive name) |
| `web_req_has_header(ctx, name)` | header presence |
| `web_req_body(ctx)` | body, gzip-decoded when `Content-Encoding: gzip` |
| `web_req_cookie(ctx, name)` | cookie value |
| `web_req_signed_cookie(ctx, name, secret)` | verified cookie value or `""` |
| `web_req_form(ctx, name)` | field from urlencoded or multipart body |
| `web_req_parts(ctx)` | `[Part]` of a multipart body |

## Response helpers

| function | effect |
|---|---|
| `web_res_send(ctx, status, ctype, body)` | status, Content-Type, body |
| `web_res_text(ctx, status, body)` | `text/plain; charset=utf-8` |
| `web_res_html(ctx, status, body)` | `text/html; charset=utf-8` |
| `web_res_json(ctx, status, body)` | `application/json` |
| `web_res_json_error(ctx, status, message)` | `{"error":"..."}` |
| `web_res_status(ctx, status)` | status only (204/304), marks handled |
| `web_res_header(ctx, name, value)` | set header (does not mark handled) |
| `web_res_header_add(ctx, name, value)` | append header |
| `web_res_cookie(ctx, name, value, attrs)` | append `Set-Cookie` |
| `web_res_signed_cookie(ctx, name, value, secret, attrs)` | signed cookie |
| `web_res_redirect(ctx, location)` | 302 + `Location` |
| `web_res_redirect_status(ctx, status, location)` | custom 3xx redirect |

`web_res_header` and `web_res_header_add` do not mark the response handled,
so middleware can add headers (CORS, security headers) before the route runs.

## Middleware

```velo
dfn auth(ctx: Ptr, user: Ptr) -> Int:
    if web_req_header(ctx, "Authorization") == "":
        web_res_json_error(ctx, 401, "unauthorized")
        return 1
    return 0

web_use(app, @addr(auth))
```

Hooks run in registration order for every request before route matching.

## Templates and HTML escaping

```velo
var page = web_render("<h1>Hi {{name}}</h1>{{{extra}}}",
    ["name", "extra"], [name, "<hr>"])
```

- `web_escape(s)` escapes `& < > " '`; returns `s` unchanged when nothing
  needs escaping.
- `web_render(tpl, names, values)` replaces `{{key}}` with the HTML-escaped
  value; `web_render_raw` does not escape (use for layouts).
- `{{{key}}}` is always inserted raw. Unknown placeholders are left as-is.
- Keys are trimmed (`{{ name }}` works) and may repeat.

## JSON

`std:json`'s parser panics on malformed input, which is fatal in a server, so
`pkg:web` validates first:

- `web_json_valid(s)` never panics; use it to answer `400` yourself.
- `web_json_parse(s)` returns `Json.Null` for invalid/empty input.
- `web_json_path(v, "user.name" / "items.0")` walks objects and arrays.
- `web_req_json(ctx, path)` parses the body and returns the value at `path`
  (`Json.Null` when missing/invalid).
- `web_req_json_str/int/bool(ctx, path)` typed convenience readers.
- `web_req_json_has(ctx, path)` true when the value is present and non-null.
- `web_json_str(s)` returns `s` as a quoted, escaped JSON string literal.

```velo
dfn create(ctx: Ptr, user: Ptr) -> Unit:
    if not web_json_valid(web_req_body(ctx)):
        web_res_json_error(ctx, 400, "bad json")
        return
    var name = web_req_json_str(ctx, "name")
    web_res_json(ctx, 201, "{\"name\":" + web_json_str(name) + "}")
    return
```

## Forms, multipart and cookies

- `web_req_form(ctx, name)` handles both
  `application/x-www-form-urlencoded` and `multipart/form-data`.
- `web_req_parts(ctx)` returns `[Part]` (`name`, `filename`, `value`) for
  file uploads; write `part.value` with `write_file`.
- `web_res_cookie` / `web_res_signed_cookie` append `Set-Cookie` headers.
- `web_sign(secret, value)` / `web_unsign(secret, signed)` implement
  HMAC-SHA256 signed values (`value + "." + hex`), compared in constant time.
  `web_req_signed_cookie(ctx, name, secret)` verifies and returns the value.

```velo
// login
web_res_signed_cookie(ctx, "session", "user=42", "my-secret", "Path=/; HttpOnly; SameSite=Lax")

// later request
var sess = web_req_signed_cookie(ctx, "session", "my-secret")
```

## Static files

`web_static(app, "/static", "public")` serves `public/index.html` for
`/static` and `/static/`, and files below `public/` for `/static/<path>`.
Requests with `..` segments, a colon, or an absolute remainder answer `400`.
Files go through `http_serve_file`, so ETag, `If-None-Match` (304) and
`Range` (206) work. `web_file` serves one file on an exact route.

## Server and concurrency

```velo
web_serve(app, 8080)                    // listen + serve forever
web_serve_until(app, 8080, stop)        // stops when web_stop_set(stop)
web_serve_fd(app, fd)                   // already-listening descriptor
web_serve_fd_until(app, fd, stop)
```

- Each accepted connection runs in its own cooperative task and suspends in
  `std:net` I/O waits, so many connections share one thread without blocking
  each other.
- Keep-alive: a connection serves up to `app.keepMax` requests (default 128)
  before closing. Each connection task owns a fixed-size arena, so this
  bounds per-connection memory; set `app.keepMax = 1` to disable keep-alive.
- `app.lim` is the codec `Limits` (`maxHead`, `maxBody`, `maxLine`,
  `timeoutMs`). The default `timeoutMs` is `0` (no idle timeout): the codec's
  timeout path polls per byte, which serialises concurrent connection tasks
  on Windows. Set `app.lim.timeoutMs` (e.g. `500`) when you want idle
  keep-alive connections to close on their own, accepting that throughput
  cost.
- Graceful shutdown: `web_stop_set(stop)` cancels the accept loop, closes
  the listener and waits for active connections. With `timeoutMs = 0` an
  idle keep-alive connection stays open until its client disconnects (or its
  current request finishes), so use a timeout if clients may linger.
- Shared state between handlers: `web_cell_new(v)`, `web_cell_get(p)`,
  `web_cell_set(p, v)`, `web_cell_add(p, d)` (atomic add returning the new
  value), and `web_stop_new/set/get` for shutdown flags.
- Call `web_serve` / `web_serve_until` from the main task. To serve from a
  spawned task, listen in main (`var fd = http_listen(port)`) and pass the
  descriptor to `web_serve_fd_until`; the networking runtime must be
  initialised by a main-task call first.

## Scope and honest limits

- HTTP/1.1 only; no TLS (use `pkg:http/https` for the TLS transport), no
  HTTP/2, no WebSocket upgrade helper (available in `pkg:http/ws`).
- Handler ABI is pointer-based (`ctx`, `user`) because Velo has no closures;
  all request/response access goes through the `web_req_*`/`web_res_*`
  helpers.
- Route parameters are strings; convert with `http_parse_dec` or `int(...)`.
- Bodies are buffered in memory up to `app.lim.maxBody` (8 MiB default).
- Cooperative tasks are single-threaded; CPU-bound handlers block other
  connections while they run.

## Performance

Measured on the same Windows x64 machine over loopback with the Go load
generator in `bench/` (1 s warmup, 5 s measurement, keep-alive, zero errors,
identical response bodies). Requests per second:

| scenario | Velo `pkg:web` | Node 22.23.4 | Bun 1.4.5 |
|---|---:|---:|---:|
| `GET /` (c=1) | 15,470 | 13,731 | 15,488 |
| `GET /` (c=32) | 51,743 | 31,460 | 62,325 |
| `GET /json` (c=32) | 52,470 | 30,419 | 52,103 |
| `GET /users/123` (c=32) | 46,621 | 29,736 | 50,492 |
| `POST /echo` (c=32) | 47,423 | 26,205 | 42,014 |

At one connection Velo is level with Bun and ahead of Node; at 32
connections it is ~1.6x Node and roughly level with Bun on JSON, parameter
and POST routes (about 83% of Bun on the plain text `GET /`).

`pkg:http` reads requests through a per-connection buffered `Reader`
(`http_reader_new` + `http_read_request_r`, 16 KiB buffer, head and body
parsed straight out of the buffer) instead of one `net_read` per byte, and
the response head is built in one pass over the headers. The remaining gap
on `GET /` is mostly in `pkg:web`'s own route matcher (`web_split_path`
allocating arrays and slices per route) and per-request arena allocations.

Reproduce:

```sh
cd bench
go build -o loadgen.exe loadgen.go
../../../selfhost/velocodex.exe build velo_server.velo velo_server.exe
./velo_server.exe &
# in Git Bash on Windows, stop MSYS from rewriting "/" arguments:
MSYS_NO_PATHCONV=1 ./loadgen.exe -url http://127.0.0.1:18080 -path / -c 32 -w 1s -d 5s
bun bun_server.js &        # port 18082
node node_server.js &      # port 18083
```

## Testing

```sh
velocodex run tests/web_test.velo
```

Headless test covering routing/params/precedence, 404/405/HEAD, context
accessors, state cells, middleware, handler-without-response, templates,
JSON validation and extraction, urlencoded/multipart forms, cookies and
signed values, static/file routes with traversal and 304, and a loopback
server with keep-alive and shutdown.

## Modules

| file | contents |
|---|---|
| `src/app.velo` | app, routes, context, request/response helpers, JSON, dispatch |
| `src/template.velo` | HTML escaping and `{{placeholder}}` rendering |
| `src/session.velo` | HMAC-SHA256 signed cookie values |
| `src/server.velo` | task-per-connection server loop and shared cells |
