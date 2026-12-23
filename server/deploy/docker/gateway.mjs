// Remote preview web server (runs inside the `web` container, no dependencies).
// Builds the Astro site, serves the static output with cache-safe headers, rebuilds on every source change and
// tells open pages to reload. /api is forwarded to the sandbox API on loopback, presenting the sandbox's fixed
// local web origin. Static output with hashed asset names keeps CDN caches (Cloudflare) from serving stale CSS/JS.
import { spawn } from 'node:child_process';
import { createReadStream, existsSync, renameSync, rmSync, statSync, watch } from 'node:fs';
import http from 'node:http';
import path from 'node:path';

const APP = process.env.APP_DIR ?? '/app';
const PORT = Number(process.env.PORT ?? 12019);
const BASE = '/Qracon_Orienteering/';
const API_TARGET = new URL(process.env.QRACON_API_PROXY ?? 'http://127.0.0.1:18080');
// 量子邏輯閘 service (QRACON-tw/Qracon2026_QuantumGate): /api/qgate/* goes to its own process (2026-12-10).
const QGATE_TARGET = new URL(process.env.QGATE_API_PROXY ?? 'http://127.0.0.1:18090');
const API_ORIGIN = process.env.QRACON_API_PROXY_ORIGIN ?? 'http://localhost:4323';
// Astro builds into dist/; a finished build is moved to SERVE so requests never see a half-written tree.
const BUILD_OUT = path.join(APP, 'dist');
const DIST = path.join(APP, '.preview-serve');
const OLD = path.join(APP, '.preview-old');

const log = (...parts) => console.log(new Date().toISOString(), ...parts);
const MIME = {
  '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8', '.svg': 'image/svg+xml', '.png': 'image/png', '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg', '.webp': 'image/webp', '.ico': 'image/x-icon', '.woff2': 'font/woff2', '.txt': 'text/plain; charset=utf-8',
};

// --- build loop -------------------------------------------------------------------------------------------
let building = false;
let buildAgain = false;
let buildVersion = Date.now();
const clients = new Set();

function runBuild() {
  return new Promise((resolve) => {
    const child = spawn('npx', ['astro', 'build'], { cwd: APP, stdio: ['ignore', 'pipe', 'pipe'] });
    let output = '';
    child.stdout.on('data', (chunk) => { output += chunk; });
    child.stderr.on('data', (chunk) => { output += chunk; });
    child.on('close', (code) => resolve({ ok: code === 0, output }));
  });
}

async function build() {
  if (building) { buildAgain = true; return; }
  building = true;
  do {
    buildAgain = false;
    const started = Date.now();
    const result = await runBuild();
    if (result.ok) {
      rmSync(OLD, { recursive: true, force: true });
      if (existsSync(DIST)) renameSync(DIST, OLD);
      renameSync(BUILD_OUT, DIST);
      rmSync(OLD, { recursive: true, force: true });
      buildVersion = Date.now();
      log(`build ok in ${Date.now() - started} ms`);
      for (const client of clients) client.write(`data: ${buildVersion}\n\n`);
    } else {
      log('build failed; keeping the previous output\n' + result.output.split('\n').slice(-25).join('\n'));
    }
  } while (buildAgain);
  building = false;
}

let timer;
const scheduleBuild = () => { clearTimeout(timer); timer = setTimeout(build, 400); };
// API-only mode (PRODUCTION_SITE set) serves no pages, so it neither builds nor watches the site.
const API_ONLY = Boolean(process.env.PRODUCTION_SITE);
if (!API_ONLY) {
  for (const dir of ['src', 'public']) watch(path.join(APP, dir), { recursive: true }, scheduleBuild);
  watch(APP, (_event, file) => { if (['astro.config.mjs', 'tsconfig.json'].includes(String(file))) scheduleBuild(); });
}

// --- live reload snippet --------------------------------------------------------------------------------
const RELOAD_SNIPPET = `<script>(()=>{let v=null;const s=new EventSource('/__preview/events');s.onmessage=(e)=>{if(v&&e.data!==v)location.reload();v=e.data;};})();</script>`;

// --- http -----------------------------------------------------------------------------------------------
const API_SECURITY_HEADERS = {
  'x-content-type-options': 'nosniff',
  'x-frame-options': 'DENY',
  'referrer-policy': 'no-referrer',
  'content-security-policy': "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'",
  'strict-transport-security': 'max-age=31536000',
};

function proxyApi(request, response) {
  const target = request.url.startsWith('/api/qgate/') ? QGATE_TARGET : API_TARGET;
  const headers = { ...request.headers, host: target.host };
  // Requests from this preview host itself are presented with the sandbox's trusted origin; any other origin
  // (the production site on GitHub Pages) is passed through so the API applies its own CORS allow-list.
  const own = new Set([`https://${request.headers.host}`, `http://${request.headers.host}`, API_ORIGIN]);
  if (headers.origin && own.has(headers.origin)) headers.origin = API_ORIGIN;
  const upstream = http.request({ hostname: target.hostname, port: target.port, method: request.method, path: request.url, headers }, (reply) => {
    // The qgate service sets no security headers of its own; give every /api reply the same set as the main API.
    response.writeHead(reply.statusCode ?? 502, { ...API_SECURITY_HEADERS, ...reply.headers });
    reply.pipe(response);
  });
  upstream.on('error', () => {
    if (!response.headersSent) response.writeHead(503, { 'content-type': 'application/json' });
    response.end('{"error":"preview_api_unavailable"}');
  });
  request.pipe(upstream);
}

function sendFile(response, file, status = 200) {
  const ext = path.extname(file).toLowerCase();
  const hashed = file.includes(`${path.sep}_astro${path.sep}`);
  const headers = {
    'content-type': MIME[ext] ?? 'application/octet-stream',
    'cache-control': hashed ? 'public, max-age=31536000, immutable' : 'no-cache, no-store, must-revalidate',
    'x-content-type-options': 'nosniff',
  };
  if (ext === '.html') {
    import('node:fs/promises').then(({ readFile }) => readFile(file, 'utf8')).then((html) => {
      const body = html.includes('</body>') ? html.replace('</body>', `${RELOAD_SNIPPET}</body>`) : html + RELOAD_SNIPPET;
      response.writeHead(status, headers);
      response.end(body);
    }).catch(() => { response.writeHead(500); response.end(); });
    return;
  }
  response.writeHead(status, headers);
  createReadStream(file).pipe(response);
}

function resolveStatic(urlPath) {
  if (!urlPath.startsWith(BASE)) return null;
  let relative;
  try { relative = decodeURIComponent(urlPath.slice(BASE.length)); } catch { return null; }
  const target = path.normalize(path.join(DIST, relative));
  if (target !== DIST && !target.startsWith(DIST + path.sep)) return null;
  if (existsSync(target) && statSync(target).isFile()) return target;
  const index = path.join(target, 'index.html');
  if (existsSync(index)) return index;
  return null;
}

http.createServer((request, response) => {
  const url = new URL(request.url ?? '/', 'http://preview.local');
  if (url.pathname === '/api' || url.pathname.startsWith('/api/')) return proxyApi(request, response);
  // API-only mode: once PRODUCTION_SITE is set (e.g. https://qracon.entangletech.tw/2026/orienteering/), this host
  // serves only /api and sends every website path to the production site, keeping the path and query.
  if (process.env.PRODUCTION_SITE) {
    const target = new URL(process.env.PRODUCTION_SITE);
    let rest = url.pathname.startsWith(BASE) ? url.pathname.slice(BASE.length) : url.pathname.replace(/^\/+/, '');
    let search = url.search;
    // Cards / poster tags written with the old path form (…/b/<serial>) become the query form the static
    // production site serves (…/b/?c=<serial>, …/p/?t=<serial>).
    const legacy = /^([bp])\/([0-9A-HJKMNP-TV-Z]{10})\/?$/.exec(rest);
    if (legacy) { search = `?${legacy[1] === 'b' ? 'c' : 't'}=${legacy[2]}`; rest = `${legacy[1]}/`; }
    response.writeHead(301, { location: `${target.href.replace(/\/?$/, '/')}${rest}${search}`, 'cache-control': 'no-store' });
    return response.end();
  }
  if (url.pathname === '/__preview/events') {
    response.writeHead(200, { 'content-type': 'text/event-stream', 'cache-control': 'no-cache, no-transform', connection: 'keep-alive', 'x-accel-buffering': 'no' });
    response.write(`data: ${buildVersion}\n\n`);
    clients.add(response);
    const keepAlive = setInterval(() => response.write(': ping\n\n'), 20000);
    request.on('close', () => { clearInterval(keepAlive); clients.delete(response); });
    return;
  }
  if (url.pathname === '/' || url.pathname === BASE.slice(0, -1)) {
    response.writeHead(302, { location: BASE });
    return response.end();
  }
  if (request.method !== 'GET' && request.method !== 'HEAD') { response.writeHead(405); return response.end(); }
  const file = resolveStatic(url.pathname);
  if (file) return sendFile(response, file);
  // Same behaviour as the static host: unknown paths get 404.html (which also serves /b/<token>).
  const notFound = path.join(DIST, '404.html');
  if (existsSync(notFound)) return sendFile(response, notFound, 404);
  response.writeHead(404, { 'content-type': 'text/plain; charset=utf-8' });
  response.end(building ? 'building…' : 'not found');
}).listen(PORT, '0.0.0.0', () => log(`preview on :${PORT}${BASE}`));

if (!API_ONLY) await build();
