package domain

type GetSimularityVectorsResponse struct {
	Fragments []SimularityResult `json:"fragments"`
}

type SimularityResult struct {
	Text        string  `json:"text"`
	Score       float32 `json:"score"`
	DocumentID  string  `json:"document_id"`
	ChunkNumber int64   `json:"chunk_number"`
	Page        *int64  `json:"page"`
}