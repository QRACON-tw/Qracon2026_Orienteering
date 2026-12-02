import { defineConfig } from 'astro/config';

// Remote preview only: the dev server forwards /api to a sandbox API that is bound to loopback inside the
// same container network. The sandbox only trusts its fixed local web origin, so the proxy presents that origin.
const apiProxyTarget = process.env.QRACON_API_PROXY;
const apiProxyOrigin = process.env.QRACON_API_PROXY_ORIGIN ?? 'http://localhost:4323';

export default defineConfig({
  base: '/Qracon_Orienteering/',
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
