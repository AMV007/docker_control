package updater

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"

	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/docker/fake"
	"github.com/maxim/dockup/internal/model"
	"github.com/maxim/dockup/internal/store"
)

const (
	oldDigest = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	newDigest = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
)

func newHarness(t *testing.T) (*fake.Engine, *store.Store, *Updater) {
	t.Helper()
	return newHarnessWithLogger(t, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func newHarnessWithLogger(t *testing.T, logger *slog.Logger) (*fake.Engine, *store.Store, *Updater) {
	t.Helper()
	engine := fake.New()
	st, err := store.Open(filepath.Join(t.TempDir(), "dockup.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return engine, st, New(engine, st, logger)
}

func testContainer(name, image string, running bool) container.InspectResponse {
	inspect := fake.SimpleContainer(name, image, running)
	inspect.ID = "old-" + name
	inspect.Image = "sha256:old-" + name
	inspect.Config.Labels["com.docker.compose.project"] = "stack"
	inspect.Config.Labels["com.docker.compose.service"] = name
	inspect.NetworkSettings.Networks["bridge"] = &network.EndpointSettings{}
	return inspect
}

func progressCollector() (func(model.RunStep), *[]model.RunStep) {
	steps := []model.RunStep{}
	return func(step model.RunStep) { steps = append(steps, step) }, &steps
}

func callsContain(calls []string, want string) bool {
	for _, call := range calls {
		if call == want {
			return true
		}
	}
	return false
}

func callsContainPrefix(calls []string, prefix string) bool {
	for _, call := range calls {
		if strings.HasPrefix(call, prefix) {
			return true
		}
	}
	return false
}

func TestUpdateLogsIncludeRunID(t *testing.T) {
	var logs bytes.Buffer
	engine, _, updater := newHarnessWithLogger(t, slog.New(slog.NewJSONHandler(&logs, nil)))
	engine.AddContainer(testContainer("web", "nginx:1.27", true), []string{"nginx@" + oldDigest})
	engine.SetPull("nginx:1.27", docker.PullResult{
		ImageID:     "sha256:new",
		RepoDigests: []string{"nginx@" + newDigest},
	}, nil)

	if _, err := updater.Update(context.Background(), "web", Options{
		Trigger: model.TriggerManual,
		RunID:   "run-log",
	}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if !strings.Contains(logs.String(), `"run_id":"run-log"`) {
		t.Fatalf("update logs do not contain run_id: %s", logs.String())
	}
}

func TestUpdateSuccess(t *testing.T) {
	engine, st, updater := newHarness(t)
	inspect := testContainer("web", "nginx:1.27", true)
	engine.AddContainer(inspect, []string{"nginx@" + oldDigest})
	engine.SetPull("nginx:1.27", docker.PullResult{
		ImageID:     "sha256:new",
		RepoDigests: []string{"nginx@" + newDigest},
	}, nil)

	progress, steps := progressCollector()
	entry, err := updater.Update(context.Background(), "web", Options{
		Trigger:  model.TriggerManual,
		RunID:    "run-1",
		Progress: progress,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if entry.Status != model.HistorySuccess {
		t.Fatalf("status = %q message = %q", entry.Status, entry.Message)
	}
	if entry.ID == 0 || entry.RunID != "run-1" || entry.Project != "stack" {
		t.Fatalf("entry = %+v", entry)
	}
	if entry.FromImageID != "sha256:old-web" || entry.ToImageID != "sha256:new" {
		t.Fatalf("image ids = %q -> %q", entry.FromImageID, entry.ToImageID)
	}
	if entry.FromDigest != oldDigest || entry.ToDigest != newDigest {
		t.Fatalf("digests = %q -> %q", entry.FromDigest, entry.ToDigest)
	}

	updated, ok := engine.Get("web")
	if !ok {
		t.Fatal("updated container not found")
	}
	if updated.ID == "old-web" || !updated.State.Running {
		t.Fatalf("updated container = %+v", updated.State)
	}
	if updated.Config.Image != "nginx:1.27" || updated.Config.Labels["com.docker.compose.project"] != "stack" {
		t.Fatalf("updated config = %+v", updated.Config)
	}
	if _, ok := engine.Get("old-web"); ok {
		t.Fatal("previous container was not removed")
	}

	calls := engine.Calls()
	for _, want := range []string{
		"pull:nginx:1.27",
		"stop:old-web",
		"create:web",
		"start:fake-1",
		"wait:fake-1",
		"remove:old-web",
	} {
		if !callsContain(calls, want) {
			t.Fatalf("missing call %q in %v", want, calls)
		}
	}
	if !callsContainPrefix(calls, "rename:old-web:web-dockup-old-") {
		t.Fatalf("rename call missing: %v", calls)
	}

	if !hasStep(*steps, StepHealth, "done") || !hasStep(*steps, StepPull, "done") {
		t.Fatalf("progress steps = %+v", *steps)
	}

	history, total, err := st.History(model.HistoryFilter{})
	if err != nil || total != 1 {
		t.Fatalf("history total=%d err=%v", total, err)
	}
	if history[0].Status != model.HistorySuccess || history[0].Container != "web" {
		t.Fatalf("history entry = %+v", history[0])
	}
}

func TestUpdateAlreadyUpToDate(t *testing.T) {
	engine, st, updater := newHarness(t)
	inspect := testContainer("web", "nginx:1.27", true)
	engine.AddContainer(inspect, []string{"nginx@" + oldDigest})
	engine.SetPull("nginx:1.27", docker.PullResult{ImageID: "sha256:old-web"}, nil)

	entry, err := updater.Update(context.Background(), "web", Options{Trigger: model.TriggerManual})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if entry.Status != model.HistorySkipped || !strings.Contains(entry.Message, "up to date") {
		t.Fatalf("entry = %+v", entry)
	}
	if got := engine.Calls(); len(got) != 1 || got[0] != "pull:nginx:1.27" {
		t.Fatalf("calls = %v", got)
	}
	history, total, _ := st.History(model.HistoryFilter{})
	if total != 1 || history[0].Status != model.HistorySkipped {
		t.Fatalf("history = %+v total=%d", history, total)
	}
}

func TestUpdatePullFailureLeavesContainerUntouched(t *testing.T) {
	engine, st, updater := newHarness(t)
	engine.AddContainer(testContainer("web", "nginx:1.27", true), []string{"nginx@" + oldDigest})
	engine.SetPull("nginx:1.27", docker.PullResult{}, errors.New("registry denied"))

	entry, err := updater.Update(context.Background(), "web", Options{Trigger: model.TriggerManual})
	if err == nil || !strings.Contains(err.Error(), "registry denied") {
		t.Fatalf("error = %v", err)
	}
	if entry.Status != model.HistoryFailed {
		t.Fatalf("status = %q", entry.Status)
	}

	stored, ok := engine.Get("web")
	if !ok || stored.ID != "old-web" || !stored.State.Running {
		t.Fatalf("container changed: %+v", stored.State)
	}
	if calls := engine.Calls(); len(calls) != 1 {
		t.Fatalf("calls = %v", calls)
	}
	history, total, _ := st.History(model.HistoryFilter{})
	if total != 1 || history[0].Status != model.HistoryFailed {
		t.Fatalf("history = %+v", history)
	}
}

func TestUpdateUnsupportedContainer(t *testing.T) {
	engine, _, updater := newHarness(t)
	inspect := testContainer("web", "nginx:1.27", true)
	inspect.HostConfig.AutoRemove = true
	engine.AddContainer(inspect, nil)

	entry, err := updater.Update(context.Background(), "web", Options{Trigger: model.TriggerManual})
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("error = %v", err)
	}
	if entry.Status != model.HistorySkipped {
		t.Fatalf("status = %q", entry.Status)
	}
	if calls := engine.Calls(); len(calls) != 0 {
		t.Fatalf("calls = %v", calls)
	}
}

func TestUpdateRollsBackUnhealthyContainer(t *testing.T) {
	engine, st, updater := newHarness(t)
	engine.AddContainer(testContainer("web", "nginx:1.27", true), []string{"nginx@" + oldDigest})
	engine.SetPull("nginx:1.27", docker.PullResult{ImageID: "sha256:new", RepoDigests: []string{"nginx@" + newDigest}}, nil)
	engine.SetWaitError("web", errors.New("container is unhealthy"))

	progress, steps := progressCollector()
	entry, err := updater.Update(context.Background(), "web", Options{Trigger: model.TriggerManual, Progress: progress})
	if err == nil || !strings.Contains(err.Error(), "health check failed") {
		t.Fatalf("error = %v", err)
	}
	if entry.Status != model.HistoryRolledBack {
		t.Fatalf("status = %q message = %q", entry.Status, entry.Message)
	}
	if !strings.Contains(entry.Message, "previous container restored") {
		t.Fatalf("message = %q", entry.Message)
	}

	restored, ok := engine.Get("web")
	if !ok {
		t.Fatal("previous container was not restored")
	}
	if restored.ID != "old-web" || !restored.State.Running {
		t.Fatalf("restored container = %+v", restored.State)
	}
	if _, ok := engine.Get("fake-1"); ok {
		t.Fatal("failed container was not removed")
	}
	calls := engine.Calls()
	if !callsContain(calls, "remove:fake-1") || !callsContain(calls, "rename:old-web:web") || !callsContain(calls, "start:old-web") {
		t.Fatalf("rollback calls = %v", calls)
	}
	if !hasStep(*steps, StepRollback, "done") {
		t.Fatalf("rollback progress missing: %+v", *steps)
	}

	history, total, _ := st.History(model.HistoryFilter{})
	if total != 1 || history[0].Status != model.HistoryRolledBack {
		t.Fatalf("history = %+v", history)
	}
}

func TestUpdateRollsBackCreateFailure(t *testing.T) {
	engine, _, updater := newHarness(t)
	engine.AddContainer(testContainer("web", "nginx:1.27", true), []string{"nginx@" + oldDigest})
	engine.SetPull("nginx:1.27", docker.PullResult{ImageID: "sha256:new"}, nil)
	engine.SetCreateError(errors.New("name conflict"))

	entry, err := updater.Update(context.Background(), "web", Options{Trigger: model.TriggerManual})
	if err == nil || !strings.Contains(err.Error(), "name conflict") {
		t.Fatalf("error = %v", err)
	}
	if entry.Status != model.HistoryRolledBack {
		t.Fatalf("status = %q", entry.Status)
	}
	restored, ok := engine.Get("web")
	if !ok || restored.ID != "old-web" || !restored.State.Running {
		t.Fatalf("restored container = %+v", restored.State)
	}
}

func TestUpdateStoppedContainerStaysStopped(t *testing.T) {
	engine, st, updater := newHarness(t)
	engine.AddContainer(testContainer("web", "nginx:1.27", false), []string{"nginx@" + oldDigest})
	engine.SetPull("nginx:1.27", docker.PullResult{ImageID: "sha256:new"}, nil)

	entry, err := updater.Update(context.Background(), "web", Options{Trigger: model.TriggerManual})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if entry.Status != model.HistorySuccess {
		t.Fatalf("status = %q", entry.Status)
	}
	updated, ok := engine.Get("web")
	if !ok || updated.State.Running {
		t.Fatalf("container running = %v", updated.State.Running)
	}
	calls := engine.Calls()
	if callsContainPrefix(calls, "start:") || callsContainPrefix(calls, "wait:") {
		t.Fatalf("stopped container was started: %v", calls)
	}
	history, _, _ := st.History(model.HistoryFilter{})
	if len(history) != 1 || history[0].Status != model.HistorySuccess {
		t.Fatalf("history = %+v", history)
	}
}

func TestUpdateReportsRollbackFailure(t *testing.T) {
	engine, _, updater := newHarness(t)
	engine.AddContainer(testContainer("web", "nginx:1.27", true), []string{"nginx@" + oldDigest})
	engine.SetPull("nginx:1.27", docker.PullResult{ImageID: "sha256:new"}, nil)
	engine.SetStartError(errors.New("cannot start"))

	entry, err := updater.Update(context.Background(), "web", Options{Trigger: model.TriggerManual})
	if err == nil || !strings.Contains(err.Error(), "rollback failed") {
		t.Fatalf("error = %v", err)
	}
	if entry.Status != model.HistoryFailed {
		t.Fatalf("status = %q", entry.Status)
	}
	if !strings.Contains(entry.Message, "rollback failed") {
		t.Fatalf("message = %q", entry.Message)
	}
	restored, ok := engine.Get("web")
	if !ok || restored.ID != "old-web" {
		t.Fatalf("previous container was not renamed back: %+v", restored)
	}
}

func TestUpdateRestoresStaticNetworkOnRollback(t *testing.T) {
	engine, _, updater := newHarness(t)
	inspect := testContainer("web", "nginx:1.27", true)
	inspect.NetworkSettings.Networks["stack_default"] = &network.EndpointSettings{
		Aliases:    []string{"web"},
		IPAMConfig: &network.EndpointIPAMConfig{IPv4Address: "172.20.0.10"},
	}
	engine.AddContainer(inspect, []string{"nginx@" + oldDigest})
	engine.SetPull("nginx:1.27", docker.PullResult{ImageID: "sha256:new"}, nil)
	engine.SetWaitError("web", errors.New("unhealthy"))

	entry, err := updater.Update(context.Background(), "web", Options{Trigger: model.TriggerManual})
	if err == nil || entry.Status != model.HistoryRolledBack {
		t.Fatalf("entry = %+v err = %v", entry, err)
	}

	calls := engine.Calls()
	if !callsContain(calls, "disconnect:old-web:stack_default") {
		t.Fatalf("static network was not released: %v", calls)
	}
	if !callsContain(calls, "connect:old-web:stack_default") {
		t.Fatalf("static network was not restored: %v", calls)
	}
	restored, ok := engine.Get("web")
	if !ok {
		t.Fatal("container not restored")
	}
	if _, ok := restored.NetworkSettings.Networks["stack_default"]; !ok {
		t.Fatalf("networks = %+v", restored.NetworkSettings.Networks)
	}
}

func hasStep(steps []model.RunStep, step, status string) bool {
	for _, item := range steps {
		if item.Step == step && item.Status == status {
			return true
		}
	}
	return false
}

type cancelCreateEngine struct {
	*fake.Engine
	cancel context.CancelFunc
}

func (e *cancelCreateEngine) Create(context.Context, docker.CreateSpec) (string, error) {
	e.cancel()
	return "", errors.New("create failed after cancel")
}

func (e *cancelCreateEngine) Stop(ctx context.Context, id string, timeout *int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return e.Engine.Stop(ctx, id, timeout)
}

func (e *cancelCreateEngine) Remove(ctx context.Context, id string, volumes bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return e.Engine.Remove(ctx, id, volumes)
}

func (e *cancelCreateEngine) Rename(ctx context.Context, id, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return e.Engine.Rename(ctx, id, name)
}

func (e *cancelCreateEngine) Start(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return e.Engine.Start(ctx, id)
}

func TestRollbackSurvivesCanceledContext(t *testing.T) {
	base := fake.New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	engine := &cancelCreateEngine{Engine: base, cancel: cancel}
	st, err := store.Open(filepath.Join(t.TempDir(), "dockup.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	updater := New(engine, st, logger)

	base.AddContainer(testContainer("web", "nginx:1.27", true), []string{"nginx@" + oldDigest})
	base.SetPull("nginx:1.27", docker.PullResult{ImageID: "sha256:new", RepoDigests: []string{"nginx@" + newDigest}}, nil)

	entry, err := updater.Update(ctx, "web", Options{Trigger: model.TriggerManual})
	if err == nil || !strings.Contains(err.Error(), "create failed after cancel") {
		t.Fatalf("error = %v", err)
	}
	if entry.Status != model.HistoryRolledBack {
		t.Fatalf("status = %q message = %q", entry.Status, entry.Message)
	}
	restored, ok := base.Get("web")
	if !ok || restored.ID != "old-web" || !restored.State.Running {
		t.Fatalf("restored container = %+v", restored)
	}
}

type cancelStopEngine struct {
	*fake.Engine
	cancel context.CancelFunc
	done   bool
}

func (e *cancelStopEngine) Stop(ctx context.Context, id string, timeout *int) error {
	if err := e.Engine.Stop(ctx, id, timeout); err != nil {
		return err
	}
	if !e.done {
		e.done = true
		e.cancel()
		return context.Canceled
	}
	return nil
}

type cancelRenameEngine struct {
	*fake.Engine
	cancel context.CancelFunc
	done   bool
}

func (e *cancelRenameEngine) Rename(ctx context.Context, id, name string) error {
	if err := e.Engine.Rename(ctx, id, name); err != nil {
		return err
	}
	if !e.done {
		e.done = true
		e.cancel()
		return context.Canceled
	}
	return nil
}

type failingInspectEngine struct {
	docker.Engine
}

func (e failingInspectEngine) Inspect(context.Context, string) (container.InspectResponse, error) {
	return container.InspectResponse{}, errors.New("docker unavailable")
}

func TestUpdateRecoversWhenStopFailsAfterCancellation(t *testing.T) {
	base := fake.New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	engine := &cancelStopEngine{Engine: base, cancel: cancel}
	st, err := store.Open(filepath.Join(t.TempDir(), "dockup.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	updater := New(engine, st, slog.New(slog.NewTextHandler(io.Discard, nil)))

	base.AddContainer(testContainer("web", "nginx:1.27", true), []string{"nginx@" + oldDigest})
	base.SetPull("nginx:1.27", docker.PullResult{ImageID: "sha256:new", RepoDigests: []string{"nginx@" + newDigest}}, nil)

	entry, err := updater.Update(ctx, "web", Options{Trigger: model.TriggerManual})
	if err == nil || !strings.Contains(err.Error(), "context canceled") {
		t.Fatalf("error = %v", err)
	}
	if entry.Status != model.HistoryFailed {
		t.Fatalf("status = %q message = %q", entry.Status, entry.Message)
	}
	restored, ok := base.Get("web")
	if !ok || restored.ID != "old-web" || !restored.State.Running {
		t.Fatalf("restored container = %+v", restored)
	}
	if journal, err := st.UpdateJournal(); err != nil || journal != nil {
		t.Fatalf("journal = %+v, err = %v", journal, err)
	}
}

func TestUpdateRecoversWhenRenameFailsAfterCancellation(t *testing.T) {
	base := fake.New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	engine := &cancelRenameEngine{Engine: base, cancel: cancel}
	st, err := store.Open(filepath.Join(t.TempDir(), "dockup.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	updater := New(engine, st, slog.New(slog.NewTextHandler(io.Discard, nil)))

	base.AddContainer(testContainer("web", "nginx:1.27", true), []string{"nginx@" + oldDigest})
	base.SetPull("nginx:1.27", docker.PullResult{ImageID: "sha256:new", RepoDigests: []string{"nginx@" + newDigest}}, nil)

	entry, err := updater.Update(ctx, "web", Options{Trigger: model.TriggerManual})
	if err == nil || !strings.Contains(err.Error(), "context canceled") {
		t.Fatalf("error = %v", err)
	}
	if entry.Status != model.HistoryFailed {
		t.Fatalf("status = %q message = %q", entry.Status, entry.Message)
	}
	restored, ok := base.Get("web")
	if !ok || restored.ID != "old-web" || !restored.State.Running {
		t.Fatalf("restored container = %+v", restored)
	}
	containers, err := base.List(context.Background())
	if err != nil {
		t.Fatalf("list containers: %v", err)
	}
	for _, container := range containers {
		if strings.Contains(container.Name, "dockup-old") {
			t.Fatalf("backup container still exists: %s", container.Name)
		}
	}
	if journal, err := st.UpdateJournal(); err != nil || journal != nil {
		t.Fatalf("journal = %+v, err = %v", journal, err)
	}
}

func TestRecoverRestoresRenamedContainer(t *testing.T) {
	base := fake.New()
	st, err := store.Open(filepath.Join(t.TempDir(), "dockup.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	updater := New(base, st, slog.New(slog.NewTextHandler(io.Discard, nil)))

	base.AddContainer(testContainer("web", "nginx:1.27", true), []string{"nginx@" + oldDigest})
	if err := base.Stop(context.Background(), "old-web", nil); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if err := base.Rename(context.Background(), "old-web", "web-dockup-old-123"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if err := st.SaveUpdateJournal(model.UpdateJournal{
		OriginalName: "web",
		OriginalID:   "old-web",
		BackupName:   "web-dockup-old-123",
		Running:      true,
		Phase:        "replacing",
	}); err != nil {
		t.Fatalf("save journal: %v", err)
	}

	if err := updater.Recover(context.Background()); err != nil {
		t.Fatalf("recover: %v", err)
	}
	restored, ok := base.Get("web")
	if !ok || restored.ID != "old-web" || !restored.State.Running {
		t.Fatalf("restored container = %+v", restored)
	}
	if journal, err := st.UpdateJournal(); err != nil || journal != nil {
		t.Fatalf("journal = %+v, err = %v", journal, err)
	}
}

func TestRecoverRemovesIncompleteNewContainer(t *testing.T) {
	base := fake.New()
	st, err := store.Open(filepath.Join(t.TempDir(), "dockup.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	updater := New(base, st, slog.New(slog.NewTextHandler(io.Discard, nil)))

	base.AddContainer(testContainer("web", "nginx:1.27", true), []string{"nginx@" + oldDigest})
	if err := base.Stop(context.Background(), "old-web", nil); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if err := base.Rename(context.Background(), "old-web", "web-dockup-old-456"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	newContainer := fake.SimpleContainer("web", "nginx:1.28", true)
	newContainer.ID = "new-web"
	base.AddContainer(newContainer, nil)
	if err := st.SaveUpdateJournal(model.UpdateJournal{
		OriginalName: "web",
		OriginalID:   "old-web",
		BackupName:   "web-dockup-old-456",
		Running:      true,
		Phase:        "replacing",
	}); err != nil {
		t.Fatalf("save journal: %v", err)
	}

	if err := updater.Recover(context.Background()); err != nil {
		t.Fatalf("recover: %v", err)
	}
	restored, ok := base.Get("web")
	if !ok || restored.ID != "old-web" || !restored.State.Running {
		t.Fatalf("restored container = %+v", restored)
	}
	if _, ok := base.Get("new-web"); ok {
		t.Fatal("incomplete new container still exists")
	}
	if journal, err := st.UpdateJournal(); err != nil || journal != nil {
		t.Fatalf("journal = %+v, err = %v", journal, err)
	}
}

func TestRecoverKeepsJournalWhenDockerIsUnavailable(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "dockup.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	updater := New(failingInspectEngine{Engine: fake.New()}, st, slog.New(slog.NewTextHandler(io.Discard, nil)))

	journal := model.UpdateJournal{
		OriginalName: "web",
		OriginalID:   "old-web",
		BackupName:   "web-dockup-old-789",
		Running:      true,
		Phase:        "replacing",
	}
	if err := st.SaveUpdateJournal(journal); err != nil {
		t.Fatalf("save journal: %v", err)
	}
	if err := updater.Recover(context.Background()); err == nil {
		t.Fatal("recover should report the Docker inspection failure")
	}
	stored, err := st.UpdateJournal()
	if err != nil {
		t.Fatalf("read journal: %v", err)
	}
	if stored == nil || stored.BackupName != journal.BackupName {
		t.Fatalf("journal was lost: %+v", stored)
	}
}
