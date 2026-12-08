package main

import (
	"context"
	"slices"
	"strings"

	"ofam.dev/o-json/subsystems/catalog"
)

// readerCatalogDefinitions feeds the existing reader API from the same
// definition registry used by configuration inspection and property edits.
func readerCatalogDefinitions(dir string) ([]Reader, error) {
	registry := catalog.New(catalog.Dependencies{Atoms: appAtoms()})
	definitions, err := registry.Load(context.Background(), catalog.ConfigSource{
		Packaged: appConfigFiles, ConfigDir: dir, ReaderDirs: userReaderDirs(dir),
		Contributions: frameworkLayers(),
	})
	if err != nil {
		return nil, err
	}
	profiles := decodeDefinitions[Reader](definitions, "reader")
	slices.SortStableFunc(profiles, func(a, b Reader) int { return strings.Compare(a.Name, b.Name) })
	return profiles, nil
}
