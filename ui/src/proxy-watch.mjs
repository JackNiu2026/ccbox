// A previous poll (including a failed one) cannot overwrite a more recent mutation.
export function createProxyReader() {
  let revision = 0;
  return {
    invalidate() { revision++; },
    async read(load) {
      const request = ++revision;
      try {
        const result = await load();
        if (request === revision) return result;
      } catch (error) {
        if (request === revision) throw error;
      }
    },
  };
}

function pause(signal) {
  signal.throwIfAborted();
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      signal.removeEventListener("abort", cancel);
      resolve();
    }, 500);
    function cancel() {
      clearTimeout(timer);
      reject(signal.reason);
    }
    signal.addEventListener("abort", cancel, { once: true });
  });
}

// Cancelling the observer leaves the server-side import or switch running.
export async function waitProxyJob(id, read, signal) {
  for (;;) {
    await pause(signal);
    const current = await read(signal);
    signal.throwIfAborted();
    if (!id || current?.id !== id) throw new Error("操作已被其他任务替代，请查看当前状态");
    if (!current.running) return current;
  }
}
