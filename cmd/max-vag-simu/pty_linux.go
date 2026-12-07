//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/laurentpoirierfr/max-vag/internal/transport"
)

// ouvrePTY crée une paire de pseudo-terminaux et renvoie le maître, l'esclave
// gardé ouvert (sans lui, le maître lit EIO quand le client se déconnecte) et
// le chemin de l'esclave.
func ouvrePTY() (maitre, esclave *os.File, chemin string, err error) {
	// Ouvert en non bloquant et sans passer par File.Fd(), qui repasserait le
	// descripteur en bloquant : Close peut alors interrompre une lecture en cours.
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, "", fmt.Errorf("ouverture de /dev/ptmx : %w", err)
	}
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		unix.Close(fd)
		return nil, nil, "", fmt.Errorf("déverrouillage du pty : %w", err)
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		unix.Close(fd)
		return nil, nil, "", fmt.Errorf("numéro du pty : %w", err)
	}
	maitre = os.NewFile(uintptr(fd), "/dev/ptmx")
	chemin = fmt.Sprintf("/dev/pts/%d", n)
	esclave, err = os.OpenFile(chemin, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		maitre.Close()
		return nil, nil, "", err
	}
	// Mode brut côté esclave : pas d'écho ni de traduction des fins de ligne.
	if t, err := unix.IoctlGetTermios(int(esclave.Fd()), unix.TCGETS); err == nil {
		t.Iflag &^= unix.ICRNL | unix.INLCR | unix.IGNCR | unix.IXON
		t.Oflag &^= unix.OPOST
		t.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
		_ = unix.IoctlSetTermios(int(esclave.Fd()), unix.TCSETS, t)
	}
	return maitre, esclave, chemin, nil
}

// sert répond aux commandes reçues sur le port virtuel jusqu'à l'annulation de ctx.
func sert(ctx context.Context, b transport.Transport, lien string, sortie io.Writer) error {
	maitre, esclave, chemin, err := ouvrePTY()
	if err != nil {
		return err
	}
	defer esclave.Close()
	if lien != "" {
		_ = os.Remove(lien)
		if err := os.Symlink(chemin, lien); err != nil {
			maitre.Close()
			return fmt.Errorf("lien %s : %w", lien, err)
		}
		defer os.Remove(lien)
	}
	fmt.Fprintf(sortie, "Boîtier ELM327 simulé sur %s", chemin)
	if lien != "" {
		fmt.Fprintf(sortie, " (lien %s)", lien)
	}
	fmt.Fprintln(sortie, ". Ctrl+C pour arrêter.")

	go func() {
		<-ctx.Done()
		maitre.Close() // débloque la lecture en cours
	}()
	var commande []byte
	tampon := make([]byte, 256)
	for {
		n, err := maitre.Read(tampon)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, os.ErrClosed) {
				return nil
			}
			return fmt.Errorf("lecture du pty : %w", err)
		}
		for _, c := range tampon[:n] {
			if c != '\r' {
				if c != '\n' {
					commande = append(commande, c)
				}
				continue
			}
			rep, err := b.Exchange(ctx, string(commande))
			commande = commande[:0]
			if err != nil {
				rep = "?\r\r"
			}
			if _, err := maitre.Write([]byte(rep + ">")); err != nil {
				return fmt.Errorf("écriture sur le pty : %w", err)
			}
		}
	}
}
