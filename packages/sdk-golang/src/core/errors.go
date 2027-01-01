package core

import "fmt"

// APIError represents a non-2xx response returned by the Blob server.
type APIError struct {
	Status  int
	Code    string
	Message string
	Details any
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("blob api error (%d %s): %s", e.Status, e.Code, e.Message)
	}
	return fmt.Sprintf("blob api error (%d): %s", e.Status, e.Message)
}
