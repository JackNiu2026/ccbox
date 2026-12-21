// noVNC hides the local cursor until the server supplies a visible shape.
// Headless macOS guests may never do so, so keep a native arrow as a fallback.
export function installLocalCursorFallback(cursor, enabled) {
  // On hybrid/touch hosts noVNC otherwise appends a second mouse-following
  // canvas to document.body. Keep the OS pointer and all RFB input handlers.
  if (cursor._canvas?.style.position === "fixed") {
    const attached = cursor._target;
    if (attached) cursor.detach?.();
    cursor.attach = target => {
      cursor._target = target;
      target.style.cursor = "default";
    };
    cursor.detach = () => { cursor._target = null; };
    // The native input bridge can still select a text or link pointer.
    cursor.clear = cursor.change = cursor.move = () => {};
    if (attached) cursor.attach(attached);
    return;
  }
  if (!enabled) return;

  const change = cursor.change.bind(cursor);
  const clear = cursor.clear.bind(cursor);
  const fallback = () => {
    clear();
    cursor._target.style.cursor = "default";
  };

  cursor.clear = fallback;
  cursor.change = (rgba, hotx, hoty, w, h) => {
    for (let i = 3; i < rgba.length; i += 4) {
      if (rgba[i] !== 0) {
        change(rgba, hotx, hoty, w, h);
        return;
      }
    }
    fallback();
  };
}
