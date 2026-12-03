package v1

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ems/backend/internal/authz"
	"github.com/ems/backend/internal/repository"
	"github.com/ems/backend/internal/service"
	"github.com/gin-gonic/gin"
)

var (
	analyticsService *service.AnalyticsService
)

func InitAnalytics() {
	analyticsService = service.NewAnalyticsService()
}

// GetDashboardOverview returns the dashboard overview
// @Summary Get dashboard overview
// @Tags analytics
// @Router /analytics/dashboard [get]
func GetDashboardOverview(c *gin.Context) {
	scope, ok := analyticsScope(c)
	if !ok {
		return
	}

	analyticsCached(c, "dashboard", scope, func() (int, interface{}) {
		overview, err := analyticsService.GetDashboardOverview(scope)
		if err != nil {
			return http.StatusInternalServerError, gin.H{"error": err.Error()}
		}
		return http.StatusOK, overview
	})
}

// GetMTTRMTBF returns MTTR and MTBF statistics
// @Summary Get MTTR/MTBF
// @Tags analytics
// @Router /analytics/mttr-mtbf [get]
func GetMTTRMTBF(c *gin.Context) {
	scope, ok := analyticsScope(c)
	if !ok {
		return
	}

	analyticsCached(c, "mttr-mtbf", scope, func() (int, interface{}) {
		mttrMtbf, err := analyticsService.GetMTTRMTBF(scope)
		if err != nil {
			return http.StatusInternalServerError, gin.H{"error": err.Error()}
		}
		return http.StatusOK, mttrMtbf
	})
}
// GetTrendData returns trend data
// @Summary Get trend data
// @Tags analytics
// @Router /analytics/trends [get]
func GetTrendData(c *gin.Context) {
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")
	scope, ok := analyticsScope(c)
	if !ok {
		return
	}

	if startDate == "" {
		startDate = time.Now().AddDate(0, 0, -30).Format("2006-01-02")
	}
	if endDate == "" {
		endDate = time.Now().Format("2006-01-02")
	}

	analyticsCached(c, "trends", scope, func() (int, interface{}) {
		trends, err := analyticsService.GetTrendData(startDate, endDate, scope)
		if err != nil {
			return http.StatusInternalServerError, gin.H{"error": err.Error()}
		}
		return http.StatusOK, trends
	})
}

// GetMTBFRanking returns MTBF ranking
// @Summary Get MTBF ranking
// @Tags analytics
// @Router /analytics/rankings/mtbf [get]
func GetMTBFRanking(c *gin.Context) {
	limit := 10
	if l := c.Query("limit"); l != "" {
		if parsed, err := strconv.ParseUint(l, 10, 32); err == nil && parsed > 0 {
			limit = int(parsed)
		}
	}
	scope, ok := analyticsScope(c)
	if !ok {
		return
	}

	analyticsCached(c, "ranking-mtbf", scope, func() (int, interface{}) {
		ranking, err := analyticsService.GetMTBFRanking(limit, scope)
		if err != nil {
			return http.StatusInternalServerError, gin.H{"error": err.Error()}
		}
		return http.StatusOK, ranking
	})
}

// GetDowntimeRanking returns downtime ranking
// @Summary Get downtime ranking
// @Tags analytics
// @Router /analytics/rankings/downtime [get]
func GetDowntimeRanking(c *gin.Context) {
	limit := 10
	if l := c.Query("limit"); l != "" {
		if parsed, err := strconv.ParseUint(l, 10, 32); err == nil && parsed > 0 {
			limit = int(parsed)
		}
	}
	scope, ok := analyticsScope(c)
	if !ok {
		return
	}

	analyticsCached(c, "ranking-downtime", scope, func() (int, interface{}) {
		ranking, err := analyticsService.GetDowntimeRanking(limit, scope)
		if err != nil {
			return http.StatusInternalServerError, gin.H{"error": err.Error()}
		}
		return http.StatusOK, ranking
	})
}

// GetPerformanceRanking returns performance ranking
// @Summary Get performance ranking
// @Tags analytics
// @Router /analytics/rankings/performance [get]
func GetPerformanceRanking(c *gin.Context) {
	limit := 10
	if l := c.Query("limit"); l != "" {
		if parsed, err := strconv.ParseUint(l, 10, 32); err == nil && parsed > 0 {
			limit = int(parsed)
		}
	}
	scope, ok := analyticsScope(c)
	if !ok {
		return
	}

	analyticsCached(c, "ranking-performance", scope, func() (int, interface{}) {
		ranking, err := analyticsService.GetPerformanceRanking(limit, scope)
		if err != nil {
			return http.StatusInternalServerError, gin.H{"error": err.Error()}
		}
		return http.StatusOK, ranking
	})
}

// GetFailureAnalysis returns failure analysis
// @Summary Get failure analysis
// @Tags analytics
// @Router /analytics/failures [get]
func GetFailureAnalysis(c *gin.Context) {
	limit := 10
	if l := c.Query("limit"); l != "" {
		if parsed, err := strconv.ParseUint(l, 10, 32); err == nil && parsed > 0 {
			limit = int(parsed)
		}
	}

	scope, ok := analyticsScope(c)
	if !ok {
		return
	}

	analyticsCached(c, "failures", scope, func() (int, interface{}) {
		analysis, err := analyticsService.GetFailureAnalysis(limit, scope)
		if err != nil {
			return http.StatusInternalServerError, gin.H{"error": err.Error()}
		}
		return http.StatusOK, analysis
	})
}

// GetTopFailureEquipment returns equipment with most failures
// @Summary Get top failure equipment
// @Tags analytics
// @Router /analytics/top-failures [get]
func GetTopFailureEquipment(c *gin.Context) {
	limit := 10
	if l := c.Query("limit"); l != "" {
		if parsed, err := strconv.ParseUint(l, 10, 32); err == nil && parsed > 0 {
			limit = int(parsed)
		}
	}

	scope, ok := analyticsScope(c)
	if !ok {
		return
	}

	analyticsCached(c, "top-failures", scope, func() (int, interface{}) {
		equipment, err := analyticsService.GetTopFailureEquipment(limit, scope)
		if err != nil {
			return http.StatusInternalServerError, gin.H{"error": err.Error()}
		}
		return http.StatusOK, equipment
	})
}

// analyticsScope resolves the factory filter for an analytics request.
//
// Accepts factory_ids=1,2,3 (comma separated, repeated, or a mix) and keeps
// factory_id=1 working for older clients. The result is always intersected with
// what the caller may see: a scoped user asking for someone else's factory gets
// 403, and a scoped user asking for nothing gets their own set (never "all").
//
// Returns ok=false when it has already written an error response.
func analyticsScope(c *gin.Context) (repository.FactoryScope, bool) {
	requested, parseErr := parseRequestedFactoryIDs(c)
	if parseErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "factory_ids 必须是工厂 id 列表"})
		return nil, false
	}

	u, ok := currentUser(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "未登录"})
		return nil, false
	}
	allowed := authz.FactoryIDs(u) // nil == unrestricted

	if len(requested) == 0 {
		return repository.FactoryScope(allowed), true
	}

	if allowed != nil {
		permitted := make(map[uint]bool, len(allowed))
		for _, id := range allowed {
			permitted[id] = true
		}
		for _, id := range requested {
			if !permitted[id] {
				c.JSON(http.StatusForbidden, gin.H{"error": "无权查看所选工厂的统计"})
				return nil, false
			}
		}
	}

	return repository.FactoryScope(requested), true
}

// parseRequestedFactoryIDs reads factory_ids (list) and factory_id (legacy).
func parseRequestedFactoryIDs(c *gin.Context) ([]uint, error) {
	raw := c.QueryArray("factory_ids")
	if legacy := c.Query("factory_id"); legacy != "" {
		raw = append(raw, legacy)
	}

	seen := make(map[uint]bool)
	ids := make([]uint, 0, len(raw))
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			parsed, err := strconv.ParseUint(part, 10, 32)
			if err != nil {
				return nil, err
			}
			id := uint(parsed)
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}
