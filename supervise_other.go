//go:build !linux && !darwin

package main

import "os/exec"

func supervise(_ *exec.Cmd) {}
