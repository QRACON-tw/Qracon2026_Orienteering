import { defineConfig } from 'astro/config';

// Remote preview only: the dev server forwards /api to a sandbox API that is bound to loopback inside the
// same container network. The sandbox only trusts its fixed local web origin, so the proxy presents that origin.
const apiProxyTarget = process.env.QRACON_API_PROXY;
const apiProxyOrigin = process.env.QRACON_API_PROXY_ORIGIN ?? 'http://localhost:4323';

// Deployment path: preview uses /Qracon_Orienteering/; GitHub Pages builds pass ASTRO_BASE_PATH (e.g. /2026/orienteering)
// and ASTRO_SITE. The base always ends with a slash because the app joins paths as `${base}b/`.
const basePath = `${(process.env.ASTRO_BASE_PATH ?? '/Qracon_Orienteering').replace(/\/+$/, '')}/`;

export default defineConfig({
  site: process.env.ASTRO_SITE,
  base: basePath,
  vite: apiProxyTarget
    ? {
        server: {
          allowedHosts: true,
          proxy: {
            '/api': {
              target: apiProxyTarget,
              configure: (proxy) => {
                proxy.on('proxyReq', (request) => {
                  if (request.getHeader('origin')) request.setHeader('origin', apiProxyOrigin);
                });
              },
            },
          },
        },
      }
    : {},
});
