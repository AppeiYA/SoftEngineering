package sourceanalysis

import "encoding/json"

// AnalysisJobType is the queue job type for one source analysis attempt.
const AnalysisJobType = "source_analysis"

type analysisJobPayload struct {
	AnalysisID string `json:"analysis_id"`
}

// EncodeAnalysisJob builds the queue payload of one analysis attempt.
func EncodeAnalysisJob(analysisID string) ([]byte, error) {
	return json.Marshal(analysisJobPayload{AnalysisID: analysisID})
}

// DecodeAnalysisJob reads the analysis id from one queue payload.
func DecodeAnalysisJob(payload []byte) (string, error) {
	var body analysisJobPayload
	if err := json.Unmarshal(payload, &body); err != nil {
		return "", err
	}
	return body.AnalysisID, nil
}
