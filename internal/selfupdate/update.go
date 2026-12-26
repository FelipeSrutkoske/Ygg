// Package selfupdate installs a pinned Go version beside the running executable.
package selfupdate

import (
	"context"
	"debug/buildinfo"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const (
	modulePath  = "github.com/FelipeSrutkoske/Ygg"
	commandPath = modulePath
)

// Version returns the same tag or pseudo-version used by go list, including
// the commit of a local build when the Go toolchain records it.
func Version() string {
	if info, ok := debug.ReadBuildInfo(); ok && semver.IsValid(info.Main.Version) {
		return info.Main.Version
	}
	return "devel"
}

func Run(out, stderr io.Writer, check bool) error {
	dst, err := os.Executable()
	if err != nil {
		return err
	}
	dst, err = filepath.EvalSymlinks(dst)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return update(ctx, out, stderr, Version(), dst, check)
}

func update(ctx context.Context, out, stderr io.Writer, current, dst string, check bool) error {
	fmt.Fprintf(out, "Versão atual: %s\nBuscando versão mais recente...\n", current)
	goPath, err := exec.LookPath("go")
	if err != nil {
		return fmt.Errorf("Go não encontrado no PATH. Instale o Go para atualizar: %w", err)
	}
	// Keep the caller's go.mod, go.work and installation directory out of
	// the resolution. Respect explicit proxy settings (including offline tests).
	work, err := os.MkdirTemp("", "ygg-query-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	command := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, goPath, args...)
		cmd.Dir, cmd.Stderr = work, stderr
		cmd.Env = append(os.Environ(), "GOWORK=off", "GO111MODULE=on", "GOFLAGS=",
			"GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH, "GIT_TERMINAL_PROMPT=0")
		if os.Getenv("GOPROXY") == "" {
			cmd.Env = append(cmd.Env, "GOPROXY=direct")
		}
		return cmd
	}
	raw, err := command("list", "-m", "-f", "{{.Version}}", modulePath+"@latest").Output()
	if err != nil {
		return fmt.Errorf("falha ao consultar %s: %w", modulePath, err)
	}
	latest := strings.TrimSpace(string(raw))
	if !semver.IsValid(latest) {
		return fmt.Errorf("o Go retornou uma versão inválida para %s", modulePath)
	}
	fmt.Fprintf(out, "Versão encontrada: %s\n", latest)
	switch semver.Compare(current, latest) {
	case 0:
		fmt.Fprintf(out, "Você já está na versão mais recente (%s).\n", current)
		return nil
	case 1:
		fmt.Fprintln(out, "A versão local é mais recente. Executável mantido.")
		return nil
	}
	if check {
		fmt.Fprintf(out, "Atualização disponível: %s -> %s. Execute 'ygg update'.\n", current, latest)
		return nil
	}

	// Build on the destination filesystem. Only replace the working binary
	// once the new command and module version have been verified.
	stage, err := os.MkdirTemp(filepath.Dir(dst), ".ygg-update-*")
	if err != nil {
		return fmt.Errorf("sem acesso ao diretório de instalação de %s: %w", dst, err)
	}
	defer os.RemoveAll(stage)
	target := commandPath + "@" + latest
	fmt.Fprintf(out, "Atualizando de %s -> %s...\nInstalando %s\nDestino: %s\n", current, latest, target, dst)
	install := command("install", "-trimpath", target)
	install.Env = append(install.Env, "GOBIN="+stage)
	install.Stdout = out
	if err := install.Run(); err != nil {
		return fmt.Errorf("falha ao instalar %s: %w", target, err)
	}
	src := filepath.Join(stage, filepath.Base(commandPath))
	if runtime.GOOS == "windows" {
		src += ".exe"
	}
	fmt.Fprintln(out, "Verificando o executável...")
	info, err := buildinfo.ReadFile(src)
	if err != nil {
		return fmt.Errorf("executável inválido: %w", err)
	}
	if info.Path != commandPath || info.Main.Path != modulePath || info.Main.Version != latest {
		return fmt.Errorf("o executável não corresponde a %s", target)
	}
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("falha ao substituir %s: %w", dst, err)
	}
	fmt.Fprintf(out, "Atualização concluída! (%s -> %s) em %s\n", current, latest, dst)
	return nil
}

const Help = "  ygg update [--check]  Atualizar ou só consultar a versão (alias: upgrade)\n  ygg -v, --version    Exibir a versão"

// Handle dispatches maintenance commands before any TUI or project discovery.
func Handle(args []string, out, stderr io.Writer) (bool, int) {
	if len(args) == 0 {
		return false, 0
	}
	switch args[0] {
	case "-v", "-version", "--version":
		if len(args) == 1 {
			fmt.Fprintln(out, "ygg", Version())
			return true, 0
		}
	case "update", "upgrade":
		if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
			fmt.Fprintln(out, Help)
			return true, 0
		}
		if len(args) == 1 || len(args) == 2 && args[1] == "--check" {
			if err := Run(out, stderr, len(args) == 2); err != nil {
				fmt.Fprintln(stderr, "ygg:", err)
				return true, 1
			}
			return true, 0
		}
	default:
		return false, 0
	}
	fmt.Fprintln(stderr, "Uso:\n"+Help)
	return true, 2
}
