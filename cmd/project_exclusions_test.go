package cmd_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"safeagent/docker"
)

const exclusionsNote = "Paths are relative to the directory the session starts in."

func TestExclusionsAddThenLsShowsTableWithNote(t *testing.T) {
	env := setup(t)
	env.MustRun("project", "create", "--profile", "work", "--stack", "node22")

	if got := env.MustRun("project", "exclusions", "ls"); got != "PATH          SOURCE\nnode_modules  built in\n\n"+exclusionsNote+"\n" {
		t.Fatalf("fresh ls should show only the built-in exclusion: got %q", got)
	}

	out := env.MustRun("project", "exclusions", "add", "dist")
	if !strings.Contains(out, "dist") {
		t.Fatalf("expected confirmation naming the exclusion, got %q", out)
	}
	env.MustRun("project", "exclusions", "add", "build/")

	want := "PATH          SOURCE\n" +
		"node_modules  built in\n" +
		"dist          project\n" +
		"build         project\n" +
		"\n" + exclusionsNote + "\n"
	if got := env.MustRun("project", "exclusions", "ls"); got != want {
		t.Fatalf("ls:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestExclusionsRejectDuplicatesAndMissingRemovals(t *testing.T) {
	env := setup(t)
	env.MustRun("project", "create", "--profile", "work", "--stack", "node22")
	env.MustRun("project", "exclusions", "add", "dist")

	_, err := env.Run("project", "exclusions", "add", "./dist")
	if err == nil || !strings.Contains(err.Error(), "already excluded") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
	_, err = env.Run("project", "exclusions", "rm", "build")
	if err == nil || !strings.Contains(err.Error(), "not excluded") {
		t.Fatalf("expected missing-exclusion error, got %v", err)
	}
	for _, bad := range []string{"/abs/path", "../outside", "."} {
		if _, err := env.Run("project", "exclusions", "add", bad); err == nil {
			t.Fatalf("expected %q to be rejected", bad)
		}
	}

	out := env.MustRun("project", "exclusions", "rm", "dist")
	if !strings.Contains(out, "dist") {
		t.Fatalf("expected confirmation naming the exclusion, got %q", out)
	}
	if got := env.MustRun("project", "exclusions", "ls"); got != "PATH          SOURCE\nnode_modules  built in\n\n"+exclusionsNote+"\n" {
		t.Fatalf("after rm: got %q", got)
	}
}

func TestBuiltinNodeModulesExclusionCannotBeAddedOrRemoved(t *testing.T) {
	env := setup(t)
	env.MustRun("project", "create", "--profile", "work", "--stack", "node22")

	if _, err := env.Run("project", "exclusions", "add", "./node_modules/"); err == nil || !strings.Contains(err.Error(), "always excluded") {
		t.Fatalf("expected add to explain node_modules is always excluded, got %v", err)
	}
	if _, err := env.Run("project", "exclusions", "rm", "node_modules"); err == nil || !strings.Contains(err.Error(), "built in") {
		t.Fatalf("expected rm to refuse the built-in exclusion, got %v", err)
	}
}

func TestProjectThatStoredNodeModulesGetsOneVolumeForIt(t *testing.T) {
	env := setup(t)
	env.MustRun("project", "create", "--profile", "work", "--stack", "node22")
	path := filepath.Join(env.ConfigRoot, "projects.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Projects made before node_modules was built in may have stored it.
	data = []byte(strings.Replace(string(data), `"exclusions": []`, `"exclusions": ["node_modules"]`, 1))
	if !strings.Contains(string(data), `["node_modules"]`) {
		t.Fatalf("could not seed a stored node_modules exclusion:\n%s", data)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	env.MustRun()

	target := filepath.Join(env.Cwd, "node_modules")
	n := 0
	for _, m := range env.Docker.Runs[0].Mounts {
		if m.Target == target {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("expected one mount at %s, got %d: %+v", target, n, env.Docker.Runs[0].Mounts)
	}
	if got := env.MustRun("project", "exclusions", "ls"); got != "PATH          SOURCE\nnode_modules  built in\n\n"+exclusionsNote+"\n" {
		t.Fatalf("stored duplicate should be listed once: got %q", got)
	}
}

func TestExclusionsTargetProjectFlagOrClosestAncestor(t *testing.T) {
	env := setup(t)
	outer := env.Cwd
	inner := mkdir(t, filepath.Join(outer, "packages", "api"))
	env.MustRun("project", "create", "--profile", "work", "--stack", "node22")
	env.MustRun("project", "create", "-p", inner, "--profile", "work", "--stack", "node22")

	env.Cwd = mkdir(t, filepath.Join(inner, "src"))
	env.MustRun("project", "exclusions", "add", "dist")
	env.MustRun("project", "exclusions", "add", "coverage", "-p", outer)

	if got := env.MustRun("project", "exclusions", "ls"); !strings.Contains(got, "dist") || strings.Contains(got, "coverage") {
		t.Fatalf("closest-ancestor ls: got %q", got)
	}
	if got := env.MustRun("project", "exclusions", "ls", "-p", outer); !strings.Contains(got, "coverage") || strings.Contains(got, "dist") {
		t.Fatalf("-p ls: got %q", got)
	}
	env.MustRun("project", "exclusions", "rm", "coverage", "-p", outer)
	if got := env.MustRun("project", "exclusions", "ls", "-p", outer); got != "PATH          SOURCE\nnode_modules  built in\n\n"+exclusionsNote+"\n" {
		t.Fatalf("-p rm: got %q", got)
	}

	env.Cwd = t.TempDir()
	for _, args := range [][]string{
		{"project", "exclusions", "ls"},
		{"project", "exclusions", "add", "x"},
		{"project", "exclusions", "rm", "x"},
	} {
		if _, err := env.Run(args...); err == nil || !strings.Contains(err.Error(), "no project found") {
			t.Fatalf("%v: expected no-project error, got %v", args, err)
		}
	}
}

// exclusionVolume returns the named volume a run mounts at target, failing
// the test if there is none.
func exclusionVolume(t *testing.T, run docker.RunRequest, target string) string {
	t.Helper()
	for _, m := range run.Mounts {
		if m.Target == target {
			if m.Volume == "" {
				t.Fatalf("expected a named volume at %s, got %+v", target, m)
			}
			return m.Volume
		}
	}
	t.Fatalf("no mount at %s in %+v", target, run.Mounts)
	return ""
}

func TestSessionFromSubdirectoryGetsNamedVolumesForExclusions(t *testing.T) {
	env := setup(t)
	root := env.Cwd
	env.MustRun("project", "create", "--profile", "work", "--stack", "node22")
	env.MustRun("project", "exclusions", "add", "build/out")

	sub := mkdir(t, filepath.Join(root, "packages", "web"))
	env.Cwd = sub
	env.MustRun()

	run := env.Docker.Runs[0]
	nm := exclusionVolume(t, run, filepath.Join(sub, "node_modules"))
	out := exclusionVolume(t, run, filepath.Join(sub, "build", "out"))
	if nm == out {
		t.Fatalf("each exclusion needs its own volume, both got %s", nm)
	}
	for _, m := range run.Mounts {
		if m.Target == filepath.Join(root, "node_modules") {
			t.Fatalf("exclusion applied relative to the project root, not cwd: %+v", run.Mounts)
		}
	}
	i := slices.IndexFunc(env.Docker.Ensured, func(r docker.VolumeRequest) bool { return r.Name == nm })
	if i < 0 {
		t.Fatalf("volume %s was not ensured: %+v", nm, env.Docker.Ensured)
	}
	wantLabels := map[string]string{
		docker.LabelVolume:        docker.VolumeExclusion,
		docker.LabelProject:       root,
		docker.LabelExclusionDir:  sub,
		docker.LabelExclusionPath: "node_modules",
	}
	if !maps.Equal(env.Docker.Ensured[i].Labels, wantLabels) {
		t.Fatalf("labels %v, want %v", env.Docker.Ensured[i].Labels, wantLabels)
	}
}

func TestExclusionVolumesPersistPerStartDirectory(t *testing.T) {
	env := setup(t)
	root := env.Cwd
	env.MustRun("project", "create", "--profile", "work", "--stack", "node22")
	a := mkdir(t, filepath.Join(root, "branch-a"))
	b := mkdir(t, filepath.Join(root, "branch-b"))

	env.Cwd = a
	env.MustRun()
	env.MustRun()
	env.Cwd = b
	env.MustRun()

	first := exclusionVolume(t, env.Docker.Runs[0], filepath.Join(a, "node_modules"))
	again := exclusionVolume(t, env.Docker.Runs[1], filepath.Join(a, "node_modules"))
	other := exclusionVolume(t, env.Docker.Runs[2], filepath.Join(b, "node_modules"))
	if first != again {
		t.Fatalf("the same worktree should reuse its volume: %s then %s", first, again)
	}
	if first == other {
		t.Fatalf("different worktrees should get different volumes, both got %s", first)
	}
}

func TestExclusionsPruneRemovesOnlyStaleVolumes(t *testing.T) {
	env := setup(t)
	root := env.Cwd
	env.MustRun("project", "create", "--profile", "work", "--stack", "node22")
	env.MustRun("project", "exclusions", "add", "dist")
	kept := mkdir(t, filepath.Join(root, "kept"))
	gone := mkdir(t, filepath.Join(root, "gone"))

	env.Cwd = kept
	env.MustRun()
	env.Cwd = gone
	env.MustRun()
	keptNM := exclusionVolume(t, env.Docker.Runs[0], filepath.Join(kept, "node_modules"))
	keptDist := exclusionVolume(t, env.Docker.Runs[0], filepath.Join(kept, "dist"))
	goneNM := exclusionVolume(t, env.Docker.Runs[1], filepath.Join(gone, "node_modules"))

	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	env.Cwd = root
	env.MustRun("project", "exclusions", "rm", "dist")

	out := env.MustRun("project", "exclusions", "prune")
	if !strings.Contains(out, filepath.Join(gone, "node_modules")+" (directory no longer exists)") ||
		!strings.Contains(out, filepath.Join(kept, "dist")+" (no longer excluded)") {
		t.Fatalf("unexpected prune output:\n%s", out)
	}
	if !env.Docker.HasVolume(keptNM) {
		t.Fatal("a volume still in use was pruned")
	}
	if env.Docker.HasVolume(keptDist) || env.Docker.HasVolume(goneNM) {
		t.Fatalf("stale volumes survived; removed %v", env.Docker.RemovedVolumes)
	}
	if !env.Docker.HasVolume("safeagent-cache-" + stackID(t, env, "node22")) {
		t.Fatal("prune must leave cache volumes alone")
	}

	if got := env.MustRun("project", "exclusions", "prune"); got != "No exclusion volumes to prune.\n" {
		t.Fatalf("second prune: %q", got)
	}
}

func TestExclusionsPruneRemovesVolumesOfRemovedProjectsAndReportsFailures(t *testing.T) {
	env := setup(t)
	dir := mkdir(t, filepath.Join(env.Cwd, "app"))
	env.Docker.AddVolume(docker.Volume{Name: "safeagent-exclusion-orphan", Labels: map[string]string{
		docker.LabelVolume:        docker.VolumeExclusion,
		docker.LabelProject:       dir,
		docker.LabelExclusionDir:  dir,
		docker.LabelExclusionPath: "node_modules",
	}})
	env.Docker.RemoveVolumeErr = map[string]error{"safeagent-exclusion-orphan": errors.New("volume is in use")}

	out, err := env.Run("project", "exclusions", "prune")
	if err == nil || !strings.Contains(out, "Could not remove the volume for "+filepath.Join(dir, "node_modules")) {
		t.Fatalf("expected a reported failure, got %v:\n%s", err, out)
	}

	env.Docker.RemoveVolumeErr = nil
	out = env.MustRun("project", "exclusions", "prune")
	if !strings.Contains(out, "(project no longer exists)") || env.Docker.HasVolume("safeagent-exclusion-orphan") {
		t.Fatalf("orphaned volume not pruned:\n%s", out)
	}
}

func TestProjectInspectShowsExclusions(t *testing.T) {
	env := setup(t)
	env.MustRun("project", "create", "--profile", "work", "--stack", "node22")

	if got := env.MustRun("project", "inspect"); !strings.HasSuffix(got, "\nExclusions:\n"+"PATH          SOURCE\nnode_modules  built in\n\n"+exclusionsNote+"\n") {
		t.Fatalf("expected only the built-in exclusion, got:\n%s", got)
	}

	env.MustRun("project", "exclusions", "add", "dist")
	want := "\nExclusions:\nPATH          SOURCE\nnode_modules  built in\ndist          project\n\n" + exclusionsNote + "\n"
	if got := env.MustRun("project", "inspect"); !strings.HasSuffix(got, want) {
		t.Fatalf("inspect:\ngot:\n%s\nwant suffix:\n%s", got, want)
	}
}
