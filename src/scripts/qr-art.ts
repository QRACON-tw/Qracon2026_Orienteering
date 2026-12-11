// Designed QR codes for QRACON printed and on-screen cards. The code is still a standard QR (error correction H,
// quiet zone, finder patterns in their usual places) so every phone and our staff scanners read it; only the
// shapes are custom: data modules are horizontal "ripple" pills, the finder patterns are rounded concentric rings,
// and a small round badge (the QRACON cat) sits in the middle, where error correction absorbs the cleared modules.
import qrcode from 'qrcode-generator';

export type ArtQrOptions = {
  dark?: string;
  light?: string;
  /** Image shown in the centre badge (URL). Omit for a plain centre. */
  logo?: string;
  /** Quiet-zone width in modules, drawn in the light colour. */
  quiet?: number;
  label?: string;
  /** Gap around each data pill, in 1/10 module (default 0.8). Larger = more "ripple", smaller = more robust. */
  gap?: number;
};

let clipSeq = 0;

export function artQrSvg(text: string, options: ArtQrOptions = {}): string {
  const dark = options.dark ?? '#111';
  const light = options.light ?? '#f6f5f1';
  const quiet = options.quiet ?? 3;
  const code = qrcode(0, 'H');
  code.addData(text);
  code.make();
  const n = code.getModuleCount();
  const U = 10;
  const gap = options.gap ?? 0.8;
  const size = (n + quiet * 2) * U;
  const at = (v: number) => ((v + quiet) * U).toFixed(2);

  const inFinder = (r: number, c: number) => (r < 8 && c < 8) || (r < 8 && c >= n - 8) || (r >= n - 8 && c < 8);
  // Centre badge: ~9% of the area, well inside what level H can recover.
  const mid = n / 2;
  const badge = options.logo ? n * 0.16 : 0;
  const cleared = (r: number, c: number) => badge > 0 && Math.hypot(c + 0.5 - mid, r + 0.5 - mid) < badge + 0.7;

  let pills = '';
  for (let r = 0; r < n; r++) {
    let start = -1;
    const flush = (end: number) => {
      if (start < 0) return;
      const len = end - start;
      const h = U - gap;
      pills += `<rect x="${(Number(at(start)) + gap / 2).toFixed(2)}" y="${(Number(at(r)) + gap / 2).toFixed(2)}" width="${(len * U - gap).toFixed(2)}" height="${h.toFixed(2)}" rx="${(h * 0.42).toFixed(2)}"/>`;
      start = -1;
    };
    for (let c = 0; c < n; c++) {
      const on = code.isDark(r, c) && !inFinder(r, c) && !cleared(r, c);
      if (on && start < 0) start = c;
      if (!on) flush(c);
    }
    flush(n);
  }

  const finder = (r0: number, c0: number) => {
    const x = Number(at(c0));
    const y = Number(at(r0));
    return `<rect x="${x}" y="${y}" width="${7 * U}" height="${7 * U}" rx="${2.1 * U}"/>`
      + `<rect x="${x + U}" y="${y + U}" width="${5 * U}" height="${5 * U}" rx="${1.4 * U}" fill="${light}"/>`
      + `<rect x="${x + 2 * U}" y="${y + 2 * U}" width="${3 * U}" height="${3 * U}" rx="${1.1 * U}"/>`;
  };

  let center = '';
  if (options.logo) {
    const id = `qa${++clipSeq}`;
    const cx = (mid + quiet) * U;
    const R = badge * U;
    center = `<circle cx="${cx}" cy="${cx}" r="${(R + 0.35 * U).toFixed(2)}" fill="${light}" stroke="${dark}" stroke-width="${(0.28 * U).toFixed(2)}"/>`
      + `<clipPath id="${id}"><circle cx="${cx}" cy="${cx}" r="${(R - 0.1 * U).toFixed(2)}"/></clipPath>`
      + `<image href="${options.logo}" x="${(cx - R).toFixed(2)}" y="${(cx - R).toFixed(2)}" width="${(2 * R).toFixed(2)}" height="${(2 * R).toFixed(2)}" preserveAspectRatio="xMidYMid slice" clip-path="url(#${id})"/>`;
  }

  const label = options.label ? ` aria-label="${options.label.replace(/"/g, '&quot;')}"` : '';
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${size} ${size}" role="img"${label} shape-rendering="geometricPrecision">`
    + `<rect width="${size}" height="${size}" fill="${light}"/>`
    + `<g fill="${dark}">${pills}${finder(0, 0)}${finder(0, n - 7)}${finder(n - 7, 0)}</g>${center}</svg>`;
}
