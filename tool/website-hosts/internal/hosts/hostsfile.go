package hosts

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Markers delimiting the managed block inside a hosts file. They are kept
// compatible with the previous version ("# GitHub Start" / "# GitHub End")
// so existing blocks are replaced instead of duplicated.
const (
	StartMarker = "# GitHub Start"
	EndMarker   = "# GitHub End"
)

// Render renders entries as a marked hosts block. Entries are deduplicated
// by domain and sorted by domain for stable, idempotent output.
func Render(entries []Entry) string {
	byDomain := make(map[string]Entry, len(entries))
	for _, e := range entries {
		if _, ok := byDomain[e.Domain]; !ok {
			byDomain[e.Domain] = e
		}
	}
	domains := make([]string, 0, len(byDomain))
	for d := range byDomain {
		domains = append(domains, d)
	}
	sort.Strings(domains)

	var b strings.Builder
	b.WriteString(StartMarker + "\n")
	for _, d := range domains {
		fmt.Fprintf(&b, "%s %s\n", byDomain[d].IP, d)
	}
	b.WriteString(EndMarker + "\n")
	return b.String()
}

// Update returns existing hosts-file content with the managed block replaced
// by block, or appended if no block exists yet. Running it twice with the
// same block is a no-op (idempotent). Both LF and CRLF files are handled.
func Update(existing, block string) string {
	lines := strings.SplitAfter(existing, "\n")
	start, end := -1, -1
	for i, line := range lines {
		switch strings.TrimRight(line, "\r\n") {
		case StartMarker:
			if start == -1 {
				start = i
			}
		case EndMarker:
			if start != -1 && end == -1 {
				end = i
			}
		}
	}
	if start != -1 && end != -1 && end >= start {
		var b strings.Builder
		for _, line := range lines[:start] {
			b.WriteString(line)
		}
		b.WriteString(block)
		for _, line := range lines[end+1:] {
			b.WriteString(line)
		}
		return b.String()
	}
	if existing == "" {
		return block
	}
	if !strings.HasSuffix(existing, "\n") {
		existing += "\n"
	}
	return existing + "\n" + block
}

// Backup copies path to path + ".bak.<timestamp>" and returns the backup
// path. A missing source file is not an error (returns "", nil).
func Backup(path string) (string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	backupPath := fmt.Sprintf("%s.bak.%s", path, time.Now().Format("20060102-150405"))
	if err := os.WriteFile(backupPath, data, 0o644); err != nil {
		return "", err
	}
	return backupPath, nil
}

// WriteAtomic writes content to path via a temp file in the same directory
// followed by rename, preserving the existing file's permissions when it
// already exists.
func WriteAtomic(path, content string) error {
	perm := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".hosts.tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
