package service

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	userv1 "github.com/JiffyCRM/user/api/user/v1"
	"github.com/JiffyCRM/user/internal/store"
)

func userToProto(user store.User) *userv1.User {
	return &userv1.User{
		InternalId: user.InternalID.String(),
		Name:       user.Name,
		AvatarUrl:  user.AvatarURL,
		CreatedAt:  timestamppb.New(user.CreatedAt),
		UpdatedAt:  timestamppb.New(user.UpdatedAt),
	}
}
