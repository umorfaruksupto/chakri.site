package sources

import (
	"bytes"
	"context"
	"fmt"
	stdhtml "html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
	"golang.org/x/net/html"
)

const circularPDFLimit = 8 << 20

func academicHost(host string) bool {
	host = strings.ToLower(host)
	return strings.HasSuffix(host, ".edu.bd") || strings.HasSuffix(host, ".ac.bd") || strings.HasSuffix(host, ".edu")
}

// circularText preserves lines and table columns for post extraction. Scanned
// Bangla circulars use local OCR; no document is sent to an external service.
func circularText(ctx context.Context, data []byte) (textResult string, textErr error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			textResult, textErr = "", fmt.Errorf("malformed circular PDF: %v", recovered)
		}
	}()
	if len(data) > circularPDFLimit {
		return "", fmt.Errorf("circular exceeds 8 MiB")
	}
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("read circular PDF: %w", err)
	}
	if r.NumPage() > 20 {
		return "", fmt.Errorf("circular has %d pages, exceeds 20-page limit", r.NumPage())
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "chakri-circular-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "circular.pdf")
	if err := os.WriteFile(file, data, 0600); err != nil {
		return "", err
	}
	if text, err := circularCommand(ctx, "pdftotext", "-layout", "-enc", "UTF-8", file, "-"); err == nil && pdfTextReadable(string(text)) {
		return boundedCircularText(string(text))
	}
	if text, ok := pdfPlainText(data); ok {
		return boundedCircularText(text)
	}
	prefix := filepath.Join(dir, "page")
	if err := exec.CommandContext(ctx, "pdftoppm", "-scale-to", "2200", "-png", file, prefix).Run(); err != nil {
		return "", fmt.Errorf("render scanned circular: %w", err)
	}
	pages, err := filepath.Glob(prefix + "-*.png")
	if err != nil {
		return "", err
	}
	var text strings.Builder
	for _, page := range pages {
		out, err := circularCommand(ctx, "tesseract", page, "stdout", "-l", "ben+eng", "--psm", "6")
		if err != nil {
			return "", fmt.Errorf("OCR circular: %w", err)
		}
		text.Write(out)
		text.WriteByte('\n')
		if text.Len() > 256<<10 {
			return "", fmt.Errorf("extracted circular exceeds 256 KiB")
		}
	}
	if !pdfTextReadable(text.String()) {
		return "", fmt.Errorf("circular text remains unreadable after OCR")
	}
	return boundedCircularText(text.String())
}

type circularOutput struct{ buffer bytes.Buffer }

func (b *circularOutput) Write(p []byte) (int, error) {
	if b.buffer.Len()+len(p) > 256<<10 {
		return 0, fmt.Errorf("extracted circular exceeds 256 KiB")
	}
	return b.buffer.Write(p)
}

func circularCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var output circularOutput
	cmd.Stdout = &output
	err := cmd.Run()
	return output.buffer.Bytes(), err
}

func circularHTMLText(body string) string {
	root, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return ""
	}
	var lines []string
	walk(root, func(n *html.Node) bool {
		if n.Type != html.ElementNode {
			return true
		}
		switch n.Data {
		case "p", "li", "h2", "h3", "h4", "pre":
			lines = append(lines, textContent(n))
			return false
		}
		return true
	})
	return strings.Join(lines, "\n")
}

func boundedCircularText(text string) (string, error) {
	if len(text) > 256<<10 {
		return "", fmt.Errorf("extracted circular exceeds 256 KiB")
	}
	return strings.TrimSpace(text), nil
}

var (
	circularColumns   = regexp.MustCompile(`\s{2,}|\t+|\s*\|\s*`)
	circularOrdinal   = regexp.MustCompile(`^\s*[0-9]+[.)।]?\s+`)
	circularNamedPost = regexp.MustCompile(`(?i)^\s*(?:name of (?:the )?post|post name|position|পদের নাম)\s*[:：-]\s*(.+)$`)
	circularCount     = regexp.MustCompile(`(?i)(?:vacanc(?:y|ies)|posts?|পদসংখ্যা|পদের সংখ্যা|জন|টি)\s*[:：-]?\s*([0-9]+)|^([0-9]+)\s*(?:জন|টি)?$`)
	academicTitle     = regexp.MustCompile(`(?i)\b(?:lecturer|(?:assistant |associate )?professor|teaching assistant|research fellow)\b|প্রভাষক|অধ্যাপক|শিক্ষক`)
)

// splitCircular only splits explicit post rows or labelled post headings. Prose
// mentioning a qualification or a supervisor must never become another vacancy.
func splitCircular(parent Job, text string) []Job {
	type post struct{ title, count string }
	var posts []post
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		line = banglaToASCII(line)
		title, count := "", ""
		if m := circularNamedPost.FindStringSubmatch(line); m != nil {
			title = strings.TrimSpace(m[1])
		} else {
			cols := circularColumns.Split(strings.TrimSpace(line), -1)
			if len(cols) < 2 {
				continue
			}
			if _, err := strconv.Atoi(cols[0]); err == nil {
				cols = cols[1:]
			}
			if len(cols) < 2 {
				continue
			}
			title = circularOrdinal.ReplaceAllString(cols[0], "")
			if m := circularCount.FindStringSubmatch(cols[1]); m != nil {
				n, _ := strconv.Atoi(m[1] + m[2])
				count = strconv.Itoa(n)
			} else {
				continue
			}
		}
		title = strings.TrimSpace(title)
		if title == "" || len([]rune(title)) > 180 || seen[strings.ToLower(title)] {
			continue
		}
		seen[strings.ToLower(title)] = true
		posts = append(posts, post{title, count})
	}
	if len(posts) == 0 {
		if academicTitle.MatchString(parent.Title) {
			parent.Category = "education"
		}
		return []Job{parent}
	}
	var jobs []Job
	for _, p := range posts {
		if bdLowSkillTitle(p.title, "") {
			continue
		}
		j := parent
		j.Title = p.title
		j.ExternalID = parent.ExternalID + ":" + teletalkID(p.title)
		j.Category = bdCategory(p.title, "")
		if academicTitle.MatchString(p.title) {
			j.Category = "education"
		}
		if p.count != "" {
			j.Description = "<p>Vacancies for this post: " + stdhtml.EscapeString(p.count) + "</p>" + j.Description
		}
		jobs = append(jobs, j)
	}
	return jobs
}
