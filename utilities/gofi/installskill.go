package main

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/gherlein/gofi/skill"
	"github.com/gherlein/gofi/utilities/internal/installskill"
)

func newInstallSkillCommand() *cobra.Command {
	var (
		force bool
		dir   string
	)
	cmd := &cobra.Command{
		Use:   "install-skill [--dir DIR] [-f|--force]",
		Short: "Install the agent skill that teaches gofi into the skills store",
		Long: `Install the agent skill that teaches an AI agent to use gofi.

The skill is embedded in this binary and written to <store>/` + skill.Name + `, per the
Skill Self-Installation Specification. The store is $SM_DEFAULT_STORE_DIR when set
(a leading ~/ expands to $HOME; empty or relative is an error, with no fallback),
else ~/skills. Nothing else in the store is touched. Agents that read only their
own skills directory see it after a mirror step such as ` + "`sm sync`" + `.

--dir DIR installs into DIR instead, for this run only (~ expands to $HOME; a
relative DIR is taken from the current directory; an empty DIR is a usage error).
DIR is not the store: sm reads it only once a config lists it in "sources".

Needs no config file, credentials, or controller.

An existing, different copy is left alone unless -f/--force is given. An identical
copy is a successful no-op. Never prompts.

Exit codes:
  0  installed, replaced, or already up to date
  1  failure: store not writable, I/O error, invalid SM_DEFAULT_STORE_DIR, or
     store location unresolvable
  2  usage error
  3  refused: a different copy is installed and --force was not given`,
		Args: wrapArgsError(cobra.NoArgs),

		// Replaces the root's PersistentPreRunE, which loads config.toml and
		// resolves a target: installing a skill needs neither, and a broken
		// config must not block it (C-SKILL-004).
		PersistentPreRunE: func(*cobra.Command, []string) error { return nil },

		RunE: func(cmd *cobra.Command, _ []string) error {
			var (
				store string
				err   error
			)
			if cmd.Flags().Changed("dir") {
				// An empty --dir (usually an unset shell variable) must never
				// quietly mean "the default store".
				if dir == "" {
					return fmt.Errorf("%w: --dir must not be empty", errUsage)
				}
				store, err = installskill.DirPath(dir)
			} else {
				store, err = installskill.StorePath()
			}
			if err != nil {
				return err
			}
			outcome, path, err := installskill.Install(skill.FS(), skill.Name, store, force)
			if errors.Is(err, installskill.ErrConflict) {
				return fmt.Errorf("%w: %s", errRefused, err)
			}
			if err != nil {
				return err
			}
			switch outcome {
			case installskill.Unchanged:
				fmt.Fprintf(cmd.OutOrStdout(), "skill %s already up to date at %s; nothing changed\n", skill.Name, path)
			case installskill.Replaced:
				fmt.Fprintf(cmd.OutOrStdout(), "replaced skill %s at %s\n", skill.Name, path)
			default:
				fmt.Fprintf(cmd.OutOrStdout(), "installed skill %s at %s\n", skill.Name, path)
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&force, "force", "f", false, "replace an existing, different copy")
	cmd.Flags().StringVar(&dir, "dir", "", "install into `DIR` instead of the store (not read by sm until a config lists it)")
	return cmd
}
