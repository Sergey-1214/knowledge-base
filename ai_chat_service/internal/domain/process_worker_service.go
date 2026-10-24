package domain

type GetSimilarityResponse struct {
	Results []SimilarityResult `json:"results"`
}

type SimilarityResult struct {
	Text        string  `json:"text"`
	Score       float32 `json:"score"`
	DocumentID  string  `json:"document_id"`
	ChunkNumber int64   `json:"chunk_number"`
	Page        *int64  `json:"page"`
}
