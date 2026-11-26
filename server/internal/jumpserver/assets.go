package jumpserver

import (
	"context"
	"errors"
	"net/url"
	"strconv"
)

type Asset struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
}

type AssetPage struct {
	Count   int     `json:"count"`
	Results []Asset `json:"results"`
}

type AssetAccount struct {
	Name     string `json:"name"`
	Username string `json:"username"`
}

type AssetDetail struct {
	Asset
	Accounts []AssetAccount `json:"accounts"`
}

func (c Client) Assets(ctx context.Context, search string, offset int) (AssetPage, error) {
	page := AssetPage{}
	query := url.Values{"search": {search}, "limit": {"50"}, "offset": {strconv.Itoa(offset)}, "order": {"name"}, "is_active": {"true"}}
	err := c.Request(ctx, "GET", "/api/v1/perms/users/self/assets/?"+query.Encode(), nil, &page)
	if err == nil && (page.Results == nil || page.Count < 0) {
		err = errors.New("invalid JumpServer asset list")
	}
	return page, err
}

func (c Client) Asset(ctx context.Context, id string) (AssetDetail, error) {
	var raw struct {
		Asset
		Accounts []AssetAccount `json:"permed_accounts"`
	}
	if !validID(id) {
		return AssetDetail{}, errors.New("invalid asset id")
	}
	err := c.Request(ctx, "GET", "/api/v1/perms/users/self/assets/"+id+"/", nil, &raw)
	if err != nil {
		return AssetDetail{}, err
	}
	if raw.ID != id || raw.Accounts == nil {
		return AssetDetail{}, errors.New("invalid JumpServer asset detail")
	}
	result := AssetDetail{Asset: raw.Asset, Accounts: []AssetAccount{}}
	seen := map[string]bool{}
	for _, account := range raw.Accounts {
		if accountPattern.MatchString(account.Username) && !seen[account.Username] {
			result.Accounts = append(result.Accounts, account)
			seen[account.Username] = true
		}
	}
	return result, nil
}
