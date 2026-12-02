package cli

import (
	"fmt"
	"time"

	"github.com/dylanvgils/agentic-cli/internal/infra/iostreams"
	"github.com/dylanvgils/agentic-cli/internal/infra/logging"
	"github.com/dylanvgils/agentic-cli/internal/infra/secretstore"
	"github.com/spf13/cobra"
)

var secretCmd = &cobra.Command{
	Use:   "secret",
	Short: "Manage stored secrets, such as fine-grained GitHub tokens",
	Long: "Manage named secrets, such as API tokens. Values live in the OS keychain (macOS Keychain,\n" +
		"Secret Service through secret-tool, Windows Credential Manager), or in a private file in agentic home where none works.",
	Args: cobra.NoArgs,
}

var secretSetCmd = &cobra.Command{
	Use:   "set <name>",
	Short: "Store a secret, read hidden from the terminal or from stdin",
	Long: "Store a secret under name, replacing an existing one after confirmation. The value is read without echo on a\n" +
		"terminal, else from stdin; it must be one line.",
	Example: `  agentic secret set github --expires 2027-03-01
  agentic secret set aqua < ~/aqua-token
  gh auth token | agentic secret set github --yes  # gh's token can reach every repo you can`,
	Args:              cobra.ExactArgs(1),
	RunE:              runSecretSet,
	ValidArgsFunction: secretNamesFunc,
}

var secretListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List stored secrets, never their values",
	Args:    cobra.NoArgs,
	RunE:    runSecretList,
}

var secretRemoveCmd = &cobra.Command{
	Use:               "remove <name>",
	Aliases:           []string{"rm"},
	Short:             "Remove a stored secret",
	Args:              cobra.ExactArgs(1),
	RunE:              runSecretRemove,
	ValidArgsFunction: secretNamesFunc,
}

// secretRow is one line of the secret list table.
type secretRow struct {
	name    string `table:"NAME"`
	backend string `table:"BACKEND"`
	updated string `table:"UPDATED"`
	expires string `table:"EXPIRES"`
}

func init() {
	rootCmd.AddCommand(secretCmd)
	secretCmd.AddCommand(secretSetCmd, secretListCmd, secretRemoveCmd)

	secretSetCmd.Flags().String("expires", "", "the secret's expiry date (YYYY-MM-DD), to warn before it expires")
	secretSetCmd.Flags().Bool("file", false, "store in a private file in agentic home even where a keychain works")
	secretSetCmd.Flags().Bool("yes", false, "replace an existing secret without asking")
}

func runSecretSet(cmd *cobra.Command, args []string) error {
	name := args[0]
	if err := secretstore.CheckName(name); err != nil {
		return err
	}
	opts, err := secretSetOptions(cmd)
	if err != nil {
		return err
	}

	store := newSecretStore()
	if err := confirmSecretReplace(cmd, store, name); err != nil {
		return err
	}

	if iostreams.IsTerminal() {
		logging.Promptf("value for secret %s: ", name)
	}
	value, err := iostreams.Default().ReadHidden(secretstore.MaxValueSize)
	if err != nil {
		return fmt.Errorf("read secret: %w", err)
	}

	entry, err := store.Set(name, value, opts)
	if err != nil {
		return err
	}
	logging.Infof("stored secret %s (%s)", name, entry.Backend)
	return nil
}

func runSecretList(_ *cobra.Command, _ []string) error {
	entries, err := newSecretStore().List()
	if err != nil {
		return err
	}

	if len(entries) == 0 {
		logging.Info("no stored secrets found")
		return nil
	}

	rows := make([]secretRow, len(entries))
	for i, e := range entries {
		rows[i] = secretRow{
			name:    e.Name,
			backend: string(e.Backend),
			updated: e.Updated.Local().Format(time.DateTime),
			expires: formatExpiry(e.Expires),
		}
	}
	return writeTable(iostreams.Default().Out, rows)
}

func runSecretRemove(_ *cobra.Command, args []string) error {
	if err := newSecretStore().Remove(args[0]); err != nil {
		return err
	}
	logging.Infof("removed secret %s", args[0])
	return nil
}

// newSecretStore returns the secret store in agentic home over the OS keychain.
func newSecretStore() *secretstore.Store {
	return secretstore.New(toolHome, secretKeychain)
}

// secretSetOptions returns the store options from set's flags.
func secretSetOptions(cmd *cobra.Command) (secretstore.SetOptions, error) {
	file, _ := cmd.Flags().GetBool("file")
	opts := secretstore.SetOptions{File: file}

	expires, _ := cmd.Flags().GetString("expires")
	if expires == "" {
		return opts, nil
	}

	date, err := time.Parse(time.DateOnly, expires)
	if err != nil {
		return opts, fmt.Errorf("invalid --expires %q: use YYYY-MM-DD", expires)
	}
	opts.Expires = date
	return opts, nil
}

// confirmSecretReplace asks before replacing an existing secret, unless --yes; without a terminal it refuses, since
// stdin carries the value.
func confirmSecretReplace(cmd *cobra.Command, store *secretstore.Store, name string) error {
	if yes, _ := cmd.Flags().GetBool("yes"); yes {
		return nil
	}

	_, exists, err := store.Lookup(name)
	if err != nil || !exists {
		return err
	}
	if !newTTYPrompter().ConfirmSecretReplace(name) {
		return fmt.Errorf("secret %s exists; pass --yes to replace it", name)
	}
	return nil
}

// formatExpiry returns date as YYYY-MM-DD, empty when unknown.
func formatExpiry(date time.Time) string {
	if date.IsZero() {
		return ""
	}
	return date.Format(time.DateOnly)
}

// secretNamesFunc completes stored secret names.
func secretNamesFunc(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	entries, err := newSecretStore().List()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}
