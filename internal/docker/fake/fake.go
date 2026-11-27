package fake

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/errdefs"

	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/model"
)

// PullBehavior scripts a pull for an image reference.
type PullBehavior struct {
	Result docker.PullResult
	Err    error
}

type fakeContainer struct {
	inspect     container.InspectResponse
	repoDigests []string
}

// Engine is an in-memory Docker engine for tests and demo mode.
type Engine struct {
	mu           sync.Mutex
	containers   map[string]*fakeContainer
	imageDigests map[string][]string
	nextID       int
	pulls        map[string]PullBehavior
	pulled       map[string]docker.PullResult
	createErr    error
	startErr     error
	waitErrs     map[string]error
	calls        []string
	lastCreate   *docker.CreateSpec
}

// New creates an empty fake engine.
func New() *Engine {
	return &Engine{
		containers:   make(map[string]*fakeContainer),
		imageDigests: make(map[string][]string),
		pulls:        make(map[string]PullBehavior),
		pulled:       make(map[string]docker.PullResult),
		waitErrs:     make(map[string]error),
	}
}

// AddContainer registers a container. A missing ID, creation time or state is
// filled with a plausible default.
func (e *Engine) AddContainer(inspect container.InspectResponse, repoDigests []string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if inspect.ContainerJSONBase == nil {
		inspect.ContainerJSONBase = &container.ContainerJSONBase{}
	}
	if inspect.Config == nil {
		inspect.Config = &container.Config{}
	}
	if inspect.HostConfig == nil {
		inspect.HostConfig = &container.HostConfig{}
	}
	if inspect.State == nil {
		inspect.State = &container.State{Status: container.StateExited}
	}
	if inspect.ID == "" {
		e.nextID++
		inspect.ID = fmt.Sprintf("fake-%d", e.nextID)
	}
	if inspect.Created == "" {
		inspect.Created = time.Now().UTC().Format(time.RFC3339Nano)
	}
	name := trimName(inspect.Name)
	if name == "" {
		name = inspect.Config.Hostname
	}
	if name == "" {
		name = inspect.ID
	}
	inspect.Name = "/" + name
	e.containers[name] = &fakeContainer{
		inspect:     cloneInspect(inspect),
		repoDigests: append([]string(nil), repoDigests...),
	}
	if inspect.Image != "" {
		e.imageDigests[inspect.Image] = append([]string(nil), repoDigests...)
	}
}

// SimpleContainer builds a minimal inspect response for tests and seeds.
func SimpleContainer(name, image string, running bool) container.InspectResponse {
	state := &container.State{Status: container.StateExited, Running: false}
	if running {
		state.Status = container.StateRunning
		state.Running = true
	}
	return container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{
			ID:      "id-" + name,
			Name:    "/" + name,
			Image:   "sha256:image-" + name,
			State:   state,
			Created: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC).Format(time.RFC3339Nano),
			HostConfig: &container.HostConfig{
				RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
			},
		},
		Config: &container.Config{
			Image:  image,
			Labels: map[string]string{},
		},
		NetworkSettings: &container.NetworkSettings{
			Networks: map[string]*network.EndpointSettings{
				"bridge": {},
			},
		},
	}
}

// SetPull scripts the result of pulling a reference.
func (e *Engine) SetPull(ref string, result docker.PullResult, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.pulls[ref] = PullBehavior{Result: result, Err: err}
}

// SetCreateError makes every Create fail.
func (e *Engine) SetCreateError(err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.createErr = err
}

// SetStartError makes every Start fail.
func (e *Engine) SetStartError(err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.startErr = err
}

// SetWaitError makes WaitHealthy fail for a container.
func (e *Engine) SetWaitError(name string, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.waitErrs[name] = err
}

// Calls returns recorded mutating calls.
func (e *Engine) Calls() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.calls...)
}

// ResetCalls clears the call log.
func (e *Engine) ResetCalls() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = nil
}

// LastCreateSpec returns the most recent create specification.
func (e *Engine) LastCreateSpec() (docker.CreateSpec, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.lastCreate == nil {
		return docker.CreateSpec{}, false
	}
	return *e.lastCreate, true
}

// Get returns a stored inspect response by name or ID.
func (e *Engine) Get(name string) (container.InspectResponse, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	c := e.find(name)
	if c == nil {
		return container.InspectResponse{}, false
	}
	return cloneInspect(c.inspect), true
}

// Info returns a fake engine version.
func (e *Engine) Info(context.Context) (docker.Info, error) {
	return docker.Info{Version: "fake", APIVersion: "1.44", OS: "linux", Arch: "amd64"}, nil
}

// List returns all stored containers.
func (e *Engine) List(context.Context) ([]model.Container, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	out := make([]model.Container, 0, len(e.containers))
	for _, c := range e.containers {
		out = append(out, docker.MapInspect(c.inspect, c.repoDigests))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Project != out[j].Project {
			return out[i].Project < out[j].Project
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// Inspect returns a stored container by name or ID.
func (e *Engine) Inspect(_ context.Context, name string) (container.InspectResponse, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	c := e.find(name)
	if c == nil {
		return container.InspectResponse{}, errdefs.NotFound(fmt.Errorf("container %q not found", name))
	}
	return cloneInspect(c.inspect), nil
}

// ImageDigests returns the repository digests recorded for an image.
func (e *Engine) ImageDigests(_ context.Context, imageID string) ([]string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	digests, ok := e.imageDigests[imageID]
	if !ok {
		return nil, fmt.Errorf("image %q not found", imageID)
	}
	return append([]string(nil), digests...), nil
}

// Pull returns a scripted pull result.
func (e *Engine) Pull(_ context.Context, ref string, _ *model.RegistryCredential) (docker.PullResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "pull:"+ref)

	behavior, ok := e.pulls[ref]
	if !ok {
		return docker.PullResult{}, fmt.Errorf("no pull behavior for %q", ref)
	}
	if behavior.Err != nil {
		return docker.PullResult{}, behavior.Err
	}
	e.pulled[ref] = behavior.Result
	return behavior.Result, nil
}

// Create stores a new container from a recreate specification.
func (e *Engine) Create(_ context.Context, spec docker.CreateSpec) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	cloned := docker.CreateSpec{
		Name:       spec.Name,
		Config:     clonePtr(spec.Config),
		HostConfig: clonePtr(spec.HostConfig),
		Networking: clonePtr(spec.Networking),
	}
	e.lastCreate = &cloned
	e.calls = append(e.calls, "create:"+spec.Name)

	if e.createErr != nil {
		return "", e.createErr
	}
	if _, exists := e.containers[spec.Name]; exists {
		return "", fmt.Errorf("container name %q is already in use", spec.Name)
	}

	e.nextID++
	id := fmt.Sprintf("fake-%d", e.nextID)
	state := &container.State{Status: container.StateCreated}
	if spec.Config != nil && spec.Config.Healthcheck != nil && len(spec.Config.Healthcheck.Test) > 0 {
		state.Health = &container.Health{Status: container.Starting}
	}
	inspect := container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{
			ID:         id,
			Name:       "/" + spec.Name,
			Image:      "sha256:pulled-" + spec.Name,
			State:      state,
			Created:    time.Now().UTC().Format(time.RFC3339Nano),
			HostConfig: clonePtr(spec.HostConfig),
		},
		Config:          clonePtr(spec.Config),
		NetworkSettings: &container.NetworkSettings{Networks: map[string]*network.EndpointSettings{}},
	}
	var repoDigests []string
	if spec.Config != nil {
		if pulled, ok := e.pulled[spec.Config.Image]; ok {
			if pulled.ImageID != "" {
				inspect.Image = pulled.ImageID
			}
			repoDigests = append(repoDigests, pulled.RepoDigests...)
		}
	}
	if spec.Networking != nil {
		for name, endpoint := range spec.Networking.EndpointsConfig {
			inspect.NetworkSettings.Networks[name] = clonePtr(endpoint)
		}
	}
	e.containers[spec.Name] = &fakeContainer{inspect: inspect, repoDigests: repoDigests}
	if inspect.Image != "" {
		e.imageDigests[inspect.Image] = append([]string(nil), repoDigests...)
	}
	return id, nil
}

// Start marks a container running.
func (e *Engine) Start(_ context.Context, id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "start:"+id)

	if e.startErr != nil {
		return e.startErr
	}
	c := e.find(id)
	if c == nil {
		return fmt.Errorf("container %q not found", id)
	}
	c.inspect.State.Status = container.StateRunning
	c.inspect.State.Running = true
	c.inspect.State.Restarting = false
	if c.inspect.State.Health != nil {
		c.inspect.State.Health.Status = container.Healthy
	}
	return nil
}

// Stop marks a container exited.
func (e *Engine) Stop(_ context.Context, id string, _ *int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "stop:"+id)

	c := e.find(id)
	if c == nil {
		return fmt.Errorf("container %q not found", id)
	}
	c.inspect.State.Status = container.StateExited
	c.inspect.State.Running = false
	c.inspect.State.Restarting = false
	return nil
}

// Remove deletes a container.
func (e *Engine) Remove(_ context.Context, id string, _ bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "remove:"+id)

	for name, c := range e.containers {
		if c.inspect.ID == id || name == id {
			delete(e.containers, name)
			return nil
		}
	}
	return fmt.Errorf("container %q not found", id)
}

// Rename changes a container name.
func (e *Engine) Rename(_ context.Context, id, name string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "rename:"+id+":"+name)

	c := e.find(id)
	if c == nil {
		return fmt.Errorf("container %q not found", id)
	}
	for existing := range e.containers {
		if existing == name {
			return fmt.Errorf("container name %q is already in use", name)
		}
	}
	for key, existing := range e.containers {
		if existing == c {
			delete(e.containers, key)
			break
		}
	}
	c.inspect.Name = "/" + name
	e.containers[name] = c
	return nil
}

// DisconnectNetwork removes a container from a fake network.
func (e *Engine) DisconnectNetwork(_ context.Context, id, networkName string, _ bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "disconnect:"+id+":"+networkName)

	c := e.find(id)
	if c == nil {
		return fmt.Errorf("container %q not found", id)
	}
	delete(c.inspect.NetworkSettings.Networks, networkName)
	return nil
}

// ConnectNetwork attaches a container to a fake network.
func (e *Engine) ConnectNetwork(_ context.Context, id, networkName string, endpoint *network.EndpointSettings) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "connect:"+id+":"+networkName)

	c := e.find(id)
	if c == nil {
		return fmt.Errorf("container %q not found", id)
	}
	c.inspect.NetworkSettings.Networks[networkName] = clonePtr(endpoint)
	return nil
}

// WaitHealthy returns a scripted health result.
func (e *Engine) WaitHealthy(_ context.Context, id string, _, _ time.Duration) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, "wait:"+id)

	c := e.find(id)
	if c == nil {
		return fmt.Errorf("container %q not found", id)
	}
	name := trimName(c.inspect.Name)
	if err, ok := e.waitErrs[name]; ok {
		return err
	}
	if err, ok := e.waitErrs[id]; ok {
		return err
	}
	return nil
}

func (e *Engine) find(nameOrID string) *fakeContainer {
	if c, ok := e.containers[nameOrID]; ok {
		return c
	}
	for _, c := range e.containers {
		if c.inspect.ID == nameOrID {
			return c
		}
	}
	return nil
}

func trimName(name string) string {
	if len(name) > 0 && name[0] == '/' {
		return name[1:]
	}
	return name
}

func cloneInspect(in container.InspectResponse) container.InspectResponse {
	raw, err := json.Marshal(in)
	if err != nil {
		return in
	}
	var out container.InspectResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return in
	}
	return out
}

func clonePtr[T any](value *T) *T {
	if value == nil {
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return value
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		return value
	}
	return &out
}

var _ docker.Engine = (*Engine)(nil)
