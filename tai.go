// Copyright (C) by Ubaldo Porcheddu <ubaldo@eja.it>

package tai

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
)

const Name = "TAI"
const Version = "0.12.26"

type Config struct {
	APIURL     string
	APIKey     string
	Model      string
	DefaultDir string
}

func Run(cfg Config) error {
	defaultDir, err := resolveDefaultDir(cfg.DefaultDir)
	if err != nil {
		return fmt.Errorf("invalid directory: %w", err)
	}

	screen, err := tcell.NewScreen()
	if err != nil {
		return fmt.Errorf("failed to create screen: %w", err)
	}
	if err := screen.Init(); err != nil {
		return fmt.Errorf("failed to initialise screen: %w", err)
	}
	defer screen.Fini()

	a := newApp(screen, cfg.APIURL, cfg.APIKey, strings.TrimSpace(cfg.Model), defaultDir)
	a.run()
	return nil
}
