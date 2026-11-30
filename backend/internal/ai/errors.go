package ai

import "errors"

type Error string

func (e Error) Error() string { return string(e) }

const (
	ErrDisabled  Error = "AI is disabled. See docs/AI.md for local setup"
	ErrConsent   Error = "AI requires consent for cloud processing"
	ErrInvalid   Error = "invalid AI request"
	ErrAuth      Error = "AI authentication or permission denied"
	ErrQuota     Error = "AI quota exhausted; defer this request"
	ErrRefused   Error = "AI response blocked by safety policy"
	ErrTransient Error = "temporary AI service or network failure"
	ErrMalformed Error = "AI returned an incomplete or invalid response"
	ErrUpstream  Error = "AI provider request failed"
)

func SafeError(err error) error {
	var safe Error
	if errors.As(err, &safe) {
		switch safe {
		case ErrDisabled, ErrConsent, ErrInvalid, ErrAuth, ErrQuota, ErrRefused, ErrTransient, ErrMalformed, ErrUpstream:
			return safe
		}
	}
	return ErrUpstream
}
