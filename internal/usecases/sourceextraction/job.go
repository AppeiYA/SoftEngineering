package sourceextraction

import "encoding/json"

// ExtractionJobType is the queue job type for one extraction attempt.
const ExtractionJobType = "source_extraction"

// extractionJobPayload is the JSON body stored in a queue job. It stays small:
// the extraction aggregate holds the durable state.
type extractionJobPayload struct {
	ExtractionID string `json:"extraction_id"`
}

func encodeExtractionJob(extractionID string) ([]byte, error) {
	return json.Marshal(extractionJobPayload{ExtractionID: extractionID})
}

// DecodeExtractionJob reads the extraction id from one queue payload.
func DecodeExtractionJob(payload []byte) (string, error) {
	var body extractionJobPayload
	if err := json.Unmarshal(payload, &body); err != nil {
		return "", err
	}
	return body.ExtractionID, nil
}
