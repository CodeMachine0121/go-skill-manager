package hub

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

// MetadataDirectory holds skillmgr's own files inside the library; it is never a skill.
const MetadataDirectory = ".skillmgr"

// LibraryDomain is the library's remembered state: its skills and the connections skillmgr created.
type LibraryDomain struct {
	root        string
	skills      map[string]SkillRecord
	connections []ConnectionRecord
	plugins     map[string]PluginRecord
}

// Root returns the library folder.
func (library *LibraryDomain) Root() string {
	return library.root
}

// SkillPath is where skill name lives in the library: at its place inside its plugin folder, or on its own.
func (library *LibraryDomain) SkillPath(name string) string {
	if record := library.skills[name]; record.Plugin != "" {
		return filepath.Join(library.root, record.Plugin, filepath.FromSlash(record.Place))
	}
	return filepath.Join(library.root, name)
}

// PluginPath is where plugin folder name lives in the library.
func (library *LibraryDomain) PluginPath(folder string) string {
	return filepath.Join(library.root, folder)
}

// PluginRoot is where the plugin itself sits in plugin folder name: the folder, or a folder inside its clone.
func (library *LibraryDomain) PluginRoot(folder string) string {
	return filepath.Join(library.PluginPath(folder), filepath.FromSlash(library.plugins[folder].Root))
}

// KeepClone records that plugin folder name now holds a clone at commit, with the plugin at root inside it
// offering skills at offered.
func (library *LibraryDomain) KeepClone(folder, commit, root string, offered []string) {
	record := library.plugins[folder]
	record.Commit, record.Root, record.Offered = commit, root, offered
	library.plugins[folder] = record
}

// Plugin returns plugin folder name's record.
func (library *LibraryDomain) Plugin(folder string) (PluginRecord, bool) {
	record, found := library.plugins[folder]
	return record, found
}

// PluginNames returns every plugin folder name in order.
func (library *LibraryDomain) PluginNames() []string {
	names := make([]string, 0, len(library.plugins))
	for name := range library.plugins {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// AddPlugin remembers a plugin folder.
func (library *LibraryDomain) AddPlugin(folder string, record PluginRecord) {
	library.plugins[folder] = record
}

// SetPluginHash records the shared files' fingerprint of a plugin folder.
func (library *LibraryDomain) SetPluginHash(folder, hash string) {
	record := library.plugins[folder]
	record.ContentHash = hash
	library.plugins[folder] = record
}

// RecordedAutomaticActions is the fingerprint of the plugin's automatic actions the library last wrote for assistant.
func (library *LibraryDomain) RecordedAutomaticActions(folder string, assistant provider.Assistant) string {
	return library.plugins[folder].AutomaticActions[string(assistant)]
}

// RecordAutomaticActions remembers what the library wrote for assistant; an empty fingerprint forgets it.
func (library *LibraryDomain) RecordAutomaticActions(folder string, assistant provider.Assistant, fingerprint string) {
	record, found := library.plugins[folder]
	if !found {
		return
	}
	recorded := map[string]string{}
	for key, value := range record.AutomaticActions {
		recorded[key] = value
	}
	if fingerprint == "" {
		delete(recorded, string(assistant))
	} else {
		recorded[string(assistant)] = fingerprint
	}
	if len(recorded) == 0 {
		recorded = nil
	}
	record.AutomaticActions = recorded
	library.plugins[folder] = record
}

// GivenTo reports whether a skill of plugin folder is connected to assistant.
func (library *LibraryDomain) GivenTo(folder string, assistant provider.Assistant) bool {
	for _, name := range library.SkillsIn(folder) {
		if _, found := library.Connection(assistant, name); found {
			return true
		}
	}
	return false
}

// PlaceSkill keeps skill name at place inside plugin folder.
func (library *LibraryDomain) PlaceSkill(name, folder, place string) {
	record := library.skills[name]
	record.Plugin, record.Place = folder, place
	library.skills[name] = record
}

// SkillsIn returns the skills kept in plugin folder, in order.
func (library *LibraryDomain) SkillsIn(folder string) []string {
	names := []string{}
	for _, name := range library.Names() {
		if library.skills[name].Plugin == folder {
			names = append(names, name)
		}
	}
	return names
}

// FolderTaken tells whether folder cannot be used for skills from source: it is a plugin folder of another
// source, a skill held alone, skillmgr's own folder, or something else on disk.
func (library *LibraryDomain) FolderTaken(folder, source string) bool {
	if plugin, found := library.plugins[folder]; found {
		return plugin.Source != source
	}
	if record, found := library.skills[folder]; (found && record.Plugin == "") || folder == MetadataDirectory {
		return true
	}
	_, err := os.Lstat(library.PluginPath(folder))
	return err == nil
}

// TrashPath is a private, unique place inside the library for content being removed, so leftovers from an
// earlier removal never block a later one.
func (library *LibraryDomain) TrashPath(name string) string {
	return filepath.Join(library.root, MetadataDirectory, "trash", fmt.Sprintf("%s-%d", name, time.Now().UnixNano()))
}

// StagingPath is a private, unique place inside the library where content is put together or set aside during a
// change.
func (library *LibraryDomain) StagingPath(name string) string {
	return filepath.Join(library.root, MetadataDirectory, "staging", fmt.Sprintf("%s-%d", name, time.Now().UnixNano()))
}

// MissingFilesNotes says, for skill name just placed from plugin, which files its scripts will not find once the
// plugin folder holds its shared files and the skills kept in it.
func (library *LibraryDomain) MissingFilesNotes(name string, placement PluginPlacementVo) []string {
	kept := []string{}
	for _, other := range library.SkillsIn(placement.Folder) {
		kept = append(kept, library.skills[other].Place)
	}
	missing, err := skill.NewPluginTreeDomain(placement.Root, placement.SkillFolders).MissingFiles(placement.Place, kept, placement.DisplayRoot)
	if err != nil {
		return []string{fmt.Sprintf("%s: could not read its scripts: %v", name, err)}
	}
	notes := []string{}
	for _, file := range missing {
		notes = append(notes, fmt.Sprintf("%s will not find %s", name, file))
	}
	return notes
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

// RemoveSkill forgets a skill and every connection to it, and its plugin folder with its last skill.
func (library *LibraryDomain) RemoveSkill(name string) {
	folder := library.skills[name].Plugin
	delete(library.skills, name)
	if folder != "" && len(library.SkillsIn(folder)) == 0 {
		delete(library.plugins, folder)
	}
	kept := library.connections[:0]
	for _, connection := range library.connections {
		if connection.Skill != name {
			kept = append(kept, connection)
		}
	}
	library.connections = kept
}

// LinkedInPlace tells whether linked skill name links the very folder it was taken in from, which then still holds
// it where it came from.
func (library *LibraryDomain) LinkedInPlace(name string) bool {
	record := library.skills[name]
	info, err := os.Lstat(record.Origin.Path)
	if err != nil || !info.IsDir() || Kind(record.Kind) != KindLinked {
		return false
	}
	resolvedOrigin, _ := filepath.EvalSymlinks(record.Origin.Path)
	return resolvedOrigin == record.Target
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
	var plugins map[string]PluginRecord
	for folder, plugin := range library.plugins {
		if plugins == nil {
			plugins = map[string]PluginRecord{}
		}
		plugins[folder] = plugin
	}
	return RegistryRecord{Version: RegistryVersion, Skills: skills, Connections: library.Connections(), Plugins: plugins}
}
