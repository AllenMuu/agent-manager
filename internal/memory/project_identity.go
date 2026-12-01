package memory

import (
	"crypto/sha256"
	"fmt"
	"os"
	"runtime"
	"sync"
)

// LocalProjectNamespace is bound by the host, never a model/request parameter.
// Registry files are local operator state, not portable authorization grants.
var localProjectNamespace = sync.OnceValue(func() string {
	host, _ := os.Hostname()
	if runtime.GOOS == "linux" {
		if id, e := os.ReadFile("/etc/machine-id"); e == nil {
			host = string(id)
		}
	}
	sum := sha256.Sum256([]byte(host))
	return fmt.Sprintf("host-%x:%s", sum[:12], runtime.GOOS)
})

func LocalProjectNamespace() string { return localProjectNamespace() }
func rootCurrent(root ProjectRoot) bool {
	if root.Namespace != LocalProjectNamespace() {
		return false
	}
	token, err := directoryToken(root.Directory)
	return err == nil && token == root.Identity
}
func cloneAccess(a Access) Access {
	a.ReadOwners = append([]Owner(nil), a.ReadOwners...)
	a.WriteOwners = append([]Owner(nil), a.WriteOwners...)
	return a
}
func projectAuthorized(a Access, id string, write bool) bool {
	owners := a.ReadOwners
	if write {
		owners = a.WriteOwners
	}
	owner := Owner{Kind: OwnerProject, ProjectID: id}
	for _, allowed := range owners {
		if allowed == owner {
			return true
		}
	}
	return false
}
