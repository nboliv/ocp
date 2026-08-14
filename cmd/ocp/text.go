package main

// Texto em português.
//
// Rótulos, concordância e as frases que dependem do tipo moram aqui, e não no
// pacote profile: são a única parte do ocp que mudaria se o idioma mudasse. O
// domínio carrega dados — profile.EntriesNotFoundError diz quais nomes faltam,
// não como contar isso a alguém — e esta camada os transforma em frases.

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nboliv/ocp/internal/profile"
)

// kindText são os rótulos de um tipo de configuração.
type kindText struct {
	singular string
	plural   string
	// feminine muda a concordância: "nenhuma skill", "nenhum agente".
	feminine bool
}

// kindTexts dá nome aos tipos declarados em profile.AllKinds. Um tipo novo
// aparece aqui com uma linha; sem ela, as mensagens saem com o identificador do
// tipo — feio, mas não quebra nada.
var kindTexts = map[profile.Kind]kindText{
	profile.KindAgent:   {singular: "agente", plural: "agentes"},
	profile.KindSkill:   {singular: "skill", plural: "skills", feminine: true},
	profile.KindCommand: {singular: "comando", plural: "comandos"},
	profile.KindPlugin:  {singular: "plugin", plural: "plugins"},
}

func textFor(k profile.Kind) kindText {
	if t, ok := kindTexts[k]; ok {
		return t
	}
	return kindText{singular: string(k), plural: string(k)}
}

// agree concorda um adjetivo com o gênero do tipo: agree("removid") devolve
// "removida" para skills e "removido" para o resto.
func (t kindText) agree(stem string) string {
	if t.feminine {
		return stem + "a"
	}
	return stem + "o"
}

// none devolve "nenhuma" para skills e "nenhum" para o resto.
func (t kindText) none() string {
	if t.feminine {
		return "nenhuma"
	}
	return "nenhum"
}

// the enumera o tipo com artigo: "as skills", "os agentes".
func (t kindText) the() string {
	if t.feminine {
		return "as " + t.plural
	}
	return "os " + t.plural
}

// n concorda o número com o tipo: "1 skill", "3 skills".
func (t kindText) n(count int) string {
	return fmt.Sprintf("%d %s", count, pluralize(count, t.singular, t.plural))
}

// describe traduz os erros que o domínio devolve como dados para a mensagem
// que o usuário vê. Erros de outro tipo passam intactos.
func describe(err error) error {
	var missing *profile.EntriesNotFoundError
	if !errors.As(err, &missing) {
		return err
	}
	t := textFor(missing.Kind)
	msg := fmt.Sprintf("%s não %s: %s",
		t.singular, t.agree("encontrad"), strings.Join(missing.Missing, ", "))

	if len(missing.Available) == 0 {
		return fmt.Errorf("%s\n%s %s neste perfil", msg, t.none(), t.singular)
	}
	return fmt.Errorf("%s\n%s disponíveis:\n  %s",
		msg, t.plural, strings.Join(missing.Available, "\n  "))
}

// capitalize sobe a primeira letra, para quando a frase começa com um rótulo.
func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func pluralize(n int, singular, plural string) string {
	if n == 1 {
		return singular
	}
	return plural
}

// count formata "1 perfil" / "3 perfis".
func count(n int, singular, plural string) string {
	return fmt.Sprintf("%d %s", n, pluralize(n, singular, plural))
}
