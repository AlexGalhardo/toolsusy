package desktopui

import (
	"fmt"
	"strings"

	"github.com/AlexGalhardo/transylo/app/catalog"
)

// ToolEntry is one catalog tool decorated with desktop-specific metadata.
type ToolEntry struct {
	catalog.Tool

	Online       bool
	NativeReady  bool
	RouteSrc     string
	RouteDst     string
	DisplayGroup string
}

// CategoryChip is a Home filter chip.
type CategoryChip struct {
	Key   string
	Label string
	Group string // "" means All
}

// HomeCategories are the filter chips shown on the Home tool index, matching
// design/v1/screens_home.py.
var HomeCategories = []CategoryChip{
	{Key: "all", Label: "All", Group: ""},
	{Key: "images", Label: "Images", Group: catalog.GroupImages},
	{Key: "media", Label: "Video & audio", Group: catalog.GroupVideo},
	{Key: "pdf", Label: "PDF", Group: catalog.GroupDocuments},
	{Key: "archives", Label: "Archives", Group: catalog.GroupArchives},
	{Key: "dev", Label: "Developer", Group: catalog.GroupDeveloper},
	{Key: "brazil", Label: "Brazil", Group: catalog.GroupBrazil},
	{Key: "llm", Label: "LLM & agents", Group: catalog.GroupLLM},
}

// onlineTools lists the tools that require internet access (shown with a globe
// badge, matching design/v1/screens_home.py).
var onlineTools = map[string]bool{
	"video-download": true,
	"cep-lookup":     true,
	"cnpj-lookup":    true,
}

// nativeReadyTools lists tools wired end-to-end in the native MyGo desktop UI.
// Slice 1 shipped Image Convert; Slice 2 adds PDF Merge, Video Compress, and
// JSON/YAML/CSV/XML formatting & conversion.
var nativeReadyTools = map[string]bool{
	"image-convert":  true,
	"pdf-merge":      true,
	"video-compress": true,
	"json-format":    true,
	"data-convert":   true,
}

// DefaultFavorites are the initial pinned tools matching design/v1/screens_home.py.
var DefaultFavorites = []string{
	"image-convert",
	"pdf-merge",
	"video-compress",
	"json-format",
}

// LoadCatalog returns every catalog tool from app/catalog decorated with
// desktop metadata (offline/online, native readiness, compact route badges).
func LoadCatalog() []ToolEntry {
	// Pass all live-eligible tool names so the desktop index shows the full
	// real catalog from app/catalog (not empty when optional CLI engines are
	// absent on the local machine).
	raw := catalog.All(allCatalogNames())

	out := make([]ToolEntry, 0, len(raw))
	for _, t := range raw {
		if t.Status == catalog.Skipped {
			continue
		}

		src, dst := FormatToolRoute(t)
		out = append(out, ToolEntry{
			Tool:         t,
			Online:       onlineTools[t.Name],
			NativeReady:  nativeReadyTools[t.Name],
			RouteSrc:     src,
			RouteDst:     dst,
			DisplayGroup: displayGroupName(t.Group),
		})
	}

	return out
}

func allCatalogNames() []string {
	// Collect every name declared in app/catalog so catalog.All marks live tools
	// consistently for index display.
	groups := catalog.Grouped(nil)
	var names []string
	for _, g := range groups {
		for _, t := range g.Tools {
			names = append(names, t.Name)
		}
	}

	return names
}

// FilterCatalog filters entries by category group and live search query.
func FilterCatalog(entries []ToolEntry, group, query string) []ToolEntry {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]ToolEntry, 0, len(entries))

	for _, e := range entries {
		if group != "" && e.Group != group {
			continue
		}

		if q != "" && !strings.Contains(e.SearchText(), q) {
			continue
		}

		out = append(out, e)
	}

	return out
}

// CatalogGroup groups filtered tool entries under their display heading.
type CatalogGroup struct {
	Group string
	Label string
	Tools []ToolEntry
}

// GroupCatalog organizes a flat slice of ToolEntry by group in display order.
func GroupCatalog(entries []ToolEntry) []CatalogGroup {
	order := []string{
		catalog.GroupImages,
		catalog.GroupVideo,
		catalog.GroupArchives,
		catalog.GroupDocuments,
		catalog.GroupDeveloper,
		catalog.GroupBrazil,
		catalog.GroupLLM,
	}

	byGroup := make(map[string][]ToolEntry, len(order))
	for _, e := range entries {
		byGroup[e.Group] = append(byGroup[e.Group], e)
	}

	out := make([]CatalogGroup, 0, len(order))
	for _, g := range order {
		if list := byGroup[g]; len(list) > 0 {
			out = append(out, CatalogGroup{
				Group: g,
				Label: displayGroupName(g),
				Tools: list,
			})
		}
	}

	return out
}

// CountToolsInGroups returns how many tools belong to any of the named groups.
func CountToolsInGroups(entries []ToolEntry, groups ...string) int {
	set := make(map[string]bool, len(groups))
	for _, g := range groups {
		set[g] = true
	}

	n := 0
	for _, e := range entries {
		if set[e.Group] && e.Name != "video-download" {
			n++
		}
	}

	return n
}

// FormatToolRoute builds the compact route strings (e.g. "PNG+6", "PNG+3")
// matching design/v1/screens_home.py's formats().
func FormatToolRoute(t catalog.Tool) (src, dst string) {
	if len(t.In) == 1 && t.In[0] == "Settings" {
		return "", shortFormatList(t.Out)
	}

	return shortFormatList(t.In), shortFormatList(t.Out)
}

func shortFormatList(values []string) string {
	if len(values) == 0 {
		return ""
	}

	first := map[string]string{
		"Any file": "ANY",
		"Text":     "TEXT",
		"Settings": "NEW",
		"Number":   "NUM",
		"Report":   "REPORT",
		"Address":  "ADDRESS",
		"Company":  "COMPANY",
		"Diff":     "DIFF",
	}[values[0]]

	if first == "" {
		first = strings.ToUpper(values[0])
	}

	if len(values) > 1 {
		return fmt.Sprintf("%s+%d", first, len(values)-1)
	}

	return first
}

func displayGroupName(group string) string {
	switch group {
	case catalog.GroupVideo:
		return "Video & audio"
	case catalog.GroupArchives:
		return "Archives"
	case catalog.GroupDeveloper:
		return "Developer"
	case catalog.GroupLLM:
		return "LLM & agents"
	default:
		return group
	}
}
