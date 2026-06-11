package almanac

import (
	"errors"

	cwbv1 "github.com/CarriedWorldUniverse/cwb-proto/gen/go/cwb/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// toStatus maps almanac error sentinels to gRPC status codes.
//
//	ErrNotFound    → codes.NotFound
//	ErrInvalidPath → codes.InvalidArgument
//	ErrNoSeed      → codes.FailedPrecondition
//	everything else → codes.Internal
func toStatus(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, ErrInvalidPath):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, ErrNoSeed):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

// toProtoConfigItem converts an internal ConfigItem to the wire type.
func toProtoConfigItem(it *ConfigItem) *cwbv1.ConfigItem {
	if it == nil {
		return nil
	}
	return &cwbv1.ConfigItem{
		Path:        it.Path,
		Value:       it.Value,
		IsSecret:    it.IsSecret,
		Version:     it.Version,
		SourceLayer: it.SourceLayer,
		CreatedAt:   it.CreatedAt,
		UpdatedAt:   it.UpdatedAt,
	}
}

// toProtoConfigItems converts a slice of ConfigItem.
func toProtoConfigItems(items []ConfigItem) []*cwbv1.ConfigItem {
	out := make([]*cwbv1.ConfigItem, len(items))
	for i := range items {
		out[i] = toProtoConfigItem(&items[i])
	}
	return out
}

// toProtoSecretMeta converts an internal SecretMeta to the wire type.
func toProtoSecretMeta(m *SecretMeta) *cwbv1.SecretMeta {
	if m == nil {
		return nil
	}
	return &cwbv1.SecretMeta{
		Path:      m.Path,
		Version:   m.Version,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
		Writer:    m.Writer,
	}
}

// toProtoSecretMetas converts a slice of SecretMeta.
func toProtoSecretMetas(metas []SecretMeta) []*cwbv1.SecretMeta {
	out := make([]*cwbv1.SecretMeta, len(metas))
	for i := range metas {
		out[i] = toProtoSecretMeta(&metas[i])
	}
	return out
}
