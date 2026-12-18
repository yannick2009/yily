// Package deployment detects how the running server is deployed so the web UI
// can highlight the matching upgrade procedure.
package deployment

import (
	"os"
	"strings"
)

// Kind identifies how the server process is deployed.
type Kind string

const (
	// Docker is a server running inside a Docker (or Podman) container.
	Docker Kind = "docker"
	// Binary is a standalone server binary started directly.
	Binary Kind = "binary"
)

// Environment carries the host facts inspected by Detect. Current fills it
// from the running process; tests can supply their own values.
type Environment struct {
	Executable string
	Getenv     func(string) string
	Stat       func(string) (os.FileInfo, error)
}

// Current detects how the running server is deployed.
func Current() Kind {
	exe, _ := os.Executable()
	return Detect(Environment{
		Executable: exe,
		Getenv:     os.Getenv,
		Stat:       os.Stat,
	})
}

// Detect classifies the deployment from the supplied environment.
func Detect(env Environment) Kind {
	if isDocker(env) {
		return Docker
	}
	return Binary
}

// isDocker reports whether the process runs inside a Docker or Podman
// container.
func isDocker(env Environment) bool {
	if fileExists(env, "/.dockerenv") || fileExists(env, "/run/.containerenv") {
		return true
	}
	if env.Getenv != nil {
		switch strings.ToLower(env.Getenv("container")) {
		case "docker", "podman", "containerd", "oci":
			return true
		}
	}
	return false
}

// fileExists reports whether path exists using the environment's Stat hook.
func fileExists(env Environment, path string) bool {
	if env.Stat == nil {
		return false
	}
	_, err := env.Stat(path)
	return err == nil
}
