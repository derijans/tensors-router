package native

import "strings"

const sdcppPredictionRenamedInMaster1116 = "sd3_flow"

func sdcppPrediction(value string) string {
	if strings.TrimSpace(value) == sdcppPredictionRenamedInMaster1116 {
		return "flow"
	}
	return value
}
