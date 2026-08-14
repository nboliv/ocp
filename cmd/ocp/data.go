package main

import (
	"fmt"
	"strings"

	"github.com/nboliv/ocp/internal/profile"
)

// dataFlagHelp é o texto das flags que ligam o isolamento de dados. Ele aparece
// em "ocp new", "ocp import" e "ocp clone", então vale a pena ser um só.
const dataFlagHelp = "dá ao perfil credenciais, sessões e histórico próprios " +
	"(o padrão é compartilhá-los com o home real)"

// isolateData liga o isolamento de dados de um perfil recém-criado e, quando
// srcData aponta para uma raiz XDG_DATA_HOME, copia as credenciais de lá — para
// que o perfil novo já nasça autenticado em vez de exigir um login imediato.
//
// Devolve as linhas a imprimir para o usuário, na ordem.
func isolateData(store *profile.Store, name, srcData string) ([]string, error) {
	if err := store.SetDataIsolated(name, true); err != nil {
		return nil, err
	}
	dataHome := store.DataPath(name)
	lines := []string{"dados isolados em " + dataHome}

	if srcData != "" {
		copied, err := profile.SeedCredentials(dataHome, srcData)
		if err != nil {
			return nil, err
		}
		if len(copied) > 0 {
			lines = append(lines, fmt.Sprintf("credenciais copiadas de %s: %s",
				srcData, strings.Join(copied, ", ")))
		}
	}
	if len(profile.CredentialsPresent(dataHome)) == 0 {
		lines = append(lines, fmt.Sprintf("sem credenciais ainda — autentique na primeira execução (ocp %s)", name))
	}
	return lines, nil
}

// credentialSource devolve a raiz XDG_DATA_HOME de onde herdar as credenciais
// ao criar um perfil a partir de src: os dados do próprio src, se ele for
// isolado, ou os dados reais do OpenCode.
func credentialSource(store *profile.Store, src string) (string, error) {
	if src != "" && store.DataIsolated(src) {
		return store.DataPath(src), nil
	}
	return profile.DefaultDataHome()
}
