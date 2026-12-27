package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/woodleighschool/goodies/auth/v2/authn"
	"golang.org/x/term"

	"github.com/woodleighschool/woodquill/internal/account"
	"github.com/woodleighschool/woodquill/internal/config"
	"github.com/woodleighschool/woodquill/internal/postgres"
)

func userCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "user",
		Short: "Manage users",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(createUserCommand())
	return cmd
}

func createUserCommand() *cobra.Command {
	var subject, email, name, role string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a local user or admit an OIDC identity",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			if strings.TrimSpace(name) == "" || len(name) > 100 {
				return errors.New("supply a name up to 100 bytes")
			}
			issuer := cfg.OIDCIssuerURL
			var hash string
			if email != "" {
				issuer = account.LocalIssuer
				subject = strings.ToLower(strings.TrimSpace(email))
				if !strings.Contains(subject, "@") {
					return errors.New("enter a valid email")
				}
				hash, err = passwordHash(cmd)
				if err != nil {
					return err
				}
			} else if issuer == "" || strings.TrimSpace(subject) == "" {
				return errors.New("configure OIDC and supply the subject or use --email for local sign-in")
			}
			if role != "admin" && role != "member" {
				return errors.New("role must be admin or member")
			}
			ctx := cmd.Context()
			pool, err := postgres.Open(ctx, cfg.DatabaseURL)
			if err != nil {
				return err
			}
			defer pool.Close()
			id, err := account.Create(ctx, pool, issuer, subject, name, hash, role == "admin")
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "created user (id %d)\n", id)
			return err
		},
	}
	cmd.Flags().StringVar(&subject, "subject", "", "OIDC subject")
	cmd.Flags().StringVar(&name, "name", "", "Display name")
	cmd.Flags().StringVar(&role, "role", "member", "User role: admin or member")
	cmd.Flags().StringVar(&email, "email", "", "Local sign-in email (prompts for password)")
	cmd.MarkFlagsMutuallyExclusive("email", "subject")
	cmd.MarkFlagsOneRequired("email", "subject")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func passwordHash(cmd *cobra.Command) (string, error) {
	if _, err := fmt.Fprint(cmd.ErrOrStderr(), "Password: "); err != nil {
		return "", err
	}
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	defer clear(password)
	if _, err := fmt.Fprintln(cmd.ErrOrStderr()); err != nil {
		return "", err
	}
	if len(password) < 12 || len(password) > 256 {
		return "", errors.New("use a password of 12-256 bytes")
	}
	return authn.HashPassword(string(password))
}
