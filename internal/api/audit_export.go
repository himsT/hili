package api

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func csvSafe(value string) string {
	if value == "" {
		return value
	}
	candidate := value[0]
	if trimmed := strings.TrimLeft(value, " \t\r\n"); trimmed != "" {
		candidate = trimmed[0]
	}
	switch candidate {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + value
	}
	return value
}

func (s *Server) adminAuditExport(c *gin.Context) {
	rows, err := s.App.AuditExportCSV(c.Request.Context(), c.Query("action"), 10000)
	if err != nil {
		internal(c, err)
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition",
		fmt.Sprintf(`attachment; filename="audit-%s.csv"`, time.Now().Format("20060102")))
	c.Status(http.StatusOK)
	writer := csv.NewWriter(c.Writer)
	for _, row := range rows {
		for i := range row {
			row[i] = csvSafe(row[i])
		}
		_ = writer.Write(row)
	}
	writer.Flush()
	if err := writer.Error(); err != nil && !strings.Contains(err.Error(), "broken pipe") {
		_ = c.Error(err)
	}
}

func (s *Server) adminAuditCleanup(c *gin.Context) {
	deleted, err := s.App.CleanupAuditLogs(c.Request.Context())
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": deleted})
}
