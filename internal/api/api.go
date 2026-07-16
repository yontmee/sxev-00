package api

import (
	"html/template"
	"net/http"
	"strconv"

	"github.com/yontmee/sxev-00/internal/model"
	"github.com/yontmee/sxev-00/internal/simulator"
	"github.com/yontmee/sxev-00/pkg/config"
	"github.com/gin-gonic/gin"
)

type Deps struct {
	Sim   *simulator.Simulator
	Cfg   *config.Store
	Store EventReader
}

type EventReader interface {
	Recent(limit int) ([]model.Event, error)
}

func Router(d Deps, templatesGlob, staticDir string) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())

	r.SetFuncMap(template.FuncMap{})
	r.LoadHTMLGlob(templatesGlob)
	r.Static("/static", staticDir)

	r.GET("/", func(c *gin.Context) {
		c.HTML(http.StatusOK, "index.html", gin.H{"Title": "SXEV-00 HMI"})
	})

	api := r.Group("/api")
	{
		api.GET("/state", d.handleState)
		api.POST("/config", d.handleConfig)
		api.GET("/events", d.handleEvents)
	}
	return r
}

func (d Deps) handleState(c *gin.Context) {
	cfg := d.Cfg.Get()
	c.JSON(http.StatusOK, model.StateMessage{
		Type:  "state",
		State: d.Sim.Snapshot(),
		Limits: model.LimitsView{
			PowerCoreLvlLLimit: cfg.Limits.PowerCoreLvlLLimit,
			CSIHLimit:          cfg.Limits.CSIHLimit,
			CSIHHLimit:         cfg.Limits.CSIHHLimit,
		},
	})
}

func (d Deps) handleConfig(c *gin.Context) {
	var u config.Update
	if err := c.ShouldBindJSON(&u); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}
	next, err := d.Cfg.Apply(u)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "applied", "config": next})
}

func (d Deps) handleEvents(c *gin.Context) {
	limit := 50
	if q := c.Query("limit"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 {
			limit = n
		}
	}
	events, err := d.Store.Recent(limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if events == nil {
		events = []model.Event{}
	}
	c.JSON(http.StatusOK, gin.H{"events": events})
}
