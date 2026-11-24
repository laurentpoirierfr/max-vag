// Command max-vag : Diagnostic OBD en terminal pour VW Transporter T5 1.9 TDI, boîtier OBD simulé
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/laurentpoirierfr/max-vag/internal/salut"
)

// version est fixée à la compilation : go build -ldflags "-X main.version=1.0.0".
var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "max-vag :", err)
		os.Exit(1)
	}
}

// run contient tout le programme : main ne fait que l'appeler, et les tests
// l'appellent avec leurs propres arguments et leur propre sortie.
func run(args []string, sortie io.Writer) error {
	fs := flag.NewFlagSet("max-vag", flag.ContinueOnError)
	fs.SetOutput(sortie)
	nom := fs.String("nom", "monde", "qui saluer")
	afficheVersion := fs.Bool("version", false, "affiche la version")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *afficheVersion {
		_, err := fmt.Fprintln(sortie, "max-vag", version)
		return err
	}
	message, err := salut.Message(*nom)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(sortie, message)
	return err
}
