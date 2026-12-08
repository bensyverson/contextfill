package antigravity

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const (
	listConversationsPath = "/product.v1.ConversationService/ListConversations"
	runStateIdle          = "RUN_STATE_IDLE"
	serviceTimeout        = 2 * time.Second
)

// ServiceClient talks to Antigravity's local Connect HTTP+JSON
// ConversationService when ANTIGRAVITY_LS_ADDRESS and ANTIGRAVITY_CSRF_TOKEN
// are set and reachable.
type ServiceClient struct {
	address string
	csrf    string
	http    *http.Client
}

// NewServiceClient returns a client for ConversationService at address
// (host:port) using csrf for authentication, or nil if either is empty.
func NewServiceClient(address, csrf string) *ServiceClient {
	if address == "" || csrf == "" {
		return nil
	}
	return &ServiceClient{
		address: address,
		csrf:    csrf,
		http:    &http.Client{Timeout: serviceTimeout},
	}
}

type listConversationsRequest struct {
	ParentConversationID string `json:"parentConversationId"`
	IncludeArchived      bool   `json:"includeArchived"`
	PageSize             int    `json:"pageSize"`
	PageToken            string `json:"pageToken,omitempty"`
}

type conversationSummary struct {
	ID          string `json:"id"`
	Annotations struct {
		Title string `json:"title"`
	} `json:"annotations"`
	State struct {
		Summary  string `json:"summary"`
		RunState string `json:"runState"`
	} `json:"state"`
}

type listConversationsResponse struct {
	Conversations []conversationSummary `json:"conversations"`
	NextPageToken string                `json:"nextPageToken"`
}

// ListChildren returns every child conversation of parentID reported by
// ConversationService.
func (c *ServiceClient) ListChildren(parentID string) ([]conversationSummary, error) {
	var all []conversationSummary
	token := ""
	for {
		body, err := json.Marshal(listConversationsRequest{
			ParentConversationID: parentID,
			IncludeArchived:      true,
			PageSize:             100,
			PageToken:            token,
		})
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequest(http.MethodPost, "http://"+c.address+listConversationsPath, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set("x-antigravity-csrf-token", c.csrf)

		resp, err := c.http.Do(req)
		if err != nil {
			return nil, err
		}
		var page listConversationsResponse
		decErr := json.NewDecoder(resp.Body).Decode(&page)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("ConversationService returned %s", resp.Status)
		}
		if decErr != nil {
			return nil, decErr
		}
		all = append(all, page.Conversations...)
		if page.NextPageToken == "" || page.NextPageToken == token {
			return all, nil
		}
		token = page.NextPageToken
	}
}
