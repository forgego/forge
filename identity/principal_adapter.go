package identity

import (
	"github.com/gosaz-dev/gosaz/identity/models"
	"github.com/gosaz-dev/gosaz/identity/principal"
)

// PrincipalFromUser adapts an active user model to a principal.
func PrincipalFromUser(user *models.User) (principal.Principal, error) {
	return principal.FromUser(user)
}
