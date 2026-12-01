package server

import "github.com/tiredbooy/Rum/backend/internal/pkg/api/handlers"

// RunningVersion is the version baked into this build.
func RunningVersion() string { return handlers.AppVersion }
