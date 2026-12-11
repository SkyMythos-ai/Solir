//go:build !darwin

package sandbox

func hasKeychainAuthForTool(string) bool {
	return false
}

func importHostKeychainAuth(string, string, string) ([]string, error) {
	return nil, nil
}
