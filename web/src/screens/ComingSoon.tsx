export function ComingSoonScreen({ title, description }: { title: string; description: string }) {
  return (
    <div className="du-page">
      <header className="du-page__header">
        <div>
          <p className="du-eyebrow">DockUp</p>
          <h1 className="du-page__title">{title}</h1>
          <p className="du-page__subtitle">{description}</p>
        </div>
      </header>
      <section className="du-empty" aria-labelledby="coming-soon-title">
        <h2 id="coming-soon-title">{title} is being prepared</h2>
        <p>This area is part of the DockUp foundation and will be connected in the next build step.</p>
      </section>
    </div>
  )
}
