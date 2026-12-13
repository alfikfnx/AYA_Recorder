//go:build !windows

package main

import "os"

func publishTrim(src, dst string) error { return os.Link(src, dst) }
