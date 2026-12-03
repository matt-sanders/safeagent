package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"

	"safeagent/docker"
	"safeagent/project"
)

// cacheMountPath is where a Session sees its Stack's cache volume: the image
// user's ~/.cache, which the base Dockerfile also points npm's cache and
// pnpm's store at.
const cacheMountPath = "/home/developer/.cache"

// cacheVolumeName is the name of the cache volume shared by every Session
// using the Stack.
func cacheVolumeName(stackID string) string {
	return "safeagent-cache-" + stackID
}

// exclusionVolumeName is the name of the volume holding the Exclusion path
// for Sessions started in dir. One volume per start directory and path keeps
// each worktree's copy (e.g. its node_modules) across Sessions.
func exclusionVolumeName(dir, path string) string {
	sum := sha256.Sum256([]byte(dir + "\x00" + path))
	return "safeagent-exclusion-" + hex.EncodeToString(sum[:8])
}

// sessionVolume is a named volume a Session mounts at target.
type sessionVolume struct {
	req    docker.VolumeRequest
	target string
}

// sessionVolumes returns the named volumes a Session of p started from cwd
// mounts: its Stack's cache volume, then one volume per Exclusion (built-in
// ones included), relative to
// cwd (not the Project path) so they work per worktree or subdirectory.
func sessionVolumes(p project.Project, img, cwd string) []sessionVolume {
	vols := []sessionVolume{{
		req: docker.VolumeRequest{
			Name:   cacheVolumeName(p.StackID),
			Image:  img,
			Labels: map[string]string{docker.LabelVolume: docker.VolumeCache, docker.LabelStack: p.StackID},
		},
		target: cacheMountPath,
	}}
	for _, e := range p.AllExclusions() {
		vols = append(vols, sessionVolume{
			req: docker.VolumeRequest{
				Name:  exclusionVolumeName(cwd, e),
				Image: img,
				Labels: map[string]string{
					docker.LabelVolume:        docker.VolumeExclusion,
					docker.LabelProject:       p.Path,
					docker.LabelExclusionDir:  cwd,
					docker.LabelExclusionPath: e,
				},
			},
			target: filepath.Join(cwd, e),
		})
	}
	return vols
}
