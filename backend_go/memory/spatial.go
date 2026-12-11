package memory

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type SpatialMemory struct {
	Tree map[string]map[string]map[string][]string `json:"tree"`
}

func LoadSpatialMemory(path string) (*SpatialMemory, error) {
	tree := map[string]map[string]map[string][]string{}
	if err := loadJSON(path, &tree); err != nil {
		return nil, err
	}
	return &SpatialMemory{Tree: tree}, nil
}

func (s *SpatialMemory) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeJSON(path, s.Tree)
}

func (s *SpatialMemory) Remember(world, sector, arena, gameObject string) {
	if world == "" {
		return
	}
	if s.Tree == nil {
		s.Tree = map[string]map[string]map[string][]string{}
	}
	if _, ok := s.Tree[world]; !ok {
		s.Tree[world] = map[string]map[string][]string{}
	}
	if sector == "" {
		return
	}
	if _, ok := s.Tree[world][sector]; !ok {
		s.Tree[world][sector] = map[string][]string{}
	}
	if arena == "" {
		return
	}
	if _, ok := s.Tree[world][sector][arena]; !ok {
		s.Tree[world][sector][arena] = []string{}
	}
	if gameObject == "" {
		return
	}

	for _, existing := range s.Tree[world][sector][arena] {
		if existing == gameObject {
			return
		}
	}
	s.Tree[world][sector][arena] = append(s.Tree[world][sector][arena], gameObject)
}

func (s *SpatialMemory) AccessibleSectors(world string) string {
	return strings.Join(s.Sectors(world), ", ")
}

func (s *SpatialMemory) AccessibleSectorArenas(sectorPath string) string {
	parts := strings.SplitN(sectorPath, ":", 2)
	if len(parts) != 2 || parts[1] == "" {
		return ""
	}
	world, sector := parts[0], parts[1]
	return strings.Join(s.Arenas(world, sector), ", ")
}

func (s *SpatialMemory) AccessibleArenaGameObjects(arenaPath string) string {
	parts := strings.SplitN(arenaPath, ":", 3)
	if len(parts) != 3 || parts[2] == "" {
		return ""
	}
	world, sector, arena := parts[0], parts[1], parts[2]
	return strings.Join(s.Objects(world, sector, arena), ", ")
}

func (s *SpatialMemory) Sectors(world string) []string {
	sectors := make([]string, 0, len(s.Tree[world]))
	for sector := range s.Tree[world] {
		sectors = append(sectors, sector)
	}
	sort.Strings(sectors)
	return sectors
}

func (s *SpatialMemory) Arenas(world, sector string) []string {
	arenas := make([]string, 0, len(s.Tree[world][sector]))
	for arena := range s.Tree[world][sector] {
		arenas = append(arenas, arena)
	}
	sort.Strings(arenas)
	return arenas
}

func (s *SpatialMemory) Objects(world, sector, arena string) []string {
	objects := append([]string(nil), s.Tree[world][sector][arena]...)
	if len(objects) == 0 {
		objects = append(objects, s.Tree[world][sector][strings.ToLower(arena)]...)
	}
	sort.Strings(objects)
	return objects
}
