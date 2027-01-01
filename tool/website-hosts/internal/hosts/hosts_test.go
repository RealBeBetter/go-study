package hosts

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRenderSortsAndDedupes(t *testing.T) {
	block := Render([]Entry{
		{Domain: "b.example.com", IP: net.ParseIP("1.2.3.4")},
		{Domain: "a.example.com", IP: net.ParseIP("5.6.7.8")},
		{Domain: "b.example.com", IP: net.ParseIP("9.9.9.9")},
	})
	want := "# GitHub Start\n5.6.7.8 a.example.com\n1.2.3.4 b.example.com\n# GitHub End\n"
	if block != want {
		t.Fatalf("Render() =\n%s\nwant\n%s", block, want)
	}
}

func TestUpdateIdempotentAndPreservesContent(t *testing.T) {
	block := Render([]Entry{{Domain: "github.com", IP: net.ParseIP("140.82.121.4")}})
	original := "127.0.0.1 localhost\n"
	once := Update(original, block)
	twice := Update(once, block)
	if once != twice {
		t.Fatalf("Update not idempotent:\nonce:\n%s\ntwice:\n%s", once, twice)
	}
	if !strings.HasPrefix(once, original) {
		t.Fatalf("existing content lost:\n%s", once)
	}
	// Updating with a new IP replaces the old block, not appends another.
	block2 := Render([]Entry{{Domain: "github.com", IP: net.ParseIP("140.82.121.3")}})
	updated := Update(once, block2)
	if strings.Count(updated, StartMarker) != 1 || !strings.Contains(updated, "140.82.121.3 github.com") {
		t.Fatalf("block not replaced:\n%s", updated)
	}
}

func TestUpdateHandlesCRLFAndMissingNewline(t *testing.T) {
	block := Render([]Entry{{Domain: "github.com", IP: net.ParseIP("140.82.121.4")}})
	legacy := "127.0.0.1 localhost\r\n# GitHub Start\r\n1.1.1.1 github.com\r\n# GitHub End\r\n"
	updated := Update(legacy, block)
	if strings.Count(updated, StartMarker) != 1 || strings.Contains(updated, "1.1.1.1") {
		t.Fatalf("legacy CRLF block not replaced:\n%s", updated)
	}
	noNewline := Update("127.0.0.1 localhost", block)
	if !strings.Contains(noNewline, "localhost\n") {
		t.Fatalf("missing newline not fixed:\n%s", noNewline)
	}
}

func TestResolverParsesDoHAndFallsBack(t *testing.T) {
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/dns-json")
		fmt.Fprint(w, `{"Status":0,"Answer":[
			{"name":"github.com.","type":5,"data":"lb-140-82-121-4-iad.github.com."},
			{"name":"github.com.","type":1,"data":"140.82.121.4"},
			{"name":"github.com.","type":1,"data":"140.82.121.4"},
			{"name":"github.com.","type":1,"data":"140.82.121.3"}
		]}`)
	}))
	defer good.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer bad.Close()

	r := &Resolver{Client: &http.Client{Timeout: 5 * time.Second}, Endpoints: []string{bad.URL, good.URL}}
	ips, err := r.Resolve(context.Background(), "github.com")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(ips) != 2 || ips[0].String() != "140.82.121.3" {
		t.Fatalf("unexpected IPs: %v", ips)
	}
}

func TestResolveAllPartialFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.RawQuery, "bad.example.com") {
			fmt.Fprint(w, `{"Status":3}`)
			return
		}
		fmt.Fprint(w, `{"Status":0,"Answer":[{"name":"x","type":1,"data":"1.2.3.4"}]}`)
	}))
	defer srv.Close()

	r := &Resolver{Client: &http.Client{Timeout: 5 * time.Second}, Endpoints: []string{srv.URL}}
	entries, errs := r.ResolveAll(context.Background(),
		[]string{"a.example.com", "bad.example.com", "b.example.com"}, 2)
	if len(entries) != 2 || len(errs) != 1 {
		t.Fatalf("entries=%v errs=%v", entries, errs)
	}
	if entries[0].Domain != "a.example.com" || entries[1].Domain != "b.example.com" {
		t.Fatalf("order not preserved: %v", entries)
	}
}

func TestBackupAndWriteAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hosts")
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	backupPath, err := Backup(path)
	if err != nil || backupPath == "" {
		t.Fatalf("Backup: %q, %v", backupPath, err)
	}
	if data, _ := os.ReadFile(backupPath); string(data) != "old\n" {
		t.Fatalf("backup content = %q", data)
	}
	if err := WriteAtomic(path, "new\n"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "new\n" {
		t.Fatalf("content = %q", data)
	}
	if _, err := Backup(filepath.Join(dir, "missing")); err != nil {
		t.Fatalf("Backup of missing file should not error: %v", err)
	}
}
