package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/phpdave11/gofpdf"
)

// CV mirrors the structure of data/cv.json produced by fetch_cv.go
type CV struct {
	DID       string `json:"did"`
	FetchedAt string `json:"fetchedAt"`
	Profile   struct {
		GivenName          string   `json:"givenName"`
		FamilyName         string   `json:"familyName"`
		Headline           string   `json:"headline"`
		About              string   `json:"about"`
		PreferredWorkplace []string `json:"preferredWorkplace"`
	} `json:"profile"`
	Positions      []Position      `json:"positions"`
	Education      []Education     `json:"education"`
	Certifications []Certification `json:"certifications"`
	Skills         []Skill         `json:"skills"`
	Languages      []Language      `json:"languages"`
	Volunteering   []Volunteering  `json:"volunteering"`
	Publications   []Publication   `json:"publications"`
	Location       *Location       `json:"location"`
}

type Position struct {
	Title       string   `json:"title"`
	Company     string   `json:"company"`
	Period      string   `json:"period"`
	Current     bool     `json:"current"`
	Description string   `json:"description"`
	Skills      []string `json:"skills"`
}

type Education struct {
	Institution  string `json:"institution"`
	Degree       string `json:"degree"`
	FieldOfStudy string `json:"fieldOfStudy"`
	Period       string `json:"period"`
	Description  string `json:"description"`
}

type Certification struct {
	Name             string `json:"name"`
	Issuer           string `json:"issuer"`
	IssuedFormatted  string `json:"issuedFormatted"`
	ExpiresFormatted string `json:"expiresFormatted"`
	CredentialURL    string `json:"credentialUrl"`
}

type Skill struct {
	Name string `json:"name"`
}

type Language struct {
	Language    string `json:"language"`
	Proficiency string `json:"proficiency"`
}

type Volunteering struct {
	Organization string `json:"organization"`
	Role         string `json:"role"`
	Period       string `json:"period"`
	Description  string `json:"description"`
}

type Publication struct {
	Title              string `json:"title"`
	Publisher          string `json:"publisher"`
	PublishedFormatted string `json:"publishedFormatted"`
	Description        string `json:"description"`
	URL                string `json:"url"`
}

type Location struct {
	Locality string `json:"locality"`
	Region   string `json:"region"`
	Country  string `json:"country"`
}

// Contact links, kept in sync with [params] in hugo.toml
var contactLinks = []struct{ label, url string }{
	{"Email", "mailto:julien.wittouck@gmail.com"},
	{"GitHub", "https://github.com/juwit"},
	{"LinkedIn", "https://www.linkedin.com/in/julien-wittouck"},
	{"Bluesky", "https://bsky.app/profile/codeka.io"},
	{"Mastodon", "https://mas.to/@codekaio"},
	{"codeka.io", "https://codeka.io"},
}

const (
	margin   = 15.0
	pageW    = 210.0
	contentW = pageW - 2*margin
)

var frenchMonths = map[string]string{
	"01": "janvier", "02": "février", "03": "mars", "04": "avril",
	"05": "mai", "06": "juin", "07": "juillet", "08": "août",
	"09": "septembre", "10": "octobre", "11": "novembre", "12": "décembre",
}

// sanitize removes emoji and other glyphs DejaVu does not cover, and tidies spacing
func sanitize(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= 0x1F000 && r <= 0x1FAFF:
			return -1
		case r >= 0x2600 && r <= 0x27BF:
			return -1
		case r >= 0x2B00 && r <= 0x2BFF:
			return -1
		case r >= 0x2190 && r <= 0x21FF:
			return -1
		case r == 0xFE0F:
			return -1
		}
		return r
	}, s)
	multiSpace := regexp.MustCompile(`[ \t]{2,}`)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = multiSpace.ReplaceAllString(l, " ")
	}
	s = strings.Join(lines, "\n")
	for _, p := range []string{" ,", " .", " ;", " !", " ?", " :"} {
		s = strings.ReplaceAll(s, p, p[1:])
	}
	return strings.TrimSpace(s)
}

// mdToPlain converts the light markdown used in AT records (bullet lists) to plain text
func mdToPlain(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "* ") || strings.HasPrefix(l, "- ") {
			lines[i] = "•  " + l[2:]
		}
	}
	return sanitize(strings.Join(lines, "\n"))
}

func formatFetchedAt(rfc3339 string) string {
	t, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return rfc3339
	}
	month := t.Format("01")
	if m, ok := frenchMonths[month]; ok {
		return fmt.Sprintf("%d %s %d", t.Day(), m, t.Year())
	}
	return t.Format("2 January 2006")
}

func sectionTitle(pdf *gofpdf.Fpdf, title string) {
	pdf.Ln(3)
	pdf.SetFont("DejaVu", "B", 13)
	pdf.SetTextColor(48, 48, 48)
	pdf.CellFormat(0, 7, title, "", 1, "L", false, 0, "")
	pdf.SetDrawColor(210, 210, 210)
	pdf.SetLineWidth(0.4)
	pdf.Line(margin, pdf.GetY(), pageW-margin, pdf.GetY())
	pdf.Ln(2.5)
}

func ensureSpace(pdf *gofpdf.Fpdf, needed float64) {
	if pdf.GetY()+needed > 297-18 {
		pdf.AddPage()
	}
}

// itemHead renders a bold title, an optional grey subtitle and a right-aligned period
func itemHead(pdf *gofpdf.Fpdf, title, sub, period string) {
	pdf.SetFont("DejaVu", "B", 10.5)
	pdf.SetTextColor(30, 30, 30)
	pdf.CellFormat(pdf.GetStringWidth(title)+1, 5.5, title, "", 0, "L", false, 0, "")
	if sub != "" {
		pdf.SetFont("DejaVu", "", 9.5)
		pdf.SetTextColor(100, 100, 100)
		s := " — " + sub
		pdf.CellFormat(pdf.GetStringWidth(s)+1, 5.5, s, "", 0, "L", false, 0, "")
	}
	pdf.SetFont("DejaVu", "", 8.5)
	pdf.SetTextColor(130, 130, 130)
	if pdf.GetX()+pdf.GetStringWidth(period)+2 > pageW-margin {
		pdf.Ln(5.5)
	}
	pdf.CellFormat(0, 5.5, period, "", 1, "R", false, 0, "")
}

func body(pdf *gofpdf.Fpdf, text string) {
	if text == "" {
		return
	}
	pdf.SetFont("DejaVu", "", 9.5)
	pdf.SetTextColor(50, 50, 50)
	pdf.MultiCell(0, 4.8, text, "", "L", false)
	pdf.Ln(1)
}

func skillsLine(pdf *gofpdf.Fpdf, skills []string) {
	if len(skills) == 0 {
		return
	}
	cleaned := make([]string, 0, len(skills))
	for _, s := range skills {
		if c := sanitize(s); c != "" {
			cleaned = append(cleaned, c)
		}
	}
	if len(cleaned) == 0 {
		return
	}
	pdf.SetFont("DejaVu", "", 8.5)
	pdf.SetTextColor(110, 110, 110)
	pdf.MultiCell(0, 4.5, "Compétences : "+strings.Join(cleaned, ", "), "", "L", false)
	pdf.Ln(1)
}

func main() {
	in := flag.String("in", "../data/cv.json", "CV JSON input path")
	out := flag.String("out", "../static/cv.pdf", "PDF output path")
	fonts := flag.String("fonts", "fonts", "Directory containing DejaVuSans.ttf and DejaVuSans-Bold.ttf")
	flag.Parse()

	raw, err := os.ReadFile(*in)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to read %s: %v\n", *in, err)
		os.Exit(1)
	}
	var cv CV
	if err := json.Unmarshal(raw, &cv); err != nil {
		fmt.Fprintf(os.Stderr, "failed to parse %s: %v\n", *in, err)
		os.Exit(1)
	}

	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.AddUTF8Font("DejaVu", "", filepath.Join(*fonts, "DejaVuSans.ttf"))
	pdf.AddUTF8Font("DejaVu", "B", filepath.Join(*fonts, "DejaVuSans-Bold.ttf"))
	pdf.SetMargins(margin, margin, margin)
	pdf.SetAutoPageBreak(true, 18)
	pdf.AliasNbPages("{nb}")
	pdf.SetTitle("CV — Julien Wittouck", true)
	pdf.SetAuthor("Julien Wittouck", true)
	pdf.SetCreator("codeka.io", true)
	pdf.SetFooterFunc(func() {
		pdf.SetY(-12)
		pdf.SetFont("DejaVu", "", 7.5)
		pdf.SetTextColor(150, 150, 150)
		pdf.CellFormat(0, 8, fmt.Sprintf("Julien Wittouck — CV — page %d/{nb}", pdf.PageNo()), "", 0, "C", false, 0, "")
	})
	pdf.AddPage()

	// Header
	name := sanitize(strings.TrimSpace(cv.Profile.GivenName + " " + cv.Profile.FamilyName))
	if name == "" {
		name = "CV"
	}
	pdf.SetFont("DejaVu", "B", 20)
	pdf.SetTextColor(30, 30, 30)
	pdf.CellFormat(0, 10, name, "", 1, "L", false, 0, "")
	if h := sanitize(cv.Profile.Headline); h != "" {
		pdf.SetFont("DejaVu", "", 10)
		pdf.SetTextColor(90, 90, 90)
		pdf.MultiCell(0, 5.2, h, "", "L", false)
	}
	pdf.Ln(1)

	var meta []string
	if cv.Location != nil {
		parts := []string{cv.Location.Locality, cv.Location.Region, cv.Location.Country}
		meta = append(meta, sanitize(joinNonEmpty(parts, ", ")))
	}
	if len(cv.Profile.PreferredWorkplace) > 0 {
		meta = append(meta, sanitize(strings.Join(cv.Profile.PreferredWorkplace, ", ")))
	}
	if len(meta) > 0 {
		pdf.SetFont("DejaVu", "", 9)
		pdf.SetTextColor(110, 110, 110)
		pdf.CellFormat(0, 5, strings.Join(meta, "  |  "), "", 1, "L", false, 0, "")
	}

	pdf.SetFont("DejaVu", "", 9)
	for i, l := range contactLinks {
		if i > 0 {
			pdf.SetTextColor(160, 160, 160)
			pdf.Write(4.5, "  |  ")
		}
		pdf.SetTextColor(38, 139, 210)
		pdf.WriteLinkString(4.5, l.label, l.url)
	}
	pdf.Ln(6)
	pdf.SetDrawColor(210, 210, 210)
	pdf.SetLineWidth(0.4)
	pdf.Line(margin, pdf.GetY(), pageW-margin, pdf.GetY())

	if about := mdToPlain(cv.Profile.About); about != "" {
		sectionTitle(pdf, "À propos")
		body(pdf, about)
	}

	if len(cv.Positions) > 0 {
		sectionTitle(pdf, "Expériences professionnelles")
		for _, p := range cv.Positions {
			ensureSpace(pdf, 30)
			period := sanitize(p.Period)
			if p.Current {
				period += " (poste actuel)"
			}
			itemHead(pdf, sanitize(p.Title), sanitize(p.Company), period)
			body(pdf, mdToPlain(p.Description))
			skillsLine(pdf, p.Skills)
			pdf.Ln(1.5)
		}
	}

	if len(cv.Education) > 0 {
		sectionTitle(pdf, "Formation")
		for _, e := range cv.Education {
			ensureSpace(pdf, 25)
			sub := joinNonEmpty([]string{sanitize(e.Degree), sanitize(e.FieldOfStudy)}, ", ")
			itemHead(pdf, sanitize(e.Institution), sub, sanitize(e.Period))
			body(pdf, mdToPlain(e.Description))
			pdf.Ln(1.5)
		}
	}

	if len(cv.Certifications) > 0 {
		sectionTitle(pdf, "Certifications")
		for _, c := range cv.Certifications {
			ensureSpace(pdf, 10)
			name := sanitize(c.Name)
			var rest string
			if c.Issuer != "" {
				rest += " — " + sanitize(c.Issuer)
			}
			if c.IssuedFormatted != "" {
				rest += ", " + sanitize(c.IssuedFormatted)
			}
			if c.ExpiresFormatted != "" {
				rest += " (valable jusqu'à " + sanitize(c.ExpiresFormatted) + ")"
			}
			if c.CredentialURL != "" {
				pdf.SetFont("DejaVu", "B", 9.5)
				pdf.SetTextColor(38, 139, 210)
				pdf.WriteLinkString(5, name, sanitize(c.CredentialURL))
				pdf.SetFont("DejaVu", "", 9)
				pdf.SetTextColor(100, 100, 100)
				pdf.Write(5, rest)
				pdf.Ln(5.5)
			} else {
				pdf.SetFont("DejaVu", "B", 9.5)
				pdf.SetTextColor(30, 30, 30)
				pdf.CellFormat(pdf.GetStringWidth(name)+1, 5, name, "", 0, "L", false, 0, "")
				pdf.SetFont("DejaVu", "", 9)
				pdf.SetTextColor(100, 100, 100)
				pdf.CellFormat(0, 5, rest, "", 1, "L", false, 0, "")
			}
		}
		pdf.Ln(2)
	}

	if len(cv.Skills) > 0 {
		sectionTitle(pdf, "Compétences")
		names := make([]string, 0, len(cv.Skills))
		for _, s := range cv.Skills {
			if n := sanitize(s.Name); n != "" {
				names = append(names, n)
			}
		}
		pdf.SetFont("DejaVu", "", 9.5)
		pdf.SetTextColor(50, 50, 50)
		pdf.MultiCell(0, 5, strings.Join(names, "  •  "), "", "L", false)
		pdf.Ln(2)
	}

	if len(cv.Languages) > 0 {
		sectionTitle(pdf, "Langues")
		for _, l := range cv.Languages {
			line := sanitize(l.Language)
			if l.Proficiency != "" {
				line += " — " + sanitize(l.Proficiency)
			}
			pdf.SetFont("DejaVu", "", 9.5)
			pdf.SetTextColor(50, 50, 50)
			pdf.CellFormat(0, 5, line, "", 1, "L", false, 0, "")
		}
		pdf.Ln(2)
	}

	if len(cv.Volunteering) > 0 {
		sectionTitle(pdf, "Bénévolat")
		for _, v := range cv.Volunteering {
			ensureSpace(pdf, 25)
			itemHead(pdf, sanitize(v.Role), sanitize(v.Organization), sanitize(v.Period))
			body(pdf, mdToPlain(v.Description))
			pdf.Ln(1.5)
		}
	}

	if len(cv.Publications) > 0 {
		sectionTitle(pdf, "Publications")
		for _, p := range cv.Publications {
			ensureSpace(pdf, 25)
			title := sanitize(p.Title)
			period := sanitize(p.PublishedFormatted)
			if p.Publisher != "" {
				// publisher goes in the subtitle slot
			}
			if p.URL != "" {
				pdf.SetFont("DejaVu", "B", 10.5)
				pdf.SetTextColor(38, 139, 210)
				w := pdf.GetStringWidth(title) + 1
				pdf.CellFormat(w, 5.5, title, "", 0, "L", false, 0, "")
				// clickable area over the title
				linkID := pdf.AddLink()
				pdf.SetLink(linkID, pdf.GetY(), -1)
				pdf.Link(pdf.GetX()-w, pdf.GetY(), w, 5.5, linkID)
				pdf.SetFont("DejaVu", "", 9.5)
				pdf.SetTextColor(100, 100, 100)
				sub := ""
				if p.Publisher != "" {
					sub = " — " + sanitize(p.Publisher)
				}
				if pdf.GetX()+pdf.GetStringWidth(sub)+pdf.GetStringWidth(period)+4 > pageW-margin {
					pdf.Ln(5.5)
					pdf.CellFormat(0, 5.5, period, "", 1, "R", false, 0, "")
				} else {
					pdf.CellFormat(pdf.GetStringWidth(sub)+1, 5.5, sub, "", 0, "L", false, 0, "")
					pdf.SetFont("DejaVu", "", 8.5)
					pdf.SetTextColor(130, 130, 130)
					pdf.CellFormat(0, 5.5, period, "", 1, "R", false, 0, "")
				}
			} else {
				sub := sanitize(p.Publisher)
				itemHead(pdf, title, sub, period)
			}
			body(pdf, mdToPlain(p.Description))
			pdf.Ln(1.5)
		}
	}

	// Source footer
	pdf.Ln(2)
	pdf.SetDrawColor(210, 210, 210)
	pdf.Line(margin, pdf.GetY(), pageW-margin, pdf.GetY())
	pdf.Ln(2)
	pdf.SetFont("DejaVu", "", 8)
	pdf.SetTextColor(140, 140, 140)
	pdf.MultiCell(0, 4, fmt.Sprintf("Document généré à partir des données publiées sur AT Protocol (%s), récupérées le %s.", cv.DID, formatFetchedAt(cv.FetchedAt)), "", "L", false)

	if err := os.MkdirAll(filepath.Dir(*out), 0755); err != nil {
		fmt.Fprintf(os.Stderr, "failed to create output dir: %v\n", err)
		os.Exit(1)
	}
	if err := pdf.OutputFileAndClose(*out); err != nil {
		fmt.Fprintf(os.Stderr, "failed to write %s: %v\n", *out, err)
		os.Exit(1)
	}
	fmt.Printf("PDF written to %s (%d pages)\n", *out, pdf.PageNo())
}

func joinNonEmpty(parts []string, sep string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}
