package config

import (
	"time"

	"github.com/eldius/cli-telemetry-helper/pkg/setup"
)

func GetMinecraftDownloadTimeout() time.Duration {
	return setup.GetDuration(AppInstallDownloadTimeoutPropKey)
}

func GetMinecraftApiTimeout() time.Duration {
	return setup.GetDuration(AppMinecraftAPITimeoutPropKey)
}

func GetAppHomePath() string {
	return setup.GetString(AppHomePathPropKey)
}

// GetApiHomePath returns the root folder the API confines all
// filesystem access (installs, backups, temp files) to.
func GetApiHomePath() string {
	return setup.GetString(AppHomePathPropKey)
}

// GetApiAuthPassword returns the password assigned to the initial admin
// user at first boot. Empty means a random password is generated and
// logged once. It has no effect after users exist.
func GetApiAuthPassword() string {
	return setup.GetString(ApiAuthPasswordPropKey)
}

// GetApiAuthInitialUsername returns the username of the admin user
// created at first boot (defaults to "root").
func GetApiAuthInitialUsername() string {
	return setup.GetString(ApiAuthInitialUserPropKey)
}

// GetApiAuthTokenTTL returns how long an API auth token stays valid.
func GetApiAuthTokenTTL() time.Duration {
	return setup.GetDuration(ApiAuthTokenTTLPropKey)
}
