package redirect

type DomainUpdateResponse struct {
	Success bool    `json:"success"`
	Data    *Domain `json:"data,omitempty"`
}
