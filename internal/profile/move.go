package profile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Move renomeia um perfil, levando junto tudo que é indexado pelo nome dele.
//
// Renomear é mais do que mover o diretório: o agente principal, o
// "default_agent" do opencode.json, os dados isolados e o registro de perfil
// atual são todos derivados do nome. Sem isso, "ocp clone x y && ocp rm x"
// seria a única forma de renomear — e ela duplica os dados isolados no
// caminho, que é justamente o que não se pode duplicar.
//
// O HOME sombra não é movido, e sim descartado: ele só contém symlinks e é
// remontado do zero no próximo launch.
func (s *Store) Move(src, dst string) (string, error) {
	if err := ValidateName(dst); err != nil {
		return "", err
	}
	srcDir, err := s.Resolve(src)
	if err != nil {
		return "", err
	}
	if src == dst {
		// Renomear para o mesmo nome não é erro, apenas não faz nada.
		return srcDir, nil
	}

	dstDir := s.Path(dst)
	if _, err := os.Stat(dstDir); err == nil {
		return "", &ExistsError{Name: dst, Dir: dstDir}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}

	if err := os.Rename(srcDir, dstDir); err != nil {
		return "", fmt.Errorf("não foi possível renomear o perfil: %w", err)
	}
	// A partir daqui o perfil já está no lugar novo: qualquer falha desfaz o
	// rename para não deixar o perfil pela metade.
	undo := func(cause error) (string, error) {
		os.Rename(dstDir, srcDir)
		return "", cause
	}

	// Os dados isolados são reais e insubstituíveis — precisam acompanhar o
	// nome, senão o perfil renomeado abre deslogado e o diretório antigo vira
	// órfão com credenciais dentro.
	srcData, dstData := s.DataPath(src), s.DataPath(dst)
	if _, err := os.Stat(srcData); err == nil {
		if err := os.Rename(srcData, dstData); err != nil {
			return undo(fmt.Errorf("não foi possível mover os dados do perfil: %w", err))
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return undo(err)
	}

	if err := renameAgent(dstDir, src, dst); err != nil {
		return undo(err)
	}
	if err := setDefaultAgent(dstDir, dst); err != nil {
		return undo(err)
	}
	// O marcador de dados cita o caminho antigo no texto; reescrevê-lo mantém a
	// explicação verdadeira.
	if s.DataIsolated(dst) {
		if err := s.SetDataIsolated(dst, true); err != nil {
			return undo(err)
		}
	}

	// Só symlinks: apagar não toca em nada de verdade.
	if err := os.RemoveAll(s.HomePath(src)); err != nil {
		return "", fmt.Errorf("não foi possível remover o HOME sombra antigo: %w", err)
	}
	if current, _ := s.Current(); current == src {
		if err := s.SetCurrent(dst); err != nil {
			return "", err
		}
	}
	return dstDir, nil
}
