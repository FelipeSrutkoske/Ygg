package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/FelipeSrutkoske/Ygg/internal/config"
	"github.com/FelipeSrutkoske/Ygg/internal/git"
	"github.com/FelipeSrutkoske/Ygg/internal/tui"
)

var version = "0.1.0"

const (
	modulePath          = "github.com/FelipeSrutkoske/Ygg"
	moduleInstallTarget = modulePath + "@latest"
)

func currentVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		v := strings.TrimSpace(info.Main.Version)
		if v != "" && v != "(devel)" {
			return v
		}
	}
	return "v" + strings.TrimPrefix(version, "v")
}

func printHelp() {
	fmt.Print(`Ygg (Yggdrasil) — Gerenciador visual de Git no terminal

Uso:
  ygg [caminho]
  ygg [comando]
  ygg [opções]

Comandos:
  config           Verifica ou configura a chave de API de IA
  update, upgrade  Atualiza o ygg para a versão mais recente

Argumentos:
  caminho          Diretório do repositório Git (padrão: ".")

Opções:
  -h, --help       Exibe esta ajuda
  -v, --version    Exibe a versão do ygg
`)
}

func updateEnv(baseEnv []string) []string {
	out := make([]string, 0, len(baseEnv)+1)
	for _, entry := range baseEnv {
		if !strings.HasPrefix(entry, "GOPROXY=") {
			out = append(out, entry)
		}
	}
	return append(out, "GOPROXY=direct")
}

func resolveGoBinDir() (string, error) {
	if out, err := exec.Command("go", "env", "GOBIN").Output(); err == nil {
		if binDir := strings.TrimSpace(string(out)); binDir != "" {
			return binDir, nil
		}
	}
	out, err := exec.Command("go", "env", "GOPATH").Output()
	if err != nil {
		return "", fmt.Errorf("não foi possível obter GOPATH: %w", err)
	}
	for _, p := range filepath.SplitList(strings.TrimSpace(string(out))) {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			return filepath.Join(trimmed, "bin"), nil
		}
	}
	return "", fmt.Errorf("GOPATH vazio")
}

func syncLowercaseBinary(binDir string) (string, error) {
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	src := filepath.Join(binDir, "Ygg"+ext)
	dst := filepath.Join(binDir, "ygg"+ext)

	srcInfo, err := os.Stat(src)
	if err != nil {
		return "", fmt.Errorf("binário atualizado não encontrado em %s: %w", src, err)
	}
	if dstInfo, err := os.Stat(dst); err == nil && os.SameFile(srcInfo, dstInfo) {
		return dst, nil
	}

	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()

	tmpFile, err := os.CreateTemp(binDir, "ygg-update-*")
	if err != nil {
		return "", err
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := func() { _ = os.Remove(tmpPath) }

	if _, err := io.Copy(tmpFile, in); err != nil {
		_ = tmpFile.Close()
		cleanupTmp()
		return "", err
	}
	if err := tmpFile.Chmod(0o755); err != nil {
		_ = tmpFile.Close()
		cleanupTmp()
		return "", err
	}
	if err := tmpFile.Close(); err != nil {
		cleanupTmp()
		return "", err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		cleanupTmp()
		return "", err
	}
	return dst, nil
}

func runUpdate() error {
	if _, err := exec.LookPath("go"); err != nil {
		return fmt.Errorf("o Go não foi encontrado no PATH: %w\nInstale o Go (https://go.dev/dl/) para atualizar via 'go install'", err)
	}

	env := updateEnv(os.Environ())
	queryLatest := func() (string, error) {
		cmd := exec.Command("go", "list", "-m", "-f", "{{.Version}}", moduleInstallTarget)
		cmd.Env = env
		out, err := cmd.Output()
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(out)), nil
	}
	install := func(target string) error {
		cmd := exec.Command("go", "install", target)
		cmd.Env = env
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	syncBin := func() (string, error) {
		binDir, err := resolveGoBinDir()
		if err != nil {
			return "", fmt.Errorf("ygg instalado, mas falhou ao localizar diretório binário: %w", err)
		}
		dst, err := syncLowercaseBinary(binDir)
		if err != nil {
			return "", fmt.Errorf("ygg instalado, mas falhou ao atualizar executável 'ygg': %w", err)
		}
		return dst, nil
	}

	return runUpdateWith(os.Stdout, currentVersion(), queryLatest, install, syncBin)
}

func runUpdateWith(
	out io.Writer,
	current string,
	queryLatest func() (string, error),
	install func(target string) error,
	syncBin func() (string, error),
) error {
	fmt.Fprintf(out, "Versão atual: %s\n", current)
	fmt.Fprintln(out, "Buscando versão mais recente...")

	latest, err := queryLatest()
	target := moduleInstallTarget
	if err == nil && latest != "" {
		fmt.Fprintf(out, "Versão encontrada: %s\n", latest)
		if latest == current {
			fmt.Fprintf(out, "Você já está na versão mais recente (%s).\n", latest)
			return nil
		}
		fmt.Fprintf(out, "Atualizando de %s -> %s...\n", current, latest)
		target = modulePath + "@" + latest
	} else {
		fmt.Fprintf(out, "Atualizando %s (%s)...\n", current, moduleInstallTarget)
	}

	if err := install(target); err != nil {
		return fmt.Errorf("falha ao atualizar o ygg: %w", err)
	}

	dst, err := syncBin()
	if err != nil {
		return err
	}

	if latest != "" {
		fmt.Fprintf(out, "Atualização concluída! (%s -> %s) em %s\n", current, latest, dst)
	} else {
		fmt.Fprintf(out, "Atualização concluída! ygg atualizado em %s\n", dst)
	}
	return nil
}

func runConfig(in io.Reader, out io.Writer) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("erro ao carregar configuração: %w", err)
	}
	path, _ := config.ConfigPath()
	reader := bufio.NewReader(in)

	if strings.TrimSpace(cfg.AIAPIKey) != "" {
		fmt.Fprintf(out, "Chave de API atual: %s\n", config.MaskKey(cfg.AIAPIKey))
		if path != "" {
			fmt.Fprintf(out, "Arquivo de configuração: %s\n", path)
		}
		fmt.Fprint(out, "Deseja substituir a chave de API? (s/N): ")
		ans, _ := reader.ReadString('\n')
		ans = strings.ToLower(strings.TrimSpace(ans))
		if ans != "s" && ans != "sim" && ans != "y" && ans != "yes" {
			fmt.Fprintln(out, "Nenhuma alteração realizada.")
			return nil
		}
	} else {
		fmt.Fprintln(out, "Nenhuma chave de API de IA configurada.")
	}

	fmt.Fprint(out, "Cole sua chave de API: ")
	keyLine, err := reader.ReadString('\n')
	if err != nil && len(strings.TrimSpace(keyLine)) == 0 {
		return fmt.Errorf("leitura cancelada")
	}
	apiKey := strings.TrimSpace(keyLine)
	if apiKey == "" {
		return fmt.Errorf("a chave de API não pode estar vazia")
	}

	cfg.AIAPIKey = apiKey
	if err := config.Save(cfg); err != nil {
		return fmt.Errorf("erro ao salvar configuração: %w", err)
	}

	fmt.Fprintf(out, "Chave de API salva (%s)", config.MaskKey(apiKey))
	if path != "" {
		fmt.Fprintf(out, " em %s", path)
	}
	fmt.Fprintln(out, ".")
	return nil
}

func main() {
	targetDir := "."
	var hasDir bool

	for _, arg := range os.Args[1:] {
		switch arg {
		case "-h", "--help":
			printHelp()
			return
		case "-v", "--version":
			fmt.Printf("ygg %s\n", currentVersion())
			return
		case "config":
			if len(os.Args) > 2 {
				fmt.Fprintf(os.Stderr, "Uso inválido: '%s' não aceita argumentos extras.\n", arg)
				os.Exit(1)
			}
			if err := runConfig(os.Stdin, os.Stdout); err != nil {
				fmt.Fprintf(os.Stderr, "Erro: %v\n", err)
				os.Exit(1)
			}
			return
		case "update", "upgrade":
			if len(os.Args) > 2 {
				fmt.Fprintf(os.Stderr, "Uso inválido: '%s' não aceita argumentos extras.\n", arg)
				os.Exit(1)
			}
			if err := runUpdate(); err != nil {
				fmt.Fprintf(os.Stderr, "Erro: %v\n", err)
				os.Exit(1)
			}
			return
		default:
			if len(arg) > 0 && arg[0] == '-' {
				fmt.Fprintf(os.Stderr, "Opção desconhecida: %s\nUse 'ygg --help' para ver as opções disponíveis.\n", arg)
				os.Exit(1)
			}
			if hasDir {
				fmt.Fprintln(os.Stderr, "Uso inválido: informe apenas um caminho de diretório.\nUse 'ygg --help' para mais informações.")
				os.Exit(1)
			}
			targetDir = arg
			hasDir = true
		}
	}

	info, err := os.Stat(targetDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Erro ao acessar o diretório %q: %v\n", targetDir, err)
		os.Exit(1)
	}
	if !info.IsDir() {
		fmt.Fprintf(os.Stderr, "O caminho %q não é um diretório válido.\n", targetDir)
		os.Exit(1)
	}

	if err := git.CheckGitInstalled(); err != nil {
		fmt.Fprintln(os.Stderr, "Erro: o Git não foi encontrado no sistema.")
		fmt.Fprintln(os.Stderr, "Instale o Git (https://git-scm.com/downloads) e tente novamente.")
		os.Exit(1)
	}

	client := git.NewClient(targetDir)
	m := tui.NewModel(client)

	if _, err := tea.NewProgram(m).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Erro ao executar o ygg: %v\n", err)
		os.Exit(1)
	}
}
