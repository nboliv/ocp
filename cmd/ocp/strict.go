package main

import (
	"fmt"

	"github.com/nboliv/ocp/internal/profile"
)

// strictFlagHelp é o texto da flag que liga o modo estrito. Aparece em
// "ocp new", "ocp import" e "ocp clone", então vale ser um só.
const strictFlagHelp = "ignora as skills e a configuração que o opencode " +
	"acharia subindo do diretório de trabalho (.claude, .agents e .opencode)"

// strictLines liga ou desliga o modo estrito de um perfil recém-criado e
// devolve o que imprimir para o usuário.
//
// Ligar tem um custo que precisa aparecer: as skills que o perfil tenha em
// .agents (instaladas com "npx skills") deixam de carregar junto com as de
// fora, porque a chave do OpenCode que as ignora não distingue a origem.
func strictLines(store *profile.Store, name string, on bool) ([]string, error) {
	if err := store.SetStrict(name, on); err != nil {
		return nil, err
	}
	if !on {
		return nil, nil
	}
	lines := []string{"modo estrito ligado (marcador " + profile.StrictMarker + ")"}

	entries, err := profile.ListAgentSkills(store.Path(name))
	if err != nil {
		return nil, err
	}
	if len(entries) > 0 {
		lines = append(lines, fmt.Sprintf(
			"atenção: %s em .agents/skills deixam de carregar neste modo",
			count(len(entries), "skill", "skills")))
	}
	return lines, nil
}
