package app

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// Blacklist is the viewer's account-level filter. Users are stored by account
// name, keywords are plain substrings. Both are lowercased before matching.
type Blacklist struct {
	Users    []string
	Keywords []string
	Domains  []string
}

const (
	maxBlacklistUsers    = 200
	maxBlacklistKeywords = 100
)

// BlacklistFor reads the filter from global_settings. A missing account or an
// unset key yields an empty filter instead of an error, so public reads keep
// working for visitors.
func (a *App) BlacklistFor(ctx context.Context, accountID int64) (Blacklist, error) {
	if accountID <= 0 {
		return Blacklist{Users: []string{}, Keywords: []string{}}, nil
	}
	var usersRaw, keywordsRaw, domainsRaw []byte
	err := a.q(ctx).QueryRow(ctx,
		`SELECT coalesce(global_settings->'blacklist_users', '[]'::jsonb),
		        coalesce(global_settings->'blacklist_keywords', '[]'::jsonb),
		        coalesce(global_settings->'blacklist_domains', '[]'::jsonb)
		 FROM accounts WHERE id = $1`, accountID).Scan(&usersRaw, &keywordsRaw, &domainsRaw)
	if isNoRows(err) {
		return Blacklist{Users: []string{}, Keywords: []string{}}, nil
	}
	if err != nil {
		return Blacklist{}, err
	}

	var users, keywords, domains []string
	_ = json.Unmarshal(usersRaw, &users)
	_ = json.Unmarshal(keywordsRaw, &keywords)
	_ = json.Unmarshal(domainsRaw, &domains)
	return normalizeBlacklist(users, keywords, domains), nil
}

func normalizeBlacklist(users, keywords, domains []string) Blacklist {
	out := Blacklist{Users: []string{}, Keywords: []string{}, Domains: []string{}}
	seen := map[string]bool{}

	for _, raw := range users {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" || seen["u:"+name] {
			continue
		}
		name = truncateRunes(name, 64)
		seen["u:"+name] = true
		out.Users = append(out.Users, name)
		if len(out.Users) >= maxBlacklistUsers {
			break
		}
	}

	for _, raw := range keywords {
		word := strings.ToLower(strings.TrimSpace(raw))
		if word == "" || seen["k:"+word] {
			continue
		}
		word = truncateRunes(word, 64)
		seen["k:"+word] = true
		out.Keywords = append(out.Keywords, word)
		if len(out.Keywords) >= maxBlacklistKeywords {
			break
		}
	}

	for _, raw := range domains {
		host := strings.ToLower(strings.TrimSpace(raw))
		host = strings.TrimPrefix(host, "https://")
		host = strings.TrimPrefix(host, "http://")
		host = strings.SplitN(host, "/", 2)[0]
		host = strings.TrimSpace(host)
		if host == "" || seen["d:"+host] {
			continue
		}
		host = truncateRunes(host, 100)
		seen["d:"+host] = true
		out.Domains = append(out.Domains, host)
		if len(out.Domains) >= maxBlacklistUsers {
			break
		}
	}
	return out
}

func truncateRunes(v string, n int) string {
	if utf8.RuneCountInString(v) <= n {
		return v
	}
	return string([]rune(v)[:n])
}

// lists returns non-nil slices so pgx sends empty arrays rather than NULL.
// cardinality(NULL) would make the filter predicate NULL and hide every row.
func (b Blacklist) domainList() []string {
	if b.Domains == nil {
		return []string{}
	}
	return b.Domains
}

func (b Blacklist) lists() ([]string, []string) {
	users := b.Users
	if users == nil {
		users = []string{}
	}
	keywords := b.Keywords
	if keywords == nil {
		keywords = []string{}
	}
	return users, keywords
}
