package distro

import (
	"fmt"
	"os"
	"strings"
)

const OsReleaseFile = "/etc/os-release"

type ReleaseReader struct {
	file string
}

func NewReleaseReader(file string) *ReleaseReader {
	return &ReleaseReader{file: file}
}

func (r *ReleaseReader) Read() (*Release, error) {
	content, err := os.ReadFile(r.file)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	for _, line := range strings.Split(string(content), "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if !found {
			continue
		}
		values[key] = strings.Trim(value, `"'`)
	}
	release := &Release{
		Id:         values["ID"],
		VersionId:  values["VERSION_ID"],
		Codename:   values["VERSION_CODENAME"],
		PrettyName: values["PRETTY_NAME"],
	}
	if release.Codename == "" {
		return nil, fmt.Errorf("%s has no VERSION_CODENAME", r.file)
	}
	return release, nil
}
