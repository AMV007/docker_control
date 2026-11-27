export function ContainersScreen() {
  return (
    <div className="du-page">
      <header className="du-page__header">
        <div>
          <p className="du-eyebrow">Dashboard</p>
          <h1 className="du-page__title">Containers</h1>
          <p className="du-page__subtitle">Auto-update policies, image status and live run progress.</p>
        </div>
      </header>
      <section className="du-empty" aria-labelledby="containers-empty-title">
        <span className="du-empty__icon" aria-hidden="true">
          <svg viewBox="0 0 48 48">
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
        </span>
        <h2 id="containers-empty-title">Dashboard foundation ready</h2>
        <p>
          Your session is active. The container list, filters and update controls will populate this
          screen as the dashboard is connected.
        </p>
      </section>
    </div>
  )
}
