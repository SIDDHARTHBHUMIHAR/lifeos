// Package providers assembles the enabled integration providers. The API and the worker both
// call Build so they always agree on which providers exist.
package providers

import (
	"log/slog"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
)

func Build(cfg *config.Config, log *slog.Logger) []integrations.Provider {
	var out []integrations.Provider
	return out
}
