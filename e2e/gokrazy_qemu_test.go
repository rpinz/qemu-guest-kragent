//go:build e2e

// Package e2e builds a gokrazy image containing this checkout, boots it under
// QEMU with a QGA virtio-serial channel, and talks to the agent from the host.
//
// Run with: go test -tags e2e -v ./e2e/
// Requires gok and qemu-system-x86_64 in PATH; KVM is used when available.
package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	hostname    = "qgk-e2e"
	stampedVer  = "e2e"
	bootTimeout = 3 * time.Minute
	agentPkg    = "github.com/rpinz/qemu-guest-kragent/cmd/qemu-guest-kragent"
	versionVar  = "github.com/rpinz/qemu-guest-kragent/internal/agent.firmwareVersion"
)

// Every module gok would otherwise fetch at @latest is pinned, so the e2e
// result only changes when a version is bumped deliberately.
var (
	// kernels are the amd64 gokrazy kernels that boot in QEMU.
	kernels = []struct{ name, pkg, version string }{
		// Upstream kernel.org build for PCs and VMs (Proxmox/QEMU guests).
		{"gokrazy-kernel.amd64", "github.com/gokrazy/kernel.amd64", "v0.0.0-20261221172526-95dc67e9fd61"},
		// Used by gokrazy's QEMU guide and its x86-64 QEMU CI target.
		{"rtr7-kernel", "github.com/rtr7/kernel", "v0.0.0-20261221103822-0395c4a183f3"},
	}
	// pinnedBuilddirs maps gok builddir package paths to module@version. gok
	// uses an existing builddir instead of creating one.
	pinnedBuilddirs = map[string]string{
		"github.com/gokrazy/gokrazy":               "github.com/gokrazy/gokrazy@v0.0.0-20261208205044-451ecf75b67a",
		"github.com/gokrazy/gokrazy/cmd/dhcp":      "github.com/gokrazy/gokrazy@v0.0.0-20261208205044-451ecf75b67a",
		"github.com/gokrazy/gokrazy/cmd/heartbeat": "github.com/gokrazy/gokrazy@v0.0.0-20261208205044-451ecf75b67a",
		"github.com/gokrazy/gokrazy/cmd/ntp":       "github.com/gokrazy/gokrazy@v0.0.0-20261208205044-451ecf75b67a",
		"github.com/gokrazy/gokrazy/cmd/randomd":   "github.com/gokrazy/gokrazy@v0.0.0-20261208205044-451ecf75b67a",
		"github.com/gokrazy/rpi-eeprom":            "github.com/gokrazy/rpi-eeprom@v0.0.0-20261221172504-243b4abcf93c",
	}
)

func TestGokrazyQEMU(t *testing.T) {
	for _, bin := range []string{"gok", "qemu-system-x86_64"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not in PATH", bin)
		}
	}
	repoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range kernels {
		t.Run(k.name, func(t *testing.T) {
			testKernel(t, repoRoot, k.pkg, k.version)
		})
	}
}

func testKernel(t *testing.T, repoRoot, kernel, kernelVersion string) {
	work := t.TempDir()
	img := buildImage(t, repoRoot, work, kernel, kernelVersion)

	ctx, cancel := context.WithTimeout(context.Background(), bootTimeout)
	defer cancel()
	// Unix socket paths are limited to 108 bytes; t.TempDir() can exceed that.
	sockDir, err := os.MkdirTemp("", "qga")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sock := filepath.Join(sockDir, "qga.sock")
	console := filepath.Join(work, "console.log")
	qemu := startQEMU(ctx, t, img, sock, console)
	defer func() {
		if t.Failed() {
			if b, err := os.ReadFile(console); err == nil {
				t.Logf("serial console:\n%s", b)
			}
		}
	}()

	c := dialAgent(ctx, t, sock)
	defer func() { _ = c.conn.Close() }()

	attempts := c.syncDelimited(ctx, t)
	t.Logf("guest-sync-delimited answered after %d attempt(s)", attempts)

	c.call(t, "guest-ping", nil, nil)

	var info struct {
		Version           string `json:"version"`
		SupportedCommands []struct {
			Name    string `json:"name"`
			Enabled bool   `json:"enabled"`
		} `json:"supported_commands"`
	}
	c.call(t, "guest-info", nil, &info)
	if info.Version != stampedVer {
		t.Errorf("guest-info version = %q, want %q (GoBuildFlags ldflags stamp)", info.Version, stampedVer)
	}
	enabled := 0
	for _, cmd := range info.SupportedCommands {
		if cmd.Enabled {
			enabled++
		}
	}
	if enabled == 0 {
		t.Error("guest-info reports no enabled commands")
	}

	var host struct {
		HostName string `json:"host-name"`
	}
	c.call(t, "guest-get-host-name", nil, &host)
	if host.HostName != hostname {
		t.Errorf("host-name = %q, want %q", host.HostName, hostname)
	}

	var osinfo struct {
		KernelRelease string `json:"kernel-release"`
		Machine       string `json:"machine"`
	}
	c.call(t, "guest-get-osinfo", nil, &osinfo)
	if osinfo.Machine != "x86_64" || osinfo.KernelRelease == "" {
		t.Errorf("guest-get-osinfo = %+v, want x86_64 with a kernel release", osinfo)
	}

	var ifaces []struct {
		Name string `json:"name"`
	}
	c.call(t, "guest-network-get-interfaces", nil, &ifaces)
	if !hasIface(ifaces, "lo") {
		t.Errorf("guest-network-get-interfaces = %+v, want lo", ifaces)
	}

	var guestNanos int64
	c.call(t, "guest-get-time", nil, &guestNanos)
	if skew := time.Since(time.Unix(0, guestNanos)).Abs(); skew > 5*time.Minute {
		t.Errorf("guest clock skew %s", skew)
	}

	var filesystems []struct {
		Mountpoint string `json:"mountpoint"`
		Disk       []struct {
			BusType string `json:"bus-type"`
			PCI     struct {
				Slot int `json:"slot"`
			} `json:"pci-controller"`
		} `json:"disk"`
	}
	c.call(t, "guest-get-fsinfo", nil, &filesystems)
	rootDiskFound := false
	for _, fs := range filesystems {
		if fs.Mountpoint == "/" && len(fs.Disk) > 0 && fs.Disk[0].BusType == "ide" && fs.Disk[0].PCI.Slot > 0 {
			rootDiskFound = true
		}
	}
	if !rootDiskFound {
		t.Errorf("guest-get-fsinfo did not identify the backing IDE disk for /: %+v", filesystems)
	}

	fileRoundTrip(t, c)

	var freeze string
	c.call(t, "guest-fsfreeze-status", nil, &freeze)
	if freeze != "thawed" {
		t.Errorf("guest-fsfreeze-status = %q, want thawed", freeze)
	}

	// guest-shutdown sends no reply; success is QEMU exiting on its own.
	c.send(t, map[string]any{"execute": "guest-shutdown", "arguments": map[string]string{"mode": "powerdown"}})
	select {
	case err := <-qemu:
		if err != nil {
			t.Fatalf("qemu exited with %v after guest-shutdown", err)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("guest did not power off within 60s of guest-shutdown")
	}
}

func buildImage(t *testing.T, repoRoot, work, kernel, kernelVersion string) string {
	t.Helper()
	parent := filepath.Join(work, "gokrazy")
	instDir := filepath.Join(parent, hostname)
	if err := os.MkdirAll(instDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{
		"Hostname":        hostname,
		"Update":          map[string]any{"HTTPPassword": "e2e"},
		"Environment":     []string{"GOOS=linux", "GOARCH=amd64"},
		"KernelPackage":   kernel,
		"FirmwarePackage": kernel,
		"SerialConsole":   "ttyS0,115200",
		"Packages":        []string{},
		"PackageConfig": map[string]any{
			agentPkg: map[string]any{
				"GoBuildFlags": []string{"-ldflags=-X " + versionVar + "=" + stampedVer},
			},
		},
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(instDir, "config.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	pins := maps.Clone(pinnedBuilddirs)
	pins[kernel] = kernel + "@" + kernelVersion
	for pkg, modVersion := range pins {
		dir := filepath.Join(instDir, "builddir", filepath.FromSlash(pkg))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		gomod := "module gokrazy/build/" + hostname + "\n"
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("go", "get", modVersion)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("pin %s in %s: %v\n%s", modVersion, pkg, err, out)
		}
	}

	gok := func(args ...string) {
		t.Helper()
		args = append([]string{"--parent_dir", parent, "-i", hostname}, args...)
		cmd := exec.Command("gok", args...)
		cmd.Env = append(os.Environ(), "GOARCH=amd64")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("gok %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	// A local path makes gok add a replace directive to this checkout.
	gok("add", filepath.Join(repoRoot, "cmd", "qemu-guest-kragent"))
	img := filepath.Join(work, "disk.img")
	start := time.Now()
	gok("overwrite", "--full", img, "--target_storage_bytes", "1258299392")
	t.Logf("built %s in %s", img, time.Since(start).Round(time.Second))

	for pkg, modVersion := range pins {
		mod, version, _ := strings.Cut(modVersion, "@")
		cmd := exec.Command("go", "list", "-m", "-f", "{{.Version}}", mod)
		cmd.Dir = filepath.Join(instDir, "builddir", filepath.FromSlash(pkg))
		out, err := cmd.Output()
		if err != nil || strings.TrimSpace(string(out)) != version {
			t.Fatalf("builddir %s uses %s %q (err %v), want pinned %s", pkg, mod, out, err, version)
		}
	}
	return img
}

func startQEMU(ctx context.Context, t *testing.T, img, sock, console string) <-chan error {
	t.Helper()
	accel := "tcg"
	if f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0); err == nil {
		_ = f.Close()
		accel = "kvm"
	}
	t.Logf("qemu accel=%s", accel)
	cmd := exec.CommandContext(ctx, "qemu-system-x86_64",
		"-machine", "accel="+accel,
		"-m", "512",
		"-smp", fmt.Sprint(min(2, runtime.NumCPU())),
		"-drive", "file="+img+",format=raw",
		"-nic", "user,model=virtio-net-pci",
		"-chardev", "socket,path="+sock+",server=on,wait=off,id=qga0",
		"-device", "virtio-serial",
		"-device", "virtserialport,chardev=qga0,name=org.qemu.guest_agent.0",
		"-display", "none",
		"-serial", "file:"+console,
		"-no-reboot",
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start qemu: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		if err != nil {
			err = fmt.Errorf("%w: %s", err, stderr.String())
		}
		done <- err
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
	})
	return done
}

type agentConn struct {
	conn net.Conn
	r    *bufio.Reader
}

func dialAgent(ctx context.Context, t *testing.T, sock string) *agentConn {
	t.Helper()
	for {
		conn, err := net.Dial("unix", sock)
		if err == nil {
			return &agentConn{conn: conn, r: bufio.NewReader(conn)}
		}
		// Retry only while QEMU has not created or started listening on the socket.
		if !errors.Is(err, syscall.ENOENT) && !errors.Is(err, syscall.ECONNREFUSED) {
			t.Fatalf("connect %s: %v", sock, err)
		}
		select {
		case <-ctx.Done():
			t.Fatalf("connect %s: %v", sock, err)
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func (c *agentConn) send(t *testing.T, req any) {
	t.Helper()
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.conn.Write(append(b, '\n')); err != nil {
		t.Fatalf("write: %v", err)
	}
}

type reply struct {
	Return json.RawMessage `json:"return"`
	Error  *struct {
		Class string `json:"class"`
		Desc  string `json:"desc"`
	} `json:"error"`
}

func (c *agentConn) recv(timeout time.Duration) (reply, error) {
	if err := c.conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return reply{}, err
	}
	line, err := c.r.ReadBytes('\n')
	if err != nil {
		return reply{}, err
	}
	var r reply
	err = json.Unmarshal(bytes.TrimLeft(line, "\xff"), &r)
	return r, err
}

// syncDelimited retries until the agent is up, then drains stale replies by
// waiting for the reply carrying the latest sync id.
func (c *agentConn) syncDelimited(ctx context.Context, t *testing.T) int {
	t.Helper()
	for id := 1; ; id++ {
		if _, err := c.conn.Write([]byte{0xff}); err != nil {
			t.Fatalf("write: %v", err)
		}
		c.send(t, map[string]any{"execute": "guest-sync-delimited", "arguments": map[string]int{"id": id}})
		for {
			r, err := c.recv(2 * time.Second)
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				break
			}
			if err != nil {
				t.Fatalf("guest-sync-delimited: %v", err)
			}
			if string(r.Return) == fmt.Sprint(id) {
				return id
			}
		}
		if ctx.Err() != nil {
			t.Fatal("guest agent did not answer guest-sync-delimited before the boot timeout")
		}
	}
}

func (c *agentConn) call(t *testing.T, cmd string, args, out any) {
	t.Helper()
	req := map[string]any{"execute": cmd}
	if args != nil {
		req["arguments"] = args
	}
	c.send(t, req)
	r, err := c.recv(15 * time.Second)
	if err != nil {
		t.Fatalf("%s: %v", cmd, err)
	}
	if r.Error != nil {
		t.Fatalf("%s: %s: %s", cmd, r.Error.Class, r.Error.Desc)
	}
	if out != nil {
		if err := json.Unmarshal(r.Return, out); err != nil {
			t.Fatalf("%s: decode %s: %v", cmd, r.Return, err)
		}
	}
}

func fileRoundTrip(t *testing.T, c *agentConn) {
	t.Helper()
	const path = "/tmp/qgk-e2e.txt"
	const payload = "aGVsbG8gZ29rcmF6eQ==" // "hello gokrazy"
	var h int64
	c.call(t, "guest-file-open", map[string]any{"path": path, "mode": "w+"}, &h)
	var w struct {
		Count int `json:"count"`
	}
	c.call(t, "guest-file-write", map[string]any{"handle": h, "buf-b64": payload}, &w)
	if w.Count != 13 {
		t.Errorf("guest-file-write count = %d, want 13", w.Count)
	}
	c.call(t, "guest-file-seek", map[string]any{"handle": h, "offset": 0, "whence": "set"}, nil)
	var rd struct {
		BufB64 string `json:"buf-b64"`
		EOF    bool   `json:"eof"`
	}
	c.call(t, "guest-file-read", map[string]any{"handle": h, "count": 64}, &rd)
	if rd.BufB64 != payload {
		t.Errorf("guest-file-read = %q, want %q", rd.BufB64, payload)
	}
	c.call(t, "guest-file-close", map[string]any{"handle": h}, nil)
}

func hasIface(ifaces []struct {
	Name string `json:"name"`
}, name string) bool {
	for _, i := range ifaces {
		if i.Name == name {
			return true
		}
	}
	return false
}
