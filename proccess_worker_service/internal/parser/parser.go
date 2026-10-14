package parser

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
	docx "github.com/mmonterroca/docxgo"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/unicode/norm"
)

type Parser struct {
	handlers map[string]func(ctx context.Context, data []byte) (string, error)
}

func New() *Parser {
	handlers := make(map[string]func(ctx context.Context, data []byte) (string, error))

	addTypesHandlers(handlers)

	return &Parser{handlers: handlers}
}

func addTypesHandlers(handlers map[string]func(ctx context.Context, data []byte) (string, error)) {
	handlers["application/pdf"] = pdfParse
	handlers["application/vnd.openxmlformats-officedocument.wordprocessingml.document"] = docxParse
}

func (p *Parser) Parse(ctx context.Context, contentType string, file io.ReadCloser) (string, error) {
	data, err := io.ReadAll(file)
	if err != nil {
		return "", fmt.Errorf("failed to read data from file: %w", err)
	}
	handler, ok := p.handlers[contentType]
	if !ok {
		return "", errors.New("unknown content type")
	}

	parsedText, err := handler(ctx, data)
	if err != nil {
		return "", err
	}

	return normalizeText(parsedText), nil
}

func docxParse(ctx context.Context, data []byte) (string, error) {
	doc, err := docx.OpenDocumentFromBytes(data)
	if err != nil {
		return "", fmt.Errorf("faile to parse from bytes: %w", err)
	}

	var text strings.Builder
	text.Grow(len(data))
	for _, paragraph := range doc.Paragraphs() {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		default:
		}

		paragraphText := paragraph.Text()
		if paragraphText == "" {
			continue
		}

		text.WriteString(paragraphText)
		text.WriteByte('\n')
	}

	return text.String(), nil
}

func pdfParse(ctx context.Context, data []byte) (string, error) {
	reader := bytes.NewReader(data)
	pdfReader, err := pdf.NewReader(reader, int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("failed to create pdf reader: %w", err)
	}

	text := strings.Builder{}
	text.Grow(len(data))
	for i := 1; i <= pdfReader.NumPage(); i++ {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		default:
		}
		page := pdfReader.Page(i)
		if page.V.IsNull() {
			continue
		}

		result, err := extractPageText(page)
		if err != nil {
			return "", err
		}

		text.WriteString(result)
		text.WriteByte('\n')
	}

	return text.String(), nil
}

func normalizeText(text string) string {
	text = repairMojibake(text)
	text = norm.NFC.String(text)
	return strings.Join(strings.Fields(text), " ")
}

func extractPageText(page pdf.Page) (result string, err error) {
	text, err := page.GetPlainText(nil)
	if err != nil {
		return "", err
	}

	return joinPDFTextObjects(text), nil
}

func joinPDFTextObjects(text string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(text)
}

func repairMojibake(text string) string {
	originalScore := mojibakeScore(text)
	if originalScore < 3 {
		return text
	}

	encoded, err := charmap.Windows1251.NewEncoder().Bytes([]byte(text))
	if err != nil || !utf8.Valid(encoded) {
		return text
	}

	repaired := string(encoded)
	if mojibakeScore(repaired) >= originalScore {
		return text
	}
	return repaired
}

func mojibakeScore(text string) int {
	return strings.Count(text, "Р") +
		strings.Count(text, "С") +
		2*strings.Count(text, "вЂ")
}
