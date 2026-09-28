// Package cli — vault management commands.
package cli

import (
	"errors"
	"fmt"
	"os"
	"syscall"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/vault"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var vaultCmd = &cobra.Command{
	Use:   "vault",
	Short: "Manage the encrypted credential vault",
	Long: `Manage the encrypted credential vault at ~/.config/etsi-portal-tool/<profile>/vault.enc.

Credentials are encrypted with AES-256-GCM, key derived via Argon2id from
your master passphrase. Use ETSI_VAULT_PASSPHRASE env var for headless/agent
use, or omit it for interactive terminal prompt.`,
}

var vaultInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Create a new encrypted vault",
	Long: `Create a new encrypted vault at ~/.config/etsi-portal-tool/<profile>/vault.enc.

You'll be prompted for a master passphrase (or use ETSI_VAULT_PASSPHRASE).
WARNING: This will overwrite any existing vault!`,
	RunE: func(cmd *cobra.Command, args []string) error {
		configDir, err := config.Dir(activeProfile)
		if err != nil {
			return err
		}
		v, err := vault.Open(configDir)
		if err != nil {
			return err
		}

		if v.Exists() {
			overwrite, _ := cmd.Flags().GetBool("force")
			if !overwrite {
				return fmt.Errorf("vault already exists at %s (use --force to overwrite)", v.Path())
			}
		}

		passphrase, err := readPassphraseTwice()
		if err != nil {
			return err
		}

		if err := v.Init(passphrase); err != nil {
			return fmt.Errorf("creating vault: %w", err)
		}
		fmt.Printf("✓ Vault created at %s\n", v.Path())
		return nil
	},
}

// validateVaultSetArgs is a custom cobra.Args validator for vault set that
// produces an actionable error when the user gets the -p / positional
// ordering wrong. Cobra consumes persistent flags after positional args
// silently, so 'vault set etsi -p <profile>' parses with only one positional
// (etsi) and fails RangeArgs(2,3) with the cryptic 'accepts between 2
// and 3 arg(s), received 1'. This validator detects that case and tells
// the user what to do.
func validateVaultSetArgs(cmd *cobra.Command, args []string) error {
	if len(args) >= 2 && len(args) <= 3 {
		return nil
	}
	return fmt.Errorf(
			"vault set needs 2 or 3 positional arguments: <service> <username> [password] (received %d)\n"+
			"\n"+
			"Hint: -p/--profile is a global flag. Cobra consumes it wherever it\n"+
			"appears, so 'vault set etsi -p <profile>' silently becomes 1 positional\n"+
			"arg (etsi) and the flag value. Put -p BEFORE the positional\n"+
			"arguments, or after [password] as the last token.\n"+
			"\n"+
			"  vault set -p <profile> etsi <username>\n"+
			"  vault set etsi <username> -p <profile>\n",
			len(args))
}

var vaultSetCmd = &cobra.Command{
	Use:   "set <service> <username> [password]",
	Short: "Add or update credentials for a service",
	Long: `Add or update credentials for a service in the encrypted vault.

If [password] is omitted, the password is read interactively (use
ETSI_VAULT_PASSPHRASE for headless/agent use).

Examples:

  vault set -p <profile> etsi <username>                # password prompted
  vault set -p <profile> etsi <username> <password>     # password on the CLI
  vault set etsi <username> -p <profile>                # same, flag after positionals

Note: -p/--profile is a global flag (defined on the root command). Place it
BEFORE the positional arguments or as the last token, otherwise cobra will
consume it and leave too few positionals for this command.`,
	Args: validateVaultSetArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		service := args[0]
		username := args[1]
		password := ""
		if len(args) == 3 {
			password = args[2]
		}
		if password == "" {
			fmt.Fprint(os.Stderr, "Password: ")
			bytePw, err := term.ReadPassword(int(syscall.Stdin))
			if err != nil {
				return fmt.Errorf("reading password: %w", err)
			}
			password = string(bytePw)
			fmt.Fprintln(os.Stderr)
		}

		configDir, err := config.Dir(activeProfile)
		if err != nil {
			return err
		}
		v, err := vault.Open(configDir)
		if err != nil {
			return err
		}
		if err := v.Open(); err != nil {
			return fmt.Errorf("opening vault: %w", err)
		}
		if err := v.Set(service, username, password); err != nil {
			return err
		}
		fmt.Printf("✓ Credentials for %q saved\n", service)
		return nil
	},
}

var vaultGetCmd = &cobra.Command{
	Use:   "get <service>",
	Short: "Retrieve credentials for a service",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		service := args[0]
		showPassword, _ := cmd.Flags().GetBool("show-password")

		configDir, err := config.Dir(activeProfile)
		if err != nil {
			return err
		}
		v, err := vault.Open(configDir)
		if err != nil {
			return err
		}
		if err := v.Open(); err != nil {
			return fmt.Errorf("opening vault: %w", err)
		}
		entry, err := v.Get(service)
		if err != nil {
			return err
		}
		fmt.Printf("Service:  %s\n", service)
		fmt.Printf("Username: %s\n", entry.Username)
		if showPassword {
			fmt.Printf("Password: %s\n", entry.Password)
		} else {
			fmt.Println("Password: *** (use --show-password to display)")
		}
		return nil
	},
}

var vaultListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all services in the vault",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		configDir, err := config.Dir(activeProfile)
		if err != nil {
			return err
		}
		v, err := vault.Open(configDir)
		if err != nil {
			return err
		}
		if err := v.Open(); err != nil {
			return fmt.Errorf("opening vault: %w", err)
		}
		services, err := v.List()
		if err != nil {
			return err
		}
		if len(services) == 0 {
			fmt.Println("Vault is empty (no services stored)")
			return nil
		}
		fmt.Println("Services in vault:")
		for _, s := range services {
			fmt.Printf("  - %s\n", s)
		}
		return nil
	},
}

var vaultRmCmd = &cobra.Command{
	Use:   "rm <service>",
	Short: "Remove credentials for a service",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		service := args[0]

		configDir, err := config.Dir(activeProfile)
		if err != nil {
			return err
		}
		v, err := vault.Open(configDir)
		if err != nil {
			return err
		}
		if err := v.Open(); err != nil {
			return fmt.Errorf("opening vault: %w", err)
		}
		if err := v.Delete(service); err != nil {
			return err
		}
		fmt.Printf("✓ Removed credentials for %q\n", service)
		return nil
	},
}

var vaultPasswdCmd = &cobra.Command{
	Use:   "passwd",
	Short: "Change the vault master passphrase",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		configDir, err := config.Dir(activeProfile)
		if err != nil {
			return err
		}
		v, err := vault.Open(configDir)
		if err != nil {
			return err
		}
		if err := v.Open(); err != nil {
			return fmt.Errorf("opening vault: %w", err)
		}

		newPass, err := readPassphraseTwice()
		if err != nil {
			return err
		}
		if err := v.ChangePassphrase(newPass); err != nil {
			return fmt.Errorf("changing passphrase: %w", err)
		}
		fmt.Println("✓ Vault passphrase changed")
		return nil
	},
}

func init() {
	vaultInitCmd.Flags().BoolP("force", "f", false, "Overwrite existing vault")
	vaultGetCmd.Flags().BoolP("show-password", "s", false, "Display the password in cleartext")

	vaultCmd.AddCommand(vaultInitCmd)
	vaultCmd.AddCommand(vaultSetCmd)
	vaultCmd.AddCommand(vaultGetCmd)
	vaultCmd.AddCommand(vaultListCmd)
	vaultCmd.AddCommand(vaultRmCmd)
	vaultCmd.AddCommand(vaultPasswdCmd)
	RootCmd.AddCommand(vaultCmd)
}

// readPassphraseTwice prompts for a passphrase and confirmation.
func readPassphraseTwice() (string, error) {
	// Try env var first (headless mode).
	if p := os.Getenv("ETSI_VAULT_PASSPHRASE"); p != "" {
		return p, nil
	}

	fmt.Fprint(os.Stderr, "Master passphrase: ")
	p1, err := term.ReadPassword(int(syscall.Stdin))
	if err != nil {
		return "", fmt.Errorf("reading passphrase: %w", err)
	}
	fmt.Fprintln(os.Stderr)

	fmt.Fprint(os.Stderr, "Confirm passphrase: ")
	p2, err := term.ReadPassword(int(syscall.Stdin))
	if err != nil {
		return "", fmt.Errorf("reading confirmation: %w", err)
	}
	fmt.Fprintln(os.Stderr)

	if string(p1) != string(p2) {
		return "", errors.New("passphrases do not match")
	}
	if len(p1) == 0 {
		return "", errors.New("passphrase cannot be empty")
	}
	return string(p1), nil
}
