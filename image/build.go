package image

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"safeagent/docker"
	"safeagent/profile"
	"safeagent/stack"
)

// NodeVersionArg is the build arg that carries a Stack's node version.
const NodeVersionArg = "NODE_VERSION"

// Dockerfile composes the full Dockerfile for the Image of st and p: the base
// Dockerfile with the Stack's fragment spliced in, then the Profile's. A
// missing fragment file counts as empty.
func Dockerfile(configRoot string, st stack.Stack, p profile.Profile) (string, error) {
	stackExtra, err := readFragment(stack.NewStore(configRoot).DockerfilePath(st.ID))
	if err != nil {
		return "", err
	}
	profileExtra, err := readFragment(profile.NewStore(configRoot).DockerfilePath(p.ID))
	if err != nil {
		return "", err
	}
	return docker.ComposeDockerfile(stackExtra, profileExtra), nil
}

// ClaudeInstallMountPath is where every Session sees the shared Claude
// install folder: Claude Code's own versions folder.
const ClaudeInstallMountPath = "/home/developer/.local/share/claude"

// claudeInstallScript installs (or updates to) the latest Claude Code, unless
// the shared folder already has it: the release service's "latest" file is a
// few bytes, while the installer downloads the whole binary every time. If the
// version lookup fails, it falls through to the installer.
const claudeInstallScript = `latest=$(curl -fsSL https://downloads.claude.ai/claude-code-releases/latest 2>/dev/null)
if [ -n "$latest" ] && [ -x "$HOME/.local/share/claude/versions/$latest" ]; then
  echo "Claude Code $latest is already installed."
  exit 0
fi
curl -fsSL https://claude.ai/install.sh | bash`

// ClaudeInstallDir is the host folder, shared by every Image and Session, that
// holds Claude Code's installed versions. Keeping it outside the Images means
// Claude's auto-updates persist across Sessions without a rebuild.
func ClaudeInstallDir(configRoot string) string {
	return filepath.Join(configRoot, "claude-install")
}

// ClaudeInstallMount returns the Session mount for the shared Claude install
// folder, creating the host folder if needed (Docker would otherwise create it
// owned by root).
func ClaudeInstallMount(configRoot string) (docker.Mount, error) {
	dir := ClaudeInstallDir(configRoot)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return docker.Mount{}, err
	}
	return docker.Mount{Source: dir, Target: ClaudeInstallMountPath}, nil
}

// Build builds (or rebuilds) the Image of st and p, tagged Ref(st.ID, p.ID),
// with the Stack's node version as a build arg, then installs the latest
// Claude Code into the shared install folder from a throwaway container of the
// new Image. Nothing secret is ever part of the build: credentials are mounted
// at run time instead.
func Build(d docker.Docker, configRoot string, st stack.Stack, p profile.Profile) error {
	dockerfile, err := Dockerfile(configRoot, st, p)
	if err != nil {
		return err
	}
	ref := Ref(st.ID, p.ID)
	if err := d.BuildImage(docker.BuildRequest{
		Tag:          ref,
		Dockerfile:   dockerfile,
		BuildArgs:    map[string]string{NodeVersionArg: st.Node},
		ContextFiles: map[string]string{docker.EntrypointFile: docker.Entrypoint},
	}); err != nil {
		return err
	}
	mount, err := ClaudeInstallMount(configRoot)
	if err != nil {
		return err
	}
	if err := d.RunTask(docker.TaskRequest{
		Image:  ref,
		Mounts: []docker.Mount{mount},
		Script: claudeInstallScript,
	}); err != nil {
		return fmt.Errorf("installing Claude Code: %w", err)
	}
	return nil
}

func readFragment(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(data), err
}
