//go:build !darwin

package main

import "jimo/apps/desktop/locales"

func pdfPage([]byte, int) ([]byte, int, error) {
	return nil, 0, issue(locales.Messages.PreviewFailed)
}
