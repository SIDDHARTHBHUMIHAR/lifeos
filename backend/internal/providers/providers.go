// Package providers assembles the enabled integration providers. The API and the worker both
// call Build so they always agree on which providers exist.
package providers

import (
	"gorm.io/gorm"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/modules/github"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/modules/leetcode"
)

func Build(cfg *config.Config, db *gorm.DB) []integrations.Provider {
	var out []integrations.Provider
	if cfg.GitHub.Enabled() {
		out = append(out, github.NewProvider(github.NewClient(cfg.GitHub), github.NewStore(db)))
	}
	if cfg.LeetCode.SyncEnabled {
		out = append(out, leetcode.NewProvider(leetcode.NewClient(cfg.LeetCode.GraphQLURL), leetcode.NewStore(db)))
	}
	return out
}
