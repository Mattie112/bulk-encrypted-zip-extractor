package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"
)

var (
	errRejected   = errors.New("7zz could not extract the archive")
	errNoPassword = errors.New("no password worked, or the archive is damaged")
)

type protectedFiles []os.FileInfo

func (p *protectedFiles) add(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	*p = append(*p, info)
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Stat(path)
		if err != nil {
			return err
		}
		*p = append(*p, target)
	}
	return nil
}

func (p protectedFiles) contains(info os.FileInfo) bool {
	return slices.ContainsFunc(p, func(input os.FileInfo) bool {
		return os.SameFile(info, input)
	})
}

type extraction struct {
	password string
	volumes  int
}

type extractor struct {
	inputs    protectedFiles
	binPath   string
	dir       string // where the extracted files end up
	passwords []string
	timeout   time.Duration // per archive, for all passwords together
}

// extract tries every password and returns the one that worked.
func (e extractor) extract(ctx context.Context, archive string) (extraction, error) {
	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()

	for _, password := range e.passwords {
		var output volumeReport
		err := e.tryPassword(ctx, archive, password, &output)
		if err == nil {
			return extraction{password: password, volumes: output.count(archive)}, nil
		}
		if !errors.Is(err, errRejected) {
			return extraction{}, err
		}
	}
	return extraction{}, errNoPassword
}

// tryPassword extracts into a temporary directory first: 7zz truncates existing
// files before it knows whether the password is right.
func (e extractor) tryPassword(ctx context.Context, archive, password string, output *volumeReport) error {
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
	cmd.Stdout = output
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
	inputs := e.inputs
	if inputs == nil {
		if err := inputs.add(archive); err != nil {
			return err
		}
	}
	return moveContents(tmp, e.dir, inputs)
}

type move struct{ from, to string }

// moveContents moves everything in src to dst, merging directories and replacing
// existing files. All conflicts are found before the first file is moved.
func moveContents(src, dst string, inputs protectedFiles) error {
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

func planMoves(src, dst string, inputs protectedFiles) ([]move, error) {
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
		case inputs.contains(existing):
			return nil, fmt.Errorf("refusing to overwrite an input file: %s", m.to)
		default:
			moves = append(moves, m)
		}
	}
	return moves, nil
}
