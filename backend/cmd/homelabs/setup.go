package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"homelabs/internal/modules/auth"
	"homelabs/internal/platform/config"
	"homelabs/internal/platform/secrets"
	"homelabs/internal/platform/sqlite"
)

func setup(cfg config.Config, logger *slog.Logger) error {
	if os.Geteuid() == 0 || os.Getuid() != os.Geteuid() {
		return errors.New("non-root service account required")
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer tty.Close()
	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	ctx, cancel := context.WithTimeout(signals, 2*time.Minute)
	defer cancel()
	store, err := sqlite.Open(ctx, cfg.Dir)
	if err != nil {
		return err
	}
	defer store.Close()
	dir, err := os.Open(cfg.Dir)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		fmt.Fprintln(tty, "Hentikan layanan panel sebelum setup.")
		return err
	}
	service := auth.New(store)
	if cfg.Enroll != "" || cfg.Recover != "" {
		err := configureMFA(ctx, tty, cfg, service)
		logger.Info("local MFA setup", "uid", os.Geteuid(), "recovery", cfg.Recover != "", "success", err == nil)
		return err
	}
	if err := service.CanSetup(ctx, cfg.Admin); err != nil {
		if errors.Is(err, auth.ErrInitialized) {
			fmt.Fprintln(tty, "Setup sudah selesai.")
		} else if errors.Is(err, auth.ErrInvalid) {
			fmt.Fprintln(tty, "Nama akun tidak valid.")
		}
		return err
	}
	first, err := password(ctx, tty, "Kata sandi baru (minimal 12 karakter): ")
	if err != nil {
		return err
	}
	defer clear(first)
	second, err := password(ctx, tty, "Ulangi kata sandi: ")
	if err != nil {
		return err
	}
	defer clear(second)
	if subtle.ConstantTimeCompare(first, second) != 1 {
		fmt.Fprintln(tty, "Konfirmasi kata sandi tidak cocok.")
		return auth.ErrInvalid
	}
	if err := service.Setup(ctx, cfg.Admin, first); err != nil {
		if errors.Is(err, auth.ErrInitialized) {
			fmt.Fprintln(tty, "Setup sudah selesai.")
		} else if errors.Is(err, auth.ErrInvalid) {
			fmt.Fprintln(tty, "Nama akun atau kata sandi tidak memenuhi ketentuan.")
		}
		return err
	}
	logger.Info("initial administrator created", "source", "local", "uid", os.Geteuid())
	fmt.Fprintln(tty, "Administrator dibuat. MFA wajib sebelum akses panel.")
	return nil
}

func configureMFA(ctx context.Context, tty *os.File, cfg config.Config, service *auth.Service) error {
	key, err := secrets.LoadTOTP()
	if err != nil {
		return err
	}
	name := cfg.Enroll
	if cfg.Recover != "" {
		name = cfg.Recover
	}
	pass, err := password(ctx, tty, "Kata sandi: ")
	if err != nil {
		return err
	}
	id, err := service.VerifyPassword(ctx, name, pass, netip.IPv6Loopback())
	clear(pass)
	if err != nil {
		return err
	}
	var recovery []byte
	if cfg.Recover != "" {
		recovery, err = password(ctx, tty, "Kode pemulihan: ")
		if err != nil {
			return err
		}
		defer clear(recovery)
		if len(recovery) == 0 {
			return auth.ErrDenied
		}
	}
	seed, err := auth.NewSeed(name)
	if err != nil {
		return err
	}
	fmt.Fprintln(tty, "Tambahkan kunci ini di aplikasi autentikator (TOTP, SHA1, 6 digit, 30 detik):")
	fmt.Fprintln(tty, seed)
	code, err := password(ctx, tty, "Kode TOTP: ")
	if err != nil {
		return err
	}
	defer clear(code)
	codes, err := service.Enroll(ctx, auth.NewFactors(key), id, seed, string(code), string(recovery))
	if err != nil {
		return err
	}
	fmt.Fprintln(tty, "MFA aktif. Simpan kode pemulihan ini secara terpisah. Kode hanya ditampilkan sekali:")
	for _, value := range codes {
		fmt.Fprintln(tty, value)
	}
	return nil
}

func password(ctx context.Context, tty *os.File, prompt string) ([]byte, error) {
	fd := int(tty.Fd())
	original, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, err
	}
	hidden := *original
	hidden.Lflag &^= unix.ECHO | unix.ECHONL
	hidden.Lflag |= unix.ICANON | unix.ISIG
	if err := unix.IoctlSetTermios(fd, unix.TCSETSF, &hidden); err != nil {
		return nil, err
	}
	defer unix.IoctlSetTermios(fd, unix.TCSETSF, original)
	fmt.Fprint(tty, prompt)
	defer fmt.Fprintln(tty)
	poll := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	for ctx.Err() == nil {
		n, err := unix.Poll(poll, 200)
		if err == unix.EINTR || n == 0 && err == nil {
			continue
		}
		if err != nil {
			return nil, err
		}
		buf := make([]byte, 258)
		size, err := unix.Read(fd, buf)
		if err != nil || size == 0 || buf[size-1] != '\n' {
			clear(buf)
			return nil, auth.ErrInvalid
		}
		return buf[:size-1], nil
	}
	return nil, ctx.Err()
}
