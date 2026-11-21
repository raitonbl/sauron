package extension

import "context"

type GrpcBasedFactory struct{}

func (*GrpcBasedFactory) New(Configuration) (Extension, error) {
	return nil, nil
}

func (*GrpcBasedFactory) Capabilities(ctx context.Context) ([]Expression, error) {
	return nil, nil
}
