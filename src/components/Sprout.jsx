// The farm's signature mark — a two-leaf sprout. currentColor so callers tint
// it (acid for "ripe", muted elsewhere).
export default function Sprout({ size = 14, className = "", title }) {
  return (
    <svg
      className={`sprout ${className}`}
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      aria-hidden={title ? undefined : "true"}
      role={title ? "img" : undefined}
    >
      {title && <title>{title}</title>}
      <path d="M12 22 V10" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
      <path d="M12 13 C12 8.5 8.5 6 3.5 6 C3.5 10.5 7 13 12 13 Z" fill="currentColor" opacity="0.85" />
      <path d="M12 11 C12 6.8 15.4 4.5 20.5 4.5 C20.5 8.8 17 11 12 11 Z" fill="currentColor" />
    </svg>
  );
}
