// Serves site/ the way Vercel serves it with site/vercel.json (cleanUrls, trailingSlash: false,
// the /changelog redirect, the cache headers), so both hosts answer the same.
// scripts/site-compare.sh checks this against the Vercel address.

const APEX = "whatsappmcp.com.br";
const CHANGELOG = "https://github.com/BrOrlandi/whatsapp-mcp-local/releases";
const HSTS = "max-age=63072000";

// site/vercel.json is uploaded with the pages but, as on Vercel, never served.
const HIDDEN = new Set(["/vercel.json"]);

// vercel.json's headers rule: files under /assets/ keep for an hour, everything else revalidates.
function cacheControl(path) {
  return path.startsWith("/assets/") ? "public, max-age=3600, must-revalidate" : "public, max-age=0, must-revalidate";
}

function redirect(location, status) {
  return new Response(null, {
    status,
    headers: {
      location,
      "cache-control": "public, max-age=0, must-revalidate",
      "content-type": "text/plain",
      "strict-transport-security": HSTS,
    },
  });
}

function notFound(path) {
  return new Response("The page could not be found\n\nNOT_FOUND\n", {
    status: 404,
    headers: {
      "cache-control": cacheControl(path),
      "content-type": "text/plain; charset=utf-8",
      "strict-transport-security": HSTS,
    },
  });
}

// Vercel names the charset of text files and calls JavaScript application/javascript.
function contentType(type) {
  if (!type) return type;
  if (type.startsWith("text/javascript")) return "application/javascript; charset=utf-8";
  if ((type.startsWith("text/") || type.startsWith("application/json")) && !type.includes("charset")) {
    return type + "; charset=utf-8";
  }
  return type;
}

// Cloudflare drops the ETag of every HTML response a Worker sends (strong or weak), so pages are
// revalidated by date instead: a page changes only with a deploy, so its date is the deploy's.
function revalidated(request, res, env) {
  const deployed = new Date(env.VERSION.timestamp);
  deployed.setMilliseconds(0);
  res.headers.delete("etag");
  res.headers.set("last-modified", deployed.toUTCString());
  const since = Date.parse(request.headers.get("if-modified-since") || "");
  if (!request.headers.has("if-none-match") && since >= deployed.getTime()) {
    return new Response(null, { status: 304, headers: res.headers });
  }
  return res;
}

// Answers "Range: bytes=a-b" (the videos are asked for in parts); anything else gets the whole file.
async function ranged(request, res) {
  const m = /^bytes=(\d*)-(\d*)$/.exec(request.headers.get("range") || "");
  if (!m || res.status !== 200 || (m[1] === "" && m[2] === "")) return res;
  const body = await res.arrayBuffer();
  const size = body.byteLength;
  let start, end;
  if (m[1] === "") {
    start = Math.max(0, size - Number(m[2]));
    end = size - 1;
  } else {
    start = Number(m[1]);
    end = m[2] === "" ? size - 1 : Math.min(Number(m[2]), size - 1);
  }
  const headers = new Headers(res.headers);
  if (start >= size || start > end) {
    headers.set("content-range", `bytes */${size}`);
    headers.delete("content-length");
    return new Response(null, { status: 416, headers });
  }
  headers.set("content-range", `bytes ${start}-${end}/${size}`);
  headers.set("content-length", String(end - start + 1));
  return new Response(body.slice(start, end + 1), { status: 206, headers });
}

// The address Vercel's cleanUrls + trailingSlash:false would send this path to, or null.
function canonicalPath(path) {
  let p = path;
  if (p.length > 1 && p.endsWith("/")) p = p.replace(/\/+$/, "") || "/";
  else if (p.endsWith(".html")) p = p.slice(0, -5);
  if (p === "/index") p = "/";
  else if (p.endsWith("/index")) p = p.slice(0, -6);
  return p === path ? null : p;
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);

    if (url.protocol === "http:") {
      url.protocol = "https:";
      return new Response(null, { status: 308, headers: { location: url.toString(), "content-type": "text/plain" } });
    }
    if (url.hostname === "www." + APEX) {
      return redirect(`https://${APEX}${url.pathname}${url.search}`, 308);
    }

    const path = url.pathname;
    const canonical = canonicalPath(path);
    if (canonical !== null) return redirect(canonical + url.search, 308);
    if (path === "/changelog") return redirect(CHANGELOG, 307);
    if (HIDDEN.has(path)) return notFound(path);

    // cleanUrls: /x is the file x, x.html or x/index.html.
    const candidates = path === "/" ? ["/index.html"] : [path, path + ".html", path + "/index.html"];
    for (const candidate of candidates) {
      const assetURL = new URL(candidate, url);
      // Always a GET: a HEAD with a Range still needs the size (the runtime drops the body of a HEAD).
      const res = await env.ASSETS.fetch(new Request(assetURL, { headers: request.headers }));
      if (res.status === 404) continue;
      if (res.status >= 300 && res.status < 400 && res.status !== 304) continue;
      const out = new Response(res.body, res);
      out.headers.set("cache-control", cacheControl(path));
      const type = out.headers.get("content-type");
      if (type) out.headers.set("content-type", contentType(type));
      out.headers.set("accept-ranges", "bytes");
      out.headers.set("strict-transport-security", HSTS);
      if (type && type.startsWith("text/html")) return revalidated(request, out, env);
      return ranged(request, out);
    }
    return notFound(path);
  },
};
