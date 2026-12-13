// In-page QR scanner for station check-in codes. Uses the native BarcodeDetector where available and falls
// back to jsQR (iOS Safari has no BarcodeDetector). Only same-site /c/<code> (check-in) and /p/ (poster) links are followed.
type Detector = { detect(source: HTMLVideoElement | HTMLCanvasElement): Promise<{ rawValue: string }[]> };

const base = import.meta.env.BASE_URL.replace(/\/?$/, '/');
const overlay = document.querySelector<HTMLElement>('[data-scanner]');
const entry = document.querySelector<HTMLButtonElement>('[data-scan-entry]');

if (overlay && entry) {
  const video = overlay.querySelector<HTMLVideoElement>('[data-scanner-video]')!;
  const status = overlay.querySelector<HTMLElement>('[data-scanner-status]')!;
  const close = overlay.querySelector<HTMLButtonElement>('[data-scanner-close]')!;
  const canvas = document.createElement('canvas');
  const context = canvas.getContext('2d', { willReadFrequently: true })!;
  let stream: MediaStream | null = null;
  let session = 0;
  // Zoom: the camera's own zoom when it has one (most Android phones), otherwise a digital zoom that enlarges the
  // picture and decodes only the centre crop, so a small or far QR code can still be read.
  const zoomBox = overlay.querySelector<HTMLElement>('[data-scanner-zoom]')!;
  const zoomLabel = zoomBox.querySelector<HTMLOutputElement>('[data-zoom-label]')!;
  let zoom = 1;
  let zoomMin = 1;
  let zoomMax = 4;
  let hardwareZoom = false;
  async function setZoom(value: number) {
    zoom = Math.min(zoomMax, Math.max(zoomMin, value));
    zoomLabel.textContent = `${zoom.toFixed(1).replace(/\.0$/, '')}×`;
    const track = stream?.getVideoTracks()[0];
    if (hardwareZoom && track) {
      try { await track.applyConstraints({ advanced: [{ zoom } as MediaTrackConstraintSet] }); video.style.transform = ''; return; } catch { hardwareZoom = false; }
    }
    video.style.transform = zoom > 1 ? `scale(${zoom})` : '';
  }
  function setupZoom() {
    const track = stream?.getVideoTracks()[0];
    const caps = (track?.getCapabilities?.() ?? {}) as { zoom?: { min: number; max: number; step?: number } };
    hardwareZoom = Boolean(caps.zoom && caps.zoom.max > caps.zoom.min);
    zoomMin = hardwareZoom ? caps.zoom!.min : 1;
    zoomMax = hardwareZoom ? Math.min(caps.zoom!.max, 8) : 4;
    zoomBox.hidden = false;
    void setZoom(zoomMin);
  }
  // Two-finger pinch: the zoom follows the ratio between the current and the starting finger distance.
  const pointers = new Map<number, { x: number; y: number }>();
  let pinchStart = 0;
  let pinchZoom = 1;
  const gap = () => { const [a, b] = [...pointers.values()]; return Math.hypot(a.x - b.x, a.y - b.y); };
  overlay.addEventListener('pointerdown', (event) => {
    if ((event.target as Element).closest('[data-scanner-close]')) return;
    pointers.set(event.pointerId, { x: event.clientX, y: event.clientY });
    if (pointers.size === 2) { pinchStart = gap(); pinchZoom = zoom; }
  });
  overlay.addEventListener('pointermove', (event) => {
    if (!pointers.has(event.pointerId)) return;
    pointers.set(event.pointerId, { x: event.clientX, y: event.clientY });
    if (pointers.size === 2 && pinchStart > 0) void setZoom(pinchZoom * gap() / pinchStart);
  });
  const release = (event: PointerEvent) => { pointers.delete(event.pointerId); pinchStart = 0; };
  overlay.addEventListener('pointerup', release);
  overlay.addEventListener('pointercancel', release);
  // With digital zoom only the centre 1/zoom of the picture is decoded.
  const cropOf = (frame: HTMLVideoElement) => {
    const scaleDigital = hardwareZoom ? 1 : zoom;
    const width = frame.videoWidth / scaleDigital;
    const height = frame.videoHeight / scaleDigital;
    return { sx: (frame.videoWidth - width) / 2, sy: (frame.videoHeight - height) / 2, width, height };
  };

  const checkinTarget = (text: string) => {
    try {
      const url = new URL(text.trim());
      if (url.origin !== location.origin) return null;
      const prefix = `${base}c/`;
      if (url.pathname.startsWith(prefix) && (url.pathname.length > prefix.length || url.searchParams.has('k'))) return url;
      // Poster QR codes (…/p/?t=SERIAL) are accepted too; the poster page handles the collection and sign-in.
      const poster = `${base}p/`;
      if (url.pathname.startsWith(`${base}b/`)) return url;
      // Quantum logic-gate cards (…/games/logic-gates/?g=TOKEN) open the game in this tab, so the sign-in carries over.
      if (url.pathname.startsWith(`${base}games/logic-gates/`) && url.searchParams.has('g')) return url;
      return url.pathname.startsWith(poster) && /^[0-9A-HJKMNP-TV-Z]{10}$/.test(url.searchParams.get('t') ?? url.pathname.slice(poster.length).replace(/\/$/, '')) ? url : null;
    } catch {
      return null;
    }
  };

  function stop() {
    session += 1;
    stream?.getTracks().forEach((track) => track.stop());
    stream = null;
    video.srcObject = null;
    video.style.transform = '';
    zoomBox.hidden = true;
    zoom = 1;
    pointers.clear();
    overlay!.hidden = true;
    entry!.focus();
  }

  async function makeDecoder(): Promise<(frame: HTMLVideoElement) => Promise<string[]>> {
    const Native = (window as unknown as { BarcodeDetector?: new (o: { formats: string[] }) => Detector }).BarcodeDetector;
    if (Native) {
      try {
        const detector = new Native({ formats: ['qr_code'] });
        return async (frame) => {
          if (hardwareZoom || zoom <= 1) return (await detector.detect(frame)).map((hit) => hit.rawValue);
          const { sx, sy, width, height } = cropOf(frame);
          if (!width || !height) return [];
          canvas.width = Math.round(width);
          canvas.height = Math.round(height);
          context.drawImage(frame, sx, sy, width, height, 0, 0, canvas.width, canvas.height);
          return (await detector.detect(canvas)).map((hit) => hit.rawValue);
        };
      } catch { /* fall through to jsQR */ }
    }
    const { default: jsQR } = await import('jsqr');
    return async (frame) => {
      const width = frame.videoWidth;
      const height = frame.videoHeight;
      if (!width || !height) return [];
      const crop = cropOf(frame);
      const scale = Math.min(1, 720 / Math.max(crop.width, crop.height));
      canvas.width = Math.round(crop.width * scale);
      canvas.height = Math.round(crop.height * scale);
      context.drawImage(frame, crop.sx, crop.sy, crop.width, crop.height, 0, 0, canvas.width, canvas.height);
      const image = context.getImageData(0, 0, canvas.width, canvas.height);
      const hit = jsQR(image.data, image.width, image.height, { inversionAttempts: 'dontInvert' });
      return hit ? [hit.data] : [];
    };
  }

  async function start() {
    const current = ++session;
    overlay!.hidden = false;
    close.focus();
    status.textContent = '正在開啟相機…';
    if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) {
      status.textContent = '此連線無法使用相機（需 HTTPS）。請改用手機相機掃描。';
      return;
    }
    try {
      const media = await navigator.mediaDevices.getUserMedia({ video: { facingMode: { ideal: 'environment' } }, audio: false });
      if (current !== session) { media.getTracks().forEach((track) => track.stop()); return; }
      stream = media;
      video.srcObject = media;
      await video.play();
      setupZoom();
    } catch {
      if (current === session) status.textContent = '無法開啟相機，請確認已允許相機權限。';
      return;
    }
    const decode = await makeDecoder();
    status.textContent = '請將簽到或海報的 QR Code 對準框內';
    let warned = false;
    while (current === session) {
      try {
        for (const text of await decode(video)) {
          let target = checkinTarget(text);
          // A lanyard link is followed only when it is really a venue fragment, never to switch to someone's card.
          if (target && target.pathname.startsWith(`${base}b/`)) {
            const { isFragmentSerial } = await import('./poster-tap');
            if (!(await isFragmentSerial(target.searchParams.get('c') ?? ''))) target = null;
          }
          if (target) {
            status.textContent = '已讀取，前往簽到…';
            stop();
            location.assign(target.href);
            return;
          }
          if (!warned) { status.textContent = '這不是 QRACON 的簽到或海報 QR Code。'; warned = true; }
        }
      } catch { /* a single bad frame is not fatal */ }
      await new Promise((resolve) => setTimeout(resolve, 200));
    }
  }

  entry.addEventListener('click', () => void start());
  close.addEventListener('click', stop);
  overlay.addEventListener('keydown', (event) => { if (event.key === 'Escape') stop(); });
  document.addEventListener('visibilitychange', () => { if (document.hidden && !overlay.hidden) stop(); });
}
