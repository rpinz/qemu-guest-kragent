package agent

import (
	"context"
	"flag"
	"io"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/rpinz/qemu-guest-kragent/internal/commands"
	"github.com/rpinz/qemu-guest-kragent/internal/qga"
	"github.com/rpinz/qemu-guest-kragent/internal/transport"
)

// firmwareVersion is reported by guest-info. Release builds override it with
// -ldflags "-X github.com/rpinz/qemu-guest-kragent/internal/agent.firmwareVersion=...".
var firmwareVersion = "0.0.1"

// Env holds the agent's interactions with the system.
type Env struct {
	// FindDevice returns the guest agent port's path.
	FindDevice func() (string, error)
	// OpenDevice opens the port for one session.
	OpenDevice func(path string) (io.ReadWriteCloser, error)
	Commands   commands.Env
	Sleep      func(time.Duration)
	// RetryDelay separates device discovery attempts and session restarts.
	RetryDelay  time.Duration
	stopSignals <-chan os.Signal

	// exitOnSessionError makes serve return the first session error instead
	// of reconnecting, so tests can observe it.
	exitOnSessionError bool
}

// DefaultEnv uses the real system.
func DefaultEnv() Env {
	t := transport.DefaultEnv()
	return Env{
		FindDevice: t.FindDevice,
		OpenDevice: func(path string) (io.ReadWriteCloser, error) { return t.Open(path) },
		Commands:   commands.DefaultEnv(),
		RetryDelay: 5 * time.Second,
	}
}

// Config holds the agent's settings.
type Config struct {
	Version string
	// MaxRequestBytes bounds one request; zero means qga.DefaultMaxRequestBytes.
	MaxRequestBytes int64
	Debug           bool
}

// Main runs the agent with the process's flags until it is stopped.
func Main() {
	if err := run(os.Args[0], os.Args[1:], DefaultEnv()); err != nil {
		log.Fatal(err)
	}
}

func run(name string, args []string, env Env) error {
	flags := flag.NewFlagSet(name, flag.ExitOnError)
	debug := flags.Bool("debug", false, "print debug messages")
	_ = flags.Parse(args) // ExitOnError: Parse exits instead of returning an error.
	if env.stopSignals == nil {
		stopSignals := make(chan os.Signal, 1)
		signal.Notify(stopSignals, os.Interrupt, syscall.SIGTERM)
		defer signal.Stop(stopSignals)
		env.stopSignals = stopSignals
	}
	return serve(env, Config{Version: firmwareVersion, Debug: *debug})
}

// newServer wires the commands to a protocol server.
func newServer(env Env, cfg Config) (*qga.Server, *commands.Service) {
	if cfg.MaxRequestBytes == 0 {
		cfg.MaxRequestBytes = qga.DefaultMaxRequestBytes
	}
	svc := commands.New(env.Commands, commands.Config{Version: cfg.Version, MaxRequestBytes: cfg.MaxRequestBytes})
	dispatcher := &qga.Dispatcher{Registry: qga.NewRegistry(svc.Commands()), Frozen: svc.Frozen}
	srv := &qga.Server{Dispatcher: dispatcher, MaxRequestBytes: cfg.MaxRequestBytes, Debug: cfg.Debug}
	return srv, svc
}

// serve finds the device and runs sessions on it, reconnecting after errors.
// Command state, such as open file handles, survives reconnects.
func serve(env Env, cfg Config) error {
	log.Printf("qemu-guest-kragent starting")
	srv, svc := newServer(env, cfg)
	defer svc.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if env.stopSignals != nil {
		go watchStopSignals(ctx, cancel, env.stopSignals, srv.Dispatcher)
	}

	for ctx.Err() == nil {
		dev, err := waitForDevice(ctx, env)
		if err != nil {
			break
		}
		log.Printf("found guest agent device at %v", dev)
		err = session(ctx, env, srv, dev)
		if ctx.Err() != nil {
			break
		}
		if err != nil {
			log.Printf("guest agent session error: %v", err)
			if env.exitOnSessionError {
				return err
			}
			retrySleep(ctx, env)
		}
	}
	return nil
}

func watchStopSignals(ctx context.Context, stop context.CancelFunc, signals <-chan os.Signal, dispatcher *qga.Dispatcher) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-signals:
			if !ok {
				return
			}
			// Like qemu-ga, stay available for guest-fsfreeze-thaw.
			if dispatcher.StopIfThawed() {
				stop()
				return
			}
		}
	}
}

func retrySleep(ctx context.Context, env Env) {
	if env.Sleep != nil {
		env.Sleep(env.RetryDelay)
		return
	}
	timer := time.NewTimer(env.RetryDelay)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}

func waitForDevice(ctx context.Context, env Env) (string, error) {
	for ctx.Err() == nil {
		dev, err := env.FindDevice()
		if err == nil {
			return dev, nil
		}
		log.Printf("error finding guest agent device: %v", err)
		log.Printf("retrying device discovery in %s", env.RetryDelay)
		retrySleep(ctx, env)
	}
	return "", ctx.Err()
}

func session(ctx context.Context, env Env, srv *qga.Server, dev string) error {
	d, err := env.OpenDevice(dev)
	if err != nil {
		return err
	}
	closeDevice := sync.OnceFunc(func() { _ = d.Close() })
	defer closeDevice()
	stop := context.AfterFunc(ctx, closeDevice)
	defer stop()
	return srv.Serve(d, d)
}
