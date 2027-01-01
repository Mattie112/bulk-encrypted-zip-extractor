package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

const usage = "Usage: bulk-encrypted-zip-extractor <dir_with_archives> <path_to_7zz> <path_to_passwords.txt> [true|false: delete archives after extracting]"

const (
	exitOK     = 0
	exitFailed = 1
	exitUsage  = 2
)

// version is set by GoReleaser
var version = "dev"

type config struct {
	dir          string
	binPath      string
	passwordPath string
	del          bool
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println(version)
		return exitOK
	}
	cfg, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		fmt.Fprintln(os.Stderr, usage)
		return exitUsage
	}

	// Stop cleanly on Ctrl-C, so no temporary directories are left behind
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	failed, err := extractAll(ctx, cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return exitFailed
	}
	if failed > 0 {
		fmt.Printf("Done, %d archive(s) failed\n", failed)
		return exitFailed
	}
	fmt.Println("Done")
	return exitOK
}

func parseArgs(args []string) (config, error) {
	if len(args) < 3 {
		return config{}, fmt.Errorf("expected at least 3 arguments, got %d", len(args))
	}
	cfg := config{dir: args[0], binPath: args[1], passwordPath: args[2]}
	cfg.del = len(args) > 3 && args[3] == "true"
	return cfg, nil
}

// extractAll returns how many archives failed. An error means it could not do its
// work at all, or was interrupted.
func extractAll(ctx context.Context, cfg config) (int, error) {
	if cfg.del {
		fmt.Println("Deletion has been activated!")
	}
	entries, err := os.ReadDir(cfg.dir)
	if err != nil {
		return 0, err
	}
	binPath, err := findBinary(cfg.binPath, cfg.dir)
	if err != nil {
		return 0, err
	}
	passwords, err := readPasswords(cfg.passwordPath)
	if err != nil {
		return 0, err
	}

	inputs := protectedFiles{}
	for _, path := range []string{binPath, cfg.passwordPath} {
		if err := inputs.add(path); err != nil {
			return 0, err
		}
	}
	var names []string
	for _, entry := range entries {
		if set, _ := classify(entry.Name()); !entry.IsDir() && set != "" {
			if err := inputs.add(filepath.Join(cfg.dir, entry.Name())); err != nil {
				return 0, err
			}
			names = append(names, entry.Name())
		}
	}

	e := extractor{
		binPath: binPath, dir: cfg.dir, passwords: passwords,
		timeout: 300 * time.Second, inputs: inputs,
	}
	failed := 0
	for _, a := range findArchives(names) {
		file := filepath.Join(cfg.dir, a.name)
		fmt.Println("Starting the extraction of: " + file)
		result, err := e.extract(ctx, file)
		if ctx.Err() != nil {
			return failed, errors.New("interrupted")
		}
		if err != nil {
			fmt.Printf("Extract failed of file %s: %v\n", file, err)
			failed++
			continue
		}
		fmt.Printf("Extract complete of %s with password `%s`\n", file, result.password)
		if cfg.del {
			if a.canDelete(result.volumes) {
				deleteArchive(cfg.dir, a)
			} else {
				fmt.Printf("Keeping %s: ambiguous or unconfirmed volume set\n", file)
			}
		}
		fmt.Printf("Extract succeeded of file %s\n", file)
	}
	return failed, nil
}

func deleteArchive(dir string, a archive) {
	for _, name := range append([]string{a.name}, a.otherVolumes...) {
		file := filepath.Join(dir, name)
		if err := os.Remove(file); err != nil {
			fmt.Printf("Could not delete %s, will continue: %v\n", file, err)
		}
	}
}

// readPasswords returns the newest (last) password first, and no password at the end.
func readPasswords(filePath string) ([]string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	passwords := []string{""}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fmt.Printf("Found password: '%s'\n", scanner.Text())
		passwords = append(passwords, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading %s: %w", filePath, err)
	}
	slices.Reverse(passwords)
	return passwords, nil
}

// findBinary returns the given 7zz if it exists, and otherwise looks in PATH and dir.
func findBinary(binPath, dir string) (string, error) {
	if isFile(binPath) {
		// Absolute, because a bare name would only be looked up in PATH
		return filepath.Abs(binPath)
	}
	if found, err := exec.LookPath("7zz"); err == nil {
		return found, nil
	}
	if inDir := filepath.Join(dir, "7zz"); isFile(inDir) {
		return filepath.Abs(inDir)
	}
	return "", fmt.Errorf("could not find the 7zz binary at %q, in PATH or in %s", binPath, dir)
}

func isFile(name string) bool {
	info, err := os.Stat(name)
	return err == nil && !info.IsDir()
}
