package workspace

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/TheBeeMaster/OAF/packages/engine/config"
)

// openRepo opens the repository root so that configuration reads cannot
// escape it, neither through ".." segments nor through symbolic links.
func openRepo(root string) (*os.Root, error) {
	return os.OpenRoot(root)
}

// repoRel validates a repository-relative, slash-separated directory from
// configuration and returns it cleaned for use with an fs.FS.
func repoRel(dir string) (string, error) {
	clean := path.Clean(dir)
	if !filepath.IsLocal(filepath.FromSlash(clean)) {
		return "", fmt.Errorf("%q must be a relative path inside the repository", dir)
	}
	return clean, nil
}

// readRepoFile reads a repository-relative file through r, enforcing the
// configuration document size limit.
func readRepoFile(r *os.Root, rel string) ([]byte, error) {
	f, err := r.Open(filepath.FromSlash(rel))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, config.MaxDocumentBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > config.MaxDocumentBytes {
		return nil, fmt.Errorf("%s exceeds %d bytes", rel, config.MaxDocumentBytes)
	}
	return data, nil
}

// subFS returns the repository-relative directory dir of r as an fs.FS.
func subFS(r *os.Root, dir string) (fs.FS, error) {
	return fs.Sub(r.FS(), dir)
}
