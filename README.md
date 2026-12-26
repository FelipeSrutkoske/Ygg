# Ygg (Yggdrasil)

**Ygg** é um gerenciador visual de Git para o terminal (TUI), feito em Go, pensado para ser limpo, intuitivo e amigável tanto para iniciantes quanto para o uso diário.

## Instalar e atualizar

Com Go 1.27.3 ou superior e Make, execute na raiz do repositório

```sh
make install
ygg --version
ygg .
ygg update --check
ygg update
```

`make install` compila esta cópia e mostra a versão e o destino. Inclua `~/.local/bin` no `PATH` ou escolha outro diretório com `make install INSTALL_DIR="$HOME/bin"`.

`ygg update --check` consulta a versão publicada sem instalar. `ygg update` e `ygg upgrade` mostram a versão atual, a encontrada e o destino. Se houver uma versão mais nova, a CLI usa o Go para compilá-la em uma pasta temporária, verifica o módulo e a versão e substitui o executável em uso. Em caso de falha, a cópia anterior continua disponível. Sem uma tag, a versão do Go inclui a data e o identificador do commit.

Use `ygg ./update` para abrir um repositório chamado `update`. Se você usou `go install github.com/FelipeSrutkoske/Ygg@latest`, o Go criou `Ygg` com maiúscula. Confira `command -v ygg` antes de atualizar caso existam várias cópias.

## Uso

Execute no diretório do repositório desejado ou informe o caminho como argumento:

```bash
# Abre o repositório no diretório atual
ygg

# Abre um repositório em outro caminho
ygg /caminho/do/repositorio
```

Opções e comandos disponíveis:

- `config`: Verifica ou configura a chave de API de IA (`~/.config/ygg/config.json`)
- `update`, `upgrade`: Atualiza o `ygg` para a versão mais recente via `go install`
- `-h`, `--help`: Exibe a mensagem de ajuda
- `-v`, `--version`: Exibe a versão instalada

## Principais Funcionalidades

- **Alterações & Diff como Tela Inicial**: O Ygg abre diretamente em **[1] Alterações**, com o painel de Diff em destaque (~68% da tela), facilitando revisar código logo ao iniciar.
- **Visualizador de Diff Limpo, Colorido e de Arquivo Completo**:
  - Oculta cabeçalhos técnicos crus (`diff --git`, `index`, `--- a/`, `+++ b/`, `@@`) e exibe cabeçalhos claros (`Modificado`, `Novo arquivo`, `Preparado para commit`, `Alterações locais`, `Trecho 1/N · Linhas X–Y`).
  - **Syntax Highlighting** automático por linguagem integrado a **13 temas personalizáveis** (`T`: Ygg Charm, Catppuccin Mocha, Dracula, Tokyo Night, Nord, Gruvbox Dark, Aura Dark, Houston, One Dark, Rosé Pine, Kanagawa Wave, GitHub Dark e Monokai).
  - Alterne entre **Modo Focado** e **Arquivo Completo** (`a`) para rolar o arquivo inteiro livremente (via teclado ou rodinha do mouse) e pular entre mudanças com `n`/`N`.
  - Tela cheia (`Enter` / `d`) alternando entre **Lado a Lado** e **Unificado** (`l`).
- **Resolvedor Interativo de Conflitos Bloco-a-Bloco**: Pressione `Enter` em qualquer arquivo com conflito para abrir o resolvedor guiado sem marcadores `<<<<<<<` crus, comparando **Sua versão** vs **Versão recebida** lado a lado, permitindo escolher bloco a bloco (`1` Sua, `2` Recebida, `3` Ambas, `u` Desfazer) com preview do resultado antes de salvar.
- **Branches (`2`)**: Liste branches locais e remotas, veja indicadores de *upstream* e *ahead/behind*, crie novas branches, troque de branch (com opção automática de *Stash + Trocar* quando houver alterações pendentes), renomeie, faça merge, rebase e delete branches com segurança.
- **Histórico de Commits (`3`)**: Navegue pelos commits da branch atual (ou da branch selecionada), inspecione o diff completo ou por arquivo de cada commit e execute *revert* ou *cherry-pick* com confirmação.
- **Stashes (`4`)**: Guarde alterações temporárias, visualize o diff de cada stash e aplique (`apply` / `pop`) ou descarte (`drop`).
- **Filtro rápido (`/`) e Suporte a Mouse**: Filtre branches, arquivos, commits ou stashes em tempo real e use a rodinha do mouse para rolar diffs e listas.
- **Preview de comandos Git & Sincronização remota**: Veja no rodapé o comando `git` exato executado e sincronize com `f` (`fetch`), `p` (`pull`) e `P` (`push`).

## Atalhos de Teclado

### Globais

| Atalho | Ação |
| --- | --- |
| `Tab` / `1` / `2` / `3` / `4` | Alternar entre **Alterações**, **Branch**, **Histórico** e **Stashes** |
| `↑` / `k` e `↓` / `j` | Navegar pelos itens da lista (ou usar rodinha do mouse) |
| `g` / `Home` e `G` / `End` | Ir para o início ou fim da lista |
| `K` / `PgUp` / `Ctrl+U` e `J` / `PgDn` / `Ctrl+D` | Rolar o painel direito (diff ou commits) |
| `a` | Alternar diff entre **Focado** e **Arquivo Completo** |
| `T` | Abrir seletor de **Temas** com pré-visualização ao vivo |
| `/` | Filtrar itens da aba atual (`Enter` fixa o filtro, `Esc` limpa) |
| `f` | Executar `git fetch --prune` |
| `p` | Executar `git pull` |
| `P` | Executar `git push` (configura `-u origin <branch>` se necessário) |
| `R` / `F5` / `Ctrl+R` | Atualizar informações do repositório (também atualiza automaticamente) |
| `Ctrl+K` | Configurar ou trocar a chave de API de IA |
| `h` / `?` | Exibir / ocultar guia de atalhos |
| `q` / `Ctrl+C` | Sair do Ygg |

### Aba Alterações & Conflitos (`1`)

| Atalho | Ação |
| --- | --- |
| `Espaço` / `s` | Adicionar ou remover arquivo do *stage* (*Stage / Unstage*) |
| `Shift+Espaço` / `S` | Alternar *stage*/*unstage* de todas as alterações (`git add -A` / `git reset HEAD`) |
| `Enter` / `d` | Abrir visualizador de diff em tela cheia (ou **Resolvedor de Conflitos** em arquivos conflitados) |
| `a` | Alternar entre **Focado** e **Arquivo Completo** |
| `c` | Abrir modal de commit |
| `z` | Guardar (*Stash*) ou abrir aba de stashes |
| `x` | Descartar alterações do arquivo (com confirmação) |
| `e` | Abrir arquivo no `$EDITOR` |

### Aba Branch (`2`)

| Atalho | Ação |
| --- | --- |
| `Enter` | Trocar para a branch selecionada |
| `r` | Mostrar / ocultar branches remotas |
| `n` | Criar nova branch |
| `M` / `F2` | Renomear branch local |
| `d` | Deletar branch selecionada |
| `m` | Fazer merge da branch selecionada na branch atual |
| `B` | Fazer rebase da branch atual sobre a selecionada |

### Aba Histórico (`3`)

| Atalho | Ação |
| --- | --- |
| `Enter` / `d` | Abrir diff completo do commit em tela cheia |
| `←` / `→` | Inspecionar arquivo específico do commit |
| `a` | Alternar arquivo selecionado do commit entre **Focado** e **Arquivo Completo** |
| `v` | Reverter commit selecionado (`git revert --no-edit`, com confirmação) |
| `y` | Aplicar commit na branch atual (`git cherry-pick`, com confirmação) |
| `b` | Alternar histórico entre `HEAD` atual e a branch selecionada na aba `2` |

### Visualizador de Diff em Tela Cheia (`Enter` / `d`)

| Atalho | Ação |
| --- | --- |
| `l` | Alternar entre modo **Lado a Lado** e **Unificado** |
| `a` | Alternar entre **Focado** e **Arquivo Completo** |
| `n` / `N` | Ir para o próximo trecho (ou próxima alteração no modo Arquivo Completo) |
| `j` / `k` e `J` / `K` | Rolar linha a linha ou meia página (ou usar rodinha do mouse) |
| `[` / `]` | Ir para o arquivo, commit ou stash anterior / próximo |
| `Espaço` / `s` | Fazer *Stage / Unstage* do trecho atual (modo Focado) |
| `S` | Fazer *Stage / Unstage* do arquivo inteiro |
| `e` | Abrir arquivo atual no `$EDITOR` |
| `Esc` / `q` / `Enter` | Fechar visualizador |

### Resolvedor Interativo de Conflitos (`Enter` no arquivo conflitado)

| Atalho | Ação |
| --- | --- |
| `1` | Escolher **Sua versão** neste bloco |
| `2` | Escolher **Versão recebida** neste bloco |
| `3` | Manter **Ambas as versões** neste bloco |
| `u` | Desfazer escolha do bloco atual |
| `n` / `N` (ou `Tab`) | Avançar / voltar entre blocos de conflito |
| `A` / `T` | Marcar todos os blocos como Sua (`A`) ou Recebida (`T`) |
| `Enter` / `s` | Salvar arquivo resolvido e marcar como pronto (`git add`) |
| `e` | Abrir arquivo conflitado no `$EDITOR` |
| `Esc` / `q` | Voltar sem salvar |

## Estrutura do Projeto

```text
.
├── main.go              # Ponto de entrada e parsing de flags/argumentos
├── internal/
│   ├── selfupdate/      # Consulta e instalação da CLI
│   ├── git/             # Cliente Git via os/exec e parsers de status/diff
│   └── tui/             # Interface terminal em Bubble Tea v2 e Lip Gloss v2
├── go.mod
└── README.md
```

## Contribuição

Contribuições são bem-vindas. Para colaborar:

1. Faça um fork do repositório.
2. Crie uma branch para sua alteração (`git checkout -b minha-alteracao`).
3. Execute os testes antes de abrir o Pull Request:

```bash
go test -race ./...
go vet ./...
```

4. Abra um Pull Request descrevendo o problema resolvido ou a melhoria proposta.

## Privacidade e Uso de IA

Ao usar a geração de mensagem de commit com IA (`Ctrl+G`), o `git diff --cached` das alterações preparadas é enviado para os servidores da NVIDIA (`integrate.api.nvidia.com`). **Não utilize esta funcionalidade em repositórios com segredos expostos no diff ou sob NDA estrito.**

## Créditos e Licenças dos Temas

O realce de sintaxe é feito localmente com [Chroma](https://github.com/alecthomas/chroma) (licença MIT). Os esquemas de cores integrados utilizam paletas open-source sob licença MIT: **Catppuccin Mocha**, **Dracula**, **Tokyo Night**, **Nord**, **Gruvbox Dark**, **Aura Dark** (Dalton Menezes), **Houston** (Astro), **One Dark**, **Rosé Pine**, **Kanagawa Wave**, **GitHub Dark** e **Monokai**.

