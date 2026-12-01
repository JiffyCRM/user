package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	userv1 "github.com/JiffyCRM/user/api/user/v1"
	"github.com/JiffyCRM/user/internal/auth"
)

var (
	grpcAddr string
	userID   string
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "user-cli",
		Short: "CLI client for JiffyCRM User Service",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if userID == "" {
				return fmt.Errorf("--user-id is required (or set USER_ID env)")
			}
			if _, err := uuid.Parse(userID); err != nil {
				return fmt.Errorf("invalid user-id: %w", err)
			}
			return nil
		},
	}

	rootCmd.PersistentFlags().StringVar(&grpcAddr, "addr", "localhost:50053", "gRPC server address")
	rootCmd.PersistentFlags().StringVar(&userID, "user-id", os.Getenv("USER_ID"), "Caller internal_id (UUID)")

	rootCmd.AddCommand(upsertCmd())
	rootCmd.AddCommand(getCmd())
	rootCmd.AddCommand(deleteCmd())

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func grpcConn() (*grpc.ClientConn, error) {
	return grpc.NewClient(grpcAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
}

func grpcClient() (userv1.UserServiceClient, func(), error) {
	conn, err := grpcConn()
	if err != nil {
		return nil, nil, err
	}
	client := userv1.NewUserServiceClient(conn)
	return client, func() { _ = conn.Close() }, nil
}

// outgoingContext attaches the caller identity required by every RPC.
func outgoingContext() context.Context {
	return metadata.AppendToOutgoingContext(context.Background(), auth.MetadataKey, userID)
}

func upsertCmd() *cobra.Command {
	var name, avatarURL string
	cmd := &cobra.Command{
		Use:   "upsert",
		Short: "Create or update your user profile",
		RunE: func(cmd *cobra.Command, args []string) error {
			if name == "" {
				return fmt.Errorf("--name is required")
			}

			client, closeConn, err := grpcClient()
			if err != nil {
				return err
			}
			defer closeConn()

			resp, err := client.UpsertUser(outgoingContext(), &userv1.UpsertUserRequest{
				InternalId: userID,
				Name:       name,
				AvatarUrl:  avatarURL,
			})
			if err != nil {
				return fmt.Errorf("upsert: %w", err)
			}
			printUser(resp)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Profile name (required)")
	cmd.Flags().StringVar(&avatarURL, "avatar-url", "", "Optional avatar URL")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func getCmd() *cobra.Command {
	var targetID string
	cmd := &cobra.Command{
		Use:   "get",
		Short: "Get a user profile by internal_id",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, closeConn, err := grpcClient()
			if err != nil {
				return err
			}
			defer closeConn()

			id := targetID
			if id == "" {
				id = userID
			}
			if _, err := uuid.Parse(id); err != nil {
				return fmt.Errorf("invalid target id: %w", err)
			}

			resp, err := client.GetUser(outgoingContext(), &userv1.GetUserRequest{
				InternalId: id,
			})
			if err != nil {
				return fmt.Errorf("get: %w", err)
			}
			printUser(resp)
			return nil
		},
	}
	cmd.Flags().StringVar(&targetID, "id", "", "Target user internal_id (default: --user-id)")
	return cmd
}

func deleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete",
		Short: "Soft-delete your own user profile",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, closeConn, err := grpcClient()
			if err != nil {
				return err
			}
			defer closeConn()

			if _, err := client.DeleteUser(outgoingContext(), &userv1.DeleteUserRequest{
				InternalId: userID,
			}); err != nil {
				return fmt.Errorf("delete: %w", err)
			}
			fmt.Println("profile deleted")
			return nil
		},
	}
}

func printUser(u *userv1.User) {
	fmt.Printf("internal_id: %s\n", u.InternalId)
	fmt.Printf("name: %s\n", u.Name)
	if u.AvatarUrl != "" {
		fmt.Printf("avatar_url: %s\n", u.AvatarUrl)
	}
	if u.CreatedAt != nil {
		fmt.Printf("created_at: %s\n", u.CreatedAt.AsTime().Format(time.RFC3339))
	}
	if u.UpdatedAt != nil {
		fmt.Printf("updated_at: %s\n", u.UpdatedAt.AsTime().Format(time.RFC3339))
	}
}
