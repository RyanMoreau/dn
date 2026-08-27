// Dotted-underline term with a hover tooltip. `down` pops below (for the top
// rail, which would clip an upward tooltip).
export default function Tip({ children, text, down = false }) {
  return (
    <span className={`tip ${down ? "tip-d" : ""}`} tabIndex={0}>
      {children}
      <span className="tip-pop" role="tooltip">{text}</span>
    </span>
  );
}
