package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/yarie4481/fareaudit/internal/agent"
	"github.com/yarie4481/fareaudit/internal/digest"
	"github.com/yarie4481/fareaudit/internal/eval"
	"github.com/yarie4481/fareaudit/internal/models"
	"github.com/yarie4481/fareaudit/internal/notify"
	"github.com/yarie4481/fareaudit/internal/patterns"
	"github.com/yarie4481/fareaudit/internal/telegram"
)

type OpsAPI struct {
	API
	Engine *agent.Engine
	Email  *notify.EmailSender
	TG     *telegram.Bot
	OpsChat string
	MailTo  string
}

func (o *OpsAPI) RunPatterns(c *gin.Context) {
	findings, err := patterns.Run(o.DB)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"findings": findings, "count": len(findings)})
}

func (o *OpsAPI) ListPatterns(c *gin.Context) {
	var findings []models.PatternFinding
	o.DB.Order("id desc").Limit(100).Find(&findings)
	c.JSON(http.StatusOK, gin.H{"findings": findings})
}

func (o *OpsAPI) RunDigest(c *gin.Context) {
	body, err := digest.Build(o.DB)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	_ = digest.Send(o.DB, o.Email, o.TG, o.OpsChat, o.MailTo)
	c.JSON(http.StatusOK, gin.H{"digest": body})
}

func (o *OpsAPI) RunEval(c *gin.Context) {
	run, err := eval.Run(o.DB, o.Engine)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"run": run, "summary": eval.FormatSummary(*run)})
}

func (o *OpsAPI) ListEval(c *gin.Context) {
	var runs []models.EvalRun
	o.DB.Order("id desc").Limit(20).Find(&runs)
	c.JSON(http.StatusOK, gin.H{"runs": runs})
}
