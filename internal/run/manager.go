package run

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/model"
	"github.com/maxim/dockup/internal/notify"
	"github.com/maxim/dockup/internal/policy"
	"github.com/maxim/dockup/internal/registry"
	"github.com/maxim/dockup/internal/updater"
)

const (
	StepList  = "list"
	StepCheck = "check"

	completedRunLimit = 20
)

// Errors returned by the manager.
var (
	ErrBusy           = errors.New("a run is already in progress")
	ErrClosed         = errors.New("run manager is shutting down")
	ErrTargetRequired = errors.New("container is required for this run")
)

// Store is the persistence slice the run manager needs.
type Store interface {
	Settings() (model.Settings, error)
	Policies() (map[string]model.Policy, error)
	SaveCheck(name string, result model.CheckResult) error
	SaveLastRun(model.LastRun) error
}

// CheckFunc performs one registry check.
type CheckFunc func(ctx context.Context, image string, localDigests []string, credentials []model.RegistryCredential) model.CheckResult

// Notifier delivers run notifications.
type Notifier interface {
	Notify(ctx context.Context, event notify.Event)
}

// Config configures the run manager.
type Config struct {
	Engine   docker.Engine
	Store    Store
	Updater  *updater.Updater
	Checker  CheckFunc
	Notifier Notifier
	Logger   *slog.Logger
	Context  context.Context
}

// Spec describes a run request.
type Spec struct {
	Kind      model.RunKind
	Trigger   model.Trigger
	Container string
}

type containerResult struct {
	Name    string
	Kind    string
	Status  string
	Message string
}

type entry struct {
	run  model.Run
	done chan struct{}
}

// Manager serializes runs and publishes progress snapshots.
type Manager struct {
	engine   docker.Engine
	store    Store
	updater  *updater.Updater
	checker  CheckFunc
	notifier Notifier
	log      *slog.Logger
	ctx      context.Context

	mu      sync.Mutex
	closed  bool
	active  *entry
	runs    map[string]*entry
	order   []string
	subs    map[int]chan model.Run
	nextSub int
}

// New creates a run manager.
func New(cfg Config) *Manager {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Context == nil {
		cfg.Context = context.Background()
	}
	if cfg.Checker == nil {
		cfg.Checker = registry.NewChecker(cfg.Logger).Check
	}
	return &Manager{
		engine:   cfg.Engine,
		store:    cfg.Store,
		updater:  cfg.Updater,
		checker:  cfg.Checker,
		notifier: cfg.Notifier,
		log:      cfg.Logger,
		ctx:      cfg.Context,
		runs:     map[string]*entry{},
		subs:     map[int]chan model.Run{},
	}
}

// Start reserves the run slot and executes the run in the background.
func (m *Manager) Start(spec Spec) (model.Run, error) {
	if spec.Kind != model.RunCheck && spec.Kind != model.RunUpdate && spec.Kind != model.RunCheckUpdate {
		return model.Run{}, fmt.Errorf("unknown run kind %q", spec.Kind)
	}
	if spec.Kind == model.RunUpdate && spec.Container == "" {
		return model.Run{}, ErrTargetRequired
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return model.Run{}, ErrClosed
	}
	if m.active != nil {
		m.mu.Unlock()
		return model.Run{}, ErrBusy
	}
	run := model.Run{
		ID:        newID(),
		Kind:      spec.Kind,
		Trigger:   spec.Trigger,
		State:     model.RunRunning,
		StartedAt: time.Now().UTC(),
		Steps:     make([]model.RunStep, 0, 16),
	}
	e := &entry{run: run, done: make(chan struct{})}
	m.active = e
	m.runs[run.ID] = e
	m.publishLocked(run)
	started := cloneRun(run)
	m.mu.Unlock()

	m.log.Info("run started", "run_id", run.ID, "kind", spec.Kind, "trigger", spec.Trigger, "container", spec.Container)
	go m.execute(e, spec)
	return started, nil
}

// StartAndWait starts a run and waits for its completion.
func (m *Manager) StartAndWait(ctx context.Context, spec Spec) (model.RunSummary, error) {
	started, err := m.Start(spec)
	if err != nil {
		return model.RunSummary{}, err
	}
	m.mu.Lock()
	e := m.runs[started.ID]
	m.mu.Unlock()
	if e == nil {
		return model.RunSummary{}, errors.New("run disappeared")
	}

	select {
	case <-e.done:
	case <-ctx.Done():
		return m.snapshotSummary(e), ctx.Err()
	}
	m.mu.Lock()
	snapshot := cloneRun(e.run)
	m.mu.Unlock()
	if snapshot.State == model.RunFailed {
		return snapshot.Summary, errors.New(snapshot.Error)
	}
	return snapshot.Summary, nil
}

// Shutdown stops accepting runs and waits for the active one to finish.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	m.closed = true
	active := m.active
	done := (<-chan struct{})(nil)
	if active != nil {
		done = active.done
	}
	m.mu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for active run: %w", ctx.Err())
	}
}

// Current returns the active run snapshot.
func (m *Manager) Current() (model.Run, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active == nil {
		return model.Run{}, false
	}
	return cloneRun(m.active.run), true
}

// Get returns a run by ID.
func (m *Manager) Get(id string) (model.Run, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.runs[id]
	if !ok {
		return model.Run{}, false
	}
	return cloneRun(e.run), true
}

// Subscribe returns a latest-value progress channel and an unsubscribe func.
func (m *Manager) Subscribe() (<-chan model.Run, func()) {
	ch := make(chan model.Run, 1)
	m.mu.Lock()
	id := m.nextSub
	m.nextSub++
	m.subs[id] = ch
	if m.active != nil {
		ch <- cloneRun(m.active.run)
	}
	m.mu.Unlock()
	return ch, func() {
		m.mu.Lock()
		if existing, ok := m.subs[id]; ok {
			delete(m.subs, id)
			close(existing)
		}
		m.mu.Unlock()
	}
}

func (m *Manager) execute(e *entry, spec Spec) {
	summary, results, err := m.perform(m.ctx, e, spec)
	finished := time.Now().UTC()
	lastRun := model.LastRun{
		At:       finished,
		Kind:     spec.Kind,
		Trigger:  spec.Trigger,
		Result:   model.RunResultFor(summary, err),
		Summary:  summary,
		Problems: problemContainers(results),
	}
	if saveErr := m.store.SaveLastRun(lastRun); saveErr != nil {
		m.log.Error("save last run", "error", saveErr)
	}

	m.mu.Lock()
	e.run.Summary = summary
	e.run.FinishedAt = &finished
	if err != nil {
		e.run.State = model.RunFailed
		e.run.Error = err.Error()
	} else {
		e.run.State = model.RunFinished
	}
	m.active = nil
	m.order = append(m.order, e.run.ID)
	if len(m.order) > completedRunLimit {
		oldest := m.order[0]
		m.order = m.order[1:]
		if old := m.runs[oldest]; old != nil && old != e {
			delete(m.runs, oldest)
		}
	}
	m.publishLocked(e.run)
	m.log.Info("run finished", "run_id", e.run.ID, "kind", e.run.Kind, "state", e.run.State,
		"checked", summary.Checked, "updated", summary.Updated, "failed", summary.Failed, "rolled_back", summary.RolledBack)
	close(e.done)
	m.mu.Unlock()

	m.sendNotifications(spec, e.run, results)
}

func (m *Manager) perform(ctx context.Context, e *entry, spec Spec) (model.RunSummary, []containerResult, error) {
	settings, err := m.store.Settings()
	if err != nil {
		return model.RunSummary{}, nil, fmt.Errorf("load settings: %w", err)
	}
	credentials := settings.Registries
	healthTimeout := time.Duration(settings.Health.TimeoutSeconds) * time.Second
	settle := time.Duration(settings.Health.SettleSeconds) * time.Second

	switch spec.Kind {
	case model.RunCheck:
		if spec.Container != "" {
			return m.runCheckOne(ctx, e, spec, credentials)
		}
		return m.runCheckAll(ctx, e, spec, credentials)
	case model.RunUpdate:
		return m.runUpdateOne(ctx, e, spec, credentials, healthTimeout, settle)
	case model.RunCheckUpdate:
		return m.runCheckUpdateAll(ctx, e, spec, credentials, healthTimeout, settle)
	default:
		return model.RunSummary{}, nil, fmt.Errorf("unknown run kind %q", spec.Kind)
	}
}

func (m *Manager) runCheckOne(ctx context.Context, e *entry, spec Spec, credentials []model.RegistryCredential) (model.RunSummary, []containerResult, error) {
	containers, err := m.engine.List(ctx)
	if err != nil {
		return model.RunSummary{}, nil, fmt.Errorf("list containers: %w", err)
	}
	container, ok := findContainer(containers, spec.Container)
	if !ok {
		return model.RunSummary{}, nil, fmt.Errorf("container %q not found", spec.Container)
	}

	var summary model.RunSummary
	results := []containerResult{}
	result := m.checkOne(ctx, e, container, credentials)
	addCheckSummary(&summary, result)
	results = append(results, containerResult{Name: container.Name, Kind: string(model.RunCheck), Status: string(result.Status), Message: result.Error})
	return summary, results, nil
}

func (m *Manager) runCheckAll(ctx context.Context, e *entry, spec Spec, credentials []model.RegistryCredential) (model.RunSummary, []containerResult, error) {
	targets, err := m.enabledContainers(ctx, e)
	if err != nil {
		return model.RunSummary{}, nil, err
	}

	var summary model.RunSummary
	results := make([]containerResult, 0, len(targets))
	for _, container := range targets {
		result := m.checkOne(ctx, e, container, credentials)
		addCheckSummary(&summary, result)
		results = append(results, containerResult{Name: container.Name, Kind: string(model.RunCheck), Status: string(result.Status), Message: result.Error})
	}
	return summary, results, nil
}

func (m *Manager) runUpdateOne(ctx context.Context, e *entry, spec Spec, credentials []model.RegistryCredential, healthTimeout, settle time.Duration) (model.RunSummary, []containerResult, error) {
	if m.updater == nil {
		return model.RunSummary{}, nil, errors.New("updater is not configured")
	}
	var summary model.RunSummary
	opts := m.updateOptions(e, spec, credentials, healthTimeout, settle)
	entry, err := m.updater.Update(ctx, spec.Container, opts)
	addUpdateSummary(&summary, entry)
	m.markUpToDate(entry)
	results := []containerResult{{Name: entry.Container, Kind: string(model.RunUpdate), Status: string(entry.Status), Message: entry.Message}}
	if err != nil && entry.Status == model.HistoryFailed {
		m.log.Warn("manual update failed", "run_id", e.run.ID, "container", entry.Container, "error", err)
	}
	return summary, results, nil
}

func (m *Manager) runCheckUpdateAll(ctx context.Context, e *entry, spec Spec, credentials []model.RegistryCredential, healthTimeout, settle time.Duration) (model.RunSummary, []containerResult, error) {
	if m.updater == nil {
		return model.RunSummary{}, nil, errors.New("updater is not configured")
	}
	targets, err := m.enabledContainers(ctx, e)
	if err != nil {
		return model.RunSummary{}, nil, err
	}

	var summary model.RunSummary
	results := make([]containerResult, 0, len(targets)*2)
	for _, container := range targets {
		result := m.checkOne(ctx, e, container, credentials)
		addCheckSummary(&summary, result)
		results = append(results, containerResult{Name: container.Name, Kind: string(model.RunCheck), Status: string(result.Status), Message: result.Error})
		if result.Status != model.UpdateAvailable {
			continue
		}

		opts := m.updateOptions(e, spec, credentials, healthTimeout, settle)
		entry, err := m.updater.Update(ctx, container.Name, opts)
		addUpdateSummary(&summary, entry)
		m.markUpToDate(entry)
		results = append(results, containerResult{Name: entry.Container, Kind: string(model.RunUpdate), Status: string(entry.Status), Message: entry.Message})
		if err != nil && entry.Status == model.HistoryFailed {
			m.log.Warn("automatic update failed", "run_id", e.run.ID, "container", entry.Container, "error", err)
		}
	}
	return summary, results, nil
}

func (m *Manager) enabledContainers(ctx context.Context, e *entry) ([]model.Container, error) {
	m.step(e, "", StepList, "started", "")
	containers, err := m.engine.List(ctx)
	if err != nil {
		m.step(e, "", StepList, "failed", err.Error())
		return nil, fmt.Errorf("list containers: %w", err)
	}
	policies, err := m.store.Policies()
	if err != nil {
		m.step(e, "", StepList, "failed", err.Error())
		return nil, fmt.Errorf("load policies: %w", err)
	}
	targets := make([]model.Container, 0, len(containers))
	for _, container := range containers {
		policy.Apply(&container, policies)
		if container.AutoUpdate {
			targets = append(targets, container)
		}
	}
	m.step(e, "", StepList, "done", fmt.Sprintf("%d enabled container(s)", len(targets)))
	return targets, nil
}

func (m *Manager) checkOne(ctx context.Context, e *entry, container model.Container, credentials []model.RegistryCredential) model.CheckResult {
	m.step(e, container.Name, StepCheck, "started", container.Image)
	result := m.checker(ctx, container.Image, container.RepoDigests, credentials)
	if err := m.store.SaveCheck(container.Name, result); err != nil {
		m.log.Error("save check result", "run_id", e.run.ID, "container", container.Name, "error", err)
	}
	status := "done"
	message := string(result.Status)
	if result.Status == model.UpdateCheckFailed {
		status = "failed"
		message = result.Error
	}
	m.step(e, container.Name, StepCheck, status, message)
	return result
}

func (m *Manager) updateOptions(e *entry, spec Spec, credentials []model.RegistryCredential, healthTimeout, settle time.Duration) updater.Options {
	return updater.Options{
		Trigger:       spec.Trigger,
		RunID:         e.run.ID,
		HealthTimeout: healthTimeout,
		Settle:        settle,
		CredentialFor: func(image string) *model.RegistryCredential {
			return registry.CredentialFor(image, credentials)
		},
		Progress: func(step model.RunStep) {
			m.appendStep(e, step)
		},
	}
}

func (m *Manager) step(e *entry, container, step, status, message string) {
	m.appendStep(e, model.RunStep{
		Time:      time.Now().UTC(),
		Container: container,
		Step:      step,
		Status:    status,
		Message:   message,
	})
}

func (m *Manager) appendStep(e *entry, step model.RunStep) {
	m.mu.Lock()
	e.run.Steps = append(e.run.Steps, step)
	m.publishLocked(e.run)
	m.mu.Unlock()
}

func (m *Manager) publishLocked(run model.Run) {
	snapshot := cloneRun(run)
	for _, ch := range m.subs {
		select {
		case ch <- snapshot:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- snapshot:
			default:
			}
		}
	}
}

func (m *Manager) snapshotSummary(e *entry) model.RunSummary {
	m.mu.Lock()
	defer m.mu.Unlock()
	return e.run.Summary
}

func (m *Manager) sendNotifications(spec Spec, run model.Run, results []containerResult) {
	if m.notifier == nil {
		return
	}
	var installed, failed, checkErrors []notify.ContainerEvent
	for _, result := range results {
		switch {
		case result.Kind == string(model.RunCheck) && result.Status == string(model.UpdateCheckFailed):
			checkErrors = append(checkErrors, notify.ContainerEvent{Name: result.Name, Status: "check-failed", Message: result.Message})
		case result.Kind == string(model.RunUpdate) && result.Status == string(model.HistorySuccess):
			installed = append(installed, notify.ContainerEvent{Name: result.Name, Status: result.Status, Message: result.Message})
		case result.Kind == string(model.RunUpdate) && (result.Status == string(model.HistoryFailed) || result.Status == string(model.HistoryRolledBack)):
			failed = append(failed, notify.ContainerEvent{Name: result.Name, Status: result.Status, Message: result.Message})
		}
	}
	at := run.FinishedAt
	if at == nil {
		finished := time.Now().UTC()
		at = &finished
	}
	dispatch := func(event notify.Event) {
		if len(event.Containers) == 0 {
			return
		}
		event.Trigger = spec.Trigger
		event.Summary = run.Summary
		event.At = *at
		m.notifier.Notify(context.Background(), event)
	}
	dispatch(notify.Event{Type: notify.EventUpdateInstalled, Containers: installed})
	dispatch(notify.Event{Type: notify.EventUpdateFailed, Containers: failed})
	dispatch(notify.Event{Type: notify.EventCheckError, Containers: checkErrors})
}

func (m *Manager) markUpToDate(entry model.HistoryEntry) {
	if entry.Status != model.HistorySuccess {
		return
	}
	result := model.CheckResult{
		Status:       model.UpdateUpToDate,
		RemoteDigest: entry.ToDigest,
		CheckedAt:    time.Now().UTC(),
	}
	if err := m.store.SaveCheck(entry.Container, result); err != nil {
		m.log.Error("save post-update check", "container", entry.Container, "error", err)
	}
}

func addCheckSummary(summary *model.RunSummary, result model.CheckResult) {
	summary.Checked++
	switch result.Status {
	case model.UpdateAvailable:
		summary.Outdated++
	case model.UpdateUpToDate:
		summary.UpToDate++
	case model.UpdateCheckFailed:
		summary.Failed++
	default:
		summary.Skipped++
	}
}

func addUpdateSummary(summary *model.RunSummary, entry model.HistoryEntry) {
	switch entry.Status {
	case model.HistorySuccess:
		summary.Updated++
	case model.HistorySkipped:
		summary.Skipped++
	case model.HistoryRolledBack:
		summary.RolledBack++
	default:
		summary.Failed++
	}
}

func problemContainers(results []containerResult) []string {
	problems := make([]string, 0)
	seen := make(map[string]struct{})
	for _, result := range results {
		failed := false
		switch model.RunKind(result.Kind) {
		case model.RunCheck:
			failed = result.Status == string(model.UpdateCheckFailed)
		case model.RunUpdate:
			failed = result.Status == string(model.HistoryFailed) || result.Status == string(model.HistoryRolledBack)
		}
		if !failed {
			continue
		}
		if _, ok := seen[result.Name]; ok {
			continue
		}
		seen[result.Name] = struct{}{}
		problems = append(problems, result.Name)
	}
	return problems
}

func findContainer(containers []model.Container, name string) (model.Container, bool) {
	for _, container := range containers {
		if container.Name == name {
			return container, true
		}
	}
	return model.Container{}, false
}

func newID() string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err == nil {
		return hex.EncodeToString(raw[:])
	}
	return strings.ReplaceAll(time.Now().UTC().Format("20060102150405.000000000"), ".", "")
}

func cloneRun(run model.Run) model.Run {
	out := run
	out.Steps = append([]model.RunStep{}, run.Steps...)
	if run.FinishedAt != nil {
		finished := *run.FinishedAt
		out.FinishedAt = &finished
	}
	return out
}
