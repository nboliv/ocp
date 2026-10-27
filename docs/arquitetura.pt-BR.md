# Melhorias de arquitetura do ocp

> **Note (English):** this is a design-history document, kept in Portuguese. It
> records the architectural review that shaped the current package layout and
> why each change was made. It is not a user guide — see
> [README.md](../README.md) for that. The file paths below point at where each
> concern lives today, after the refactor; the prose around them describes the
> state the review found.


Análise do código em `cmd/ocp`, `internal/profile`, `internal/cmdutil` e
`internal/sandbox` (~4.200 linhas de produção, ~4.400 de teste), com foco em
**extensibilidade**, **modularidade**, **reutilização** e **manutenibilidade**.

O ponto de partida é bom: os pacotes têm fronteiras claras, o domínio já não
depende do cobra, os erros de domínio existem (`NotFoundError`, `ExistsError`),
há injeção de dependência via `cmdutil.Env` e a cobertura de testes é real
(`go test ./...` e `go vet ./...` passam limpos). As propostas abaixo são
evolutivas — nenhuma exige reescrever nada — e estão ordenadas por relação
impacto/custo no fim do documento.

Cada proposta cita o código de origem por `arquivo:linha`.

---

## Sumário

| # | Proposta | Eixo principal | Impacto | Custo |
|---|----------|----------------|---------|-------|
| P1 | Tabela única de `Kind` (registry) | Extensibilidade | Alto | Médio |
| P2 | Marcadores por perfil genéricos | Reutilização | Alto | Baixo |
| P3 | Resolução do perfil efetivo em um só lugar | Manutenibilidade | Alto | Baixo |
| P4 | Fluxo de criação unificado (`new`/`import`/`clone`) | Reutilização | Alto | Médio |
| P5 | Confirmação destrutiva compartilhada (`rm`/`clear`) | Reutilização | Médio | Baixo |
| P6 | Erros de domínio em vez de texto formatado | Modularidade | Alto | Médio |
| P7 | Camada de apresentação (view model + renderers) | Manutenibilidade | Alto | Médio |
| P8 | `internal/xdg` + fim das duplicações de ambiente | Reutilização | Médio | Baixo |
| P9 | `doctor` como registro de checagens | Extensibilidade | Médio | Médio |
| P10 | Fim do pacote guarda-chuva `cmdutil` | Modularidade | Médio | Alto |
| P11 | Seams para `cwd`/`home` (testabilidade) | Manutenibilidade | Médio | Médio |
| P12 | Ajustes pontuais de manutenção | Manutenibilidade | Baixo | Baixo |

**Status:** as quatro etapas do roadmap foram aplicadas — ver o fim do
documento. As seções abaixo descrevem o problema como ele era, e ficam como
registro do porquê de cada mudança. O único item não feito é o P12.5 (quebrar o
README em `docs/`).

---

## P1 — Tabela única de `Kind` (extensibilidade)

### Problema

Acrescentar um tipo de configuração (por exemplo `mcp/`, `theme/` ou `mode/`,
todos plausíveis no OpenCode) exige hoje editar **oito lugares diferentes**, em
três arquivos:

| Lugar | Arquivo |
|---|---|
| constante de diretório | `internal/profile/profile.go:30-33` |
| `AllKinds` | `internal/profile/kind.go:24` |
| `ParseKind` | `internal/profile/kind.go:27` |
| `Dirs()` | `internal/profile/kind.go:44` |
| `PrimaryDir()` | `internal/profile/kind.go:59` |
| `Label()` | `internal/profile/kind.go:74` |
| `Suffix()` | `internal/profile/kind.go:90` |
| `scanEntry()` | `internal/profile/kind.go:157` |
| `kindTexts` | `internal/cli/text.go:28` |
| `pluginExts` | `internal/profile/kind.go:226` |

São cinco `switch k` sobre o mesmo valor, o que é o sinal clássico de que os
dados deveriam estar em uma tabela. Esquecer um deles não quebra a compilação:
`Dirs()` devolve `nil`, `PrimaryDir()` devolve o próprio `Kind` e a listagem
silenciosamente não acha nada.

### Proposta

Um `kindSpec` por tipo, e todos os métodos passam a ler a tabela:

```go
// internal/profile/kind.go

type kindSpec struct {
    ID        Kind
    Dirs      []string   // variantes lidas pelo OpenCode: "agent", "agents"
    Primary   string     // diretório criado por "ocp new"
    CLI       string     // subcomando: "agents"
    Aliases   []string   // aceitos no ParseKind e no --only
    Singular  string     // rótulos em pt-BR
    Plural    string
    Feminine  bool       // "nenhuma skill" vs "nenhum agente"
    scan      scanner    // como interpretar uma entrada de diretório
}

// scanner isola a única diferença real entre os tipos: o que conta como item.
type scanner interface {
    scan(dir string, e fs.DirEntry, k Kind) (Entry, bool)
}

var mdFile   = fileScanner{exts: []string{".md"}, frontmatter: true}
var jsFile   = fileScanner{exts: []string{".js", ".ts"}}
var skillDir = dirScanner{manifest: SkillFile}

var kinds = []kindSpec{
    {KindAgent, []string{"agent", "agents"}, AgentDir, "agents",
        []string{"agente", "agentes"}, "agente", "agentes", false, mdFile},
    {KindSkill, []string{"skill", "skills"}, SkillsDir, "skills",
        nil, "skill", "skills", true, skillDir},
    // command, plugin...
}
```

`AllKinds`, `ParseKind`, `Dirs`, `PrimaryDir`, `Label` e `scanEntry` viram
funções de três linhas sobre `kinds`, e `newKindCmd` (`internal/cli/kindcmd.go:19`)
deixa de precisar do mapa de textos — o `Use` sai do spec.

**Resultado:** um tipo novo passa a ser **uma linha na tabela** (mais um scanner,
se o formato for inédito). O `for _, k := range profile.AllKinds` que já existe
em `root.go:72`, `doctor.go:379` e `show.go:80` ganha o comando novo de graça.

---

## P2 — Marcadores por perfil genéricos (reutilização)

### Problema

O ocp tem hoje três opções guardadas como arquivo marcador dentro do perfil, e
as três repetem a mesma estrutura:

| Opção | Marcador | Leitura | Escrita |
|---|---|---|---|
| modo estrito | `.ocp-strict` | `options.go:49` | `options.go:58` |
| dados isolados | `.ocp-data` | `data.go:65` | `data.go:78` |
| binário próprio | `.ocp-bin` | `options.go:123` | `options.go:137` |

O corpo é sempre o mesmo: `ValidateName` → `Stat`/`ReadFile` → em `Set`,
`Resolve` → `os.Remove` com `errors.Is(err, fs.ErrNotExist)` tolerado →
`os.WriteFile` com um template explicativo. São ~90 linhas para três variações
de uma ideia só.

### Proposta

Um tipo interno `marker`, com as duas formas que já existem (booleano e valor):

```go
// internal/profile/marker.go

type marker struct {
    file    string
    explain func(s *Store, name string) string // conteúdo do arquivo
    onSet   func(s *Store, name string) error  // efeito colateral opcional
}

var (
    strictMark = marker{file: StrictMarker, explain: strictText}
    dataMark   = marker{file: DataMarker, explain: dataText, onSet: mkDataDir}
    binMark    = marker{file: BinMarker}
)

func (s *Store) hasMarker(name string, m marker) bool
func (s *Store) setMarker(name string, m marker, on bool) error
func (s *Store) readMarker(name string, m marker) string  // primeira linha
func (s *Store) writeMarker(name string, m marker, v string) error
```

A API pública (`Strict`, `SetStrict`, `DataIsolated`, `SetDataIsolated`, `Bin`,
`SetBin`) continua igual — vira uma linha cada. O comentário de cabeçalho de
`options.go:3-12`, que já explica a convenção, passa a documentar o mecanismo em
vez de repeti-lo três vezes.

**Resultado:** uma opção por perfil nova (`.ocp-model`, `.ocp-no-rename`, um
`.ocp-env` com variáveis extras) custa ~5 linhas, e herda de graça o
comportamento de `clone`, `import`, `mv` e `rm`, que copiam/movem o perfil
inteiro.

---

## P3 — Resolução do perfil efetivo em um só lugar (manutenibilidade)

### Problema

A ordem de precedência que decide qual perfil um `ocp` sem argumentos abre
(`.ocp` do projeto → `OCP_PROFILE` → último usado/menu) está implementada
**duas vezes**, com comportamentos ligeiramente diferentes:

- `internal/cli/root.go:252` (`selectProfile`) — erra se o vínculo aponta para perfil
  inexistente, imprime o vínculo no stderr, cai no menu interativo.
- `internal/cli/doctor.go:320` (`effectiveProfile`) — ignora erros, não valida
  existência, devolve `""` quando só o menu decidiria.

O comentário em `doctor.go:259-261` já admite a duplicação ("na mesma ordem do
launch — menos o menu"). É exatamente o tipo de regra que vai divergir na
próxima mudança: quem acrescentar uma quarta fonte de precedência quase
certamente vai editar só um dos dois.

### Proposta

Uma resolução só, com a origem explícita, no domínio:

```go
// internal/profile/select.go

type Source int
const (SourceNone Source = iota; SourceBinding; SourceEnv; SourceCurrent)

type Selection struct {
    Name   string
    Source Source
    Path   string // o .ocp, quando Source == SourceBinding
}

// Select aplica a precedência sem nunca interagir: devolve SourceNone quando
// só um menu decidiria.
func (s *Store) Select(cwd string) (Selection, error)
```

`selectProfile` vira "chama `Select`; se `SourceNone`, abre o menu; se
`SourceBinding`, imprime a nota" e `effectiveProfile` vira uma chamada direta.
O menu (`pickProfile`, `root.go:190`) continua onde está — é apresentação.

---

## P4 — Fluxo de criação unificado (reutilização)

### Problema

`new`, `import` e `clone` repetem o mesmo bloco de pós-criação, com diferenças
que são só de formatação:

```go
// commands.go:95-113 (new)         manage.go:51-74 (import)        commands.go:155-188 (clone)
if isolate { lines, err := isolateData(...); for _, l := range lines { Fprintf("  %s\n", l) } }
if strict  { lines, err := strictLines(...);  for _, l := range lines { Fprintf("  %s\n", l) } }
```

O `new` indenta com dois espaços, o `import` não indenta; o `clone` tem um
terceiro dialeto, com `--share-data`/`--no-strict`, e é o **único** que valida
flags contraditórias (`commands.go:138-143`). As flags são registradas três
vezes, apontando para as mesmas constantes de ajuda (`dataFlagHelp`,
`strictFlagHelp`).

Consequência prática: uma opção de perfil nova (P2) precisa ser lembrada em três
comandos, e a validação de contradição em um só deles já é uma inconsistência
existente — `ocp new --isolate-data --share-data` não é um erro hoje porque
`new` sequer tem `--share-data`.

### Proposta

Um valor de opções + um aplicador, compartilhados:

```go
// cmd/ocp/profileopts.go

type profileOpts struct {
    IsolateData, ShareData bool
    Strict, NoStrict       bool
}

func addProfileOptsFlags(cmd *cobra.Command, o *profileOpts, allowNegatives bool)
func (o profileOpts) validate() error   // contradições, em um lugar só

// apply liga/desliga o que foi pedido e devolve as linhas a imprimir.
// credSrc é a raiz XDG_DATA_HOME de onde herdar credenciais ("" = não herdar).
func (o profileOpts) apply(store *profile.Store, name, credSrc string) ([]string, error)
```

Com um `printLines(out, indent, lines)` (ou um pequeno `printer`), os três
comandos passam a terminar com as mesmas quatro linhas. `isolateData`
(`data.go:20`) e `strictLines` (`strict.go:20`) já são metade disso — só falta o
invólucro.

---

## P5 — Confirmação destrutiva compartilhada (reutilização)

### Problema

`rm` (`manage.go:101-149`) e `clear` (`manage.go:173-232`) implementam o mesmo
protocolo: montar a lista de alvos → se `--dry-run`, imprimir e sair → se não
`--force`, imprimir, perguntar, tratar "cancelado" → executar → resumir. São ~45
linhas quase idênticas, com as mesmas duas flags registradas duas vezes.

### Proposta

```go
// cmd/ocp/confirm.go

type destructive struct {
    Targets  []string
    DryRun   bool
    Force    bool
    Question string // "apagar?"
    Header   func(n int) string // "3 itens de "x" serão apagados:"
}

// run devolve false quando nada deve ser feito (dry-run ou cancelamento).
func (d destructive) run(cmd *cobra.Command) (bool, error)

func addDestructiveFlags(cmd *cobra.Command, dryRun, force *bool)
```

Os dois comandos ficam com o que realmente lhes é próprio: como montar os alvos
e o que fazer depois. Qualquer comando destrutivo futuro (`ocp data rm`, uma
poda de órfãos sugerida pelo `doctor`) nasce com dry-run e confirmação corretos.

Aproveitar para trocar `err != io.EOF` por `errors.Is(err, io.EOF)` em
`manage.go:267` — `root.go:215` já usa a forma correta.

---

## P6 — Erros de domínio em vez de texto formatado (modularidade)

### Problema

`profile.Remove` (`internal/profile/kind.go:224-236`) monta mensagem de usuário
em português dentro do pacote de domínio, incluindo acrobacias gramaticais:

```go
return nil, fmt.Errorf("%s\nnenhum%s %s neste perfil", msg,
    strings.TrimSuffix(k.Suffix(), "o"), singular)
```

O mesmo truque aparece do outro lado da fronteira, em `internal/cli/text.go:64`
(`pluralize`), e `Kind.Label()`/`Kind.Suffix()` (`kind.go:74,90`) são
apresentação pt-BR morando no domínio.

Três consequências:

1. `--json` não consegue reportar esse erro estruturadamente — a informação
   (quais nomes faltaram, quais existem) já foi triturada em texto.
2. O pacote `profile` não é reutilizável fora desta CLI em português.
3. A gramática vive em dois lugares e já divergiu em forma (`Suffix` +
   `TrimSuffix` no domínio, `feminine` no comando).

O próprio pacote já mostra o caminho certo: `NotFoundError` (`profile.go:47`) e
`ExistsError` (`profile.go:68`) carregam dados e o `Error()` só formata.

### Proposta

```go
// internal/profile/kind.go
type EntriesNotFoundError struct {
    Kind      Kind
    Missing   []string
    Available []string
}
```

O `Error()` fica genérico e o `cmd` renderiza em pt-BR — junto com `feminine`,
`los`, `pluralize` e `count`, que se juntam em um único `cmd/ocp/text.go` (ou
`internal/cli/text`). `Kind.Label()` e `Kind.Suffix()` saem do domínio e viram
dados do `kindSpec` de P1, consumidos só pela camada de texto.

---

## P7 — Camada de apresentação: view model + renderers (manutenibilidade)

### Problema

Todo comando de leitura repete a bifurcação `if asJSON { ... } else { ... }`,
recalculando os mesmos dados de formas diferentes:

- `list` (`commands.go:28-49`) declara um `type row struct` **anônimo, inline**,
  enquanto `show` usa `profileJSON` (`jsonout.go:30`) — os campos `name` e
  `current` estão definidos duas vezes.
- `show` percorre `AllKinds` duas vezes, uma para o JSON (`show.go:39-46`) e
  outra para o texto (`show.go:80-87`).
- `dataRows` (`show.go:100`) e `dataDetail` (`show.go:120`) são a mesma
  informação, escrita duas vezes, com o comentário admitindo isso ("é a mesma
  informação de dataRows, na forma serializável").
- `doctor` já resolveu isso direito: acumula `[]check` e tem `render` +
  serialização do mesmo dado (`doctor.go:86-145`). Vale generalizar o padrão que
  o próprio código já descobriu.

O risco concreto é o JSON e o texto divergirem, justamente no que o comentário
de `jsonout.go:5-8` chama de "contrato com scripts".

### Proposta

Montar o dado uma vez, renderizar duas:

```go
// cmd/ocp/render.go

type view interface {
    JSON() any
    Text(w io.Writer) error
}

func render(cmd *cobra.Command, asJSON bool, v view) error {
    if asJSON { return writeJSON(cmd.OutOrStdout(), v.JSON()) }
    return v.Text(cmd.OutOrStdout())
}
```

`profileView`, `listView` e `entriesView` implementam `view`; `dataRows`/
`dataDetail` colapsam em um `dataView` com dois métodos. Como bônus, os testes
de JSON (`jsonout_test.go`) passam a poder verificar as duas saídas a partir do
mesmo valor.

---

## P8 — `internal/xdg` e o fim das duplicações de ambiente (reutilização)

### Problema

Quatro duplicações mecânicas, todas verificáveis:

1. **Manipulação de `[]string` de ambiente:** `sandbox.withEnv`
   (`home.go:223`) e `cmdutil.WithEnv` (`launcher.go:94`) são a mesma função,
   escrita duas vezes (uma com `strings.HasPrefix`, outra com fatiamento
   manual). `sandbox.lookupEnv` (`home.go:213`) não tem par público.
2. **`vcs.IsRepoRoot`:** o mesmo laço de subida até a raiz do repositório está
   escrito duas vezes, em `internal/sandbox/cwd.go:52` e
   `internal/profile/bind.go:64`.
3. **Chaves XDG cruas** espalhadas por quatro arquivos: `profile.go:425`,
   `data.go:107`, `home.go:188-208`, `launch.go:84`.
4. **Descoberta de diretório base:** `DefaultConfigDir` (`profile.go:424`) e
   `DefaultDataHome` (`data.go:106`) têm corpo idêntico com outra variável e
   outro fallback; os fallbacks reaparecem uma terceira vez em `home.go:193-195`.

### Proposta

Um pacote pequeno e sem dependências:

```go
// internal/xdg
const (ConfigHome = "XDG_CONFIG_HOME"; DataHome = "XDG_DATA_HOME"; ...)

func Base(key, fallback string) (string, error)     // $KEY ou ~/fallback
func Set(env []string, key, value string) []string  // ex-WithEnv/withEnv
func Lookup(env []string, key string) string
```

E `internal/vcs` (ou uma função exportada em `sandbox`) com o `IsRepoRoot`.
`profile.DefaultConfigDir`/`DefaultDataHome` viram uma linha cada e continuam
sendo a API pública do domínio.

Aproveitar para nomear as permissões, hoje 17 literais espalhados
(7× `0o644`, 5× `0o700`, 5× `0o755`):

```go
const (
    dirPerm     = 0o755 // diretórios de configuração
    privatePerm = 0o700 // HOME sombra e dados isolados
    filePerm    = 0o644
)
```

---

## P9 — `doctor` como registro de checagens (extensibilidade)

### Problema

`newDoctorCmd` (`doctor.go:37-53`) chama sete funções em sequência fixa, cada
uma com sua própria assinatura e cada uma refazendo o trabalho de ambiente:
`checkBinding` chama `os.Getwd` (`:203`), `checkCwd` chama de novo (`:230`) e
`effectiveProfile` uma terceira vez (`:263`). Uma checagem nova exige editar o
`RunE`, e nenhuma delas é testável isoladamente sem montar o comando inteiro.

Há também um vazamento de camada: `shadowLink` (`doctor.go:369`) conhece o
layout interno do sandbox (`.config/opencode`) — conhecimento que pertence a
`internal/sandbox`, onde `Build` o monta (`home.go:101`).

### Proposta

```go
// cmd/ocp/doctor.go

type checkCtx struct {
    Store    *profile.Store
    Cwd      string
    RealHome string
    Names    []string // perfis, já listados uma vez
}

type diagnostic struct {
    Section string
    Run     func(*checkCtx, *report)
}

var diagnostics = []diagnostic{
    {"ambiente", checkBin},
    {"ambiente", checkRoot},
    // ...
    {"perfis", checkProfiles},
}
```

O `RunE` monta o `checkCtx` (um `os.Getwd`, um `os.UserHomeDir`) e itera. Cada
checagem vira testável com um `report` vazio e um contexto sintético — sem
`t.Chdir`. Mover `shadowLink` para `sandbox.LinkTarget(shadowHome)` fecha o
vazamento e deixa a validação do sandbox junto de quem o constrói.

---

## P10 — Fim do pacote guarda-chuva `cmdutil` (modularidade)

### Problema

`internal/cmdutil` acumula quatro responsabilidades sem relação entre si:

| Arquivo | Responsabilidade |
|---|---|
| `cmdutil.go` | injeção de dependência (`Env`) + completion do cobra |
| `launcher.go` | execução de processo (`Launcher`, `ExitError`, `LookBin`) |
| `launch.go` | política de launch (`LaunchOptions`, `LaunchEnv`, avisos) |
| `rename.go` | integração com tmux/terminal |

Pacotes `util` tendem a virar dependência de todo mundo e a não ter critério
para dizer o que entra. Aqui já há um sintoma: `launch.go` importa
`sandbox` **e** `profile`, e é o único ponto onde a política de isolamento é
decidida — o que, na prática, faz de `cmdutil` a camada de aplicação do
programa, com um nome que não diz isso.

Além disso, os treze arquivos de comando vivem em `package main`
(`cmd/ocp/*.go`), então nada ali pode ser importado — nem por testes de
integração externos, nem por um eventual segundo binário.

### Proposta (opcional, maior diff)

```
internal/launch/   LaunchOptions, LaunchEnv, Launcher, ExitError, LookBin[For], WarnCwdLeak
internal/term/     RenameWindow, isTerminal
internal/cli/      Env, NewRootCmd, comandos, completion, render, text
cmd/ocp/main.go    ~20 linhas: monta o Env, chama cli.NewRootCmd, propaga o código de saída
```

O ganho não é estético: com os comandos em `internal/cli`, a completion e o
render passam a ser testáveis fora do `main`, e a fronteira "política de launch"
ganha um nome próprio, que é onde mora a parte mais delicada do projeto (HOME
sombra, XDG, modo estrito).

Se o custo parecer alto para o tamanho atual, o subconjunto que vale sozinho é
renomear `cmdutil` → `launch` e mover `rename.go` para fora.

---

## P11 — Seams para `cwd` e `home` (manutenibilidade)

### Problema

`os.Getwd()` é chamado em 6 pontos de produção e `os.UserHomeDir()` em 7,
sempre direto. Isso amarra o comportamento ao estado do processo: os testes
precisam de `t.Chdir`/`t.Setenv("HOME")`, e checagens como `checkCwd` só podem
ser exercitadas indiretamente. O projeto já tem o padrão certo em outro lugar —
`Env.Launcher` (`cmdutil.go:15`) existe exatamente para tirar o `syscall.Exec`
do caminho dos testes.

### Proposta

Estender o `Env` com as duas funções, com padrão de produção:

```go
type Env struct {
    Store    *profile.Store
    Launcher Launcher
    Getwd    func() (string, error) // padrão: os.Getwd
    Home     func() (string, error) // padrão: os.UserHomeDir
}
```

Combina naturalmente com o `checkCtx` de P9 e com o `Select(cwd)` de P3 — os
dois já recebem o cwd como parâmetro em vez de descobri-lo.

---

## P12 — Ajustes pontuais

1. **`strictTemplate` duplica `StrictEnv`.** O texto do marcador
   (`options.go:34-46`) lista à mão as variáveis que `StrictEnv`
   (`options.go:82`) define. Gerar o trecho a partir do slice elimina a chance
   de divergirem quando uma variável for acrescentada.

2. **Loop manual de flags do root.** `runRoot` (`root.go:94-118`) interpreta
   `--shared`, `--strict` e `--no-rename` em um `switch` — necessário por causa
   do `DisableFlagParsing`, mas uma tabela
   `map[string]func(*rootFlags)` deixaria a adição de uma flag ser uma linha, e
   o help (`rootLong:28-31`) poderia ser gerado a partir dela em vez de mantido
   em paralelo.

3. **Wrappers de listagem sem uso em produção.** `ListAgents`, `ListSkills`,
   `ListCommands`, `ListPlugins` e os tipos `Agent`, `Skill`, `Command`,
   `Plugin` (`agent.go`, `skill.go`, `command.go`, `plugin.go`, ~108 linhas)
   são referenciados **apenas por testes** — a produção usa `profile.List` com
   `Kind`. Decidir explicitamente: ou são a API pública tipada do pacote (e aí
   merecem ser usadas), ou saem, com os testes migrando para `List`. Hoje são
   quatro cópias da mesma conversão de `[]Entry`.

4. **`errors.Is` em `confirm`.** `manage.go:267` compara `err != io.EOF`
   diretamente.

5. **README de 30 KB.** É a documentação do projeto inteiro em um arquivo. Um
   `docs/` com `isolamento.md`, `perfis.md` e `receitas.md`, e um README que
   aponta para eles, reduz o custo de manter cada seção — em particular as que
   citam versões medidas do opencode (`options.go:80`, `cwd.go:20`), que
   envelhecem.

---

## O que já está bem e não deve mudar

Vale registrar, para que um refactor não desfaça decisões corretas:

- **`internal/sandbox` é o melhor pedaço do projeto.** Fronteira nítida, sem
  dependência de `profile` nem de cobra, com o *porquê* documentado no
  cabeçalho (`home.go:1-25`) — inclusive a versão do opencode em que o
  comportamento foi verificado.
- **Erros de domínio com dados** (`NotFoundError` carregando `Available`) — é o
  padrão que P6 apenas estende.
- **Marcadores dentro do perfil, e não em um índice na raiz.** O comentário de
  `options.go:11-12` explica a consequência: `clone`/`import`/`mv`/`rm` herdam
  o comportamento de graça. É uma boa decisão de design.
- **`Move` com desfazimento** (`move.go:45-48`) — o `undo` no caminho de erro é
  cuidado real com dados insubstituíveis.
- **Densidade de comentários explicando decisões, não mecânica.** Manter o
  estilo em qualquer código novo.

---

## Roadmap sugerido

Cada etapa é independente e mantém `go test ./...` verde — o critério de aceite
de todas elas é **não precisar alterar os testes existentes** (exceto P12.3,
cuja proposta é justamente decidir sobre testes que sustentam código morto).

**Etapa 1 — limpeza sem risco (~meio dia) — ✅ concluída**
P8 (`xdg`, `isRepoRoot`, permissões), P12.1, P12.4, decisão sobre P12.3.

O que foi feito:

- `internal/xdg` — constantes das raízes XDG, `Base` (variável ou fallback no
  home), `ExpandHome`, `Set`/`Lookup` sobre `[]string` de ambiente.
  `DefaultRoot`, `DefaultConfigDir` e `DefaultDataHome` viraram uma linha cada;
  `cmdutil.WithEnv` e `sandbox.withEnv`/`lookupEnv` deixaram de existir.
- `internal/vcs` — `IsRepoRoot` em um lugar só, consumido por `profile` e
  `sandbox`, com teste cobrindo o caso de worktree (`.git` como arquivo).
- Permissões nomeadas (`dirPerm`, `privatePerm`, `filePerm`) em `profile` e
  `sandbox`; `Store.EnsureDataDir` unificou a criação do diretório de dados,
  que era feita com literais iguais em dois caminhos diferentes.
- `strictText()` gera o `.ocp-strict` a partir de `StrictEnv` (agora
  `[]StrictVar`, com a nota de cada variável) — saída byte a byte idêntica à do
  template que existia antes.
- **Decisão sobre P12.3:** removidos. `ListAgents`/`ListSkills`/`ListCommands`/
  `ListPlugins` e os tipos `Agent`/`Skill`/`Command`/`Plugin` não tinham
  consumidor de produção e, sendo `internal/`, não podem ter um externo; os
  testes migraram para `List`/`Entry` sem perder cobertura.

**Etapa 2 — as duplicações que mais doem (~1 dia) — ✅ concluída**
P2 (marcadores), P5 (confirmação), P3 (resolução do perfil).

O que foi feito:

- `internal/profile/marker.go` — `hasMarker`/`readMarker`/`putMarker`/
  `dropMarker`/`toggleMarker` sobre um `marker` declarado por opção. `Strict`,
  `DataIsolated` e `Bin` viraram uma linha cada; `SetStrict`, `SetDataIsolated`
  e `SetBin`, duas. As mensagens de erro continuam específicas de cada opção
  (`on`/`off` no marcador), e o `after` do `.ocp-data` preserva a criação do
  diretório logo depois de ligar.
- `cmd/ocp/confirm.go` — `destructive` com `Targets`/`DryRun`/`Force`/`Header`
  e `addDestructiveFlags`. `rm` e `clear` perderam ~45 linhas de protocolo
  duplicado e ficaram só com o que lhes é próprio: montar os alvos e apagar.
  `confirm` (a pergunta) virou `askYesNo`, para não colidir com o método.
- `internal/profile/select.go` — `Select(cwd)` devolve `Selection{Name, Source,
  Path}` com a precedência inteira. `root.selectProfile` e
  `doctor.effectiveProfile` passaram a consumi-la; a diferença entre os dois
  ficou explícita e deliberada: o launch trata `SourceCurrent` como "abre o
  menu", o doctor a aceita como resposta. Sete testes novos fixam a ordem.

As saídas de `rm`/`clear` (dry-run, confirmação, cancelamento) foram conferidas
byte a byte contra as anteriores.

**Etapa 3 — extensibilidade (~1–2 dias) — ✅ concluída**
P1 (tabela de `Kind`), P4 (opções de criação), P9 (registro do doctor), com P6
(erros de domínio) puxado para junto do P1 — montar a tabela sem antes tirar o
português do domínio duplicaria os rótulos.

O que foi feito:

- `kindSpecs` é a tabela única: `AllKinds`, `ParseKind`, `Dirs`, `PrimaryDir` e
  `CLIName` derivam dela, e `scanEntry` resolve o que é comum (entradas
  ocultas, symlink para diretório) e delega ao `scanner` do tipo
  (`scanMarkdown`, `scanSkill`, `scanPlugin`). Os cinco `switch k` sumiram,
  junto com o mapa `kindUse` da CLI.
- `EntriesNotFoundError{Kind, Missing, Available}` substitui a frase montada
  dentro de `Remove`. O `Error()` do domínio é neutro; `cmd/ocp/text.go`
  concentra os rótulos, a concordância (`agree`, `none`, `the`, `n`) e o
  `describe` que transforma o erro em mensagem. `Kind.Label()` e `Kind.Suffix()`
  deixaram de existir.
- `profileOpts` com `validate`/`apply`/`addProfileOptsFlags`: `new`, `import` e
  `clone` terminam pelo mesmo caminho, e a validação das flags contraditórias
  passou a valer para os três — antes só o clone a tinha.
- `checkCtx` + `diagnostics`: o doctor descobre o ambiente uma vez (fim das
  três chamadas a `os.Getwd`) e itera uma lista de checagens. `sandbox.LinkTarget`
  recebeu o conhecimento do layout do HOME sombra, que estava no `cmd`.
- A lista de diretórios impressa por `ocp new` passou a sair de `AllKinds` —
  era o último ponto que precisaria ser editado à mão ao acrescentar um tipo.

**Verificação da promessa do P1:** acrescentei um `KindMCP` temporário (uma
entrada em `kindSpecs`) e, sem tocar em mais nada, ganhei `ocp mcps`,
`ocp mcps rm`, `--only mcps`, a contagem no `show` e o diretório criado pelo
`new`. As mensagens saíram com o identificador do tipo, porque `kindTexts` não
tinha a linha dele — que é exatamente o comportamento documentado. O
experimento foi revertido.

**Etapa 4 — camadas — ✅ concluída**
P7 (view/render), P11 (seams) e P10 (redesenho de pacotes). P6 saiu daqui: foi
feito junto com o P1, na etapa 3.

O que foi feito:

- `cmd/ocp/render.go` (hoje `internal/cli/render.go`) define `view` com `JSON()`
  e `Text(w)`, e `render(cmd, asJSON, v)` escolhe. `listView`, `showView`,
  `entriesView` e o próprio `report` do doctor a implementam. O `show` parou de
  percorrer os tipos duas vezes, e `dataRows`/`dataDetail` viraram um
  `dataView` com dois métodos.
- `Env` ganhou `Getwd` e `Home` como campos, com `Cwd()`/`RealHome()` para quem
  tolera não saber. `WarnCwdLeak` recebe cwd e home em vez de descobri-los, e
  `LaunchEnv` virou `launch.Environ(store, name, dir, realHome, opts)`. Os
  testes do aviso deixaram de usar `os.Chdir` e `t.Setenv("HOME")` — descrevem
  o ambiente e rodam sem disputar estado global.
- Os pacotes ficaram assim:

  ```
  internal/launch/   binário, ambiente do launch, HOME sombra, aviso de cwd
  internal/term/     renomeação da janela (tmux e OSC 2)
  internal/cli/      Env, comandos, completion, render, texto pt-BR
  cmd/ocp/main.go    15 linhas: versão de build e código de saída
  ```

  `cmdutil` deixou de existir. A tradução de erro para código de saída virou
  `cli.Run`, que é testável — e ganhou teste, coisa que o `main()` não tinha.

Os dois formatos de saída de `list`, `show`, `agents` e `doctor` foram
conferidos contra os anteriores, campo a campo.
