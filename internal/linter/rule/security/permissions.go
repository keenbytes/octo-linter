package security

import "sort"

const (
	permissionWrite    = "write"
	permissionWriteAll = "write-all"
)

// knownPermissionScopes lists the GITHUB_TOKEN permission scopes that can be set under 'permissions'. It is used
// only to catch typos in the configuration, so it includes scopes that GitHub has since deprecated.
//
//nolint:gochecknoglobals
var knownPermissionScopes = map[string]struct{}{
	"actions":              {},
	"artifact-metadata":    {},
	"attestations":         {},
	"checks":               {},
	"code-quality":         {},
	"contents":             {},
	"copilot-requests":     {},
	"deployments":          {},
	"discussions":          {},
	"id-token":             {},
	"issues":               {},
	"models":               {},
	"packages":             {},
	"pages":                {},
	"pull-requests":        {},
	"repository-projects":  {},
	"security-events":      {},
	"statuses":             {},
	"vulnerability-alerts": {},
}

// writeScopes returns the sorted scopes set to 'write' in a 'permissions' field value, as decoded from YAML.
// It returns isWriteAll set to true for 'permissions: write-all'.
func writeScopes(permissions any) ([]string, bool) {
	switch permissionsValue := permissions.(type) {
	case string:
		return nil, permissionsValue == permissionWriteAll
	case map[any]any:
		scopes := make([]string, 0, len(permissionsValue))

		for scopeInterface, accessInterface := range permissionsValue {
			scope, scopeIsString := scopeInterface.(string)
			access, accessIsString := accessInterface.(string)

			if scopeIsString && accessIsString && access == permissionWrite {
				scopes = append(scopes, scope)
			}
		}

		sort.Strings(scopes)

		return scopes, false
	default:
		return nil, false
	}
}
