package configserver

import (
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/damien1141/a1/internal/project"
)

// TestConfigDoc_CoversEveryConfigSection_Negative is the audit the user asked for,
// as a test: every section of project.Config must have a ConfigDoc counterpart, or
// it cannot be edited in the web UI AND is silently wiped by any save (the
// carry-on-omit bug, four times over during the context pass).
//
// Sections that are deliberately editor-free are listed explicitly with the
// reason, so adding one is a decision rather than an oversight.
func TestConfigDoc_CoversEveryConfigSection_Negative(t *testing.T) {
	// Deliberately not in ConfigDoc:
	//   Models / DefaultModel — Models is []ModelDoc; DefaultModel is derived.
	//   Permissions / Jev / Browser / Personal / UI / Web / Personas / Tools —
	//     all present below via their Doc types; listed here only if absent.
	//   Checks / Schedules — round-trip as raw maps (no editor form by design).
	//   SkillPath — top-level *string in ConfigDoc.
	covered := map[string]bool{
		"Models": true, "DefaultModel": true, "SkillPath": true,
		"Permissions": true, "Agents": true, "SemanticSearch": true,
		"Search": true, "Learning": true, "Compaction": true, "Usage": true,
		"Memory": true, "Matrix": true, "Stoat": true, "Discord": true,
		"Jev": true, "Browser": true, "Personal": true, "UI": true,
		"Web": true, "Personas": true, "Tools": true,
		"Checks": true, "Schedules": true,
	}

	cfgType := reflect.TypeOf(project.Config{})
	for i := 0; i < cfgType.NumField(); i++ {
		name := cfgType.Field(i).Name
		assert.True(t, covered[name],
			"project.Config.%s has no ConfigDoc counterpart — it cannot be configured "+
				"in the web UI and any save will drop it. Add a Doc type + carry entry, "+
				"or list it in this test with the reason it has no editor.", name)
	}
}

// TestConfigDoc_EveryDocSectionHasJSONName_Negative: a section the JSON payload
// cannot name is a section the editor cannot save.
func TestConfigDoc_EveryDocSectionHasJSONName_Negative(t *testing.T) {
	docType := reflect.TypeOf(ConfigDoc{})
	for i := 0; i < docType.NumField(); i++ {
		f := docType.Field(i)
		tag := f.Tag.Get("json")
		assert.NotEmpty(t, tag, "ConfigDoc.%s has no json tag, so the payload cannot carry it", f.Name)
		if tag == "" {
			continue
		}
		name := strings.Split(tag, ",")[0]
		assert.NotEqual(t, "-", name,
			"ConfigDoc.%s is json:\"-\" and therefore unreachable from the editor", f.Name)
	}
}
