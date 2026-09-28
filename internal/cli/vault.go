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

The vault stores exactly one ETSI credential pair (username + password).
Credentials are encrypted with AES-256-GCM, key derived via Argon2id from
your master passphrase. Use ETSI_VAULT_PASSPHRASE env var for headless/agent
use, or omit it for interactive terminal prompt.`,
}

var vaultInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Create a new encrypted vault",
	Long: `Create a new encrypted vault at ~/.config/etsi-portal-tool/<profile>/vault.enc.

You'll be prompted for a master passphrase (or use ETSI_VAULT_PASSPHRASE).
WARNING: This will overwrite any existing vault!

If an old version 1 vault is detected, re-run with --force to recreate it.`,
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

var vaultSetCmd = &cobra.Command{
	Use:   "set <username> [password]",
	Short: "Store the ETSI credential pair in the vault",
	Long: `Store the ETSI credential pair in the encrypted vault.

If [password] is omitted, the password is read interactively (use
ETSI_VAULT_PASSPHRASE for headless/agent use).

Examples:

  etsi-portal-tool -p <profile> vault set <username>            # password prompted
  etsi-portal-tool -p <profile> vault set <username> <password> # password on the CLI`,
	Args: validateVaultSetArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		username := args[0]
		password := ""
		if len(args) == 2 {
			password = args[1]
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
		if err := v.Set(username, password); err != nil {
			return err
		}
		fmt.Println("✓ Credential saved")
		return nil
	},
}

var vaultGetCmd = &cobra.Command{
	Use:   "get",
	Short: "Retrieve the stored ETSI credential",
	Long: `Retrieve the stored ETSI credential.

By default the password is masked. Pass --show-password to display it in
cleartext (useful for debugging; avoid in shared terminals).`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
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
		entry, err := v.Get()
		if err != nil {
			if errors.Is(err, vault.ErrNotSet) {
				return fmt.Errorf("no credential stored in vault (run `vault set <username>`)")
			}
			return err
		}
		fmt.Printf("Username: %s\n", entry.Username)
		if showPassword {
			fmt.Printf("Password: %s\n", entry.Password)
		} else {
			fmt.Println("Password: *** (use --show-password to display)")
		}
		return nil
	},
}

var vaultRmCmd = &cobra.Command{
	Use:   "rm",
	Short: "Remove the stored credential",
	Long: `Remove the stored credential from the vault.

The vault file is rewritten without the credential; the master passphrase
is unchanged.`,
	Args: cobra.NoArgs,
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
		if err := v.Clear(); err != nil {
			return err
		}
		fmt.Println("✓ Credential removed")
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
	vaultCmd.AddCommand(vaultRmCmd)
	vaultCmd.AddCommand(vaultPasswdCmd)
	RootCmd.AddCommand(vaultCmd)
}

// validateVaultSetArgs is a custom cobra.Args validator for `vault set
// <username> [password]`. The vault stores a single credential pair
// (no per-service entries), so the command accepts 1-2 positionals. The
// custom validator produces an actionable error when the user gets the
// flag/positional ordering wrong (cobra silently consumes -p wherever it
// appears).
func validateVaultSetArgs(cmd *cobra.Command, args []string) error {
	if len(args) >= 1 && len(args) <= 2 {
		return nil
	}
	return fmt.Errorf(
			"vault set needs 1 or 2 positional arguments: <username> [password] (received %d)\n"+
			"\n"+
			"Hint: -p/--profile is a global flag. Cobra consumes it wherever it\n"+
			"appears, so put -p BEFORE the positional arguments or as the last\n"+
			"token — otherwise cobra will consume it as the flag value and leave\n"+
			"too few positionals for this command.\n"+
			"\n"+
			"  vault set -p <profile> <username>\n"+
			"  vault set -p <profile> <username> <password>\n",
			len(args))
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
