package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

const maxFileBytes = 8 * 1024
const maxDirectoryEntries = 100

func executeTool(root *os.Root, name string, args json.RawMessage) (string, error) {
	var input struct {
		Path string  `json:"path"`
		Old  string  `json:"old"`
		New  *string `json:"new"`
	}
	if err := json.Unmarshal(args, &input); err != nil {
		return "", fmt.Errorf("invalid tool arguments: %w", err)
	}
	if name == "list_files" && input.Path == "" {
		input.Path = "."
	}
	path, err := filepath.Localize(input.Path)
	if err != nil {
		return "", errors.New("use a workspace-relative path with slash separators")
	}
	switch name {
	case "list_files":
		return listFiles(root, path)
	case "read_file":
		content, _, err := readText(root, path)
		return content, err
	case "edit_file":
		if input.Old == "" || input.New == nil {
			return "", errors.New("edit_file requires a nonempty old fragment and a new string")
		}
		return editFile(root, path, input.Old, *input.New)
	default:
		return "", fmt.Errorf("unknown tool %q", name)
	}
}

func listFiles(root *os.Root, path string) (string, error) {
	info, err := root.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("list_files requires a directory")
	}
	dir, err := root.Open(path)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	entries, err := dir.ReadDir(maxDirectoryEntries + 1)
	if err != nil && err != io.EOF {
		return "", err
	}
	if len(entries) > maxDirectoryEntries {
		return "", errors.New("directory exceeds 100 entries; use a smaller practice folder")
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		switch {
		case entry.IsDir():
			names = append(names, entry.Name()+"/")
		case entry.Type().IsRegular():
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	result, err := json.Marshal(names)
	return string(result), err
}

func readText(root *os.Root, path string) (string, os.FileMode, error) {
	info, err := root.Lstat(path)
	if err != nil {
		return "", 0, err
	}
	if !info.Mode().IsRegular() {
		return "", 0, errors.New("expected a regular file")
	}
	file, err := root.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil {
		return "", 0, err
	}
	if len(content) > maxFileBytes || !utf8.Valid(content) || strings.ContainsRune(string(content), 0) {
		return "", 0, errors.New("expected a UTF-8 text file of at most 8 KiB")
	}
	return string(content), info.Mode().Perm(), nil
}

func editFile(root *os.Root, path, old, replacement string) (string, error) {
	content, mode, err := readText(root, path)
	if err != nil {
		return "", err
	}
	position := strings.Index(content, old)
	if position < 0 || strings.Contains(content[position+1:], old) {
		return "", errors.New("old fragment needs to occur exactly once")
	}
	updated := content[:position] + replacement + content[position+len(old):]
	if len(updated) > maxFileBytes || strings.ContainsRune(updated, 0) {
		return "", errors.New("edited file must be text of at most 8 KiB")
	}
	if updated == content {
		return "File already contains the requested text.", nil
	}
	// Write beside the target so a failed write cannot truncate the original.
	tempPath := filepath.Join(filepath.Dir(path), ".harness-"+rand.Text())
	temp, err := root.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return "", err
	}
	defer root.Remove(tempPath)
	_, writeErr := io.WriteString(temp, updated)
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		return "", err
	}
	if err := root.Rename(tempPath, path); err != nil {
		return "", err
	}
	return "Replaced one fragment in " + filepath.ToSlash(path), nil
}
