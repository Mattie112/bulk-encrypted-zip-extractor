package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var path = ""
var BinPath = ""
var passwordList = []string{""}
var del = false

func main() {
	argsWithoutProg := os.Args[1:]
	if len(argsWithoutProg) < 3 {
		fmt.Println("Use <dir_of_files> <path_to_7zz> <path_to_passwords.txt> <optional: delete>")
	}
	path = argsWithoutProg[0]
	BinPath = argsWithoutProg[1]
	passwordPath := argsWithoutProg[2]
	delStr := argsWithoutProg[3]

	if delStr == "true" {
		fmt.Println("Deletion has been activated!")
		del = true
	}
	checkBinary()
	readPasswordsFromFile(passwordPath)

	// Stop cleanly on Ctrl-C, so no temporary directories are left behind
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	e := extractor{binPath: BinPath, dir: path, passwords: passwordList, timeout: 300 * time.Second}
	files, _ := os.ReadDir(path)
	for _, file := range files {
		for _, ext := range getSupportedExtensions() {
			if ctx.Err() == nil && strings.Contains(file.Name(), ext) {
				extractFile(ctx, e, filepath.Join(path, file.Name()))
			}
		}
	}
	fmt.Println("Done")
}

func readPasswordsFromFile(filePath string) {
	readFile, err := os.Open(filePath)

	if err != nil {
		fmt.Println(err)
	}
	fileScanner := bufio.NewScanner(readFile)

	fileScanner.Split(bufio.ScanLines)

	for fileScanner.Scan() {
		password := fileScanner.Text()
		fmt.Printf("Found password: '%s'\n", password)
		passwordList = append(passwordList, password)
	}

	// Reverse so we can start with the latest password first
	for i, j := 0, len(passwordList)-1; i < j; i, j = i+1, j-1 {
		passwordList[i], passwordList[j] = passwordList[j], passwordList[i]
	}

	_ = readFile.Close()
}

func extractFile(ctx context.Context, e extractor, filePath string) {
	fmt.Println("Starting the extraction of: " + filePath)

	password, err := e.extract(ctx, filePath)
	if err != nil {
		fmt.Printf("Extract failed of file %s: %v\n", filePath, err)
		return
	}
	fmt.Printf("Extract complete of %s with password `%s`\n", filePath, password)

	if del {
		fmt.Println("Extract OK, removing file")
		if err := os.Remove(filePath); err != nil {
			fmt.Printf("Could not delete %s, will continue\n", filePath)
		}
	}
	fmt.Printf("Extract succeeded of file %s\n", filePath)
}

func checkBinary() {
	if BinPath != "" {
		// Check if we already have a full path to the executeable
		if _, err := os.Stat(BinPath); err == nil {
			return
		}
	}

	binPath, err := exec.LookPath("7zz")
	if err == nil {
		BinPath = binPath
		return
	}
	if _, err := os.Stat(filepath.Join(path, "7zz")); err == nil {
		BinPath = filepath.Join(path, "7zz")
		return
	}
	panic("Could not find 7zz binary")
}

func getSupportedExtensions() []string {
	return []string{".zip", ".rar", ".7z"}
}
