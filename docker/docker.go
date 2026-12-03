// Package docker is safeagent's narrow port onto Docker. Commands depend on the
// Docker interface; the binary wires in CLI (which shells out to `docker`) and
// tests wire in dockertest.Fake.
package docker

// Repository is the Docker repository every safeagent v2 Image lives in. An
// Image's reference is "safeagent/<stack-id>:<profile-id>".
const Repository = "safeagent"

// Labels set on every v2 Session container so `session ls` can identify them
// and fill in its columns without parsing image names.
const (
	LabelProject = "safeagent.v2.project"
	LabelProfile = "safeagent.v2.profile"
	LabelStack   = "safeagent.v2.stack"
)

// Labels set on the named volumes safeagent creates, so they can be listed
// and pruned. LabelVolume holds the volume's kind (VolumeExclusion or
// VolumeCache); exclusion volumes also carry LabelProject and the two below,
// and cache volumes carry LabelStack.
const (
	LabelVolume        = "safeagent.v2.volume"
	LabelExclusionDir  = "safeagent.v2.exclusion.dir"
	LabelExclusionPath = "safeagent.v2.exclusion.path"

	VolumeExclusion = "exclusion"
	VolumeCache     = "cache"
)

// VolumeOwner is the uid:gid of the user every Image runs as (see the base
// Dockerfile). New volumes are handed to it, since Docker creates them owned
// by root.
const VolumeOwner = "1000:1000"

// Docker is everything safeagent asks of Docker.
type Docker interface {
	// BuildImage builds an image from an in-memory Dockerfile.
	BuildImage(req BuildRequest) error
	// Run starts an interactive, ephemeral container attached to the terminal.
	Run(req RunRequest) error
	// RunTask runs a non-interactive, ephemeral container that executes a
	// bash script, bypassing the image's entrypoint.
	RunTask(req TaskRequest) error
	// RemoveImage removes an image by reference.
	RemoveImage(ref string) error
	// ListImages returns the references of every image in the safeagent
	// repository, e.g. "safeagent/<stack-id>:<profile-id>".
	ListImages() ([]string, error)
	// ListContainers returns running containers that carry the safeagent v2
	// Project label.
	ListContainers() ([]Container, error)
	// ImageExists reports whether an image with the reference exists locally.
	ImageExists(ref string) (bool, error)
	// EnsureVolume creates the named volume with its labels unless it
	// already exists, and hands a new volume to VolumeOwner.
	EnsureVolume(req VolumeRequest) error
	// ListVolumes returns every volume carrying LabelVolume.
	ListVolumes() ([]Volume, error)
	// RemoveVolume removes a volume by name.
	RemoveVolume(name string) error
}

// VolumeRequest describes a named volume a Session needs. Image is the Image
// used to set the new volume's owner.
type VolumeRequest struct {
	Name   string
	Labels map[string]string
	Image  string
}

// Volume is a named volume safeagent created.
type Volume struct {
	Name   string
	Labels map[string]string
}

// BuildRequest describes an image build.
type BuildRequest struct {
	Tag        string
	Dockerfile string
	BuildArgs  map[string]string
	// ContextFiles are extra files written into the build context, keyed by
	// file name, so the Dockerfile can COPY them.
	ContextFiles map[string]string
}

// TaskRequest describes a non-interactive container run: Script is run with
// bash in Image, with Mounts.
type TaskRequest struct {
	Image  string
	Mounts []Mount
	Script string
}

// Mount makes Source (a host path) available at Target. When Volume is set,
// the named volume is mounted at Target instead and Source is unused.
type Mount struct {
	Source string
	Volume string
	Target string
}

// RunRequest describes a container run.
type RunRequest struct {
	Image   string
	Workdir string
	Mounts  []Mount
	Labels  map[string]string
	// Command is passed to the image's shell entrypoint as `-ic "<command>"`.
	// Empty means an interactive shell.
	Command []string
}

// Container is a running safeagent container.
type Container struct {
	ID         string
	Image      string
	Workdir    string
	Labels     map[string]string
	RunningFor string
}
