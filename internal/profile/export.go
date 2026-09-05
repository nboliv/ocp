package profile

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const exportManifest = "ocp-export.json"

type exportManifestData struct {
	Name       string    `json:"name"`
	OCPVersion string    `json:"ocp_version"`
	ExportedAt time.Time `json:"exported_at"`
}

// Export writes a profile as a gzip-compressed tar archive.
func (s *Store) Export(name string, w io.Writer) error {
	dir, err := s.Resolve(name)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	manifest, err := json.Marshal(exportManifestData{Name: name, OCPVersion: "0.1.0", ExportedAt: time.Now().UTC()})
	if err == nil {
		err = writeTarBytes(tw, exportManifest, manifest, 0o644)
	}
	if err == nil {
		err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if path == dir {
				return nil
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			if d.IsDir() && (ImportSkip(d.Name()) || d.Name() == homesDir || d.Name() == dataDir) {
				return fs.SkipDir
			}
			if ImportSkip(d.Name()) || d.Name() == homesDir || d.Name() == dataDir {
				return nil
			}
			return addTarEntry(tw, path, filepath.ToSlash(rel), d)
		})
	}
	if closeErr := tw.Close(); err == nil {
		err = closeErr
	}
	if closeErr := gz.Close(); err == nil {
		err = closeErr
	}
	return err
}

func writeTarBytes(tw *tar.Writer, name string, data []byte, mode int64) error {
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(data))}); err != nil {
		return err
	}
	_, err := tw.Write(data)
	return err
}

func addTarEntry(tw *tar.Writer, path, name string, d fs.DirEntry) error {
	info, err := d.Info()
	if err != nil {
		return err
	}
	h := &tar.Header{Name: name, Mode: int64(info.Mode().Perm()), ModTime: info.ModTime()}
	switch {
	case d.IsDir():
		h.Typeflag = tar.TypeDir
		h.Name += "/"
	case info.Mode()&os.ModeSymlink != 0:
		h.Typeflag = tar.TypeSymlink
		h.Linkname, err = os.Readlink(path)
	default:
		h.Size = info.Size()
	}
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(h); err != nil {
		return err
	}
	if h.Typeflag == tar.TypeReg {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(tw, f)
		return err
	}
	return nil
}

// ExtractTarGz extracts an archive into dir, rejecting path traversal.
func ExtractTarGz(src io.Reader, dir string) error {
	gz, err := gzip.NewReader(src)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Clean(filepath.FromSlash(h.Name))
		if name == "." || filepath.IsAbs(name) || name == ".." || strings.HasPrefix(name, ".."+string(filepath.Separator)) {
			return fmt.Errorf("archive entry escapes destination: %s", h.Name)
		}
		target := filepath.Join(dir, name)
		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(target, 0o755)
		case tar.TypeSymlink:
			if err = os.MkdirAll(filepath.Dir(target), 0o755); err == nil {
				err = os.Symlink(h.Linkname, target)
			}
		case tar.TypeReg, tar.TypeRegA:
			if err = os.MkdirAll(filepath.Dir(target), 0o755); err == nil {
				var f *os.File
				f, err = os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(h.Mode))
				if err == nil {
					_, err = io.Copy(f, tr)
					cerr := f.Close()
					if err == nil {
						err = cerr
					}
				}
			}
		default:
			err = fmt.Errorf("unsupported archive entry: %s", h.Name)
		}
		if err != nil {
			return err
		}
	}
}

func ValidateImportedProfile(dir string) error {
	if _, err := os.Stat(filepath.Join(dir, ConfigFile)); err == nil {
		return nil
	}
	for _, k := range AllKinds {
		if hasKindDir(dir, k) {
			return nil
		}
	}
	return fmt.Errorf("import source is not an OpenCode profile")
}
