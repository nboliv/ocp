# ocp — OpenCode Profile manager

`ocp` gerencia **múltiplos perfis de configuração do [OpenCode](https://opencode.ai)**:
cada contexto de trabalho (backend, frontend, estudos, cliente X) ganha seu próprio
conjunto de agentes, skills, plugins e `opencode.json`, e você troca entre eles com
um comando.

## O problema

O OpenCode carrega sua configuração global de um único diretório. Se você quer um
agente e um conjunto de skills para o trabalho de backend e outro completamente
diferente para o frontend, sobram três opções ruins:

- misturar tudo no mesmo diretório e conviver com agentes irrelevantes;
- manter várias pastas e ficar exportando `OPENCODE_CONFIG_DIR` na mão;
- colecionar aliases e `export`s no `.zshrc`/`.bashrc`, editando o arquivo a cada
  perfil novo.

O `ocp` resolve isso: os perfis vivem em um diretório só, `ocp <perfil>` monta o
ambiente e abre o OpenCode, e o autocomplete do shell descobre os perfis sozinho —
sem tocar no seu arquivo de configuração de shell nunca mais.

```console
$ ocp list
* backend
  frontend
  estudos

$ ocp backend            # abre o opencode com o perfil backend
$ ocp                    # menu interativo
```

## Instalação

Requer **Go 1.22+** (o build usa `CGO_ENABLED=0`, sem dependências de C).

### Via `go install`

```bash
go install github.com/nboliv/ocp/cmd/ocp@latest
```

O binário vai para `$(go env GOPATH)/bin` — garanta que esse diretório está no `PATH`.

> Este módulo ainda não foi publicado em um remoto público. Enquanto isso, use o
> build local abaixo (ou ajuste o caminho do módulo para o seu usuário do GitHub
> antes de publicar).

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

> **macOS 26+**: o linker do Go 1.22 não emite `LC_UUID` e o `dyld` recusa o
> binário resultante. Por isso o `go.mod` fixa `toolchain go1.25.7` — o Go baixa
> essa versão automaticamente na primeira compilação.

## Autocomplete

O `ocp` usa [Cobra](https://github.com/spf13/cobra), então os scripts de completion
são gerados pelo próprio binário (não há arquivo `_ocp` para manter à mão):

```bash
# zsh
echo 'source <(ocp completion zsh)' >> ~/.zshrc

# bash
echo 'source <(ocp completion bash)' >> ~/.bashrc
```

Recarregue o shell (`exec $SHELL`) e o `TAB` passa a sugerir subcomandos **e** os
perfis existentes, lidos do disco em tempo real:

```console
$ ocp <TAB>
agents  clone  completion  current  list  new  path  plugins  skills   backend  backoffice  frontend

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

| Comando | O que faz |
| --- | --- |
| `ocp` | Escolhe um perfil interativamente e abre o `opencode` |
| `ocp <perfil> [args...]` | Abre o `opencode` com esse perfil, repassando `args` |
| `ocp list` | Lista os perfis disponíveis (`*` marca o último usado) |
| `ocp new <perfil>` | Cria a estrutura de um novo perfil |
| `ocp clone <origem> <novo>` | Copia um perfil inteiro, renomeando o agente principal |
| `ocp agents <perfil>` | Lista os agentes do perfil com sua `description:` |
| `ocp skills <perfil>` | Lista as skills do perfil com sua `description:` |
| `ocp plugins <perfil>` | Lista os plugins (`.js`/`.ts`) do perfil |
| `ocp current` | Mostra o último perfil usado |
| `ocp path <perfil>` | Mostra o caminho absoluto do perfil |
| `ocp completion [bash\|zsh]` | Gera o script de autocomplete |
| `ocp -h`, `ocp --help`, `ocp help` | Ajuda |

Erros vão para o **stderr** com código de saída diferente de zero. Quando o perfil
não existe, o `ocp` lista os disponíveis como sugestão:

```console
$ ocp bakend
ocp: perfil "bakend" não encontrado em /Users/voce/.config/opencode-profiles
perfis disponíveis:
  backend
  frontend
$ echo $?
1
```

### Repassando argumentos ao OpenCode

Tudo depois do nome do perfil vai direto para o `opencode`, sem o `ocp` interpretar:

```bash
ocp backend run "explique o módulo de billing"
ocp backend --model anthropic/claude-opus-5
```

### `ocp clone`

Clonar copia a árvore inteira do perfil e ainda:

1. renomeia `agent/<origem>.md` para `agent/<novo>.md`;
2. atualiza o campo `name:` do frontmatter desse agente;
3. atualiza `default_agent` no `opencode.json`.

```console
$ ocp clone backend backend-v2
perfil "backend-v2" clonado de "backend" em /Users/voce/.config/opencode-profiles/backend-v2
```

O resto do frontmatter (`description`, `mode`, `tools`…) e as demais chaves do
`opencode.json` são preservados.

## Estrutura de um perfil

Os perfis ficam em `$OCP_PROFILES_DIR` (padrão `~/.config/opencode-profiles/`):

```
~/.config/opencode-profiles/
├── .current                     # último perfil usado (gerenciado pelo ocp)
├── backend/
│   ├── opencode.json
│   ├── agent/
│   │   ├── backend.md           # agente principal
│   │   └── revisor.md
│   ├── skills/
│   │   ├── deploy/
│   │   │   └── SKILL.md
│   │   └── migrar-db/
│   │       └── SKILL.md
│   └── plugin/
│       └── hooks.ts
└── frontend/
    └── ...
```

`ocp new backend` gera:

```jsonc
// backend/opencode.json
{
  "$schema": "https://opencode.ai/config.json",
  "default_agent": "backend"
}
```

```markdown
<!-- backend/agent/backend.md -->
---
name: backend
description: Agente principal do perfil backend
mode: primary
---

# backend

Descreva aqui o comportamento do agente deste perfil: contexto do projeto,
convenções, ferramentas preferidas e o que ele deve ou não fazer.
```

Skills seguem o mesmo formato, com o frontmatter no `SKILL.md`:

```markdown
<!-- backend/skills/deploy/SKILL.md -->
---
name: deploy
description: Publica a aplicação no ambiente de produção
---

Passos do deploy...
```

As colunas de `ocp agents`/`ocp skills` vêm justamente desse `description:`.
Arquivos sem frontmatter não quebram a listagem — aparecem como
`(sem description)`.

## Como o `OPENCODE_CONFIG_DIR` funciona

Ativar um perfil é simplesmente rodar o `opencode` com
`OPENCODE_CONFIG_DIR` apontando para o diretório do perfil. É o próprio OpenCode
que, a partir daí, carrega `opencode.json`, `agent/`, `skills/` e `plugin/` de lá:

```bash
OPENCODE_CONFIG_DIR=~/.config/opencode-profiles/backend opencode
```

O `ocp` monta esse ambiente e **substitui o próprio processo** pelo `opencode`
(`syscall.Exec`), então sinais, `stdin`/`stdout` e o código de saída se comportam
como se você tivesse chamado o `opencode` diretamente — o `ocp` não fica no meio do
caminho. Se o `exec` falhar por algum motivo, há um fallback via `os/exec` que
propaga o código de saída.

A precedência de configuração do OpenCode (global → projeto → variáveis de
ambiente) está documentada em <https://opencode.ai/docs/config/>. O `ocp` mexe
apenas na camada apontada por `OPENCODE_CONFIG_DIR`; a configuração por projeto
(`opencode.json` ou `.opencode/` na raiz do repositório) continua valendo por
cima.

### O que um perfil *não* isola

Um perfil **acrescenta e sobrescreve** uma camada de configuração — ele não
transforma o OpenCode numa instalação limpa. Na prática, verificado com
`opencode agent list`:

```console
$ ocp backend agent list | grep -E '^\S+ \('
...
backend (primary)      # <- só aparece no perfil backend
revisor (all)          # <- idem

$ ocp frontend agent list | grep -E '^\S+ \('
...
frontend (primary)     # <- só aparece no perfil frontend
```

Mas agentes e skills registrados por **plugins instalados globalmente** (os
listados em `~/.config/opencode/opencode.json`, por exemplo) continuam
aparecendo em todos os perfis, mesmo com `OPENCODE_CONFIG_DIR` apontando para um
diretório vazio. Se você precisa de isolamento total, `opencode --pure` ignora
plugins externos.

## Variáveis de ambiente

| Variável | Padrão | Para que serve |
| --- | --- | --- |
| `OCP_PROFILES_DIR` | `~/.config/opencode-profiles` | Onde ficam os perfis (aceita `~`) |
| `OCP_OPENCODE_BIN` | `opencode` | Binário a executar (útil para testar ou usar um build alternativo) |
| `OPENCODE_CONFIG_DIR` | — | Definida **pelo** `ocp` ao abrir um perfil |

## Desenvolvimento

```bash
make help        # lista os alvos
make build       # compila ./ocp
make test        # go test ./...
make lint        # gofmt -l + go vet
make release     # binários para darwin/linux em amd64/arm64 (dist/)
```

O projeto não tem dependências além de `cobra` e `yaml.v3`: a leitura de
frontmatter, a listagem de diretórios e a substituição de texto são feitas em Go
puro, sem chamar `grep`, `sed` ou `find`.

## Licença

MIT — veja [LICENSE](LICENSE).
