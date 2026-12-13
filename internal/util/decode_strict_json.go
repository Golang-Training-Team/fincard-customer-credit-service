// Package util provides shared helper utilities.
package util

import (
	"encoding/json"
	stderrors "errors"
	"io"

	"github.com/gin-gonic/gin"
)

// DecodeStrictJSON decodes a single JSON object from the request body, rejecting unknown fields.
func DecodeStrictJSON(c *gin.Context, destination any) error {
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return err
	}

	if err := decoder.Decode(&struct{}{}); !stderrors.Is(err, io.EOF) {
		if err == nil {
			return stderrors.New("request body must contain a single JSON object")
		}
		return err
	}

	return nil
}
