package graphql

import "errors"

// ReadResolver invokes the server's documented public REST read operations.
type ReadResolver struct {
	ReadAPI func(string) (any, error)
}

func (r ReadResolver) APIRead(path string) (any, error) {
	if r.ReadAPI == nil {
		return nil, errors.New("GraphQL REST read resolver is unavailable")
	}
	return r.ReadAPI(path)
}
