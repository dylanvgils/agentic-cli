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
	Long:  "Manage named secrets, referred to as store:<name> in config, in the OS keychain or a private file where none works.",
	Args:  cobra.NoArgs,
}

var secretSetCmd = &cobra.Command{
	Use:   "set <name>",
	Short: "Store a one-line secret, read hidden from the terminal or from stdin",
	Example: `  agentic secret set github --expires 2027-03-01
  agentic secret set github-public < ~/github-token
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

var secretPruneCmd = &cobra.Command{
	Use:   "prune",
	Short: "Remove every stored secret, even with a corrupted index",
	Args:  cobra.NoArgs,
	RunE:  runSecretPrune,
}

var secretsCmd = &cobra.Command{
	Use:   "secrets",
	Short: "List stored secrets (shortcut for secret list)",
	Args:  cobra.NoArgs,
	RunE:  runSecretList,
}

// secretRow is one line of the secret list table.
type secretRow struct {
	name    string `table:"NAME"`
	backend string `table:"BACKEND"`
	updated string `table:"UPDATED"`
	expires string `table:"EXPIRES"`
}

func init() {
	rootCmd.AddCommand(secretCmd, secretsCmd)
	secretCmd.AddCommand(secretSetCmd, secretListCmd, secretRemoveCmd, secretPruneCmd)

	secretSetCmd.Flags().String("expires", "", "the secret's expiry date (YYYY-MM-DD), to warn before it expires")
	secretSetCmd.Flags().Bool("file", false, "store in a private file in agentic home even where a keychain works")
	secretSetCmd.Flags().Bool("yes", false, "replace an existing secret without asking")
	secretPruneCmd.Flags().Bool("yes", false, "remove every secret without asking")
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

	if err := confirmSecretReplace(cmd, name); err != nil {
		return err
	}

	value, err := readSecretValue(name)
	if err != nil {
		return err
	}

	entry, err := secretStore.Set(name, value, opts)
	if err != nil {
		return err
	}
	logging.Infof("stored secret %s (%s); refer to it as store:%s", name, entry.Backend, name)
	return nil
}

func runSecretList(_ *cobra.Command, _ []string) error {
	entries, err := secretStore.List()
	if err != nil {
		return err
	}

	if len(entries) == 0 {
		logging.Info("no stored secrets found")
		return nil
	}

	return writeTable(iostreams.Default().Out, secretRows(entries))
}

func runSecretRemove(_ *cobra.Command, args []string) error {
	if err := secretStore.Remove(args[0]); err != nil {
		return err
	}
	logging.Infof("removed secret %s", args[0])
	return nil
}

func runSecretPrune(cmd *cobra.Command, _ []string) error {
	if yes, _ := cmd.Flags().GetBool("yes"); !yes && !newTTYPrompter().ConfirmSecretPrune() {
		return fmt.Errorf("kept the stored secrets; pass --yes to remove them")
	}

	logging.Info("pruning stored secrets")
	entries, err := secretStore.Prune()
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		logging.Step("no stored secrets found")
	}
	for _, e := range entries {
		logging.Step(e.Name)
	}
	return nil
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

// readSecretValue reads name's value, prompting for it on a terminal.
func readSecretValue(name string) ([]byte, error) {
	if iostreams.IsTerminal() {
		logging.Promptf("value for secret %s: ", name)
	}
	value, err := iostreams.Default().ReadHidden(secretstore.MaxValueSize)
	if err != nil {
		return nil, fmt.Errorf("read secret: %w", err)
	}
	return value, nil
}

// confirmSecretReplace asks before replacing an existing secret unless --yes; without a terminal it refuses.
func confirmSecretReplace(cmd *cobra.Command, name string) error {
	if yes, _ := cmd.Flags().GetBool("yes"); yes {
		return nil
	}

	_, exists, err := secretStore.Lookup(name)
	if err != nil || !exists {
		return err
	}
	if !newTTYPrompter().ConfirmSecretReplace(name) {
		return fmt.Errorf("secret %s exists; pass --yes to replace it", name)
	}
	return nil
}

// secretRows returns the list table's rows for entries.
func secretRows(entries []secretstore.Entry) []secretRow {
	rows := make([]secretRow, len(entries))
	for i, e := range entries {
		rows[i] = secretRow{
			name:    e.Name,
			backend: string(e.Backend),
			updated: e.Updated.Local().Format(time.DateTime),
			expires: formatExpiry(e.Expires),
		}
	}
	return rows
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

	entries, err := secretStore.List()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}
