package run

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/docker/fake"
	"github.com/maxim/dockup/internal/model"
	"github.com/maxim/dockup/internal/notify"
	"github.com/maxim/dockup/internal/store"
	"github.com/maxim/dockup/internal/updater"
)

type testNotifier struct {
	events chan notify.Event
}

func (n *testNotifier) Notify(_ context.Context, event notify.Event) {
	select {
	case n.events <- event:
	default:
	}
}

type runTest struct {
	manager  *Manager
	engine   *fake.Engine
	store    *store.Store
	notifier *testNotifier
}

func newRunTest(t *testing.T, checker CheckFunc) *runTest {
	t.Helper()
	st, err := store.Open(t.TempDir() + "/dockup.db")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	engine := fake.New()
	notifier := &testNotifier{events: make(chan notify.Event, 8)}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	manager := New(Config{
		Engine:   engine,
		Store:    st,
		Updater:  updater.New(engine, st, logger),
		Checker:  checker,
		Notifier: notifier,
		Logger:   logger,
		Context:  context.Background(),
	})
	return &runTest{manager: manager, engine: engine, store: st, notifier: notifier}
}

func addContainer(engine *fake.Engine, name, image string, running bool, labels map[string]string) {
	inspect := fake.SimpleContainer(name, image, running)
	if labels != nil {
		inspect.Config.Labels = labels
	}
	engine.AddContainer(inspect, nil)
}

func enable(t *testing.T, st *store.Store, name string) {
	t.Helper()
	if err := st.SavePolicy(name, model.Policy{AutoUpdate: true, Source: model.PolicySourceUI, UpdatedAt: time.Now().UTC()}); err != nil {
		t.Fatalf("save policy: %v", err)
	}
}

func waitRun(t *testing.T, manager *Manager, spec Spec) model.RunSummary {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	summary, err := manager.StartAndWait(ctx, spec)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return summary
}

func TestCheckAllEnabled(t *testing.T) {
	checker := func(_ context.Context, image string, _ []string, _ []model.RegistryCredential) model.CheckResult {
		return model.CheckResult{Status: model.UpdateAvailable, RemoteDigest: "sha256:" + strings.Repeat("a", 64), CheckedAt: time.Now().UTC()}
	}
	rt := newRunTest(t, checker)
	addContainer(rt.engine, "web", "nginx:1.25", true, nil)
	addContainer(rt.engine, "db", "postgres:16", true, nil)
	enable(t, rt.store, "web")

	summary := waitRun(t, rt.manager, Spec{Kind: model.RunCheck, Trigger: model.TriggerManual})
	if summary.Checked != 1 || summary.Outdated != 1 || summary.Failed != 0 {
		t.Fatalf("summary = %+v", summary)
	}
	check, found, err := rt.store.Check("web")
	if err != nil || !found || check.Status != model.UpdateAvailable {
		t.Fatalf("check = %+v, %v, %v", check, found, err)
	}
	if _, found, _ := rt.store.Check("db"); found {
		t.Fatal("disabled container was checked")
	}

	runs := rt.manager
	current, ok := runs.Current()
	if ok {
		t.Fatalf("current run = %+v, want none", current)
	}
}

func TestSingleCheckAndFailure(t *testing.T) {
	checker := func(_ context.Context, image string, _ []string, _ []model.RegistryCredential) model.CheckResult {
		if image == "broken:1" {
			return model.CheckResult{Status: model.UpdateCheckFailed, Error: "unauthorized"}
		}
		return model.CheckResult{Status: model.UpdateUpToDate}
	}
	rt := newRunTest(t, checker)
	addContainer(rt.engine, "db", "postgres:16", true, nil)
	addContainer(rt.engine, "broken", "broken:1", true, nil)

	summary := waitRun(t, rt.manager, Spec{Kind: model.RunCheck, Trigger: model.TriggerManual, Container: "db"})
	if summary.Checked != 1 || summary.UpToDate != 1 {
		t.Fatalf("single summary = %+v", summary)
	}
	summary = waitRun(t, rt.manager, Spec{Kind: model.RunCheck, Trigger: model.TriggerManual, Container: "broken"})
	if summary.Failed != 1 {
		t.Fatalf("failure summary = %+v", summary)
	}
	lastRun, err := rt.store.LastRun()
	if err != nil || lastRun == nil {
		t.Fatalf("last run = %+v, %v", lastRun, err)
	}
	if lastRun.Trigger != model.TriggerManual || lastRun.Kind != model.RunCheck ||
		lastRun.Result != model.RunResultCompletedWithErrors ||
		len(lastRun.Problems) != 1 || lastRun.Problems[0] != "broken" {
		t.Fatalf("last run = %+v", lastRun)
	}

	select {
	case event := <-rt.notifier.events:
		if event.Type != notify.EventCheckError || len(event.Containers) != 1 || event.Containers[0].Name != "broken" {
			t.Fatalf("event = %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("check error notification was not sent")
	}
}

func TestManualUpdate(t *testing.T) {
	rt := newRunTest(t, func(context.Context, string, []string, []model.RegistryCredential) model.CheckResult {
		return model.CheckResult{Status: model.UpdateAvailable}
	})
	addContainer(rt.engine, "web", "nginx:1.25", true, map[string]string{docker.LabelComposeProject: "stack"})
	rt.engine.SetPull("nginx:1.25", docker.PullResult{
		ImageID:     "sha256:new-image",
		RepoDigests: []string{"nginx@sha256:" + strings.Repeat("c", 64)},
	}, nil)

	summary := waitRun(t, rt.manager, Spec{Kind: model.RunUpdate, Trigger: model.TriggerManual, Container: "web"})
	if summary.Updated != 1 || summary.Failed != 0 {
		t.Fatalf("summary = %+v", summary)
	}
	entry, err := rt.store.HistoryFor("web", 1)
	if err != nil || len(entry) != 1 || entry[0].Status != model.HistorySuccess {
		t.Fatalf("history = %+v, %v", entry, err)
	}
	check, found, _ := rt.store.Check("web")
	if !found || check.Status != model.UpdateUpToDate || check.RemoteDigest != entry[0].ToDigest {
		t.Fatalf("post-update check = %+v", check)
	}
	calls := rt.engine.Calls()
	if !containsCall(calls, "pull:nginx:1.25") || !containsCall(calls, "create:web") || !containsCall(calls, "wait:") {
		t.Fatalf("calls = %v", calls)
	}

	select {
	case event := <-rt.notifier.events:
		if event.Type != notify.EventUpdateInstalled || event.Containers[0].Name != "web" {
			t.Fatalf("event = %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("installed notification was not sent")
	}
}

func TestSkippedUpdateKeepsCheck(t *testing.T) {
	rt := newRunTest(t, func(context.Context, string, []string, []model.RegistryCredential) model.CheckResult {
		return model.CheckResult{Status: model.UpdatePinned}
	})
	image := "nginx@sha256:" + strings.Repeat("f", 64)
	addContainer(rt.engine, "web", image, true, nil)
	if err := rt.store.SaveCheck("web", model.CheckResult{Status: model.UpdatePinned, RemoteDigest: strings.TrimPrefix(image, "nginx@")}); err != nil {
		t.Fatalf("save check: %v", err)
	}
	rt.engine.SetPull(image, docker.PullResult{ImageID: "sha256:image-web", RepoDigests: []string{image}}, nil)

	summary := waitRun(t, rt.manager, Spec{Kind: model.RunUpdate, Trigger: model.TriggerManual, Container: "web"})
	if summary.Skipped != 1 || summary.Updated != 0 {
		t.Fatalf("summary = %+v", summary)
	}
	check, found, err := rt.store.Check("web")
	if err != nil || !found || check.Status != model.UpdatePinned {
		t.Fatalf("check = %+v, %v, %v", check, found, err)
	}
}

func TestUpdateAllOnlyAvailable(t *testing.T) {
	checker := func(_ context.Context, image string, _ []string, _ []model.RegistryCredential) model.CheckResult {
		if image == "nginx:1.25" {
			return model.CheckResult{Status: model.UpdateAvailable, RemoteDigest: "sha256:remote"}
		}
		return model.CheckResult{Status: model.UpdateUpToDate}
	}
	rt := newRunTest(t, checker)
	addContainer(rt.engine, "web", "nginx:1.25", true, nil)
	addContainer(rt.engine, "db", "postgres:16", true, nil)
	enable(t, rt.store, "web")
	enable(t, rt.store, "db")
	rt.engine.SetPull("nginx:1.25", docker.PullResult{ImageID: "sha256:new", RepoDigests: []string{"nginx@sha256:" + strings.Repeat("d", 64)}}, nil)

	summary := waitRun(t, rt.manager, Spec{Kind: model.RunCheckUpdate, Trigger: model.TriggerRunNow})
	if summary.Checked != 2 || summary.Outdated != 1 || summary.UpToDate != 1 || summary.Updated != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	if !containsCall(rt.engine.Calls(), "pull:nginx:1.25") {
		t.Fatalf("calls = %v", rt.engine.Calls())
	}
	if containsCall(rt.engine.Calls(), "pull:postgres:16") {
		t.Fatalf("up-to-date container was pulled: %v", rt.engine.Calls())
	}
}

func TestRunBusyAndSnapshot(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{})
	checker := func(context.Context, string, []string, []model.RegistryCredential) model.CheckResult {
		select {
		case <-started:
		default:
			close(started)
		}
		<-release
		return model.CheckResult{Status: model.UpdateUpToDate}
	}
	rt := newRunTest(t, checker)
	addContainer(rt.engine, "web", "nginx:1.25", true, nil)
	enable(t, rt.store, "web")

	first, err := rt.manager.Start(Spec{Kind: model.RunCheck, Trigger: model.TriggerManual})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("checker did not start")
	}
	if _, err := rt.manager.Start(Spec{Kind: model.RunCheck, Trigger: model.TriggerManual}); !errors.Is(err, ErrBusy) {
		t.Fatalf("second start error = %v", err)
	}
	snapshot, found := rt.manager.Get(first.ID)
	if !found || snapshot.State != model.RunRunning {
		t.Fatalf("snapshot = %+v, %v", snapshot, found)
	}
	close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	waitForDone(t, rt.manager, first.ID, ctx)
	finished, found := rt.manager.Get(first.ID)
	if !found || finished.State != model.RunFinished || finished.FinishedAt == nil || len(finished.Steps) == 0 {
		t.Fatalf("finished = %+v", finished)
	}
}

func TestSubscribeReceivesSnapshots(t *testing.T) {
	rt := newRunTest(t, func(context.Context, string, []string, []model.RegistryCredential) model.CheckResult {
		return model.CheckResult{Status: model.UpdateUpToDate}
	})
	addContainer(rt.engine, "web", "nginx:1.25", true, nil)
	enable(t, rt.store, "web")

	ch, unsubscribe := rt.manager.Subscribe()
	defer unsubscribe()
	go func() {
		_, _ = rt.manager.StartAndWait(context.Background(), Spec{Kind: model.RunCheck, Trigger: model.TriggerManual})
	}()

	deadline := time.After(3 * time.Second)
	for {
		select {
		case snapshot := <-ch:
			if snapshot.State == model.RunFinished {
				return
			}
		case <-deadline:
			t.Fatal("did not receive a finished snapshot")
		}
	}
}

func TestRejectMissingTarget(t *testing.T) {
	rt := newRunTest(t, func(context.Context, string, []string, []model.RegistryCredential) model.CheckResult {
		return model.CheckResult{Status: model.UpdateUpToDate}
	})
	if _, err := rt.manager.Start(Spec{Kind: model.RunUpdate}); !errors.Is(err, ErrTargetRequired) {
		t.Fatalf("missing target error = %v", err)
	}
	if _, err := rt.manager.Start(Spec{Kind: "bogus"}); err == nil {
		t.Fatal("unknown kind should fail")
	}
}

func waitForDone(t *testing.T, manager *Manager, id string, ctx context.Context) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			t.Fatalf("run %s did not finish", id)
		case <-ticker.C:
			run, ok := manager.Get(id)
			if ok && run.State != model.RunRunning {
				return
			}
		}
	}
}

func containsCall(calls []string, prefix string) bool {
	for _, call := range calls {
		if strings.HasPrefix(call, prefix) {
			return true
		}
	}
	return false
}

func TestShutdownWaitsAndRejectsStarts(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{})
	rt := newRunTest(t, func(context.Context, string, []string, []model.RegistryCredential) model.CheckResult {
		close(started)
		<-release
		return model.CheckResult{Status: model.UpdateUpToDate}
	})
	addContainer(rt.engine, "web", "nginx:1.25", true, nil)
	enable(t, rt.store, "web")

	if _, err := rt.manager.Start(Spec{Kind: model.RunCheck, Trigger: model.TriggerManual}); err != nil {
		t.Fatalf("start: %v", err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("run did not start")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	shutdownDone := make(chan error, 1)
	go func() { shutdownDone <- rt.manager.Shutdown(ctx) }()
	deadline := time.Now().Add(time.Second)
	for {
		rt.manager.mu.Lock()
		closed := rt.manager.closed
		rt.manager.mu.Unlock()
		if closed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("manager did not start shutting down")
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := rt.manager.Start(Spec{Kind: model.RunCheck, Trigger: model.TriggerManual}); !errors.Is(err, ErrClosed) {
		t.Fatalf("start after shutdown = %v", err)
	}
	close(release)
	if err := <-shutdownDone; err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}
