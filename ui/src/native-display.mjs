// A DWM thumbnail is only an overlay. Keep the authenticated VNC image
// current underneath it, including while the native compositor is absent.
export function displaySession(name, mode) {
  return mode === "local" ? /^ccbox-gpu-([a-f0-9]{32})-0$/.exec(name)?.[1] ?? null : null;
}

export function displayRect(canvas, frame, dpr, visible) {
  const hide = { head: 0, hide: true };
  if (!visible || !canvas || !frame) return hide;
  const x = Math.max(canvas.x, frame.x), y = Math.max(canvas.y, frame.y);
  const w = Math.min(canvas.x + canvas.width, frame.x + frame.width) - x;
  const h = Math.min(canvas.y + canvas.height, frame.y + frame.height) - y;
  if (!(w > 0 && h > 0)) return hide;
  return { head: 0, dpr, rect: { x: canvas.x, y: canvas.y, w: canvas.width, h: canvas.height },
    clip: { x, y, w, h }, holes: [] };
}

export function sameLocalRoute(context, id) {
  return context.mode === "local" && Boolean(id) && context.connection_id === id;
}

export function followDisplay(client, container, context, send, visible) {
  const session = displaySession(client._fbName, context().mode);
  const id = context().connection_id;
  if (!session || !window.chrome?.webview || !sameLocalRoute(context(), id)) return;
  let last = "", sent = 0, frame = 0, stopped = false;
  let tracked = null, unoccluded = false;
  // In WebView2, even a small floating control can lie between hit-test
  // samples. Let Chromium check the whole canvas, including opacity.
  const visibility = typeof IntersectionObserverEntry !== "undefined" &&
    "isVisible" in IntersectionObserverEntry.prototype
    ? new IntersectionObserver(entries => {
        const entry = entries.at(-1);
        if (entry?.target !== tracked || stopped) return;
        unoccluded = entry.isVisible;
        request();
      }, { trackVisibility: true, delay: 100 }) : null;
  const publish = data => {
    const key = JSON.stringify(data);
    if (key === last && (data.hide || performance.now() - sent < 500)) return;
    last = key;
    sent = performance.now();
    send("ccboxDisplay", { session, ...data }).catch(() => {});
  };
  const hide = () => publish({ head: 0, hide: true });
  function measure() {
    frame = 0;
    if (stopped) return;
    const canvas = container.querySelector("canvas");
    if (!canvas?.isConnected || !visible() || document.hidden || !sameLocalRoute(context(), id) ||
        document.querySelector('dialog[open], [aria-modal="true"], [role="menu"], [role="dialog"], [role="alert"], [role="tooltip"], .popup-menu, .notice, .remote-preedit, .icon-hint, .workbench-veil, .app-update-notice, .connection-banner')) return hide();
    if (visibility && tracked !== canvas) {
      visibility.disconnect();
      tracked = canvas;
      unoccluded = false;
      visibility.observe(canvas);
    }
    if (visibility && !unoccluded) return hide();
    const r = canvas.getBoundingClientRect();
    const out = displayRect(r, container.getBoundingClientRect(), window.devicePixelRatio, true);
    if (out.hide) return hide();
    const { x, y, w, h } = out.clip;
    if (x < 0 || y < 0 || x + w > innerWidth + 1 || y + h > innerHeight + 1) return hide();
    // Unknown occlusion or a transition: yield to the live canvas.
    for (const px of [x+1, x+w/2, x+w-1]) for (const py of [y+1, y+h/2, y+h-1]) {
      if (document.elementFromPoint(px, py) !== canvas) return hide();
    }
    publish(out);
  }
  const request = () => { if (!frame && !stopped) frame = requestAnimationFrame(measure); };
  const observer = new MutationObserver(request);
  observer.observe(document.body, { subtree: true, attributes: true, childList: true });
  const resize = new ResizeObserver(request);
  resize.observe(container);
  const timer = setInterval(request, 300);
  const events = ["resize", "scroll", "visibilitychange", "transitionend", "pointerdown", "focusin"];
  for (const type of events) window.addEventListener(type, request, true);
  window.addEventListener("pagehide", hide);
  request();
  return () => {
    if (stopped) return;
    stopped = true;
    observer.disconnect();
    visibility?.disconnect();
    resize.disconnect();
    cancelAnimationFrame(frame);
    clearInterval(timer);
    for (const type of events) window.removeEventListener(type, request, true);
    window.removeEventListener("pagehide", hide);
    hide();
  };
}
