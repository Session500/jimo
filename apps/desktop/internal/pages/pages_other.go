//go:build !darwin

package pages

func open([]byte, string) (*Document, error) {
	return nil, ErrUnsupported
}
