// Package handler contains HTTP handlers for the service.
package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/gin-gonic/gin"
)

// DynamoDBPinger is the minimal interface the readiness probe needs.
type DynamoDBPinger interface {
	ListTables(
		ctx context.Context, params *dynamodb.ListTablesInput, optFns ...func(*dynamodb.Options),
	) (*dynamodb.ListTablesOutput, error)
}

// HealthHandler serves liveness and readiness probes.
type HealthHandler struct {
	db DynamoDBPinger
}

// NewHealthHandler creates a HealthHandler with the given DynamoDB client.
func NewHealthHandler(db DynamoDBPinger) *HealthHandler {
	return &HealthHandler{db: db}
}

// Liveness returns 200 {"status":"UP"} — no dependency check.
func (h *HealthHandler) Liveness(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "UP"})
}

// Readiness pings DynamoDB with a 3-second timeout.
func (h *HealthHandler) Readiness(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()

	_, err := h.db.ListTables(ctx, &dynamodb.ListTablesInput{Limit: aws.Int32(1)})
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"status":   "DOWN",
			"database": "DOWN",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "READY",
		"database": "UP",
	})
}
