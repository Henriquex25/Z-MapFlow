package keymapmeta

import (
	"reflect"
	"testing"
	"z-mapflow/internal/models"
)

func TestNameMetadataRoundTripAndInvalidMetadata(t *testing.T) {
	p := models.Project{Layout: models.KeyboardLayout{Combos: []models.Combo{{ID: "zm_a", Name: "dongle_bootloader"}}, ConditionalLayers: []models.ConditionalLayer{{ID: "zm_rule", Name: "Camada \"ação\" //\n"}}}}
	encoded := Annotation(p)
	if got := Read(encoded + "/ { keymap {}; };\n"); !reflect.DeepEqual(got, ForProject(p)) {
		t.Fatal("metadata changed names", got)
	}
	if got := Read(Marker + "{broken JSON}\n"); len(got.Combos) != 0 || len(got.ConditionalLayers) != 0 {
		t.Fatal("malformed metadata was accepted")
	}
	if Annotation(models.Project{}) != "" {
		t.Fatal("empty annotation emitted")
	}
}
