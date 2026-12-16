// The app's animated background: slow red ambient light, a survey grid, a scanning band, a
// vignette and film grain. Pure CSS
// (globals.css), so it costs no JavaScript; it stops moving when the user prefers reduced motion.
export function Backdrop() {
  return (
    <div className="backdrop" aria-hidden>
      <div className="orb orb-1" />
      <div className="orb orb-2" />
      <div className="orb orb-3" />
      <div className="grid" />
      <div className="scan" />
      <div className="vignette" />
      <div className="noise" />
    </div>
  );
}
