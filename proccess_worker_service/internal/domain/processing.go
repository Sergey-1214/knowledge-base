package domain

type GetSimularityVectorsRequest struct {
	Prompt string
}

type SimularityResult struct {
	Text        string  `json:"text"`
	Score       float32 `json:"score"`
	DocumentID  string  `json:"document_id"`
	ChunkNumber int64   `json:"chunk_number"`
	Page        *int64  `json:"page"`
}

type GetSimularityVectorsResponse struct {
	Results []SimularityResult `json:"results"`
}
