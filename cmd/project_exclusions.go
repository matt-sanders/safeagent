package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"safeagent/docker"
	"safeagent/project"
	"safeagent/table"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"
)

// exclusionsNote explains how Exclusion paths apply; shown under listings.
const exclusionsNote = "Paths are relative to the directory the session starts in."

func newProjectExclusionsCommand(deps Deps) *cobra.Command {
	c := &cobra.Command{
		Use:   "exclusions",
		Short: "Manage the paths hidden from Sessions (e.g. node_modules)",
	}
	c.AddCommand(newExclusionsLsCommand(deps), newExclusionsAddCommand(deps), newExclusionsRmCommand(deps), newExclusionsPruneCommand(deps))
	return c
}

// printExclusions writes the table of every Exclusion p's Sessions get,
// marking the built-in ones, followed by the note.
func printExclusions(cmd *cobra.Command, p project.Project) error {
	out := cmd.OutOrStdout()
	var rows [][]string
	for _, e := range p.AllExclusions() {
		source := "project"
		if project.IsBuiltinExclusion(e) {
			source = "built in"
		}
		rows = append(rows, []string{e, source})
	}
	if err := table.Print(out, "No exclusions.", []string{"PATH", "SOURCE"}, rows); err != nil {
		return err
	}
	fmt.Fprintf(out, "\n%s\n", exclusionsNote)
	return nil
}

func newExclusionsLsCommand(deps Deps) *cobra.Command {
	var path string
	c := &cobra.Command{
		Use:   "ls",
		Short: "List the Project's Exclusions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := resolveProject(deps, path)
			if err != nil {
				return err
			}
			return printExclusions(cmd, p)
		},
	}
	addProjectFlag(c, &path)
	return c
}

func newExclusionsAddCommand(deps Deps) *cobra.Command {
	var path string
	c := &cobra.Command{
		Use:   "add [<path>]",
		Short: "Hide a path (relative to the session's start directory) from Sessions",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := resolveProject(deps, path)
			if err != nil {
				return err
			}
			var exclusion string
			if len(args) == 1 {
				exclusion = args[0]
			} else {
				err := runForm(cmd, huh.NewInput().
					Title("Path to exclude").
					Description(exclusionsNote).
					Value(&exclusion).
					Validate(func(s string) error {
						_, err := project.CleanExclusion(s)
						return err
					}))
				if err != nil {
					return err
				}
			}
			added, err := project.NewStore(deps.ConfigRoot).AddExclusion(p.Path, exclusion)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Excluded %s in project %s.\n", added, p.Path)
			return nil
		},
	}
	addProjectFlag(c, &path)
	return c
}

func newExclusionsRmCommand(deps Deps) *cobra.Command {
	var path string
	c := &cobra.Command{
		Use:   "rm <path>",
		Short: "Stop hiding a path from Sessions",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := resolveProject(deps, path)
			if err != nil {
				return err
			}
			removed, err := project.NewStore(deps.ConfigRoot).RemoveExclusion(p.Path, args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Removed exclusion %s from project %s.\n", removed, p.Path)
			return nil
		},
	}
	addProjectFlag(c, &path)
	return c
}

func newExclusionsPruneCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "prune",
		Short: "Remove the volumes of Exclusions that are gone (e.g. deleted worktrees), across all Projects",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			volumes, err := deps.Docker.ListVolumes()
			if err != nil {
				return err
			}
			projects, err := project.NewStore(deps.ConfigRoot).List()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			removed, failed := 0, 0
			for _, v := range volumes {
				if v.Labels[docker.LabelVolume] != docker.VolumeExclusion {
					continue
				}
				reason, err := staleExclusionReason(v, projects)
				if err != nil {
					return err
				}
				if reason == "" {
					continue
				}
				target := filepath.Join(v.Labels[docker.LabelExclusionDir], v.Labels[docker.LabelExclusionPath])
				if err := deps.Docker.RemoveVolume(v.Name); err != nil {
					fmt.Fprintf(out, "Could not remove the volume for %s: %v\n", target, err)
					failed++
					continue
				}
				fmt.Fprintf(out, "Removed the volume for %s (%s).\n", target, reason)
				removed++
			}
			if removed == 0 && failed == 0 {
				fmt.Fprintln(out, "No exclusion volumes to prune.")
			}
			if failed > 0 {
				return fmt.Errorf("%d exclusion volume(s) could not be removed (is a Session still using them?)", failed)
			}
			return nil
		},
	}
}

// staleExclusionReason says why an Exclusion volume is no longer needed, or
// returns "" if it still is: its start directory is gone, its Project is gone,
// or the Project no longer has that Exclusion.
func staleExclusionReason(v docker.Volume, projects []project.Project) (string, error) {
	dir := v.Labels[docker.LabelExclusionDir]
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return "directory no longer exists", nil
	} else if err != nil {
		return "", fmt.Errorf("checking %s: %w", dir, err)
	}
	i := slices.IndexFunc(projects, func(p project.Project) bool { return p.Path == v.Labels[docker.LabelProject] })
	if i < 0 {
		return "project no longer exists", nil
	}
	if !slices.Contains(projects[i].AllExclusions(), v.Labels[docker.LabelExclusionPath]) {
		return "no longer excluded", nil
	}
	return "", nil
}
