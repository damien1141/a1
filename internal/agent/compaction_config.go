package agent

import "github.com/damien1141/a1/internal/project"

// compactionConfig reads the live compaction section, tolerating an unloaded
// project. A missing section reads as the default mode ("jev").
func compactionConfig() project.CompactionConfig {
	proj := project.GetDefaultProject()
	if proj == nil || proj.Config() == nil {
		return project.CompactionConfig{}
	}
	return proj.Config().Compaction
}
