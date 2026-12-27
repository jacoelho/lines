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

func (f format) MarshalText() ([]byte, error) {
	switch f {
	case formatSVG:
		return []byte("svg"), nil
	case formatPNG:
		return []byte("png"), nil
	}
	return nil, fmt.Errorf("unknown image format %d", int(f))
}

func (f *format) UnmarshalText(text []byte) error {
	switch strings.ToLower(string(text)) {
	case "svg":
		*f = formatSVG
	case "png":
		*f = formatPNG
	default:
		return fmt.Errorf("unknown image format %q, want svg or png", text)
	}
	return nil
}
