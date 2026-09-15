package eventbridge

import (
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eventbridge"
	eventbridgetypes "github.com/aws/aws-sdk-go-v2/service/eventbridge/types"
)

// CheckPutEventsOutput inspects a PutEvents response and returns an error if any entry failed.
// It should be called after every successful PutEvents SDK call.
func CheckPutEventsOutput(output *eventbridge.PutEventsOutput) error {
	if output == nil {
		return fmt.Errorf("put events returned nil output")
	}
	if output.FailedEntryCount > 0 {
		return failedEntryError(output.Entries)
	}
	for _, entry := range output.Entries {
		if aws.ToString(entry.ErrorCode) != "" || aws.ToString(entry.ErrorMessage) != "" {
			return failedEntryError(output.Entries)
		}
	}
	return nil
}

func failedEntryError(entries []eventbridgetypes.PutEventsResultEntry) error {
	for _, entry := range entries {
		if code, message := aws.ToString(entry.ErrorCode), aws.ToString(entry.ErrorMessage); code != "" || message != "" {
			return fmt.Errorf("put events entry failed: error_code=%q error_message=%q", code, message)
		}
	}
	return fmt.Errorf("put events reported failed entries")
}
