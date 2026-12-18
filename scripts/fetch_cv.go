package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Record wrapper from AT Protocol listRecords response
type ListRecordsResponse struct {
	Records []RecordItem `json:"records"`
	Cursor  string       `json:"cursor,omitempty"`
}

type RecordItem struct {
	URI   string                 `json:"uri"`
	CID   string                 `json:"cid"`
	Value map[string]interface{} `json:"value"`
}

// DID Document representation for PLC resolution
type DIDDocument struct {
	ID      string       `json:"id"`
	Service []DIDService `json:"service"`
}

type DIDService struct {
	ID              string `json:"id"`
	Type            string `json:"type"`
	ServiceEndpoint string `json:"serviceEndpoint"`
}

// CV structures
type CVData struct {
	DID            string          `json:"did"`
	FetchedAt      string          `json:"fetchedAt"`
	Profile        ProfileInfo     `json:"profile"`
	Positions      []Position      `json:"positions"`
	Education      []Education     `json:"education"`
	Certifications []Certification `json:"certifications"`
	Skills         []Skill         `json:"skills"`
	Languages      []Language      `json:"languages"`
	Volunteering   []Volunteering  `json:"volunteering"`
	Publications   []Publication   `json:"publications"`
	Location       *LocationInfo   `json:"location,omitempty"`
}

type ProfileInfo struct {
	GivenName          string   `json:"givenName,omitempty"`
	FamilyName         string   `json:"familyName,omitempty"`
	Pronouns           string   `json:"pronouns,omitempty"`
	Headline           string   `json:"headline,omitempty"`
	About              string   `json:"about,omitempty"`
	PreferredWorkplace []string `json:"preferredWorkplace,omitempty"`
}

type LocationInfo struct {
	Locality string `json:"locality,omitempty"`
	Region   string `json:"region,omitempty"`
	Country  string `json:"country,omitempty"`
}

type Position struct {
	URI            string   `json:"uri,omitempty"`
	Title          string   `json:"title"`
	Company        string   `json:"company"`
	StartedAt      string   `json:"startedAt"`
	EndedAt        string   `json:"endedAt,omitempty"`
	Current        bool     `json:"current"`
	IsPrimary      bool     `json:"isPrimary,omitempty"`
	Description    string   `json:"description,omitempty"`
	Skills         []string `json:"skills,omitempty"`
	StartFormatted string   `json:"startFormatted,omitempty"`
	EndFormatted   string   `json:"endFormatted,omitempty"`
	Period         string   `json:"period,omitempty"`
}

type Education struct {
	URI            string `json:"uri,omitempty"`
	Institution    string `json:"institution"`
	Degree         string `json:"degree,omitempty"`
	FieldOfStudy   string `json:"fieldOfStudy,omitempty"`
	StartedAt      string `json:"startedAt,omitempty"`
	EndedAt        string `json:"endedAt,omitempty"`
	Description    string `json:"description,omitempty"`
	StartFormatted string `json:"startFormatted,omitempty"`
	EndFormatted   string `json:"endFormatted,omitempty"`
	Period         string `json:"period,omitempty"`
}

type Certification struct {
	URI              string `json:"uri,omitempty"`
	Name             string `json:"name"`
	Issuer           string `json:"issuer,omitempty"`
	IssuedAt         string `json:"issuedAt,omitempty"`
	ExpiresAt        string `json:"expiresAt,omitempty"`
	CredentialID     string `json:"credentialId,omitempty"`
	CredentialURL    string `json:"credentialUrl,omitempty"`
	IssuedFormatted  string `json:"issuedFormatted,omitempty"`
	ExpiresFormatted string `json:"expiresFormatted,omitempty"`
}

type Skill struct {
	URI   string `json:"uri,omitempty"`
	Name  string `json:"name"`
	Level string `json:"level,omitempty"`
}

type Language struct {
	URI         string `json:"uri,omitempty"`
	Language    string `json:"language"`
	Proficiency string `json:"proficiency,omitempty"`
	Label       string `json:"label,omitempty"`
}

type Volunteering struct {
	URI            string `json:"uri,omitempty"`
	Organization   string `json:"organization"`
	Role           string `json:"role"`
	StartedAt      string `json:"startedAt,omitempty"`
	EndedAt        string `json:"endedAt,omitempty"`
	Description    string `json:"description,omitempty"`
	StartFormatted string `json:"startFormatted,omitempty"`
	EndFormatted   string `json:"endFormatted,omitempty"`
	Period         string `json:"period,omitempty"`
}

type Publication struct {
	URI                string `json:"uri,omitempty"`
	Title              string `json:"title"`
	Publisher          string `json:"publisher,omitempty"`
	PublishedAt        string `json:"publishedAt,omitempty"`
	Description        string `json:"description,omitempty"`
	URL                string `json:"url,omitempty"`
	PublishedFormatted string `json:"publishedFormatted,omitempty"`
}

var frenchMonths = map[string]string{
	"01": "Janvier",
	"02": "Février",
	"03": "Mars",
	"04": "Avril",
	"05": "Mai",
	"06": "Juin",
	"07": "Juillet",
	"08": "Août",
	"09": "Septembre",
	"10": "Octobre",
	"11": "Novembre",
	"12": "Décembre",
}

func formatDate(d string) string {
	if d == "" {
		return ""
	}
	parts := strings.Split(d, "-")
	if len(parts) == 2 {
		year := parts[0]
		month := parts[1]
		if mName, ok := frenchMonths[month]; ok {
			return fmt.Sprintf("%s %s", mName, year)
		}
	}
	if len(parts) == 3 {
		year := parts[0]
		month := parts[1]
		day := strings.TrimPrefix(parts[2], "0")
		if mName, ok := frenchMonths[month]; ok {
			return fmt.Sprintf("%s %s %s", day, mName, year)
		}
	}
	return d
}

func workplaceLabel(def string) string {
	switch def {
	case "id.sifa.defs#remote", "id.sifa.defs#remoteLocal":
		return "Remote"
	case "id.sifa.defs#onSite":
		return "Sur site"
	case "id.sifa.defs#hybrid":
		return "Hybride"
	}
	return def
}

func formatPeriod(start, end string) string {
	startFmt := formatDate(start)
	if end == "" {
		if startFmt != "" {
			return fmt.Sprintf("Depuis %s", startFmt)
		}
		return "En cours"
	}
	endFmt := formatDate(end)
	if startFmt != "" && endFmt != "" {
		return fmt.Sprintf("%s - %s", startFmt, endFmt)
	}
	if startFmt != "" {
		return startFmt
	}
	return endFmt
}

func resolvePDS(client *http.Client, did, fallbackPDS string) string {
	if !strings.HasPrefix(did, "did:plc:") {
		if fallbackPDS != "" {
			return fallbackPDS
		}
		return "https://bsky.social"
	}

	url := fmt.Sprintf("https://plc.directory/%s", did)
	resp, err := client.Get(url)
	if err != nil {
		if fallbackPDS != "" {
			return fallbackPDS
		}
		return "https://bsky.social"
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		if fallbackPDS != "" {
			return fallbackPDS
		}
		return "https://bsky.social"
	}

	var doc DIDDocument
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		if fallbackPDS != "" {
			return fallbackPDS
		}
		return "https://bsky.social"
	}

	for _, s := range doc.Service {
		if s.ID == "#atproto_pds" || s.Type == "AtprotoPersonalDataServer" {
			return strings.TrimRight(s.ServiceEndpoint, "/")
		}
	}

	if fallbackPDS != "" {
		return fallbackPDS
	}
	return "https://bsky.social"
}

func fetchCollection(client *http.Client, pds, did, collection string) ([]RecordItem, error) {
	var allRecords []RecordItem
	cursor := ""

	for {
		reqURL := fmt.Sprintf("%s/xrpc/com.atproto.repo.listRecords?repo=%s&collection=%s&limit=100", pds, did, collection)
		if cursor != "" {
			reqURL += "&cursor=" + cursor
		}

		resp, err := client.Get(reqURL)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch collection %s: %w", collection, err)
		}

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			return nil, fmt.Errorf("XRPC error %d for collection %s: %s", resp.StatusCode, collection, string(body))
		}

		var res ListRecordsResponse
		if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
			resp.Body.Close()
			return nil, fmt.Errorf("failed to decode response for %s: %w", collection, err)
		}
		resp.Body.Close()

		allRecords = append(allRecords, res.Records...)

		if res.Cursor == "" || len(res.Records) == 0 {
			break
		}
		cursor = res.Cursor
	}

	return allRecords, nil
}

func getString(m map[string]interface{}, key string) string {
	if val, ok := m[key]; ok {
		if s, ok := val.(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func getBool(m map[string]interface{}, key string) bool {
	if val, ok := m[key]; ok {
		if b, ok := val.(bool); ok {
			return b
		}
	}
	return false
}

func getStringSlice(m map[string]interface{}, key string) []string {
	var result []string
	if val, ok := m[key]; ok {
		if slice, ok := val.([]interface{}); ok {
			for _, item := range slice {
				if s, ok := item.(string); ok {
					result = append(result, strings.TrimSpace(s))
				}
			}
		}
	}
	return result
}

func main() {
	defaultDID := os.Getenv("ATP_DID")
	if defaultDID == "" {
		defaultDID = "did:plc:a27wdjlmq3ebx4v5f2jpzvsk"
	}
	defaultPDS := os.Getenv("PDS_URL")
	if defaultPDS == "" {
		defaultPDS = "https://eurosky.social"
	}

	didFlag := flag.String("did", defaultDID, "AT Protocol DID (e.g. did:plc:...)")
	pdsFlag := flag.String("pds", defaultPDS, "AT Protocol PDS URL")
	outFlag := flag.String("out", "../data/cv.json", "Output path for CV JSON file")
	positionsOutFlag := flag.String("positions-out", "../data/positions.json", "Output path for Positions JSON file")
	flag.Parse()

	httpClient := &http.Client{
		Timeout: 20 * time.Second,
	}

	pdsEndpoint := resolvePDS(httpClient, *didFlag, *pdsFlag)
	fmt.Printf("Fetching AT Protocol CV data for %s from %s...\n", *didFlag, pdsEndpoint)

	cv := CVData{
		DID:            *didFlag,
		FetchedAt:      time.Now().UTC().Format(time.RFC3339),
		Positions:      make([]Position, 0),
		Education:      make([]Education, 0),
		Certifications: make([]Certification, 0),
		Skills:         make([]Skill, 0),
		Languages:      make([]Language, 0),
		Volunteering:   make([]Volunteering, 0),
		Publications:   make([]Publication, 0),
	}

	// 1. Fetch positions
	if records, err := fetchCollection(httpClient, pdsEndpoint, *didFlag, "id.sifa.profile.position"); err == nil {
		for _, r := range records {
			startedAt := getString(r.Value, "startedAt")
			endedAt := getString(r.Value, "endedAt")
			isPrimary := getBool(r.Value, "isPrimary")
			current := endedAt == ""

			p := Position{
				URI:            r.URI,
				Title:          getString(r.Value, "title"),
				Company:        getString(r.Value, "company"),
				StartedAt:      startedAt,
				EndedAt:        endedAt,
				Current:        current,
				IsPrimary:      isPrimary,
				Description:    getString(r.Value, "description"),
				Skills:         getStringSlice(r.Value, "skills"),
				StartFormatted: formatDate(startedAt),
				EndFormatted:   formatDate(endedAt),
				Period:         formatPeriod(startedAt, endedAt),
			}
			cv.Positions = append(cv.Positions, p)
		}

		// Sort positions:
		// Active positions first (current == true), then sorted by startedAt descending.
		// For ties, primary first, then title.
		sort.Slice(cv.Positions, func(i, j int) bool {
			p1 := cv.Positions[i]
			p2 := cv.Positions[j]

			if p1.Current != p2.Current {
				return p1.Current // true comes before false
			}
			if p1.StartedAt != p2.StartedAt {
				return p1.StartedAt > p2.StartedAt // latest start date first
			}
			if p1.EndedAt != p2.EndedAt {
				return p1.EndedAt > p2.EndedAt
			}
			if p1.IsPrimary != p2.IsPrimary {
				return p1.IsPrimary
			}
			return p1.Company < p2.Company
		})
		fmt.Printf("Fetched %d positions\n", len(cv.Positions))
	} else {
		fmt.Printf("Warning: failed to fetch positions: %v\n", err)
	}

	// 2. Fetch education
	if records, err := fetchCollection(httpClient, pdsEndpoint, *didFlag, "id.sifa.profile.education"); err == nil {
		for _, r := range records {
			startedAt := getString(r.Value, "startedAt")
			endedAt := getString(r.Value, "endedAt")
			e := Education{
				URI:            r.URI,
				Institution:    getString(r.Value, "institution"),
				Degree:         getString(r.Value, "degree"),
				FieldOfStudy:   getString(r.Value, "fieldOfStudy"),
				StartedAt:      startedAt,
				EndedAt:        endedAt,
				Description:    getString(r.Value, "description"),
				StartFormatted: formatDate(startedAt),
				EndFormatted:   formatDate(endedAt),
				Period:         formatPeriod(startedAt, endedAt),
			}
			cv.Education = append(cv.Education, e)
		}
		sort.Slice(cv.Education, func(i, j int) bool {
			return cv.Education[i].StartedAt > cv.Education[j].StartedAt
		})
		fmt.Printf("Fetched %d education records\n", len(cv.Education))
	} else {
		fmt.Printf("Warning: failed to fetch education: %v\n", err)
	}

	// 3. Fetch certifications
	if records, err := fetchCollection(httpClient, pdsEndpoint, *didFlag, "id.sifa.profile.certification"); err == nil {
		for _, r := range records {
			issuedAt := getString(r.Value, "issuedAt")
			expiresAt := getString(r.Value, "expiresAt")
			c := Certification{
				URI:              r.URI,
				Name:             getString(r.Value, "name"),
				Issuer:           getString(r.Value, "issuer"),
				IssuedAt:         issuedAt,
				ExpiresAt:        expiresAt,
				CredentialID:     getString(r.Value, "credentialId"),
				CredentialURL:    getString(r.Value, "credentialUrl"),
				IssuedFormatted:  formatDate(issuedAt),
				ExpiresFormatted: formatDate(expiresAt),
			}
			cv.Certifications = append(cv.Certifications, c)
		}
		sort.Slice(cv.Certifications, func(i, j int) bool {
			return cv.Certifications[i].IssuedAt > cv.Certifications[j].IssuedAt
		})
		fmt.Printf("Fetched %d certifications\n", len(cv.Certifications))
	} else {
		fmt.Printf("Warning: failed to fetch certifications: %v\n", err)
	}

	// 4. Fetch skills
	if records, err := fetchCollection(httpClient, pdsEndpoint, *didFlag, "id.sifa.profile.skill"); err == nil {
		seenSkills := make(map[string]bool)
		for _, r := range records {
			name := getString(r.Value, "name")
			norm := strings.ToLower(strings.TrimSpace(name))
			if norm == "" || seenSkills[norm] {
				continue
			}
			seenSkills[norm] = true
			s := Skill{
				URI:   r.URI,
				Name:  name,
				Level: getString(r.Value, "level"),
			}
			cv.Skills = append(cv.Skills, s)
		}
		sort.Slice(cv.Skills, func(i, j int) bool {
			return strings.ToLower(cv.Skills[i].Name) < strings.ToLower(cv.Skills[j].Name)
		})
		fmt.Printf("Fetched %d skills\n", len(cv.Skills))
	} else {
		fmt.Printf("Warning: failed to fetch skills: %v\n", err)
	}

	// 5. Fetch languages
	if records, err := fetchCollection(httpClient, pdsEndpoint, *didFlag, "id.sifa.profile.language"); err == nil {
		for _, r := range records {
			code := getString(r.Value, "name")
			if code == "" {
				code = getString(r.Value, "language")
			}
			prof := getString(r.Value, "proficiency")
			label := code
			switch strings.ToLower(code) {
			case "fr", "fra", "french", "français":
				label = "Français"
			case "en", "eng", "english", "anglais":
				label = "Anglais"
			}

			profLabel := prof
			switch strings.ToLower(prof) {
			case "native", "native_or_bilingual":
				profLabel = "Langue maternelle"
			case "professional_working", "full_professional":
				profLabel = "Courant / Professionnel"
			case "limited_working", "elementary":
				profLabel = "Notions"
			}

			l := Language{
				URI:         r.URI,
				Language:    label,
				Proficiency: profLabel,
				Label:       fmt.Sprintf("%s (%s)", label, profLabel),
			}
			cv.Languages = append(cv.Languages, l)
		}
		fmt.Printf("Fetched %d languages\n", len(cv.Languages))
	} else {
		fmt.Printf("Warning: failed to fetch languages: %v\n", err)
	}

	// 6. Fetch volunteering
	if records, err := fetchCollection(httpClient, pdsEndpoint, *didFlag, "id.sifa.profile.volunteering"); err == nil {
		for _, r := range records {
			startedAt := getString(r.Value, "startedAt")
			endedAt := getString(r.Value, "endedAt")
			v := Volunteering{
				URI:            r.URI,
				Organization:   getString(r.Value, "organization"),
				Role:           getString(r.Value, "role"),
				StartedAt:      startedAt,
				EndedAt:        endedAt,
				Description:    getString(r.Value, "description"),
				StartFormatted: formatDate(startedAt),
				EndFormatted:   formatDate(endedAt),
				Period:         formatPeriod(startedAt, endedAt),
			}
			cv.Volunteering = append(cv.Volunteering, v)
		}
		sort.Slice(cv.Volunteering, func(i, j int) bool {
			return cv.Volunteering[i].StartedAt > cv.Volunteering[j].StartedAt
		})
		fmt.Printf("Fetched %d volunteering records\n", len(cv.Volunteering))
	} else {
		fmt.Printf("Warning: failed to fetch volunteering: %v\n", err)
	}

	// 7. Fetch publications
	if records, err := fetchCollection(httpClient, pdsEndpoint, *didFlag, "id.sifa.profile.publication"); err == nil {
		for _, r := range records {
			publishedAt := getString(r.Value, "publishedAt")
			pub := Publication{
				URI:                r.URI,
				Title:              getString(r.Value, "title"),
				Publisher:          getString(r.Value, "publisher"),
				PublishedAt:        publishedAt,
				Description:        getString(r.Value, "description"),
				URL:                getString(r.Value, "url"),
				PublishedFormatted: formatDate(publishedAt),
			}
			cv.Publications = append(cv.Publications, pub)
		}
		sort.Slice(cv.Publications, func(i, j int) bool {
			return cv.Publications[i].PublishedAt > cv.Publications[j].PublishedAt
		})
		fmt.Printf("Fetched %d publications\n", len(cv.Publications))
	} else {
		fmt.Printf("Warning: failed to fetch publications: %v\n", err)
	}

	// 8. Fetch self & location
	if records, err := fetchCollection(httpClient, pdsEndpoint, *didFlag, "id.sifa.profile.self"); err == nil && len(records) > 0 {
		val := records[0].Value
		workplace := getStringSlice(val, "preferredWorkplace")
		for i, w := range workplace {
			workplace[i] = workplaceLabel(w)
		}
		cv.Profile = ProfileInfo{
			GivenName:          getString(val, "givenName"),
			FamilyName:         getString(val, "familyName"),
			Pronouns:           getString(val, "pronouns"),
			Headline:           getString(val, "headline"),
			About:              getString(val, "about"),
			PreferredWorkplace: workplace,
		}
	}

	if records, err := fetchCollection(httpClient, pdsEndpoint, *didFlag, "id.sifa.profile.location"); err == nil && len(records) > 0 {
		for _, r := range records {
			if addr, ok := r.Value["address"].(map[string]interface{}); ok {
				cv.Location = &LocationInfo{
					Locality: getString(addr, "locality"),
					Region:   getString(addr, "region"),
					Country:  getString(addr, "country"),
				}
				break
			}
		}
	}

	// Write CV JSON
	if err := writeCVJSON(*outFlag, cv); err != nil {
		fmt.Printf("Error writing CV JSON to %s: %v\n", *outFlag, err)
		os.Exit(1)
	}
	fmt.Printf("Successfully wrote CV data to %s\n", *outFlag)

	// Write Positions JSON
	if *positionsOutFlag != "" {
		if err := writeCVJSON(*positionsOutFlag, cv.Positions); err != nil {
			fmt.Printf("Warning: failed to write positions JSON to %s: %v\n", *positionsOutFlag, err)
		} else {
			fmt.Printf("Successfully wrote positions data to %s\n", *positionsOutFlag)
		}
	}
}

func writeCVJSON(filePath string, data interface{}) error {
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	f, err := os.Create(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(data)
}
