package updater

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/errdefs"

	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/model"
)

// Progress step names.
const (
	StepInspect  = "inspect"
	StepPull     = "pull"
	StepStop     = "stop"
	StepRename   = "rename"
	StepNetwork  = "network"
	StepCreate   = "create"
	StepStart    = "start"
	StepHealth   = "health"
	StepCleanup  = "cleanup"
	StepRollback = "rollback"
)

// HistoryStore persists update attempts.
type HistoryStore interface {
	AddHistory(model.HistoryEntry) (model.HistoryEntry, error)
}

// JournalStore records enough information to recover an interrupted
// replacement after a hard process stop.
type JournalStore interface {
	SaveUpdateJournal(model.UpdateJournal) error
	UpdateJournal() (*model.UpdateJournal, error)
	ClearUpdateJournal() error
}

// Options control one update attempt.
type Options struct {
	Trigger       model.Trigger
	RunID         string
	HealthTimeout time.Duration
	Settle        time.Duration
	CredentialFor func(image string) *model.RegistryCredential
	Progress      func(model.RunStep)
}

// Updater recreates containers and keeps the previous one until the new one
// is healthy.
type Updater struct {
	engine  docker.Engine
	history HistoryStore
	journal JournalStore
	log     *slog.Logger
	now     func() time.Time
}

// New creates an updater. If the history store also implements JournalStore,
// destructive phases are persisted and can be recovered on restart.
func New(engine docker.Engine, history HistoryStore, logger *slog.Logger) *Updater {
	if logger == nil {
		logger = slog.Default()
	}
	u := &Updater{engine: engine, history: history, log: logger, now: time.Now}
	if journal, ok := history.(JournalStore); ok {
		u.journal = journal
	}
	return u
}

// Update updates one container. The returned history entry is always
// populated, including for skipped and failed attempts.
func (u *Updater) Update(ctx context.Context, name string, opts Options) (model.HistoryEntry, error) {
	started := u.now().UTC()
	log := u.log
	if opts.RunID != "" {
		log = log.With("run_id", opts.RunID)
	}
	entry := model.HistoryEntry{
		Container: name,
		Status:    model.HistoryFailed,
		Trigger:   opts.Trigger,
		RunID:     opts.RunID,
		StartedAt: started,
	}

	finish := func(status model.HistoryStatus, message string, updateErr error) (model.HistoryEntry, error) {
		if message == "" && updateErr != nil {
			message = updateErr.Error()
		}
		entry.Status = status
		entry.Message = message
		entry.FinishedAt = u.now().UTC()
		entry.DurationMS = entry.FinishedAt.Sub(entry.StartedAt).Milliseconds()

		saved, err := u.history.AddHistory(entry)
		if err != nil {
			log.Error("save update history", "container", entry.Container, "error", err)
			return entry, errors.Join(updateErr, fmt.Errorf("save history: %w", err))
		}
		entry.ID = saved.ID

		switch status {
		case model.HistorySuccess:
			log.Info("container updated", "container", entry.Container, "image", entry.Image)
		case model.HistoryRolledBack:
			log.Warn("update rolled back", "container", entry.Container, "error", updateErr)
		case model.HistorySkipped:
			log.Info("update skipped", "container", entry.Container, "reason", message)
		default:
			log.Error("update failed", "container", entry.Container, "error", updateErr)
		}
		return entry, updateErr
	}

	progress := func(step, status, message string) {
		if opts.Progress == nil {
			return
		}
		opts.Progress(model.RunStep{
			Time:      u.now().UTC(),
			Container: entry.Container,
			Step:      step,
			Status:    status,
			Message:   message,
		})
	}

	progress(StepInspect, "started", name)
	inspect, err := u.engine.Inspect(ctx, name)
	if err != nil {
		progress(StepInspect, "failed", err.Error())
		return finish(model.HistoryFailed, "", err)
	}
	if trimmed := strings.TrimPrefix(inspect.Name, "/"); trimmed != "" {
		entry.Container = trimmed
	}
	if inspect.Config != nil {
		entry.Image = inspect.Config.Image
		entry.Project = inspect.Config.Labels[docker.LabelComposeProject]
	}
	progress(StepInspect, "done", "")

	plan, err := BuildCreateSpec(inspect)
	if err != nil {
		progress(StepCreate, "failed", err.Error())
		if errors.Is(err, ErrUnsupported) {
			return finish(model.HistorySkipped, err.Error(), err)
		}
		return finish(model.HistoryFailed, "", err)
	}

	if _, err := docker.ParseImageRef(entry.Image); err != nil {
		return finish(model.HistoryFailed, "", fmt.Errorf("invalid image reference: %w", err))
	}

	entry.FromImageID = inspect.Image
	if digests, digestErr := u.engine.ImageDigests(ctx, inspect.Image); digestErr != nil {
		log.Warn("read local image digests", "container", entry.Container, "error", digestErr)
	} else {
		entry.FromDigest = docker.SelectRepoDigest(digests, entry.Image)
	}

	progress(StepPull, "started", entry.Image)
	var credential *model.RegistryCredential
	if opts.CredentialFor != nil {
		credential = opts.CredentialFor(entry.Image)
	}
	pulled, err := u.engine.Pull(ctx, entry.Image, credential)
	if err != nil {
		progress(StepPull, "failed", err.Error())
		return finish(model.HistoryFailed, "", err)
	}
	entry.ToImageID = pulled.ImageID
	entry.ToDigest = docker.SelectRepoDigest(pulled.RepoDigests, entry.Image)
	progress(StepPull, "done", "")

	if pulled.ImageID == "" {
		return finish(model.HistoryFailed, "", fmt.Errorf("registry returned an empty image ID"))
	}
	if pulled.ImageID == inspect.Image {
		return finish(model.HistorySkipped, "image is already up to date", nil)
	}

	running := inspect.State != nil && inspect.State.Running
	originalName := entry.Container
	backupName := backupContainerName(originalName, started)

	journal := model.UpdateJournal{
		OriginalName: originalName,
		OriginalID:   inspect.ID,
		BackupName:   backupName,
		Running:      running,
		Phase:        "replacing",
		StartedAt:    started,
	}
	if err := u.saveJournal(journal); err != nil {
		progress(StepStop, "failed", err.Error())
		return finish(model.HistoryFailed, "save update journal: "+err.Error(), err)
	}

	if running {
		progress(StepStop, "started", "")
		timeout := 30
		if err := u.engine.Stop(ctx, inspect.ID, &timeout); err != nil {
			if recoveryErr := u.recoverOriginal(ctx, inspect, originalName, backupName, running); recoveryErr != nil {
				err = errors.Join(err, fmt.Errorf("recover previous container: %w", recoveryErr))
			} else {
				u.clearJournal()
			}
			progress(StepStop, "failed", err.Error())
			return finish(model.HistoryFailed, "", err)
		}
		progress(StepStop, "done", "")
	}

	progress(StepRename, "started", backupName)
	if err := u.engine.Rename(ctx, inspect.ID, backupName); err != nil {
		if recoveryErr := u.recoverOriginal(ctx, inspect, originalName, backupName, running); recoveryErr != nil {
			err = errors.Join(err, fmt.Errorf("recover previous container: %w", recoveryErr))
		} else {
			u.clearJournal()
		}
		progress(StepRename, "failed", err.Error())
		return finish(model.HistoryFailed, "", err)
	}
	progress(StepRename, "done", "")

	var disconnected []string
	for _, networkName := range StaticNetworks(inspect) {
		progress(StepNetwork, "started", networkName)
		if err := u.engine.DisconnectNetwork(ctx, inspect.ID, networkName, true); err != nil {
			progress(StepNetwork, "failed", err.Error())
			rollbackErr := u.rollback(ctx, inspect, "", originalName, running, disconnected)
			return u.afterRollback(finish, progress, model.HistoryFailed, err, rollbackErr)
		}
		disconnected = append(disconnected, networkName)
		progress(StepNetwork, "done", networkName)
	}

	progress(StepCreate, "started", "")
	newID, err := u.engine.Create(ctx, plan)
	if err != nil {
		progress(StepCreate, "failed", err.Error())
		rollbackErr := u.rollback(ctx, inspect, "", originalName, running, disconnected)
		return u.afterRollback(finish, progress, model.HistoryFailed, err, rollbackErr)
	}
	progress(StepCreate, "done", newID)

	if running {
		progress(StepStart, "started", "")
		if err := u.engine.Start(ctx, newID); err != nil {
			progress(StepStart, "failed", err.Error())
			rollbackErr := u.rollback(ctx, inspect, newID, originalName, running, disconnected)
			return u.afterRollback(finish, progress, model.HistoryFailed, err, rollbackErr)
		}
		progress(StepStart, "done", "")

		healthTimeout := opts.HealthTimeout
		if healthTimeout <= 0 {
			healthTimeout = 180 * time.Second
		}
		settle := opts.Settle
		if settle <= 0 {
			settle = 30 * time.Second
		}

		progress(StepHealth, "started", "")
		if err := u.engine.WaitHealthy(ctx, newID, healthTimeout, settle); err != nil {
			progress(StepHealth, "failed", err.Error())
			rollbackErr := u.rollback(ctx, inspect, newID, originalName, running, disconnected)
			return u.afterRollback(finish, progress, model.HistoryFailed, fmt.Errorf("health check failed: %w", err), rollbackErr)
		}
		progress(StepHealth, "done", "")
	}

	progress(StepCleanup, "started", "")
	message := "updated to " + entry.Image
	if err := u.engine.Remove(ctx, inspect.ID, false); err != nil {
		log.Warn("remove previous container", "container", originalName, "error", err)
		message += "; previous container could not be removed: " + err.Error()
	}
	progress(StepCleanup, "done", "")
	u.clearJournal()

	return finish(model.HistorySuccess, message, nil)
}

func (u *Updater) saveJournal(journal model.UpdateJournal) error {
	if u.journal == nil {
		return nil
	}
	return u.journal.SaveUpdateJournal(journal)
}

func (u *Updater) clearJournal() error {
	if u.journal == nil {
		return nil
	}
	if err := u.journal.ClearUpdateJournal(); err != nil {
		u.log.Error("clear update journal", "error", err)
		return err
	}
	return nil
}

func (u *Updater) recoverOriginal(ctx context.Context, original container.InspectResponse, originalName, backupName string, running bool) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	ctx = cleanupCtx

	var errs []error
	id := original.ID
	backup, backupErr := u.engine.Inspect(ctx, backupName)
	if backupErr == nil {
		id = backup.ID
		if err := u.engine.Rename(ctx, backup.ID, originalName); err != nil {
			errs = append(errs, fmt.Errorf("restore previous name: %w", err))
		}
	} else {
		current, inspectErr := u.engine.Inspect(ctx, original.ID)
		if inspectErr != nil {
			current, inspectErr = u.engine.Inspect(ctx, originalName)
		}
		if inspectErr != nil {
			errs = append(errs, fmt.Errorf("inspect previous container: %w", inspectErr))
			return errors.Join(errs...)
		}
		id = current.ID
	}
	if !running {
		return errors.Join(errs...)
	}
	current, err := u.engine.Inspect(ctx, id)
	if err != nil {
		errs = append(errs, fmt.Errorf("inspect previous container: %w", err))
		return errors.Join(errs...)
	}
	if current.State != nil && current.State.Running {
		return errors.Join(errs...)
	}
	if err := u.engine.Start(ctx, id); err != nil {
		errs = append(errs, fmt.Errorf("restart previous container: %w", err))
	}
	return errors.Join(errs...)
}

// Recover reconciles a replacement that was interrupted by a hard stop. It is
// intentionally safe to call on every startup.
func (u *Updater) Recover(ctx context.Context) error {
	if u.journal == nil {
		return nil
	}
	journal, err := u.journal.UpdateJournal()
	if err != nil || journal == nil {
		return err
	}

	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 60*time.Second)
	defer cancel()
	ctx = cleanupCtx

	current, currentErr := u.engine.Inspect(ctx, journal.OriginalName)
	backup, backupErr := u.engine.Inspect(ctx, journal.BackupName)
	if backupErr != nil && !errdefs.IsNotFound(backupErr) {
		return fmt.Errorf("inspect backup container: %w", backupErr)
	}
	if currentErr != nil && !errdefs.IsNotFound(currentErr) {
		return fmt.Errorf("inspect current container: %w", currentErr)
	}
	var errs []error

	switch {
	case backupErr == nil:
		if currentErr == nil && current.ID == backup.ID {
			break
		}
		if currentErr == nil {
			if current.State != nil && current.State.Running {
				if err := u.engine.Stop(ctx, current.ID, nil); err != nil {
					errs = append(errs, fmt.Errorf("stop incomplete container: %w", err))
				}
			}
			if err := u.engine.Remove(ctx, current.ID, false); err != nil {
				errs = append(errs, fmt.Errorf("remove incomplete container: %w", err))
			}
		}
		if len(errs) == 0 {
			if err := u.engine.Rename(ctx, backup.ID, journal.OriginalName); err != nil {
				errs = append(errs, fmt.Errorf("restore previous name: %w", err))
			} else if journal.Running {
				restored, inspectErr := u.engine.Inspect(ctx, backup.ID)
				if inspectErr != nil {
					errs = append(errs, fmt.Errorf("inspect previous container: %w", inspectErr))
				} else if restored.State == nil || !restored.State.Running {
					if err := u.engine.Start(ctx, backup.ID); err != nil {
						errs = append(errs, fmt.Errorf("restart previous container: %w", err))
					}
				}
			}
		}
		if len(errs) == 0 {
			u.log.Info("recovered interrupted update", "container", journal.OriginalName, "backup", journal.BackupName)
		}
	case currentErr == nil:
		if current.ID == journal.OriginalID && journal.Running && (current.State == nil || !current.State.Running) {
			if err := u.engine.Start(ctx, current.ID); err != nil {
				errs = append(errs, fmt.Errorf("restart previous container: %w", err))
			}
		}
	default:
		u.log.Warn("update journal has no recoverable container", "container", journal.OriginalName, "backup", journal.BackupName)
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	if err := u.journal.ClearUpdateJournal(); err != nil {
		return fmt.Errorf("clear update journal: %w", err)
	}
	return nil
}

func (u *Updater) afterRollback(
	finish func(model.HistoryStatus, string, error) (model.HistoryEntry, error),
	progress func(step, status, message string),
	defaultStatus model.HistoryStatus,
	cause, rollbackErr error,
) (model.HistoryEntry, error) {
	progress(StepRollback, "started", cause.Error())
	if rollbackErr == nil {
		u.clearJournal()
		progress(StepRollback, "done", "previous container restored")
		return finish(model.HistoryRolledBack, cause.Error()+"; previous container restored", cause)
	}
	progress(StepRollback, "failed", rollbackErr.Error())
	return finish(defaultStatus, cause.Error()+"; rollback failed: "+rollbackErr.Error(), errors.Join(cause, fmt.Errorf("rollback failed: %w", rollbackErr)))
}

func (u *Updater) rollback(
	ctx context.Context,
	inspect container.InspectResponse,
	newID, originalName string,
	running bool,
	disconnected []string,
) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	ctx = cleanupCtx

	var errs []error

	if newID != "" {
		_ = u.engine.Stop(ctx, newID, nil)
		if err := u.engine.Remove(ctx, newID, false); err != nil {
			errs = append(errs, fmt.Errorf("remove new container: %w", err))
		}
	}
	if inspect.NetworkSettings != nil {
		for _, networkName := range disconnected {
			endpoint := inspect.NetworkSettings.Networks[networkName]
			if endpoint != nil {
				endpoint = sanitizeEndpoint(endpoint.Copy())
			}
			if err := u.engine.ConnectNetwork(ctx, inspect.ID, networkName, endpoint); err != nil {
				errs = append(errs, fmt.Errorf("restore network %q: %w", networkName, err))
			}
		}
	}
	if err := u.engine.Rename(ctx, inspect.ID, originalName); err != nil {
		errs = append(errs, fmt.Errorf("restore name: %w", err))
	}
	if running {
		if err := u.engine.Start(ctx, inspect.ID); err != nil {
			errs = append(errs, fmt.Errorf("restart previous container: %w", err))
		}
	}
	return errors.Join(errs...)
}

func backupContainerName(name string, started time.Time) string {
	const maxName = 200
	suffix := fmt.Sprintf("-dockup-old-%d", started.UnixNano())
	if len(name)+len(suffix) > maxName {
		name = name[:maxName-len(suffix)]
	}
	return name + suffix
}
