package chunking

import (
	"fmt"
	"strings"
	"unicode"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/process_worker_service/internal/domain"
)

type chunker struct {
	chunkSize int
	overlap   int
}

func NewChunker(chunkSize int, overlap int) (*chunker, error) {
	if chunkSize <= 0 || overlap < 0 || overlap >= chunkSize {
		return nil, fmt.Errorf("invalid chunk size or overlap")
	}
	return &chunker{chunkSize: chunkSize, overlap: overlap}, nil
}

func (c *chunker) TextToChunks(s []rune, documentID uuid.UUID, userID uuid.UUID) []*domain.Chunk {
	chunks := make([]*domain.Chunk, 0)
	chunkNumber := 1

	for start := skipSpaces(s, 0); start < len(s); {
		end := c.chunkEnd(s, start)
		text := strings.TrimSpace(string(s[start:end]))
		if text == "" {
			break
		}

		chunks = append(chunks, &domain.Chunk{
			ChunkId:     uuid.New(),
			ChunkNumber: chunkNumber,
			DocumentId:  documentID,
			UserId:      userID,
			Text:        text,
		})
		chunkNumber++

		if end == len(s) {
			break
		}
		start = c.nextChunkStart(s, start, end)
	}

	return chunks
}

func (c *chunker) chunkEnd(s []rune, start int) int {
	limit := min(start+c.chunkSize, len(s))
	if limit == len(s) {
		return limit
	}

	minBoundary := start + c.chunkSize/2
	if end := lastParagraphEnd(s, minBoundary, limit); end > start {
		return end
	}
	if end := lastSentenceEnd(s, minBoundary, limit); end > start {
		return end
	}
	if end := lastWordEnd(s, minBoundary, limit); end > start {
		return end
	}

	return limit
}

func (c *chunker) nextChunkStart(s []rune, currentStart, end int) int {
	if c.overlap == 0 {
		return skipSpaces(s, end)
	}

	target := max(currentStart+1, end-c.overlap)
	if start := nearestSentenceStart(s, currentStart+1, target, end); start > currentStart {
		return start
	}
	if sentenceEndsAt(s, end) {
		return skipSpaces(s, end)
	}
	if start := firstWordStart(s, target, end); start > currentStart {
		return start
	}

	return target
}

func sentenceEndsAt(s []rune, end int) bool {
	for end > 0 && isClosingPunctuation(s[end-1]) {
		end--
	}
	return end > 0 && isSentenceTerminal(s[end-1])
}

func lastParagraphEnd(s []rune, from, to int) int {
	for i := to - 1; i > from; i-- {
		if s[i] == '\n' && s[i-1] == '\n' {
			return trimEnd(s, i)
		}
	}
	return -1
}

func lastSentenceEnd(s []rune, from, to int) int {
	for i := to - 1; i >= from; i-- {
		if !isSentenceTerminal(s[i]) {
			continue
		}

		end := i + 1
		for end < to && isClosingPunctuation(s[end]) {
			end++
		}
		if end == len(s) || end < len(s) && unicode.IsSpace(s[end]) {
			return end
		}
	}
	return -1
}

func lastWordEnd(s []rune, from, to int) int {
	for i := to - 1; i >= from; i-- {
		if unicode.IsSpace(s[i]) {
			return trimEnd(s, i)
		}
	}
	return -1
}

func nearestSentenceStart(s []rune, from, target, to int) int {
	beforeTarget := -1
	for i := max(0, from-2); i < to; i++ {
		if !isSentenceTerminal(s[i]) {
			continue
		}

		next := i + 1
		for next < to && isClosingPunctuation(s[next]) {
			next++
		}
		if next < len(s) && unicode.IsSpace(s[next]) {
			start := skipSpaces(s, next)
			if start < from || start >= to {
				continue
			}
			if start <= target {
				beforeTarget = start
				continue
			}
			if beforeTarget >= 0 {
				return beforeTarget
			}
			return start
		}
	}
	return beforeTarget
}

func firstWordStart(s []rune, from, to int) int {
	for i := from; i < to; i++ {
		if unicode.IsSpace(s[i]) {
			start := skipSpaces(s, i)
			if start < to {
				return start
			}
			return -1
		}
	}
	return -1
}

func skipSpaces(s []rune, start int) int {
	for start < len(s) && unicode.IsSpace(s[start]) {
		start++
	}
	return start
}

func trimEnd(s []rune, end int) int {
	for end > 0 && unicode.IsSpace(s[end-1]) {
		end--
	}
	return end
}

func isSentenceTerminal(r rune) bool {
	switch r {
	case '.', '!', '?', '…':
		return true
	default:
		return false
	}
}

func isClosingPunctuation(r rune) bool {
	switch r {
	case '"', '\'', '»', '”', '’', ')', ']', '}':
		return true
	default:
		return false
	}
}
