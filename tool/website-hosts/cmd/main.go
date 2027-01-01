// Command website-hosts resolves GitHub-related domains via
// DNS-over-HTTPS and writes them as a marked block into a hosts file,
// bypassing polluted local DNS.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/RealBeBetter/go_study/tool/website-hosts/internal/hosts"
)

func main() {
	var (
		output      = flag.String("o", "./hosts", "output hosts file path")
		system      = flag.Bool("system", false, "write to the system hosts file instead of -o (may need sudo/admin)")
		domainsFlag = flag.String("domains", "", "comma-separated domains to resolve (default: GitHub-related domains)")
		timeout     = flag.Duration("timeout", 10*time.Second, "per-request timeout")
		concurrency = flag.Int("concurrency", 8, "max concurrent DNS queries")
		dryRun      = flag.Bool("dry-run", false, "print the generated block instead of writing any file")
		noBackup    = flag.Bool("no-backup", false, "do not back up the existing output file before writing")
	)
	flag.Parse()

	if err := run(*output, *system, *domainsFlag, *timeout, *concurrency, *dryRun, *noBackup); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(output string, system bool, domainsFlag string, timeout time.Duration, concurrency int, dryRun, noBackup bool) error {
	domains := hosts.DefaultDomains
	if strings.TrimSpace(domainsFlag) != "" {
		domains = nil
		for _, d := range strings.Split(domainsFlag, ",") {
			if d = strings.TrimSpace(d); d != "" {
				domains = append(domains, d)
			}
		}
	}
	if len(domains) == 0 {
		return fmt.Errorf("no domains to resolve")
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout*time.Duration(len(domains)))
	defer cancel()

	resolver := hosts.NewResolver(timeout)
	entries, errs := resolver.ResolveAll(ctx, domains, concurrency)
	for _, err := range errs {
		fmt.Fprintln(os.Stderr, "warning:", err)
	}
	if len(entries) == 0 {
		return fmt.Errorf("all %d domains failed to resolve", len(domains))
	}
	for _, e := range entries {
		fmt.Printf("%s %s\n", e.IP, e.Domain)
	}

	block := hosts.Render(entries)
	if dryRun {
		fmt.Println("---")
		fmt.Print(block)
		return nil
	}

	path := output
	if system {
		path = systemHostsPath()
	}
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if !noBackup {
		if backupPath, err := hosts.Backup(path); err != nil {
			return fmt.Errorf("backup %s: %w", path, err)
		} else if backupPath != "" {
			fmt.Println("backup:", backupPath)
		}
	}
	if err := hosts.WriteAtomic(path, hosts.Update(string(existing), block)); err != nil {
		return fmt.Errorf("write %s: %w (try sudo for the system hosts file)", path, err)
	}
	fmt.Printf("wrote %d entries to %s\n", len(entries), path)
	return nil
}

func systemHostsPath() string {
	if runtime.GOOS == "windows" {
		return `C:\Windows\System32\drivers\etc\hosts`
	}
	return "/etc/hosts"
}
