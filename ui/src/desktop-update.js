import { useEffect, useState } from "react";
import { api } from "./api";

export function useDesktopUpdate(version, enabled) {
  const [result, setResult] = useState(null);
  useEffect(() => {
    if (!enabled || !version) return;
    const controller = new AbortController();
    let timer;
    const check = async () => {
      let next = null;
      try {
        next = await api("/claude-desktop/update-check", undefined, "GET", {}, { signal: controller.signal });
      } catch { /* Offline or older backend. Leave the manual action available. */ }
      if (controller.signal.aborted) return;
      const matched = next?.installed === version;
      setResult(matched ? next : null);
      timer = setTimeout(check, (matched ? 60 : 10) * 60_000);
    };
    void check();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [enabled, version]);
  return result?.installed === version && typeof result?.available === "string" &&
    result.available !== version ? result.available : null;
}
