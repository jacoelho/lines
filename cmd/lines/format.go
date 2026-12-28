package main

import (
	"fmt"
	"strings"
)

type format int

const (
	formatSVG format = iota + 1
	formatPNG
)

func (f *format) set(text string) error {
	switch strings.ToLower(text) {
	case "svg":
		*f = formatSVG
	case "png":
		*f = formatPNG
	default:
		return fmt.Errorf("unknown image format %q, want svg or png", text)
	}
	return nil
}
