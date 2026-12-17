package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// client gives up on a tool that stops answering instead of hanging the run.
var client = &http.Client{Timeout: 10 * time.Second}

// Concurrency is how many senders deliver at once in each throughput test.
var Concurrency = []int{1, 10, 50}

const (
	// perLevel is how many messages each throughput test sends.
	perLevel = 2000
	// loaded is how many messages the tool holds when its memory is read
	// the second time.
	loaded = 10000
	// probes is how many messages the delivery delay is the median of.
	probes = 50
)

// Run is one run of every measurement for both tools.
type Run struct {
	CPUs     int               `json:"cpus"`
	Platform string            `json:"platform"`
	Versions map[string]string `json:"versions"`
	Results  map[string]Result `json:"results"`
}

// Result is one tool's measurements.
type Result struct {
	// Throughput is messages per second by number of senders.
	Throughput map[int]float64 `json:"throughput"`
	// DelayMS is the median time from the SMTP server accepting a message
	// to its API listing it as the newest.
	DelayMS  float64 `json:"delay_ms"`
	StartMS  float64 `json:"start_ms"`
	IdleMB   float64 `json:"idle_mb"`
	LoadedMB float64 `json:"loaded_mb"`
	SizeMB   float64 `json:"size_mb"`
}

// target is how to start and query one tool.
type target struct {
	name   string
	binary string
	args   func(smtpPort, webPort int) []string
	// count returns how many messages the tool stores.
	count func(ctx context.Context, web string) (int, error)
	// newest returns the subject of the newest message listed, through the
	// same plain list call for both tools, so neither pays for a search.
	newest func(ctx context.Context, web string) (string, error)
	// storage, when set, is the flag that keeps mail in a folder.
	storage string
}

func run(args []string) error {
	set := flag.NewFlagSet("run", flag.ContinueOnError)
	mailnook := set.String("mailnook", "", "the Mailnook binary")
	mailpit := set.String("mailpit", "", "the Mailpit binary")
	if err := set.Parse(args); err != nil {
		return err
	}
	if *mailnook == "" || *mailpit == "" {
		return errors.New("name both binaries: -mailnook BIN -mailpit BIN")
	}
	// Each tool runs in its own empty folder, so the paths must hold there.
	for _, binary := range []*string{mailnook, mailpit} {
		path, err := filepath.Abs(*binary)
		if err != nil {
			return err
		}
		*binary = path
	}

	ctx := context.Background()
	out := Run{
		CPUs:     runtime.NumCPU(),
		Platform: runtime.GOOS + "/" + runtime.GOARCH,
		Versions: map[string]string{},
		Results:  map[string]Result{},
	}
	onDisk := mailnookTarget(*mailnook)
	onDisk.name, onDisk.storage = "Mailnook on disk", "--storage"
	for _, t := range []target{mailnookTarget(*mailnook), onDisk, mailpitTarget(*mailpit)} {
		out.Versions[t.name] = version(ctx, t)
		result, err := measure(ctx, t)
		if err != nil {
			return fmt.Errorf("%s: %w", t.name, err)
		}
		out.Results[t.name] = result
		_, _ = fmt.Fprintf(os.Stderr, "%s: %+v\n", t.name, result)
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")

	return encoder.Encode(out)
}

func mailnookTarget(binary string) target {
	return target{
		name:   "Mailnook",
		binary: binary,
		args: func(smtpPort, webPort int) []string {
			return []string{"--no-tui", "--host", "127.0.0.1", "--smtp-port", strconv.Itoa(smtpPort),
				"--web-port", strconv.Itoa(webPort), "--max-messages", strconv.Itoa(loaded)}
		},
		count: func(ctx context.Context, web string) (int, error) {
			var inboxes []struct {
				Total int `json:"total"`
			}
			err := getJSON(ctx, web+"/api/inboxes", &inboxes)
			if len(inboxes) == 0 {
				return 0, err
			}
			return inboxes[0].Total, err
		},
		newest: func(ctx context.Context, web string) (string, error) {
			var list []struct {
				Subject string `json:"subject"`
			}
			err := getJSON(ctx, web+"/api/inboxes/inbox-1/messages?limit=1", &list)
			if len(list) == 0 {
				return "", err
			}
			return list[0].Subject, err
		},
	}
}

func mailpitTarget(binary string) target {
	return target{
		name:   "Mailpit",
		binary: binary,
		args: func(smtpPort, webPort int) []string {
			return []string{"--smtp", "127.0.0.1:" + strconv.Itoa(smtpPort), "--listen", "127.0.0.1:" + strconv.Itoa(webPort),
				"--max", strconv.Itoa(loaded), "--quiet", "--disable-version-check"}
		},
		count: func(ctx context.Context, web string) (int, error) {
			var list struct {
				Total int `json:"total"`
			}
			err := getJSON(ctx, web+"/api/v1/messages?limit=1", &list)
			return list.Total, err
		},
		newest: func(ctx context.Context, web string) (string, error) {
			var list struct {
				Messages []struct {
					Subject string `json:"Subject"`
				} `json:"messages"`
			}
			err := getJSON(ctx, web+"/api/v1/messages?limit=1", &list)
			if len(list.Messages) == 0 {
				return "", err
			}
			return list.Messages[0].Subject, err
		},
	}
}

func version(ctx context.Context, t target) string {
	arg := "--version"
	if t.name == "Mailpit" { // Mailpit names its version with a command.
		arg = "version"
	}
	out, err := exec.CommandContext(ctx, t.binary, arg).Output() //nolint:gosec // The binary the caller named.
	if err != nil {
		return "unknown"
	}
	fields := strings.Fields(string(out))
	if len(fields) < 2 {
		return "unknown"
	}

	return fields[1]
}

// measure starts the tool in an empty folder and takes every measurement.
func measure(ctx context.Context, t target) (Result, error) {
	info, err := os.Stat(t.binary)
	if err != nil {
		return Result{}, err
	}
	result := Result{Throughput: map[int]float64{}, SizeMB: megabytes(info.Size())}
	smtpPort, webPort := freePort(), freePort()
	smtpAddr := "127.0.0.1:" + strconv.Itoa(smtpPort)
	web := "http://127.0.0.1:" + strconv.Itoa(webPort)

	dir, err := os.MkdirTemp("", "mailnook-bench-")
	if err != nil {
		return result, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	args := t.args(smtpPort, webPort)
	if t.storage != "" {
		args = append(args, t.storage, dir)
	}
	cmd := exec.CommandContext(ctx, t.binary, args...) //nolint:gosec // The binary the caller named.
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, io.Discard, os.Stderr
	cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+dir, "HOME="+dir, "TMPDIR="+dir)

	started := time.Now()
	if err := cmd.Start(); err != nil {
		return result, err
	}
	defer func() {
		_ = cmd.Process.Signal(os.Interrupt)
		_ = cmd.Wait()
	}()
	if err := waitReady(ctx, smtpAddr, web); err != nil {
		return result, err
	}
	result.StartMS = milliseconds(time.Since(started))

	time.Sleep(2 * time.Second)
	if result.IdleMB, err = rss(cmd.Process.Pid); err != nil {
		return result, err
	}

	sent := 0
	for _, senders := range Concurrency {
		elapsed, err := deliver(smtpAddr, senders, perLevel, "Load")
		if err != nil {
			return result, err
		}
		result.Throughput[senders] = perLevel / elapsed.Seconds()
		sent += perLevel
		if err := waitFor(ctx, t, web, sent); err != nil {
			return result, err
		}
	}

	if result.DelayMS, err = delay(ctx, t, smtpAddr, web); err != nil {
		return result, err
	}
	sent += probes

	if _, err := deliver(smtpAddr, 10, loaded-sent, "Fill"); err != nil {
		return result, err
	}
	if err := waitFor(ctx, t, web, loaded); err != nil {
		return result, err
	}
	time.Sleep(3 * time.Second)
	result.LoadedMB, err = rss(cmd.Process.Pid)

	return result, err
}

// deliver sends total messages over senders connections at once and returns
// how long the SMTP server took to accept them all.
func deliver(addr string, senders, total int, subject string) (time.Duration, error) {
	var wg sync.WaitGroup
	errs := make(chan error, senders)
	started := time.Now()
	for i := range senders {
		share := total / senders
		if i < total%senders {
			share++
		}
		wg.Go(func() {
			errs <- send(addr, share, func(n int) string { return fmt.Sprintf("%s %d-%d", subject, i, n) }, nil)
		})
	}
	wg.Wait()
	elapsed := time.Since(started)
	close(errs)
	for err := range errs {
		if err != nil {
			return elapsed, err
		}
	}

	return elapsed, nil
}

// send delivers count messages over one connection. accepted, when set, is
// called as each message is accepted.
func send(addr string, count int, subject func(n int) string, accepted func(n int, at time.Time) error) error {
	c, err := smtp.Dial(addr)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	if err := c.Hello("bench.local"); err != nil {
		return err
	}
	for n := range count {
		if err := c.Mail("app@example.com"); err != nil {
			return err
		}
		if err := c.Rcpt("ana@example.com"); err != nil {
			return err
		}
		w, err := c.Data()
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, message(subject(n))); err != nil {
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		if accepted != nil {
			if err := accepted(n, time.Now()); err != nil {
				return err
			}
		}
	}

	return c.Quit()
}

// delay sends probes messages one at a time and returns the median time from
// the server accepting each to its API listing it.
func delay(ctx context.Context, t target, addr, web string) (float64, error) {
	var times []float64
	subject := func(n int) string { return fmt.Sprintf("Probe %d %d", n, time.Now().UnixNano()) }
	var current string
	err := send(addr, probes, func(n int) string { current = subject(n); return current }, func(_ int, at time.Time) error {
		deadline := at.Add(10 * time.Second)
		for {
			newest, err := t.newest(ctx, web)
			if err != nil {
				return err
			}
			if newest == current {
				times = append(times, milliseconds(time.Since(at)))
				return nil
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("%q never showed up", current)
			}
			time.Sleep(time.Millisecond)
		}
	})

	return median(times), err
}

// message is a 2 KB multipart email, like an app's order confirmation.
func message(subject string) string {
	body := strings.Repeat("Thanks for your order. It ships tomorrow and arrives in two days. ", 10)

	return "From: Shop <app@example.com>\r\nTo: Ana <ana@example.com>\r\nSubject: " + subject + "\r\n" +
		"Date: " + time.Now().Format(time.RFC1123Z) + "\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/alternative; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + body + "\r\n" +
		"--b\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<html><body><h1>Order ready</h1><p>" + body + "</p></body></html>\r\n" +
		"--b--\r\n"
}

func waitReady(ctx context.Context, smtpAddr, web string) error {
	deadline := time.Now().Add(20 * time.Second)
	for {
		conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", smtpAddr)
		if err == nil {
			_ = conn.Close()
			if res, err := get(ctx, web+"/"); err == nil {
				_ = res.Body.Close()
				return nil
			}
		}
		if time.Now().After(deadline) {
			return errors.New("didn't start within 20s")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func waitFor(ctx context.Context, t target, web string, want int) error {
	deadline := time.Now().Add(time.Minute)
	for {
		got, err := t.count(ctx, web)
		if err == nil && got >= want {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("holds %d messages after a minute, want %d (%w)", got, want, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func get(ctx context.Context, link string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}

	return client.Do(req) //nolint:gosec // The tool's own address.
}

func getJSON(ctx context.Context, link string, into any) error {
	res, err := get(ctx, link)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", link, res.Status)
	}

	return json.NewDecoder(res.Body).Decode(into)
}

// rss reads a process's resident memory from /proc, in MB.
func rss(pid int) (float64, error) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0, fmt.Errorf("reading memory needs Linux: %w", err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "VmRSS:"); ok {
			kb, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(rest), " kB"))
			return float64(kb) / 1024, err
		}
	}

	return 0, errors.New("no VmRSS line")
}

func freePort() int {
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	defer func() { _ = l.Close() }()

	return l.Addr().(*net.TCPAddr).Port
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(values))
	middle := len(sorted) / 2
	if len(sorted)%2 == 0 {
		return (sorted[middle-1] + sorted[middle]) / 2
	}

	return sorted[middle]
}

func milliseconds(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func megabytes(bytes int64) float64 { return float64(bytes) / (1 << 20) }
