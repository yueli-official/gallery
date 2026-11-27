package galleryauthz

import (
	"context"
	"fmt"
	"github.com/yueli-official/foundation/go/authorization"
)

// SubmissionAdministrator determines the account's posting tier after the request
// passes its own submission permission check. It does not authorize other operations.
func (service *Service) SubmissionAdministrator(ctx context.Context) (bool, error) {
	if service == nil || service.runtime == nil {
		return false, fmt.Errorf("submission authorization is unavailable")
	}
	subject := service.Subject(ctx)
	if subject.Kind != authorization.SubjectUser {
		return false, nil
	}
	decision, err := service.runtime.Decide(ctx, authorization.DecisionRequest{
		Subject: subject, Capability: authorization.CapabilityManage, ScopeID: RootScopeID,
	})
	return decision.Allowed, err
}
