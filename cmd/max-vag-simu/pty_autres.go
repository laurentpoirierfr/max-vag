//go:build !linux

package main

import (
	"context"
	"errors"
	"io"

	"github.com/laurentpoirierfr/max-vag/internal/transport"
)

func sert(context.Context, transport.Transport, string, io.Writer) error {
	return errors.New("port série virtuel disponible seulement sous Linux ; utiliser max-vag sans -port")
}
