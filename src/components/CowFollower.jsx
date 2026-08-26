import { useEffect, useRef, useState } from "react";

// A spotted cow that grazes after your cursor. Desktop + motion-OK only —
// it trails with easing and faces the way it's walking. Pure delight, pointer
// events off so it never blocks a click.
export default function CowFollower() {
  const ref = useRef(null);
  const pos = useRef({ x: -200, y: -200 });
  const target = useRef({ x: -200, y: -200 });
  const facing = useRef(1);

  const [enabled] = useState(() => {
    if (typeof window === "undefined") return false;
    const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    const coarse = window.matchMedia("(pointer: coarse)").matches;
    return !reduced && !coarse && window.innerWidth > 820;
  });

  useEffect(() => {
    if (!enabled) return;
    const onMove = (e) => { target.current = { x: e.clientX, y: e.clientY }; };
    window.addEventListener("mousemove", onMove);
    let raf;
    const tick = () => {
      const p = pos.current, t = target.current;
      const dx = t.x - p.x, dy = t.y - p.y;
      p.x += dx * 0.075;
      p.y += dy * 0.075;
      // the 🐄 emoji faces left by default, so flip it when walking right
      if (Math.abs(dx) > 0.6) facing.current = dx > 0 ? -1 : 1;
      if (ref.current) {
        // trail below-right of the pointer so it never sits under it
        ref.current.style.transform = `translate(${p.x + 16}px, ${p.y + 20}px) scaleX(${facing.current})`;
      }
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => { window.removeEventListener("mousemove", onMove); cancelAnimationFrame(raf); };
  }, [enabled]);

  if (!enabled) return null;
  return (
    <div ref={ref} className="cow-follower" aria-hidden="true">
      <span className="cow-emoji">🐄</span>
    </div>
  );
}
