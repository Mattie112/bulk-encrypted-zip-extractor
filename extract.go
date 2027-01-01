package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

var (
	errRejected   = errors.New("7zz could not extract the archive")
	errNoPassword = errors.New("no password worked, or the archive is damaged")
)

// Deleted archives can have their inode reused by later output files.
func isInput(path string, existing os.FileInfo, inputs []string) bool {
	for _, input := range inputs {
		info, err := os.Stat(input)
		if err == nil && (input == path || os.SameFile(info, existing)) {
			return true
		}
	}
	return false
}

type extractor struct {
	inputs    []string
	binPath   string
	dir       string // where the extracted files end up
	passwords []string
	timeout   time.Duration // per archive, for all passwords together
}

// extract tries every password and returns the one that worked.
func (e extractor) extract(ctx context.Context, archive string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()

	for _, password := range e.passwords {
		err := e.tryPassword(ctx, archive, password)
		if err == nil {
			return password, nil
		}
		if !errors.Is(err, errRejected) {
			return "", err
		}
	}
	return "", errNoPassword
}

// tryPassword extracts into a temporary directory first: 7zz truncates existing
// files before it knows whether the password is right.
func (e extractor) tryPassword(ctx context.Context, archive, password string) error {
	// Inside the target directory, so moving the files is a rename on one filesystem
	tmp, err := os.MkdirTemp(e.dir, ".extracting-")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.RemoveAll(tmp); err != nil {
			fmt.Printf("Could not remove temporary directory %s: %v\n", tmp, err)
		}
	}()

	cmd := exec.CommandContext(ctx, e.binPath, "x", "-p"+password, "-o"+tmp, "-y", archive)
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("gave up after %s: %w", e.timeout, ctx.Err())
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return errRejected
		}
		return fmt.Errorf("could not run %s: %w", e.binPath, err)
	}
	return moveContents(tmp, e.dir, e.inputs)
}

type move struct{ from, to string }

// moveContents moves everything in src to dst, merging directories and replacing
// existing files. All conflicts are found before the first file is moved.
func moveContents(src, dst string, inputs []string) error {
	moves, err := planMoves(src, dst, inputs)
	if err != nil {
		return err
	}
	for _, m := range moves {
		if err := os.Rename(m.from, m.to); err != nil {
			return err
		}
	}
	return nil
}

func planMoves(src, dst string, inputs []string) ([]move, error) {
	entries, err := os.ReadDir(src)
	if err != nil {
		return nil, err
	}
	var moves []move
	for _, entry := range entries {
		m := move{filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())}

		// Lstat: never follow a symlink out of the target directory
		existing, err := os.Lstat(m.to)
		switch {
		case errors.Is(err, os.ErrNotExist):
			moves = append(moves, m)
		case err != nil:
			return nil, err
		case entry.IsDir() && existing.IsDir():
			nested, err := planMoves(m.from, m.to, inputs)
			if err != nil {
				return nil, err
			}
			moves = append(moves, nested...)
		case entry.IsDir() || existing.IsDir():
			return nil, fmt.Errorf("%s is in the way: one is a directory and the other is not", m.to)
		case isInput(m.to, existing, inputs):
			return nil, fmt.Errorf("refusing to overwrite an input file: %s", m.to)
		default:
			moves = append(moves, m)
		}
	}
	return moves, nil
}
