export default function App() {
  return (
    <main className="shell">
      <section className="intro" aria-labelledby="app-title">
        <div className="mark" aria-hidden="true">
          <svg viewBox="0 0 48 48" role="img">
            <path
              d="M10 14h28v22a4 4 0 0 1-4 4H14a4 4 0 0 1-4-4V14Z"
              fill="none"
              stroke="currentColor"
              strokeWidth="3"
            />
            <path d="M10 20h28" stroke="currentColor" strokeWidth="3" />
            <path
              d="M24 34V25m0 0-4 4m4-4 4 4"
              fill="none"
              stroke="currentColor"
              strokeWidth="3"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </div>
        <p className="eyebrow">Synology Docker auto-updater</p>
        <h1 id="app-title">DockUp</h1>
        <p className="tagline">
          Keep containers current, verify every update, and roll back automatically when
          something goes wrong.
        </p>
        <span className="pill">UI foundation ready</span>
      </section>
    </main>
  )
}
