package main

import (
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/metadata"

	"github.com/JiffyCRM/user/internal/auth"
)

func TestOutgoingContextIncludesUserID(t *testing.T) {
	previous := userID
	t.Cleanup(func() { userID = previous })

	want := uuid.MustParse("6ba7b810-9dad-11d1-80b4-00c04fd430c8")
	userID = want.String()

	md, ok := metadata.FromOutgoingContext(outgoingContext())
	if !ok {
		t.Fatal("outgoing context has no metadata")
	}
	values := md.Get(auth.MetadataKey)
	if len(values) != 1 || values[0] != want.String() {
		t.Errorf("metadata %s = %v, want [%s]", auth.MetadataKey, values, want)
	}
}
