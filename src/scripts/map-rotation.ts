// Large 3D island map. The world (MAP_WORLD, larger than the phone screen) lies on a sea plane that fades into
// fog at the horizon. A camera orbits a ground target:
//   one finger (or left mouse)        → turn left/right and tilt, from almost top-down down to eye level
//   two fingers (or right/middle/Shift)→ move the map; pinch (or wheel) → zoom
// Islands stay HTML buttons (artwork, status and number, accessible names) drawn as upright billboards over the
// WebGL sea: each frame they are positioned at their projected ground point and scaled by perspective depth.
import { MAP_WORLD } from '../data/map-islands';

type MapRotationOptions = {
  stage: HTMLElement;
  image: HTMLImageElement;
  islandButtons: HTMLButtonElement[];
  status: HTMLElement;
};

export type MapRotationController = {
  turn: (direction: -1 | 1) => void;
  reset: () => void;
};

const FIELD_OF_VIEW = 40;
const SEA_COLOR = 0xd4d4d4;
const MIN_ELEVATION = (4 * Math.PI) / 180; // eye level, just above the water
const MAX_ELEVATION = (84 * Math.PI) / 180; // almost straight down
const DEFAULT_ELEVATION = (52 * Math.PI) / 180;
const MIN_DISTANCE = 2.2;
const STEP = Math.PI / 12;

export async function createMapRotation({ stage, image, islandButtons, status }: MapRotationOptions): Promise<MapRotationController> {
  const THREE = await import('three');
  const renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true, powerPreference: 'low-power' });
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 1.25));
  renderer.outputColorSpace = THREE.SRGBColorSpace;
  renderer.setClearColor(SEA_COLOR, 0);

  const canvas = renderer.domElement;
  canvas.className = 'map-canvas';
  canvas.setAttribute('aria-hidden', 'true');

  const scene = new THREE.Scene();
  scene.background = null;
  scene.fog = new THREE.Fog(SEA_COLOR, 18, 46);
  const camera = new THREE.PerspectiveCamera(FIELD_OF_VIEW, 1, 0.05, 120);

  // Sea: the artwork tiles (mirrored, so seams line up) across a plane much larger than the island world,
  // so the water reaches the horizon when the camera is lowered to eye level.
  const textureLoader = new THREE.TextureLoader();
  const seaSize = 120;
  const seaMaterial = new THREE.MeshBasicMaterial({ color: 0xffffff, side: THREE.DoubleSide, toneMapped: false });
  const sea = new THREE.Mesh(new THREE.PlaneGeometry(seaSize, seaSize), seaMaterial);
  sea.rotation.x = -Math.PI / 2;
  scene.add(sea);
  let seaTexture: import('three').Texture | undefined;

  const listenerAbort = new AbortController();
  let animationFrame = 0;
  let renderScheduled = 0;
  let stageWidth = 1;
  let stageHeight = 1;
  let maxDistance = 30;

  // Orbit state: target on the ground, azimuth around it, elevation above the horizon, distance from target.
  const view = { x: 0, z: 0, azimuth: 0, elevation: DEFAULT_ELEVATION, distance: 9 };
  const home = { ...view };

  type Billboard = { button: HTMLButtonElement; x: number; z: number; width: number; height: number };
  const billboards: Billboard[] = [];

  const clampView = (next: typeof view) => ({
    x: THREE.MathUtils.clamp(next.x, -MAP_WORLD.width / 2, MAP_WORLD.width / 2),
    z: THREE.MathUtils.clamp(next.z, -MAP_WORLD.height / 2, MAP_WORLD.height / 2),
    azimuth: ((next.azimuth % (Math.PI * 2)) + Math.PI * 2) % (Math.PI * 2),
    elevation: THREE.MathUtils.clamp(next.elevation, MIN_ELEVATION, MAX_ELEVATION),
    distance: THREE.MathUtils.clamp(next.distance, MIN_DISTANCE, maxDistance),
  });

  function placeCamera() {
    const horizontal = Math.cos(view.elevation) * view.distance;
    camera.position.set(
      view.x + Math.sin(view.azimuth) * horizontal,
      Math.max(0.12, Math.sin(view.elevation) * view.distance),
      view.z + Math.cos(view.azimuth) * horizontal,
    );
    // Looking slightly above the target at low angles keeps the horizon in frame.
    const lift = (1 - view.elevation / MAX_ELEVATION) * 0.35;
    camera.lookAt(view.x, lift, view.z);
    camera.updateMatrixWorld(true);
  }

  function stageBounds() {
    const rect = stage.getBoundingClientRect();
    stageWidth = Math.max(1, rect.width);
    stageHeight = Math.max(1, rect.height);
    renderer.setSize(stageWidth, stageHeight, false);
    camera.aspect = stageWidth / stageHeight;
    camera.updateProjectionMatrix();
    // Zooming out stops once the whole world fits from straight above.
    const halfFov = THREE.MathUtils.degToRad(FIELD_OF_VIEW / 2);
    const fitHeight = (MAP_WORLD.height / 2) / Math.tan(halfFov);
    const fitWidth = (MAP_WORLD.width / 2) / (Math.tan(halfFov) * camera.aspect);
    maxDistance = Math.max(fitHeight, fitWidth) * 1.05;
    Object.assign(view, clampView(view));
  }

  const projected = new THREE.Vector3();
  const cameraSpace = new THREE.Vector3();
  function renderFrame() {
    placeCamera();
    // Fog only softens the far horizon: it moves out as the camera pulls back, so zooming out never dims the map.
    const fogState = scene.fog as import('three').Fog;
    fogState.near = view.distance * 1.6 + 6;
    fogState.far = view.distance * 4 + 18;
    renderer.render(scene, camera);
    const focal = (stageHeight / 2) / Math.tan(THREE.MathUtils.degToRad(FIELD_OF_VIEW / 2));
    const fog = scene.fog as import('three').Fog;
    for (const billboard of billboards) {
      cameraSpace.set(billboard.x, 0, billboard.z).applyMatrix4(camera.matrixWorldInverse);
      const depth = -cameraSpace.z;
      const style = billboard.button.style;
      if (depth < 0.15) { style.visibility = 'hidden'; continue; }
      projected.set(billboard.x, 0, billboard.z).project(camera);
      const sx = (projected.x + 1) * stageWidth / 2;
      const sy = (1 - projected.y) * stageHeight / 2;
      const scale = focal / depth;
      const width = billboard.width * scale;
      const height = billboard.height * scale;
      const offscreen = sx < -width || sx > stageWidth + width || sy < -height * 0.2 || sy > stageHeight + height;
      if (offscreen || width < 6) { style.visibility = 'hidden'; continue; }
      style.visibility = '';
      // Anchor the artwork's base (a little above its bottom edge) to the ground point.
      style.left = `${sx}px`;
      style.top = `${sy - height * 0.42}px`;
      style.width = `${Math.max(width, 10)}px`;
      style.height = `${Math.max(height, 10)}px`;
      style.zIndex = String(Math.round(10000 - depth * 100));
      style.opacity = String(THREE.MathUtils.clamp(1 - (depth - fog.near) / (fog.far - fog.near), 0, 1));
      // Very small islands keep a finger-sized hit area through the button's min-width/min-height.
      billboard.button.classList.toggle('is-tiny', width < 56);
    }
  }

  function scheduleRender() {
    if (renderScheduled) return;
    renderScheduled = requestAnimationFrame(() => {
      renderScheduled = 0;
      renderFrame();
    });
  }

  function applyView(next: Partial<typeof view>, immediate = false) {
    Object.assign(view, clampView({ ...view, ...next }));
    if (immediate) renderFrame(); else scheduleRender();
  }

  function announce() {
    const turn = Math.round((view.azimuth * 180) / Math.PI);
    const tilt = Math.round((view.elevation * 180) / Math.PI);
    status.textContent = `目前視角：方位 ${turn} 度，仰角 ${tilt} 度，縮放 ${Math.round((home.distance / view.distance) * 100)}%`;
  }

  function animateView(target: Partial<typeof view>) {
    cancelAnimationFrame(animationFrame);
    const from = { ...view };
    const to = clampView({ ...view, ...target });
    // Turn the short way round.
    let deltaAzimuth = to.azimuth - from.azimuth;
    if (deltaAzimuth > Math.PI) deltaAzimuth -= Math.PI * 2;
    if (deltaAzimuth < -Math.PI) deltaAzimuth += Math.PI * 2;
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      applyView(to, true);
      announce();
      return;
    }
    const startedAt = performance.now();
    const duration = 320;
    const step = (now: number) => {
      const progress = Math.min(1, (now - startedAt) / duration);
      const t = 1 - Math.pow(1 - progress, 3);
      applyView({
        x: from.x + (to.x - from.x) * t,
        z: from.z + (to.z - from.z) * t,
        azimuth: from.azimuth + deltaAzimuth * t,
        elevation: from.elevation + (to.elevation - from.elevation) * t,
        distance: from.distance + (to.distance - from.distance) * t,
      }, true);
      if (progress < 1) animationFrame = requestAnimationFrame(step);
      else announce();
    };
    animationFrame = requestAnimationFrame(step);
  }

  async function loadIsland(button: HTMLButtonElement) {
    const art = button.querySelector<HTMLImageElement>('.map-island-art');
    if (!art) return;
    let loaded3d = false;
    if (button.dataset.image3d) {
      art.src = button.dataset.image3d;
      try { await art.decode(); loaded3d = true; } catch { /* keep the 2D artwork */ }
    }
    if (!loaded3d && button.dataset.image2d) {
      art.src = button.dataset.image2d;
      try { await art.decode(); } catch { /* the button still works without artwork */ }
    }
    const u = Number.parseFloat(button.dataset.u ?? '0.5');
    const v = Number.parseFloat(button.dataset.v ?? '0.5');
    const size = Number.parseFloat(button.dataset.size ?? '0.06');
    const width = size * MAP_WORLD.width;
    const ratio = art.naturalWidth ? art.naturalHeight / art.naturalWidth : 0.62;
    billboards.push({ button, x: (u - 0.5) * MAP_WORLD.width, z: (v - 0.5) * MAP_WORLD.height, width, height: width * ratio });
  }

  function clearOverlay() {
    stage.classList.remove('is-map-rotatable', 'is-dragging', 'is-world-map');
    for (const button of islandButtons) {
      for (const property of ['left', 'top', 'width', 'height', 'z-index', 'opacity', 'visibility']) button.style.removeProperty(property);
      button.classList.remove('is-tiny');
      const art = button.querySelector<HTMLImageElement>('.map-island-art');
      if (art && button.dataset.image2d) art.src = button.dataset.image2d;
    }
    canvas.remove();
    window.dispatchEvent(new Event('resize'));
  }

  const dispose = () => {
    cancelAnimationFrame(animationFrame);
    cancelAnimationFrame(renderScheduled);
    listenerAbort.abort();
    seaTexture?.dispose();
    sea.geometry.dispose();
    seaMaterial.dispose();
    clearOverlay();
    renderer.dispose();
  };

  canvas.addEventListener('webglcontextlost', (event: Event) => {
    event.preventDefault();
    dispose();
    status.textContent = '立體地圖已停止；仍可直接選擇島嶼。';
  }, { once: true });

  try {
    if (!image.complete || !image.naturalWidth) await image.decode();
    seaTexture = await textureLoader.loadAsync(image.currentSrc || image.src);
    seaTexture.colorSpace = THREE.SRGBColorSpace;
    seaTexture.wrapS = THREE.MirroredRepeatWrapping;
    seaTexture.wrapT = THREE.MirroredRepeatWrapping;
    // Center the artwork on the map origin so the initial camera sees its designed contour pattern,
    // rather than the blank corner that lands at the origin with an even tile count.
    seaTexture.center.set(0.5, 0.5);
    // One tile covers half the world's height and keeps the artwork's own aspect ratio.
    const tileHeight = MAP_WORLD.height / 2;
    const tileWidth = tileHeight * (image.naturalWidth / image.naturalHeight);
    seaTexture.repeat.set(seaSize / tileWidth, seaSize / tileHeight);
    seaTexture.anisotropy = Math.min(8, renderer.capabilities.getMaxAnisotropy());
    seaMaterial.map = seaTexture;
    seaMaterial.needsUpdate = true;
    await Promise.all(islandButtons.map(loadIsland));
    stage.prepend(canvas);
    stage.classList.add('is-map-rotatable', 'is-world-map');
    stageBounds();
    // Start over the middle of the world, close enough that islands read clearly (about two bands in view).
    Object.assign(home, clampView({ x: 0, z: 0, azimuth: 0, elevation: DEFAULT_ELEVATION, distance: Math.min(9, maxDistance) }));
    Object.assign(view, home);
    renderFrame();
  } catch (error) {
    dispose();
    throw error;
  }
  announce();

  // ---- gestures ------------------------------------------------------------------------------------------
  const pointers = new Map<number, { x: number; y: number }>();
  let gestureMoved = 0;
  let mousePan = false;
  let pinchDistance = 0;
  const raycaster = new THREE.Raycaster();
  const ground = new THREE.Plane(new THREE.Vector3(0, 1, 0), 0);

  function groundHit(clientX: number, clientY: number) {
    const rect = stage.getBoundingClientRect();
    raycaster.setFromCamera(new THREE.Vector2(((clientX - rect.left) / rect.width) * 2 - 1, -((clientY - rect.top) / rect.height) * 2 + 1), camera);
    const hit = raycaster.ray.intersectPlane(ground, new THREE.Vector3());
    // Ignore points too close to the horizon, where a tiny finger move would fling the map.
    return hit && hit.distanceTo(camera.position) < 40 ? hit : null;
  }

  const points = () => [...pointers.values()];
  const midpoint = () => { const list = points(); return { x: list.reduce((s, p) => s + p.x, 0) / list.length, y: list.reduce((s, p) => s + p.y, 0) / list.length }; };
  const spread = () => { const [a, b] = points(); return a && b ? Math.hypot(a.x - b.x, a.y - b.y) : 0; };

  function panBetween(from: { x: number; y: number }, to: { x: number; y: number }) {
    placeCamera();
    const a = groundHit(from.x, from.y);
    const b = groundHit(to.x, to.y);
    if (!a || !b) return;
    applyView({ x: view.x + (a.x - b.x), z: view.z + (a.z - b.z) });
  }

  function zoomBy(factor: number) {
    applyView({ distance: view.distance * factor });
  }

  stage.addEventListener('pointerdown', (event) => {
    if (event.pointerType === 'mouse' && event.button > 2) return;
    cancelAnimationFrame(animationFrame);
    if (pointers.size === 0) {
      gestureMoved = 0;
      mousePan = event.pointerType === 'mouse' && (event.button === 1 || event.button === 2 || event.shiftKey);
    }
    pointers.set(event.pointerId, { x: event.clientX, y: event.clientY });
    if (pointers.size === 2) pinchDistance = spread();
    if (event.button === 1) event.preventDefault();
  }, { signal: listenerAbort.signal });

  stage.addEventListener('pointermove', (event) => {
    const previous = pointers.get(event.pointerId);
    if (!previous) return;
    const before = midpoint();
    const current = { x: event.clientX, y: event.clientY };
    pointers.set(event.pointerId, current);
    gestureMoved += Math.abs(current.x - previous.x) + Math.abs(current.y - previous.y);
    if (gestureMoved > 6 && !stage.hasPointerCapture(event.pointerId)) {
      stage.classList.add('is-dragging');
      try { stage.setPointerCapture(event.pointerId); } catch { /* pointer may already have ended */ }
    }
    if (pointers.size >= 2) {
      panBetween(before, midpoint());
      const nextSpread = spread();
      if (pinchDistance > 0 && nextSpread > 0) zoomBy(pinchDistance / nextSpread);
      pinchDistance = nextSpread;
    } else if (mousePan) {
      panBetween(previous, current);
    } else {
      applyView({
        azimuth: view.azimuth - ((current.x - previous.x) / stageWidth) * Math.PI,
        elevation: view.elevation + ((current.y - previous.y) / stageHeight) * (Math.PI / 2),
      });
    }
  }, { signal: listenerAbort.signal });

  const endPointer = (event: PointerEvent) => {
    if (!pointers.delete(event.pointerId)) return;
    pinchDistance = pointers.size === 2 ? spread() : 0;
    if (pointers.size === 0) {
      stage.classList.remove('is-dragging');
      mousePan = false;
      announce();
    }
  };
  stage.addEventListener('pointerup', endPointer, { signal: listenerAbort.signal });
  stage.addEventListener('pointercancel', endPointer, { signal: listenerAbort.signal });
  // A drag that started on an island must not open it on release.
  stage.addEventListener('click', (event) => {
    if (gestureMoved > 6) {
      event.preventDefault();
      event.stopPropagation();
      gestureMoved = 0;
    }
  }, { capture: true, signal: listenerAbort.signal });
  stage.addEventListener('contextmenu', (event) => event.preventDefault(), { signal: listenerAbort.signal });
  stage.addEventListener('wheel', (event) => {
    event.preventDefault();
    zoomBy(Math.exp(event.deltaY * 0.0015));
    window.clearTimeout(wheelAnnounce);
    wheelAnnounce = window.setTimeout(announce, 300);
  }, { passive: false, signal: listenerAbort.signal });
  let wheelAnnounce = 0;

  stage.addEventListener('keydown', (event) => {
    if (event.target !== stage || event.altKey || event.ctrlKey || event.metaKey) return;
    const tilt = THREE.MathUtils.degToRad(8);
    const keys: Record<string, Partial<typeof view>> = {
      ArrowLeft: { azimuth: view.azimuth + STEP },
      ArrowRight: { azimuth: view.azimuth - STEP },
      ArrowUp: { elevation: view.elevation + tilt },
      ArrowDown: { elevation: view.elevation - tilt },
      '+': { distance: view.distance / 1.25 },
      '=': { distance: view.distance / 1.25 },
      '-': { distance: view.distance * 1.25 },
      Home: { ...home },
    };
    const target = keys[event.key];
    if (!target) return;
    event.preventDefault();
    animateView(target);
  }, { signal: listenerAbort.signal });

  window.addEventListener('resize', () => {
    stageBounds();
    renderFrame();
  }, { passive: true, signal: listenerAbort.signal });

  return {
    turn: (direction) => animateView({ azimuth: view.azimuth - direction * STEP }),
    reset: () => animateView({ ...home }),
  };
}
