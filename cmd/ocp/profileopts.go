package main

// Opções de perfil na hora de criar.
//
// "ocp new", "ocp import" e "ocp clone" criam um perfil de três jeitos
// diferentes, mas terminam igual: ligando (ou não) o isolamento de dados e o
// modo estrito, e contando ao usuário o que foi feito. Antes, cada comando
// tinha a sua cópia desse fim — e só o clone validava as flags que se
// contradizem, porque só ele tinha as duas formas.
//
// O que varia de verdade fica com o comando: de onde herdar as credenciais, e
// se as formas negativas fazem sentido. Elas só fazem no clone, que é o único
// com uma origem a contrariar.

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/profile"
)

// profileOpts são as decisões que um comando de criação toma sobre o perfil.
type profileOpts struct {
	isolateData bool
	shareData   bool
	strict      bool
	noStrict    bool
}

// addProfileOptsFlags pendura as flags de opção de perfil. negatives liga as
// formas que contrariam a origem, que só o clone tem.
func addProfileOptsFlags(cmd *cobra.Command, o *profileOpts, negatives bool) {
	cmd.Flags().BoolVar(&o.isolateData, "isolate-data", false, dataFlagHelp)
	cmd.Flags().BoolVar(&o.strict, "strict", false, strictFlagHelp)
	if !negatives {
		return
	}
	cmd.Flags().BoolVar(&o.shareData, "share-data", false,
		"força o clone a compartilhar os dados, mesmo que a origem os isole")
	cmd.Flags().BoolVar(&o.noStrict, "no-strict", false,
		"força o clone a não usar o modo estrito, mesmo que a origem use")
}

// validate rejeita as combinações que se contradizem.
func (o profileOpts) validate() error {
	if o.isolateData && o.shareData {
		return fmt.Errorf("--isolate-data e --share-data se contradizem")
	}
	if o.strict && o.noStrict {
		return fmt.Errorf("--strict e --no-strict se contradizem")
	}
	return nil
}

// apply aplica as opções ao perfil recém-criado e devolve as linhas a imprimir.
//
// credSrc é a raiz XDG_DATA_HOME de onde herdar as credenciais, ou "" para não
// herdar nenhuma — um perfil criado do zero não tem de onde.
//
// O perfil pode chegar aqui já marcado: os marcadores são arquivos dentro do
// perfil, então clone e import os copiam junto com o resto. Quando isso
// acontece, a marca vale como se a opção tivesse sido pedida — foi o que a
// origem decidiu.
func (o profileOpts) apply(store *profile.Store, name, credSrc string) ([]string, error) {
	var lines []string

	switch {
	case o.shareData:
		if err := store.SetDataIsolated(name, false); err != nil {
			return nil, err
		}
		lines = append(lines, "dados compartilhados com o home real")
	case o.isolateData || store.DataIsolated(name):
		isolated, err := isolateData(store, name, credSrc)
		if err != nil {
			return nil, err
		}
		lines = append(lines, isolated...)
	}

	switch {
	case o.noStrict:
		if err := store.SetStrict(name, false); err != nil {
			return nil, err
		}
		lines = append(lines, "modo estrito desligado")
	case o.strict:
		strict, err := strictLines(store, name, true)
		if err != nil {
			return nil, err
		}
		lines = append(lines, strict...)
	}
	return lines, nil
}

// printLines escreve o resultado de apply.
//
// O recuo é do comando: "ocp new" e "ocp clone" já estão listando o que
// criaram, e essas linhas entram na lista; o "ocp import" as escreve soltas.
func printLines(out io.Writer, indent string, lines []string) {
	for _, l := range lines {
		fmt.Fprintf(out, "%s%s\n", indent, l)
	}
}
