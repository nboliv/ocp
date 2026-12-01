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
[Como o isolamento funciona](#como-o-isolamento-funciona). O efeito prático:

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
[dados isolados](#dados-isolados-uma-conta-por-perfil).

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

| Comando | O que faz |
| --- | --- |
| `ocp` | Abre o perfil do [vínculo do projeto](#vínculo-de-projeto), ou escolhe um interativamente |
| `ocp open <perfil> [args...]` | Abre o `opencode` com esse perfil, repassando `args` |
| `ocp open --shared <perfil>` | Abre sem isolamento: soma o perfil à config global |
| `ocp open --strict <perfil>` | Abre em [modo estrito](#o-modo-estrito-fechando-a-brecha), ignorando o que vem do `cwd` |
| `ocp list` | Lista os perfis disponíveis (`*` marca o último usado) |
| `ocp show <perfil>` | Mostra caminhos, modo de dados, agente padrão e contagens |
| `ocp doctor` | Diagnostica a instalação e os perfis |
| `ocp bind [perfil]` | [Amarra](#vínculo-de-projeto) o diretório atual a um perfil (`--rm` desfaz) |
| `ocp new <perfil> --engine v1` (ou `v2`) | Cria um perfil para a versão escolhida (padrão: V1) |
| `ocp import <perfil> --engine v1` (ou `v2`) | Cria um perfil a partir da config global do OpenCode |
| `ocp clone <origem> <novo> [--engine v1]` (ou `v2`) | Copia um perfil e herda seu engine, salvo se substituído |
| `ocp mv <antigo> <novo>` | Renomeia um perfil, levando dados e agente junto |
| `ocp rm <perfil>...` | Apaga perfis inteiros (`-f` pula a confirmação) |
| `ocp clear <perfil>` | Esvazia as configurações do perfil, mantendo o perfil |
| `ocp cleanup` | Apaga HOMEs sombra e dados isolados deixados por perfis removidos (`-f` pula a confirmação) |
| `ocp exec <perfil> -- <cmd>` | Roda um comando com o HOME sombra do perfil ([para quê](#skills-instaladas-com-npx-skills)) |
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
| `ocp completion [bash\|zsh]` | Gera o script de autocomplete |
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

### Repassando argumentos ao OpenCode

Tudo depois do nome do perfil vai direto para o `opencode`, sem o `ocp`
interpretar — por isso é o `open` que recebe esses argumentos:

```bash
ocp open backend run "explique o módulo de billing"
ocp open backend --model anthropic/claude-opus-5
```

### Vínculo de projeto

O "perfil atual" (`.current`) é um estado global: duas abas em projetos
diferentes disputam o mesmo registro, e quem abriu por último decide o que o
`ocp` sem argumentos vai fazer. Um arquivo `.ocp` na raiz do projeto amarra o
perfil ao **lugar onde se trabalha**, não ao relógio:

```console
$ cd ~/projetos/api
$ ocp bind backend
/Users/voce/projetos/api bound to profile "backend" (/Users/voce/projetos/api/.ocp)

$ cd src/billing
$ ocp                      # sem menu, sem ambiguidade
ocp: profile "backend" (binding in /Users/voce/projetos/api/.ocp)
```

A busca sobe do diretório atual e para na raiz do repositório, então o `.ocp` da
raiz vale para o projeto inteiro. Versione-o para combinar o perfil com o time,
ou coloque-o no `.gitignore` para mantê-lo só seu.

A ordem completa de escolha, quando o comando não traz um nome:

1. o `.ocp` do projeto;
2. a variável `OCP_PROFILE`;
3. o menu interativo, com o último perfil usado como padrão.

Um vínculo apontando para um perfil que não existe mais vira erro explícito — no
launch e no `ocp doctor` — em vez de cair no menu silenciosamente.

### `ocp mv`

Renomear é mais do que mover um diretório: o agente principal, o `default_agent`
do `opencode.json`, os dados isolados e o registro de perfil atual são todos
derivados do nome.

```console
$ ocp mv backend api
profile "backend" renamed to "api" in /Users/voce/.config/opencode-profiles/api
  isolated data moved to /Users/voce/.config/opencode-profiles/.data/api
```

Sem ele, a única forma de renomear seria `ocp clone` + `ocp rm` — que duplica os
dados isolados no caminho, justamente o que não se pode duplicar. O HOME sombra
antigo é descartado, não movido: ele só tem symlinks e é remontado no próximo
launch.

Um `.ocp` que aponte para o nome antigo **não** é atualizado (ele pode estar em
qualquer lugar do disco); o `ocp` avisa ao abrir.

### Binário por perfil

Um arquivo `.ocp-bin` dentro do perfil fixa qual `opencode` executar. É o que
permite testar um build local em um perfil só, sem trocar o da máquina:

```console
$ echo ~/code/opencode/bin/opencode > ~/.config/opencode-profiles/lab/.ocp-bin
$ ocp show lab | grep binary
binary         /Users/voce/code/opencode/bin/opencode
```

A ordem é: `.ocp-bin` do perfil, depois `OCP_OPENCODE_BIN`, depois o `opencode`
do `PATH`. O `ocp doctor` reprova quando o binário fixado sumiu — senão o perfil
deixaria de abrir sem explicação óbvia.

### `ocp clone`

Clonar copia a árvore inteira do perfil e ainda:

1. renomeia `agent/<origem>.md` para `agent/<novo>.md`;
2. atualiza o campo `name:` do frontmatter desse agente;
3. atualiza `default_agent` no `opencode.json`.

```console
$ ocp clone backend backend-v2
profile "backend-v2" cloned from "backend" in /Users/voce/.config/opencode-profiles/backend-v2
```

O resto do frontmatter (`description`, `mode`, `tools`…) e as demais chaves do
`opencode.json` são preservados.

O clone também herda o [modo de dados](#dados-isolados-uma-conta-por-perfil) da
origem — use `--isolate-data` ou `--share-data` para decidir na hora.

### `ocp show`

Reúne em uma tela o que está espalhado pelos outros comandos:

```console
$ ocp show backend
profile        backend  (current profile)
directory      /Users/voce/.config/opencode-profiles/backend
shadow HOME    /Users/voce/.config/opencode-profiles/.homes/backend
data           shared with the real home (/Users/voce/.local/share)
strict mode    off (opencode still reads .claude, .agents and .opencode from the cwd)
default agent  backend
agents         3
skills         2
commands       1
plugins        1
```

Com `--json`, a mesma informação sai estruturada — incluindo `strict`, `bin` e
as contagens por tipo.

### `ocp doctor`

Verifica o que costuma quebrar sem avisar: o `opencode` fora do `PATH`, um
`opencode.json` inválido, dados isolados sem credencial, um binário fixado que
sumiu, um [vínculo de projeto](#vínculo-de-projeto) apontando para um perfil que
não existe mais, diretórios que sobraram de perfis apagados na mão e o
[diretório de trabalho](#a-brecha-o-diretório-de-trabalho) furando o isolamento.

```console
$ ocp doctor
environment:
  [ok]    opencode at /opt/homebrew/bin/opencode
  [ok]    2 profiles in /Users/voce/.config/opencode-profiles
  [ok]    current profile: backend
  [ok]    the working directory does not reach the real home

profiles:
  [ok]    backend — 3 agents, 2 skills, 1 command, 1 plugin; shared data
  [warn]  pessoal — 1 agent, 0 skills, 0 commands, 0 plugins; isolated data, still without credentials
          authenticate when opening it: ocp open pessoal

diagnosis: no errors, 1 warning
```

Só **erro** reprova (código de saída 1); avisos descrevem situações que podem
ser intencionais.

### `ocp install`

Instala um launcher transparente de `opencode` em `~/.local/bin`, para que um
`opencode` simples, aberto num diretório vinculado, rode com aquele perfil:

```console
$ ocp install
installed OpenCode launcher:
  wrapper: /Users/voce/.local/bin/opencode
  real binary: /opt/homebrew/bin/opencode
  add to PATH: export PATH="$HOME/.local/bin:$PATH"
```

O launcher **substitui o `opencode` em todo shell onde `~/.local/bin` vem antes
do binário real no `PATH`** — esse é o ponto, e o motivo da mensagem lembrar de
colocá-lo lá. O binário real é registrado em `~/.local/bin/.opencode-real` na
instalação, porque depois que o wrapper o sombreia o `PATH` sozinho não o
encontra mais; mover o binário real é percebido no próximo `ocp install`.

Um wrapper do ocp existente é simplesmente substituído. Qualquer outro arquivo
nesse caminho só é sobrescrito com `--force`.

Uma execução sem o launcher:

```bash
OCP_DISABLE=1 opencode
```

Para desinstalar, apague o wrapper e o registro — o binário real fica intacto:

```bash
rm ~/.local/bin/opencode ~/.local/bin/.opencode-real
```

### `ocp cleanup`

Remover um perfil apaga o HOME sombra e os dados isolados dele. Diretórios que
sobram quando o store é editado na mão — ou quando um diretório de perfil é
apagado fora do `ocp` — continuam lá, com credenciais, sessões e histórico
junto. O `ocp cleanup` os encontra:

```console
$ ocp cleanup --dry-run
the following orphaned directories would be deleted:
  /Users/voce/.config/opencode-profiles/.data/gone  (credentials, sessions and history)
  /Users/voce/.config/opencode-profiles/.homes/gone  (shadow HOME — only symlinks)
nothing was deleted (--dry-run)
```

Sem `--dry-run` ele lista os mesmos alvos e pede confirmação antes de apagar
qualquer coisa; `--force` pula a pergunta. `ocp cleanup --dry-run --json` imprime
os alvos como objetos com `path` e `kind` (`home` ou `data`), e um store sem
órfãos imprime `nothing to clean`.

## Estrutura de um perfil

Os perfis ficam em `$OCP_PROFILES_DIR` (padrão `~/.config/opencode-profiles/`):

```
~/.config/opencode-profiles/
├── .current                     # último perfil usado (gerenciado pelo ocp)
├── .homes/                      # HOMEs sombra (só symlinks, gerado pelo ocp)
│   └── backend/
├── .data/                       # dados dos perfis com --isolate-data
│   └── pessoal/
│       └── opencode/
│           └── auth.json        # a conta desse perfil, só dele
├── backend/
│   ├── opencode.json
│   ├── .ocp-data                # (opcional) liga os dados isolados
│   ├── .ocp-strict              # (opcional) liga o modo estrito
│   ├── .ocp-bin                 # (opcional) fixa o binário do opencode
│   ├── agent/
│   │   ├── backend.md           # agente principal
│   │   └── revisor.md
│   ├── skills/
│   │   ├── deploy/
│   │   │   └── SKILL.md
│   │   └── migrar-db/
│   │       └── SKILL.md
│   ├── command/
│   │   └── commit.md
│   └── plugin/
│       └── hooks.ts
└── frontend/
    └── ...
```

O OpenCode lê tanto a forma singular quanto a plural de cada diretório
(`agent/` e `agents/`, `skill/` e `skills/`, e assim por diante). O `ocp` cria a
forma acima, mas lista e remove itens das duas — então um perfil importado da sua
configuração global funciona sem reorganizar nada.

`ocp new backend` gera:

<!-- docs:scaffold backend/opencode.json -->
```jsonc
// backend/opencode.json
{
  "$schema": "https://opencode.ai/config.json",
  "default_agent": "backend"
}
```

<!-- docs:scaffold backend/agent/backend.md -->
```markdown
<!-- backend/agent/backend.md -->
---
name: backend
description: Main agent of the backend profile
mode: primary
---

# backend

Describe here how this profile's agent should behave: project context,
conventions, preferred tools, and what it should and should not do.
```

Skills seguem o mesmo formato, com o frontmatter no `SKILL.md`:

```markdown
<!-- backend/skills/deploy/SKILL.md -->
---
name: deploy
description: Publishes the application to the production environment
---

Passos do deploy...
```

As colunas de `ocp agents`/`ocp skills` vêm justamente desse `description:`.
Arquivos sem frontmatter não quebram a listagem — aparecem como
`(no description)`.

## OpenCode V1 e V2

Perfis usam V1 por padrão, preservando o comportamento existente. Escolha V2
explicitamente; o `ocp` não escolhe o binário. Mantenha os dois binários e
fixe um em cada perfil com `.ocp-bin` ou `OCP_OPENCODE_BIN`:

```bash
ocp new novo --engine v2
printf '%s\n' /caminho/opencode-v2 > "$(ocp path novo)/.ocp-bin"
ocp clone backend backend-v2 --engine v2
```

V1 e V2 informam sua linha em `opencode --version` (major `1` e `2`);
`ocp doctor` compara o perfil com o binário. A
[documentação da CLI V2](https://opencode.ai/v2/docs/cli) descreve um servidor
compartilhado e registra o serviço em `XDG_STATE_HOME`. Para perfis V2, o `ocp`
usa um diretório privado para essa raiz, sem reutilizar o servidor global já
iniciado. O HOME sombra continua selecionando a configuração e as skills do perfil.

A [documentação de skills V2](https://opencode.ai/v2/docs/skills) não documenta
`OPENCODE_DISABLE_EXTERNAL_SKILLS`; no modo estrito, o `ocp`
define apenas `OPENCODE_DISABLE_PROJECT_CONFIG`, que é documentada. O HOME
sombra oculta as raízes globais de skills compatíveis, mas `ocp doctor` avisa
sobre a variável estrita não verificada. Sessões e banco V2 continuam seguindo
a configuração de dados do perfil; use `--isolate-data` para separá-los.
Servidores V2 concorrentes com dados compartilhados não foram testados
manualmente.

A [configuração da CLI V2](https://opencode.ai/v2/docs/cli/config) usa
`cli.json` (`terminal.title`) em vez da variável de título do V1.
Ao definir o título da janela do perfil, o `ocp` desativa as atualizações de
título da V2 por `OPENCODE_CLI_CONFIG_CONTENT`, sem editar `cli.json`; uma
configuração inline fornecida pelo chamador não é alterada. Plugins V2 usam uma
API nova e não são compatíveis com plugins V1.

Pesquisa de compatibilidade: `--standalone` inicia um servidor privado, mas
`XDG_STATE_HOME` por perfil evita injetar uma flag e cobre lançamento direto,
ativado e encapsulado. A documentação V2 descreve os caminhos de serviço e
`cli.json`, mas não documenta `OPENCODE_CONFIG_DIR` nem
`OPENCODE_DISABLE_EXTERNAL_SKILLS`; portanto, o modo `--shared` e essa parte do
modo estrito não são considerados verificados. Os serviços V2 ainda
compartilham o banco, a menos que `--isolate-data` esteja ativado.

## Como o isolamento funciona

Este é o coração do `ocp`, e o caminho óbvio **não funciona**.

### Por que `OPENCODE_CONFIG_DIR` não basta

`OPENCODE_CONFIG_DIR` *acrescenta* um diretório de configuração — ele não
substitui o global. Medido no opencode 1.18.5, com a variável apontando para um
diretório **vazio**:

```console
$ OPENCODE_CONFIG_DIR=$(mktemp -d) opencode agent list | grep -cE '^\S+ \('
26        # os 26 agentes globais continuam lá
```

Os agentes de `~/.config/opencode`, os de `~/.opencode` e as skills trazidas por
plugins instalados globalmente continuam todos carregando. `--pure` também não
resolve: ele desliga plugins externos, mas não os diretórios de configuração.

O único ponto que move todas essas raízes de uma vez é o **`$HOME`**.

### O HOME sombra

Por padrão, o `ocp` monta para cada perfil um `$HOME` sintético em
`$OCP_PROFILES_DIR/.homes/<perfil>/`. Ele espelha o home real por links
simbólicos — para que `git`, `ssh`, `gh` e o resto continuem funcionando
normalmente — mas troca exatamente as três raízes de onde vem o vazamento:

```
.homes/backend/
├── .gitconfig -> ~/.gitconfig          # espelhado
├── .ssh       -> ~/.ssh                # espelhado
├── .local     -> ~/.local              # espelhado
├── .agents    -> <o perfil>/.agents    # TROCADO
└── .config/
    ├── gh     -> ~/.config/gh          # espelhado
    └── opencode -> <o perfil>          # TROCADO
                                        # .opencode e .claude: ausentes
```

Dados e cache continuam apontando para os diretórios reais via `XDG_DATA_HOME` e
`XDG_CACHE_HOME` — autenticação, sessões e banco são compartilhados por padrão.
V1 também compartilha estado; V2 define um `XDG_STATE_HOME` privado para não se
conectar ao servidor global. Use [dados isolados](#dados-isolados-uma-conta-por-perfil)
para separar também sessões e banco V2.

O HOME sombra é remontado a cada execução (links novos entram, obsoletos saem),
então ele nunca fica dessincronizado do seu home real. O estado privado do
serviço V2 também é guardado ali; apagá-lo não toca no home real.

### Um modelo do contrato

O ambiente que o `ocp` entrega ao OpenCode é pequeno o bastante para ser
enunciado como contrato. [`docs/isolation-model.md`](docs/isolation-model.md)
descreve o modelo em TLA+ que quantifica sobre os caminhos de lançamento e os
modos, as invariantes que o TLC verifica, os vazamentos deliberados que precisam
produzir um contraexemplo e os casos representativos confrontados com o binário.

### Dados isolados: uma conta por perfil

O padrão é compartilhar: trocar de perfil muda os agentes, as skills e os
plugins — não a sua conta nem o que você já conversou. Para os casos em que isso
não basta (uma conta do trabalho e uma pessoal na mesma máquina, por exemplo),
um perfil pode pedir dados próprios:

```bash
ocp new pessoal --isolate-data      # perfil novo, conta nova
ocp import trabalho --isolate-data  # importa a config global e herda o login atual
ocp clone trabalho experimento      # o clone herda o modo da origem
```

O perfil ganha um `XDG_DATA_HOME` só dele em `$OCP_PROFILES_DIR/.data/<perfil>`,
e com ele credenciais, sessões, histórico e banco separados:

```console
$ ocp exec pessoal -- opencode auth list
┌  Credentials ~/.config/opencode-profiles/.data/pessoal/opencode/auth.json
└  0 credentials

$ ocp exec backend -- opencode auth list
┌  Credentials ~/.local/share/opencode/auth.json
└  1 credentials
```

O que muda em cada modo:

| | Compartilhado (padrão) | Isolado (`--isolate-data`) |
| --- | --- | --- |
| Conta / `auth.json` | a mesma de sempre | só do perfil |
| Sessões e histórico | comuns a todos os perfis | só do perfil |
| Agentes, skills, plugins | já isolados pelo HOME sombra | idem |
| Custo | nenhum | novo login, histórico separado e downloads refeitos |

`import` e `clone` copiam as credenciais da origem (só `auth.json` e
`account.json` — nunca o histórico) para o perfil não nascer deslogado. Nada é
sobrescrito: um perfil que já tem credencial fica com a dele.

Para desligar, apague o arquivo `.ocp-data` de dentro do perfil (ou clone com
`--share-data`). Os dados continuam em `.data/<perfil>`, esperando. Já o
`ocp rm` apaga tudo — e avisa disso na confirmação, porque é o único conteúdo
insubstituível de um perfil:

```console
$ ocp rm pessoal
the following will be deleted:
  /Users/voce/.config/opencode-profiles/pessoal
  /Users/voce/.config/opencode-profiles/.data/pessoal  (the profile's credentials, sessions and history)
delete? [y/N]:
```

### O resultado

```console
$ opencode debug skill | jq length          # instalação global
24

$ ocp open novo-perfil debug skill | jq length   # perfil isolado
1                                           # só a skill built-in
```

Um perfil novo não enxerga superpowers, ponytail, as skills do Claude Code, nem
nada de `~/.opencode`. É exatamente o que você quer para instalar plugins
diferentes em cada perfil e testá-los sem interferência:

```bash
ocp new teste-plugin-x
# edite o opencode.json do perfil para instalar só o plugin X
ocp open teste-plugin-x
```

### Skills instaladas com `npx skills`

O [CLI de skills da Vercel](https://github.com/vercel-labs/skills) instala com
`-g` em `~/.agents/skills/`, e o OpenCode lê essa raiz como
`~/.agents/**/SKILL.md` — mesmo que você não tenha marcado o opencode como
agente-alvo na instalação. É a convenção compartilhada entre agentes.

Por isso `.agents` é isolado como as outras três raízes, mas com uma diferença:
em vez de sumir, ele **aponta para dentro do perfil**. Como o instalador resolve
o diretório global a partir do `$HOME` (verificado: com `HOME` trocado ele
responde *"No global skills found"*), rodá-lo sob o HOME sombra instala no
perfil:

```console
$ ocp exec backend -- npx skills add mattpocock/skills -g -a opencode -s code-review -y
ocp: npx skills add mattpocock/skills -g ... (HOME of profile "backend")
  ✓ code-review (copied)
    → ~/.agents/skills/code-review          # = <perfil>/.agents/skills/

$ ocp open backend debug skill | grep location
"location": ".../.homes/backend/.agents/skills/code-review/SKILL.md"

$ ocp open outro-perfil debug skill | grep -c location
0                                            # nenhum outro perfil enxerga
```

O diretório de verdade fica em `<perfil>/.agents/`, não no HOME sombra — então
`ocp clone` leva as skills junto, `ocp rm` as apaga com o perfil, e o HOME
sombra continua sendo só symlinks descartáveis.

Duas coisas que o `ocp exec` **não** faz:

- **Não isola só skills.** O HOME sombra vale para o comando inteiro:
  `ocp exec X -- claude` rodaria o Claude Code com um `~/.claude` vazio. E se
  você pedir ao `skills` para instalar em agentes como Cursor ou Copilot
  (`-a cursor`), ele escreve em `~/.cursor/skills` de verdade — essas pastas são
  espelhadas, porque não têm nada a ver com o OpenCode.
- **Não entra no `ocp skills`.** O `ocp skills <perfil>` lista `skill/` e
  `skills/` do perfil; o que vem do `npx skills` fica em `.agents/skills/` e é
  gerenciado pelo próprio CLI (`ocp exec <perfil> -- npx skills list -g`).
  `ocp clear` também não mexe nele.

### Trazer uma skill global para um perfil

Um perfil não enxerga as skills da máquina — é o objetivo do isolamento. O
`ocp skills add` copia uma das raízes globais para o perfil:

```console
$ ocp skills add backend graphify
added graphify: ~/.claude/skills/graphify -> ~/.config/opencode-profiles/backend/skills/graphify

$ ocp skills backend
graphify   Builds a knowledge graph from any input
```

As quatro raízes que o perfil não vê são procuradas (`~/.config/opencode`,
`~/.opencode`, `~/.claude`, `~/.agents`). Um nome que existe em mais de uma nunca
é adivinhado: o comando lista os caminhos candidatos e pede `--from <caminho>`.
Sem nome e com terminal, mostra um seletor. A pasta inteira é copiada, e
`ocp skills`, `ocp skills rm` e `ocp clear` tratam a skill como qualquer outra do
perfil.

### A brecha: o diretório de trabalho

O HOME sombra fecha tudo que o OpenCode procura a partir do `$HOME`. Mas há um
segundo caminho de descoberta, **ancorado no diretório de trabalho**: subindo do
`cwd`, o OpenCode lê `.claude/skills/**/SKILL.md` e `.agents/**/SKILL.md` de cada
diretório no caminho, mais o `.opencode/` da raiz do projeto. Como esses
diretórios são achados por caminho relativo, trocar o `$HOME` não os esconde.

Na prática isso só morde em um caso: **abrir o opencode de dentro do seu home**.
Aí o home vira "o projeto", e `~/.claude/skills` e `~/.opencode` entram como
skills de projeto. Medido no opencode 1.18.10:

| Onde você abre o `ocp` | Skills carregadas |
| --- | --- |
| Um repositório git | só a built-in — isolamento total |
| Qualquer lugar fora do home | só a built-in |
| `~` ou uma pasta dentro do home sem repo git acima | as suas skills globais vazam |

A subida para no diretório que contém `.git` — e só nele; um `.opencode/` solto
não interrompe. Ou seja: **trabalhando dentro de um projeto versionado, não há
vazamento**. Quando o `ocp` detecta o caso ruim, ele avisa antes de abrir:

```console
$ cd ~ && ocp open backend
ocp: warning: the current directory is your home.
ocp: opencode will treat /Users/voce as the project root and load ~/.claude,
ocp: ~/.agents and ~/.opencode from there,
ocp: breaking the profile isolation. Open ocp from inside the project.
```

Para silenciar: `export OCP_NO_CWD_WARNING=1`. Para **fechar**, use o
[modo estrito](#o-modo-estrito-fechando-a-brecha).

### O modo estrito: fechando a brecha

Na V1, `OPENCODE_DISABLE_PROJECT_CONFIG=1` sozinho tira só o `.opencode/`, e por isso
não bastava. Mas ele tem um par: `OPENCODE_DISABLE_EXTERNAL_SKILLS=1` desliga a
leitura de `.claude/skills` **e** de `.agents/skills`, venham do `cwd` ou do
home. Juntas, as duas fecham todos os caminhos ancorados no diretório de
trabalho.

Um perfil V1 estrito abre com as duas ligadas. Medido no opencode 1.18.10, no pior
caso — um diretório dentro do home, sem repositório git acima:

```console
$ ocp open medir debug skill | jq length      # perfil comum
37

$ ocp open estrito debug skill | jq length    # perfil estrito
1                                        # só a built-in
```

Ligue por perfil, por execução ou para tudo:

```bash
ocp new revisao --strict     # o perfil nasce estrito (marcador .ocp-strict)
ocp open --strict backend    # só desta vez
export OCP_STRICT=1          # para todos os perfis
```

O modo é ortogonal ao HOME sombra: um fecha o que o OpenCode procura a partir
do `$HOME`, o outro o que ele procura subindo do `cwd`. Vale inclusive no modo
`--shared`.

O comportamento e o custo abaixo são específicos da V1. **O custo é real**, e
é por isso que o modo é opcional:

| | Perfil comum | Perfil estrito |
| --- | --- | --- |
| `.claude`, `.agents`, `.opencode` do `cwd` | carregam | ignorados |
| `.opencode/` do projeto (config legítima) | vale | ignorado |
| Skills do perfil em `.agents/skills` (via `npx skills`) | carregam | **ignoradas** |
| `agent/`, `skills/`, `command/`, `plugin/` do perfil | carregam | carregam |

A terceira linha é a que pega: a chave do OpenCode não distingue a origem, então
ela desliga junto as skills que o próprio perfil instalou. O `ocp show` e o
`ocp doctor` avisam quando isso está acontecendo:

```console
$ ocp doctor
profiles:
  [warn]  revisao — 1 agent, 0 skills, 0 commands, 0 plugins; strict; shared data
          strict mode ignores 1 skill from .agents/skills
          code-review
          move them into the profile's skills/, or turn strict mode off
```

Quem usa o modo estrito e quer skills próprias deve mantê-las em
`<perfil>/skills/`, que continua carregando normalmente.

Esse comportamento é específico da V1. A V2 recebe apenas
`OPENCODE_DISABLE_PROJECT_CONFIG`, que é documentada; a documentação não
confirma a variável de skills externas, então o `ocp doctor` avisa quando o modo
estrito está ativo em V2.

### Voltando ao modo antigo

Se você quiser o comportamento de camada — o perfil somado à configuração
global, sem `HOME` sombra:

```bash
ocp open --shared backend   # pontual
export OCP_SHARED_HOME=1    # permanente
```

Nesse modo o `ocp` apenas define `OPENCODE_CONFIG_DIR`, como antes.

### Sobre o processo

O `ocp` monta o ambiente e **substitui o próprio processo** pelo `opencode`
(`syscall.Exec`), então sinais, `stdin`/`stdout` e o código de saída se comportam
como se você tivesse chamado o `opencode` diretamente — o `ocp` não fica no meio
do caminho. Se o `exec` falhar, há um fallback via `os/exec` que propaga o código
de saída.

A configuração por projeto (`opencode.json` ou `.opencode/` na raiz do
repositório) continua valendo por cima do perfil, nos dois modos — exceto no
[modo estrito](#o-modo-estrito-fechando-a-brecha), que é justamente o que a
ignora. A precedência completa está em <https://opencode.ai/docs/config/>.

### Identificando a janela

Antes de abrir, o `ocp` põe o nome do perfil na janela — quatro abas abertas
deixam de ser um enigma. Onde ele escreve importa: o próprio OpenCode gerencia o
título do terminal enquanto roda, então um título escrito pelo `ocp` seria
substituído logo em seguida. Por isso o caminho principal é o **nome da janela
do tmux** (`tmux rename-window`), que é outro canal e sobrevive; fora do tmux, o
`ocp` escreve o título ANSI como melhor esforço.

É tudo opcional e silencioso: qualquer falha é ignorada, porque renomear janela
nunca pode impedir um perfil de abrir. Para desligar: `--no-rename` ou
`export OCP_NO_RENAME=1`.

## Gerenciando o conteúdo de um perfil

### Importando a configuração global

Para partir do que você já tem, em vez de começar do zero:

```console
$ ocp import lab
profile "lab" imported from /Users/voce/.config/opencode into /Users/voce/.config/opencode-profiles/lab
skipped: node_modules
```

`node_modules` fica de fora porque o OpenCode reinstala as dependências dos
plugins sozinho — e ela responde por 6,4 MB dos 6,6 MB de um `~/.config/opencode`
típico. Use `--from <dir>` para importar de outro lugar.

### Removendo

```bash
ocp agents rm backend revisor          # remove um agente
ocp skills rm backend deploy migrar    # remove várias skills
ocp commands rm backend commit
ocp plugins rm backend hooks

ocp skills rm backend                  # picker, depois confirmação
ocp skills rm backend deploy -f        # sem perguntas
ocp skills rm backend deploy --dry-run # mostra, não apaga

ocp clear backend                      # esvazia agentes+skills+comandos+plugins
ocp clear backend --only skills,plugins
ocp rm backend                         # apaga o perfil inteiro
```

Os nomes casam tanto com o `name:` do frontmatter quanto com o nome do arquivo.
Se algum nome não existir, **nada é removido** e o `ocp` lista o que há
disponível. Sem nome e com um terminal, `ocp <tipo> rm` mostra um picker com os
itens do perfil.

Toda remoção pede confirmação; `-f` (ou `--force`) pula. Isso vale também para
a forma sem flags, que antes apagava em silêncio — um script precisa passar `-f`:
sem terminal, a confirmação lê um fim de entrada, conta como não, e nada é
apagado. `--dry-run` mostra o que sairia sem apagar nada.

`clear` e `rm` pedem a mesma confirmação, e o `ocp rm` também apaga o HOME
sombra do perfil. O `TAB` completa os nomes dos itens do perfil:

```console
$ ocp skills rm backend dep<TAB>
deploy
```

## Variáveis de ambiente

| Variável | Padrão | Para que serve |
| --- | --- | --- |
| `OCP_PROFILES_DIR` | `~/.config/opencode-profiles` | Onde ficam os perfis (aceita `~`) |
| `OCP_PROFILE` | — | Perfil a abrir quando não há nome no comando nem [vínculo](#vínculo-de-projeto) |
| `OCP_OPENCODE_BIN` | `opencode` | Binário a executar (perde para o `.ocp-bin` do perfil) |
| `OCP_SHARED_HOME` | — | Se definida, desliga o isolamento (igual a `--shared`) |
| `OCP_STRICT` | — | Se definida, liga o [modo estrito](#o-modo-estrito-fechando-a-brecha) em todos os perfis |
| `OCP_NO_CWD_WARNING` | — | Se definida, silencia o aviso de [diretório de trabalho](#a-brecha-o-diretório-de-trabalho) |
| `OCP_NO_RENAME` | — | Se definida, não renomeia a janela (igual a `--no-rename`) |
| `HOME`, `XDG_CONFIG_HOME` | — | Redefinidas **pelo** `ocp` no modo isolado |
| `XDG_DATA_HOME` | — | Redefinida **pelo** `ocp` só em perfis com [dados isolados](#dados-isolados-uma-conta-por-perfil) |
| `XDG_STATE_HOME` | — | Redefinida **pelo** `ocp` em perfis V2 para isolar o serviço em segundo plano |
| `OPENCODE_CONFIG_DIR` | — | Removida **pelo** `ocp` no modo isolado, inclusive no launcher instalado; definida **pelo** `ocp` apenas no modo `--shared` |
| `OPENCODE_CLI_CONFIG_CONTENT` | — | Definida **pelo** `ocp` para título da janela V2, salvo se já estiver definida |
| `OPENCODE_PROFILE` | — | Definida **pelo** `ocp` com o nome do perfil em execução |
| `OPENCODE_DISABLE_EXTERNAL_SKILLS`, `OPENCODE_DISABLE_PROJECT_CONFIG` | — | Definidas **pelo** `ocp` no modo estrito V1; V2 define apenas a variável de config do projeto |

O OpenCode não lê `OPENCODE_PROFILE`: ela existe para que plugins, statusline e
o prompt do shell saibam em qual perfil estão. Ela é definida nos dois modos.

Não confunda as duas: `OCP_PROFILE` é **lida** pelo `ocp` para escolher o perfil;
`OPENCODE_PROFILE` é **escrita** por ele com o perfil já escolhido.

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
