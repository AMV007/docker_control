export function Brand() {
  return (
    <span className="du-brand">
      <span className="du-brand__mark" aria-hidden="true">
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
      <span className="du-brand__name">DockUp</span>
    </span>
  )
}
