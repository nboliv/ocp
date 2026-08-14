# ocp — OpenCode Profile manager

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

$ ocp novo-perfil debug skill | jq length   # perfil isolado
1
```

Além disso, os perfis vivem em um diretório só, o autocomplete do shell os
descobre sozinho, e você nunca mais edita o `.zshrc` para trocar de contexto.

```console
$ ocp list
* backend
  frontend
  teste-plugin-x

$ ocp backend            # abre o opencode isolado no perfil backend
$ ocp                    # menu interativo
```

Por padrão os perfis compartilham a sua conta e o seu histórico: trocar de perfil
muda a configuração, não o login. Quando você precisa de contas separadas de
verdade — trabalho e pessoal na mesma máquina —, um perfil pode pedir
[dados isolados](#dados-isolados-uma-conta-por-perfil).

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
| `ocp --shared <perfil>` | Abre sem isolamento: soma o perfil à config global |
| `ocp list` | Lista os perfis disponíveis (`*` marca o último usado) |
| `ocp show <perfil>` | Mostra caminhos, modo de dados, agente padrão e contagens |
| `ocp doctor` | Diagnostica a instalação e os perfis |
| `ocp new <perfil>` | Cria a estrutura de um novo perfil |
| `ocp import <perfil>` | Cria um perfil a partir da config global do OpenCode |
| `ocp clone <origem> <novo>` | Copia um perfil inteiro, renomeando o agente principal |
| `ocp rm <perfil>...` | Apaga perfis inteiros (`-f` pula a confirmação) |
| `ocp clear <perfil>` | Esvazia as configurações do perfil, mantendo o perfil |
| `ocp exec <perfil> -- <cmd>` | Roda um comando com o HOME sombra do perfil ([para quê](#skills-instaladas-com-npx-skills)) |
| `ocp agents <perfil>` | Lista os agentes do perfil com sua `description:` |
| `ocp skills <perfil>` | Lista as skills do perfil com sua `description:` |
| `ocp commands <perfil>` | Lista os comandos do perfil com sua `description:` |
| `ocp plugins <perfil>` | Lista os plugins (`.js`/`.ts`) do perfil |
| `ocp agents rm <perfil> <nome>...` | Remove agentes do perfil |
| `ocp skills rm <perfil> <nome>...` | Remove skills do perfil |
| `ocp commands rm <perfil> <nome>...` | Remove comandos do perfil |
| `ocp plugins rm <perfil> <nome>...` | Remove plugins do perfil |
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

O clone também herda o [modo de dados](#dados-isolados-uma-conta-por-perfil) da
origem — use `--isolate-data` ou `--share-data` para decidir na hora.

### `ocp show`

Reúne em uma tela o que está espalhado pelos outros comandos:

```console
$ ocp show backend
perfil         backend  (perfil atual)
diretório      /Users/voce/.config/opencode-profiles/backend
HOME sombra    /Users/voce/.config/opencode-profiles/.homes/backend
dados          compartilhados com o home real (/Users/voce/.local/share)
agente padrão  backend
agentes        3
skills         2
comandos       1
plugins        1
```

### `ocp doctor`

Verifica o que costuma quebrar sem avisar: o `opencode` fora do `PATH`, um
`opencode.json` inválido, dados isolados sem credencial, diretórios que sobraram
de perfis apagados na mão e o [diretório de trabalho](#a-brecha-o-diretório-de-trabalho)
furando o isolamento.

```console
$ ocp doctor
ambiente:
  [ok]    opencode em /opt/homebrew/bin/opencode
  [ok]    2 perfis em /Users/voce/.config/opencode-profiles
  [ok]    perfil atual: backend
  [ok]    diretório de trabalho não alcança o home real

perfis:
  [ok]    backend — 3 agentes, 2 skills, 1 comando, 1 plugin; dados compartilhados
  [aviso] pessoal — 1 agente, 0 skills, 0 comandos, 0 plugins; dados isolados, ainda sem credenciais
          autentique ao abrir: ocp pessoal

diagnóstico: nenhum erro, 1 aviso
```

Só **erro** reprova (código de saída 1); avisos descrevem situações que podem
ser intencionais.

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

Dados, cache e estado continuam apontando para os diretórios reais via
`XDG_DATA_HOME`, `XDG_CACHE_HOME` e `XDG_STATE_HOME` — ou seja, **autenticação,
sessões e o banco do OpenCode são compartilhados** entre todos os perfis. Você
não precisa logar de novo a cada perfil. Quem quiser separar também isso pede
[dados isolados](#dados-isolados-uma-conta-por-perfil).

O HOME sombra é remontado a cada execução (links novos entram, obsoletos saem),
então ele nunca fica dessincronizado do seu home real. Ele contém **apenas
symlinks**: apagá-lo não toca em nada de verdade.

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
o seguinte será apagado:
  /Users/voce/.config/opencode-profiles/pessoal
  /Users/voce/.config/opencode-profiles/.data/pessoal  (credenciais, sessões e histórico do perfil)
apagar? [s/N]:
```

### O resultado

```console
$ opencode debug skill | jq length          # instalação global
24

$ ocp novo-perfil debug skill | jq length   # perfil isolado
1                                           # só a skill built-in
```

Um perfil novo não enxerga superpowers, ponytail, as skills do Claude Code, nem
nada de `~/.opencode`. É exatamente o que você quer para instalar plugins
diferentes em cada perfil e testá-los sem interferência:

```bash
ocp new teste-plugin-x
# edite o opencode.json do perfil para instalar só o plugin X
ocp teste-plugin-x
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
ocp: npx skills add mattpocock/skills -g ... (HOME do perfil "backend")
  ✓ code-review (copied)
    → ~/.agents/skills/code-review          # = <perfil>/.agents/skills/

$ ocp backend debug skill | grep location
"location": ".../.homes/backend/.agents/skills/code-review/SKILL.md"

$ ocp outro-perfil debug skill | grep -c location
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
$ cd ~ && ocp backend
ocp: aviso: o diretório atual é o seu home.
ocp: o opencode vai tratar /Users/você como raiz do projeto e carregar ~/.claude,
ocp: ~/.agents e ~/.opencode de lá, furando o isolamento do perfil. Abra o ocp
ocp: de dentro do projeto.
```

Para silenciar: `export OCP_NO_CWD_WARNING=1`. Não existe correção do lado do
`ocp` — quem varre o `cwd` é o OpenCode, e ele precisa varrer para que config de
projeto funcione. `OPENCODE_DISABLE_PROJECT_CONFIG=1` tira só o `.opencode/`, não
o `.claude/skills`.

### Voltando ao modo antigo

Se você quiser o comportamento de camada — o perfil somado à configuração
global, sem `HOME` sombra:

```bash
ocp --shared backend        # pontual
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
repositório) continua valendo por cima do perfil, nos dois modos. A precedência
completa está em <https://opencode.ai/docs/config/>.

## Gerenciando o conteúdo de um perfil

### Importando a configuração global

Para partir do que você já tem, em vez de começar do zero:

```console
$ ocp import lab
perfil "lab" importado de /Users/voce/.config/opencode para /Users/voce/.config/opencode-profiles/lab
ignorado: node_modules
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

ocp clear backend                      # esvazia agentes+skills+comandos+plugins
ocp clear backend --only skills,plugins
ocp rm backend                         # apaga o perfil inteiro
```

Os nomes casam tanto com o `name:` do frontmatter quanto com o nome do arquivo.
Se algum nome não existir, **nada é removido** e o `ocp` lista o que há
disponível. `clear` e `rm` pedem confirmação; `-f` pula. `ocp rm` também apaga o
HOME sombra do perfil.

O `TAB` completa os nomes dos itens do perfil:

```console
$ ocp skills rm backend dep<TAB>
deploy
```

## Variáveis de ambiente

| Variável | Padrão | Para que serve |
| --- | --- | --- |
| `OCP_PROFILES_DIR` | `~/.config/opencode-profiles` | Onde ficam os perfis (aceita `~`) |
| `OCP_OPENCODE_BIN` | `opencode` | Binário a executar (útil para testar ou usar um build alternativo) |
| `OCP_SHARED_HOME` | — | Se definida, desliga o isolamento (igual a `--shared`) |
| `OCP_NO_CWD_WARNING` | — | Se definida, silencia o aviso de [diretório de trabalho](#a-brecha-o-diretório-de-trabalho) |
| `HOME`, `XDG_CONFIG_HOME` | — | Redefinidas **pelo** `ocp` no modo isolado |
| `XDG_DATA_HOME` | — | Redefinida **pelo** `ocp` só em perfis com [dados isolados](#dados-isolados-uma-conta-por-perfil) |
| `OPENCODE_CONFIG_DIR` | — | Definida **pelo** `ocp` apenas no modo `--shared` |
| `OPENCODE_PROFILE` | — | Definida **pelo** `ocp` com o nome do perfil em execução |

O OpenCode não lê `OPENCODE_PROFILE`: ela existe para que plugins, statusline e
o prompt do shell saibam em qual perfil estão. Ela é definida nos dois modos.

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
