package cli
import (
	"fmt"
	"strings"
	"github.com/apoorvslst/go-ngrok/internal/config"
	"github.com/spf13/cobra" // used for command type of lib
)

var configCmd = &cobra.Command{
	Use: "config",
	Short: "Manage persistent tunnel client configuration (~/.tunnel.yaml)",
}

var addAuthTokenCmd = &cobra.Command{
	Use:   "add-authtoken [token]",
	Short: "Save authentication token to ~/.tunnel.yaml",
	Args:  cobra.ExactArgs(1),
	RunE : func(cmd *cobra.Command,args[]string) error{
		newToken := strings.TrimSpace(args[0])
		if newToken == ""{
			return fmt.Errorf("token cannot be empty")
		}
		path,err := config.DefaultConfigPath()
		if err!=nil{
			return err
		}
		// Load existing config first so other fields (like server) are preserved
		cfg,err := config.LoadUserConfig(path)
		if err!=nil{
			return fmt.Errorf("failed to read existing config:%w",err)
		}
		cfg.AuthToken = newToken
		if err := config.SaveUserConfig(path, cfg); err != nil {
			return fmt.Errorf("failed to save config: %w", err)
		}
		//cmd.OutOrStdout(): fmt.Print ki jagah cmd.OutOrStdout() use karne se unit tests output ko bytes.Buffer mein cleanly capture kar paate hain.
	fmt.Fprintf(cmd.OutOrStdout(), "Authtoken saved to %s (permissions 0600)\n", path)
		return nil
	},
}

var showConfigCmd = &cobra.Command{
	Use:   "show",
	Short: "Display saved configuration with masked secrets",
	RunE: func(cmd *cobra.Command, args []string) error {
		path, err := config.DefaultConfigPath()
		if err != nil {
			return err
		}

		cfg, err := config.LoadUserConfig(path)
		if err != nil {
			return err
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Config file: %s\n", path)
		fmt.Fprintf(cmd.OutOrStdout(), "Authtoken:   %s\n", maskSecret(cfg.AuthToken))
		fmt.Fprintf(cmd.OutOrStdout(), "Server:      %s\n", cfg.Server)
		return nil
	},
}
// maskSecret hides the middle of a token so screen-sharing never leaks credentials.
func maskSecret(s string) string {
	if s == "" {
		return "(not set)"
	}
	if len(s) <= 8 {
		return "****"
	}
	return s[:4] + "****" + s[len(s)-4:]
}
func init() {
	configCmd.AddCommand(addAuthTokenCmd)
	configCmd.AddCommand(showConfigCmd)
	rootCmd.AddCommand(configCmd)
}