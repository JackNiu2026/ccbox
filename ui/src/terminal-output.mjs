// Bound bytes accepted by xterm but not yet parsed, including replay.
// Socket backpressure alone does not cover a stalled renderer.
export function terminalOutput(terminal, overflow, limit = 10 << 20) {
  let pending = 0;
  let detached = false;
  return (data, parsed) => {
    if (detached) return;
    const size = data.byteLength;
    if (pending + size > limit) {
      detached = true;
      overflow();
      return;
    }
    pending += size;
    terminal.write(data, () => {
      pending -= size;
      if (!detached) parsed?.();
    });
  };
}
