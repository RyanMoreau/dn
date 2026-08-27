import { useEffect, useRef, useState } from "react";

// Which columns to actually render, by viewport width. We exclude hidden
// columns from the DOM entirely (not display:none) because display:none
// columns STILL claim width in `table-layout: fixed`, which was starving the
// flexible Market column on mobile.
function useVisibleCols(cols) {
  const [w, setW] = useState(typeof window !== "undefined" ? window.innerWidth : 1200);
  useEffect(() => {
    const onR = () => setW(window.innerWidth);
    window.addEventListener("resize", onR);
    return () => window.removeEventListener("resize", onR);
  }, []);
  return cols.filter((c) => !(c.hide && w < 900) && !(c.hideSm && w < 560));
}

// Fixed-row-height virtualized table. Renders only the visible window plus a
// small overscan, with spacer rows above/below so scroll height is exact.
export default function DataTable({
  cols,
  rows,
  sort,
  onSort,
  onRowClick,
  rowKey = (r) => r.coin,
  height = 620,
  rowH = 40,
  overscan = 8,
}) {
  const [scrollTop, setScrollTop] = useState(0);
  const viewportRef = useRef<HTMLDivElement>(null);
  const viewportH = height;
  const visCols = useVisibleCols(cols);

  // Re-sorting swaps every row under the reader — jump back to the top.
  useEffect(() => {
    if (viewportRef.current) viewportRef.current.scrollTop = 0;
    setScrollTop(0);
  }, [sort.key, sort.dir]);

  const total = rows.length;
  const start = Math.max(0, Math.floor(scrollTop / rowH) - overscan);
  const visible = Math.ceil(viewportH / rowH) + overscan * 2;
  const end = Math.min(total, start + visible);
  const padTop = start * rowH;
  const padBottom = Math.max(0, (total - end) * rowH);
  const slice = rows.slice(start, end);

  return (
    <div
      ref={viewportRef}
      className="tbl-wrap virt"
      style={{ maxHeight: viewportH }}
      onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}
    >
      <table className="dt">
        <thead>
          <tr>
            {visCols.map((c) => (
              <th
                key={c.key}
                onClick={() => onSort(c.key)}
                className={sort.key === c.key ? "sorted" : ""}
                style={{ ...(c.w ? { width: c.w } : {}), ...(c.align === "left" ? { textAlign: "left" } : {}) }}
              >
                {c.label}
                {sort.key === c.key && <span className="arr">{sort.dir < 0 ? "▾" : "▴"}</span>}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {padTop > 0 && (
            <tr className="spacer" aria-hidden="true">
              <td colSpan={visCols.length} style={{ height: padTop }} />
            </tr>
          )}
          {slice.map((r) => (
            <tr key={rowKey(r)} onClick={() => onRowClick?.(r)}>
              {visCols.map((c) => (
                <td
                  key={c.key}
                  className={c.key === "coin" ? "" : "num"}
                  style={c.align === "left" ? { textAlign: "left" } : undefined}
                >
                  {c.fmt(r)}
                </td>
              ))}
            </tr>
          ))}
          {padBottom > 0 && (
            <tr className="spacer" aria-hidden="true">
              <td colSpan={visCols.length} style={{ height: padBottom }} />
            </tr>
          )}
        </tbody>
      </table>
    </div>
  );
}
