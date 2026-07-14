package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	store.LoadDotEnv(".env")
	li := strings.TrimSpace(os.Getenv("LINKEDIN_BACKUP_LI_AT_1"))
	if li == "" {
		fmt.Println("no LINKEDIN_BACKUP_LI_AT_1")
		os.Exit(1)
	}
	acct := voyager.NewAccount("smoke", li, voyager.DefaultAccountLimits())
	client := voyager.NewHTTPClient(acct, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	vanity := "alexcramer"
	if len(os.Args) > 1 {
		vanity = strings.Trim(os.Args[1], "/")
		if i := strings.LastIndex(vanity, "/in/"); i >= 0 {
			vanity = vanity[i+4:]
		}
		vanity = strings.Trim(vanity, "/")
	}
	fmt.Println("vanity=", vanity)
	fmt.Println("from URL=", voyager.PublicIDFromProfileURL("https://www.linkedin.com/in/"+vanity+"/"))

	paths := []struct{ name, path string }{
		{"memberIdentity_full", voyager.ProfileMemberIdentityPath(vanity)},
		{"memberIdentity_lite", voyager.ProfileMemberIdentityLitePath(vanity)},
		{"positionGroups_vanity", voyager.ProfilePositionGroupsPathVanity(vanity)},
		{"positions", voyager.ProfilePositionsPath(vanity)},
		{"profileView", voyager.ProfileViewPath(vanity)},
		{"people_search", voyager.SearchPeoplePathPaged(`"`+vanity+`"`, "", 0, 3, []string{"103644278"})},
		{"people_search_name", voyager.SearchPeoplePathPaged("Alex Cramer", "", 0, 5, []string{"103644278"})},
	}

	var foundURN string
	for _, p := range paths {
		status, loc, body, err := client.GetJSON(ctx, p.path)
		fmt.Printf("\n== %s status=%d err=%v body_len=%d\n", p.name, status, err, len(body))
		if err != nil {
			fmt.Printf("  err detail: %v\n", err)
			if len(body) > 0 {
				fmt.Printf("  body: %s\n", truncate(string(body), 220))
			}
			continue
		}
		fmt.Printf("  loc=%s\n", truncate(loc, 80))
		fmt.Printf("  body sample: %s\n", truncate(string(body), 200))
		if urn := voyager.ExtractFsdProfileURNFromBody(body); urn != "" {
			fmt.Printf("  extracted URN: %s\n", urn)
			if foundURN == "" {
				foundURN = urn
			}
		}
		if role, rerr := voyager.ParseCurrentRoleFromProfileJSON(body); rerr == nil {
			fmt.Printf("  PARSE ROLE ok: title=%q company=%q hasStart=%v start=%v\n",
				role.Title, role.Company, role.HasStart, role.Start)
		} else {
			fmt.Printf("  parse role: %v\n", rerr)
		}
	}

	if foundURN != "" {
		path := voyager.ProfilePositionGroupsPathURN(foundURN)
		status, _, body, err := client.GetJSON(ctx, path)
		fmt.Printf("\n== positionGroups_URN status=%d err=%v body_len=%d\n", status, err, len(body))
		if err != nil {
			fmt.Printf("  err: %v\n", err)
			if len(body) > 0 {
				fmt.Printf("  body: %s\n", truncate(string(body), 220))
			}
		} else if role, rerr := voyager.ParseCurrentRoleFromProfileJSON(body); rerr == nil {
			fmt.Printf("  PARSE ROLE ok: title=%q company=%q hasStart=%v start=%v source=%s\n",
				role.Title, role.Company, role.HasStart, role.Start, role.Source)
		} else {
			fmt.Printf("  parse: %v body=%s\n", rerr, truncate(string(body), 220))
		}
		fmt.Printf("  path=%s\n", path)
	} else {
		fmt.Println("\nno URN found from any call")
	}
}

func truncate(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
