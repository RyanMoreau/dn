import { useEffect, useRef } from "react";

// Run `fn` immediately + every `ms`, but ONLY while the tab is visible. When
// the tab is backgrounded we stop the interval (no wasted API calls); when it
// comes back we fire once immediately and resume. `deps` restart the loop.
export function useVisiblePolling(fn, ms, deps: any[] = []) {
  const ref = useRef(fn);
  ref.current = fn;
  useEffect(() => {
    let id: ReturnType<typeof setInterval> | null = null;
    let running = false; // guard: never overlap requests if one runs long
    const tick = async () => {
      if (running) return; // a slow call is still in flight — skip this beat
      running = true;
      try {
        await ref.current();
      } finally {
        running = false;
      }
    };
    const start = () => { if (id == null) { void tick(); id = setInterval(tick, ms); } };
    const stop = () => { if (id != null) { clearInterval(id); id = null; } };
    const onVis = () => (document.hidden ? stop() : start());
    if (!document.hidden) start();
    document.addEventListener("visibilitychange", onVis);
    return () => { stop(); document.removeEventListener("visibilitychange", onVis); };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ms, ...deps]);
}
