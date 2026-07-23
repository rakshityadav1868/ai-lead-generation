package unipile

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Account is a connected Unipile account (one LinkedIn login). Every LinkedIn
// call in later PRs is scoped to an account_id, which is the ID here.
type Account struct {
	ID   string `json:"id"`
	Type string `json:"type"` // "LINKEDIN", "MESSENGER", …
	Name string `json:"name"`
}

// Accounts lists every connected account (GET /api/v1/accounts). The endpoint is
// cursor-paginated, so this follows the cursor and accumulates all pages.
func (c *Client) Accounts(ctx context.Context) ([]Account, error) {
	var out []Account
	err := c.paginate(ctx, "/api/v1/accounts", nil, 0, func(items json.RawMessage) (bool, error) {
		var page []Account
		if err := json.Unmarshal(items, &page); err != nil {
			return false, fmt.Errorf("unipile: decode accounts: %w", err)
		}
		out = append(out, page...)
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// LinkedInAccountID returns the ID of the first connected LinkedIn account,
// which is the account_id discovery scopes its LinkedIn calls to. It errors when
// no LinkedIn account is connected so misconfiguration fails loudly rather than
// silently returning zero results.
func (c *Client) LinkedInAccountID(ctx context.Context) (string, error) {
	accounts, err := c.Accounts(ctx)
	if err != nil {
		return "", err
	}
	for _, a := range accounts {
		if strings.EqualFold(strings.TrimSpace(a.Type), "LINKEDIN") && strings.TrimSpace(a.ID) != "" {
			return a.ID, nil
		}
	}
	return "", fmt.Errorf("unipile: no connected LinkedIn account (found %d account(s))", len(accounts))
}
