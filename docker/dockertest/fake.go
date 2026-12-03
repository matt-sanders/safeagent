// Package dockertest provides a recording, in-memory fake of docker.Docker.
package dockertest

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"safeagent/docker"
)

// Fake records every call and keeps an in-memory set of images and running
// containers. Preload state with AddImage / AddContainer; inspect what
// safeagent asked for via Builds, Runs and Removed.
type Fake struct {
	images     map[string]bool
	containers []docker.Container
	volumes    map[string]docker.Volume

	Builds  []docker.BuildRequest
	Runs    []docker.RunRequest
	Tasks   []docker.TaskRequest
	Removed []string
	// Ensured records every EnsureVolume call; RemovedVolumes every
	// RemoveVolume call.
	Ensured        []docker.VolumeRequest
	RemovedVolumes []string

	// Errors injected per operation, returned instead of acting.
	BuildErr  error
	RunErr    error
	TaskErr   error
	RemoveErr error
	// RemoveVolumeErr, keyed by volume name, fails that volume's removal.
	RemoveVolumeErr map[string]error
}

var _ docker.Docker = (*Fake)(nil)

// New returns an empty Fake.
func New() *Fake {
	return &Fake{images: map[string]bool{}, volumes: map[string]docker.Volume{}}
}

// AddImage preloads an image reference.
func (f *Fake) AddImage(ref string) {
	f.images[ref] = true
}

// AddContainer preloads a running container.
func (f *Fake) AddContainer(c docker.Container) {
	f.containers = append(f.containers, c)
}

// HasImage reports whether the image currently exists in the fake.
func (f *Fake) HasImage(ref string) bool {
	return f.images[ref]
}

// Images returns every image reference currently in the fake, sorted.
func (f *Fake) Images() []string {
	return slices.Sorted(maps.Keys(f.images))
}

// BuildImage records the build and adds the tag to the image set.
func (f *Fake) BuildImage(req docker.BuildRequest) error {
	req.BuildArgs = maps.Clone(req.BuildArgs)
	req.ContextFiles = maps.Clone(req.ContextFiles)
	f.Builds = append(f.Builds, req)
	if f.BuildErr != nil {
		return f.BuildErr
	}
	f.images[req.Tag] = true
	return nil
}

// Run records the run.
func (f *Fake) Run(req docker.RunRequest) error {
	req.Mounts = slices.Clone(req.Mounts)
	req.Labels = maps.Clone(req.Labels)
	req.Command = slices.Clone(req.Command)
	f.Runs = append(f.Runs, req)
	return f.RunErr
}

// RunTask records the task.
func (f *Fake) RunTask(req docker.TaskRequest) error {
	req.Mounts = slices.Clone(req.Mounts)
	f.Tasks = append(f.Tasks, req)
	return f.TaskErr
}

// RemoveImage records the removal and drops the image. Removing a missing
// image is an error, as with `docker rmi`.
func (f *Fake) RemoveImage(ref string) error {
	f.Removed = append(f.Removed, ref)
	if f.RemoveErr != nil {
		return f.RemoveErr
	}
	if !f.images[ref] {
		return fmt.Errorf("no such image: %s", ref)
	}
	delete(f.images, ref)
	return nil
}

// ListImages returns the images in the safeagent repository, sorted.
func (f *Fake) ListImages() ([]string, error) {
	var refs []string
	for _, ref := range f.Images() {
		if strings.HasPrefix(ref, docker.Repository+"/") {
			refs = append(refs, ref)
		}
	}
	return refs, nil
}

// ListContainers returns preloaded containers carrying the v2 Project label.
func (f *Fake) ListContainers() ([]docker.Container, error) {
	var out []docker.Container
	for _, c := range f.containers {
		if _, ok := c.Labels[docker.LabelProject]; ok {
			out = append(out, c)
		}
	}
	return out, nil
}

// ImageExists reports whether the image is in the fake.
func (f *Fake) ImageExists(ref string) (bool, error) {
	return f.images[ref], nil
}

// AddVolume preloads a volume.
func (f *Fake) AddVolume(v docker.Volume) {
	f.volumes[v.Name] = docker.Volume{Name: v.Name, Labels: maps.Clone(v.Labels)}
}

// HasVolume reports whether the volume currently exists in the fake.
func (f *Fake) HasVolume(name string) bool {
	_, ok := f.volumes[name]
	return ok
}

// EnsureVolume records the request and creates the volume if it is missing.
func (f *Fake) EnsureVolume(req docker.VolumeRequest) error {
	req.Labels = maps.Clone(req.Labels)
	f.Ensured = append(f.Ensured, req)
	if _, ok := f.volumes[req.Name]; !ok {
		f.volumes[req.Name] = docker.Volume{Name: req.Name, Labels: maps.Clone(req.Labels)}
	}
	return nil
}

// ListVolumes returns volumes carrying LabelVolume, sorted by name.
func (f *Fake) ListVolumes() ([]docker.Volume, error) {
	var out []docker.Volume
	for _, name := range slices.Sorted(maps.Keys(f.volumes)) {
		v := f.volumes[name]
		if _, ok := v.Labels[docker.LabelVolume]; ok {
			out = append(out, docker.Volume{Name: v.Name, Labels: maps.Clone(v.Labels)})
		}
	}
	return out, nil
}

// RemoveVolume records the removal and drops the volume. Removing a missing
// volume is an error, as with `docker volume rm`.
func (f *Fake) RemoveVolume(name string) error {
	f.RemovedVolumes = append(f.RemovedVolumes, name)
	if err := f.RemoveVolumeErr[name]; err != nil {
		return err
	}
	if _, ok := f.volumes[name]; !ok {
		return fmt.Errorf("no such volume: %s", name)
	}
	delete(f.volumes, name)
	return nil
}
