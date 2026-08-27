import { useEffect, useState } from "react";

// useState that mirrors to localStorage, so view preferences (Advanced,
// screen, sort, finder inputs) survive reloads and return visits.
export function usePersistedState(key, initial) {
  const [v, setV] = useState(() => {
    try {
      const raw = localStorage.getItem(key);
      return raw != null ? JSON.parse(raw) : initial;
    } catch {
      return initial;
    }
  });
  useEffect(() => {
    try { localStorage.setItem(key, JSON.stringify(v)); } catch { /* ignore */ }
  }, [key, v]);
  return [v, setV];
}
