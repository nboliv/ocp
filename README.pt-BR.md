# ocp — OpenCode Profile manager

> 🇬🇧 [Read in English](README.md) — a CLI e as mensagens do `ocp` são em inglês;
> este documento é a versão em português da documentação.

`ocp` gerencia **múltiplos perfis isolados do [OpenCode](https://opencode.ai)**:
cada contexto de trabalho (backend, frontend, testar um plugin novo) ganha seu
próprio conjunto de agentes, skills, comandos, plugins e `opencode.json` — e
**só enxerga o que é dele**.

## O problema

O OpenCode acumula configuração global em vários lugares ao mesmo tempo:
`~/.config/opencode`, `~/.opencode`, as skills do Claude Code em `~/.claude`, e
tudo que os plugins instalados globalmente registram. Quando você quer testar um
plugin novo sem que ele interaja com os que já estão lá, não há um botão de
"instalação limpa".

E o caminho que parece óbvio não funciona: `OPENCODE_CONFIG_DIR` **acrescenta**
um diretório de configuração, não substitui o global. Apontando a variável para
um diretório vazio, os 26 agentes globais continuam carregando.

O `ocp` resolve isso montando um `$HOME` sombra por perfil — os detalhes estão em
[Como o isolamento funciona](docs/isolation.md). O efeito prático:

```console
$ opencode debug skill | jq length          # instalação global
24

$ ocp open novo-perfil debug skill | jq length   # perfil isolado
1
```

Além disso, os perfis vivem em um diretório só, o autocomplete do shell os
descobre sozinho, e você nunca mais edita o `.zshrc` para trocar de contexto.

```console
$ ocp list
* backend
  frontend
  teste-plugin-x

$ ocp open backend       # abre o opencode isolado no perfil backend
$ ocp                    # menu interativo
```

Por padrão os perfis compartilham a sua conta e o seu histórico: trocar de perfil
muda a configuração, não o login. Quando você precisa de contas separadas de
verdade — trabalho e pessoal na mesma máquina —, um perfil pode pedir
[dados isolados](docs/isolation.md#isolated-data-one-account-per-profile).

## Instalação

Requer **Go 1.26.10**, o patch atual da linha 1.26. O módulo declara
`go 1.26.10`, então um Go local mais antigo baixa essa toolchain
automaticamente quando `GOTOOLCHAIN` é `auto` (o padrão). O build usa
`CGO_ENABLED=0`, sem dependências de C.

macOS e Linux são suportados, em `amd64` e `arm64`. **Windows não é suportado**:
o launcher, o HOME sombra e os artefatos de release são gerados somente para
`darwin` e `linux`.

### Via `go install`

```bash
go install github.com/nboliv/ocp/cmd/ocp@latest
```

O binário vai para `$(go env GOPATH)/bin` — garanta que esse diretório está no `PATH`.

### A partir do tarball de release

A [página de releases](https://github.com/nboliv/ocp/releases) traz um tarball
por plataforma e um `SHA256SUMS` ao lado. Escolha o seu `os` e `arch`
(`darwin`/`linux`, `amd64`/`arm64`), confira o checksum e instale:

```bash
version=v0.1.0
asset=ocp-$version-darwin-arm64.tar.gz
base=https://github.com/nboliv/ocp/releases/download/$version

curl -LO "$base/$asset"
curl -LO "$base/SHA256SUMS"
grep "$asset" SHA256SUMS | shasum -a 256 -c -   # sha256sum -c - no Linux
tar -xzf "$asset"
install -m 0755 ocp ~/.local/bin/ocp
```

Cada tarball leva o binário, o `LICENSE` e o `README.md`. Conferir o checksum
antes do `tar` importa: o arquivo é o que vai parar no seu `PATH`.

### Build local (macOS e Linux)

```bash
git clone https://github.com/nboliv/ocp.git
cd ocp
make build
make install                  # copia para ~/.local/bin
```

Para instalar em outro lugar:

```bash
make install PREFIX=/usr/local/bin
```

Confira se o destino está no `PATH`:

```bash
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc   # ou ~/.bashrc
```

## Autocomplete

O `ocp` usa [Cobra](https://github.com/spf13/cobra), então os scripts de completion
são gerados pelo próprio binário (não há arquivo `_ocp` para manter à mão):

```bash
# zsh
echo 'source <(ocp completion zsh)' >> ~/.zshrc

# bash
echo 'source <(ocp completion bash)' >> ~/.bashrc
```

Recarregue o shell (`exec $SHELL`) e o `TAB` completa os comandos; depois de
`open` ele também sugere os perfis existentes, lidos do disco em tempo real:

```console
$ ocp open <TAB>
backend  backoffice  frontend

$ ocp path back<TAB>
backend  backoffice
```

No zsh, se o completion não aparecer, garanta que `compinit` roda no seu `.zshrc`:

```bash
autoload -Uz compinit && compinit
```

No bash, o script gerado pelo Cobra depende do pacote **bash-completion** (ele usa
`_get_comp_words_by_ref`). O macOS não traz esse pacote e ainda vem com bash 3.2:

```bash
brew install bash-completion@2
echo '[[ -r "$(brew --prefix)/etc/profile.d/bash_completion.sh" ]] && \
  . "$(brew --prefix)/etc/profile.d/bash_completion.sh"' >> ~/.bashrc
```

Na maioria das distribuições Linux o pacote já está instalado.


## Comandos

O primeiro token é sempre um comando; o nome do perfil é argumento do `open`.
Esta tabela é a superfície completa; [o detalhe de cada comando](docs/commands.md)
tem página própria.

| Comando | O que faz |
| --- | --- |
| `ocp` | Abre o perfil do [vínculo do projeto](docs/project-binding.md), ou escolhe um interativamente |
| `ocp open <perfil> [args...]` | Abre o `opencode` com esse perfil, repassando `args` |
| `ocp open --shared <perfil>` | Abre sem isolamento: soma o perfil à config global |
| `ocp open --strict <perfil>` | Abre em [modo estrito](docs/isolation.md#strict-mode-closing-the-gap), ignorando o que vem do `cwd` |
| `ocp list` | Lista os perfis disponíveis (`*` marca o último usado) |
| `ocp show <perfil>` | Mostra caminhos, modo de dados, agente padrão e contagens |
| `ocp doctor` | Diagnostica a instalação e os perfis |
| `ocp bind [perfil]` | [Amarra](docs/project-binding.md) o diretório atual a um perfil (`--rm` desfaz) |
| `ocp new <perfil> --engine v1` (ou `v2`) | Cria um perfil para a versão escolhida (padrão: V1) |
| `ocp import <perfil> --engine v1` (ou `v2`) | Cria um perfil a partir da config global do OpenCode |
| `ocp clone <origem> <novo> [--engine v1]` (ou `v2`) | Copia um perfil e herda seu engine, salvo se substituído |
| `ocp mv <antigo> <novo>` | Renomeia um perfil, levando dados e agente junto |
| `ocp rm <perfil>...` | Apaga perfis inteiros (`-f` pula a confirmação) |
| `ocp clear <perfil>` | Esvazia as configurações do perfil, mantendo o perfil |
| `ocp cleanup` | Apaga HOMEs sombra e dados isolados deixados por perfis removidos (`-f` pula a confirmação) |
| `ocp exec <perfil> -- <cmd>` | Roda um comando com o HOME sombra do perfil ([para quê](docs/isolation.md#skills-installed-with-npx-skills)) |
| `ocp activate -- <cmd> [args...]` | Roda um comando com o perfil efetivo do projeto |
| `ocp install` | Instala o launcher transparente `opencode` |
| `ocp agents <perfil>` | Lista os agentes do perfil com sua `description:` |
| `ocp skills <perfil>` | Lista as skills do perfil com sua `description:` |
| `ocp skills add <perfil> <nome> [--from <caminho>]` | Copia uma skill global para o perfil |
| `ocp commands <perfil>` | Lista os comandos do perfil com sua `description:` |
| `ocp plugins <perfil>` | Lista os plugins (`.js`/`.ts`) do perfil |
| `ocp agents rm <perfil> [nome...]` | Remove agentes do perfil (`-f` pula a confirmação) |
| `ocp skills rm <perfil> [nome...]` | Remove skills do perfil (`-f` pula a confirmação) |
| `ocp commands rm <perfil> [nome...]` | Remove comandos do perfil (`-f` pula a confirmação) |
| `ocp plugins rm <perfil> [nome...]` | Remove plugins do perfil (`-f` pula a confirmação) |
| `ocp current` | Mostra o último perfil usado |
| `ocp path <perfil>` | Mostra o caminho absoluto do perfil |
| `ocp completion [bash\|zsh\|fish\|powershell]` | Gera o script de autocomplete |
| `ocp -h`, `ocp --help`, `ocp help` | Ajuda |

Todo comando de leitura (`list`, `show`, `doctor`, `agents`, `skills`,
`commands`, `plugins`) aceita `--json`. A saída legível é feita para os olhos e
muda quando melhora; o JSON é o contrato com scripts e statuslines:

```console
$ ocp show backend --json | jq -r .default_agent
backend

$ ocp list --json | jq -r '.profiles[] | select(.strict) | .name'
revisao

$ ocp doctor --json | jq '.errors'
0
```

`ocp rm`, `ocp clear` e `ocp <tipo> rm` aceitam `--dry-run`, que lista o que
seria apagado sem apagar nada — é a forma de conferir em script, onde não há
confirmação interativa.

Erros vão para o **stderr** com código de saída diferente de zero. Quando o perfil
não existe, o `ocp` lista os disponíveis como sugestão:

```console
$ ocp open bakend
ocp: profile "bakend" not found in /Users/voce/.config/opencode-profiles
available profiles:
  backend
  frontend
$ echo $?
1
```

## Documentação

Esta página é o começo. Os detalhes ficam em `docs/` (em inglês, por enquanto):

| Documento | O que cobre |
| --- | --- |
| [Isolamento](docs/isolation.md) | o HOME sombra, dados isolados, a brecha do diretório de trabalho, modo estrito, `--shared`, o processo e o título da janela |
| [Perfis](docs/profiles.md) | a estrutura do perfil, o motor V1/V2, `.ocp-bin`, `ocp mv`, `ocp clone`, importar e remover conteúdo |
| [Vínculo de projeto](docs/project-binding.md) | `.ocp`, a ordem de seleção, `OCP_PROFILE` |
| [Comandos](docs/commands.md) | o que cada comando faz além da tabela: repassar argumentos, `ocp show`, `doctor`, `install`, `cleanup` |
| [Variáveis de ambiente](docs/environment.md) | todas as variáveis que o `ocp` lê ou escreve |

## Desenvolvimento

```bash
make help        # lista os alvos
make build       # compila ./ocp
make test        # go test ./...
make lint        # gofmt -l + go vet
make release     # binários para darwin/linux em amd64/arm64 (dist/)
```

O build não chama nada de fora: a leitura de frontmatter, a listagem de
diretórios e a substituição de texto são feitas em Go puro, sem `grep`, `sed` ou
`find`. A lista de dependências Go é curta — `cobra`, `huh` e `yaml.v3`
diretamente, mais o que elas trazem (`go.mod` tem a lista completa).

Veja [CONTRIBUTING.md](CONTRIBUTING.md) para o fluxo de contribuição e
[SECURITY.md](SECURITY.md) para reportar uma vulnerabilidade. O código, os
comentários e a CLI são em inglês; esta documentação é a versão em português.

## Segurança

O `ocp` mexe em diretórios de configuração e, nos perfis com dados isolados, em
credenciais do OpenCode. Duas propriedades valem ser conhecidas:

- Os HOMEs sombra e os diretórios de dados isolados são criados com `0700`, e o
  `auth.json` mantém a permissão da origem (`0600`) quando copiado.
- Apagar um perfil apaga os dados isolados dele. O `ocp rm` diz isso com todas
  as letras na confirmação, e o `--dry-run` mostra sem apagar nada.

## Licença

MIT — veja [LICENSE](LICENSE).

O binário distribuído usa módulos de terceiros, todos com licenças permissivas:
[cobra](https://github.com/spf13/cobra) (Apache-2.0),
[huh](https://charm.land/huh) (MIT),
[pflag](https://github.com/spf13/pflag) (BSD-3-Clause) e
[yaml.v3](https://gopkg.in/yaml.v3) (MIT e Apache-2.0). Os módulos indiretos — a
pilha Bubble Tea/Lip Gloss que o `huh` usa (MIT), `golang.org/x/sys` e
`golang.org/x/sync` (BSD-3-Clause) — estão no `go.mod`, e os textos das licenças
acompanham o código no cache de módulos do Go.
