package service

import (
	"fmt"
	"strings"

	"github.com/jniltinho/reqfire/internal/apiclient"
)

// AuditClient records one outbound attempt of the API client (a send, a collection step, an introspection, a
// realtime open or close) or its refusal: the method and the sanitized destination with the status or an error
// class, never headers, bodies, query values or raw transport errors.
func (s *Service) AuditClient(p *Principal, action, method, target string, status int, errClass string) {
	result, detail := "ok", fmt.Sprintf("status %d", status)
	if errClass != "" {
		result, detail = "error", errClass
		if strings.HasPrefix(errClass, "refused") || errClass == apiclient.RefusedLimit || errClass == apiclient.RefusedInput {
			result = "denied"
		}
	} else if status == 0 {
		detail = ""
	}
	s.Audit(p, action, method+" "+target, result, detail)
}
