package httpapi

import "github.com/maxim/dockup/internal/model"

// markProblems applies the single dashboard definition of a problem container:
// a failed check, an unhealthy/dead runtime, or a name reported by the last
// completed run. It returns the number of current containers marked.
func markProblems(containers []model.Container, lastRun *model.LastRun) int {
	lastRunProblems := make(map[string]struct{})
	if lastRun != nil {
		for _, name := range lastRun.Problems {
			lastRunProblems[name] = struct{}{}
		}
	}
	count := 0
	for i := range containers {
		container := &containers[i]
		_, recent := lastRunProblems[container.Name]
		container.Problem = recent ||
			container.Check.Status == model.UpdateCheckFailed ||
			container.Health == "unhealthy" ||
			container.State == "dead"
		if container.Problem {
			count++
		}
	}
	return count
}
