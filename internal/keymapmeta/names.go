// Package keymapmeta preserves editor-only names without adding unsupported
// devicetree properties or changing the sources used to compile firmware.
package keymapmeta

import (
	"encoding/json"
	"strings"
	"z-mapflow/internal/models"
)

const Marker = "// z-mapflow-resource-names-v1: "

type Names struct {
	Combos            map[string]string `json:"combos,omitempty"`
	ConditionalLayers map[string]string `json:"conditionalLayers,omitempty"`
}

func ForProject(p models.Project) Names {
	names := Names{Combos: map[string]string{}, ConditionalLayers: map[string]string{}}
	for _, c := range p.Layout.Combos {
		names.Combos[c.ID] = c.Name
	}
	for _, c := range p.Layout.ConditionalLayers {
		names.ConditionalLayers[c.ID] = c.Name
	}
	return names
}

func Annotation(p models.Project) string {
	names := ForProject(p)
	if len(names.Combos) == 0 && len(names.ConditionalLayers) == 0 {
		return ""
	}
	data, _ := json.Marshal(names)
	return Marker + string(data) + "\n"
}

// Invalid or absent editor metadata never prevents importing the actual recipe.
func Read(source string) Names {
	for _, line := range strings.Split(source, "\n") {
		if payload, ok := strings.CutPrefix(strings.TrimSpace(line), Marker); ok {
			var names Names
			if json.Unmarshal([]byte(payload), &names) == nil {
				return names
			}
		}
	}
	return Names{}
}
