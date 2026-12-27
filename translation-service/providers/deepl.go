package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// DeepL is the translator of a company in Germany, paid by the character
// with a free tier: better translations, and languages Mozilla has no model
// for. Not Local: it is given only what is open to everybody.
type DeepL struct {
	key    string
	base   string
	client *http.Client

	mu     sync.Mutex
	codes  deeplCodes
	listed time.Time
}

// The addresses of DeepL's API. A free key ends in ":fx" and has its own.
const (
	deeplFree = "https://api-free.deepl.com"
	deeplPaid = "https://api.deepl.com"
)

// How many texts DeepL takes in one request.
const deeplBatch = 50

// NewDeepL is DeepL with a key, at the address the key says. base, when not
// empty, is another address, for a test.
func NewDeepL(key, base string) *DeepL {
	if base == "" {
		base = deeplPaid
		if strings.HasSuffix(key, ":fx") {
			base = deeplFree
		}
	}
	return &DeepL{key: key, base: strings.TrimRight(base, "/"), client: &http.Client{Timeout: 30 * time.Second}}
}

func (d *DeepL) Name() string { return "deepl" }
func (d *DeepL) Local() bool  { return false }

// deeplCodes are DeepL's own codes, as it lists them: "FR" to translate
// from, "EN-GB" and "PT-BR" to translate into.
type deeplCodes struct {
	from []string
	to   []string
}

func (d *DeepL) Languages(ctx context.Context) (Languages, error) {
	codes, err := d.list(ctx)
	if err != nil {
		return Languages{}, err
	}
	var languages Languages
	for _, code := range codes.from {
		languages.From = union(languages.From, []string{Base(code)})
	}
	for _, code := range codes.to {
		languages.To = union(languages.To, []string{Base(code)})
	}
	return languages, nil
}

// list reads DeepL's codes, once a day.
func (d *DeepL) list(ctx context.Context) (deeplCodes, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if time.Since(d.listed) < languagesKept && len(d.codes.to) > 0 {
		return d.codes, nil
	}

	var codes deeplCodes
	for _, kind := range []string{"source", "target"} {
		var listed []struct {
			Language string `json:"language"`
		}
		if err := d.call(ctx, http.MethodGet, "/v2/languages?type="+kind, nil, &listed); err != nil {
			return deeplCodes{}, err
		}
		for _, l := range listed {
			code := strings.ToUpper(l.Language)
			if kind == "source" {
				codes.from = append(codes.from, code)
			} else {
				codes.to = append(codes.to, code)
			}
		}
	}
	d.codes, d.listed = codes, time.Now()
	return codes, nil
}

func (d *DeepL) Translate(ctx context.Context, texts []string, from, to string) ([]string, error) {
	codes, err := d.list(ctx)
	if err != nil {
		return nil, err
	}
	source := strings.ToUpper(Base(from))
	target := deeplTarget(to, codes.to)
	if !slices.Contains(codes.from, source) || target == "" {
		return nil, ErrPair
	}

	out := make([]string, 0, len(texts))
	for start := 0; start < len(texts); start += deeplBatch {
		batch := texts[start:min(start+deeplBatch, len(texts))]
		request := map[string]any{
			"text":         batch,
			"source_lang":  source,
			"target_lang":  target,
			"tag_handling": "html",
			"ignore_tags":  []string{"x"},
		}
		var answer struct {
			Translations []struct {
				Text string `json:"text"`
			} `json:"translations"`
		}
		if err := d.call(ctx, http.MethodPost, "/v2/translate", request, &answer); err != nil {
			return nil, err
		}
		for _, t := range answer.Translations {
			out = append(out, t.Text)
		}
	}
	return out, nil
}

// deeplTarget is DeepL's code for a language to translate into, of those it
// has: the language and its region where DeepL has both ("PT-BR", "ES-419"),
// the variant a region writes closest to otherwise, the language alone last.
// English is British English, but in the United States and where no region
// is said; Portuguese is Brazil's, but in Portugal; Chinese is in simplified
// characters, but in Taiwan, Hong Kong and Macao.
func deeplTarget(tag string, has []string) string {
	base, region, _ := strings.Cut(strings.ToUpper(tag), "-")

	tries := []string{}
	if region != "" {
		tries = append(tries, base+"-"+region)
	}
	switch base {
	case "EN":
		if region == "" || region == "US" {
			tries = append(tries, "EN-US")
		}
		tries = append(tries, "EN-GB", "EN-US")
	case "PT":
		if region == "PT" {
			tries = append(tries, "PT-PT")
		}
		tries = append(tries, "PT-BR", "PT-PT")
	case "ZH":
		if region == "TW" || region == "HK" || region == "MO" {
			tries = append(tries, "ZH-HANT")
		}
		tries = append(tries, "ZH-HANS")
	case "ES":
		if region != "" && region != "ES" {
			tries = append(tries, "ES-419")
		}
	}
	tries = append(tries, base)

	for _, code := range tries {
		if slices.Contains(has, code) {
			return code
		}
	}
	return ""
}

// call asks DeepL, with the key, and reads its answer into into.
func (d *DeepL) call(ctx context.Context, method, path string, body, into any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, d.base+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "DeepL-Auth-Key "+d.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := d.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDown, err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return ErrBusy
	case resp.StatusCode == 456: // Quota exceeded: DeepL's own status.
		return ErrQuota
	case resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: the key was refused", ErrDown)
	case resp.StatusCode != http.StatusOK:
		said, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("%w: %d %s", ErrDown, resp.StatusCode, strings.TrimSpace(string(said)))
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(into); err != nil {
		return fmt.Errorf("%w: %v", ErrDown, err)
	}
	return nil
}
