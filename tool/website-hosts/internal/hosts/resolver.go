package hosts

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// Entry is one resolved domain -> IP mapping.
type Entry struct {
	Domain string
	IP     net.IP
}

// DefaultEndpoints are public DNS-over-HTTPS JSON endpoints, tried in order.
var DefaultEndpoints = []string{
	"https://cloudflare-dns.com/dns-query",
	"https://dns.google/resolve",
}

// Resolver resolves A records through DNS-over-HTTPS JSON endpoints, so the
// result does not depend on the (possibly polluted) local DNS resolver.
type Resolver struct {
	Client    *http.Client
	Endpoints []string
}

// NewResolver returns a Resolver with the given per-request timeout.
func NewResolver(timeout time.Duration) *Resolver {
	return &Resolver{
		Client:    &http.Client{Timeout: timeout},
		Endpoints: DefaultEndpoints,
	}
}

type dohResponse struct {
	Status int `json:"Status"`
	Answer []struct {
		Name string `json:"name"`
		Type int    `json:"type"`
		Data string `json:"data"`
	} `json:"Answer"`
}

const dnsTypeA = 1

// Resolve returns the A records for domain, deduplicated and sorted.
// Endpoints are tried in order until one returns at least one valid IP.
func (r *Resolver) Resolve(ctx context.Context, domain string) ([]net.IP, error) {
	var lastErr error
	for _, endpoint := range r.Endpoints {
		ips, err := r.query(ctx, endpoint, domain)
		if err == nil && len(ips) > 0 {
			return ips, nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("no A records for %s from %s", domain, endpoint)
		}
	}
	return nil, fmt.Errorf("resolve %s: %w", domain, lastErr)
}

func (r *Resolver) query(ctx context.Context, endpoint, domain string) ([]net.IP, error) {
	u := endpoint + "?name=" + url.QueryEscape(domain) + "&type=A"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/dns-json")

	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s returned %s", endpoint, resp.Status)
	}

	var body dohResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode response from %s: %w", endpoint, err)
	}
	if body.Status != 0 {
		return nil, fmt.Errorf("%s returned DNS status %d for %s", endpoint, body.Status, domain)
	}

	seen := make(map[string]bool)
	var ips []net.IP
	for _, ans := range body.Answer {
		if ans.Type != dnsTypeA {
			continue
		}
		ip := net.ParseIP(strings.TrimSpace(ans.Data))
		if ip == nil || ip.To4() == nil {
			continue
		}
		if seen[ip.String()] {
			continue
		}
		seen[ip.String()] = true
		ips = append(ips, ip)
	}
	sort.Slice(ips, func(i, j int) bool { return ips[i].String() < ips[j].String() })
	return ips, nil
}

// ResolveAll resolves domains concurrently (bounded by concurrency) and
// returns one Entry per successfully resolved domain, in input order.
// Failures are collected and returned alongside the successes; a single bad
// domain no longer aborts the whole run.
func (r *Resolver) ResolveAll(ctx context.Context, domains []string, concurrency int) ([]Entry, []error) {
	if concurrency < 1 {
		concurrency = 1
	}
	type result struct {
		idx   int
		entry Entry
		err   error
	}
	sem := make(chan struct{}, concurrency)
	results := make(chan result, len(domains))
	var wg sync.WaitGroup
	for i, domain := range domains {
		wg.Add(1)
		go func(idx int, domain string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			ips, err := r.Resolve(ctx, domain)
			if err != nil {
				results <- result{idx: idx, err: err}
				return
			}
			results <- result{idx: idx, entry: Entry{Domain: domain, IP: ips[0]}}
		}(i, domain)
	}
	wg.Wait()
	close(results)

	ordered := make([]*Entry, len(domains))
	var errs []error
	for res := range results {
		if res.err != nil {
			errs = append(errs, res.err)
			continue
		}
		e := res.entry
		ordered[res.idx] = &e
	}
	var entries []Entry
	for _, e := range ordered {
		if e != nil {
			entries = append(entries, *e)
		}
	}
	return entries, errs
}
