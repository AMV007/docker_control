import type { Container } from '../api/types'

export function isProblem(
  container: Container,
  lastRunProblems: ReadonlySet<string> = new Set(),
): boolean {
  return (
    container.problem === true ||
    container.check.status === 'check-failed' ||
    container.health === 'unhealthy' ||
    container.state === 'dead' ||
    lastRunProblems.has(container.name)
  )
}
