package hub

import (
	"fmt"
	"path/filepath"
	"sort"
	"time"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// MetadataDirectory holds skillmgr's own files inside the library; it is never a skill.
const MetadataDirectory = ".skillmgr"

// LibraryDomain is the library's remembered state: its skills and the connections skillmgr created.
type LibraryDomain struct {
	root        string
	skills      map[string]SkillRecord
	connections []ConnectionRecord
}

// Root returns the library folder.
func (library *LibraryDomain) Root() string {
	return library.root
}

// SkillPath is where skill name lives in the library.
func (library *LibraryDomain) SkillPath(name string) string {
	return filepath.Join(library.root, name)
}

// TrashPath is a private, unique place inside the library for content being removed, so leftovers from an
// earlier removal never block a later one.
func (library *LibraryDomain) TrashPath(name string) string {
	return filepath.Join(library.root, MetadataDirectory, "trash", fmt.Sprintf("%s-%d", name, time.Now().UnixNano()))
}

// Has reports whether the library holds skill name.
func (library *LibraryDomain) Has(name string) bool {
	_, found := library.skills[name]
	return found
}

// Skill returns skill name's record.
func (library *LibraryDomain) Skill(name string) (SkillRecord, bool) {
	record, found := library.skills[name]
	return record, found
}

// Names returns every skill name in order.
func (library *LibraryDomain) Names() []string {
	names := make([]string, 0, len(library.skills))
	for name := range library.skills {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// AddSkill remembers a skill.
func (library *LibraryDomain) AddSkill(name string, record SkillRecord) {
	library.skills[name] = record
}

// RemoveSkill forgets a skill and every connection to it.
func (library *LibraryDomain) RemoveSkill(name string) {
	delete(library.skills, name)
	kept := library.connections[:0]
	for _, connection := range library.connections {
		if connection.Skill != name {
			kept = append(kept, connection)
		}
	}
	library.connections = kept
}

// SetOrigin replaces where skill name came from.
func (library *LibraryDomain) SetOrigin(name string, origin OriginRecord) {
	record := library.skills[name]
	record.Origin = origin
	library.skills[name] = record
}

// Connections returns every connection skillmgr created.
func (library *LibraryDomain) Connections() []ConnectionRecord {
	return append([]ConnectionRecord{}, library.connections...)
}

// ConnectionsOf returns the connections to skill name.
func (library *LibraryDomain) ConnectionsOf(name string) []ConnectionRecord {
	found := []ConnectionRecord{}
	for _, connection := range library.connections {
		if connection.Skill == name {
			found = append(found, connection)
		}
	}
	return found
}

// Connection returns assistant's connection to skill name.
func (library *LibraryDomain) Connection(assistant provider.Assistant, name string) (ConnectionRecord, bool) {
	for _, connection := range library.connections {
		if connection.Skill == name && connection.Assistant == string(assistant) {
			return connection, true
		}
	}
	return ConnectionRecord{}, false
}

// AddConnection remembers a connection skillmgr created.
func (library *LibraryDomain) AddConnection(connection ConnectionRecord) {
	library.connections = append(library.connections, connection)
}

// RemoveConnection forgets assistant's connection to skill name.
func (library *LibraryDomain) RemoveConnection(assistant provider.Assistant, name string) {
	kept := library.connections[:0]
	for _, connection := range library.connections {
		if connection.Skill != name || connection.Assistant != string(assistant) {
			kept = append(kept, connection)
		}
	}
	library.connections = kept
}

// ToEntity returns the state to persist.
func (library *LibraryDomain) ToEntity() RegistryRecord {
	skills := make(map[string]SkillRecord, len(library.skills))
	for name, record := range library.skills {
		skills[name] = record
	}
	return RegistryRecord{Version: RegistryVersion, Skills: skills, Connections: library.Connections()}
}
