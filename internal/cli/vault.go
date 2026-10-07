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

The vault stores exactly one ETSI credential pair (username + password),
encrypted with AES-256-GCM under a key derived from your master passphrase
via Argon2id.

TWO DIFFERENT SECRETS are involved — do not confuse them:

  1. Vault master passphrase — you choose it at 'vault init' (prompted twice).
     It protects the vault file and is required by every vault operation.
     Set ETSI_PORTAL_TOOL_VAULT_PASSPHRASE to skip the prompt (headless / agent use).
  2. ETSI account password — your portal.etsi.org password. This is the value
     stored INSIDE the vault (by 'vault set'), not the key to it.

Prompts you will see:

  "Vault master passphrase (new): "   secret 1, when setting it (vault init / passwd)
  "Vault master passphrase: "         secret 1, when unlocking an existing vault
  "ETSI account password: "           secret 2 (your portal.etsi.org password)`,
}

var vaultInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Create a new encrypted vault",
	Long: `Create a new encrypted vault at ~/.config/etsi-portal-tool/<profile>/vault.enc.

You'll be prompted for a master passphrase twice ("Vault master passphrase
(new): " then "Repeat vault master passphrase: "). Remember it: it protects
the vault file and is required by every later vault/--vault operation. It is
NOT your ETSI account password — that is stored inside the vault afterwards
with 'vault set'.

Set ETSI_PORTAL_TOOL_VAULT_PASSPHRASE to supply the master passphrase non-interactively
(headless / agent / CI use).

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

Two secrets are involved (run 'vault --help' for the full explanation):

  "ETSI account password: "     -> your ETSI ACCOUNT password (the value that is
                                  stored in the vault). Pass it as the second
                                  positional argument to skip this prompt.
  "Vault master passphrase: "   -> the passphrase you chose at 'vault init'
                                  (the key to the vault). Set
                                  ETSI_PORTAL_TOOL_VAULT_PASSPHRASE to skip this prompt.

Each is asked once; the vault is re-encrypted with the passphrase you
unlocked it with.

Examples:

  etsi-portal-tool -p <profile> vault set <username>            # both prompted
  etsi-portal-tool -p <profile> vault set <username> <password> # ETSI password on the CLI
  ETSI_PORTAL_TOOL_VAULT_PASSPHRASE=... etsi-portal-tool -p <profile> vault set <username>
`,
	Args: validateVaultSetArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		username := args[0]
		password := ""
		if len(args) == 2 {
			password = args[1]
		}
		if password == "" {
			fmt.Fprint(os.Stderr, "ETSI account password: ")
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

The vault master passphrase is prompted ("Vault master passphrase: "), or
taken from ETSI_PORTAL_TOOL_VAULT_PASSPHRASE when set.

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
	if p := os.Getenv("ETSI_PORTAL_TOOL_VAULT_PASSPHRASE"); p != "" {
		return p, nil
	}

	fmt.Fprint(os.Stderr, "Vault master passphrase (new): ")
	p1, err := term.ReadPassword(int(syscall.Stdin))
	if err != nil {
		return "", fmt.Errorf("reading passphrase: %w", err)
	}
	fmt.Fprintln(os.Stderr)

	fmt.Fprint(os.Stderr, "Repeat vault master passphrase: ")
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
